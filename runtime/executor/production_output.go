package main

import (
	"encoding/json"
	"io"
	"time"
)

// Auxiliary counters never enter task records, telemetry or shareable support.
// Subtimers are slices of existing phases, not additional wall-clock time.
type productionCounters struct {
	Validation  time.Duration
	Attachments time.Duration
	Submission  time.Duration
	Polls       int
}

func (svc service) measure(name string) func() {
	if svc.support == nil || svc.support.metrics == nil {
		return func() {}
	}
	start := time.Now()
	ended := false
	return func() {
		if ended {
			return
		}
		ended = true
		c := &svc.support.counters
		switch name {
		case "validation":
			c.Validation += time.Since(start)
		case "attachments":
			c.Attachments += time.Since(start)
		case "submission":
			c.Submission += time.Since(start)
		}
	}
}

func (svc service) validateMedia(r taskRequest) error {
	phase := "validation"
	if len(r.Attachments) > 0 {
		phase = "attachments"
	}
	defer svc.measure(phase)()
	return validateWithSnapshots(r, svc.imageSnapshots)
}
func (svc service) prepareMedia(r *taskRequest) error {
	defer svc.measure("validation")()
	return prepareProfileRequest(r, svc)
}

// Only terminal, verified successes use the reduced contract. Never project a
// partial result, retry, unknown outcome, reconciliation or failure.
func compactSuccess(value any) any {
	switch v := value.(type) {
	case receipt:
		if !v.OK || v.FailurePhase != "" || v.ErrorMessage != "" || v.APIErrorCode != "" || v.LocalErrorCode != "" || v.ReconciliationRequired || (v.SubmissionOutcome != "" && v.SubmissionOutcome != "accepted") || v.RetryNotBefore != "" || v.TaskID == "" || v.RecordPath == "" || !terminalSuccess(v.Status) {
			return nil
		}
		if !(v.NextStep == "deliver" && v.DeliveryStatus == "downloaded_awaiting_host_delivery" && len(v.DownloadedPaths) > 0 || v.DeliveryStatus == "delivered" && v.NextStep == "done") {
			return nil
		}
		v.Parameters = nil
		v.OriginalOperation = ""
		v.Operation = ""
		v.Kind = ""
		v.NextAction = ""
		v.AfterHandoffCommand = nil
		v.NextRequest = nil
		return v
	case imageBatchReceipt:
		if !v.OK || v.BatchStatus != "completed" || v.CircuitBroken || v.FailedCount+v.PendingCount+v.NotSubmittedCount != 0 || v.DownloadedCount != len(v.Items) || len(v.Items) == 0 || v.FailurePhase != "" || v.ErrorMessage != "" || v.LocalErrorCode != "" {
			return nil
		}
		v.Items = append([]imageBatchItemReceipt(nil), v.Items...)
		for i, it := range v.Items {
			if it.Status != "downloaded" || it.DeliveryStatus != "downloaded_awaiting_host_delivery" || it.ReconciliationRequired || (it.SubmissionOutcome != "" && it.SubmissionOutcome != "accepted") || it.RetryNotBefore != "" || it.FailurePhase != "" || it.LocalErrorCode != "" || it.APIErrorCode != "" || it.ErrorMessage != "" || it.TaskID == "" || it.RecordPath == "" || len(it.DownloadedPaths) == 0 {
				return nil
			}
			v.Items[i].Parameters = nil
			v.Items[i].Operation = ""
			v.Items[i].TaskStatus = ""
			v.Items[i].NextStep = ""
			v.Items[i].SubmissionOutcome = ""
			v.Items[i].NextAction = ""
		}
		return struct {
			OK          bool                    `json:"ok"`
			BatchStatus string                  `json:"batch_status"`
			NextStep    string                  `json:"next_step"`
			Items       []imageBatchItemReceipt `json:"items"`
		}{true, v.BatchStatus, v.NextStep, v.Items}
	}
	return nil
}

func (w *supportReceiptWriter) emit(result, original any) {
	if w.metrics == nil {
		writeJSON(w.output, result)
		return
	}
	data, err := json.Marshal(result)
	if err != nil {
		writeJSON(w.output, result)
		return
	}
	c := w.counters
	resumes := 0
	if w.command == "resume" {
		resumes = 1
	}
	metrics := map[string]any{"timings_ms": w.timings.snapshot(), "receipt_bytes": len(data) + 1, "validation_us": c.Validation.Microseconds(), "attachments_us": c.Attachments.Microseconds(), "submission_us": c.Submission.Microseconds(), "polls": c.Polls, "resume_invocations": resumes}
	if v, ok := original.(imageBatchReceipt); ok && !v.DryRun && v.TotalItems > 0 {
		metrics["batch_items"] = v.TotalItems
		metrics["batch_downloaded"] = v.DownloadedCount
		metrics["batch_success_ratio"] = float64(v.DownloadedCount) / float64(v.TotalItems)
	}
	if err := json.NewEncoder(w.metrics).Encode(metrics); err != nil {
		var doc map[string]json.RawMessage
		if json.Unmarshal(data, &doc) == nil {
			doc["metrics_write_failed"] = json.RawMessage("true")
			writeJSON(w.output, doc)
			return
		}
	}
	_, _ = w.output.Write(append(data, '\n'))
}

var _ io.Writer = (*supportReceiptWriter)(nil)
