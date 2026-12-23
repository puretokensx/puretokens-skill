package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// All visual judgments are supplied by the host. No model, credential,
// remote request or delivery command is reachable from this protocol.
type reviewCapabilities struct {
	Vision     bool `json:"vision,omitempty"`
	Isolated   bool `json:"isolated,omitempty"`
	Authorized bool `json:"authorized,omitempty"`
	Inline     bool `json:"inline,omitempty"`
}

func (c reviewCapabilities) route() string {
	if c.Vision && c.Isolated && c.Authorized {
		return "isolated"
	}
	if c.Vision && c.Inline {
		return "inline"
	}
	return "pending"
}

type reviewAsset struct {
	Label   string `json:"label"`
	Version string `json:"version"`
	Record  string `json:"record_path"`
	Task    string `json:"task_id"`
	Index   int    `json:"index"`
}
type reviewReference struct {
	Role string `json:"role"`
	Path string `json:"path"`
}
type reviewSelection struct {
	Target     string            `json:"target"`
	References []reviewReference `json:"references,omitempty"`
	Items      []reviewAsset     `json:"items,omitempty"`
}
type reviewRequest struct {
	reviewSelection
	Revision     *int               `json:"revision,omitempty"`
	Capabilities reviewCapabilities `json:"capabilities,omitempty"`
	Force        bool               `json:"force,omitempty"`
	Results      []reviewResult     `json:"results,omitempty"`
}
type visualFindings struct {
	Facts       string `json:"facts"`
	Fit         string `json:"fit"`
	Consistency string `json:"consistency,omitempty"`
	Defects     string `json:"defects,omitempty"`
	Change      string `json:"change,omitempty"`
	Uncertain   string `json:"uncertain,omitempty"`
}
type reviewResult struct {
	Label   string `json:"label"`
	Version string `json:"version"`
	SHA     string `json:"sha256"`
	visualFindings
}
type cachedFinding struct {
	Key string `json:"key"`
	visualFindings
}

// One bounded private snapshot per named project, updated by the main host
// with compare-and-swap. Only findings for current inputs leave the executor.
type reviewSnapshot struct {
	Plan      string          `json:"plan"`
	Revision  int             `json:"revision"`
	Stage     *int            `json:"stage,omitempty"`
	Selection reviewSelection `json:"selection"`
	Keys      []string        `json:"keys"`
	Cache     []cachedFinding `json:"cache,omitempty"`
}
type reviewRow struct {
	Label    string          `json:"label"`
	Version  string          `json:"version"`
	SHA      string          `json:"sha256,omitempty"`
	Original string          `json:"original,omitempty"`
	Status   string          `json:"status"`
	Delivery string          `json:"delivery,omitempty"`
	SameAs   string          `json:"same_as,omitempty"`
	Finding  *visualFindings `json:"finding,omitempty"`
	key      string
}
type reviewView struct {
	OK         bool              `json:"ok"`
	Revision   int               `json:"revision"`
	Target     string            `json:"target"`
	Route      string            `json:"route"`
	References []reviewReference `json:"references,omitempty"`
	Items      []reviewRow       `json:"items"`
}

const reviewHistoryLimit = 128

var unsafeReviewText = regexp.MustCompile("(?i)://|data:|base64|bearer |sk-[a-z0-9_-]{12,}|[A-Za-z0-9+/=_-]{80,}|[[:cntrl:]]")

func reviewText(s string) bool {
	return strings.TrimSpace(s) != "" && len(s) <= 512 && !unsafeReviewText.MatchString(s)
}
func (v visualFindings) valid() bool {
	b, _ := json.Marshal(v)
	return len(b) <= 1300 && reviewText(v.Facts) && reviewText(v.Fit) && !unsafeReviewText.MatchString(strings.Join([]string{v.Consistency, v.Defects, v.Change, v.Uncertain}, " "))
}

func (p imageProject) readReview() (reviewSnapshot, error) {
	var s reviewSnapshot
	err := readProject(p.file("review"), &s)
	if errors.Is(err, os.ErrNotExist) {
		return reviewSnapshot{Plan: p.id}, nil
	}
	if err != nil || s.Plan != p.id || s.Revision < 1 || len(s.Cache) > reviewHistoryLimit || len(s.Keys) != len(s.Selection.Items) || !p.validSelection(s.Selection) {
		return s, invalidRecipe
	}
	seen := map[string]bool{}
	for _, v := range s.Cache {
		if len(v.Key) != 64 || seen[v.Key] || !v.valid() {
			return s, invalidRecipe
		}
		seen[v.Key] = true
	}
	return s, nil
}
func (p imageProject) validSelection(s reviewSelection) bool {
	if !reviewText(s.Target) || len(s.Items) < 1 || len(s.Items) > maxImageBatchItems || len(s.References) > 8 {
		return false
	}
	labels := map[string]bool{}
	for _, it := range s.Items {
		if !recipeKey.MatchString(it.Label) || labels[it.Label] || !recipeKey.MatchString(it.Version) || !validTaskID(it.Task) || it.Index < 0 || it.Index >= maxImageCount || !filepath.IsAbs(it.Record) || filepath.Dir(it.Record) != filepath.Clean(p.dir) || !safeReviewPath(it.Record) {
			return false
		}
		labels[it.Label] = true
	}
	roles := map[string]bool{}
	for _, r := range s.References {
		if !recipeKey.MatchString(r.Role) || roles[r.Role] || !safeReviewPath(r.Path) || isImagePreview(r.Path) {
			return false
		}
		roles[r.Role] = true
	}
	return true
}
func isImagePreview(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	return strings.HasPrefix(name, "review-") && strings.HasSuffix(name, ".jpg")
}
func safeReviewPath(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path && len(path) <= 4096 && !strings.ContainsAny(path, "\x00\r\n") && !privateReference([]byte(path))
}
func (p imageProject) reviewState(s reviewSnapshot) reviewView {
	v := p.inspectReview(s, reviewCapabilities{}, false, false, true)
	v.References = s.Selection.References
	return v
}

