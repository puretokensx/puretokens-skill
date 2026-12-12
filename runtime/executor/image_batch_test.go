package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func decodeBatchReceipt(t *testing.T, buf *bytes.Buffer) imageBatchReceipt {
	t.Helper()
	var res imageBatchReceipt
	if err := json.Unmarshal(buf.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode batch receipt: %v\nraw=%s", err, buf.String())
	}
	return res
}

func TestImageBatchPreflightRejectsInvalidCountsVideoAndBadItemWithZeroPosts(t *testing.T) {
	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts++
		http.Error(w, "unexpected network call", http.StatusInternalServerError)
	}))
	defer server.Close()
	svc := fixtureService(server)
	svc.host = "codex"
	outDir := t.TempDir()

	existingRec := filepath.Join(outDir, "existing.json")
	if err := os.WriteFile(existingRec, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	dupRec := filepath.Join(outDir, "dup.json")

	cases := []struct {
		name string
		body string
	}{
		{
			name: "1 item rejected",
			body: `{"items":[{"operation":"generate","model":"gpt-image-2.6","prompt":"one"}]}`,
		},
		{
			name: "5 items rejected",
			body: `{"items":[` +
				`{"operation":"generate","model":"gpt-image-2.6","prompt":"1"},` +
				`{"operation":"generate","model":"gpt-image-2.6","prompt":"2"},` +
				`{"operation":"generate","model":"gpt-image-2.6","prompt":"3"},` +
				`{"operation":"generate","model":"gpt-image-2.6","prompt":"4"},` +
				`{"operation":"generate","model":"gpt-image-2.6","prompt":"5"}` +
				`]}`,
		},
		{
			name: "video item rejected",
			body: `{"items":[` +
				`{"kind":"image","operation":"generate","model":"gpt-image-2.6","prompt":"img"},` +
				`{"kind":"video","operation":"generate","model":"MiniMax-H3","prompt":"vid"}` +
				`]}`,
		},
		{
			name: "all-or-nothing bad parameter on second item",
			body: `{"items":[` +
				`{"operation":"generate","model":"gpt-image-2.6","prompt":"valid"},` +
				`{"operation":"generate","model":"gpt-image-2.6","prompt":"bad","parameters":{"quality":"invented-quality"}}` +
				`]}`,
		},
		{
			name: "existing record_path rejected",
			body: fmt.Sprintf(`{"items":[{"operation":"generate","model":"gpt-image-2.6","prompt":"a","record_path":%q},{"operation":"generate","model":"gpt-image-2.6","prompt":"b"}]}`, existingRec),
		},
		{
			name: "duplicate record_path rejected",
			body: fmt.Sprintf(`{"items":[{"operation":"generate","model":"gpt-image-2.6","prompt":"a","record_path":%q},{"operation":"generate","model":"gpt-image-2.6","prompt":"b","record_path":%q}]}`, dupRec, dupRec),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := executeImageBatch(outDir, strings.NewReader(tc.body), false, &out, svc)
			if err == nil {
				t.Fatalf("expected error, got nil; out=%s", out.String())
			}
			res := decodeBatchReceipt(t, &out)
			if res.OK || res.BatchStatus != "failed" || res.SubmittedCount != 0 {
				t.Fatalf("expected failed preflight with 0 submitted, got %+v", res)
			}
		})
	}
	if posts != 0 {
		t.Fatalf("expected 0 network calls during preflight failures, got %d", posts)
	}
}

