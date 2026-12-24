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

type productionFixture struct {
	svc     service
	mu      sync.Mutex
	prompts []string
	models  []string
	refs    [][][]byte
	gets    int
}

func productionServer(t *testing.T) *productionFixture {
	t.Helper()
	m := new(productionFixture)
	png := fixturePNG(t)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if r.Method == "POST" {
			var prompt, model string
			var refs [][]byte
			if r.URL.Path == "/v1/images/edits" {
				if e := r.ParseMultipartForm(4 << 20); e != nil {
					t.Error(e)
					return
				}
				prompt = r.FormValue("prompt")
				model = r.FormValue("model")
				for _, part := range r.MultipartForm.File["image"] {
					f, e := part.Open()
					if e != nil {
						t.Error(e)
						return
					}
					b, e := io.ReadAll(f)
					f.Close()
					if e != nil {
						t.Error(e)
					}
					refs = append(refs, b)
				}
			} else if r.URL.Path == "/v1/images/generations" {
				var body struct{ Prompt, Model string }
				if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
					t.Error(e)
				}
				prompt = body.Prompt
				model = body.Model
			} else {
				t.Error("unexpected submission")
				return
			}
			m.prompts = append(m.prompts, prompt)
			m.models = append(m.models, model)
			m.refs = append(m.refs, refs)
			switch prompt {
			case "unknown":
				w.WriteHeader(503)
				return
			case "reconcile":
				fmt.Fprint(w, `{"id":"recon","status":"processing","reconciliation_required":true}`)
				return
			case "interrupt":
				fmt.Fprint(w, `{"id":"paused","status":"pending"}`)
				return
			}
			fmt.Fprintf(w, `{"id":"prod-%03d","status":"completed"}`, len(m.prompts))
			return
		}
		m.gets++
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, imageSubmissionPath) && canonicalRequestID.MatchString(strings.TrimPrefix(r.URL.Path, imageSubmissionPath)) {
			w.WriteHeader(404)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/content") {
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
			return
		}
		if r.URL.Path == "/v1/images/paused" {
			fmt.Fprint(w, `{"id":"paused","status":"completed"}`)
			return
		}
		t.Error("unexpected GET")
	}))
	t.Cleanup(s.Close)
	m.svc = fixtureService(s)
	m.svc.host = "antigravity"
	m.svc.wait = func(context.Context, time.Duration) bool { return true }
	return m
}

func planCall(t *testing.T, p imageProject, svc service, start int, body string, success bool) string {
	t.Helper()
	var b bytes.Buffer
	svc.support = &supportReceiptWriter{command: "image-plan", host: svc.host, output: &b, compact: true, timings: newCommandTimings()}
	err := p.execute(productionOptions{Start: start, Reviewed: start > 0}, strings.NewReader(body), false, svc.support, svc)
	if success != (err == nil) || !json.Valid(b.Bytes()) {
		t.Fatalf("stage %d err=%v %s", start, err, b.String())
	}
	return b.String()
}
func localCall(t *testing.T, args []string, input string, success bool) string {
	t.Helper()
	var buf bytes.Buffer
	err := run(args, strings.NewReader(input), &buf)
	if (err == nil) != success || !json.Valid(buf.Bytes()) {
		t.Fatalf("%v err=%v %s", args, err, buf.String())
	}
	return buf.String()
}
func recordList(p imageProject, start, n int, method string) string {
	var r handoffList
	for i := start; i < start+n; i++ {
		r.Items = append(r.Items, handoffItem{Record: p.record(i), Method: method})
	}
	b, _ := json.Marshal(r)
	return string(b)
}

