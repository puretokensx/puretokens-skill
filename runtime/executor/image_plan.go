package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type recipeSource struct {
	Plan  string `json:"plan"`
	Index int    `json:"index"`
}
type productionRecipe struct {
	From   *recipeSource           `json:"from,omitempty"`
	Shared *imageBatchItemRequest  `json:"shared,omitempty"`
	Assets map[string]string       `json:"assets,omitempty"`
	Items  []imageBatchItemRequest `json:"items"`
}

// The recipe is an explicitly retained creative asset. Technical checkpoints
// contain no prompts, attachment paths, URL parameters or connection details.
type frozenRecipe struct {
	Recipe productionRecipe  `json:"recipe"`
	Pins   map[string]string `json:"pins"`
}
type planCursor struct {
	Plan         string   `json:"plan"`
	Host         string   `json:"host"`
	RecipeHash   string   `json:"recipe_sha256"`
	Total        int      `json:"total"`
	Start        int      `json:"start"`
	Labels       []string `json:"labels"`
	NotSubmitted []int    `json:"not_submitted,omitempty"`
}

func stageNumber(i int) string { return fmt.Sprintf("%04d", i) }
func hashLocal(v any) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (p imageProject) cursor() (planCursor, error) {
	var c planCursor
	err := readProject(p.file("cursor"), &c)
	if err != nil || c.Plan != p.id || c.Total < 1 || c.Total > 1000 || c.Start < 0 || len(c.Labels) < 1 || len(c.Labels) > maxImageBatchItems || c.Start > c.Total-len(c.Labels) {
		return c, invalidRecipe
	}
	for _, l := range c.Labels {
		if !recipeKey.MatchString(l) {
			return c, invalidRecipe
		}
	}
	return c, nil
}
func (p imageProject) frozen(c planCursor) (frozenRecipe, error) {
	var fr frozenRecipe
	if readProject(p.file("recipe"), &fr) != nil || len(fr.Recipe.Items) != c.Total || hashLocal(fr) != c.RecipeHash {
		return fr, invalidRecipe
	}
	return fr, nil
}

func (p imageProject) delivered(i int) (taskRecord, error) {
	r, e := loadTaskRecord(p.record(i))
	if e != nil || r.Kind != "image" || !terminalSuccess(r.Status) || r.ReconciliationRequired || r.TaskID == "" || !r.deliveryComplete() || r.RequestedCount != 1 || !matchesDownloadProof(r.Downloaded[0], r.DownloadProofs[0]) {
		return taskRecord{}, invalidRecipe
	}
	return r, nil
}

// Flatten just the selected predecessor, never walk a chain of prior versions.
func (p imageProject) inherit(fr *frozenRecipe, host string) error {
	req := &fr.Recipe
	src := req.From
	if src == nil {
		return nil
	}
	if !recipeKey.MatchString(src.Plan) || src.Index < 0 || src.Plan == p.id {
		return invalidRecipe
	}
	prev := imageProject{dir: p.dir, id: src.Plan}
	c, err := prev.cursor()
	if err != nil || c.Host != host || src.Index >= c.Total {
		return invalidRecipe
	}
	n, err := prev.readNote()
	if err != nil || slices.Contains(n.Retired, src.Plan) {
		return invalidRecipe
	}
	if _, err = prev.delivered(src.Index); err != nil {
		return err
	}
	old, err := prev.frozen(c)
	if err != nil {
		return err
	}
	if slices.Contains(n.Retired, old.Recipe.Items[src.Index].Label) {
		return invalidRecipe
	}
	base, err := inheritImage(old.Recipe.Shared, old.Recipe.Items[src.Index])
	if err != nil {
		return err
	}
	base.Label = ""
	base.DependsOn = nil
	base.Attachments = slices.Clone(base.Attachments)
	for i, a := range base.Attachments {
		if strings.HasPrefix(a.Path, "@") {
			base.Attachments[i].Path = old.Recipe.Assets[a.Path[1:]]
		}
		if strings.HasPrefix(a.Path, "#") {
			idx := slices.IndexFunc(old.Recipe.Items, func(it imageBatchItemRequest) bool { return it.Label == a.Path[1:] })
			if idx < 0 || slices.Contains(n.Retired, a.Path[1:]) {
				return invalidRecipe
			}
			r, e := prev.delivered(idx)
			if e != nil {
				return e
			}
			base.Attachments[i].Path = r.Downloaded[0]
			fr.Pins[r.Downloaded[0]] = r.DownloadProofs[0].SHA256
		}
		if path := base.Attachments[i].Path; old.Pins[path] != "" {
			fr.Pins[path] = old.Pins[path]
		}
	}
	var patch imageBatchItemRequest
	if req.Shared != nil {
		patch = *req.Shared
	}
	next, err := inheritImage(&base, patch)
	if err != nil {
		return err
	}
	req.Shared = &next
	return nil
}

