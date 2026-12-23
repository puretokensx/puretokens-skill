package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var isolatedQA = reviewCapabilities{Vision: true, Isolated: true, Authorized: true}
var inlineQA = reviewCapabilities{Vision: true, Inline: true}

func qaJSON(t *testing.T, v any) string {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func qaCall(t *testing.T, p imageProject, cmd string, q any, ok bool) string {
	t.Helper()
	return localCall(t, []string{cmd, "--plan", p.id, "--output-dir", p.dir}, qaJSON(t, q), ok)
}
func qaBegin(t *testing.T, p imageProject, rev int, sel reviewSelection, caps reviewCapabilities, force bool) reviewView {
	t.Helper()
	out := qaCall(t, p, "image-review", reviewRequest{reviewSelection: sel, Capabilities: caps, Revision: &rev, Force: force}, true)
	var v reviewView
	if json.Unmarshal([]byte(out), &v) != nil || v.Revision != rev+1 {
		t.Fatal(out)
	}
	return v
}
func qaReport(v reviewView) reviewRequest {
	q := reviewRequest{Revision: &v.Revision, Capabilities: isolatedQA}
	for _, row := range v.Items {
		if row.Status == "pending" && row.SameAs == "" {
			q.Results = append(q.Results, reviewResult{Label: row.Label, Version: row.Version, SHA: row.SHA, visualFindings: visualFindings{Facts: "fixture observation", Fit: "matches", Uncertain: "not a live review"}})
		}
	}
	return q
}
func qaFixture(t *testing.T, n int) (imageProject, *productionFixture) {
	t.Helper()
	m := productionServer(t)
	p := imageProject{dir: t.TempDir(), id: "series"}
	req := productionRecipe{Shared: &imageBatchItemRequest{Model: "gpt-image-2.6", Operation: "generate"}}
	for i := 0; i < n; i++ {
		req.Items = append(req.Items, imageBatchItemRequest{Label: fmt.Sprintf("a%d", i), Prompt: fmt.Sprintf("private brief %d", i)})
	}
	planCall(t, p, m.svc, 0, qaJSON(t, req), true)
	return p, m
}
func TestReviewRoutesAndReadOnly(t *testing.T) {
	p, m := qaFixture(t, 2)
	before, _ := os.ReadFile(p.record(0))
	entries, _ := os.ReadDir(p.dir)
	for _, tc := range []struct {
		caps  reviewCapabilities
		route string
	}{
		{isolatedQA, "isolated"}, {inlineQA, "inline"}, {reviewCapabilities{Vision: true, Isolated: true}, "pending"},
		{reviewCapabilities{Authorized: true, Isolated: true}, "pending"}, {reviewCapabilities{}, "pending"},
	} {
		raw := qaCall(t, p, "image-review-input", reviewRequest{reviewSelection: reviewSelection{Target: "face"}, Capabilities: tc.caps}, true)
		var v reviewView
		if json.Unmarshal([]byte(raw), &v) != nil || v.Route != tc.route || len(v.Items) != 2 || v.Items[1].SameAs != "a0" || v.Items[1].Original != "" || (v.Items[0].Original != "") != (tc.route != "pending") || strings.Contains(raw, "private brief") {
			t.Fatal(raw)
		}
	}
	localCall(t, []string{"image-review-input", "--plan", p.id, "--output-dir", p.dir, "--metrics", p.file("metrics")}, "{}", false)
	after, _ := os.ReadDir(p.dir)
	if len(after) != len(entries) {
		t.Fatal("read-only wrote files")
	}
	v := qaBegin(t, p, 0, reviewSelection{Target: "face"}, reviewCapabilities{}, false)
	if v.Route != "pending" {
		t.Fatal(v)
	}
	q := qaReport(v)
	q.Capabilities = reviewCapabilities{}
	qaCall(t, p, "image-review", q, false)
	// The delegate never returned. New host can recover the exact outstanding inputs.
	state := qaCall(t, p, "image-state", nil, true)
	if !strings.Contains(state, `"route":"pending"`) || strings.Contains(state, "private brief") {
		t.Fatal(state)
	}
	raw := qaCall(t, p, "image-review-input", reviewRequest{Revision: &v.Revision, Capabilities: inlineQA}, true)
	if json.Unmarshal([]byte(raw), &v) != nil || v.Route != "inline" || v.Items[0].Original == "" {
		t.Fatal(raw)
	}
	q = qaReport(v)
	q.Capabilities = inlineQA
	qaCall(t, p, "image-review", q, true)
	qaCall(t, p, "image-review", q, false)
	afterRecord, _ := os.ReadFile(p.record(0))
	if !bytes.Equal(before, afterRecord) || m.gets != 2 || len(m.prompts) != 2 {
		t.Fatal("review touched delivery or network")
	}
	raw = qaCall(t, p, "image-state", nil, true)
	if strings.Count(raw, `"status":"reviewed"`) != 2 || !strings.Contains(raw, `"delivered":0`) || strings.Contains(raw, "private brief") {
		t.Fatal(raw)
	}
}
func TestReviewFreshnessAndUserReversal(t *testing.T) {
	p, m := qaFixture(t, 5)
	sel := reviewSelection{Target: "identity"}
	for _, role := range []string{"hero", "costume", "scene"} {
		ref := filepath.Join(p.dir, role+".png")
		if os.WriteFile(ref, fixturePNG(t), 0600) != nil {
			t.Fatal(role)
		}
		sel.References = append(sel.References, reviewReference{role, ref})
	}
	v := qaBegin(t, p, 0, sel, isolatedQA, false)
	if len(v.References) != 3 || v.Route != "isolated" {
		t.Fatal(v)
	}
	q := qaReport(v)
	localCall(t, []string{"delivered-batch"}, recordList(p, 0, 4, "path_presented"), true)
	planCall(t, p, m.svc, 4, "", false)
	if !strings.Contains(qaCall(t, p, "image-state", nil, true), "review_pending") {
		t.Fatal("delivery satisfied review")
	}
	for _, mutate := range []func(*reviewResult){
		func(r *reviewResult) { r.Label = "wrong" }, func(r *reviewResult) { r.SHA = "bad" }, func(r *reviewResult) { r.Version = "v0" },
		func(r *reviewResult) { r.Facts = "data:image/png;base64,invalid" }, func(r *reviewResult) { r.Change = "https://example.org" },
	} {
		bad := qaReport(v)
		mutate(&bad.Results[0])
		qaCall(t, p, "image-review", bad, false)
	}
	qaCall(t, p, "image-review", q, true)
	reused := qaBegin(t, p, 2, sel, isolatedQA, false)
	if reused.Route != "complete" || reused.Items[0].Original != "" || len(reused.References) != 0 {
		t.Fatal(reused)
	}
	other := sel
	other.Target = "clothing"
	if qaBegin(t, p, 3, other, isolatedQA, false).Route != "isolated" {
		t.Fatal("new target reused")
	}
	if qaBegin(t, p, 4, sel, isolatedQA, false).Route != "complete" {
		t.Fatal("lost old finding")
	}
	v = qaBegin(t, p, 5, sel, isolatedQA, true)
	if v.Route != "isolated" {
		t.Fatal("force ignored")
	}
	qaCall(t, p, "image-review", qaReport(v), true)
	ref := sel.References[0].Path
	info, _ := os.Stat(ref)
	b, _ := os.ReadFile(ref)
	b[len(b)-1] ^= 1
	if os.WriteFile(ref, b, 0600) != nil || os.Chtimes(ref, info.ModTime(), info.ModTime()) != nil {
		t.Fatal("mutate")
	}
	stale := qaCall(t, p, "image-state", nil, true)
	if strings.Contains(stale, "fixture observation") || !strings.Contains(stale, "check_originals") {
		t.Fatal(stale)
	}
	planCall(t, p, m.svc, 4, "", false)
	if os.WriteFile(ref, fixturePNG(t), 0600) != nil {
		t.Fatal("restore reference")
	}
	note := map[string]any{"revision": 0, "goal": "test", "active": "a1", "retired": []string{"a0"}, "reasons": map[string]string{"a0": "wardrobe"}, "references": map[string]string{"hero": ref}}
	qaCall(t, p, "image-note", note, true)
	note = map[string]any{"revision": 1, "active": "a0", "confirmed": []string{"a0"}}
	qaCall(t, p, "image-note", note, false)
	note["restore"] = []string{"a0"}
	qaCall(t, p, "image-note", note, true)
	qaCall(t, p, "image-note", note, false)
	planCall(t, p, m.svc, 4, "", true)
	raw := qaCall(t, p, "image-state", nil, true)
	if !strings.Contains(raw, `"active":"a0"`) || strings.Contains(raw, "fixture observation") {
		t.Fatal(raw)
	}
	v = qaBegin(t, p, 7, sel, isolatedQA, false)
	if v.Route != "complete" {
		t.Fatal("identical bytes not reused across names")
	}
	r, _ := loadTaskRecord(p.record(4))
	if os.WriteFile(r.Downloaded[0], []byte("changed"), 0600) != nil {
		t.Fatal("tamper")
	}
	stale = qaCall(t, p, "image-state", nil, true)
	if strings.Contains(stale, "fixture observation") || !strings.Contains(stale, "stale") {
		t.Fatal(stale)
	}
	qaCall(t, p, "image-review-input", reviewRequest{Capabilities: isolatedQA}, false)
	if len(m.prompts) != 5 || m.gets != 5 {
		t.Fatal("additional calls")
	}
}
func TestReviewStandaloneAndScope(t *testing.T) {
	p, _ := qaFixture(t, 1)
	r, _ := loadTaskRecord(p.record(0))
	sel := reviewSelection{Target: "continuity", Items: []reviewAsset{{"hero", "v1", p.record(0), r.TaskID, 0}}}
	side := imageProject{p.dir, "external"}
	v := qaBegin(t, side, 0, sel, isolatedQA, false)
	if v.Items[0].Original != r.Downloaded[0] {
		t.Fatal(v)
	}
	qaCall(t, side, "image-review", qaReport(v), true)
	if !strings.Contains(qaCall(t, side, "image-state", nil, true), "fixture observation") {
		t.Fatal("no recovery")
	}
	qaCall(t, imageProject{t.TempDir(), "external"}, "image-review-input", reviewRequest{reviewSelection: sel}, false)
	sel.Items[0].Task = "wrong"
	qaCall(t, side, "image-review-input", reviewRequest{reviewSelection: sel}, false)
	sel.Items[0].Task = r.TaskID
	if os.Symlink(p.record(0), p.file("link")) == nil {
		sel.Items[0].Record = p.file("link")
		qaCall(t, side, "image-review-input", reviewRequest{reviewSelection: sel}, false)
	}
	for _, change := range []func(*taskRecord){
		func(r *taskRecord) { r.ReconciliationRequired = true }, func(r *taskRecord) { r.SubmissionOutcome = "unknown" }, func(r *taskRecord) { r.Status = "pending" },
	} {
		bad := r
		change(&bad)
		if saveProject(p.record(0), bad, false) != nil {
			t.Fatal("record")
		}
		qaCall(t, side, "image-review-input", reviewRequest{}, false)
	}
}

func TestReviewLongRun(t *testing.T) {
	for _, n := range []int{20, 100} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			t.Parallel()
			start := time.Now()
			p, m := qaFixture(t, n)
			rev, checks, bytesOut := 0, 0, 0
			for offset := 0; offset < n; offset += 4 {
				if offset > 0 {
					planCall(t, p, m.svc, offset, "", true)
				}
				v := qaBegin(t, p, rev, reviewSelection{Target: "identity"}, isolatedQA, false)
				rev = v.Revision
				bytesOut += len(qaJSON(t, v)) + 1
				if v.Route != "complete" {
					q := qaReport(v)
					checks += len(q.Results)
					bytesOut += len(qaCall(t, p, "image-review", q, true))
					rev++
				}
				localCall(t, []string{"delivered-batch"}, recordList(p, offset, 4, "path_presented"), true)
			}
			if len(m.prompts) != n || m.gets != n || checks != 1 {
				t.Fatal(n, len(m.prompts), m.gets, checks)
			}
			elapsed := time.Since(start)
			start = time.Now()
			var raw string
			for i := 0; i < 100; i++ {
				raw = qaCall(t, p, "image-state", nil, true)
			}
			if !strings.Contains(raw, `"next_step":"done"`) || len(raw) > 8192 {
				t.Fatal(raw)
			}
			t.Logf("same pixels n=%d checks=%d elapsed=%v review_output=%d state=%d restore=%v", n, checks, elapsed, bytesOut, len(raw), time.Since(start)/100)
		})
	}
}