func TestProductionStagesAndRecovery(t *testing.T) {
	m := productionServer(t)
	p := imageProject{dir: t.TempDir(), id: "scene"}
	body := `{"shared":{"operation":"generate","model":"gpt-image-2.6","prompt":"portrait","parts":{"01":"original","02":"cape"},"parameters":{"quality":"high","image_size":"4K"}},"items":[{"label":"a"},{"label":"b","parts":{"02":"cloak"}},{"label":"c","parts":{"01":null}},{"label":"d","parts":{"03":"side"}},{"label":"e","operation":"edit","media_operation":"image_edit","parts":{"02":"detail"},"attachments":[{"field":"image","path":"#a"}]}]}`
	first := planCall(t, p, m.svc, 0, body, true)
	if len(m.prompts) != 4 || m.prompts[1] != "portrait\noriginal\ncloak" || m.prompts[2] != "portrait\ncape" || strings.Contains(first, "portrait") || strings.Contains(first, "support") {
		t.Fatal(first, m.prompts)
	}
	args := []string{"image-state", "--plan", p.id, "--output-dir", p.dir}
	state := localCall(t, args, "", true)
	if !strings.Contains(state, "verify_local_then_deliver") || strings.Contains(state, "portrait") {
		t.Fatal(state)
	}
	planCall(t, p, m.svc, 4, "", false)
	planCall(t, p, m.svc, 0, body, false)
	planCall(t, imageProject{dir: p.dir, id: "copy"}, m.svc, 0, body, false)
	if len(m.prompts) != 4 {
		t.Fatal("duplicate submissions")
	}
	got := localCall(t, []string{"resume", "--host", "antigravity", "--record", p.record(0), "--output-dir", p.dir, "--compact"}, "", true)
	if !strings.Contains(got, "downloaded_awaiting_host_delivery") {
		t.Fatal(got)
	}
	preview := localCall(t, []string{"image-preview", "--output-dir", p.dir}, recordList(p, 0, 4, ""), true)
	var review struct {
		File  string `json:"review_only"`
		Index []any  `json:"originals"`
	}
	if json.Unmarshal([]byte(preview), &review) != nil || len(review.Index) != 4 || !validMediaFile(review.File, "image/jpeg") {
		t.Fatal(preview)
	}
	before, _ := loadTaskRecord(p.record(0))
	if before.deliveryComplete() {
		t.Fatal("preview implicitly delivered")
	}
	localCall(t, []string{"delivered-batch"}, recordList(p, 0, 4, "rendered_inline"), true)
	localCall(t, []string{"delivered-batch"}, recordList(p, 0, 4, "attached"), false)
	state = localCall(t, args, "", true)
	if !strings.Contains(state, `"next_start":4`) {
		t.Fatal(state)
	}
	wrong := m.svc
	wrong.host = "other"
	planCall(t, p, wrong, 4, "", false)
	planCall(t, p, m.svc, 4, "", true)
	planCall(t, p, m.svc, 4, "", false)
	if len(m.prompts) != 5 || len(m.refs[4]) != 1 || !bytes.Equal(m.refs[4][0], fixturePNG(t)) {
		t.Fatal("tail not bound to original")
	}
	localCall(t, []string{"delivered-batch"}, recordList(p, 4, 1, "attached"), true)
	note := []string{"image-note", "--plan", p.id, "--output-dir", p.dir}
	localCall(t, note, `{"revision":0,"goal":"one","active":"v2","confirmed":["a"],"retired":["v1"],"todo":"inspect"}`, true)
	localCall(t, note, `{"revision":0,"goal":"stale"}`, false)
	localCall(t, note, `{"revision":1,"active":"v1"}`, false)
	state = localCall(t, args, "", true)
	if !strings.Contains(state, `"delivered":5`) || !strings.Contains(state, "inspect") {
		t.Fatal(state)
	}
	next := imageProject{dir: p.dir, id: "detail"}
	planCall(t, next, m.svc, 0, `{"from":{"plan":"scene","index":1},"items":[{"label":"v2","parts":{"01":null,"02":"new cape","03":"shoulder"}}]}`, true)
	if got := m.prompts[5]; got != "portrait\nnew cape\nshoulder" {
		t.Fatal(got)
	}
	for _, path := range []string{next.record(0), next.file("cursor")} {
		b, _ := os.ReadFile(path)
		if bytes.Contains(b, []byte("new cape")) {
			t.Fatal("prompt leaked into technical record")
		}
	}
}

