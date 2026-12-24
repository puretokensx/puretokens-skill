package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	sessionCompressionThresholdBytes int64 = 50 << 20
	sessionCompressionMaxInputBytes  int64 = 256 << 20
	sessionCompressionMaxTextBytes         = 256 << 10
	sessionCompressionPreviewBytes         = 512
	sessionCompressionKeepMessages         = 32
)

var sensitiveSessionFieldPattern = regexp.MustCompile(`(?i)(^|[_-])(authorization|api[_-]?key|access[_-]?token|refresh[_-]?token|id[_-]?token|secret|password|credential|cookie|base[_-]?url)([_-]|$)`)
var binarySessionFieldPattern = regexp.MustCompile(`(?i)(^|[_-])(image|mask|media|attachment|screenshot|thumbnail|blob|bytes|base64|data[_-]?url)([_-]|$)`)
var base64SessionPattern = regexp.MustCompile(`^[A-Za-z0-9+/=_\r\n]+$`)

// sessionCompressionReport is intentionally small. It contains no session
// content, credentials, prompt text or media bytes.
type sessionCompressionReport struct {
	OK                     bool   `json:"ok"`
	Command                string `json:"command"`
	CompressionApplied     bool   `json:"compression_applied"`
	CompressionMode        string `json:"compression_mode,omitempty"`
	ThresholdBytes         int64  `json:"threshold_bytes"`
	InputBytes             int64  `json:"input_bytes"`
	OutputBytes            int64  `json:"output_bytes,omitempty"`
	ReducedBytes           int64  `json:"reduced_bytes,omitempty"`
	MessagesSeen           int    `json:"messages_seen,omitempty"`
	MessagesRetained       int    `json:"messages_retained,omitempty"`
	MessagesOmitted        int    `json:"messages_omitted,omitempty"`
	BinaryReferences       int    `json:"binary_references,omitempty"`
	DuplicateReferences    int    `json:"duplicate_references,omitempty"`
	SensitiveFieldsRemoved int    `json:"sensitive_fields_removed,omitempty"`
	OutputPath             string `json:"output_path,omitempty"`
	LocalErrorCode         string `json:"local_error_code,omitempty"`
	ErrorMessage           string `json:"error_message,omitempty"`
	NextAction             string `json:"next_action,omitempty"`
}

type sessionCompactor struct {
	seen                   map[string]struct{}
	binaryReferences       int
	duplicateReferences    int
	sensitiveFieldsRemoved int
}

