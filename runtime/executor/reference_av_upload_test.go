package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

type avTestFile struct {
	mime string
	data []byte
}

func TestAVReferenceUpload(t *testing.T) {
	mov, m4a := structuralVideoBytes(1024), structuralVideoBytes(950)
	copy(mov[8:12], "qt  ")
	copy(m4a[8:12], "M4A ")
	video := []avTestFile{{"video/mp4", structuralVideoBytes(512)}, {"video/quicktime", mov}}
	audio := []avTestFile{{"audio/mpeg", audioMP3Fixture()}, {"audio/wav", audioWAVFixture()}, {"audio/mp4", m4a}}
	for _, model := range []string{"seedance-2.0", "seedance-2.0-mini", "seedance-2.0-fast", "seedance-2.5", "seedance-2.5-flash", "seedance-2.6", "seedance-2.6-flash"} {
		for _, kind := range []string{"video", "audio"} {
			files := video
			if kind == "audio" {
				files = audio
			}
			t.Run(model+"/"+kind, func(t *testing.T) { testAVReference(t, model, kind, files, "direct") })
		}
	}
	for _, scenario := range []string{"ticket unavailable", "second PUT failed", "unknown", "single item"} {
		t.Run(scenario, func(t *testing.T) {
			files := audio
			if scenario == "single item" {
				files = files[:1]
			}
			testAVReference(t, "seedance-2.6", "audio", files, scenario)
		})
	}
	t.Run("video fallback", func(t *testing.T) { testAVReference(t, "seedance-2.5", "video", video, "second PUT failed") })
}

