package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func png1x1Fixture(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 12, G: 34, B: 56, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageStatusExpiresAtCompatibilityAndPersistence(t *testing.T) {
	pngBytes := png1x1Fixture(t)
	expiresAt := "2026-12-15T00:00:00Z"

	t.Run("with-expires-at", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/images/img-archived":
				json.NewEncoder(w).Encode(map[string]any{
					"id":          "img-archived",
					"object":      "image",
					"model":       "gpt-image-2.6",
					"status":      "completed",
					"content_url": "/v1/images/img-archived/content",
					"expires_at":  expiresAt,
				})
			case "/v1/images/img-archived/content":
				w.Header().Set("Content-Type", "image/png")
				w.Write(pngBytes)
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.RequestURI())
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer server.Close()

		tmpDir := t.TempDir()
		recordPath := filepath.Join(tmpDir, "task.json")
		record := taskRecord{
			Format:            taskRecordFormat,
			Kind:              "image",
			TaskID:            "img-archived",
			Model:             "gpt-image-2.6",
			OriginalOperation: "generate",
			RequestedCount:    1,
			Status:            "pending",
			SubmissionOutcome: "accepted",
			OutputDir:         tmpDir,
		}
		if err := saveTaskRecord(recordPath, record, true); err != nil {
			t.Fatal(err)
		}

		// status reads and persists expires_at
		var statusOut bytes.Buffer
		if err := executeRecordedTask("status", recordPath, record.request(), 0, "", &statusOut, fixtureService(server)); err != nil {
			t.Fatalf("status failed: %v: %s", err, statusOut.String())
		}
		statusReceipt := decodeReceipt(t, &statusOut)
		if statusReceipt.ExpiresAt != expiresAt || statusReceipt.NextStep != "content" {
			t.Fatalf("expected expires_at=%s and next_step=content, got %+v", expiresAt, statusReceipt)
		}
		persisted, err := loadTaskRecord(recordPath)
		if err != nil || persisted.ExpiresAt != expiresAt {
			t.Fatalf("expected persisted expires_at=%s, got %q (err=%v)", expiresAt, persisted.ExpiresAt, err)
		}

		// content preserves expires_at from the recorded task
		var contentOut bytes.Buffer
		if err := executeRecordedTask("content", recordPath, persisted.request(), 0, "", &contentOut, fixtureService(server)); err != nil {
			t.Fatalf("content failed: %v: %s", err, contentOut.String())
		}
		contentReceipt := decodeReceipt(t, &contentOut)
		if contentReceipt.ExpiresAt != expiresAt || contentReceipt.NextStep != "deliver" {
			t.Fatalf("expected expires_at preserved on content receipt, got %+v", contentReceipt)
		}
	})

	t.Run("without-expires-at-legacy-gateway", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/images/img-legacy":
				json.NewEncoder(w).Encode(map[string]any{
					"id":          "img-legacy",
					"object":      "image",
					"model":       "gpt-image-2.6",
					"status":      "completed",
					"content_url": "/v1/images/img-legacy/content",
				})
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer server.Close()

		tmpDir := t.TempDir()
		recordPath := filepath.Join(tmpDir, "task-legacy.json")
		record := taskRecord{
			Format:            taskRecordFormat,
			Kind:              "image",
			TaskID:            "img-legacy",
			Model:             "gpt-image-2.6",
			OriginalOperation: "generate",
			RequestedCount:    1,
			Status:            "pending",
			SubmissionOutcome: "accepted",
			OutputDir:         tmpDir,
		}
		if err := saveTaskRecord(recordPath, record, true); err != nil {
			t.Fatal(err)
		}

		var out bytes.Buffer
		if err := executeRecordedTask("status", recordPath, record.request(), 0, "", &out, fixtureService(server)); err != nil {
			t.Fatalf("legacy status failed: %v: %s", err, out.String())
		}
		res := decodeReceipt(t, &out)
		if res.ExpiresAt != "" || strings.Contains(out.String(), `"expires_at"`) {
			t.Fatalf("expected expires_at omitted on legacy response, got: %s", out.String())
		}
		persisted, err := loadTaskRecord(recordPath)
		if err != nil || persisted.ExpiresAt != "" {
			t.Fatalf("expected empty persisted expires_at, got %q (err=%v)", persisted.ExpiresAt, err)
		}
	})
}