func TestProductionIndependentEditsAndDependencies(t *testing.T) {
	m := productionServer(t)
	dir := t.TempDir()
	p := imageProject{dir: dir, id: "edit"}
	ref := filepath.Join(dir, "hero.png")
	second := filepath.Join(dir, "other.png")
	png := fixturePNG(t)
	other := makeTestPNG(t, 40, 40, false)
	os.WriteFile(ref, png, 0600)
	os.WriteFile(second, other, 0600)
	body := fmt.Sprintf(`{"shared":{"operation":"edit","media_operation":"image_edit","model":"gpt-image-2.6","prompt":"fix","attachments":[{"field":"image","path":"@hero"}]},"assets":{"hero":%q},"items":[{"label":"one"},{"label":"two","attachments":[{"field":"image","path":"@hero"},{"field":"image","path":%q}]},{"label":"three","depends_on":["one"],"prompt":"changed"}]}`, ref, second)
	planCall(t, p, m.svc, 0, body, true)
	if len(m.refs) != 2 || len(m.refs[0]) != 1 || len(m.refs[1]) != 2 || !bytes.Equal(m.refs[1][0], png) || !bytes.Equal(m.refs[1][1], other) {
		t.Fatal("wrong original bytes or order")
	}
	localCall(t, []string{"delivered-batch"}, recordList(p, 0, 2, "path_presented"), true)
	os.WriteFile(ref, other, 0600)
	planCall(t, p, m.svc, 2, "", false)
	if len(m.prompts) != 2 {
		t.Fatal("changed reference submitted")
	}
	os.WriteFile(ref, png, 0600)
	planCall(t, p, m.svc, 2, "", true)
	if len(m.prompts) != 3 {
		t.Fatal(m.prompts)
	}
}

func TestProductionSharedComparisonAndFailures(t *testing.T) {
	m := productionServer(t)
	dir := t.TempDir()
	var out, metrics bytes.Buffer
	sw := &supportReceiptWriter{output: &out, compact: true, metrics: &metrics, timings: newCommandTimings(), command: "image-batch"}
	svc := m.svc
	svc.support = sw
	body := `{"shared":{"operation":"generate","prompt":"one brief"},"items":[{"model":"gpt-image-2.6"},{"model":"gpt-image-2.6-flare"}]}`
	if err := executeImageBatch(dir, strings.NewReader(body), false, sw, svc); err != nil {
		t.Fatal(err, out.String())
	}
	if len(m.prompts) != 2 || m.prompts[0] != m.prompts[1] || m.models[0] == m.models[1] {
		t.Fatal(m.models, m.prompts)
	}
	var stats map[string]any
	if json.Unmarshal(metrics.Bytes(), &stats) != nil || stats["receipt_bytes"] != float64(out.Len()) || stats["batch_success_ratio"] != float64(1) || strings.Contains(metrics.String(), dir) {
		t.Fatal(metrics.String())
	}
	p := imageProject{dir: dir, id: "cut"}
	body = `{"shared":{"operation":"generate","model":"gpt-image-2.6"},"items":[{"label":"x","prompt":"safe"},{"label":"y","prompt":"unknown"},{"label":"z","prompt":"never"}]}`
	res := planCall(t, p, svc, 0, body, true)
	for _, v := range []string{"submission_unknown", "not_submitted", "support", "downloaded", "unknown"} {
		if !strings.Contains(res, v) {
			t.Fatal(res)
		}
	}
	planCall(t, p, svc, 0, body, false)
	if len(m.prompts) != 4 {
		t.Fatal(m.prompts)
	}
	r, e := loadTaskRecord(p.record(1))
	if e != nil || r.SubmissionOutcome != "unknown" || r.TaskID != "" {
		t.Fatal(r, e)
	}
	if !strings.Contains(localCall(t, []string{"image-state", "--plan", p.id, "--output-dir", dir}, "", true), "not_submitted") {
		t.Fatal("missing stopped item")
	}
}

func TestProductionInterruptionThenSameTask(t *testing.T) {
	m := productionServer(t)
	p := imageProject{dir: t.TempDir(), id: "pause"}
	ctx, cancel := context.WithCancel(context.Background())
	svc := m.svc
	svc.parentCtx = ctx
	svc.wait = func(context.Context, time.Duration) bool { cancel(); return false }
	res := planCall(t, p, svc, 0, `{"items":[{"label":"a","model":"gpt-image-2.6","operation":"generate","prompt":"interrupt"}]}`, true)
	if !strings.Contains(res, "api_request_cancelled") {
		t.Fatal(res)
	}
	r, e := loadTaskRecord(p.record(0))
	if e != nil || r.TaskID != "paused" || r.WaitWindowsCompleted != 0 {
		t.Fatal(r, e)
	}
	var b bytes.Buffer
	if e = executeUnifiedResume(p.record(0), p.dir, &b, m.svc); e != nil || len(m.prompts) != 1 || m.gets != 2 {
		t.Fatal(e, b.String())
	}
	b.Reset()
	if e = executeUnifiedResume(p.record(0), p.dir, &b, m.svc); e != nil || len(m.prompts) != 1 || m.gets != 2 {
		t.Fatal(e, b.String())
	}
}

