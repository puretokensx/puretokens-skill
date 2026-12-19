package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	minImageBatchItems = 2
	maxImageBatchItems = 4
	maxBatchLabelRunes = 64
)

type imageBatchItemRequest struct {
	Parts          map[string]*string `json:"parts,omitempty"`
	DependsOn      []string           `json:"depends_on,omitempty"`
	Label          string             `json:"label,omitempty"`
	RecordPath     string             `json:"record_path,omitempty"`
	Kind           string             `json:"kind,omitempty"`
	Operation      string             `json:"operation,omitempty"`
	MediaOperation string             `json:"media_operation,omitempty"`
	Model          string             `json:"model,omitempty"`
	Prompt         string             `json:"prompt,omitempty"`
	Parameters     map[string]any     `json:"parameters,omitempty"`
	Attachments    []attachment       `json:"attachments,omitzero"`
	Poll           *pollRequest       `json:"poll,omitempty"`
}

type imageBatchRequest struct {
	journal *stageJournal
	Shared  *imageBatchItemRequest  `json:"shared,omitempty"`
	Items   []imageBatchItemRequest `json:"items"`
}

type imageBatchItemReceipt struct {
	BatchIndex             int            `json:"batch_index"`
	Label                  string         `json:"label,omitempty"`
	Status                 string         `json:"status"`
	Model                  string         `json:"model,omitempty"`
	Operation              string         `json:"operation,omitempty"`
	TaskID                 string         `json:"task_id,omitempty"`
	RecordPath             string         `json:"record_path,omitempty"`
	SubmissionOutcome      string         `json:"submission_outcome,omitempty"`
	TaskStatus             string         `json:"task_status,omitempty"`
	RequestedCount         int            `json:"requested_count,omitempty"`
	Parameters             map[string]any `json:"parameters,omitempty"`
	DownloadedPaths        []string       `json:"downloaded_paths,omitempty"`
	DownloadedIndexes      []int          `json:"downloaded_indexes,omitempty"`
	DeliveryStatus         string         `json:"delivery_status,omitempty"`
	NextStep               string         `json:"next_step,omitempty"`
	NextCommand            []string       `json:"next_command,omitempty"`
	ReconciliationRequired bool           `json:"reconciliation_required,omitempty"`
	RetryNotBefore         string         `json:"retry_not_before,omitempty"`
	ExpiresAt              string         `json:"expires_at,omitempty"`
	FailurePhase           string         `json:"failure_phase,omitempty"`
	APIErrorCode           string         `json:"api_error_code,omitempty"`
	LocalErrorCode         string         `json:"local_error_code,omitempty"`
	ErrorMessage           string         `json:"error_message,omitempty"`
	NextAction             string         `json:"next_action,omitempty"`
}

type imageBatchReceipt struct {
	OK                 bool                    `json:"ok"`
	Command            string                  `json:"command"`
	Kind               string                  `json:"kind"`
	BatchStatus        string                  `json:"batch_status"`
	DryRun             bool                    `json:"dry_run,omitempty"`
	TotalItems         int                     `json:"total_items"`
	SubmittedCount     int                     `json:"submitted_count"`
	DownloadedCount    int                     `json:"downloaded_count"`
	PendingCount       int                     `json:"pending_count"`
	FailedCount        int                     `json:"failed_count"`
	NotSubmittedCount  int                     `json:"not_submitted_count"`
	CircuitBroken      bool                    `json:"circuit_broken,omitempty"`
	CircuitBreakReason string                  `json:"circuit_break_reason,omitempty"`
	FailurePhase       string                  `json:"failure_phase,omitempty"`
	LocalErrorCode     string                  `json:"local_error_code,omitempty"`
	ErrorMessage       string                  `json:"error_message,omitempty"`
	NextStep           string                  `json:"next_step"`
	NextAction         string                  `json:"next_action"`
	Items              []imageBatchItemReceipt `json:"items"`
}

func validateBatchLabel(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if utf8.RuneCountInString(trimmed) > maxBatchLabelRunes {
		return "", errors.New("batch item label exceeds maximum length")
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("batch item label must not contain control characters")
		}
	}
	return trimmed, nil
}