// Snapshot each distinct declared local original once. Submission still
// rechecks the pinned digest against the exact bytes used by the transport.
func (fr *frozenRecipe) pin(path string) error {
	if !filepath.IsAbs(path) {
		return invalidRecipe
	}
	if fr.Pins[path] != "" {
		return nil
	}
	files, e := openAttachments(taskRequest{Kind: "image", Attachments: []attachment{{Path: path}}})
	if e != nil {
		return invalidRecipe
	}
	defer closeAttachments(files)
	if !strings.HasPrefix(files[0].mimeType, "image/") {
		return invalidRecipe
	}
	fr.Pins[path] = fmt.Sprintf("%x", files[0].digest)
	return nil
}
func (fr *frozenRecipe) validate() error {
	req := fr.Recipe
	if len(req.Items) < 1 || len(req.Items) > 1000 || len(req.Assets) > 64 {
		return invalidRecipe
	}
	b, e := json.Marshal(req)
	if e != nil || len(b) > maxResponseBytes || privateReference(b) {
		return invalidRecipe
	}
	prior := map[string]bool{}
	for k, path := range req.Assets {
		if !recipeKey.MatchString(k) || !filepath.IsAbs(path) {
			return invalidRecipe
		}
	}
	for _, it := range req.Items {
		if !recipeKey.MatchString(it.Label) || prior[it.Label] || it.RecordPath != "" || it.Kind != "" && it.Kind != "image" {
			return invalidRecipe
		}
		for _, d := range it.DependsOn {
			if !prior[d] {
				return invalidRecipe
			}
		}
		v, err := inheritImage(req.Shared, it)
		if err != nil || !validModelID(v.Model) || len(v.Parts) == 0 && strings.TrimSpace(v.Prompt) == "" || v.Operation != "edit" && v.Operation != "generate" || len(v.Parts) > 32 || len(v.Attachments) > 32 {
			return invalidRecipe
		}
		if n, ok := v.Parameters["n"]; ok && n != float64(1) {
			return invalidRecipe
		}
		for k, text := range v.Parts {
			if !recipeKey.MatchString(k) || text == nil || strings.TrimSpace(*text) == "" {
				return invalidRecipe
			}
		}
		for _, a := range v.Attachments {
			path := a.Path
			if strings.HasPrefix(path, "#") {
				if !prior[path[1:]] {
					return invalidRecipe
				}
				continue
			}
			if strings.HasPrefix(path, "@") {
				path = req.Assets[path[1:]]
			}
			if fr.pin(path) != nil {
				return invalidRecipe
			}
		}
		prior[it.Label] = true
	}
	return nil
}

func (p imageProject) group(fr frozenRecipe, start int, retired []string) (imageBatchRequest, error) {
	req := fr.Recipe
	var group imageBatchRequest
	current := map[string]bool{}
	for i := start; i < min(len(req.Items), start+maxImageBatchItems); i++ {
		it, err := expandImage(req.Shared, req.Items[i])
		if err != nil {
			return group, err
		}
		deps := slices.Clone(it.DependsOn)
		it.Attachments = slices.Clone(it.Attachments)
		for _, a := range it.Attachments {
			if strings.HasPrefix(a.Path, "#") {
				deps = append(deps, a.Path[1:])
			}
		}
		if slices.ContainsFunc(deps, func(d string) bool { return current[d] }) {
			break
		}
		for _, d := range deps {
			j := slices.IndexFunc(req.Items, func(v imageBatchItemRequest) bool { return v.Label == d })
			if j < 0 || j >= start || slices.Contains(retired, d) {
				return group, invalidRecipe
			}
			r, e := p.delivered(j)
			if e != nil {
				return group, e
			}
			for k, a := range it.Attachments {
				if a.Path == "#"+d {
					it.Attachments[k].Path = r.Downloaded[0]
					fr.Pins[r.Downloaded[0]] = r.DownloadProofs[0].SHA256
				}
			}
		}
		for j, a := range it.Attachments {
			if strings.HasPrefix(a.Path, "@") {
				it.Attachments[j].Path = req.Assets[a.Path[1:]]
			}
		}
		it.RecordPath = p.record(i)
		group.Items = append(group.Items, it)
		current[it.Label] = true
	}
	return group, nil
}