func TestImageContentAndDownloadLinkHTTP410ArtifactGoneStopWithoutFallbackOrResubmit(t *testing.T) {
	t.Run("content-410-artifact-gone", func(t *testing.T) {
		var contentCalls, downloadLinkCalls, postCalls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				postCalls.Add(1)
			}
			switch r.URL.Path {
			case "/v1/images/img-expired/content":
				contentCalls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusGone)
				w.Write([]byte(`{"error":{"code":"artifact_gone","message":"Artifact content is no longer available"}}`))
			case "/v1/images/img-expired/download-link":
				downloadLinkCalls.Add(1)
				w.WriteHeader(http.StatusGone)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer server.Close()

		tmpDir := t.TempDir()
		reqBody, _ := json.Marshal(map[string]any{
			"kind":               "image",
			"original_operation": "generate",
			"task_id":            "img-expired",
			"task_status":        "completed",
			"requested_count":    1,
			"index":              0,
			"output_dir":         tmpDir,
		})
		var out bytes.Buffer
		writer := &supportReceiptWriter{output: &out, command: "content", host: "codex"}
		svc := fixtureService(server)
		svc.support = writer
		err := executeExistingTask("content", bytes.NewReader(reqBody), writer, svc)
		if err == nil {
			t.Fatal("expected error for HTTP 410 artifact_gone")
		}
		res := decodeReceipt(t, &out)
		if res.OK || res.HTTPStatus != http.StatusGone || res.APIErrorCode != "artifact_gone" {
			t.Fatalf("unexpected receipt metadata: %+v", res)
		}
		if res.NextStep != "await_user" || len(res.NextCommand) != 0 {
			t.Fatalf("expected next_step=await_user and no next_command (must not trigger download_link), got next_step=%q next_command=%v", res.NextStep, res.NextCommand)
		}
		if !strings.Contains(res.NextAction, "24-hour") || !strings.Contains(res.NextAction, "download-link") || !strings.Contains(res.NextAction, "new generation") {
			t.Fatalf("unexpected next_action guidance for artifact_gone: %q", res.NextAction)
		}
		if contentCalls.Load() != 1 || downloadLinkCalls.Load() != 0 || postCalls.Load() != 0 {
			t.Fatalf("unexpected API calls: content=%d downloadLink=%d post=%d", contentCalls.Load(), downloadLinkCalls.Load(), postCalls.Load())
		}
	})

	t.Run("download-link-410-artifact-gone", func(t *testing.T) {
		var downloadLinkCalls, postCalls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				postCalls.Add(1)
			}
			switch r.URL.Path {
			case "/v1/images/img-expired/download-link":
				downloadLinkCalls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusGone)
				w.Write([]byte(`{"error":{"code":"artifact_gone","message":"Artifact content is no longer available"}}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer server.Close()

		var out bytes.Buffer
		err := executeExistingTask("download-link", strings.NewReader(`{"kind":"image","operation":"continue","task_id":"img-expired","task_status":"completed","requested_count":1}`), &out, fixtureService(server))
		if err == nil {
			t.Fatal("expected error for HTTP 410 download-link")
		}
		res := decodeReceipt(t, &out)
		if res.OK || res.HTTPStatus != http.StatusGone || res.APIErrorCode != "artifact_gone" ||
			res.LocalErrorCode != "download_link_unavailable" || res.NextStep != "await_user" {
			t.Fatalf("unexpected download-link 410 receipt: %+v", res)
		}
		if !strings.Contains(res.NextAction, "24-hour") || !strings.Contains(res.NextAction, "new generation") {
			t.Fatalf("unexpected next_action for download-link 410: %q", res.NextAction)
		}
		if downloadLinkCalls.Load() != 1 || postCalls.Load() != 0 {
			t.Fatalf("unexpected calls: downloadLink=%d post=%d", downloadLinkCalls.Load(), postCalls.Load())
		}
	})
}
