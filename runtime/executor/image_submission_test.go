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
	"testing"
	"time"
)

func TestImageSubmissionRecovery(t *testing.T) {
	for _, mode := range []string{"504", "missing-id", "resume", "incomplete", "different", "duplicate", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "task.json")
			var id string
			posts, checks, reads := 0, 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost && r.URL.Path == "/v1/images/generations" {
					posts++
					record, err := loadTaskRecord(path)
					id = r.Header.Get("X-PureTokens-Submission-ID")
					if err != nil || !canonicalRequestID.MatchString(id) || record.SubmissionID != id || record.TaskID != "" || r.Header.Get("X-Request-ID") != id {
						t.Error("identity not saved before submit")
					}
					switch mode {
					case "incomplete":
						w.WriteHeader(400)
						io.WriteString(w, `{"error":{"code":"request_body_incomplete"}}`)
					case "missing-id":
						io.WriteString(w, `{}`)
					default:
						w.WriteHeader(504)
					}
					return
				}
				if r.Method != http.MethodGet || r.Header.Get("X-PureTokens-Submission-ID") != "" {
					t.Error("unexpected method or header")
					return
				}
				if r.URL.Path == imageSubmissionPath+id {
					checks++
					if mode == "resume" && checks == 1 || mode == "unavailable" {
						w.WriteHeader(404)
						return
					}
					key := id
					if mode == "different" {
						key = newSubmissionID()
					}
					duplicate := ""
					if mode == "duplicate" {
						duplicate = `"id":"bad",`
					}
					fmt.Fprintf(w, `{%s"submission_id":"%s","id":"pic-original","object":"image","model":"fixture","submission_outcome":"accepted","job_status":"submitted"}`, duplicate, key)
					return
				}
				if r.URL.Path == "/v1/images/pic-original" {
					reads++
					rec, e := loadTaskRecord(path)
					if e != nil || rec.TaskID != "pic-original" {
						t.Error("id not durable before status")
					}
					io.WriteString(w, `{"id":"pic-original","status":"completed"}`)
					return
				}
				t.Errorf("wrong recovery path %s", r.URL.Path)
			}))
			defer server.Close()
			svc := fixtureService(server)
			svc.wait = func(context.Context, time.Duration) bool { return true }
			var out bytes.Buffer
			err := executeRecordedTask("submit", path, taskRequest{Kind: "image", Operation: "generate", Model: "fixture", Prompt: "private prompt", RequestedCount: 1}, 0, "", &out, svc)
			result := decodeReceipt(t, &out)
			if mode == "incomplete" {
				if err == nil || checks != 0 || result.SubmissionOutcome != "not_submitted" || result.APIErrorCode != "request_body_incomplete" {
					t.Fatal(result)
				}
			} else if mode == "resume" || mode == "different" || mode == "duplicate" || mode == "unavailable" {
				if err == nil || checks != 1 || result.SubmissionOutcome != "unknown" || result.TaskID != "" || result.SubmissionID != id || result.HTTPStatus != 504 {
					t.Fatal(result)
				}
				if mode == "resume" {
					out.Reset()
					if e := executeRecordedTask("resume", path, taskRequest{}, 0, "", &out, svc); e != nil || checks != 2 || reads != 1 || decodeReceipt(t, &out).TaskID != "pic-original" {
						t.Fatalf("failed to resume %v %s", e, out.String())
					}
				}
			} else if err != nil || result.TaskID != "pic-original" || result.SubmissionOutcome != "accepted" || checks != 1 {
				t.Fatal(result)
			}
			raw, _ := os.ReadFile(path)
			if posts != 1 || !json.Valid(raw) || strings.Contains(string(raw), "private prompt") {
				t.Fatal("duplicate POST or unsafe record")
			}
		})
	}
}

func TestUploadBudgetAndConditionalRetry(t *testing.T) {
	if largeUploadTotalTimeout-uploadRespHeaderTimeout < 10*time.Minute {
		t.Fatal("upload budget too short")
	}
	attempts := 0
	svc := service{client: &http.Client{Timeout: 90 * time.Second, Transport: pollingFixtureTransport(func(r *http.Request) (*http.Response, error) {
		attempts++
		body, _ := io.ReadAll(r.Body)
		if r.Method != "PUT" || string(body) != "image" || r.Header.Get("If-None-Match") != "*" || r.Header.Get("Authorization") != "" {
			t.Error("different upload")
		}
		if attempts == 1 {
			return nil, io.ErrUnexpectedEOF
		}
		return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
	})}}
	ok := putDirectUploadBytes(context.Background(), svc, directUploadTicket{UploadURL: "https://example.invalid/object", UploadHeaders: map[string]string{"If-None-Match": "*"}}, preparedDirectAttachment{memBytes: []byte("image"), byteSize: 5})
	if !ok || attempts != 2 || svc.client.Timeout != 90*time.Second {
		t.Fatal("wrong upload recovery or shared timeout changed")
	}
}