func decodeImageBatchRequest(input io.Reader) (imageBatchRequest, error) {
	if input == nil {
		return imageBatchRequest{}, errors.New("image-batch request JSON is required")
	}
	data, err := io.ReadAll(io.LimitReader(input, maxResponseBytes+1))
	if err != nil || int64(len(data)) > maxResponseBytes {
		return imageBatchRequest{}, errors.New("image-batch request exceeds size limit")
	}
	var req imageBatchRequest
	if strictLocal(data, &req) != nil {
		return imageBatchRequest{}, errors.New("invalid image-batch request JSON")
	}
	if len(req.Items) < minImageBatchItems || len(req.Items) > maxImageBatchItems {
		return imageBatchRequest{}, errors.New("image-batch requires 2 to 4 items per batch")
	}
	seen := make(map[string]bool)
	for i := range req.Items {
		label, err := validateBatchLabel(req.Items[i].Label)
		if err != nil {
			return imageBatchRequest{}, err
		}
		req.Items[i].Label = label
		if privateReference([]byte(label)) {
			return imageBatchRequest{}, invalidRecipe
		}
		if len(req.Items[i].DependsOn) > 0 {
			return imageBatchRequest{}, errors.New("Dependent items require separate, confirmed stages.")
		}
		item, e := expandImage(req.Shared, req.Items[i])
		if e != nil {
			return imageBatchRequest{}, e
		}
		if req.Shared != nil {
			identity := item
			identity.Label = ""
			identity.RecordPath = ""
			identity.Poll = nil
			key := hashLocal(identity)
			if seen[key] {
				return imageBatchRequest{}, errors.New("Duplicate shared image requests require distinct briefs or an explicit single-brief count.")
			}
			seen[key] = true
		}
		req.Items[i] = item
	}
	return req, nil
}

func shouldCircuitBreakBatch(r receipt) (bool, string) {
	if r.SubmissionOutcome == "unknown" {
		return true, "submission_unknown"
	}
	switch r.HTTPStatus {
	case 401:
		return true, "authentication_failed"
	case 402:
		return true, "insufficient_balance"
	case 403:
		return true, "permission_denied"
	case 429:
		return true, "rate_limited"
	}
	if r.HTTPStatus >= 500 {
		return true, "service_unavailable"
	}
	switch r.APIErrorCode {
	case "insufficient_balance":
		return true, "insufficient_balance"
	case "rate_limit_exceeded":
		return true, "rate_limited"
	case "service_unavailable":
		return true, "service_unavailable"
	}
	if strings.HasPrefix(r.LocalErrorCode, "api_request_") ||
		strings.HasPrefix(r.LocalErrorCode, "api_dns_") ||
		strings.HasPrefix(r.LocalErrorCode, "api_tls_") ||
		strings.HasPrefix(r.LocalErrorCode, "api_network_") ||
		strings.HasPrefix(r.LocalErrorCode, "api_connection_") ||
		strings.HasPrefix(r.LocalErrorCode, "api_transport_") {
		return true, "transport_failed"
	}
	if r.FailurePhase == "submission" {
		return true, "submission_failed"
	}
	return false, ""
}

func imageBatchValidationFailure(message string, items []imageBatchItemReceipt) imageBatchReceipt {
	if items == nil {
		items = []imageBatchItemReceipt{}
	}
	return imageBatchReceipt{
		OK:                false,
		Command:           "image-batch",
		Kind:              "image",
		BatchStatus:       "failed",
		TotalItems:        len(items),
		NotSubmittedCount: len(items),
		FailurePhase:      "validation",
		LocalErrorCode:    "image_batch_request_invalid",
		ErrorMessage:      message,
		NextStep:          "await_user",
		NextAction:        "Correct the batch request items before calling image-batch again; no API requests were sent.",
		Items:             items,
	}
}

func itemReceiptFromReceipt(batchIndex int, label, recordPath, status string, r receipt) imageBatchItemReceipt {
	code := r.LocalErrorCode
	if code == "" && r.APIErrorCode != "" && r.FailurePhase == "validation" {
		code = r.APIErrorCode
	}
	return imageBatchItemReceipt{
		BatchIndex:             batchIndex,
		Label:                  label,
		Status:                 status,
		Model:                  r.Model,
		Operation:              r.OriginalOperation,
		TaskID:                 r.TaskID,
		RecordPath:             recordPath,
		SubmissionOutcome:      r.SubmissionOutcome,
		TaskStatus:             r.Status,
		RequestedCount:         r.RequestedCount,
		Parameters:             r.Parameters,
		DownloadedPaths:        r.DownloadedPaths,
		DownloadedIndexes:      r.DownloadedIndexes,
		DeliveryStatus:         r.DeliveryStatus,
		NextStep:               r.NextStep,
		NextCommand:            r.NextCommand,
		ReconciliationRequired: r.ReconciliationRequired,
		RetryNotBefore:         r.RetryNotBefore,
		ExpiresAt:              r.ExpiresAt,
		FailurePhase:           r.FailurePhase,
		APIErrorCode:           r.APIErrorCode,
		LocalErrorCode:         code,
		ErrorMessage:           r.ErrorMessage,
		NextAction:             r.NextAction,
	}
}