// Use the real multipart parser and task lifecycle on loopback. Substitute only
// the returned pixels, so success cannot depend on all fixture images matching.
func variedImages(t *testing.T, m *productionFixture, delay time.Duration) {
	t.Helper()
	base := m.svc.client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	m.svc.client.Transport = pollingFixtureTransport(func(r *http.Request) (*http.Response, error) {
		time.Sleep(delay)
		res, err := base.RoundTrip(r)
		if err != nil || !strings.HasSuffix(r.URL.Path, "/content") {
			return res, err
		}
		res.Body.Close()
		sum := sha256.Sum256([]byte(r.URL.Path))
		img := image.NewRGBA(image.Rect(0, 0, 4, 2))
		copy(img.Pix, sum[:])
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			return nil, err
		}
		res.Body = io.NopCloser(&b)
		res.ContentLength = int64(b.Len())
		res.Header.Set("Content-Length", fmt.Sprint(b.Len()))
		return res, nil
	})
}
func TestReviewEdits(t *testing.T) {
	m := productionServer(t)
	variedImages(t, m, 10*time.Millisecond)
	p := imageProject{t.TempDir(), "edits"}
	refs := []reviewReference{}
	paths := []string{}
	originals := [][]byte{}
	for i, role := range []string{"previous", "lead", "support", "location"} {
		path := filepath.Join(p.dir, role+".png")
		data := makeTestPNG(t, 40+i, 40, false)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
		originals = append(originals, data)
		if i > 0 {
			refs = append(refs, reviewReference{role, path})
		}
	}
	start := time.Now()
	uploaded := 0
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		rec := p.record(i)
		req := taskRequest{Operation: "edit", Model: "gpt-image-2.6", MediaOperation: "image_edit", Prompt: fmt.Sprintf("private edit %d", i), Parameters: map[string]any{"quality": "high", "image_size": "4K"}}
		for _, path := range paths {
			req.Attachments = append(req.Attachments, attachment{Field: "image", Path: path})
		}
		qaCall(t, p, "image-note", creativeNote{Revision: i, Goal: "continuity", Records: []string{rec}, Active: fmt.Sprint(i)}, true)
		if i == 0 && !strings.Contains(qaCall(t, p, "image-state", nil, true), `"status":"unknown"`) {
			t.Fatal("missing record was not unknown")
		}
		var b bytes.Buffer
		svc := m.svc
		svc.support = &supportReceiptWriter{command: "image", output: &b, timings: newCommandTimings(), compact: true}
		if err := executeOneStepMedia("image", rec, p.dir, req, false, svc.support, svc); err != nil {
			t.Fatal(err, b.String())
		}
		if len(m.refs) != i+1 || len(m.refs[i]) != len(originals) {
			t.Fatal("wrong number of uploads")
		}
		for j, orig := range originals {
			if !bytes.Equal(m.refs[i][j], orig) {
				t.Fatal("original changed", i, j)
			}
			uploaded += len(orig)
		}
		r, e := loadTaskRecord(rec)
		if e != nil {
			t.Fatal(e)
		}
		sel := reviewSelection{Target: "continuity", References: refs, Items: []reviewAsset{{"asset", fmt.Sprintf("v%d", i), rec, r.TaskID, 0}}}
		v := qaBegin(t, p, 2*i, sel, isolatedQA, false)
		if v.Route != "isolated" || seen[v.Items[0].SHA] {
			t.Fatal("new pixels missed", i)
		}
		seen[v.Items[0].SHA] = true
		qaCall(t, p, "image-review", qaReport(v), true)
		localCall(t, []string{"delivered-batch"}, recordList(p, i, 1, "path_presented"), true)
		paths[0] = r.Downloaded[0]
		originals[0], e = os.ReadFile(paths[0])
		if e != nil {
			t.Fatal(e)
		}
	}
	if len(m.prompts) != 20 || m.gets != 20 {
		t.Fatal("unexpected network calls")
	}
	for _, file := range []string{p.file("review"), p.file("note"), p.record(19)} {
		data, e := os.ReadFile(file)
		if e != nil || bytes.Contains(data, []byte("private edit")) {
			t.Fatal("prompt retention")
		}
	}
	t.Logf("20 edits wall=%v POST=%d GET=%d original_bytes=%d", time.Since(start), len(m.prompts), m.gets, uploaded)
}

