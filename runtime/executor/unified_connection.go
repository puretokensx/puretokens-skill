package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Unified Switch-managed per-host connection handoff (schema v1).
// When Pure Tokens Switch applies a connection for <host>, it writes one
// private file at:
//   - POSIX:   ~/.puretokens/connections/<host>.json (or $PURETOKENS_HOME/connections/<host>.json)
//   - Windows: %LOCALAPPDATA%\puretokens\connections\<host>.json (or %PURETOKENS_HOME%\connections\<host>.json)
// The executor reads only the exact file for the bound host, verifies file
// ownership/permissions, host identity and Pure Tokens API origin, and keeps
// the key in memory only for the fixed API request.

const unifiedConnectionMaxBytes = 64 << 10

var unifiedHostIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

type unifiedSwitchConnection struct {
	Schema       int    `json:"schema"`
	Host         string `json:"host"`
	Origin       string `json:"origin"`
	APIKey       string `json:"api_key"`
	ConnectionID string `json:"connection_id,omitempty"`
	UpdatedAt    string `json:"updated_at,omitempty"`
}

func containsParentTraversal(p string) bool {
	for _, part := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return true
		}
	}
	return false
}

func unifiedConnectionsDir() (string, bool) {
	if custom := strings.TrimSpace(os.Getenv("PURETOKENS_HOME")); custom != "" {
		if !filepath.IsAbs(custom) || containsParentTraversal(custom) {
			return "", false
		}
		return filepath.Join(custom, "connections"), true
	}
	if runtime.GOOS == "windows" {
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" && filepath.IsAbs(local) && !containsParentTraversal(local) {
			return filepath.Join(local, "puretokens", "connections"), true
		}
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", false
	}
	return filepath.Join(home, ".puretokens", "connections"), true
}

func unifiedConnectionPath(host string) (string, bool) {
	if !unifiedHostIDPattern.MatchString(host) {
		return "", false
	}
	dir, ok := unifiedConnectionsDir()
	if !ok {
		return "", false
	}
	return filepath.Join(dir, host+".json"), true
}

// tryUnifiedSwitchConnection returns (token, true, nil) when a valid unified
// connection file exists for host, ("", true, err) when a file exists but is
// invalid/untrusted (fail closed), and ("", false, nil) when no unified file
// exists so the caller falls through to the legacy per-host adapter.
func tryUnifiedSwitchConnection(host string) (string, bool, error) {
	path, ok := unifiedConnectionPath(host)
	if !ok {
		return "", false, nil
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "", false, nil
	}
	if err != nil || !info.Mode().IsRegular() || !singleLinkFile(path, info) {
		return "", true, clientFormatFailure()
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return "", true, clientFormatFailure()
	}
	if err := checkClientFile(path); err != nil {
		return "", true, clientFormatFailure()
	}
	raw, err := readBoundedFile(path, unifiedConnectionMaxBytes)
	if err != nil {
		return "", true, clientFormatFailure()
	}
	defer clear(raw)
	var record unifiedSwitchConnection
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil {
		return "", true, clientFormatFailure()
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return "", true, clientFormatFailure()
	}
	if record.Schema != 1 || record.Host != host {
		return "", true, clientFormatFailure()
	}
	if record.ConnectionID != "" && !desktopProfileID.MatchString(record.ConnectionID) {
		return "", true, clientFormatFailure()
	}
	token, err := matchingCredential(record.Origin, record.APIKey, "", "/", "/v1", "/v1/")
	if err != nil {
		return "", true, err
	}
	return token, true, nil
}

// unifiedFallbackEligible limits fallback to the unified connection file to
// cases where the host has no native config record or no native adapter. If the
// user explicitly pointed the host to a non-Pure-Tokens endpoint or has an
// ambiguous/invalid host config, we must NOT silently shadow it with an older
// unified file.
func unifiedFallbackEligible(err error) bool {
	code, _, _ := credentialFailureDetails(err)
	return code == "active_connection_record_missing" ||
		code == "active_connection_credential_missing" ||
		code == "host_credential_adapter_unavailable"
}

func newRandomUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func validUnifiedAPIKey(key string) bool {
	if len(key) < 4 || len(key) > 4096 {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if c <= 0x20 || c >= 0x7f {
			return false
		}
	}
	return true
}

