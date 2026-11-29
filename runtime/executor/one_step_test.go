package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOneStepImageSubmitsWaitsAndDownloadsInSingleCall(t *testing.T) {
	png := fixturePNG(t)
	posts, gets, downloads := 0, 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			posts++
			io.WriteString(w, `{"id":"one-step-img","status":"pending"}`)
		case r.URL.Path == "/v1/images/one-step-img/content":
			downloads++
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		default:
			gets++
			io.WriteString(w, `{"id":"one-step-img","status":"completed"}`)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	svc := fixtureService(server)
	svc.host = "codex"
	svc.wait = func(context.Context, time.Duration) bool { return true }

	var out bytes.Buffer
	err := executeOneStepMedia("image", "", dir, taskRequest{
		Operation: "generate",
		Model:     "fixture-model",
		Prompt:    "a sunlit desk",
	}, false, &out, svc)
	if err != nil {
		t.Fatalf("one-step image failed: %v out=%s", err, out.String())
	}
	res := decodeReceipt(t, &out)
	if !res.OK || res.TaskID != "one-step-img" || res.NextStep != "deliver" || len(res.DownloadedPaths) != 1 || res.RecordPath == "" {
		t.Fatalf("unexpected one-step receipt: %+v", res)
	}
	if posts != 1 || gets != 1 || downloads != 1 {
		t.Fatalf("unexpected call counts: posts=%d gets=%d downloads=%d", posts, gets, downloads)
	}
	if _, err := os.Stat(res.DownloadedPaths[0]); err != nil {
		t.Fatalf("downloaded file missing: %v", err)
	}
	// Unified resume on the already-downloaded record must verify locally with zero extra network calls.
	out.Reset()
	if err := executeUnifiedResume(res.RecordPath, dir, &out, svc); err != nil {
		t.Fatalf("unified resume failed: %v", err)
	}
	resumed := decodeReceipt(t, &out)
	if !resumed.OK || len(resumed.DownloadedPaths) != 1 || posts != 1 || gets != 1 || downloads != 1 {
		t.Fatalf("unified resume repeated network work: %+v posts=%d gets=%d downloads=%d", resumed, posts, gets, downloads)
	}
}

func TestOneStepVideoPendingThenUnifiedResumeDownloads(t *testing.T) {
	mp4 := structuralVideoBytes(1024)
	phase := "pending"
	posts, downloads := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			posts++
			io.WriteString(w, `{"id":"one-step-vid","status":"pending"}`)
		case r.URL.Path == "/v1/videos/one-step-vid/content":
			downloads++
			w.Header().Set("Content-Type", "video/mp4")
			w.Write(mp4)
		default:
			io.WriteString(w, `{"id":"one-step-vid","status":"`+phase+`"}`)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	svc := fixtureService(server)
	svc.host = "opencode"
	svc.wait = func(context.Context, time.Duration) bool { return true }

	var out bytes.Buffer
	if err := executeOneStepMedia("video", "", dir, taskRequest{
		Operation: "generate",
		Model:     "MiniMax-H3",
		Prompt:    "waves",
	}, false, &out, svc); err != nil {
		t.Fatalf("one-step video pending failed: %v", err)
	}
	pending := decodeReceipt(t, &out)
	if !pending.OK || pending.NextStep != "wait" || pending.RecordPath == "" || len(pending.NextCommand) == 0 {
		t.Fatalf("expected pending receipt with resume command: %+v", pending)
	}
	joined := strings.Join(pending.NextCommand, " ")
	if !strings.Contains(joined, "resume") || !strings.Contains(joined, "--output-dir") {
		t.Fatalf("expected unified resume hint with --output-dir, got %v", pending.NextCommand)
	}

	phase = "completed"
	out.Reset()
	if err := executeUnifiedResume(pending.RecordPath, dir, &out, svc); err != nil {
		t.Fatalf("unified resume completion failed: %v", err)
	}
	done := decodeReceipt(t, &out)
	if !done.OK || done.NextStep != "deliver" || len(done.DownloadedPaths) != 1 || posts != 1 || downloads != 1 {
		t.Fatalf("unexpected unified resume result: %+v posts=%d downloads=%d", done, posts, downloads)
	}
}
