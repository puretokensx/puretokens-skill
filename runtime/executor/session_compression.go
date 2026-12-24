package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const sessionCompressionMaxInputBytes int64 = 256 << 20

// sessionCompressionReport is intentionally small. It contains no session
// content, credentials, prompt text or media bytes.
type sessionCompressionReport struct {
	OK                 bool   `json:"ok"`
	Command            string `json:"command"`
	CompressionApplied bool   `json:"compression_applied"`
	CompressionMode    string `json:"compression_mode,omitempty"`
	ThresholdBytes     int64  `json:"threshold_bytes"`
	InputBytes         int64  `json:"input_bytes"`
	OutputBytes        int64  `json:"output_bytes,omitempty"`
	ReducedBytes       int64  `json:"reduced_bytes,omitempty"`
	OriginalPreserved  bool   `json:"original_preserved"`
	OutputPath         string `json:"output_path,omitempty"`
	LocalErrorCode     string `json:"local_error_code,omitempty"`
	ErrorMessage       string `json:"error_message,omitempty"`
	NextAction         string `json:"next_action,omitempty"`
}

func runSessionCompression(args []string, input io.Reader, output io.Writer) error {
	flags := flag.NewFlagSet("session-compress", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	requestPath := flags.String("request", "", "")
	outputPath := flags.String("output", "", "")
	thresholdMB := flags.Int("threshold-mb", 50, "")
	// Older hosts may still supply this flag. A snapshot must never be deleted.
	flags.Bool("delete-request", false, "")
	if err := flags.Parse(args); err != nil || len(flags.Args()) != 0 || *thresholdMB < 1 || *thresholdMB > 256 || *outputPath == "" || !filepath.IsAbs(*outputPath) {
		return writeSessionCompressionFailure(output, "invalid_options", "Use session-compress with an absolute --output path and an optional --request file.")
	}
	if *requestPath != "" && !filepath.IsAbs(*requestPath) {
		return writeSessionCompressionFailure(output, "invalid_options", "The session request path must be absolute.")
	}
	if filepath.Clean(*requestPath) == filepath.Clean(*outputPath) && *requestPath != "" {
		return writeSessionCompressionFailure(output, "invalid_options", "The input and output paths must be different.")
	}

	raw, err := readSessionInput(*requestPath, input)
	if err != nil {
		return writeSessionCompressionFailure(output, "session_payload_unreadable", "The session snapshot could not be read safely.")
	}
	if !utf8.Valid(raw) || !json.Valid(raw) {
		return writeSessionCompressionFailure(output, "session_payload_invalid", "The session snapshot must be one valid JSON value.")
	}
	if sessionHasSensitiveKey(raw) {
		return writeSessionCompressionFailure(output, "session_sensitive_fields", "Export only the conversation payload without connection or credential fields.")
	}
	threshold := int64(*thresholdMB) << 20
	report := sessionCompressionReport{
		OK:             true,
		Command:        "session-compress",
		ThresholdBytes: threshold,
		InputBytes:     int64(len(raw)),
		OutputPath:     filepath.Clean(*outputPath),
	}
	// Compact JSON syntax only. Parsing into maps would collapse duplicate
	// keys and could change number spelling, escapes or message order.
	encoded := raw
	if report.InputBytes > threshold {
		var compact bytes.Buffer
		if err := json.Compact(&compact, raw); err != nil {
			return writeSessionCompressionFailure(output, "session_payload_invalid", "The session snapshot could not be compacted safely.")
		}
		if int64(compact.Len()) > threshold {
			return writeSessionCompressionFailure(output, "session_payload_still_too_large", "The complete JSON payload still exceeds the limit. No replacement was written and no upstream request was sent.")
		}
		encoded = compact.Bytes()
		report.CompressionApplied = true
		report.CompressionMode = "json_whitespace"
	}
	report.OriginalPreserved = true
	report.OutputBytes = int64(len(encoded))
	report.ReducedBytes = report.InputBytes - report.OutputBytes
	if err := writeSessionSnapshot(*outputPath, encoded); err != nil {
		return writeSessionCompressionFailure(output, "session_snapshot_write_failed", "The compact session snapshot could not be written safely.")
	}
	writeJSON(output, report)
	return nil
}

func readSessionInput(path string, input io.Reader) ([]byte, error) {
	if path != "" {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > sessionCompressionMaxInputBytes {
			return nil, errors.New("invalid session file")
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		opened, err := file.Stat()
		if err != nil || !os.SameFile(info, opened) {
			return nil, errors.New("session file changed")
		}
		if opened.Size() > sessionCompressionMaxInputBytes {
			return nil, errors.New("session file grew beyond limit")
		}
		body := make([]byte, opened.Size())
		if _, err := io.ReadFull(file, body); err != nil {
			return nil, err
		}
		var extra [1]byte
		if _, err := file.Read(extra[:]); err != io.EOF {
			return nil, errors.New("session file grew")
		}
		return body, nil
	}
	if input == nil {
		input = strings.NewReader("")
	}
	limited := io.LimitReader(input, sessionCompressionMaxInputBytes+1)
	body, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > sessionCompressionMaxInputBytes {
		return nil, errors.New("session input exceeds local safety limit")
	}
	return body, nil
}

func writeSessionSnapshot(path string, body []byte) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) == "/" {
		return errors.New("invalid snapshot path")
	}
	if _, err := os.Stat(path); err == nil {
		return errors.New("snapshot already exists")
	} else if !os.IsNotExist(err) {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".puretokens-session-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Link(tmpName, path)
}

func writeSessionCompressionFailure(output io.Writer, code, message string) error {
	result := sessionCompressionReport{
		OK:                false,
		OriginalPreserved: true,
		Command:           "session-compress",
		LocalErrorCode:    code,
		ErrorMessage:      message,
		NextAction:        "Keep the original session and do not send or retry an oversized request automatically.",
	}
	writeJSON(output, result)
	return errors.New(code)
}

// The input is already valid JSON. Decode only keys, so a large data URL
// or tool result never becomes a second allocated string. Refuse the entire
// snapshot rather than silently deleting fields that may affect the request.
func sessionHasSensitiveKey(raw []byte) bool {
	for i := 0; i < len(raw); i++ {
		if raw[i] != '"' {
			continue
		}
		start := i
		i++
		for i < len(raw) && raw[i] != '"' {
			if raw[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(raw) {
			return true
		}
		rest := bytes.TrimLeft(raw[i+1:], " \t\r\n")
		if len(rest) == 0 || rest[0] != ':' {
			continue
		}
		var key string
		if i-start > 4096 || json.Unmarshal(raw[start:i+1], &key) != nil {
			return true
		}
		normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
		for _, marker := range []string{"authorization", "apikey", "accesstoken", "refreshtoken", "idtoken", "secret", "password", "credential", "cookie", "baseurl"} {
			if strings.Contains(normalized, marker) {
				return true
			}
		}
	}
	return false
}