func TestReviewDistinct(t *testing.T) {
	for _, review := range []bool{false, true} {
		t.Run(fmt.Sprintf("review-%t", review), func(t *testing.T) {
			m := productionServer(t)
			variedImages(t, m, 0)
			p := imageProject{t.TempDir(), "set"}
			req := productionRecipe{Shared: &imageBatchItemRequest{Model: "gpt-image-2.6", Operation: "generate"}}
			for i := 0; i < 100; i++ {
				req.Items = append(req.Items, imageBatchItemRequest{Label: fmt.Sprintf("a%d", i), Prompt: fmt.Sprintf("private brief %d", i)})
			}
			body := qaJSON(t, req)
			start := time.Now()
			seen := map[string]bool{}
			output, rev, reviewBytes, imageBytes := 0, 0, 0, 0
			var overhead time.Duration
			for i := 0; i < 100; i += 4 {
				output += len(planCall(t, p, m.svc, i, body, true))
				body = ""
				for j := i; j < i+4; j++ {
					r, err := loadTaskRecord(p.record(j))
					if err != nil {
						t.Fatal(err)
					}
					proof := r.DownloadProofs[0]
					imageBytes += int(proof.Bytes)
					seen[proof.SHA256] = true
				}
				if review {
					tick := time.Now()
					v := qaBegin(t, p, rev, reviewSelection{Target: "continuity"}, isolatedQA, false)
					q := qaReport(v)
					if len(q.Results) != 4 {
						t.Fatal("omitted original")
					}
					reviewBytes += len(qaJSON(t, v)) + 1
					if i == 0 {
						partial := q
						partial.Results = q.Results[:2]
						reviewBytes += len(qaCall(t, p, "image-review", partial, true))
						raw := qaCall(t, p, "image-review-input", reviewRequest{Capabilities: isolatedQA}, true)
						reviewBytes += len(raw)
						var recovered reviewView
						if json.Unmarshal([]byte(raw), &recovered) != nil || strings.Count(raw, `"original":`) != 2 {
							t.Fatal(raw)
						}
						q = qaReport(recovered)
						if len(q.Results) != 2 {
							t.Fatal("rechecked completed work")
						}
					}
					reviewBytes += len(qaCall(t, p, "image-review", q, true))
					rev = *q.Revision + 1
					overhead += time.Since(tick)
				}
				output += len(localCall(t, []string{"delivered-batch"}, recordList(p, i, 4, "path_presented"), true))
			}
			elapsed := time.Since(start)
			start = time.Now()
			var state string
			for i := 0; i < 50; i++ {
				state = qaCall(t, p, "image-state", nil, true)
			}
			if len(seen) != 100 || m.gets != 100 || len(m.prompts) != 100 || !strings.Contains(state, `"next_step":"done"`) || len(state) > 8192 {
				t.Fatalf("unique=%d gets=%d posts=%d state=%s", len(seen), m.gets, len(m.prompts), state)
			}
			t.Logf("100 distinct wall=%v review_duration=%v review_output=%d total_output=%d pixels_bytes=%d state=%d restore=%v", elapsed, overhead, reviewBytes, output+reviewBytes, imageBytes, len(state), time.Since(start)/50)
		})
	}
}