func (p imageProject) selectReview(sel reviewSelection) (reviewSelection, *int, error) {
	var stage *int
	if _, e := os.Lstat(p.file("cursor")); !errors.Is(e, os.ErrNotExist) {
		c, err := p.cursor()
		if err != nil || len(sel.Items) != 0 {
			return sel, nil, invalidRecipe
		}
		stage = &c.Start
		for i, label := range c.Labels {
			path := p.record(c.Start + i)
			r, e := loadTaskRecord(path)
			if e != nil || slices.Contains(c.NotSubmitted, i) {
				return sel, nil, invalidRecipe
			}
			sel.Items = append(sel.Items, reviewAsset{label, p.id, path, r.TaskID, 0})
		}
	}
	if !p.validSelection(sel) {
		return sel, nil, invalidRecipe
	}
	return sel, stage, nil
}

// SHA-256, never name/mtime, is the cache identity. Reuse the streaming
// attachment snapshot for raster comparisons. Preserve download proof checks.
func referenceIdentity(refs []reviewReference, fresh bool) (string, error) {
	pins := map[string]string{}
	var values [][2]string
	for _, ref := range refs {
		if _, e := os.Lstat(ref.Path + ".incomplete"); !os.IsNotExist(e) {
			return "", invalidRecipe
		}
		fi, e := os.Lstat(ref.Path)
		if e != nil || !fi.Mode().IsRegular() {
			return "", invalidRecipe
		}
		if pins[ref.Path] == "" {
			files, e := openAttachments(taskRequest{Kind: "image", Attachments: []attachment{{Path: ref.Path, snapshot: fi}}})
			if e != nil {
				return "", invalidRecipe
			}
			f := files[0]
			closeAttachments(files)
			after, err := os.Lstat(ref.Path)
			if err != nil || !sameAttachment(fi, after) || !strings.HasPrefix(f.mimeType, "image/") || fresh && !validMediaFile(ref.Path, f.mimeType) {
				return "", invalidRecipe
			}
			pins[ref.Path] = hex.EncodeToString(f.digest[:])
		}
		values = append(values, [2]string{ref.Role, pins[ref.Path]})
	}
	return hashLocal(values), nil
}

func (p imageProject) reviewOriginal(it reviewAsset, verified map[string]downloadProof) (string, string, string, error) {
	r, e := loadTaskRecord(it.Record)
	path, proof := r.Downloaded[it.Index], r.DownloadProofs[it.Index]
	if e != nil || r.TaskID != it.Task || r.Kind != "image" || !terminalSuccess(r.Status) || r.ReconciliationRequired ||
		(r.SubmissionOutcome != "" && r.SubmissionOutcome != "accepted") || !safeReviewPath(path) || filepath.Dir(path) != filepath.Clean(p.dir) ||
		!validDownloadProof(proof, "image") || !taskArtifactFormatMatches(r.request(), it.Index, proof.MediaType) {
		return "", "", "", invalidRecipe
	}
	if verified[path] != proof {
		fi, err := os.Lstat(path)
		if err != nil || fi.Size() != proof.Bytes {
			return "", "", "", invalidRecipe
		}
		if got, e := hashDownload(path, proof.MediaType); e != nil || got != proof {
			return "", "", "", invalidRecipe
		}
		verified[path] = proof
	}
	delivery := "awaiting_handoff"
	if slices.Contains(r.Delivered, it.Index) {
		delivery = "delivered"
	}
	return path, proof.SHA256, delivery, nil
}

