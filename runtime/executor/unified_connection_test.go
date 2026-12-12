package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUnifiedSwitchConnectionValidAndIsolation(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PURETOKENS_HOME", root)
	connDir := filepath.Join(root, "connections")
	if err := os.MkdirAll(connDir, 0700); err != nil {
		t.Fatal(err)
	}
	codexFile := filepath.Join(connDir, "codex.json")
	payload := `{"schema":1,"host":"codex","origin":"https://api.puretokensx.com/v1","api_key":"sk-unified-fixture-key","connection_id":"12345678-1234-1234-1234-123456789abc"}`
	if err := os.WriteFile(codexFile, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}

	token, handled, err := tryUnifiedSwitchConnection("codex")
	if err != nil || !handled || token != "sk-unified-fixture-key" {
		t.Fatalf("expected valid unified connection, got token=%q handled=%v err=%v", token, handled, err)
	}

	// Absent host must not borrow codex's file and must fall through (handled=false).
	token, handled, err = tryUnifiedSwitchConnection("zcode")
	if err != nil || handled || token != "" {
		t.Fatalf("missing unified file must fall through, got token=%q handled=%v err=%v", token, handled, err)
	}

	// Mismatched host inside file must fail closed (handled=true, err!=nil).
	zcodeFile := filepath.Join(connDir, "zcode.json")
	if err := os.WriteFile(zcodeFile, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	if _, handled, err := tryUnifiedSwitchConnection("zcode"); !handled || err == nil {
		t.Fatalf("expected fail-closed on host mismatch, got handled=%v err=%v", handled, err)
	}

	// Third-party origin must fail closed.
	badOrigin := filepath.Join(connDir, "opencode.json")
	if err := os.WriteFile(badOrigin, []byte(`{"schema":1,"host":"opencode","origin":"https://evil.example/v1","api_key":"sk-x"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, handled, err := tryUnifiedSwitchConnection("opencode"); !handled || err == nil {
		t.Fatalf("expected fail-closed on non-Pure-Tokens origin, got handled=%v err=%v", handled, err)
	}

	// World-readable file on POSIX must fail closed.
	if runtime.GOOS != "windows" {
		openFile := filepath.Join(connDir, "deepseek-harness.json")
		if err := os.WriteFile(openFile, []byte(`{"schema":1,"host":"deepseek-harness","origin":"https://api.puretokensx.com/v1","api_key":"sk-x"}`), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(openFile, 0644); err != nil {
			t.Fatal(err)
		}
		if _, handled, err := tryUnifiedSwitchConnection("deepseek-harness"); !handled || err == nil {
			t.Fatalf("expected fail-closed on group/world-readable file, got handled=%v err=%v", handled, err)
		}
	}
}

func TestUnifiedAuthCLIAndNativeConfigPrecedence(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PURETOKENS_HOME", root)

	// 1. User creates credential locally via `auth set` (never echoing key).
	var out bytes.Buffer
	if err := run([]string{"auth", "set", "--host", "codex"}, strings.NewReader("sk-user-created-key\n"), &out); err != nil {
		t.Fatalf("auth set failed: %v out=%s", err, out.String())
	}
	if strings.Contains(out.String(), "sk-user-created-key") {
		t.Fatal("auth set leaked API key in stdout")
	}
	var statusResp map[string]any
	out.Reset()
	if err := run([]string{"auth", "status", "--host", "codex"}, nil, &out); err != nil {
		t.Fatalf("auth status failed: %v out=%s", err, out.String())
	}
	if json.Unmarshal(out.Bytes(), &statusResp) != nil || statusResp["configured"] != true {
		t.Fatalf("unexpected auth status: %s", out.String())
	}

	// 2. Without native Codex config, resolveCredential falls back to unified file.
	emptyCodex := filepath.Join(root, "codex-empty")
	if err := os.MkdirAll(emptyCodex, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", emptyCodex)
	token, err := credentialForHost("codex")
	if err != nil || token != "sk-user-created-key" {
		t.Fatalf("expected unified fallback when native config missing, got token=%q err=%v", token, err)
	}

	// 3. When user edits native Codex config (manual or CC Switch), native config takes precedence over unified file!
	nativeCodex := filepath.Join(root, "codex-native")
	if err := os.MkdirAll(nativeCodex, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nativeCodex, "config.toml"), []byte("model_provider = 'manual'\n[model_providers.manual]\nbase_url = 'https://api.puretokensx.com/v1'\nexperimental_bearer_token = 'sk-manual-live-key'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", nativeCodex)
	token, err = credentialForHost("codex")
	if err != nil || token != "sk-manual-live-key" {
		t.Fatalf("expected live native config to beat stale unified file, got token=%q err=%v", token, err)
	}

	// 4. When user switches native Codex config to a third-party provider, unified file must NOT shadow it!
	if err := os.WriteFile(filepath.Join(nativeCodex, "config.toml"), []byte("model_provider = 'other'\n[model_providers.other]\nbase_url = 'https://api.openai.com/v1'\nexperimental_bearer_token = 'sk-other'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := credentialForHost("codex"); err == nil {
		t.Fatal("stale unified file shadowed a non-Pure-Tokens native host config")
	}

	// 5. Clearing unified credential succeeds cleanly.
	out.Reset()
	if err := run([]string{"auth", "clear", "--host", "codex"}, nil, &out); err != nil {
		t.Fatalf("auth clear failed: %v out=%s", err, out.String())
	}
	if _, handled, _ := tryUnifiedSwitchConnection("codex"); handled {
		t.Fatal("unified file remained after auth clear")
	}
}

func TestInteractiveAuthSetPromptsAndNormalizesHost(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "custom", true},
		{"   ", "custom", true},
		{"Claude 桌面版", "claude-desktop", true},
		{"通义千问", "qwen-code", true},
		{"My Custom_Client", "my-custom-client", true},
		{"VS Code", "vscode", true},
		{"我的自研助手", "", false},
	}
	for _, tc := range cases {
		got, ok := normalizeInteractiveHostInput(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("normalizeInteractiveHostInput(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PURETOKENS_HOME", root)

	prevInteractive := isInteractiveTerminalFunc
	isInteractiveTerminalFunc = func(io.Reader) bool { return true }
	t.Cleanup(func() { isInteractiveTerminalFunc = prevInteractive })

	// 1. Interactive `auth set` without --host maps Chinese alias "Claude 桌面版" -> "claude-desktop".
	var out bytes.Buffer
	if err := run([]string{"auth", "set"}, strings.NewReader("Claude 桌面版\nsk-interactive-key\n"), &out); err != nil {
		t.Fatalf("interactive auth set failed: %v out=%s", err, out.String())
	}
	var resp map[string]any
	if json.Unmarshal(out.Bytes(), &resp) != nil || resp["host"] != "claude-desktop" || resp["configured"] != true {
		t.Fatalf("unexpected interactive response: %s", out.String())
	}
	if strings.Contains(out.String(), "sk-interactive-key") {
		t.Fatal("interactive auth set leaked key")
	}

	// 2. Unmapped Chinese re-prompts once, then pressing Enter defaults to "custom".
	out.Reset()
	if err := run([]string{"auth", "set"}, strings.NewReader("我的助手\n\nsk-custom-key\n"), &out); err != nil {
		t.Fatalf("interactive fallback to custom failed: %v out=%s", err, out.String())
	}
	resp = nil
	if json.Unmarshal(out.Bytes(), &resp) != nil || resp["host"] != "custom" || resp["configured"] != true {
		t.Fatalf("unexpected custom host response: %s", out.String())
	}

	// 3. Non-interactive `auth set` without --host still fails closed.
	isInteractiveTerminalFunc = func(io.Reader) bool { return false }
	out.Reset()
	if err := run([]string{"auth", "set"}, strings.NewReader("sk-no-host\n"), &out); err == nil {
		t.Fatalf("expected non-interactive auth set without --host to fail, out=%s", out.String())
	}
}