func TestProductionIsolationAndDryRun(t *testing.T) {
	body := `{"items":[{"label":"a","operation":"generate","model":"gpt-image-2.6","prompt":"first"}]}`
	for _, id := range []string{"first", "second"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			args := []string{"image-plan", "--host", "antigravity", "--plan", "same", "--output-dir", dir, "--dry-run"}
			localCall(t, args, body, true)
			if files, _ := os.ReadDir(dir); len(files) != 0 {
				t.Fatal("dry-run wrote state")
			}
			unlock, e := lockTaskRecord(filepath.Join(dir, "pt-project"))
			if e != nil {
				t.Fatal(e)
			}
			localCall(t, args, body, false)
			unlock()
			for _, bad := range []string{strings.Replace(body, `"label":"a"`, `"label":"a","depends_on":["a"]`, 1), strings.Replace(body, `"first"`, `"first","prompt":"lost"`, 1), strings.Replace(body, "first", "https://example.com", 1)} {
				localCall(t, args, bad, false)
			}
			m := productionServer(t)
			planCall(t, imageProject{dir: dir, id: "same"}, m.svc, 0, body, true)
		})
	}
}

func TestProductionBoundedHistory(t *testing.T) {
	p := imageProject{dir: t.TempDir(), id: "active"}
	m := productionServer(t)
	planCall(t, p, m.svc, 0, `{"items":[{"label":"a","model":"gpt-image-2.6","operation":"generate","prompt":"active"}]}`, true)
	snapshot := func() string {
		var b bytes.Buffer
		if p.state(&b) != nil {
			t.Fatal("state")
		}
		return b.String()
	}
	initial := snapshot()
	prior, _ := os.ReadFile(p.record(0))
	t.Logf("one current v1 record=%d active summary=%d", len(prior), len(initial))
	r, _ := loadTaskRecord(p.record(0))
	img, _ := os.ReadFile(r.Downloaded[0])
	var total int
	for i := 0; i < 1000; i++ {
		path := filepath.Join(p.dir, fmt.Sprintf("old-%04d.png", i))
		if os.WriteFile(path, img, 0600) != nil {
			t.Fatal("image fixture")
		}
		old := r
		old.TaskID = fmt.Sprintf("old-%04d", i)
		old.Downloaded = nil
		old.DownloadProofs = nil
		b, _ := json.Marshal(old)
		total += len(b)
		if os.WriteFile(filepath.Join(p.dir, fmt.Sprintf("old-%04d.task.json", i)), b, 0600) != nil {
			t.Fatal("record fixture")
		}
	}
	start := time.Now()
	for i := 0; i < 100; i++ {
		if snapshot() != initial {
			t.Fatal("history changed active summary")
		}
	}
	t.Logf("history_bytes=%d summary_bytes=%d average=%s", total, len(initial), time.Since(start)/100)
}

func TestProductionStopConditions(t *testing.T) {
	m := productionServer(t)
	p := imageProject{dir: t.TempDir(), id: "stop"}
	body := `{"shared":{"operation":"generate","model":"gpt-image-2.6"},"items":[{"label":"x","prompt":"reconcile"},{"label":"y","prompt":"never"}]}`
	got := planCall(t, p, m.svc, 0, body, false)
	if len(m.prompts) != 1 || !strings.Contains(got, `"reconciliation_required":true`) || !strings.Contains(got, "not_submitted") {
		t.Fatal(got)
	}
	localCall(t, []string{"delivered-batch"}, recordList(p, 0, 1, "attached"), false)
	for _, bad := range []string{
		`{"shared":{"model":"gpt-image-2.6","operation":"generate","prompt":"one"},"items":[null,{}]}`,
		`{"shared":{"model":"gpt-image-2.6","operation":"generate","prompt":"one"},"items":[{},{}]}`,
		`{"items":[{"operation":"generate","model":"fixture-missing","prompt":"one","parameters":{"image_size":"2K"}},{"operation":"generate","model":"gpt-image-2.6","prompt":"two"}]}`,
	} {
		var out bytes.Buffer
		if executeImageBatch(p.dir, strings.NewReader(bad), false, &out, m.svc) == nil {
			t.Fatal(out.String())
		}
	}
	if len(m.prompts) != 1 || m.gets != 0 {
		t.Fatal("offline validation touched the network")
	}
}