func TestImageBatchDryRunValidatesWithoutNetworking(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "unexpected network call", http.StatusInternalServerError)
	}))
	defer server.Close()
	svc := fixtureService(server)
	svc.host = "codex"
	reqJSON := `{"items":[` +
		`{"label":"jp","operation":"generate","model":"gpt-image-2.6","prompt":"Japanese portrait"},` +
		`{"label":"br","operation":"generate","model":"gpt-image-2.6","prompt":"Brazilian portrait"}` +
		`]}`
	var out bytes.Buffer
	if err := executeImageBatch("", strings.NewReader(reqJSON), true, &out, svc); err != nil {
		t.Fatalf("dry-run failed: %v out=%s", err, out.String())
	}
	res := decodeBatchReceipt(t, &out)
	if !res.OK || !res.DryRun || res.BatchStatus != "validated" || res.TotalItems != 2 || res.NotSubmittedCount != 2 || res.NextStep != "none" {
		t.Fatalf("unexpected dry-run receipt: %+v", res)
	}
	for i, item := range res.Items {
		if item.Status != "validated" || item.BatchIndex != i || item.Parameters["image_size"] != "1K" {
			t.Fatalf("expected validated item with profile defaults at %d, got %+v", i, item)
		}
	}
	if calls != 0 {
		t.Fatalf("dry-run made %d network calls", calls)
	}
}

func TestImageBatchSubmitsPollsAndDownloadsMultipleImagesInParallel(t *testing.T) {
	png := fixturePNG(t)
	var mu sync.Mutex
	posts := 0
	statusReads := make(map[string]int)
	downloads := make(map[string]int)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/images/generations":
			posts++
			io.WriteString(w, fmt.Sprintf(`{"id":"batch-img-%d","status":"pending"}`, posts))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/content"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/images/"), "/content")
			downloads[id]++
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/images/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/images/")
			statusReads[id]++
			io.WriteString(w, fmt.Sprintf(`{"id":%q,"status":"completed"}`, id))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := fixtureService(server)
	svc.host = "codex"
	svc.wait = func(context.Context, time.Duration) bool { return true }
	outDir := t.TempDir()
	reqJSON := `{"items":[` +
		`{"label":"first","operation":"generate","model":"gpt-image-2.6","prompt":"subject A"},` +
		`{"label":"second","operation":"generate","model":"gpt-image-2.6","prompt":"subject B"},` +
		`{"label":"third","operation":"generate","model":"gpt-image-2.6","prompt":"subject C"}` +
		`]}`

	var out bytes.Buffer
	if err := executeImageBatch(outDir, strings.NewReader(reqJSON), false, &out, svc); err != nil {
		t.Fatalf("batch failed: %v out=%s", err, out.String())
	}
	res := decodeBatchReceipt(t, &out)
	if !res.OK || res.BatchStatus != "completed" || res.TotalItems != 3 || res.SubmittedCount != 3 || res.DownloadedCount != 3 || res.PendingCount != 0 || res.FailedCount != 0 || res.NotSubmittedCount != 0 || res.NextStep != "deliver" {
		t.Fatalf("unexpected batch receipt: %+v", res)
	}
	if posts != 3 {
		t.Fatalf("expected 3 POSTs, got %d", posts)
	}
	seenRecords := make(map[string]bool)
	seenPaths := make(map[string]bool)
	for i, item := range res.Items {
		if item.BatchIndex != i || item.Status != "downloaded" || len(item.DownloadedPaths) != 1 || item.RecordPath == "" {
			t.Fatalf("unexpected item %d receipt: %+v", i, item)
		}
		if seenRecords[item.RecordPath] || seenPaths[item.DownloadedPaths[0]] {
			t.Fatalf("batch reused record or output path across items: %+v", item)
		}
		seenRecords[item.RecordPath] = true
		seenPaths[item.DownloadedPaths[0]] = true
		rec, err := loadTaskRecord(item.RecordPath)
		if err != nil || rec.TaskID == "" || rec.DownloadProofs[0].SHA256 == "" {
			t.Fatalf("expected valid saved task record with proof for item %d: err=%v rec=%+v", i, err, rec)
		}
		if _, err := os.Stat(item.DownloadedPaths[0]); err != nil {
			t.Fatalf("downloaded file missing for item %d: %v", i, err)
		}
	}
}

