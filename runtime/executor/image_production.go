package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type productionOptions struct {
	Plan     string
	Start    int
	Reviewed bool
}

func productionCommand(cmd string) bool {
	switch cmd {
	case "image-review", "image-review-input", "image-plan", "image-state", "image-note", "image-preview", "delivered-batch":
		return true
	}
	return false
}
func (o *productionOptions) register(f *flag.FlagSet, cmd string) {
	if cmd == "image-review" || cmd == "image-review-input" || cmd == "image-plan" || cmd == "image-state" || cmd == "image-note" {
		f.StringVar(&o.Plan, "plan", "", "")
	}
	if cmd == "image-plan" {
		f.IntVar(&o.Start, "start", 0, "")
		f.BoolVar(&o.Reviewed, "reviewed", false, "")
	}
}

func localStop(out io.Writer, code string) error {
	writeJSON(out, map[string]any{"ok": false, "failure_phase": "validation", "local_error_code": code, "next_step": "await_user", "next_action": "Check the local input, project and original records. Do not repeat a submission or infer delivery."})
	return errors.New(code)
}

func (o productionOptions) run(cmd string, f *flag.FlagSet, dir string, dry bool, input io.Reader, out io.Writer, svc service) error {
	valid := true
	f.Visit(func(v *flag.Flag) {
		switch v.Name {
		case "host", "metrics", "compact", "plan", "reviewed", "start":
		case "dry-run":
			valid = valid && cmd == "image-plan"
		case "output-dir":
			valid = valid && cmd != "delivered-batch"
		default:
			valid = false
		}
	})
	if !valid {
		return localStop(out, "invalid_options")
	}
	if cmd == "delivered-batch" || cmd == "image-preview" {
		var request handoffList
		if readLocal(input, &request) != nil || !request.valid(cmd) {
			return localStop(out, "invalid_image_records")
		}
		if cmd == "image-preview" {
			return previewImages(dir, request, out)
		}
		return acknowledgeImages(request, out, svc)
	}
	if validateExistingOutputDir(dir) != nil || !recipeKey.MatchString(o.Plan) {
		return localStop(out, "invalid_project_or_plan")
	}
	p := imageProject{dir: dir, id: o.Plan}
	// Reading the last atomic checkpoint is possible even during a foreground wait.
	if cmd == "image-review-input" {
		return p.review(input, out, false)
	}
	if cmd == "image-state" {
		return p.state(out)
	}
	unlock, err := lockTaskRecord(filepath.Join(dir, "pt-project"))
	if err != nil {
		return localStop(out, "project_busy")
	}
	defer unlock()
	if cmd == "image-review" {
		return p.review(input, out, true)
	}
	if cmd == "image-note" {
		return p.note(input, out)
	}
	if !unifiedHostIDPattern.MatchString(svc.host) || o.Start < 0 || o.Start > 999 || o.Start > 0 && !o.Reviewed {
		return localStop(out, "stage_or_host_required")
	}
	return p.execute(o, input, dry, out, svc)
}

type handoffItem struct {
	Record string `json:"record_path"`
	Index  int    `json:"index"`
	Method string `json:"method,omitempty"`
}
type handoffList struct {
	Items []handoffItem `json:"items"`
}

func (r handoffList) valid(cmd string) bool {
	if len(r.Items) < 1 || len(r.Items) > maxImageBatchItems {
		return false
	}
	seen := map[string]bool{}
	for _, it := range r.Items {
		key := filepath.Clean(it.Record)
		if !filepath.IsAbs(key) || seen[key] || it.Index < 0 || it.Index >= maxImageCount {
			return false
		}
		if cmd == "delivered-batch" && !validDeliveryMethod(it.Method) || cmd == "image-preview" && it.Method != "" {
			return false
		}
		seen[key] = true
	}
	return true
}

// Each explicit handoff commits independently through the legacy proof + lock path.
func acknowledgeImages(r handoffList, out io.Writer, svc service) error {
	ok := true
	items := make([]any, 0, len(r.Items))
	for _, it := range r.Items {
		var buf bytes.Buffer
		svc.deliveryMethod = it.Method
		svc.imageHandoff = true
		err := executeRecordedTask("delivered", it.Record, taskRequest{}, it.Index, "", &buf, svc)
		res, e := decodeInnerReceipt(&buf)
		if e != nil || err != nil || !res.OK {
			ok = false
			items = append(items, map[string]any{"ok": false, "record_path": it.Record, "index": it.Index, "error_message": res.ErrorMessage, "next_step": "check_record"})
			continue
		}
		items = append(items, map[string]any{"ok": true, "task_id": res.TaskID, "index": it.Index, "method": it.Method, "delivery_status": res.DeliveryStatus})
	}
	writeJSON(out, map[string]any{"ok": ok, "items": items})
	if !ok {
		return errors.New("incomplete acknowledgement")
	}
	return nil
}