// runUnifiedAuthCommand lets users directly manage their own per-host unified
// connection file (~/.puretokens/connections/<host>.json) from a local terminal
// without requiring Pure Tokens Switch. Keys are read only from stdin (never
// CLI flags) and never echoed in output.
func runUnifiedAuthCommand(args []string, input io.Reader, output io.Writer) error {
	if len(args) < 1 {
		writeJSON(output, map[string]any{"ok": false, "command": "auth", "error_message": "Choose auth set, auth clear, or auth status with --host <host-id>."})
		return errors.New("missing auth subcommand")
	}
	action := args[0]
	fs := flag.NewFlagSet("auth "+action, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	host := fs.String("host", "", "")
	if err := fs.Parse(args[1:]); err != nil || len(fs.Args()) != 0 || !unifiedHostIDPattern.MatchString(*host) {
		writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": action, "error_message": "Provide a valid --host <host-id> (lowercase letters, digits, hyphens). Never pass API keys on the command line."})
		return errors.New("invalid auth arguments")
	}
	path, ok := unifiedConnectionPath(*host)
	if !ok {
		writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": action, "host": *host, "error_message": "Unable to resolve a safe local connections directory."})
		return errors.New("invalid connections directory")
	}
	switch action {
	case "status":
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			writeJSON(output, map[string]any{"ok": true, "command": "auth", "action": "status", "host": *host, "configured": false, "path": path})
			return nil
		}
		if err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "status", "host": *host, "configured": false, "error_message": "Unified connection file could not be inspected."})
			return err
		}
		if _, _, verr := tryUnifiedSwitchConnection(*host); verr != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "status", "host": *host, "configured": false, "path": path, "error_message": "Unified connection file exists but failed validation or private permission checks."})
			return verr
		}
		writeJSON(output, map[string]any{"ok": true, "command": "auth", "action": "status", "host": *host, "configured": true, "path": path, "size": info.Size()})
		return nil
	case "clear":
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "clear", "host": *host, "error_message": "Could not remove the unified connection file."})
			return err
		}
		writeJSON(output, map[string]any{"ok": true, "command": "auth", "action": "clear", "host": *host, "cleared": true, "path": path})
		return nil
	case "set":
		if input == nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": *host, "error_message": "Provide the Pure Tokens API key on stdin."})
			return errors.New("missing stdin")
		}
		interactive := isInteractiveTerminal(input)
		if interactive {
			fmt.Fprintf(os.Stderr, "Paste your Pure Tokens API key for %s and press Enter: ", *host)
		}
		reader := bufio.NewReader(io.LimitReader(input, 8192))
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": *host, "error_message": "Could not read API key from stdin."})
			return err
		}
		key := strings.TrimSpace(line)
		defer clearString(&key)
		if !validUnifiedAPIKey(key) {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": *host, "error_message": "API key must be a single non-empty printable ASCII line without spaces."})
			return errors.New("invalid api key")
		}
		connID, err := newRandomUUIDv4()
		if err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": *host, "error_message": "Could not generate connection identity."})
			return err
		}
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0700); err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": *host, "error_message": "Could not create private connections directory."})
			return err
		}
		if runtime.GOOS != "windows" {
			_ = os.Chmod(dir, 0700)
		}
		payload := unifiedSwitchConnection{
			Schema:       1,
			Host:         *host,
			Origin:       apiOrigin + "/v1",
			APIKey:       key,
			ConnectionID: connID,
			UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
		}
		raw, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": *host, "error_message": "Could not encode unified connection."})
			return err
		}
		raw = append(raw, '\n')
		defer clear(raw)
		tmp, err := os.CreateTemp(dir, ".tmp-conn-*")
		if err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": *host, "error_message": "Could not create temporary connection file."})
			return err
		}
		tmpName := tmp.Name()
		cleanup := true
		defer func() {
			if cleanup {
				_ = os.Remove(tmpName)
			}
		}()
		if runtime.GOOS != "windows" {
			if err := tmp.Chmod(0600); err != nil {
				tmp.Close()
				return err
			}
		}
		if _, err := tmp.Write(raw); err != nil {
			tmp.Close()
			return err
		}
		if err := tmp.Close(); err != nil {
			return err
		}
		if err := os.Rename(tmpName, path); err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": *host, "error_message": "Could not save unified connection file."})
			return err
		}
		cleanup = false
		writeJSON(output, map[string]any{"ok": true, "command": "auth", "action": "set", "host": *host, "configured": true, "path": path})
		if interactive {
			fmt.Fprintf(os.Stderr, "Saved Pure Tokens connection for %q (0600). You can now use Pure Tokens Skills in this client.\n", *host)
		}
		return nil
	default:
		writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": action, "error_message": "Unsupported auth action; use set, clear, or status."})
		return errors.New("unsupported auth action")
	}
}

func isInteractiveTerminal(r io.Reader) bool {
	file, ok := r.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && (info.Mode()&os.ModeCharDevice) != 0
}