func TestImageBatchCircuitBreaksOn402And401WithoutSubmittingRemainingItems(t *testing.T) {
	png := fixturePNG(t)
	t.Run("402 breaks after item 1 leaving item 2 unsubmitted and item 0 downloaded", func(t *testing.T) {
		posts := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/v1/images/generations":
				posts++
				if posts == 2 {
					w.WriteHeader(http.StatusPaymentRequired)
					io.WriteString(w, `{"error":{"code":"insufficient_balance","message":"wallet empty"}}`)
					return
				}
				io.WriteString(w, fmt.Sprintf(`{"id":"cb-402-%d","status":"pending"}`, posts))
			case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/content"):
				w.Header().Set("Content-Type", "image/png")
				w.Write(png)
			case r.Method == http.MethodGet:
				io.WriteString(w, `{"id":"cb-402-1","status":"completed"}`)
			}
		}))
		defer server.Close()
		svc := fixtureService(server)
		svc.host = "codex"
		svc.wait = func(context.Context, time.Duration) bool { return true }
		reqJSON := `{"items":[` +
			`{"operation":"generate","model":"gpt-image-2.6","prompt":"one"},` +
			`{"operation":"generate","model":"gpt-image-2.6","prompt":"two"},` +
			`{"operation":"generate","model":"gpt-image-2.6","prompt":"three"}` +
			`]}`
		var out bytes.Buffer
		if err := executeImageBatch(t.TempDir(), strings.NewReader(reqJSON), false, &out, svc); err != nil {
			t.Fatalf("partial 402 batch should return nil with partial ok receipt: %v", err)
		}
		res := decodeBatchReceipt(t, &out)
		if posts != 2 {
			t.Fatalf("expected circuit break after 2 POSTs, got %d", posts)
		}
		if !res.OK || !res.CircuitBroken || res.CircuitBreakReason != "insufficient_balance" || res.BatchStatus != "partial" || res.SubmittedCount != 1 || res.DownloadedCount != 1 || res.FailedCount != 1 || res.NotSubmittedCount != 1 {
			t.Fatalf("unexpected partial 402 receipt: %+v", res)
		}
		if res.Items[0].Status != "downloaded" || res.Items[1].Status != "failed" || res.Items[2].Status != "not_submitted" || res.Items[2].SubmissionOutcome != "not_submitted" {
			t.Fatalf("unexpected item states: %+v", res.Items)
		}
	})

	t.Run("401 on item 0 stops immediately", func(t *testing.T) {
		posts := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			posts++
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, `{"error":{"code":"invalid_api_key","message":"bad key"}}`)
		}))
		defer server.Close()
		svc := fixtureService(server)
		svc.host = "codex"
		svc.wait = func(context.Context, time.Duration) bool { return true }
		reqJSON := `{"items":[` +
			`{"operation":"generate","model":"gpt-image-2.6","prompt":"one"},` +
			`{"operation":"generate","model":"gpt-image-2.6","prompt":"two"},` +
			`{"operation":"generate","model":"gpt-image-2.6","prompt":"three"}` +
			`]}`
		var out bytes.Buffer
		err := executeImageBatch(t.TempDir(), strings.NewReader(reqJSON), false, &out, svc)
		if err == nil {
			t.Fatal("expected failed batch on 401")
		}
		res := decodeBatchReceipt(t, &out)
		if posts != 1 || res.OK || !res.CircuitBroken || res.CircuitBreakReason != "authentication_failed" || res.BatchStatus != "failed" || res.NotSubmittedCount != 2 {
			t.Fatalf("unexpected 401 circuit break result: posts=%d res=%+v", posts, res)
		}
	})
}