func (p imageProject) execute(o productionOptions, input io.Reader, dry bool, out io.Writer, svc service) error {
	note, err := p.readNote()
	if err != nil || slices.Contains(note.Retired, p.id) {
		return localStop(out, "retired_or_invalid_plan")
	}
	fr := frozenRecipe{Pins: map[string]string{}}
	if o.Start == 0 {
		if _, err := os.Lstat(p.file("review")); !errors.Is(err, os.ErrNotExist) {
			return localStop(out, "plan_already_started")
		}
		if _, err := os.Lstat(p.file("cursor")); !errors.Is(err, os.ErrNotExist) {
			return localStop(out, "plan_already_started")
		}
		if readLocal(input, &fr.Recipe) != nil || p.inherit(&fr, svc.host) != nil {
			return localStop(out, "invalid_recipe_or_predecessor")
		}
		finish := svc.measure("attachments")
		err := fr.validate()
		finish()
		if err != nil {
			return localStop(out, "invalid_recipe_or_dependency")
		}
	} else {
		c, e := p.cursor()
		if e != nil || o.Start != c.Start+len(c.Labels) || o.Start >= c.Total || c.Host != svc.host {
			return localStop(out, "stale_stage_or_host")
		}
		s, err := p.readReview()
		if err != nil || s.Revision > 0 && (!p.reviewMatchesStage(s, c) || p.reviewState(s).Route != "complete") {
			return localStop(out, "previous_review_incomplete")
		}
		for i := c.Start; i < o.Start; i++ {
			if _, err := p.delivered(i); err != nil {
				return localStop(out, "previous_handoff_incomplete")
			}
		}
		fr, e = p.frozen(c)
		if e != nil {
			return localStop(out, "recipe_changed")
		}
	}
	digest := hashLocal(fr)
	pins := maps.Clone(fr.Pins)
	stage := fr
	stage.Pins = pins
	group, e := p.group(stage, o.Start, note.Retired)
	if e != nil || len(group.Items) == 0 {
		return localStop(out, "dependency_unavailable")
	}
	c := planCursor{Plan: p.id, Host: svc.host, RecipeHash: digest, Start: o.Start, Total: len(fr.Recipe.Items)}
	for _, it := range group.Items {
		if slices.Contains(note.Retired, it.Label) {
			return localStop(out, "retired_version")
		}
		c.Labels = append(c.Labels, it.Label)
	}
	journal := &stageJournal{project: p, cursor: c, pins: pins, recipe: fr}
	group.journal = journal
	return executeImageGroup(p.dir, group, dry, out, svc)
}

type stageJournal struct {
	project imageProject
	cursor  planCursor
	pins    map[string]string
	recipe  frozenRecipe
	guards  []string
}

func (j *stageJournal) check(tasks []taskRequest) error {
	seen := map[string]bool{}
	for _, tr := range tasks {
		if taskOutputCount(tr) != 1 {
			return invalidRecipe
		}
		// Canonical identity is independent of labels, plan names, paths and poll policy.
		refs := make([][2]string, 0, len(tr.Attachments))
		for _, a := range tr.Attachments {
			digest := fmt.Sprintf("%x", a.snapshotDigest)
			if !a.hasSnapshotDigest || j.pins[a.Path] != digest {
				return invalidRecipe
			}
			refs = append(refs, [2]string{a.Field, digest})
		}
		params := maps.Clone(tr.Parameters)
		delete(params, "n")
		key := hashLocal([]any{tr.Model, endpointFor(tr), tr.Prompt, params, refs})
		guard := filepath.Join(j.project.dir, "pt-request-"+key+".json")
		if _, err := os.Lstat(guard); seen[key] || !errors.Is(err, os.ErrNotExist) {
			return invalidRecipe
		}
		seen[key] = true
		j.guards = append(j.guards, guard)
	}
	return nil
}

func (j *stageJournal) begin() error {
	initial := j.cursor.Start == 0
	if initial {
		if err := saveProject(j.project.file("recipe"), j.recipe, true); err != nil {
			return err
		}
	}
	return saveProject(j.project.file("cursor"), j.cursor, initial)
}
func (j *stageJournal) reserve(i int) error {
	return saveProject(j.guards[i], recipeSource{Plan: j.project.id, Index: j.cursor.Start + i}, true)
}

