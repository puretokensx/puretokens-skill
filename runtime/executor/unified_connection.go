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

const (
	unifiedConnectionMaxBytes  = 64 << 10
	maxScopedProfilesPerHost   = 32
	maxModelsPerScopedProfile  = 32
)

var (
	unifiedHostIDPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	unifiedProfileNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	scopedModelPrefixPattern  = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{1,}$`)
)

type unifiedSwitchConnection struct {
	Schema       int    `json:"schema"`
	Host         string `json:"host"`
	Origin       string `json:"origin"`
	APIKey       string `json:"api_key"`
	ConnectionID string `json:"connection_id,omitempty"`
	UpdatedAt    string `json:"updated_at,omitempty"`
}

type unifiedScopedConnection struct {
	Schema       int      `json:"schema"`
	Host         string   `json:"host"`
	Name         string   `json:"name"`
	Origin       string   `json:"origin"`
	Models       []string `json:"models"`
	APIKey       string   `json:"api_key"`
	ConnectionID string   `json:"connection_id,omitempty"`
	UpdatedAt    string   `json:"updated_at,omitempty"`
}

type scopedProfileStatus struct {
	Name       string   `json:"name"`
	Models     []string `json:"models"`
	Configured bool     `json:"configured"`
	Path       string   `json:"path"`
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

func unifiedScopedDir(host string) (string, bool) {
	if !unifiedHostIDPattern.MatchString(host) {
		return "", false
	}
	dir, ok := unifiedConnectionsDir()
	if !ok {
		return "", false
	}
	return filepath.Join(dir, host+".d"), true
}

func unifiedScopedConnectionPath(host, name string) (string, bool) {
	if !unifiedProfileNamePattern.MatchString(name) {
		return "", false
	}
	scopedDir, ok := unifiedScopedDir(host)
	if !ok {
		return "", false
	}
	return filepath.Join(scopedDir, name+".json"), true
}

func validScopedModelPattern(pattern string) bool {
	if pattern == "" {
		return false
	}
	if strings.Contains(pattern, "*") {
		if !strings.HasSuffix(pattern, "*") {
			return false
		}
		prefix := strings.TrimSuffix(pattern, "*")
		if strings.Contains(prefix, "*") || len(prefix) > 159 {
			return false
		}
		return scopedModelPrefixPattern.MatchString(prefix)
	}
	return validModelID(pattern)
}

func parseScopedModelPatterns(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	if len(parts) == 0 {
		return nil, errors.New("provide at least one model ID or prefix* pattern")
	}
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if !validScopedModelPattern(trimmed) {
			return nil, errors.New("each --models entry must be an exact model ID or a prefix* (at least 2 prefix characters); bare '*' is not allowed")
		}
		if seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
		if len(out) > maxModelsPerScopedProfile {
			return nil, errors.New("too many model patterns in one scoped profile (max 32)")
		}
	}
	if len(out) == 0 {
		return nil, errors.New("provide at least one model ID or prefix* pattern")
	}
	return out, nil
}

func readScopedConnectionFile(host, name, path string) (unifiedScopedConnection, error) {
	var empty unifiedScopedConnection
	info, err := os.Lstat(path)
	if err != nil {
		return empty, err
	}
	if !info.Mode().IsRegular() || !singleLinkFile(path, info) {
		return empty, clientFormatFailure()
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return empty, clientFormatFailure()
	}
	if err := checkClientFile(path); err != nil {
		if isCredentialPermissionError(err) {
			return empty, err
		}
		return empty, clientFormatFailure()
	}
	raw, err := readBoundedFile(path, unifiedConnectionMaxBytes)
	if err != nil {
		if isCredentialPermissionError(err) {
			return empty, err
		}
		return empty, clientFormatFailure()
	}
	defer clear(raw)
	var record unifiedScopedConnection
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil {
		return empty, clientFormatFailure()
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return empty, clientFormatFailure()
	}
	if record.Schema != 1 || record.Host != host || record.Name != name || !unifiedProfileNamePattern.MatchString(record.Name) {
		return empty, clientFormatFailure()
	}
	if len(record.Models) == 0 || len(record.Models) > maxModelsPerScopedProfile {
		return empty, clientFormatFailure()
	}
	for _, pat := range record.Models {
		if !validScopedModelPattern(pat) {
			return empty, clientFormatFailure()
		}
	}
	if record.ConnectionID != "" && !desktopProfileID.MatchString(record.ConnectionID) {
		return empty, clientFormatFailure()
	}
	token, err := matchingCredential(record.Origin, record.APIKey, "", "/", "/v1", "/v1/")
	if err != nil {
		return empty, err
	}
	record.APIKey = token
	return record, nil
}

func listScopedConnections(host string) ([]unifiedScopedConnection, error) {
	scopedDir, ok := unifiedScopedDir(host)
	if !ok {
		return nil, nil
	}
	dirInfo, err := os.Lstat(scopedDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if isCredentialPermissionError(err) {
		return nil, err
	}
	if err != nil || !dirInfo.IsDir() || (runtime.GOOS != "windows" && dirInfo.Mode().Perm()&0077 != 0) {
		return nil, clientFormatFailure()
	}
	entries, err := os.ReadDir(scopedDir)
	if err != nil {
		if isCredentialPermissionError(err) {
			return nil, err
		}
		return nil, clientFormatFailure()
	}
	profiles := make([]unifiedScopedConnection, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.Type()&os.ModeSymlink != 0 || entry.IsDir() {
			return nil, clientFormatFailure()
		}
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		stem := strings.TrimSuffix(name, ".json")
		if !unifiedProfileNamePattern.MatchString(stem) {
			return nil, clientFormatFailure()
		}
		if len(profiles) >= maxScopedProfilesPerHost {
			return nil, clientFormatFailure()
		}
		rec, rerr := readScopedConnectionFile(host, stem, filepath.Join(scopedDir, name))
		if rerr != nil {
			for i := range profiles {
				clearString(&profiles[i].APIKey)
			}
			return nil, rerr
		}
		profiles = append(profiles, rec)
	}
	return profiles, nil
}

// resolveScopedCredentialForModel performs deterministic offline matching against
// user-configured model-scoped supplementary keys (<host>.d/<name>.json): exact
// model match takes precedence over longest prefix* match; multiple matching
// profiles fail closed with active_connection_ambiguous. Never tries multiple
// keys against the network.
func resolveScopedCredentialForModel(host, model string) (string, string, string, bool, error) {
	profiles, err := listScopedConnections(host)
	if err != nil {
		return "", "", "", true, err
	}
	defer func() {
		for i := range profiles {
			clearString(&profiles[i].APIKey)
		}
	}()
	if len(profiles) == 0 || model == "" {
		return "", "", "", false, nil
	}
	var exactMatches []unifiedScopedConnection
	for _, p := range profiles {
		for _, pat := range p.Models {
			if pat == model {
				exactMatches = append(exactMatches, p)
				break
			}
		}
	}
	if len(exactMatches) > 1 {
		return "", "", "", true, credentialFailure("active_connection_ambiguous", "Multiple named Pure Tokens key profiles match the same model; keep only one matching profile per model.", "")
	}
	if len(exactMatches) == 1 {
		return exactMatches[0].APIKey, exactMatches[0].ConnectionID, exactMatches[0].Name, true, nil
	}

	bestPrefixLen := 0
	var prefixMatches []unifiedScopedConnection
	for _, p := range profiles {
		longestInProfile := 0
		for _, pat := range p.Models {
			if !strings.HasSuffix(pat, "*") {
				continue
			}
			prefix := strings.TrimSuffix(pat, "*")
			if strings.HasPrefix(model, prefix) && len(prefix) > longestInProfile {
				longestInProfile = len(prefix)
			}
		}
		if longestInProfile == 0 {
			continue
		}
		if longestInProfile > bestPrefixLen {
			bestPrefixLen = longestInProfile
			prefixMatches = []unifiedScopedConnection{p}
		} else if longestInProfile == bestPrefixLen {
			prefixMatches = append(prefixMatches, p)
		}
	}
	if len(prefixMatches) > 1 {
		return "", "", "", true, credentialFailure("active_connection_ambiguous", "Multiple named Pure Tokens key profiles match this model with the same prefix length; assign distinct model patterns per profile.", "")
	}
	if len(prefixMatches) == 1 {
		return prefixMatches[0].APIKey, prefixMatches[0].ConnectionID, prefixMatches[0].Name, true, nil
	}
	return "", "", "", false, nil
}

func credentialFromNamedProfile(host, name string) (string, string, error) {
	path, ok := unifiedScopedConnectionPath(host, name)
	if !ok {
		return "", "", credentialFailure("task_connection_changed", "The named Pure Tokens key profile recorded for this task is invalid. No API request was sent.", "Preserve this task and any downloaded files. Recover using its original authorized connection through support; do not try another Key or submit a replacement.")
	}
	rec, err := readScopedConnectionFile(host, name, path)
	if os.IsNotExist(err) {
		return "", "", credentialFailure("task_connection_changed", "The named Pure Tokens key profile recorded for this task is no longer present. No API request was sent.", "Preserve this task and any downloaded files. Recover using its original authorized connection through support; do not try another Key or submit a replacement.")
	}
	if err != nil {
		return "", "", err
	}
	token := rec.APIKey
	clearString(&rec.APIKey)
	return token, rec.ConnectionID, nil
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
	if isCredentialPermissionError(err) {
		return "", true, err
	}
	if err != nil || !info.Mode().IsRegular() || !singleLinkFile(path, info) {
		return "", true, clientFormatFailure()
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return "", true, clientFormatFailure()
	}
	if err := checkClientFile(path); err != nil {
		if isCredentialPermissionError(err) {
			return "", true, err
		}
		return "", true, clientFormatFailure()
	}
	raw, err := readBoundedFile(path, unifiedConnectionMaxBytes)
	if err != nil {
		if isCredentialPermissionError(err) {
			return "", true, err
		}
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

var isInteractiveTerminalFunc = isInteractiveTerminal

var interactiveHostAliases = map[string]string{
	"claude code":    "claude-code",
	"克劳德代码":          "claude-code",
	"claude desktop": "claude-desktop",
	"claude 桌面":      "claude-desktop",
	"claude桌面":       "claude-desktop",
	"claude桌面版":      "claude-desktop",
	"claude 桌面版":     "claude-desktop",
	"克劳德桌面":          "claude-desktop",
	"chatgpt":        "codex",
	"deepseek":       "deepseek-harness",
	"深度求索":           "deepseek-harness",
	"gemini":         "gemini-cli",
	"gemini cli":     "gemini-cli",
	"qwen":           "qwen-code",
	"通义":             "qwen-code",
	"通义千问":           "qwen-code",
	"千问":             "qwen-code",
	"kimi":           "kimi-code",
	"月之暗面":           "kimi-code",
	"minimax":        "minimax-code",
	"海螺":             "minimax-code",
	"vs code":        "vscode",
	"copilot":        "copilot-cli",
	"copilot cli":    "copilot-cli",
	"codebuddy":      "codebuddy-code",
}

func normalizeInteractiveHostInput(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "custom", true
	}
	lower := strings.ToLower(trimmed)
	if mapped, ok := interactiveHostAliases[lower]; ok {
		return mapped, true
	}
	var b strings.Builder
	lastDash := false
	for _, r := range lower {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == ' ' || r == '.' || r == '/':
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		default:
			return "", false
		}
	}
	candidate := strings.Trim(b.String(), "-")
	if !unifiedHostIDPattern.MatchString(candidate) {
		return "", false
	}
	return candidate, true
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
	name := fs.String("name", "", "")
	modelsFlag := fs.String("models", "", "")
	if err := fs.Parse(args[1:]); err != nil || len(fs.Args()) != 0 {
		writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": action, "error_message": "Provide a valid --host <host-id> (and optional --name <profile> with --models <model-list> on auth set). Never pass API keys on the command line."})
		return errors.New("invalid auth arguments")
	}
	if *name != "" && !unifiedProfileNamePattern.MatchString(*name) {
		writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": action, "error_message": "Provide a valid --name <profile> (1-32 lowercase letters, digits, '_' or '-')."})
		return errors.New("invalid profile name")
	}
	if *modelsFlag != "" && (*name == "" || action != "set") {
		writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": action, "error_message": "--models is only supported together with auth set and --name <profile>."})
		return errors.New("invalid --models usage")
	}
	interactive := input != nil && isInteractiveTerminalFunc(input)
	var stdinReader *bufio.Reader
	if action == "set" && *host == "" && interactive {
		stdinReader = bufio.NewReader(io.LimitReader(input, 8192))
		resolvedHost := ""
		for attempt := 0; attempt < 2; attempt++ {
			if attempt == 0 {
				fmt.Fprint(os.Stderr, "Client / host ID (e.g. codex, claude-code, or custom English name; Enter for \"custom\"): ")
			} else {
				fmt.Fprint(os.Stderr, "Please use lowercase English/pinyin letters, digits, or hyphens (e.g. my-client), or press Enter for \"custom\": ")
			}
			line, readErr := stdinReader.ReadString('\n')
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "error_message": "Could not read host ID from stdin."})
				return readErr
			}
			if normalized, ok := normalizeInteractiveHostInput(line); ok {
				resolvedHost = normalized
				break
			}
			if errors.Is(readErr, io.EOF) {
				break
			}
		}
		*host = resolvedHost
	}
	if !unifiedHostIDPattern.MatchString(*host) {
		writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": action, "error_message": "Provide a valid --host <host-id> (lowercase letters, digits, hyphens). Never pass API keys on the command line."})
		return errors.New("invalid auth arguments")
	}
	path, ok := unifiedConnectionPath(*host)
	if !ok {
		writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": action, "host": *host, "error_message": "Unable to resolve a safe local connections directory."})
		return errors.New("invalid connections directory")
	}
	if *name != "" {
		scopedPath, sok := unifiedScopedConnectionPath(*host, *name)
		if !sok {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": action, "host": *host, "name": *name, "error_message": "Unable to resolve a safe local connections directory."})
			return errors.New("invalid scoped connection path")
		}
		return runScopedAuthAction(action, *host, *name, *modelsFlag, scopedPath, input, stdinReader, interactive, output)
	}
	switch action {
	case "status":
		scoped, serr := listScopedConnections(*host)
		for i := range scoped {
			clearString(&scoped[i].APIKey)
		}
		if serr != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "status", "host": *host, "configured": false, "error_message": "One or more scoped key profile files failed validation or private permission checks."})
			return serr
		}
		var scopedList []scopedProfileStatus
		for _, item := range scoped {
			p, _ := unifiedScopedConnectionPath(*host, item.Name)
			scopedList = append(scopedList, scopedProfileStatus{Name: item.Name, Models: item.Models, Configured: true, Path: p})
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			resp := map[string]any{"ok": true, "command": "auth", "action": "status", "host": *host, "configured": false, "path": path}
			if len(scopedList) > 0 {
				resp["scoped_profiles"] = scopedList
			}
			writeJSON(output, resp)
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
		resp := map[string]any{"ok": true, "command": "auth", "action": "status", "host": *host, "configured": true, "path": path, "size": info.Size()}
		if len(scopedList) > 0 {
			resp["scoped_profiles"] = scopedList
		}
		writeJSON(output, resp)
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
		if interactive {
			fmt.Fprintf(os.Stderr, "Paste your Pure Tokens API key for %s and press Enter: ", *host)
		}
		reader := stdinReader
		if reader == nil {
			reader = bufio.NewReader(io.LimitReader(input, 8192))
		}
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
			fmt.Fprintf(os.Stderr, "Saved Pure Tokens connection for --host %s (0600). You can now use Pure Tokens Skills in this client.\n", *host)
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

func runScopedAuthAction(action, host, name, modelsRaw, path string, input io.Reader, stdinReader *bufio.Reader, interactive bool, output io.Writer) error {
	switch action {
	case "status":
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			writeJSON(output, map[string]any{"ok": true, "command": "auth", "action": "status", "host": host, "name": name, "configured": false, "path": path})
			return nil
		} else if err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "status", "host": host, "name": name, "configured": false, "error_message": "Scoped key profile file could not be inspected."})
			return err
		}
		rec, err := readScopedConnectionFile(host, name, path)
		clearString(&rec.APIKey)
		if err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "status", "host": host, "name": name, "configured": false, "path": path, "error_message": "Scoped key profile exists but failed validation or private permission checks."})
			return err
		}
		writeJSON(output, map[string]any{"ok": true, "command": "auth", "action": "status", "host": host, "name": name, "configured": true, "models": rec.Models, "path": path})
		return nil
	case "clear":
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "clear", "host": host, "name": name, "error_message": "Could not remove the scoped key profile file."})
			return err
		}
		_ = os.Remove(filepath.Dir(path))
		writeJSON(output, map[string]any{"ok": true, "command": "auth", "action": "clear", "host": host, "name": name, "cleared": true, "path": path})
		return nil
	case "set":
		if strings.TrimSpace(modelsRaw) == "" {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": host, "name": name, "error_message": "Provide --models <model1,model2 or prefix*> when creating a named scoped key profile."})
			return errors.New("missing --models")
		}
		models, err := parseScopedModelPatterns(modelsRaw)
		if err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": host, "name": name, "error_message": err.Error()})
			return err
		}
		if input == nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": host, "name": name, "error_message": "Provide the Pure Tokens API key on stdin."})
			return errors.New("missing stdin")
		}
		if interactive {
			fmt.Fprintf(os.Stderr, "Paste your Pure Tokens API key for --host %s --name %s and press Enter: ", host, name)
		}
		reader := stdinReader
		if reader == nil {
			reader = bufio.NewReader(io.LimitReader(input, 8192))
		}
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": host, "name": name, "error_message": "Could not read API key from stdin."})
			return err
		}
		key := strings.TrimSpace(line)
		defer clearString(&key)
		if !validUnifiedAPIKey(key) {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": host, "name": name, "error_message": "API key must be a single non-empty printable ASCII line without spaces."})
			return errors.New("invalid api key")
		}
		connID, err := newRandomUUIDv4()
		if err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": host, "name": name, "error_message": "Could not generate connection identity."})
			return err
		}
		dir := filepath.Dir(path)
		if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": host, "name": name, "error_message": "Could not create private connections directory."})
			return err
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": host, "name": name, "error_message": "Could not create private host profile directory."})
			return err
		}
		if runtime.GOOS != "windows" {
			_ = os.Chmod(filepath.Dir(dir), 0700)
			_ = os.Chmod(dir, 0700)
		}
		payload := unifiedScopedConnection{
			Schema:       1,
			Host:         host,
			Name:         name,
			Origin:       apiOrigin + "/v1",
			Models:       models,
			APIKey:       key,
			ConnectionID: connID,
			UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
		}
		raw, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": host, "name": name, "error_message": "Could not encode scoped key profile."})
			return err
		}
		raw = append(raw, '\n')
		defer clear(raw)
		tmp, err := os.CreateTemp(dir, ".tmp-scoped-*")
		if err != nil {
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": host, "name": name, "error_message": "Could not create temporary scoped profile file."})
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
			writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": "set", "host": host, "name": name, "error_message": "Could not save scoped key profile file."})
			return err
		}
		cleanup = false
		writeJSON(output, map[string]any{"ok": true, "command": "auth", "action": "set", "host": host, "name": name, "models": models, "configured": true, "path": path})
		if interactive {
			fmt.Fprintf(os.Stderr, "Saved scoped key profile %q for --host %s (%d pattern(s), 0600).\n", name, host, len(models))
		}
		return nil
	default:
		writeJSON(output, map[string]any{"ok": false, "command": "auth", "action": action, "error_message": "Unsupported auth action; use set, clear, or status."})
		return errors.New("unsupported auth action")
	}
}