func TestProductionPartialAcknowledgement(t *testing.T) {
	m := productionServer(t)
	p := imageProject{dir: t.TempDir(), id: "ack"}
	planCall(t, p, m.svc, 0, `{"shared":{"model":"gpt-image-2.6","operation":"generate"},"items":[{"label":"a","prompt":"one"},{"label":"b","prompt":"two"}]}`, true)
	bad, _ := loadTaskRecord(p.record(1))
	if os.WriteFile(bad.Downloaded[0], []byte("changed"), 0600) != nil {
		t.Fatal("fixture")
	}
	localCall(t, []string{"delivered-batch"}, recordList(p, 0, 2, "attached"), false)
	good, _ := loadTaskRecord(p.record(0))
	bad, _ = loadTaskRecord(p.record(1))
	if !good.deliveryComplete() || bad.deliveryComplete() || len(m.prompts) != 2 || m.gets != 2 {
		t.Fatal("partial delivery was lost or invented")
	}
}

func TestProductionSingleEditOriginals(t *testing.T) {
	m := productionServer(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "sample.png")
	data := makeTestPNG(t, 2500, 1250, false)
	if len(data) <= 1<<20 || os.WriteFile(file, data, 0600) != nil {
		t.Fatal("expected large png")
	}
	req := taskRequest{Operation: "edit", Model: "gpt-image-2.6", MediaOperation: "image_edit", Prompt: "change one detail", Attachments: []attachment{{Field: "image", Path: file}}}
	var out, metrics bytes.Buffer
	svc := m.svc
	svc.support = &supportReceiptWriter{command: "image", output: &out, timings: newCommandTimings(), compact: true, metrics: &metrics}
	if err := executeOneStepMedia("image", "", dir, req, false, svc.support, svc); err != nil {
		t.Fatal(err, out.String())
	}
	if len(m.refs) != 1 || len(m.refs[0]) != 1 || !bytes.Equal(m.refs[0][0], data) {
		t.Fatal("changed reference")
	}
	var stat map[string]any
	if json.Unmarshal(metrics.Bytes(), &stat) != nil || stat["attachments_us"].(float64) <= 0 || stat["submission_us"].(float64) <= 0 {
		t.Fatal(metrics.String())
	}
}

func TestProductionPromptEquivalence(t *testing.T) {
	const base = "保留原始人物、镜头焦距、构图及光线，披风完整，背景中不要出现文字。"
	views := []string{"正面", "侧面", "背面", "俯拍"}
	text := strings.Repeat(base, 8)
	shared := imageBatchItemRequest{Operation: "generate", Model: "gpt-image-2.6", Prompt: text}
	var old, next imageBatchRequest
	next.Shared = &shared
	for _, view := range views {
		full := shared
		full.Prompt += "\n" + view
		old.Items = append(old.Items, full)
		next.Items = append(next.Items, imageBatchItemRequest{Parts: map[string]*string{"view": &view}})
	}
	a, _ := json.Marshal(old)
	b, _ := json.Marshal(next)
	expanded, e := decodeImageBatchRequest(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	for i, it := range expanded.Items {
		if it.Prompt != old.Items[i].Prompt {
			t.Fatal("prompt mismatch")
		}
	}
	t.Logf("four full inputs=%d shared=%d", len(a), len(b))
}

func TestProductionRetryDeferralIsPerTask(t *testing.T) {
	for _, delayed := range []bool{true, false} {
		dir := t.TempDir()
		path := filepath.Join(dir, "record.json")
		r := taskRecord{Format: taskRecordFormat, Kind: "image", TaskID: "delay", Status: "pending", RequestedCount: 1}
		if delayed {
			r.RetryNotBefore = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
		}
		if err := saveTaskRecord(path, r, true); err != nil {
			t.Fatal(err)
		}
		result, err := recordBatchWindowEnded(path, true, "antigravity", dir, profileService())
		if err != nil || delayed != (result.NextStep == "await_user") || delayed != (len(result.NextCommand) == 0) {
			t.Fatal(result, err)
		}
	}
}