func (p imageProject) inspectReview(s reviewSnapshot, caps reviewCapabilities, fresh, force, state bool) reviewView {
	view := reviewView{OK: true, Revision: s.Revision, Target: s.Selection.Target, Route: "complete"}
	refs, err := referenceIdentity(s.Selection.References, fresh)
	seen := map[string]string{}
	verified := map[string]downloadProof{}
	for i, it := range s.Selection.Items {
		row := reviewRow{Label: it.Label, Version: it.Version, Status: "stale"}
		path, sha, delivery, e := p.reviewOriginal(it, verified)
		key := hashLocal([]string{"image-v1", sha, s.Selection.Target, refs})
		if err != nil || e != nil || (!fresh && key != s.Keys[i]) {
			view.OK = false
			view.Route = "check_originals"
			view.Items = append(view.Items, row)
			continue
		}
		row.SHA, row.Delivery, row.key = sha, delivery, key
		if state && s.Stage == nil {
			row.Original = path
		}
		row.Status = "pending"
		if !force {
			for _, v := range s.Cache {
				if v.Key == key {
					row.Status = "reviewed"
					row.Finding = &v.visualFindings
					break
				}
			}
		}
		if row.Status == "pending" && fresh && seen[key] == "" && !validMediaFile(path, verified[path].MediaType) {
			view.OK = false
			view.Route = "check_originals"
			row.Status = "stale"
		}
		if row.Status == "pending" {
			if label := seen[key]; label != "" {
				row.SameAs = label
			} else {
				seen[key] = it.Label
				if view.OK {
					view.Route = caps.route()
				}
				if caps.route() != "pending" {
					row.Original = path
					view.References = s.Selection.References
				}
			}
		}
		view.Items = append(view.Items, row)
	}
	return view
}

func (s *reviewSnapshot) applyResults(results []reviewResult, view reviewView) bool {
	if !view.OK || len(results) < 1 || len(results) > len(view.Items) {
		return false
	}
	seen := map[string]bool{}
	for _, r := range results {
		i := slices.IndexFunc(view.Items, func(row reviewRow) bool { return row.Label == r.Label })
		if i < 0 || !r.valid() {
			return false
		}
		row := view.Items[i]
		if row.Status != "pending" || row.SameAs != "" || seen[row.key] || row.SHA != r.SHA || row.Version != r.Version {
			return false
		}
		seen[row.key] = true
		s.Cache = append(s.Cache, cachedFinding{row.key, r.visualFindings})
	}
	// Evict old work only. A repeated current input can be much older than the rest.
	for len(s.Cache) > reviewHistoryLimit {
		i := slices.IndexFunc(s.Cache, func(v cachedFinding) bool { return !slices.Contains(s.Keys, v.Key) })
		s.Cache = slices.Delete(s.Cache, i, i+1)
	}
	return true
}

func (p imageProject) review(input io.Reader, out io.Writer, save bool) error {
	var q reviewRequest
	if readLocal(input, &q) != nil {
		return localStop(out, "invalid_review")
	}
	s, e := p.readReview()
	if e != nil {
		return localStop(out, "invalid_review_state")
	}
	if (save && q.Revision == nil) || (q.Revision != nil && *q.Revision != s.Revision) {
		return localStop(out, "stale_review")
	}
	fresh := q.Target != ""
	if fresh {
		if len(q.Results) != 0 {
			return localStop(out, "invalid_review")
		}
		s.Selection, s.Stage, e = p.selectReview(q.reviewSelection)
		if e != nil {
			return localStop(out, "invalid_review_selection")
		}
	} else if s.Revision == 0 || q.Force || len(q.Items)+len(q.References) != 0 || save != (len(q.Results) > 0) {
		return localStop(out, "invalid_review")
	}
	if !fresh && s.Stage != nil {
		c, e := p.cursor()
		if e != nil || *s.Stage != c.Start || !p.reviewMatchesStage(s, c) {
			return localStop(out, "stale_review_stage")
		}
	}
	view := p.inspectReview(s, q.Capabilities, fresh, q.Force, false)
	if !view.OK {
		return localStop(out, "review_original_changed")
	}
	if !save {
		writeJSON(out, view)
		return nil
	}
	if fresh {
		s.Keys = nil
		for _, row := range view.Items {
			s.Keys = append(s.Keys, row.key)
		}
		if q.Force {
			s.Cache = slices.DeleteFunc(s.Cache, func(v cachedFinding) bool { return slices.Contains(s.Keys, v.Key) })
		}
	} else if q.Capabilities.route() == "pending" || !s.applyResults(q.Results, view) {
		return localStop(out, "invalid_review_results")
	}
	s.Revision++
	if saveProject(p.file("review"), s, s.Revision == 1) != nil {
		return localStop(out, "review_not_saved")
	}
	if fresh {
		view.Revision = s.Revision
		writeJSON(out, view)
	} else {
		pending := 0
		for _, k := range s.Keys {
			if !slices.ContainsFunc(s.Cache, func(v cachedFinding) bool { return v.Key == k }) {
				pending++
			}
		}
		writeJSON(out, map[string]any{"ok": true, "revision": s.Revision, "pending": pending})
	}
	return nil
}
func (p imageProject) reviewMatchesStage(s reviewSnapshot, c planCursor) bool {
	if s.Stage == nil || *s.Stage != c.Start || len(c.Labels) != len(s.Selection.Items) {
		return false
	}
	for i, it := range s.Selection.Items {
		if it.Record != p.record(c.Start+i) || it.Index != 0 || it.Label != c.Labels[i] || it.Version != p.id || slices.Contains(c.NotSubmitted, i) {
			return false
		}
	}
	return true
}