func testAVReference(t *testing.T, model, kind string, files []avTestFile, scenario string) {
	t.Helper()
	field := "reference_" + kind + "s"
	req := taskRequest{Kind: "video", Operation: "generate", Model: model, MediaOperation: "reference_" + kind, Prompt: "fixture"}
	var ids []any
	for i, f := range files {
		// No extension hint. The MIME type must come from the file's bytes.
		req.Attachments = append(req.Attachments, attachment{Path: writeFixture(t, fmt.Sprintf("ref%d.bin", i), string(f.data)), Field: field})
		ids = append(ids, fmt.Sprintf("ptp_ref_v1_av_%d", i))
	}
	tickets, puts, submits := 0, 0, 0
	fallback := scenario == "ticket unavailable" || scenario == "second PUT failed"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/media/uploads":
			i := tickets
			tickets++
			if scenario == "ticket unavailable" {
				w.WriteHeader(503)
				return
			}
			var ticket directUploadTicketRequest
			if json.NewDecoder(r.Body).Decode(&ticket) != nil || i >= len(files) || ticket.Kind != kind || ticket.MimeType != files[i].mime || ticket.ByteSize != int64(len(files[i].data)) {
				t.Error("incorrect reference ticket")
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(directUploadTicket{AssetID: ids[i].(string), UploadURL: "http://" + r.Host + "/upload", UploadMethod: "PUT", MimeType: ticket.MimeType, Kind: kind, ByteSize: ticket.ByteSize})
		case "PUT /upload":
			i := puts
			puts++
			b, e := io.ReadAll(r.Body)
			if e != nil || i >= len(files) || r.Header.Get("Authorization") != "" || r.Header.Get("Content-Type") != files[i].mime || r.ContentLength != int64(len(files[i].data)) || !bytes.Equal(b, files[i].data) {
				t.Error("wrong PUT body or headers")
			}
			if scenario == "second PUT failed" && puts == 2 {
				w.WriteHeader(503)
			}
		case "POST /v1/videos":
			submits++
			if fallback {
				if err := r.ParseMultipartForm(1 << 20); err != nil || len(r.MultipartForm.File[field]) != len(files) {
					t.Error("missing multipart fallback")
					w.WriteHeader(400)
					return
				}
				for i, h := range r.MultipartForm.File[field] {
					f, err := h.Open()
					if err != nil {
						t.Error(err)
						return
					}
					data, err := io.ReadAll(f)
					f.Close()
					if err != nil || !bytes.Equal(data, files[i].data) || h.Header.Get("Content-Type") != files[i].mime {
						t.Error("wrong multipart item")
					}
				}
			} else {
				var body map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil || !reflect.DeepEqual(body, map[string]any{"model": model, "prompt": "fixture", field: ids}) {
					t.Error("expected ordered asset IDs in native JSON field")
				}
			}
			if scenario == "unknown" {
				w.WriteHeader(504)
				return
			}
			io.WriteString(w, `{"id":"vid_av_1","status":"queued"}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	svc := fixtureService(server)
	svc.enableDirectUpload = true
	var out bytes.Buffer
	raw, _ := json.Marshal(req)
	err := executeTask(bytes.NewReader(raw), &out, svc)
	receipt := decodeReceipt(t, &out)
	wantTickets, wantPuts := len(files), len(files)
	switch scenario {
	case "ticket unavailable":
		wantTickets, wantPuts = 1, 0
	case "second PUT failed":
		wantTickets, wantPuts = 2, 2
	}
	if tickets != wantTickets || puts != wantPuts || submits != 1 || strings.Contains(out.String(), "ptp_ref_v1_") {
		t.Fatalf("tickets=%d puts=%d tasks=%d err=%v", tickets, puts, submits, err)
	}
	if scenario == "unknown" {
		if err == nil || receipt.SubmissionOutcome != "unknown" || receipt.NextStep != "await_user" {
			t.Fatal("uncertain submission not preserved")
		}
	} else if err != nil || receipt.TaskID != "vid_av_1" {
		t.Fatalf("missing task: %v", err)
	}
}

func TestAVInvalidSecondReferenceStopsBeforeTicket(t *testing.T) {
	for _, tc := range []struct {
		kind string
		data []byte
	}{
		{"video", structuralVideoBytes(512)},
		{"audio", audioMP3Fixture()},
		{"audio", audioWAVFixture()},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) }))
			defer server.Close()
			svc := fixtureService(server)
			svc.enableDirectUpload = true
			req := taskRequest{Kind: "video", Operation: "generate", MediaOperation: "reference_" + tc.kind, Model: "seedance-2.0", Prompt: "test"}
			for _, data := range [][]byte{tc.data, tc.data[:len(tc.data)-1]} {
				req.Attachments = append(req.Attachments, attachment{Field: req.MediaOperation + "s", Path: writeFixture(t, "file.bin", string(data))})
			}
			raw, _ := json.Marshal(req)
			var out bytes.Buffer
			if err := executeTask(bytes.NewReader(raw), &out, svc); err == nil || calls != 0 || decodeReceipt(t, &out).SubmissionOutcome != "not_submitted" {
				t.Fatalf("corrupt input: calls=%d err=%v receipt=%s", calls, err, out.String())
			}
		})
	}
}

func TestAVReferenceBoundaries(t *testing.T) {
	field := "reference_videos"
	req := taskRequest{Kind: "video", Operation: "generate", MediaOperation: "reference_video", Model: "seedance-2.6", Prompt: "test", Attachments: []attachment{{Field: field, Path: writeFixture(t, "test.bin", string(structuralVideoBytes(128)))}}}
	if err := prepareProfileRequest(&req, profileService()); err != nil {
		t.Fatal(err)
	}
	item := preparedDirectAttachment{field: field, kind: "video", mimeType: "video/mp4", byteSize: 9 << 20}
	if !allowsDirectAV(req, item) {
		t.Fatal("valid video disallowed")
	}
	if _, _, _, _, changed := maybeOptimizeReferenceVideo("unused.mp4", item.byteSize, item.mimeType, "unused.mp4"); changed {
		t.Fatal("native reference was transcoded")
	}
	item.mimeType = "video/webm"
	if allowsDirectAV(req, item) {
		t.Fatal("unsupported video format enabled")
	}
	item.mimeType = "video/mp4"
	item.byteSize = videoMaxUncompressedBytes + 1
	if allowsDirectAV(req, item) {
		t.Fatal("video exceeded model limit")
	}
	item.byteSize = 128
	generation := req.referenceSchema.Operations["video_generation"]
	input := generation.Inputs[field]
	input.Transports = []string{"multipart_file"}
	generation.Inputs[field] = input
	if allowsDirectAV(req, item) {
		t.Fatal("missing HTTPS declaration")
	}
	if referenceMIME([]byte("fake.mp4"), "video", field) != "application/octet-stream" || referenceMIME(structuralVideoBytes(128), "image", "image") != "application/octet-stream" {
		t.Fatal("wrong operation or unknown bytes classified as video")
	}
	if directUploadEligible(service{enableDirectUpload: true}, taskRequest{Kind: "image", Operation: "edit", Model: "gpt-image-2.6", MediaOperation: "image_edit", Attachments: []attachment{{Field: "mask"}}}) {
		t.Fatal("local mask cannot be replaced by a URL")
	}
}