func TestReviewReferenceAndCheckpointBoundaries(t *testing.T) {
	p, m := qaFixture(t, 1)
	ref := filepath.Join(p.dir, "reference.png")
	if err := os.WriteFile(ref, fixturePNG(t), 0600); err != nil {
		t.Fatal(err)
	}
	sel := reviewSelection{Target: "face", References: []reviewReference{{"left", ref}}}
	v := qaBegin(t, p, 0, sel, isolatedQA, false)
	q := qaReport(v)
	if err := os.WriteFile(ref, makeTestPNG(t, 8, 8, false), 0600); err != nil {
		t.Fatal(err)
	}
	qaCall(t, p, "image-review", q, false)
	next := qaBegin(t, p, 1, sel, isolatedQA, false)
	qaCall(t, p, "image-review", q, false)
	qaCall(t, p, "image-review", qaReport(next), true)
	sel.References[0].Role = "right"
	if v := qaBegin(t, p, 3, sel, isolatedQA, false); v.Route != "isolated" {
		t.Fatal("role change didn't invalidate finding")
	}
	sheet := filepath.Join(p.dir, "review-123.jpg")
	if err := os.WriteFile(sheet, fixturePNG(t), 0600); err != nil {
		t.Fatal(err)
	}
	sel.References[0].Path = sheet
	qaCall(t, p, "image-review-input", reviewRequest{reviewSelection: sel, Capabilities: inlineQA}, false)
	if len(m.prompts) != 1 || m.gets != 1 {
		t.Fatal("review generated network traffic")
	}
}