// Exercise the original two-reference edit shape without contacting a provider.
// The task POST reaches the fixture, but the transport drops its response.
func TestRecordedGeminiEditLostReceipt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "record.json")
	const model = "gemini-nano-banana-3"
	req := taskRequest{Kind: "image", Operation: "edit", MediaOperation: "image_edit", Model: model, Prompt: "offline fixture", Parameters: map[string]any{"image_size": "2K", "aspect_ratio": "16:9", "n": 1}}
	for i, size := range []int{3012146, 3592665} {
		data := make([]byte, size)
		copy(data, fixtureJPEG(t))
		copy(data[len(data)-2:], []byte{0xff, 0xd9})
		file := filepath.Join(dir, fmt.Sprintf("%d.jpg", i))
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		req.Attachments = append(req.Attachments, attachment{Field: "images", Path: file})
	}
	tickets, puts, posts, checks := 0, 0, 0, 0
	var submission string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/v1/media/uploads":
			tickets++
			record, err := loadTaskRecord(path)
			if err != nil || !canonicalRequestID.MatchString(record.SubmissionID) || (submission != "" && record.SubmissionID != submission) || r.Header.Get("X-PureTokens-Submission-ID") != "" {
				t.Error("record missing before upload or header on wrong request")
			}
			submission = record.SubmissionID
			var input directUploadTicketRequest
			if json.NewDecoder(r.Body).Decode(&input) != nil {
				t.Error("bad ticket request")
			}
			json.NewEncoder(w).Encode(directUploadTicket{AssetID: fmt.Sprintf("ptp_ref_v1_image_%d", tickets), UploadURL: "http://" + r.Host + "/asset", UploadMethod: "PUT", ByteSize: input.ByteSize})
		case r.Method == "PUT" && r.URL.Path == "/asset":
			puts++
			if r.Header.Get("Authorization") != "" || r.Header.Get("X-PureTokens-Submission-ID") != "" || r.Header.Get("X-Request-ID") != "" {
				t.Error("leaked headers")
			}
			io.Copy(io.Discard, r.Body)
		case r.Method == "POST" && r.URL.Path == "/v1/images/edits":
			posts++
			raw, _ := io.ReadAll(r.Body)
			if len(raw) > 1024 || !bytes.Contains(raw, []byte(`"images":["ptp_ref_v1_image_1","ptp_ref_v1_image_2"]`)) || r.Header.Get("X-PureTokens-Submission-ID") != submission || r.Header.Get("X-Request-ID") != submission {
				t.Error("wrong submission")
			}
			io.WriteString(w, `{"id":"pic-recovered","status":"pending"}`)
		case r.Method == "GET" && r.URL.Path == imageSubmissionPath+submission:
			checks++
			fmt.Fprintf(w, `{"id":"pic-recovered","object":"image","model":"%s","submission_id":"%s","submission_outcome":"accepted","job_status":"queued"}`, model, submission)
		default:
			t.Error("unexpected API request")
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	svc := fixtureService(server)
	svc.enableDirectUpload = true
	transport := svc.client.Transport
	svc.client.Transport = pollingFixtureTransport(func(r *http.Request) (*http.Response, error) {
		response, err := transport.RoundTrip(r)
		if err == nil && r.URL.Path == "/v1/images/edits" {
			response.Body.Close()
			return nil, context.DeadlineExceeded
		}
		return response, err
	})
	var out bytes.Buffer
	if err := executeRecordedTask("submit", path, req, 0, "", &out, svc); err != nil {
		t.Fatalf("%v %s", err, out.String())
	}
	record, err := loadTaskRecord(path)
	if err != nil || record.TaskID != "pic-recovered" || record.SubmissionOutcome != "accepted" || tickets != 2 || puts != 2 || posts != 1 || checks != 1 {
		t.Fatalf("wrong recovery %v %d %d %d %d", err, tickets, puts, posts, checks)
	}
}