func readProject(path string, dst any) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return invalidRecipe
	}
	data, err := readBoundedFile(path, maxResponseBytes)
	if err != nil || strictLocal(data, dst) != nil {
		return invalidRecipe
	}
	return nil
}

// Callers own the project lock. No automatic repair or cleanup of existing assets.
func saveProject(path string, v any, create bool) error {
	data, err := json.Marshal(v)
	if err != nil || len(data) > maxResponseBytes {
		return invalidRecipe
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".pt-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	if err = errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
		return err
	}
	if create {
		return os.Link(f.Name(), path)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return invalidRecipe
	}
	return os.Rename(f.Name(), path)
}

type imageProject struct{ dir, id string }

func (p imageProject) file(suffix string) string {
	return filepath.Join(p.dir, "pt-"+p.id+"."+suffix+".json")
}
func (p imageProject) record(i int) string { return p.file(stageNumber(i) + ".task") }

type creativeNote struct {
	Revision   int               `json:"revision"`
	Goal       string            `json:"goal"`
	Active     string            `json:"active"`
	Retired    []string          `json:"retired"`
	Confirmed  []string          `json:"confirmed"`
	Todo       string            `json:"todo"`
	Reasons    map[string]string `json:"reasons,omitempty"`
	References map[string]string `json:"references,omitempty"`
	Records    []string          `json:"records,omitempty"`
	Restore    []string          `json:"restore,omitempty"`
}

func (p imageProject) readNote() (creativeNote, error) {
	var n creativeNote
	err := readProject(p.file("note"), &n)
	if errors.Is(err, os.ErrNotExist) {
		return creativeNote{}, nil
	}
	data, _ := json.Marshal(n)
	if err != nil || n.Revision < 1 || len(n.Restore) != 0 || len(data) > 4096 || privateReference(data) || !p.validDetails(n) {
		return n, invalidRecipe
	}
	return n, nil
}
func (p imageProject) note(input io.Reader, out io.Writer) error {
	old, err := p.readNote()
	var n creativeNote
	if err != nil || readLocal(input, &n) != nil || n.Revision != old.Revision || n.Revision < 0 {
		return localStop(out, "invalid_or_stale_note")
	}
	for _, id := range n.Restore {
		if !slices.Contains(old.Retired, id) || slices.Contains(n.Retired, id) {
			return localStop(out, "invalid_restore")
		}
	}
	if !p.validDetails(n) || slices.Contains(n.Retired, n.Active) {
		return localStop(out, "invalid_note")
	}
	for _, id := range n.Confirmed {
		if slices.Contains(n.Retired, id) {
			return localStop(out, "retired_version")
		}
	}
	for _, id := range old.Retired {
		if !slices.Contains(n.Retired, id) && !slices.Contains(n.Restore, id) {
			return localStop(out, "retired_version")
		}
	}
	n.Restore = nil
	n.Revision++
	data, _ := json.Marshal(n)
	if len(data) > 4096 || privateReference(data) {
		return localStop(out, "invalid_note")
	}
	if saveProject(p.file("note"), n, old.Revision == 0) != nil {
		return localStop(out, "note_not_saved")
	}
	writeJSON(out, map[string]any{"ok": true, "revision": n.Revision})
	return nil
}

func privateReference(data []byte) bool {
	lower := strings.ToLower(string(data))
	return strings.Contains(lower, "://") || strings.Contains(lower, ";base64,") || strings.Contains(lower, "bearer ")
}

func (p imageProject) validDetails(n creativeNote) bool {
	if len(n.Records) > maxImageBatchItems || len(n.References) > 8 {
		return false
	}
	for i, path := range n.Records {
		if !safeReviewPath(path) || filepath.Dir(path) != filepath.Clean(p.dir) || slices.Contains(n.Records[:i], path) {
			return false
		}
	}
	for _, value := range slices.Concat([]string{n.Goal, n.Active, n.Todo}, n.Confirmed, n.Retired) {
		if unsafeReviewText.MatchString(value) {
			return false
		}
	}

	for id, reason := range n.Reasons {
		if !slices.Contains(n.Retired, id) || !reviewText(reason) {
			return false
		}
	}
	for role, path := range n.References {
		if !recipeKey.MatchString(role) || !safeReviewPath(path) {
			return false
		}
	}
	return true
}
