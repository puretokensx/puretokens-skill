package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeleteRequestFlagRemovesRegularFile(t *testing.T) {
	dir := t.TempDir()
	reqPath := filepath.Join(dir, "req.json")
	if err := os.WriteFile(reqPath, []byte(`{"kind":"image","operation":"generate","model":"gpt-image-2.6","prompt":"sunset"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	_ = run([]string{"image", "--host", "codex", "--request", reqPath, "--dry-run", "--delete-request"}, strings.NewReader(""), &out)
	if _, err := os.Stat(reqPath); !os.IsNotExist(err) {
		t.Fatalf("expected request file %s to be deleted, stat err=%v", reqPath, err)
	}
}

func TestDeleteRequestWithoutRequestFileFailsValidation(t *testing.T) {
	var out bytes.Buffer
	err := run([]string{"image", "--host", "codex", "--delete-request"}, strings.NewReader(`{}`), &out)
	if err == nil {
		t.Fatal("expected error when --delete-request is used without --request")
	}
	if !strings.Contains(out.String(), `"validation"`) {
		t.Fatalf("expected validation failure receipt, got %s", out.String())
	}
}

func TestDeleteRequestDoesNotRemoveSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	link := filepath.Join(dir, "link.json")
	if err := os.WriteFile(target, []byte(`{"kind":"image","operation":"generate","model":"gpt-image-2.6","prompt":"sunset"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	var out bytes.Buffer
	_ = run([]string{"image", "--host", "codex", "--request", link, "--dry-run", "--delete-request"}, strings.NewReader(""), &out)
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("expected symlink to remain untouched, got %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("expected target file to remain untouched, got %v", err)
	}
}

func TestReadDefaultHostFromFile(t *testing.T) {
	dir := t.TempDir()
	validPath := filepath.Join(dir, "runtime.json")
	if err := os.WriteFile(validPath, []byte(`{"schemaVersion":1,"name":"puretokens-api-executor","version":"1.0.13","platform":"darwin-arm64","defaultHost":"opencode"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readDefaultHostFromFile(validPath); got != "opencode" {
		t.Fatalf("expected opencode, got %q", got)
	}

	invalidPath := filepath.Join(dir, "invalid.json")
	if err := os.WriteFile(invalidPath, []byte(`{"defaultHost":"../evil"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readDefaultHostFromFile(invalidPath); got != "" {
		t.Fatalf("expected empty for invalid defaultHost, got %q", got)
	}

	emptyPath := filepath.Join(dir, "shared.json")
	if err := os.WriteFile(emptyPath, []byte(`{"schemaVersion":1,"name":"puretokens-api-executor","version":"1.0.13"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readDefaultHostFromFile(emptyPath); got != "" {
		t.Fatalf("expected empty when defaultHost absent, got %q", got)
	}
}

func TestRunUsesDefaultHostFallbackWhenHostOmitted(t *testing.T) {
	previous := defaultHostLookup
	defaultHostLookup = func() string { return "opencode" }
	defer func() { defaultHostLookup = previous }()

	var out bytes.Buffer
	_ = run([]string{"image", "--dry-run"}, strings.NewReader(`{"kind":"image","operation":"generate","model":"gpt-image-2.6","prompt":"sunset"}`), &out)
	if strings.Contains(out.String(), "Identify the current host") {
		t.Fatalf("expected defaultHost fallback to satisfy host requirement, got %s", out.String())
	}
}
