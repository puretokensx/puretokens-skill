package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Deliberately local. Both output modes receive the same completed service response.
func measureProduction(t *testing.T, compact bool) {
	png := fixturePNG(t)
	var posts, downloads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			fmt.Fprintf(w, `{"id":"sample-%02d","status":"completed"}`, posts.Add(1))
			return
		}
		downloads.Add(1)
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	}))
	defer server.Close()
	svc := fixtureService(server)
	svc.host = "antigravity"
	dir := t.TempDir()
	for _, count := range []int{1, 4} {
		var out bytes.Buffer
		sw := &supportReceiptWriter{compact: compact, output: &out, command: "image", host: svc.host, timings: newCommandTimings()}
		svc.support = sw
		items := make([]imageBatchItemRequest, count)
		for i := range items {
			items[i] = imageBatchItemRequest{Operation: "generate", Model: "gpt-image-2.6", Prompt: fmt.Sprintf("portrait %d", i), RecordPath: filepath.Join(dir, fmt.Sprintf("rec-%d-%d.json", count, i))}
		}
		if count == 1 {
			if err := executeOneStepMedia("image", items[0].RecordPath, dir, taskRequest{Kind: "image", Operation: "generate", Model: items[0].Model, Prompt: items[0].Prompt}, false, sw, svc); err != nil {
				t.Fatal(err)
			}
		} else {
			sw.command = "image-batch"
			b, _ := json.Marshal(imageBatchRequest{Items: items})
			if err := executeImageBatch(dir, bytes.NewReader(b), false, sw, svc); err != nil {
				t.Fatal(err)
			}
		}
		var doc map[string]any
		if json.Unmarshal(out.Bytes(), &doc) != nil || doc["ok"] != true || doc["next_step"] != "deliver" {
			t.Fatal(out.String())
		}
		t.Logf("count=%d compact=%t receipt_bytes=%d path_len=%d", count, compact, out.Len(), len(dir))
		var handoffs handoffList
		commands := 1
		for _, it := range items {
			record, err := loadTaskRecord(it.RecordPath)
			if err != nil || len(record.Delivered) != 0 {
				t.Fatal("no early delivery")
			}
			// Simulated host inspects and presents the original before acknowledging.
			original, err := os.ReadFile(record.Downloaded[0])
			if err != nil || !bytes.Equal(original, png) {
				t.Fatal("not the verified original")
			}
			handoffs.Items = append(handoffs.Items, handoffItem{Record: it.RecordPath, Method: "path_presented"})
		}
		if count == 1 || !compact {
			for _, it := range items {
				localCall(t, []string{"delivered", "--record", it.RecordPath, "--method", "path_presented"}, "", true)
				commands++
			}
		} else {
			data, _ := json.Marshal(handoffs)
			localCall(t, []string{"delivered-batch"}, string(data), true)
			commands++
		}
		for _, it := range items {
			r, e := loadTaskRecord(it.RecordPath)
			if e != nil || !r.deliveryComplete() {
				t.Fatal("missing handoff")
			}
		}
		t.Logf("items=%d compact=%v executor_commands=%d", count, compact, commands)
	}
	if posts.Load() != 5 || downloads.Load() != 5 {
		t.Fatal("unexpected calls")
	}
}

func TestProductionMeasurements(t *testing.T) {
	measureProduction(t, false)
	measureProduction(t, true)
}
func BenchmarkProductionLocal(b *testing.B) {
	svc := profileService()
	body := `{"items":[{"operation":"generate","model":"gpt-image-2.6","prompt":"one"},{"operation":"generate","model":"gpt-image-2.6","prompt":"two"},{"operation":"generate","model":"gpt-image-2.6","prompt":"three"},{"operation":"generate","model":"gpt-image-2.6","prompt":"four"}]}`
	for b.Loop() {
		var out bytes.Buffer
		if err := executeImageBatch("", strings.NewReader(body), true, &out, svc); err != nil {
			b.Fatal(err)
		}
	}
}
