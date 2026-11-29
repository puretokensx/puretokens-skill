package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestRecordedReceiptsEmitNextCommandAndAfterHandoffCommand(t *testing.T) {
	png := fixturePNG(t)
	phase := "pending"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			io.WriteString(w, `{"id":"paid-task","status":"pending"}`)
		case r.URL.Path == "/v1/images/paid-task/content":
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		default:
			io.WriteString(w, `{"id":"paid-task","status":"`+phase+`"}`)
		}
	}))
	defer server.Close()
	svc := fixtureService(server)
	svc.host = "codex"
	svc.wait = func(context.Context, time.Duration) bool { return true }
	dir := t.TempDir()
	recordPath := filepath.Join(dir, "task.json")
	var out bytes.Buffer

	if err := executeRecordedTask("submit", recordPath, taskRequest{Kind: "image", Operation: "generate", Model: "fixture-model", Prompt: "fixture"}, 0, "", &out, svc); err != nil {
		t.Fatal(err)
	}
	submitted := decodeReceipt(t, &out)
	exe := executorCommandPath()
	wantResume := []string{exe, "resume", "--host", "codex", "--record", recordPath}
	if submitted.NextStep != "wait" || !reflect.DeepEqual(submitted.NextCommand, wantResume) || submitted.AfterHandoffCommand != nil {
		t.Fatalf("unexpected submit next_command: %+v", submitted)
	}

	phase = "completed"
	out.Reset()
	if err := executeRecordedTask("resume", recordPath, taskRequest{}, 0, "", &out, svc); err != nil {
		t.Fatal(err)
	}
	completed := decodeReceipt(t, &out)
	wantContent := []string{exe, "content", "--host", "codex", "--record", recordPath, "--index", "0", "--output-dir", dir}
	if completed.NextStep != "content" || !reflect.DeepEqual(completed.NextCommand, wantContent) {
		t.Fatalf("unexpected completed next_command: %+v", completed)
	}

	out.Reset()
	if err := executeRecordedTask("content", recordPath, taskRequest{}, 0, dir, &out, svc); err != nil {
		t.Fatal(err)
	}
	downloaded := decodeReceipt(t, &out)
	if downloaded.NextStep != "deliver" || downloaded.NextCommand != nil || downloaded.AfterHandoffCommand != nil {
		t.Fatalf("unexpected deliver commands: %+v", downloaded)
	}

	out.Reset()
	if err := executeRecordedTask("delivered", recordPath, taskRequest{}, 0, "", &out, svc); err != nil {
		t.Fatal(err)
	}
	done := decodeReceipt(t, &out)
	if done.NextStep != "done" || done.NextCommand != nil || done.AfterHandoffCommand != nil {
		t.Fatalf("done receipt emitted extra command: %+v", done)
	}
}

func TestUnrecordedReceiptsEmitSameTaskNextRequestWithoutPrompt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			io.WriteString(w, `{"id":"paid-task","status":"pending"}`)
			return
		}
		io.WriteString(w, `{"id":"paid-task","status":"completed"}`)
	}))
	defer server.Close()
	svc := fixtureService(server)
	svc.wait = func(context.Context, time.Duration) bool { return true }
	var out bytes.Buffer
	if err := executePreparedTask(&out, svc, taskRequest{Kind: "image", Operation: "generate", Model: "fixture-model", Prompt: "do-not-echo", RequestedCount: 1}); err != nil {
		t.Fatal(err)
	}
	submitted := decodeReceipt(t, &out)
	if submitted.NextRequest == nil || submitted.NextRequest["task_id"] != "paid-task" || submitted.NextRequest["prompt"] != nil {
		t.Fatalf("unexpected unrecorded next_request: %+v", submitted.NextRequest)
	}
}