func pollBatchItemStatus(ctx context.Context, recordPath string, svc service) (receipt, error) {
	unlock, err := lockTaskRecord(recordPath)
	if err != nil {
		res := validationFailure("The task record is busy or its directory is unavailable. Check whether another command is using it; after confirming no command is running, remove only an abandoned adjacent .lock file.")
		res.LocalErrorCode = "task_record_unavailable"
		return res, err
	}
	defer unlock()
	record, err := loadTaskRecord(recordPath)
	if err != nil {
		return validationFailure("The task record could not be read. Recover the original receipt; do not submit again."), err
	}
	request := record.request()
	request.Operation = "continue"
	if !validTaskID(request.TaskID) {
		res := mergeFailure(taskReceipt(request, "", record.Status), validationFailure("This record has no confirmed task ID. Its submission cannot be safely resumed."))
		res.SubmissionOutcome = record.SubmissionOutcome
		return res, errors.New("task record has no id")
	}
	if record.ConnectionID != svc.connectionID || record.AuthProfile != svc.authProfile {
		return mergeFailure(taskReceipt(request, request.TaskID, record.Status), receipt{
			FailurePhase:   "validation",
			LocalErrorCode: "task_connection_changed",
			ErrorMessage:   "The current connection no longer matches this task's recorded connection. No API request was sent.",
			NextAction:     "Preserve this task and any downloaded files. Recover using its original authorized connection through support; do not try another Key or submit a replacement.",
		}), errors.New("task connection changed")
	}
	result := taskReceipt(request, request.TaskID, continuationStatus(record.Status))
	body, status, retry, code, message, err := svc.request(ctx, http.MethodGet, statusPath(request.Kind, result.TaskID), nil, "")
	var dummyBuf bytes.Buffer
	writer := &recordReceiptWriter{output: &dummyBuf, path: recordPath, record: record, host: svc.host}
	if err != nil || status < 200 || status >= 300 {
		failure := withTransportFailure(apiFailure("status", status, retry, code, message, "Keep this task ID. Continue this same task when the API is available; do not resubmit."), err)
		if status >= 200 && status < 300 && errors.Is(err, errAPIResponseUnreadable) {
			failure = taskIdentityFailure("status", "task_response_unreadable", status)
		}
		result = withRetry(mergeFailure(result, failure), retry, svc.clock())
		writeReceipt(writer, result)
		return result, errors.New("status read failed")
	}
	result = clearTaskFailure(result)
	result, err = applyTaskStatus(result, body, status)
	result = withRetry(result, retry, svc.clock())
	if err != nil {
		writeReceipt(writer, result)
		return result, err
	}
	if terminalSuccess(result.Status) {
		result.NextAction = "Download and verify outputs into the output directory, then hand off the files."
	}
	writeReceipt(writer, result)
	return result, writer.err
}

func recordBatchWindowEnded(recordPath string, deferred bool, host, outputDir string, svc service) (receipt, error) {
	unlock, err := lockTaskRecord(recordPath)
	if err != nil {
		return receipt{}, err
	}
	defer unlock()
	record, err := loadTaskRecord(recordPath)
	if err != nil {
		return receipt{}, err
	}
	request := record.request()
	limit := requestAutoWaitWindows(request, svc.profilesRoot)
	record.WaitWindowsCompleted = min(limit, record.WaitWindowsCompleted+1)
	if err := saveTaskRecord(recordPath, record, false); err != nil {
		return receipt{}, err
	}
	res := taskReceipt(request, record.TaskID, record.Status)
	res.RecordPath = recordPath
	res.RetryNotBefore = record.RetryNotBefore
	res.WaitWindowsCompleted = record.WaitWindowsCompleted
	res.WaitOutcome = "window_ended"
	res.NextStep = "wait"
	res.NextAction = "The task is still processing. Use resume with this task record to continue waiting and download when ready; do not submit again."
	if deferred && retryDelay(record.RetryNotBefore, svc.clock()) > 0 {
		res.WaitOutcome = "retry_deferred"
		res.NextStep = "await_user"
		res.NextAction = "Keep this task and respect retry_not_before. Do not resume automatically."
	}
	if record.WaitWindowsCompleted >= limit {
		res.NextStep = "await_user"
		res.NextAction = "The task is still processing after the automatic wait windows. Keep its record path and ask whether to continue with resume later; do not submit again."
	}
	return withUnifiedResumeHint(res, host, recordPath, outputDir), nil
}