func TestImageBatchPartialPendingProducesResumableIndependentRecords(t *testing.T) {
	png := fixturePNG(t)
	phase2 := "pending"
	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/images/generations":
			posts++
			io.WriteString(w, fmt.Sprintf(`{"id":"resumable-%d","status":"pending"}`, posts))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/images/resumable-1":
			io.WriteString(w, `{"id":"resumable-1","status":"completed"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/images/resumable-2":
			io.WriteString(w, fmt.Sprintf(`{"id":"resumable-2","status":%q}`, phase2))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/content"):
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		}
	}))
	defer server.Close()

	svc := fixtureService(server)
	svc.host = "codex"
	svc.wait = func(context.Context, time.Duration) bool { return true }
	outDir := t.TempDir()
	reqJSON := `{"items":[` +
		`{"label":"fast","operation":"generate","model":"gpt-image-2.6","prompt":"fast one"},` +
		`{"label":"slow","operation":"generate","model":"gpt-image-2.6","prompt":"slow one"}` +
		`]}`
	var out bytes.Buffer
	if err := executeImageBatch(outDir, strings.NewReader(reqJSON), false, &out, svc); err != nil {
		t.Fatalf("partial pending batch failed: %v out=%s", err, out.String())
	}
	res := decodeBatchReceipt(t, &out)
	if !res.OK || res.BatchStatus != "partial" || res.DownloadedCount != 1 || res.PendingCount != 1 || res.NextStep != "partial_deliver_and_resume" {
		t.Fatalf("unexpected partial pending receipt: %+v", res)
	}
	slowItem := res.Items[1]
	joinedCmd := strings.Join(slowItem.NextCommand, " ")
	if slowItem.Status != "pending" || !strings.Contains(joinedCmd, "resume") || !strings.Contains(joinedCmd, slowItem.RecordPath) {
		t.Fatalf("expected resumable pending item with next_command, got %+v", slowItem)
	}
	rec, err := loadTaskRecord(slowItem.RecordPath)
	if err != nil || rec.WaitWindowsCompleted != 1 {
		t.Fatalf("expected WaitWindowsCompleted=1 in item 1 record, got err=%v rec=%+v", err, rec)
	}

	phase2 = "completed"
	out.Reset()
	if err := executeUnifiedResume(slowItem.RecordPath, outDir, &out, svc); err != nil {
		t.Fatalf("resume on pending batch item failed: %v out=%s", err, out.String())
	}
	resumed := decodeReceipt(t, &out)
	if !resumed.OK || resumed.NextStep != "deliver" || len(resumed.DownloadedPaths) != 1 || posts != 2 {
		t.Fatalf("unexpected unified resume result: posts=%d res=%+v", posts, resumed)
	}
}

func TestImageBatchReceiptNeverLeaksPromptsOrCredentials(t *testing.T) {
	png := fixturePNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			io.WriteString(w, `{"id":"leak-check-task","status":"completed"}`)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/content"):
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		}
	}))
	defer server.Close()
	svc := fixtureService(server)
	svc.host = "codex"
	svc.token = "sk-secret-bearer-token-never-leak"
	outDir := t.TempDir()
	secretPromptA := "SECRET_PROMPT_ALPHA_DO_NOT_LEAK"
	secretPromptB := "SECRET_PROMPT_BETA_DO_NOT_LEAK"
	reqJSON := fmt.Sprintf(`{"items":[{"operation":"generate","model":"gpt-image-2.6","prompt":%q},{"operation":"generate","model":"gpt-image-2.6","prompt":%q}]}`, secretPromptA, secretPromptB)
	var out bytes.Buffer
	if err := executeImageBatch(outDir, strings.NewReader(reqJSON), false, &out, svc); err != nil {
		t.Fatalf("batch failed: %v", err)
	}
	raw := out.String()
	for _, needle := range []string{secretPromptA, secretPromptB, svc.token} {
		if strings.Contains(raw, needle) {
			t.Fatalf("batch receipt leaked %q: %s", needle, raw)
		}
	}
	res := decodeBatchReceipt(t, &out)
	for _, item := range res.Items {
		recBytes, err := os.ReadFile(item.RecordPath)
		if err != nil {
			t.Fatal(err)
		}
		for _, needle := range []string{secretPromptA, secretPromptB, svc.token} {
			if strings.Contains(string(recBytes), needle) {
				t.Fatalf("task record %s leaked %q", item.RecordPath, needle)
			}
		}
	}
}