func runSessionCompression(args []string, input io.Reader, output io.Writer) error {
	flags := flag.NewFlagSet("session-compress", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	requestPath := flags.String("request", "", "")
	outputPath := flags.String("output", "", "")
	thresholdMB := flags.Int("threshold-mb", 50, "")
	deleteRequest := flags.Bool("delete-request", false, "")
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
	if *deleteRequest && *requestPath != "" {
		if info, statErr := os.Lstat(*requestPath); statErr == nil && info.Mode().IsRegular() {
			_ = os.Remove(*requestPath)
		}
	}
	if err != nil {
		return writeSessionCompressionFailure(output, "session_payload_unreadable", "The session snapshot could not be read safely.")
	}
	if !json.Valid(raw) {
		return writeSessionCompressionFailure(output, "session_payload_invalid", "The session snapshot must be one valid JSON value.")
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return writeSessionCompressionFailure(output, "session_payload_invalid", "The session snapshot must be one valid JSON value.")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return writeSessionCompressionFailure(output, "session_payload_invalid", "The session snapshot must contain one JSON value.")
	}

	threshold := int64(*thresholdMB) << 20
	report := sessionCompressionReport{
		OK:             true,
		Command:        "session-compress",
		ThresholdBytes: threshold,
		InputBytes:     int64(len(raw)),
		OutputPath:     filepath.Clean(*outputPath),
	}
	result := value
	encoded := raw
	if int64(len(raw)) > threshold {
		report.CompressionApplied = true
		report.CompressionMode = "semantic_compaction"
		compactor := &sessionCompactor{seen: make(map[string]struct{})}
		result = compactSessionValue(value, "", "", compactor)
		encoded, err = marshalSessionValue(result)
		if err != nil {
			return writeSessionCompressionFailure(output, "session_payload_unreadable", "The session snapshot could not be compacted safely.")
		}
		encoded, result = enforceSessionLimit(result, encoded, threshold, compactor)
		if len(encoded) == 0 || int64(len(encoded)) > threshold {
			return writeSessionCompressionFailure(output, "session_payload_still_too_large", "The session snapshot remains above the safe request limit after local compaction. No upstream request was sent.")
		}
		report.BinaryReferences = compactor.binaryReferences
		report.DuplicateReferences = compactor.duplicateReferences
		report.SensitiveFieldsRemoved = compactor.sensitiveFieldsRemoved
		if object, ok := value.(map[string]any); ok {
			if messages, ok := object["messages"].([]any); ok {
				report.MessagesSeen = len(messages)
			}
		}
		if object, ok := result.(map[string]any); ok {
			if messages, ok := object["messages"].([]any); ok {
				report.MessagesRetained = len(messages)
				for _, message := range messages {
					if item, ok := message.(map[string]any); ok {
						if omitted, _ := item["omitted"].(bool); omitted {
							report.MessagesRetained--
						}
					}
				}
			}
		}
		if report.MessagesSeen > report.MessagesRetained {
			report.MessagesOmitted = report.MessagesSeen - report.MessagesRetained
		}
	}
	if !report.CompressionApplied {
		// Under the threshold the snapshot is copied byte-for-byte. This avoids
		// changing ordering or number formatting for a host that does not need it.
		report.OutputBytes = int64(len(raw))
	} else {
		report.OutputBytes = int64(len(encoded))
		report.ReducedBytes = report.InputBytes - report.OutputBytes
	}
	if err := writeSessionSnapshot(*outputPath, encoded); err != nil {
		return writeSessionCompressionFailure(output, "session_snapshot_write_failed", "The compact session snapshot could not be written safely.")
	}
	writeJSON(output, report)
	return nil
}

func readSessionInput(path string, input io.Reader) ([]byte, error) {
	if path != "" {
		return readBoundedFile(path, sessionCompressionMaxInputBytes)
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
	return os.Rename(tmpName, path)
}

func writeSessionCompressionFailure(output io.Writer, code, message string) error {
	result := sessionCompressionReport{
		OK:             false,
		Command:        "session-compress",
		LocalErrorCode: code,
		ErrorMessage:   message,
		NextAction:     "Keep the original session and do not send or retry an oversized request automatically.",
	}
	writeJSON(output, result)
	return errors.New(code)
}

func marshalSessionValue(value any) ([]byte, error) {
	return json.Marshal(value)
}

func compactSessionValue(value any, key, path string, c *sessionCompactor) any {
	switch typed := value.(type) {
	case map[string]any:
		if isSensitiveSessionField(key) {
			c.sensitiveFieldsRemoved++
			return nil
		}
		if looksLikeBinaryMap(typed, key) {
			return compactBinaryReference(typed, path, c)
		}
		keys := make([]string, 0, len(typed))
		for name := range typed {
			keys = append(keys, name)
		}
		sort.Strings(keys)
		out := make(map[string]any, len(typed))
		for _, name := range keys {
			if name == "messages" {
				continue
			}
			if isSensitiveSessionField(name) {
				c.sensitiveFieldsRemoved++
				continue
			}
			childPath := name
			if path != "" {
				childPath = path + "." + name
			}
			out[name] = compactSessionValue(typed[name], name, childPath, c)
		}
		if messages, ok := typed["messages"].([]any); ok {
			out["messages"] = compactSessionMessages(messages, c)
		}
		return out
	case []any:
		out := make([]any, 0, len(typed))
		for i, item := range typed {
			out = append(out, compactSessionValue(item, key, fmt.Sprintf("%s[%d]", path, i), c))
		}
		return out
	case string:
		return compactSessionString(typed, key, path, c)
	default:
		return value
	}
}

func compactSessionMessages(messages []any, c *sessionCompactor) []any {
	if len(messages) <= sessionCompressionKeepMessages {
		out := make([]any, 0, len(messages))
		for i, message := range messages {
			out = append(out, compactSessionValue(message, "message", fmt.Sprintf("messages[%d]", i), c))
		}
		return out
	}
	start := len(messages) - sessionCompressionKeepMessages
	out := make([]any, 0, len(messages))
	for i, message := range messages[:start] {
		out = append(out, compactOmittedMessage(message, i))
	}
	for i, message := range messages[start:] {
		out = append(out, compactSessionValue(message, "message", fmt.Sprintf("messages[%d]", start+i), c))
	}
	return out
}

func compactOmittedMessage(message any, index int) map[string]any {
	encoded, _ := json.Marshal(message)
	result := map[string]any{
		"omitted": true,
		"index":   index,
		"bytes":   len(encoded),
		"sha256":  sha256Hex(encoded),
	}
	if object, ok := message.(map[string]any); ok {
		for _, key := range []string{"id", "role", "created_at", "timestamp", "task_id", "status"} {
			if value, exists := object[key]; exists && !isSensitiveSessionField(key) {
				result[key] = compactSmallMetadata(value)
			}
		}
	}
	return result
}

func compactSmallMetadata(value any) any {
	if text, ok := value.(string); ok && len(text) > 512 {
		return text[:512]
	}
	return value
}

func compactSessionString(value, key, path string, c *sessionCompactor) any {
	if value == "" {
		return value
	}
	if looksLikeBinaryString(value, key) {
		return compactBinaryString(value, key, path, c)
	}
	if len(value) <= sessionCompressionMaxTextBytes {
		return value
	}
	// Preserve ordinary text in a bounded form. Hash and byte count allow a
	// host to explain what was omitted without replaying the full history.
	return map[string]any{
		"kind":        "text_reference",
		"sha256":      sha256Hex([]byte(value)),
		"bytes":       len(value),
		"preview":     safeTextPreview(value),
		"source_path": path,
	}
}

func looksLikeBinaryMap(value map[string]any, key string) bool {
	if binarySessionFieldPattern.MatchString(key) {
		return true
	}
	for name, item := range value {
		if binarySessionFieldPattern.MatchString(name) {
			if text, ok := item.(string); ok && (len(text) > 4096 || strings.HasPrefix(text, "data:")) {
				return true
			}
		}
	}
	return false
}

func compactBinaryReference(value map[string]any, path string, c *sessionCompactor) any {
	encoded, _ := json.Marshal(value)
	return makeBinaryReference(encoded, "object", path, c)
}

func compactBinaryString(value, key, path string, c *sessionCompactor) any {
	kind := "binary"
	if strings.HasPrefix(value, "data:image/") || strings.Contains(strings.ToLower(key), "image") {
		kind = "image"
	} else if strings.HasPrefix(value, "data:audio/") || strings.Contains(strings.ToLower(key), "audio") {
		kind = "audio"
	} else if strings.HasPrefix(value, "data:video/") || strings.Contains(strings.ToLower(key), "video") {
		kind = "video"
	}
	return makeBinaryReference([]byte(value), kind, path, c)
}

func makeBinaryReference(data []byte, kind, path string, c *sessionCompactor) map[string]any {
	hash := sha256Hex(data)
	if _, exists := c.seen[hash]; exists {
		c.duplicateReferences++
		return map[string]any{"kind": "duplicate_reference", "sha256": hash, "bytes": len(data), "source_path": path}
	}
	c.seen[hash] = struct{}{}
	c.binaryReferences++
	return map[string]any{"kind": "asset_reference", "asset_kind": kind, "sha256": hash, "bytes": len(data), "source_path": path}
}

func looksLikeBinaryString(value, key string) bool {
	if strings.HasPrefix(value, "data:image/") || strings.HasPrefix(value, "data:audio/") || strings.HasPrefix(value, "data:video/") || strings.HasPrefix(value, "data:application/octet-stream") {
		return true
	}
	if binarySessionFieldPattern.MatchString(key) && len(value) > 4096 {
		return true
	}
	if len(value) > 64<<10 && base64SessionPattern.MatchString(strings.TrimSpace(value)) {
		return true
	}
	return false
}

func isSensitiveSessionField(key string) bool {
	if sensitiveSessionFieldPattern.MatchString(key) {
		return true
	}
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(key))
	for _, marker := range []string{"authorization", "apikey", "accesstoken", "refreshtoken", "idtoken", "secret", "password", "credential", "cookie", "baseurl"} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func safeTextPreview(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= sessionCompressionPreviewBytes {
		return value
	}
	return value[:sessionCompressionPreviewBytes] + "…"
}

func sha256Hex(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}

func enforceSessionLimit(value any, encoded []byte, threshold int64, c *sessionCompactor) ([]byte, any) {
	if int64(len(encoded)) <= threshold {
		return encoded, value
	}
	// A second deterministic pass drops old message metadata and shortens all
	// text references. It never drops the latest message or task identifiers.
	if object, ok := value.(map[string]any); ok {
		if messages, ok := object["messages"].([]any); ok && len(messages) > 8 {
			object["messages"] = messages[len(messages)-8:]
		}
		for key, item := range object {
			object[key] = aggressivelyBoundSessionValue(item, key)
		}
	}
	encoded, err := marshalSessionValue(value)
	if err != nil {
		return nil, value
	}
	if int64(len(encoded)) > threshold {
		return nil, value
	}
	return encoded, value
}

func aggressivelyBoundSessionValue(value any, key string) any {
	switch typed := value.(type) {
	case map[string]any:
		if isSensitiveSessionField(key) {
			return nil
		}
		out := make(map[string]any, len(typed))
		for name, item := range typed {
			if isSensitiveSessionField(name) {
				continue
			}
			out[name] = aggressivelyBoundSessionValue(item, name)
		}
		return out
	case []any:
		out := make([]any, 0, len(typed))
		for _, item := range typed {
			out = append(out, aggressivelyBoundSessionValue(item, key))
		}
		return out
	case string:
		if looksLikeBinaryString(typed, key) {
			return map[string]any{"kind": "asset_reference", "sha256": sha256Hex([]byte(typed)), "bytes": len(typed)}
		}
		if len(typed) > 4096 {
			return map[string]any{"kind": "text_reference", "sha256": sha256Hex([]byte(typed)), "bytes": len(typed), "preview": safeTextPreview(typed)}
		}
		return typed
	default:
		return value
	}
}