func TestInterruptedWaitPreservesBudgetAndReleasesRecordLock(t *testing.T) {
	posts, gets := 0, 0
	cancelCtx, cancelNow := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts++
		} else {
			gets++
		}
		io.WriteString(w, `{"id":"paid-task","status":"pending"}`)
	}))
	defer server.Close()
	dir := t.TempDir()
	recordPath := filepath.Join(dir, "task.json")
	svc := fixtureService(server)
	svc.host = "claude-code"
	var out bytes.Buffer
	if err := executeRecordedTask("submit", recordPath, taskRequest{Kind: "image", Operation: "generate", Model: "fixture-model", Prompt: "fixture"}, 0, "", &out, svc); err != nil {
		t.Fatal(err)
	}

	// Simulate an external signal arriving during the first wait window.
	interruptedSvc := fixtureService(server)
	interruptedSvc.host = "claude-code"
	interruptedSvc.parentCtx = cancelCtx
	interruptedSvc.wait = func(ctx context.Context, _ time.Duration) bool {
		cancelNow()
		return ctx.Err() == nil
	}
	out.Reset()
	err := executeRecordedTask("resume", recordPath, taskRequest{}, 0, "", &out, interruptedSvc)
	interrupted := decodeReceipt(t, &out)
	if err == nil || interrupted.OK || interrupted.LocalErrorCode != "api_request_cancelled" || interrupted.WaitWindowsCompleted != 0 {
		t.Fatalf("interrupted wait misclassified: %+v err=%v", interrupted, err)
	}
	saved, err := loadTaskRecord(recordPath)
	if err != nil || saved.WaitWindowsCompleted != 0 || saved.TaskID != "paid-task" {
		t.Fatalf("record corrupted after interruption: %+v err=%v", saved, err)
	}

	// Next resume must succeed immediately without .lock contention or resubmission.
	resumedSvc := fixtureService(server)
	resumedSvc.host = "claude-code"
	resumedSvc.wait = func(context.Context, time.Duration) bool { return true }
	out.Reset()
	if err := executeRecordedTask("resume", recordPath, taskRequest{}, 0, "", &out, resumedSvc); err != nil {
		t.Fatalf("resume failed after interrupted wait: %v", err)
	}
	resumed := decodeReceipt(t, &out)
	if !resumed.OK || resumed.WaitWindowsCompleted != 1 || posts != 1 || gets != 30 {
		t.Fatalf("unexpected resume after interruption: %+v posts=%d gets=%d", resumed, posts, gets)
	}
}

func TestDeliveryMethodsRecordHonestTierAndRejectInvalidMethod(t *testing.T) {
	png := fixturePNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			io.WriteString(w, `{"id":"paid-task","status":"completed"}`)
		case r.URL.Path == "/v1/images/paid-task/content":
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		default:
			io.WriteString(w, `{"id":"paid-task","status":"completed"}`)
		}
	}))
	defer server.Close()
	svc := fixtureService(server)
	svc.host = "claude-code"
	dir := t.TempDir()
	recordPath := filepath.Join(dir, "task.json")
	var out bytes.Buffer

	if err := executeRecordedTask("submit", recordPath, taskRequest{Kind: "image", Operation: "generate", Model: "fixture-model", Prompt: "fixture", RequestedCount: 1}, 0, "", &out, svc); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := executeRecordedTask("content", recordPath, taskRequest{}, 0, dir, &out, svc); err != nil {
		t.Fatal(err)
	}

	// Reject omitted --method, unsupported --method, or --method on non-delivered commands.
	out.Reset()
	if err := run([]string{"delivered", "--host", "claude-code", "--record", recordPath, "--index", "0"}, nil, &out); err == nil {
		t.Fatal("accepted delivered without explicit --method")
	}
	out.Reset()
	if err := run([]string{"delivered", "--host", "claude-code", "--record", recordPath, "--index", "0", "--method", "faked"}, nil, &out); err == nil {
		t.Fatal("accepted unsupported delivery method")
	}
	out.Reset()
	if err := run([]string{"resume", "--host", "claude-code", "--record", recordPath, "--method", "path_presented"}, nil, &out); err == nil {
		t.Fatal("accepted --method on resume")
	}

	// Record honest path_presented tier.
	out.Reset()
	if err := run([]string{"delivered", "--host", "claude-code", "--record", recordPath, "--index", "0", "--method", "path_presented"}, nil, &out); err != nil {
		t.Fatalf("delivered with path_presented failed: %v", err)
	}
	acknowledged := decodeReceipt(t, &out)
	if !acknowledged.OK || acknowledged.DeliveryStatus != "delivered" || acknowledged.DeliveryMethod != "path_presented" || acknowledged.DeliveryMethods[0] != "path_presented" {
		t.Fatalf("unexpected delivery method receipt: %+v", acknowledged)
	}
	saved, err := loadTaskRecord(recordPath)
	if err != nil || saved.DeliveryMethods[0] != "path_presented" {
		t.Fatalf("delivery method not persisted: %+v err=%v", saved, err)
	}
}