func (p imageProject) state(out io.Writer) error {
	c, cursorErr := p.cursor()
	s, err := p.readReview()
	if err != nil {
		return localStop(out, "invalid_review_state")
	}
	note, err := p.readNote()
	if err != nil {
		return localStop(out, "note_unavailable")
	}
	if cursorErr != nil {
		if _, err := os.Lstat(p.file("cursor")); !errors.Is(err, os.ErrNotExist) || s.Stage != nil || s.Revision == 0 && note.Revision == 0 {
			return localStop(out, "plan_unavailable")
		}
		state := map[string]any{"ok": true, "plan": p.id, "creative": note, "next_step": "review_records"}
		if len(note.Records) > 0 {
			rows := make([]map[string]any, 0, len(note.Records))
			for _, path := range note.Records {
				rows = append(rows, imageRecordState(path, "", false))
			}
			state["items"] = rows
		}
		if s.Revision != 0 {
			state["review_revision"] = s.Revision
			current := true
			for _, a := range s.Selection.Items {
				if len(note.Records) > 0 && !slices.Contains(note.Records, a.Record) {
					current = false
				}
			}
			if current {
				view := p.reviewState(s)
				state["review"] = view
				state["records"] = s.Selection.Items
			}
		}
		writeJSON(out, state)
		return nil
	}
	rows := make([]map[string]any, 0, len(c.Labels))
	done := c.Start
	next := "review_records"
	for i, label := range c.Labels {
		path := p.record(c.Start + i)
		row := imageRecordState(path, label, slices.Contains(c.NotSubmitted, i))
		rows = append(rows, row)
		if row["next_step"] == "done" {
			done++
		}
	}
	state := map[string]any{"ok": true, "plan": p.id, "creative": note, "total": c.Total, "delivered": done, "start": c.Start, "items": rows}
	if slices.Contains(note.Retired, p.id) {
		next = "stop"
	} else if done == c.Total {
		next = "done"
	} else if done == c.Start+len(c.Labels) {
		next = "review_before_next_stage"
		state["next_start"] = done
	}
	if s.Revision > 0 {
		state["review_revision"] = s.Revision
		if s.Stage == nil || *s.Stage > c.Start {
			return localStop(out, "stale_review_stage")
		}
		if *s.Stage < c.Start && (next == "done" || next == "review_before_next_stage") {
			next = "review_pending"
			delete(state, "next_start")
		}
		if *s.Stage == c.Start {
			if !p.reviewMatchesStage(s, c) {
				return localStop(out, "stale_review_stage")
			}
			view := p.reviewState(s)
			state["review"] = view
			if view.Route != "complete" && (next == "done" || next == "review_before_next_stage") {
				next = "review_pending"
				delete(state, "next_start")
			}
		}
	}
	state["next_step"] = next
	writeJSON(out, state)
	return nil
}

// Read only explicitly named records. A missing record is never permission to submit.
func imageRecordState(path, label string, skipped bool) map[string]any {
	row := map[string]any{"label": label, "record_path": path, "status": "unknown", "next_step": "stop"}

	if skipped {
		row["status"] = "not_submitted"
		return row
	}
	r, e := loadTaskRecord(path)
	if e != nil || r.Kind != "image" {
		return row
	}
	row["task_id"] = r.TaskID
	row["model"] = r.Model
	row["submission_outcome"] = r.SubmissionOutcome
	row["status"] = continuationStatus(r.Status)
	if r.LastFailure != nil {
		row["failure"] = r.LastFailure
	}
	switch {
	case r.ReconciliationRequired:
		row["status"] = "reconciliation_required"
	case r.TaskID == "" || r.SubmissionOutcome == "unknown":
		row["status"] = "unknown"
		if r.SubmissionOutcome == "rejected" || r.SubmissionOutcome == "not_submitted" {
			row["status"] = r.SubmissionOutcome
		}
	case r.Status == "unknown" || terminalFailure(r.Status):
	case terminalSuccess(r.Status):
		if r.Downloaded[0] != "" {
			row["original"] = r.Downloaded[0]
			if r.deliveryComplete() {
				row["next_step"] = "done"
			} else {
				row["next_step"] = "verify_local_then_deliver"
			}
		} else {
			row["next_step"] = "check_content_receipt"
		}
	default:
		row["next_step"] = "check_before_resume"
		row["wait_windows_completed"] = r.WaitWindowsCompleted
		if r.RetryNotBefore != "" {
			row["retry_not_before"] = r.RetryNotBefore
		}
	}
	return row
}
