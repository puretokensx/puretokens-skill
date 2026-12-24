package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTypedReferenceSubmission(t *testing.T) {
	for _, model := range []string{"gemini-3.0-pro-image", "gemini-3.1-flash-image", "gemini-nano-banana-2.1", "gemini-nano-banana-3"} {
		testTypedSubmission(t, model, "image_edit", "images", "images")
	}
	testTypedSubmission(t, "gemini-nano-banana-3", "image_edit", "images")
	for _, model := range []string{"veo-3.1", "veo-3.1-fast", "veo-3.1-lite", "omni-flash"} {
		testTypedSubmission(t, model, "image_to_video", "first_frame_image")
		if model != "omni-flash" {
			// Reverse input order to check that frame roles are keyed by name.
			testTypedSubmission(t, model, "first_last_frame_video", "last_frame_image", "first_frame_image")
		}
		if model == "veo-3.1-fast" || model == "omni-flash" {
			testTypedSubmission(t, model, "reference_image_video", "reference_images", "reference_images", "reference_images")
			testTypedSubmission(t, model, "reference_image_video", "reference_images")
		}
	}
}

func testTypedSubmission(t *testing.T, model, operation string, fields ...string) {
	t.Helper()
	scenarios := []string{"success", "no tickets", "submit failed", "lost receipt", "disabled"}
	if len(fields) > 1 {
		scenarios = append(scenarios, "second PUT failed", "invalid second image")
	}
	if len(fields) == 2 && (model == "veo-3.1" || model == "gemini-nano-banana-3") {
		scenarios = append(scenarios, "encoded body too large")
	}
	for _, scenario := range scenarios {
		t.Run(fmt.Sprintf("%s/%s/%d/%s", model, operation, len(fields), scenario), func(t *testing.T) {
			originals := [][]byte{fixtureJPEG(t), fixturePNG(t), fixtureJPEG(t)}[:len(fields)]
			if scenario == "invalid second image" {
				originals[1] = originals[1][:32]
			}
			req := taskRequest{Kind: "image", Operation: "edit", MediaOperation: operation, Model: model, Prompt: "combine", Parameters: map[string]any{"image_size": "2K", "aspect_ratio": "16:9", "n": 1}}
			taskPath := "/v1/images/edits"
			if operation != "image_edit" {
				req.Kind, req.Operation, taskPath = "video", "generate", "/v1/videos"
				req.Parameters = map[string]any{"resolution": "720p", "aspect_ratio": "16:9"}
			}
			if scenario == "encoded body too large" {
				// Both images fit the inline budget until the JSON fields are included.
				padded := make([]byte, (15<<19)-100)
				copy(padded, originals[0])
				copy(padded[len(padded)-2:], []byte{0xff, 0xd9})
				originals = [][]byte{padded, padded}
				req.Prompt = string(bytes.Repeat([]byte("x"), 512))
			}
			for i, data := range originals {
				path := filepath.Join(t.TempDir(), fmt.Sprintf("image%d.jpg", i))
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				req.Attachments = append(req.Attachments, attachment{Field: fields[i], Path: path})
			}
			tickets, puts, submits := 0, 0, 0
			var got map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "POST /v1/media/uploads":
					tickets++
					if scenario == "no tickets" {
						w.WriteHeader(404)
						return
					}
					var ticket directUploadTicketRequest
					if json.NewDecoder(r.Body).Decode(&ticket) != nil || tickets > len(originals) || ticket.Kind != "image" || ticket.MimeType != http.DetectContentType(originals[tickets-1]) || ticket.ByteSize != int64(len(originals[tickets-1])) {
						t.Error("wrong ticket")
						w.WriteHeader(400)
						return
					}
					json.NewEncoder(w).Encode(directUploadTicket{AssetID: fmt.Sprintf("ptp_ref_v1_test_%d", tickets), UploadURL: "http://" + r.Host + "/put", UploadMethod: "PUT", ByteSize: ticket.ByteSize})
				case "PUT /put":
					puts++
					b, err := io.ReadAll(r.Body)
					if err != nil || r.Header.Get("Authorization") != "" || puts > len(originals) || !bytes.Equal(b, originals[puts-1]) {
						t.Error("unexpected upload bytes or headers")
					}
					if scenario == "second PUT failed" && puts == 2 {
						w.WriteHeader(503)
					}
				case "POST " + taskPath:
					submits++
					if json.NewDecoder(r.Body).Decode(&got) != nil {
						t.Error("invalid task JSON")
					}
					if scenario == "submit failed" {
						w.WriteHeader(504)
						return
					}
					io.WriteString(w, `{"id":"img_direct_ok","status":"pending"}`)
				default:
					t.Errorf("unexpected route %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			svc := fixtureService(server)
			svc.enableDirectUpload = scenario != "disabled"
			if scenario == "lost receipt" {
				transport := svc.client.Transport
				svc.client.Transport = pollingFixtureTransport(func(r *http.Request) (*http.Response, error) {
					response, err := transport.RoundTrip(r)
					if err == nil && r.URL.Path == taskPath {
						// The server has accepted the task, but the caller never sees its ID.
						response.Body.Close()
						return nil, context.DeadlineExceeded
					}
					return response, err
				})
			}
			var out bytes.Buffer
			raw, err := json.Marshal(req)
			if err != nil {
				t.Fatal(err)
			}
			err = executeTask(bytes.NewReader(raw), &out, svc)
			if scenario == "invalid second image" || scenario == "encoded body too large" {
				if err == nil || tickets+puts+submits != 0 {
					t.Fatal("all inputs must be validated before any network I/O")
				}
				return
			}
			unknown := scenario == "submit failed" || scenario == "lost receipt"
			if (err != nil) != unknown || submits != 1 || got["model"] != model || got["aspect_ratio"] != "16:9" || got["prompt"] != req.Prompt {
				t.Fatalf("wrong task submission: count=%d err=%v receipt=%s", submits, err, out.String())
			}
			if req.Kind == "image" && (got["async"] != true || got["image_size"] != "2K") || req.Kind == "video" && (got["async"] != nil || got["resolution"] != "720p") {
				t.Fatal("wrong task parameters")
			}
			receipt := decodeReceipt(t, &out)
			if !unknown && (receipt.SubmissionOutcome != "accepted" || receipt.TaskID != "img_direct_ok") {
				t.Fatalf("lost accepted task: %s", out.String())
			}
			if unknown && (receipt.SubmissionOutcome != "unknown" || receipt.NextStep != "await_user" || receipt.TaskID != "") {
				t.Fatalf("uncertain submission must stop: %s", out.String())
			}
			if scenario == "lost receipt" && receipt.LocalErrorCode != "api_request_timeout" {
				t.Fatalf("timeout diagnosis lost: %s", out.String())
			}
			wantTickets, wantPuts := len(originals), len(originals)
			switch scenario {
			case "no tickets":
				wantTickets, wantPuts = 1, 0
			case "second PUT failed":
				wantTickets, wantPuts = 2, 2
			case "disabled":
				wantTickets, wantPuts = 0, 0
			}
			if tickets != wantTickets || puts != wantPuts {
				t.Fatalf("tickets=%d puts=%d, want %d/%d", tickets, puts, wantTickets, wantPuts)
			}
			wantFields := map[string]any{}
			for i, data := range originals {
				want := fmt.Sprintf("ptp_ref_v1_test_%d", i+1)
				if scenario == "no tickets" || scenario == "second PUT failed" || scenario == "disabled" {
					want = "data:" + http.DetectContentType(data) + ";base64," + base64.StdEncoding.EncodeToString(data)
				}
				field := fields[i]
				if field == "images" || field == "reference_images" {
					a, _ := wantFields[field].([]any)
					wantFields[field] = append(a, want)
				} else {
					wantFields[field] = want
				}
			}
			for _, field := range []string{"images", "reference_images", "first_frame_image", "last_frame_image", "input_reference"} {
				if !reflect.DeepEqual(got[field], wantFields[field]) {
					t.Fatalf("incorrect reference role, encoding or order for %s", field)
				}
			}
			if bytes.Contains(out.Bytes(), []byte("ptp_ref_v1_")) || bytes.Contains(out.Bytes(), []byte("data:image/")) {
				t.Fatal("receipt contains reference material")
			}
		})
	}
}

func TestTypedUploadExclusions(t *testing.T) {
	svc := service{enableDirectUpload: true}
	local := func(field string) []attachment { return []attachment{{Field: field, Path: "fixture.png"}} }
	for name, req := range map[string]taskRequest{
		"unchanged mask":   {Kind: "image", Operation: "edit", MediaOperation: "masked_image_edit", Model: "gpt-image-2.6", Attachments: local("mask")},
		"remote reference": {Kind: "image", Operation: "edit", Model: "gemini-3.0-pro-image", Parameters: map[string]any{"images": []string{"https://example.test/1.png"}}},
		"duplicate source": {Kind: "video", Operation: "generate", MediaOperation: "image_to_video", Model: "veo-3.1", Attachments: local("first_frame_image"), Parameters: map[string]any{"first_frame_image": "https://example.test/1.png"}},
		"wrong field":      {Kind: "video", Operation: "generate", MediaOperation: "reference_image_video", Model: "omni-flash", Attachments: local("last_frame_image")},
		"wrong path":       {Kind: "video", Operation: "generate", MediaOperation: "image_to_video", Model: "veo-3.1-lite", Attachments: local("first_frame_image"), route: "/v1/videos/edits"},
	} {
		if directUploadEligible(svc, req) {
			t.Errorf("%s unexpectedly eligible for upload", name)
		}
	}
}
