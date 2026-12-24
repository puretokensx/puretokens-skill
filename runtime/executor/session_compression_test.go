package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func runSessionCompressionTest(t *testing.T, request []byte, thresholdMB int) (sessionCompressionReport, []byte) {
	t.Helper()
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "session.json")
	outputPath := filepath.Join(dir, "compact.json")
	if err := os.WriteFile(inputPath, request, 0600); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	args := []string{"session-compress", "--request", inputPath, "--output", outputPath, "--threshold-mb", strconv.Itoa(thresholdMB)}
	err := run(args, nil, &stdout)
	if err != nil {
		t.Fatalf("session compression failed: %v, receipt=%s", err, stdout.String())
	}
	var report sessionCompressionReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid report %q: %v", stdout.String(), err)
	}
	body, _ := os.ReadFile(outputPath)
	return report, body
}

func TestSessionCompressionCopiesPayloadUnderThreshold(t *testing.T) {
	request := []byte(`{"messages":[{"role":"user","content":"keep exact bytes"}]}`)
	report, body := runSessionCompressionTest(t, request, 1)
	if report.CompressionApplied || report.InputBytes != int64(len(request)) || string(body) != string(request) {
		t.Fatalf("unexpected under-threshold result %+v body=%q", report, body)
	}
}

func TestSessionCompressionLeaves49MiBSnapshotByteIdentical(t *testing.T) {
	request, err := json.Marshal(map[string]any{"messages": []any{
		map[string]any{"role": "user", "content": strings.Repeat("x", 49<<20)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	report, body := runSessionCompressionTest(t, request, 50)
	if report.CompressionApplied || report.OutputBytes != int64(len(request)) || !bytes.Equal(body, request) {
		t.Fatalf("49 MiB snapshot should remain byte-identical: %+v", report)
	}
}

func TestSessionCompressionPreservesEveryToken(t *testing.T) {
	const head = `{"messages":[{"role":"system","content":"keep  all\n\"rules\""},`
	const tail = `{"role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,AA=="},{"type":"text","text":"保留  原文"}]}],"x":1e-30,"x":9007199254740993}`
	compact := head + strings.Repeat(`{"role":"tool","content":"unchanged"},`, 40) + tail
	raw := []byte(strings.Repeat(" ", 1<<20) + compact)
	report, body := runSessionCompressionTest(t, raw, 1)
	if !report.CompressionApplied || report.CompressionMode != "json_whitespace" || !report.OriginalPreserved || string(body) != compact {
		t.Fatalf("session payload changed: %+v", report)
	}
}

func TestSessionCompressionStrictThreshold(t *testing.T) {
	exact := []byte(strings.Repeat(" ", (1<<20)-2) + "{}")
	report, body := runSessionCompressionTest(t, exact, 1)
	if report.CompressionApplied || !bytes.Equal(body, exact) {
		t.Fatal("threshold must be strictly exceeded")
	}
}

func TestSessionCompressionNeverDeletesInputOrOverwritesOutput(t *testing.T) {
	for _, tc := range []struct{ raw, code string }{
		{`{"messages":[]}`, ""},
		{`{"missing":`, "session_payload_invalid"},
		{`{"a":[{"api\u005fkey":"private-value"}]}`, "session_sensitive_fields"},
		{`{"messages":["` + strings.Repeat("x", 1<<20) + `"]}`, "session_payload_still_too_large"},
		{`{"keep":"private-value"}`, "session_snapshot_write_failed"},
	} {
		input := writeFixture(t, "input.json", tc.raw)
		dest := filepath.Join(t.TempDir(), "out.json")
		if tc.code == "session_snapshot_write_failed" {
			if err := os.WriteFile(dest, []byte("existing"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		var out bytes.Buffer
		err := run([]string{"session-compress", "--threshold-mb", "1", "--request", input, "--output", dest, "--delete-request"}, nil, &out)
		var report sessionCompressionReport
		if (err != nil) != (tc.code != "") || json.Unmarshal(out.Bytes(), &report) != nil || report.LocalErrorCode != tc.code || !report.OriginalPreserved || strings.Contains(out.String(), "private-value") {
			t.Fatalf("unsafe receipt %s", out.String())
		}
		if data, e := os.ReadFile(input); e != nil || string(data) != tc.raw {
			t.Fatal("source was altered")
		}
		data, e := os.ReadFile(dest)
		switch tc.code {
		case "":
			if e != nil || string(data) != tc.raw {
				t.Fatal("missing output")
			}
		case "session_snapshot_write_failed":
			if e != nil || string(data) != "existing" {
				t.Fatal("existing output altered")
			}
		default:
			if !os.IsNotExist(e) {
				t.Fatal("unexpected replacement")
			}
		}
	}
}
