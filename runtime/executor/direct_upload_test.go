package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectUploadMultiImageEditWithCompressionAndNoAuthOnR2(t *testing.T) {
	dir := t.TempDir()
	largePNG := makeTestPNG(t, 2500, 1250, false)
	smallPNG := fixturePNG(t)
	p1 := filepath.Join(dir, "hero.png")
	p2 := filepath.Join(dir, "style.png")
	if err := os.WriteFile(p1, largePNG, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, smallPNG, 0600); err != nil {
		t.Fatal(err)
	}

	var putBodies [][]byte
	var putHeaders []http.Header
	var putContentLengths []int64
	r2Server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("expected PUT to R2, got %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if auth := r.Header.Get("Authorization"); auth != "" {
			t.Errorf("R2 presigned PUT must NOT send Authorization header, got %q", auth)
		}
		if r.Header.Get("If-None-Match") != "*" {
			t.Errorf("missing If-None-Match: * header on R2 PUT")
		}
		data, _ := io.ReadAll(r.Body)
		putBodies = append(putBodies, data)
		putHeaders = append(putHeaders, r.Header.Clone())
		putContentLengths = append(putContentLengths, r.ContentLength)
		w.WriteHeader(http.StatusOK)
	}))
	defer r2Server.Close()

	var ticketReqs []directUploadTicketRequest
	var submitContentType string
	var submitPayload map[string]any
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-fixture-token" {
			t.Errorf("API request missing Bearer token: %q", r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/media/uploads":
			var req directUploadTicketRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode ticket request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			ticketReqs = append(ticketReqs, req)
			idx := len(ticketReqs)
			_ = json.NewEncoder(w).Encode(directUploadTicket{
				AssetID:       fmt.Sprintf("ptp_ref_v1_test_asset_%d", idx),
				Kind:          req.Kind,
				MimeType:      req.MimeType,
				ByteSize:      req.ByteSize,
				UploadURL:     fmt.Sprintf("%s/object-%d", r2Server.URL, idx),
				UploadMethod:  http.MethodPut,
				UploadHeaders: map[string]string{"Content-Type": req.MimeType, "If-None-Match": "*"},
			})
		case "/v1/images/edits":
			submitContentType = r.Header.Get("Content-Type")
			if err := json.NewDecoder(r.Body).Decode(&submitPayload); err != nil {
				t.Errorf("decode submit JSON: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			io.WriteString(w, `{"id":"img_direct_ok","status":"pending"}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer apiServer.Close()

	svc := fixtureService(apiServer)
	svc.enableDirectUpload = true
	var out bytes.Buffer
	err := executePreparedTask(&out, svc, taskRequest{
		Kind:           "image",
		Operation:      "edit",
		Model:          "gpt-image-2.6",
		MediaOperation: "image_edit",
		Prompt:         "combine hero and style",
		Parameters:     map[string]any{"aspect_ratio": "3:4", "image_size": "2K"},
		Attachments: []attachment{
			{Field: "image", Path: p1},
			{Field: "image", Path: p2},
		},
	})
	if err != nil {
		t.Fatalf("direct upload submit failed: %v\nreceipt=%s", err, out.String())
	}
	if len(ticketReqs) != 2 {
		t.Fatalf("expected 2 ticket requests, got %d", len(ticketReqs))
	}
	// First image was > 1 MiB opaque PNG -> compressed to JPEG before ticket request.
	if ticketReqs[0].Kind != "image" || ticketReqs[0].MimeType != "image/jpeg" || ticketReqs[0].ByteSize >= int64(len(largePNG)) {
		t.Fatalf("first image should be compressed JPEG before ticket: %+v (orig=%d)", ticketReqs[0], len(largePNG))
	}
	// Second image was small PNG -> unchanged PNG.
	if ticketReqs[1].Kind != "image" || ticketReqs[1].MimeType != "image/png" || ticketReqs[1].ByteSize != int64(len(smallPNG)) {
		t.Fatalf("second image should stay original PNG: %+v", ticketReqs[1])
	}
	if len(putBodies) != 2 || putContentLengths[0] != ticketReqs[0].ByteSize || int64(len(putBodies[0])) != ticketReqs[0].ByteSize {
		t.Fatalf("R2 PUT body/Content-Length mismatch: lengths=%v tickets=%+v", putContentLengths, ticketReqs)
	}
	if putHeaders[0].Get("Content-Type") != "image/jpeg" || putHeaders[1].Get("Content-Type") != "image/png" {
		t.Fatalf("R2 PUT Content-Type mismatch: %q %q", putHeaders[0].Get("Content-Type"), putHeaders[1].Get("Content-Type"))
	}
	if submitContentType != "application/json" {
		t.Fatalf("expected application/json submit, got %q", submitContentType)
	}
	if submitPayload["async"] != true || submitPayload["model"] != "gpt-image-2.6" {
		t.Fatalf("unexpected submit payload: %#v", submitPayload)
	}
	imgs, ok := submitPayload["image"].([]any)
	if !ok || len(imgs) != 2 || imgs[0] != "ptp_ref_v1_test_asset_1" || imgs[1] != "ptp_ref_v1_test_asset_2" {
		t.Fatalf("unexpected image asset_ids: %#v", submitPayload["image"])
	}
	// Receipt must never leak upload_url or asset_id.
	if strings.Contains(out.String(), "ptp_ref_v1_") || strings.Contains(out.String(), r2Server.URL) {
		t.Fatalf("receipt leaked private upload URL or asset_id: %s", out.String())
	}
}

func TestDirectUploadVideoSingleAndPluralFields(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "frame.png")
	if err := os.WriteFile(imgPath, fixturePNG(t), 0600); err != nil {
		t.Fatal(err)
	}
	r2Server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer r2Server.Close()

	var submitPayload map[string]any
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/media/uploads":
			var req directUploadTicketRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(directUploadTicket{
				AssetID:       "ptp_ref_v1_video_ref",
				Kind:          req.Kind,
				MimeType:      req.MimeType,
				ByteSize:      req.ByteSize,
				UploadURL:     r2Server.URL + "/obj",
				UploadMethod:  http.MethodPut,
				UploadHeaders: map[string]string{"Content-Type": req.MimeType, "If-None-Match": "*"},
			})
		case "/v1/videos":
			_ = json.NewDecoder(r.Body).Decode(&submitPayload)
			io.WriteString(w, `{"id":"vid_direct_ok","status":"queued"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer apiServer.Close()

	svc := fixtureService(apiServer)
	svc.enableDirectUpload = true

	// Singular field first_frame_image -> JSON string.
	var out bytes.Buffer
	if err := executePreparedTask(&out, svc, taskRequest{
		Kind: "video", Operation: "generate", Model: "seedance-2.0", MediaOperation: "first_frame_video",
		Prompt: "animate", Attachments: []attachment{{Field: "first_frame_image", Path: imgPath}},
	}); err != nil {
		t.Fatalf("singular video field failed: %v", err)
	}
	if submitPayload["first_frame_image"] != "ptp_ref_v1_video_ref" {
		t.Fatalf("expected string first_frame_image, got %#v", submitPayload["first_frame_image"])
	}

	// Plural field reference_images -> JSON array even with 1 item.
	out.Reset()
	submitPayload = nil
	if err := executePreparedTask(&out, svc, taskRequest{
		Kind: "video", Operation: "generate", Model: "seedance-2.0", MediaOperation: "reference_image_video",
		Prompt: "animate", Attachments: []attachment{{Field: "reference_images", Path: imgPath}},
	}); err != nil {
		t.Fatalf("plural video field failed: %v", err)
	}
	refs, ok := submitPayload["reference_images"].([]any)
	if !ok || len(refs) != 1 || refs[0] != "ptp_ref_v1_video_ref" {
		t.Fatalf("expected array reference_images, got %#v", submitPayload["reference_images"])
	}
}

func TestDirectUploadFallsBackToMultipartWhenUnavailableOrPutFails(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "ref.png")
	if err := os.WriteFile(imgPath, fixturePNG(t), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name         string
		ticketStatus int
		putStatus    int
	}{
		{"ticket-404-legacy-gateway", http.StatusNotFound, 0},
		{"ticket-503-r2-disabled", http.StatusServiceUnavailable, 0},
		{"r2-put-403-blocked", http.StatusOK, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r2Server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.putStatus)
			}))
			defer r2Server.Close()

			var finalCT string
			apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/media/uploads":
					if tc.ticketStatus != http.StatusOK {
						w.WriteHeader(tc.ticketStatus)
						return
					}
					var req directUploadTicketRequest
					_ = json.NewDecoder(r.Body).Decode(&req)
					_ = json.NewEncoder(w).Encode(directUploadTicket{
						AssetID:       "ptp_ref_v1_fallback_test",
						Kind:          req.Kind,
						MimeType:      req.MimeType,
						ByteSize:      req.ByteSize,
						UploadURL:     r2Server.URL + "/obj",
						UploadMethod:  http.MethodPut,
						UploadHeaders: map[string]string{"Content-Type": req.MimeType, "If-None-Match": "*"},
					})
				case "/v1/images/edits":
					finalCT = r.Header.Get("Content-Type")
					_, _ = io.Copy(io.Discard, r.Body)
					io.WriteString(w, `{"id":"img_fallback_ok","status":"pending"}`)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer apiServer.Close()

			svc := fixtureService(apiServer)
			svc.enableDirectUpload = true
			var out bytes.Buffer
			err := executePreparedTask(&out, svc, taskRequest{
				Kind: "image", Operation: "edit", Model: "gpt-image-2.6", MediaOperation: "image_edit",
				Prompt: "edit", Attachments: []attachment{{Field: "image", Path: imgPath}},
			})
			if err != nil {
				t.Fatalf("fallback failed: %v\nreceipt=%s", err, out.String())
			}
			if !strings.HasPrefix(finalCT, "multipart/form-data;") {
				t.Fatalf("expected multipart/form-data fallback, got %q", finalCT)
			}
		})
	}
}

func TestValidDirectUploadURLRequiresHTTPSInProduction(t *testing.T) {
	if validDirectUploadURL("http://r2.example.com/obj", "https://api.puretokensx.com") {
		t.Fatal("production must reject http:// upload_url")
	}
	if !validDirectUploadURL("https://r2.example.com/obj?X-Amz-Signature=abc", "https://api.puretokensx.com") {
		t.Fatal("production must accept https:// upload_url")
	}
	if !validDirectUploadURL("http://127.0.0.1:9999/obj", "http://127.0.0.1:8888") {
		t.Fatal("http test harness should allow http upload_url")
	}
}