func TestVideoTypicalDurationAndOptInExtendedWaitWindows(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"id":"video-task","status":"pending"}`)
	}))
	defer server.Close()
	svc := fixtureService(server)
	svc.host = "codex"
	svc.wait = func(context.Context, time.Duration) bool { return true }
	dir := t.TempDir()

	// Default video wait budget preserves ~10 min across 90s windows (7 windows).
	conservativeRecord := filepath.Join(dir, "conservative.json")
	var out bytes.Buffer
	if err := executeRecordedTask("submit", conservativeRecord, taskRequest{Kind: "video", Operation: "generate", Model: "MiniMax-H3", Prompt: "ocean waves"}, 0, "", &out, svc); err != nil {
		t.Fatal(err)
	}
	sub := decodeReceipt(t, &out)
	if sub.TypicalDurationSecs != 240 || sub.RetryNotBefore == "" {
		t.Fatalf("expected video typical_duration_seconds=240 and initial retry_not_before, got %+v", sub)
	}
	for w := 1; w <= defaultVideoAutoWaitWindows; w++ {
		out.Reset()
		if err := executeRecordedTask("resume", conservativeRecord, taskRequest{}, 0, "", &out, svc); err != nil {
			t.Fatal(err)
		}
	}
	conservativeEnd := decodeReceipt(t, &out)
	if conservativeEnd.NextStep != "await_user" || conservativeEnd.WaitWindowsCompleted != defaultVideoAutoWaitWindows {
		t.Fatalf("default video budget did not stop at %d windows: %+v", defaultVideoAutoWaitWindows, conservativeEnd)
	}

	// Explicit wait_until_complete=true on MiniMax-H3 (240s -> 8 windows): continues past default 7 and stops at window 8.
	extendedRecord := filepath.Join(dir, "extended.json")
	out.Reset()
	if err := executeRecordedTask("submit", extendedRecord, taskRequest{
		Kind: "video", Operation: "generate", Model: "MiniMax-H3", Prompt: "ocean waves",
		Poll: &pollRequest{WaitUntilComplete: true},
	}, 0, "", &out, svc); err != nil {
		t.Fatal(err)
	}
	for w := 1; w <= 8; w++ {
		out.Reset()
		if err := executeRecordedTask("resume", extendedRecord, taskRequest{}, 0, "", &out, svc); err != nil {
			t.Fatal(err)
		}
		res := decodeReceipt(t, &out)
		wantNext := "wait"
		if w == 8 {
			wantNext = "await_user"
		}
		if res.NextStep != wantNext || res.WaitWindowsCompleted != w {
			t.Fatalf("extended window %d mismatch: %+v", w, res)
		}
	}

	// Reject wait_until_complete on image requests.
	if err := validateTaskRequest(taskRequest{Kind: "image", Operation: "generate", Model: "gpt-image-2.6", Prompt: "x", Poll: &pollRequest{WaitUntilComplete: true}}); err == nil {
		t.Fatal("accepted wait_until_complete on image")
	}
}