func executeImageBatch(outputDir string, rawInput io.Reader, dryRun bool, output io.Writer, svc service) error {
	req, err := decodeImageBatchRequest(rawInput)
	if err != nil {
		writeJSON(output, imageBatchValidationFailure(err.Error(), nil))
		return err
	}
	return executeImageGroup(outputDir, req, dryRun, output, svc)
}

// Single-item tails are reachable only through an explicitly selected plan stage.
func executeImageGroup(outputDir string, req imageBatchRequest, dryRun bool, output io.Writer, svc service) error {
	svc.offlineProfiles = true
	svc.imageSnapshots = make(map[string]attachment)
	if svc.imageProfiles == nil {
		svc.imageProfiles = make(map[string]modelProfile)
	}
	if !dryRun {
		if err := validateExistingOutputDir(outputDir); err != nil {
			writeJSON(output, imageBatchValidationFailure("Provide an existing absolute --output-dir for image-batch; no API request was sent.", nil))
			return err
		}
	}
	prepared := make([]taskRequest, len(req.Items))
	recordPaths := make([]string, len(req.Items))
	itemReceipts := make([]imageBatchItemReceipt, len(req.Items))
	usedRecords := make(map[string]bool, len(req.Items))
	preflightFailed := false

	for i, item := range req.Items {
		kind := item.Kind
		if kind == "" {
			kind = "image"
		}
		tr := taskRequest{
			Kind:           kind,
			Operation:      item.Operation,
			MediaOperation: item.MediaOperation,
			Model:          item.Model,
			Prompt:         item.Prompt,
			Parameters:     cloneParameters(item.Parameters),
			Attachments:    append([]attachment(nil), item.Attachments...),
			Poll:           item.Poll,
		}
		itemReceipts[i] = imageBatchItemReceipt{
			BatchIndex: i,
			Label:      item.Label,
			Status:     "not_submitted",
			Model:      tr.Model,
			Operation:  tr.Operation,
		}
		if tr.Kind != "image" {
			preflightFailed = true
			itemReceipts[i].FailurePhase = "validation"
			itemReceipts[i].LocalErrorCode = "media_request_invalid"
			itemReceipts[i].ErrorMessage = "image-batch only supports image requests; no API request was sent."
			itemReceipts[i].NextAction = "Use puretokens-video or puretokens-audio serially for non-image requests."
			continue
		}
		if tr.Operation == "continue" {
			preflightFailed = true
			itemReceipts[i].FailurePhase = "validation"
			itemReceipts[i].LocalErrorCode = "media_request_invalid"
			itemReceipts[i].ErrorMessage = "image-batch only accepts new generate or edit requests, not continue."
			itemReceipts[i].NextAction = "Use resume with an existing task record to continue a prior task."
			continue
		}
		if err := svc.validateMedia(tr); err != nil {
			preflightFailed = true
			fail := validationFailure("Correct the image request parameters before starting the batch.")
			fail.LocalErrorCode = "media_request_invalid"
			itemReceipts[i].FailurePhase = fail.FailurePhase
			itemReceipts[i].LocalErrorCode = fail.LocalErrorCode
			itemReceipts[i].ErrorMessage = fail.ErrorMessage
			itemReceipts[i].NextAction = fail.NextAction
			continue
		}
		if err := svc.prepareMedia(&tr); err != nil {
			preflightFailed = true
			fail := mediaRequestFailure(tr, err)
			itemReceipts[i].FailurePhase = fail.FailurePhase
			itemReceipts[i].LocalErrorCode = fail.LocalErrorCode
			if itemReceipts[i].LocalErrorCode == "" {
				itemReceipts[i].LocalErrorCode = "media_request_invalid"
			}
			itemReceipts[i].APIErrorCode = fail.APIErrorCode
			itemReceipts[i].ErrorMessage = fail.ErrorMessage
			itemReceipts[i].NextAction = fail.NextAction
			continue
		}
		if item.RecordPath != "" {
			if !filepath.IsAbs(item.RecordPath) {
				preflightFailed = true
				itemReceipts[i].FailurePhase = "validation"
				itemReceipts[i].LocalErrorCode = "task_record_unavailable"
				itemReceipts[i].ErrorMessage = "Each item record_path must be an absolute path."
				itemReceipts[i].NextAction = "Provide a new absolute record_path per batch item or omit it to allocate inside --output-dir."
				continue
			}
			cleanRec := filepath.Clean(item.RecordPath)
			if usedRecords[cleanRec] {
				preflightFailed = true
				itemReceipts[i].FailurePhase = "validation"
				itemReceipts[i].LocalErrorCode = "task_record_unavailable"
				itemReceipts[i].ErrorMessage = "Each batch item requires a unique record_path."
				itemReceipts[i].NextAction = "Use distinct record paths across batch items."
				continue
			}
			if _, statErr := os.Lstat(cleanRec); !errors.Is(statErr, os.ErrNotExist) {
				preflightFailed = true
				itemReceipts[i].FailurePhase = "validation"
				itemReceipts[i].LocalErrorCode = "task_record_unavailable"
				itemReceipts[i].ErrorMessage = "An item record_path already exists or cannot be checked."
				itemReceipts[i].NextAction = "Choose new writable record paths; never submit into an existing task record."
				continue
			}
			usedRecords[cleanRec] = true
			recordPaths[i] = cleanRec
		} else if !dryRun {
			for attempt := 0; attempt < 5; attempt++ {
				generated, gerr := autoRecordPath(outputDir)
				if gerr != nil {
					writeJSON(output, imageBatchValidationFailure("Could not allocate a task record path in --output-dir; no API request was sent.", itemReceipts))
					return gerr
				}
				if !usedRecords[generated] {
					usedRecords[generated] = true
					recordPaths[i] = generated
					break
				}
			}
			if recordPaths[i] == "" {
				writeJSON(output, imageBatchValidationFailure("Could not allocate unique task record paths in --output-dir; no API request was sent.", itemReceipts))
				return errors.New("record path collision")
			}
		}
		prepared[i] = tr
		safeRec := taskReceipt(tr, "", "")
		itemReceipts[i].Model = safeRec.Model
		itemReceipts[i].Operation = safeRec.OriginalOperation
		itemReceipts[i].RequestedCount = taskOutputCount(tr)
		itemReceipts[i].Parameters = safeRec.Parameters
		itemReceipts[i].RecordPath = recordPaths[i]
		if dryRun {
			itemReceipts[i].Status = "validated"
		}
	}

	if preflightFailed {
		for i := range itemReceipts {
			itemReceipts[i].Status = "not_submitted"
			itemReceipts[i].SubmissionOutcome = "not_submitted"
		}
		writeJSON(output, imageBatchValidationFailure("One or more items failed offline validation; no API requests were sent.", itemReceipts))
		return errors.New("image-batch preflight failed")
	}

	if req.journal != nil && req.journal.check(prepared) != nil {
		return localStop(output, "duplicate_request_or_changed_asset")
	}
	if dryRun {
		writeJSON(output, imageBatchReceipt{
			OK:                true,
			Command:           "image-batch",
			Kind:              "image",
			BatchStatus:       "validated",
			DryRun:            true,
			TotalItems:        len(itemReceipts),
			NotSubmittedCount: len(itemReceipts),
			NextStep:          "none",
			NextAction:        "All batch items passed offline validation; run image-batch without --dry-run to submit once.",
			Items:             itemReceipts,
		})
		return nil
	}

	itemSvcs := make([]service, len(prepared))
	var resolvedTokens []string
	defer func() {
		for k := range resolvedTokens {
			clearString(&resolvedTokens[k])
		}
	}()
	for i, tr := range prepared {
		itemSvc := svc
		if itemSvc.token == "" {
			tok, connID, authProf, cerr := credentialForModelConnection(svc.host, tr.Model, "")
			if cerr != nil {
				code, msg, next := credentialFailureDetails(cerr)
				for j := range itemReceipts {
					itemReceipts[j].Status = "not_submitted"
					itemReceipts[j].SubmissionOutcome = "not_submitted"
				}
				itemReceipts[i].FailurePhase = "validation"
				itemReceipts[i].LocalErrorCode = code
				itemReceipts[i].ErrorMessage = msg
				itemReceipts[i].NextAction = next
				writeJSON(output, imageBatchReceipt{
					OK:                false,
					Command:           "image-batch",
					Kind:              "image",
					BatchStatus:       "failed",
					TotalItems:        len(itemReceipts),
					NotSubmittedCount: len(itemReceipts),
					FailurePhase:      "validation",
					LocalErrorCode:    code,
					ErrorMessage:      msg,
					NextStep:          "await_user",
					NextAction:        next,
					Items:             itemReceipts,
				})
				return cerr
			}
			resolvedTokens = append(resolvedTokens, tok)
			itemSvc.token = tok
			itemSvc.connectionID = connID
			itemSvc.authProfile = authProf
		}
		itemSvcs[i] = itemSvc
	}

	type pendingBatchItem struct {
		batchIndex int
		recordPath string
		nextReadAt time.Time
		readsDone  int
		maxReads   int
	}
	var pending []pendingBatchItem
	var immediateDownload []int
	circuitBroken := false
	circuitBreakReason := ""
	submittedCount := 0

	if req.journal != nil && req.journal.begin() != nil {
		return localStop(output, "checkpoint_failed")
	}
	// Phase 1: Sequential submit with independent atomic task records and immediate circuit breaker.
	for i := range prepared {
		if circuitBroken {
			itemReceipts[i].Status = "not_submitted"
			itemReceipts[i].SubmissionOutcome = "not_submitted"
			itemReceipts[i].NextStep = "none"
			itemReceipts[i].NextAction = "Stopped submitting remaining items after an earlier batch error; no API request was sent for this item."
			continue
		}
		if req.journal != nil && req.journal.reserve(i) != nil {
			circuitBroken = true
			circuitBreakReason = "submission_failed"
			itemReceipts[i].Status = "not_submitted"
			itemReceipts[i].SubmissionOutcome = "not_submitted"
			itemReceipts[i].LocalErrorCode = "checkpoint_failed"
			itemReceipts[i].FailurePhase = "validation"
			itemReceipts[i].ErrorMessage = "Could not reserve the request. Check the plan before continuing."
			continue
		}
		var submitBuf bytes.Buffer
		submitErr := executeRecordedTask("submit", recordPaths[i], prepared[i], 0, "", &submitBuf, itemSvcs[i])
		submitted, parseErr := decodeInnerReceipt(&submitBuf)
		if submitErr != nil || parseErr != nil || !submitted.OK {
			if parseErr == nil {
				itemReceipts[i] = itemReceiptFromReceipt(i, req.Items[i].Label, recordPaths[i], "failed", submitted)
				if submitted.ReconciliationRequired || submitted.LocalErrorCode == "task_record_unavailable" || submitted.LocalErrorCode == "task_record_write_failed" {
					circuitBroken = true
					circuitBreakReason = "submission_failed"
				} else if submitted.Status == "unknown" || submitted.OK {
					circuitBroken = true
					circuitBreakReason = "submission_unknown"
				} else if broken, reason := shouldCircuitBreakBatch(submitted); broken {
					circuitBroken = true
					circuitBreakReason = reason
				}
			} else {
				itemReceipts[i] = imageBatchItemReceipt{
					BatchIndex:        i,
					Label:             req.Items[i].Label,
					Status:            "failed",
					Model:             prepared[i].Model,
					Operation:         prepared[i].Operation,
					RecordPath:        recordPaths[i],
					SubmissionOutcome: "unknown",
					FailurePhase:      "submission",
					NextStep:          "await_user",
					ErrorMessage:      "Submission failed before returning a valid receipt; do not resubmit automatically.",
					NextAction:        "Preserve this task record; do not submit another replacement automatically.",
				}
				circuitBroken = true
				circuitBreakReason = "submission_unknown"
			}
			continue
		}
		submittedCount++
		itemReceipts[i] = itemReceiptFromReceipt(i, req.Items[i].Label, recordPaths[i], "pending", submitted)
		if submitted.ReconciliationRequired {
			itemReceipts[i].Status = "failed"
			itemReceipts[i].NextStep = "await_user"
			continue
		}
		if terminalFailure(submitted.Status) {
			itemReceipts[i].Status = "failed"
			continue
		}
		if terminalSuccess(submitted.Status) {
			immediateDownload = append(immediateDownload, i)
			continue
		}
		nextAt := svc.clock().Add(5 * time.Second)
		if d := retryDelay(submitted.RetryNotBefore, svc.clock()); d > 0 {
			nextAt = svc.clock().Add(d)
		} else if parsed, perr := time.Parse(time.RFC3339, submitted.RetryNotBefore); perr == nil && !parsed.After(svc.clock()) {
			nextAt = svc.clock()
		}
		maxReads := pollingPolicy("image", prepared[i].Poll).maxReads
		pending = append(pending, pendingBatchItem{
			batchIndex: i,
			recordPath: recordPaths[i],
			nextReadAt: nextAt,
			readsDone:  0,
			maxReads:   maxReads,
		})
	}

	// Phase 2 & 3: Shared 90s bounded foreground window for parallel polling and immediate download.
	windowDeadlineSecs := waitWindowSeconds
	for _, tr := range prepared {
		if tr.Poll != nil && tr.Poll.DeadlineSecs > 0 && tr.Poll.DeadlineSecs < windowDeadlineSecs {
			windowDeadlineSecs = tr.Poll.DeadlineSecs
		}
	}
	baseCtx := svc.parentCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	sigCtx, stopSignals := signal.NotifyContext(baseCtx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	ctx, cancel := context.WithTimeout(sigCtx, time.Duration(windowDeadlineSecs)*time.Second)
	defer cancel()
	windowEnd := svc.clock().Add(time.Duration(windowDeadlineSecs) * time.Second)

	downloadItem := func(idx int) {
		dl, dlErr := downloadMissingRecordedArtifacts(recordPaths[idx], outputDir, itemSvcs[idx])
		status := "downloaded"
		if dlErr != nil || !dl.OK {
			status = "failed"
		}
		itemReceipts[idx] = itemReceiptFromReceipt(idx, req.Items[idx].Label, recordPaths[idx], status, dl)
	}

	for _, idx := range immediateDownload {
		downloadItem(idx)
	}

	deferred := false
	for len(pending) > 0 && sigCtx.Err() == nil && ctx.Err() == nil {
		earliestIdx := -1
		var earliest time.Time
		activeCount := 0
		for _, p := range pending {
			if p.readsDone >= p.maxReads {
				continue
			}
			activeCount++
			if earliestIdx == -1 || p.nextReadAt.Before(earliest) {
				earliestIdx = 0
				earliest = p.nextReadAt
			}
		}
		if activeCount == 0 {
			break
		}
		now := svc.clock()
		if earliest.After(windowEnd) {
			deferred = true
			break
		}
		if earliest.After(now) {
			if !svc.waitFor(ctx, earliest.Sub(now)) {
				deferred = true
				break
			}
		} else if ctx.Err() != nil {
			break
		}
		effectiveNow := svc.clock()
		if earliest.After(effectiveNow) {
			effectiveNow = earliest
		}
		nextPending := pending[:0]
		for _, p := range pending {
			if p.readsDone >= p.maxReads {
				nextPending = append(nextPending, p)
				continue
			}
			if p.nextReadAt.After(effectiveNow) {
				nextPending = append(nextPending, p)
				continue
			}
			st, stErr := pollBatchItemStatus(ctx, p.recordPath, itemSvcs[p.batchIndex])
			p.readsDone++
			if sigCtx.Err() != nil {
				// Preserve still-pending item cleanly on interrupt rather than recording a failure.
				nextPending = append(nextPending, p)
				continue
			}
			if st.HTTPStatus == 429 && st.RetryAfterSecs > 0 && p.readsDone < p.maxReads {
				delay := retryDelay(st.RetryNotBefore, svc.clock())
				if delay <= 0 {
					delay = time.Duration(st.RetryAfterSecs) * time.Second
				}
				p.nextReadAt = svc.clock().Add(delay)
				nextPending = append(nextPending, p)
				continue
			}
			if stErr != nil || !st.OK {
				itemReceipts[p.batchIndex] = itemReceiptFromReceipt(p.batchIndex, req.Items[p.batchIndex].Label, p.recordPath, "failed", st)
				continue
			}
			if st.ReconciliationRequired || terminalFailure(st.Status) {
				itemReceipts[p.batchIndex] = itemReceiptFromReceipt(p.batchIndex, req.Items[p.batchIndex].Label, p.recordPath, "failed", st)
				continue
			}
			if terminalSuccess(st.Status) {
				downloadItem(p.batchIndex)
				continue
			}
			nextDelay := 3 * time.Second
			if d := retryDelay(st.RetryNotBefore, svc.clock()); d > nextDelay {
				nextDelay = d
			}
			p.nextReadAt = effectiveNow.Add(nextDelay)
			nextPending = append(nextPending, p)
		}
		pending = nextPending
	}

	for _, p := range pending {
		if sigCtx.Err() != nil {
			res := withUnifiedResumeHint(receipt{
				OK:             true,
				Kind:           "image",
				Model:          itemReceipts[p.batchIndex].Model,
				TaskID:         itemReceipts[p.batchIndex].TaskID,
				Status:         "pending",
				NextStep:       "await_user",
				FailurePhase:   "status",
				LocalErrorCode: "api_request_cancelled",
				ErrorMessage:   "The foreground batch wait was interrupted before completion. This task ID and record are preserved.",
				NextAction:     "Continue this task with resume using its record path; do not submit again.",
			}, svc.host, p.recordPath, outputDir)
			itemReceipts[p.batchIndex] = itemReceiptFromReceipt(p.batchIndex, req.Items[p.batchIndex].Label, p.recordPath, "pending", res)
			continue
		}
		updated, uerr := recordBatchWindowEnded(p.recordPath, deferred, svc.host, outputDir, itemSvcs[p.batchIndex])
		if uerr == nil {
			itemReceipts[p.batchIndex] = itemReceiptFromReceipt(p.batchIndex, req.Items[p.batchIndex].Label, p.recordPath, "pending", updated)
		} else {
			it := &itemReceipts[p.batchIndex]
			it.Status = "pending"
			it.NextStep = "await_user"
			it.NextCommand = nil
			it.FailurePhase = "status"
			it.LocalErrorCode = "task_record_unavailable"
			it.ErrorMessage = "Wait progress could not be saved."
			it.NextAction = "Preserve the task ID and check the original record before continuing."
		}
	}

	downloadedCount, pendingCount, failedCount, notSubmittedCount := 0, 0, 0, 0
	for _, it := range itemReceipts {
		switch it.Status {
		case "downloaded":
			downloadedCount++
		case "pending":
			pendingCount++
		case "failed":
			failedCount++
		case "not_submitted":
			notSubmittedCount++
		}
	}

	batchStatus := "failed"
	nextStep := "await_user"
	nextAction := "No batch items completed; follow the per-item error guidance and do not automatically resubmit submitted or unknown items."
	ok := false
	switch {
	case downloadedCount == len(itemReceipts):
		batchStatus = "completed"
		nextStep = "deliver"
		nextAction = "All batch images are downloaded and verified. Hand off each file to the user and acknowledge each item's record with delivered --method <tier>."
		ok = true
	case downloadedCount > 0 && pendingCount > 0:
		batchStatus = "partial"
		nextStep = "partial_deliver_and_resume"
		nextAction = "Hand off downloaded images and acknowledge their records with delivered, then continue pending items using each item's resume next_command."
		ok = true
	case downloadedCount > 0:
		batchStatus = "partial"
		nextStep = "deliver"
		nextAction = "Hand off downloaded images and acknowledge their records with delivered; follow each remaining item's failure or not_submitted status without resubmitting submitted tasks."
		ok = true
	case pendingCount > 0:
		batchStatus = "pending"
		nextStep = "wait"
		nextAction = "Tasks are still processing. Continue each pending item using its resume next_command; do not submit again."
		ok = true
	}

	for _, it := range itemReceipts {
		if it.Status == "pending" && it.NextStep == "await_user" {
			nextStep = "await_user"
			if downloadedCount > 0 {
				nextStep = "deliver"
			}
			nextAction = "Hand off verified files first. Check each pending record and respect deferred waits or interruptions. Do not automatically continue stopped items."
			break
		}
	}
	receiptOut := imageBatchReceipt{
		OK:                 ok,
		Command:            "image-batch",
		Kind:               "image",
		BatchStatus:        batchStatus,
		TotalItems:         len(itemReceipts),
		SubmittedCount:     submittedCount,
		DownloadedCount:    downloadedCount,
		PendingCount:       pendingCount,
		FailedCount:        failedCount,
		NotSubmittedCount:  notSubmittedCount,
		CircuitBroken:      circuitBroken,
		CircuitBreakReason: circuitBreakReason,
		NextStep:           nextStep,
		NextAction:         nextAction,
		Items:              itemReceipts,
	}
	if !ok {
		for _, it := range itemReceipts {
			if it.Status == "failed" {
				receiptOut.FailurePhase = it.FailurePhase
				receiptOut.LocalErrorCode = it.LocalErrorCode
				receiptOut.ErrorMessage = it.ErrorMessage
				break
			}
		}
	}
	if j := req.journal; j != nil && notSubmittedCount > 0 {
		for i, it := range itemReceipts {
			if it.Status == "not_submitted" {
				j.cursor.NotSubmitted = append(j.cursor.NotSubmitted, i)
			}
		}
		if saveProject(j.project.file("cursor"), j.cursor, false) != nil {
			receiptOut.OK = false
			ok = false
			receiptOut.LocalErrorCode = "checkpoint_failed"
			receiptOut.ErrorMessage = "Preserve the per-item receipts. The project cursor could not be updated."
		}
	}
	writeJSON(output, receiptOut)
	if !ok {
		return errors.New("image-batch did not produce outputs")
	}
	return nil
}

func cloneParameters(src map[string]any) map[string]any {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