func TestReviewBoundedCache(t *testing.T) {
	s := reviewSnapshot{Keys: []string{"keep", "new"}}
	for i := 0; i < reviewHistoryLimit; i++ {
		s.Cache = append(s.Cache, cachedFinding{Key: fmt.Sprint(i)})
	}
	s.Cache[0].Key = "keep"
	v := reviewView{OK: true, Items: []reviewRow{{Label: "a", Version: "1", SHA: "digest", Status: "pending", key: "new"}}}
	if !s.applyResults(qaReport(v).Results, v) || len(s.Cache) != reviewHistoryLimit || s.Cache[0].Key != "keep" || s.Cache[1].Key != "2" || s.Cache[len(s.Cache)-1].Key != "new" {
		t.Fatal("eviction lost a current finding")
	}
}

// Virtual time charges one 350 ms round trip per HTTP exchange and 512 kbit/s
// per request body. Only the loopback server sees the original bytes.
func TestReviewLimitedUplink(t *testing.T) {
	m := productionServer(t)
	base := m.svc.client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	var elapsed time.Duration
	calls := 0
	m.svc.client.Transport = pollingFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		elapsed += 350 * time.Millisecond
		if r.Method == "POST" {
			// Multipart edits can stream without Content-Length.
			data, err := io.ReadAll(r.Body)
			r.Body.Close()
			if err != nil {
				return nil, err
			}
			r.Body = io.NopCloser(bytes.NewReader(data))
			elapsed += time.Duration(len(data)) * time.Second / 64000
		}
		return base.RoundTrip(r)
	})
	p := imageProject{t.TempDir(), "slow"}
	path := filepath.Join(p.dir, "original.png")
	original := makeTestPNG(t, 1280, 720, false)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	req := productionRecipe{Items: []imageBatchItemRequest{{Label: "shot", Model: "gpt-image-2.6", Operation: "edit", MediaOperation: "image_edit", Prompt: "change lighting", Attachments: []attachment{{Field: "image", Path: path}}}}}
	planCall(t, p, m.svc, 0, qaJSON(t, req), true)
	if calls != 2 || elapsed < 15*time.Second || !bytes.Equal(original, m.refs[0][0]) {
		t.Fatal("unexpected transport")
	}
	before := elapsed
	v := qaBegin(t, p, 0, reviewSelection{Target: "lighting", References: []reviewReference{{"scene", path}}}, isolatedQA, false)
	qaCall(t, p, "image-review", qaReport(v), true)
	qaCall(t, p, "image-state", nil, true)
	qaCall(t, p, "image-review-input", reviewRequest{Capabilities: isolatedQA}, true)
	if elapsed != before || calls != 2 {
		t.Fatal("review used upload budget")
	}
	t.Logf("limited uplink original=%d virtual=%v added=%v", len(original), before, elapsed-before)
}
