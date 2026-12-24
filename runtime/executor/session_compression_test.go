package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runSessionCompressionTest(t *testing.T, request []byte, thresholdMB int, wantOutput bool) (sessionCompressionReport, []byte) {
	t.Helper()
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "session.json")
	outputPath := filepath.Join(dir, "compact.json")
	if err := os.WriteFile(inputPath, request, 0600); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	args := []string{"session-compress", "--request", inputPath, "--output", outputPath, "--threshold-mb", string(rune('0' + thresholdMB))}
	// The test thresholds are single digit MiB values. Keep argument creation
	// explicit so the command path is exercised exactly as a host would call it.
	args[len(args)-1] = formatInt(thresholdMB)
	err := run(args, nil, &stdout)
	if wantOutput && err != nil {
		t.Fatalf("session compression failed: %v, receipt=%s", err, stdout.String())
	}
	var report sessionCompressionReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid report %q: %v", stdout.String(), err)
	}
	body, _ := os.ReadFile(outputPath)
	return report, body
}

func formatInt(value int) string {
	if value == 0 {
		return "0"
	}
	var out [20]byte
	i := len(out)
	for value > 0 {
		i--
		out[i] = byte('0' + value%10)
		value /= 10
	}
	return string(out[i:])
}

func TestSessionCompressionCopiesPayloadUnderThreshold(t *testing.T) {
	request := []byte(`{"messages":[{"role":"user","content":"keep exact bytes"}]}`)
	report, body := runSessionCompressionTest(t, request, 1, true)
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
	report, body := runSessionCompressionTest(t, request, 50, true)
	if report.CompressionApplied || report.OutputBytes != int64(len(request)) || !bytes.Equal(body, request) {
		t.Fatalf("49 MiB snapshot should remain byte-identical: %+v", report)
	}
}

func TestSessionCompressionCompactsMediaHistoryAndRedactsSecrets(t *testing.T) {
	blob := "data:image/png;base64," + strings.Repeat("A", 2<<20)
	messages := make([]map[string]any, 0, 40)
	for i := 0; i < 40; i++ {
		messages = append(messages, map[string]any{
			"id":      formatInt(i),
			"role":    "tool",
			"content": strings.Repeat("old tool output ", 80<<10),
			"image":   blob,
		})
	}
	messages[len(messages)-1] = map[string]any{
		"id":      "latest",
		"role":    "user",
		"content": "继续保持角色和场景一致，完成当前画面。",
	}
	payload, err := json.Marshal(map[string]any{
		"messages": messages,
		"api_key":  "do-not-persist",
		"metadata": map[string]any{"authorization": "Bearer secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	report, body := runSessionCompressionTest(t, payload, 1, true)
	if !report.CompressionApplied || report.BinaryReferences == 0 || report.MessagesOmitted == 0 || report.SensitiveFieldsRemoved == 0 {
		t.Fatalf("expected compaction evidence, got %+v", report)
	}
	if len(body) >= 1<<20 {
		t.Fatalf("compacted payload remains above test threshold: %d", len(body))
	}
	text := string(body)
	for _, forbidden := range []string{"do-not-persist", "Bearer secret", "data:image/png;base64"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("sensitive or binary content leaked into compact snapshot: %s", forbidden)
		}
	}
	if !strings.Contains(text, "继续保持角色和场景一致") {
		t.Fatalf("latest user decision was not retained")
	}
}

func TestSessionCompressionDeduplicatesBinaryReferences(t *testing.T) {
	blob := "data:image/png;base64," + strings.Repeat("B", 8192)
	payload, _ := json.Marshal(map[string]any{"messages": []any{
		map[string]any{"role": "user", "content": map[string]any{"image": blob}},
		map[string]any{"role": "assistant", "content": map[string]any{"image": blob}},
	}})
	var c sessionCompactor
	c.seen = make(map[string]struct{})
	value := decodeJSONForSessionTest(t, payload)
	compact := compactSessionValue(value, "", "", &c)
	if c.binaryReferences != 1 || c.duplicateReferences != 1 {
		t.Fatalf("unexpected reference counts: %+v", c)
	}
	encoded, _ := json.Marshal(compact)
	if strings.Count(string(encoded), "asset_reference") != 1 || strings.Count(string(encoded), "duplicate_reference") != 1 {
		t.Fatalf("deduplication markers missing: %s", encoded)
	}
}

func TestSessionCompressionRefusesPayloadThatCannotFit(t *testing.T) {
	values := make([]string, 0, 220000)
	for i := 0; i < cap(values); i++ {
		values = append(values, formatInt(i)+"-stable-value")
	}
	payload, _ := json.Marshal(map[string]any{"values": values})
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "session.json")
	outputPath := filepath.Join(dir, "compact.json")
	if err := os.WriteFile(inputPath, payload, 0600); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	err := run([]string{"session-compress", "--request", inputPath, "--output", outputPath, "--threshold-mb", "1"}, nil, &stdout)
	if err == nil {
		t.Fatal("expected oversized compact snapshot to stop safely")
	}
	var report sessionCompressionReport
	if json.Unmarshal(stdout.Bytes(), &report) != nil || report.LocalErrorCode != "session_payload_still_too_large" {
		t.Fatalf("unexpected failure receipt: %s", stdout.String())
	}
	if _, statErr := os.Stat(outputPath); !os.IsNotExist(statErr) {
		t.Fatalf("oversized snapshot should not be written")
	}
}

func decodeJSONForSessionTest(t *testing.T, payload []byte) any {
	t.Helper()
	var value any
	if err := json.Unmarshal(payload, &value); err != nil {
		t.Fatal(err)
	}
	return value
}
