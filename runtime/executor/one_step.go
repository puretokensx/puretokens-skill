package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
)

// One-step media orchestration: submit -> atomically persist task_id -> bounded
// 90s wait -> auto-download & verify local bytes. Billing safety is unchanged:
// at most one POST is ever issued, the task record is persisted before any wait,
// and timeouts/errors return a single resume command without resubmission.

func isOneStepCommand(command string) bool {
	return command == "image" || command == "video" || command == "generate"
}

func autoRecordPath(outputDir string) (string, error) {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	return filepath.Join(outputDir, "puretokens-task-"+hex.EncodeToString(nonce[:])+".json"), nil
}

func validateExistingOutputDir(dir string) error {
	if dir == "" || !filepath.IsAbs(dir) {
		return errors.New("output-dir must be an existing absolute directory")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return errors.New("output-dir must be an existing absolute directory")
	}
	return nil
}

func decodeInnerReceipt(buf *bytes.Buffer) (receipt, error) {
	var r receipt
	if err := json.Unmarshal(buf.Bytes(), &r); err != nil {
		return receipt{}, err
	}
	return r, nil
}

func expectedArtifactIndexes(record taskRecord) []int {
	req := record.request()
	count := taskOutputCount(req)
	if count <= 0 {
		count = 1
	}
	indexes := make([]int, 0, count)
	for i := 0; i < count; i++ {
		indexes = append(indexes, i)
	}
	return indexes
}

func downloadMissingRecordedArtifacts(recordPath, outputDir string, svc service) (receipt, error) {
	record, err := loadTaskRecord(recordPath)
	if err != nil {
		return validationFailure("The task record could not be read. Recover the original receipt; do not submit again."), err
	}
	indexes := expectedArtifactIndexes(record)
	var allPaths []string
	var allIndexes []int
	var lastReceipt receipt
	for _, idx := range indexes {
		if record.PendingRedeliveryIndex != nil && *record.PendingRedeliveryIndex != idx || record.PendingRedeliveryIndex == nil && slices.Contains(record.Delivered, idx) {
			continue
		}
		if existingPath, ok := record.Downloaded[idx]; ok {
			if proof, hasProof := record.DownloadProofs[idx]; hasProof &&
				validDownloadProof(proof, artifactKind(record.Kind, idx)) &&
				taskArtifactFormatMatches(record.request(), idx, proof.MediaType) && svc.checkDownloadProof(existingPath, proof) {
				allPaths = append(allPaths, existingPath)
				allIndexes = append(allIndexes, idx)
				continue
			}
		}
		var contentBuf bytes.Buffer
		err := executeRecordedTask("content", recordPath, taskRequest{}, idx, outputDir, &contentBuf, svc)
		parsed, parseErr := decodeInnerReceipt(&contentBuf)
		if err != nil || parseErr != nil || !parsed.OK {
			if parseErr == nil {
				if len(allPaths) > 0 && len(parsed.DownloadedPaths) == 0 {
					parsed.DownloadedPaths = allPaths
					parsed.DownloadedIndexes = allIndexes
				}
				return parsed, errors.New("content download failed")
			}
			return validationFailure("Media content could not be retrieved; keep this task record and resume without resubmitting."), errors.New("content download failed")
		}
		lastReceipt = parsed
		allPaths = append(allPaths, parsed.DownloadedPaths...)
		allIndexes = append(allIndexes, parsed.DownloadedIndexes...)
		if refreshed, rerr := loadTaskRecord(recordPath); rerr == nil {
			record = refreshed
		}
	}
	if lastReceipt.TaskID == "" {
		lastReceipt = taskReceipt(record.request(), record.TaskID, record.Status)
		lastReceipt.RecordPath = recordPath
	}
	if record.deliveryComplete() {
		lastReceipt.DeliveryStatus = "delivered"
		lastReceipt.NextStep = "done"
		lastReceipt.DeliveredIndexes = record.Delivered
		return lastReceipt, nil
	}
	lastReceipt.OK = true
	lastReceipt.DownloadedPaths = allPaths
	lastReceipt.DownloadedIndexes = allIndexes
	lastReceipt.DeliveryStatus = "downloaded_awaiting_host_delivery"
	lastReceipt.NextStep = "deliver"
	lastReceipt.NextCommand = nil
	lastReceipt.NextAction = "Hand off the verified local file(s) to the user; do not resubmit."
	return lastReceipt, nil
}

func withUnifiedResumeHint(result receipt, host, recordPath, outputDir string) receipt {
	if result.NextStep == "wait" && host != "" && recordPath != "" {
		exe := executorCommandPath()
		if exe != "" {
			cmd := []string{exe, "resume", "--host", host, "--record", recordPath}
			if outputDir != "" && filepath.IsAbs(outputDir) {
				cmd = append(cmd, "--output-dir", outputDir)
			}
			result.NextCommand = cmd
		}
	}
	return result
}

func executeOneStepMedia(command, recordPath, outputDir string, request taskRequest, dryRun bool, output io.Writer, svc service) error {
	if command == "image" || command == "video" {
		if request.Kind == "" {
			request.Kind = command
		} else if request.Kind != command {
			writeReceipt(output, validationFailure("Request kind must match the "+command+" command; no API request was sent."))
			return errors.New("mismatched command kind")
		}
	}
	if dryRun {
		return executePreflight(output, svc, request)
	}
	if err := validateExistingOutputDir(outputDir); err != nil {
		writeReceipt(output, validationFailure("Provide an existing absolute --output-dir for one-step media generation; no API request was sent."))
		return err
	}
	if recordPath == "" {
		generated, err := autoRecordPath(outputDir)
		if err != nil {
			writeReceipt(output, validationFailure("Could not allocate a task record path in --output-dir; no API request was sent."))
			return err
		}
		recordPath = generated
	}
	// Phase 1: Submit once and persist task_id atomically to recordPath.
	var submitBuf bytes.Buffer
	submitErr := executeRecordedTask("submit", recordPath, request, 0, "", &submitBuf, svc)
	submitted, parseErr := decodeInnerReceipt(&submitBuf)
	if submitErr != nil || parseErr != nil || !submitted.OK {
		if parseErr == nil {
			writeReceipt(output, submitted)
		} else {
			writeReceipt(output, validationFailure("Submission failed before returning a valid receipt; do not resubmit automatically."))
		}
		if submitErr != nil {
			return submitErr
		}
		return errors.New("submit failed")
	}
	// Phase 2: Wait up to one 90s foreground window if still in progress.
	current := submitted
	if !terminalSuccess(current.Status) && !terminalFailure(current.Status) && !current.ReconciliationRequired {
		var waitBuf bytes.Buffer
		waitErr := executeRecordedTask("resume", recordPath, taskRequest{}, 0, "", &waitBuf, svc)
		waited, wParseErr := decodeInnerReceipt(&waitBuf)
		if wParseErr == nil {
			current = waited
		}
		if waitErr != nil {
			writeReceipt(output, withUnifiedResumeHint(current, svc.host, recordPath, outputDir))
			return waitErr
		}
	}
	if !terminalSuccess(current.Status) || current.ReconciliationRequired {
		writeReceipt(output, withUnifiedResumeHint(current, svc.host, recordPath, outputDir))
		return nil
	}
	// Phase 3: Download and verify all authorized outputs into outputDir.
	delivered, dlErr := downloadMissingRecordedArtifacts(recordPath, outputDir, svc)
	writeReceipt(output, delivered)
	return dlErr
}

// executeUnifiedResume runs resume with --output-dir: continues waiting if
// pending, automatically downloads & verifies outputs once completed, or
// verifies already-downloaded local files without network access.
func executeUnifiedResume(recordPath, outputDir string, output io.Writer, svc service) error {
	if err := validateExistingOutputDir(outputDir); err != nil {
		writeReceipt(output, validationFailure("Provide an existing absolute --output-dir for unified resume."))
		return err
	}
	record, err := loadTaskRecord(recordPath)
	if err != nil {
		writeReceipt(output, validationFailure("The task record could not be read. Recover the original receipt; do not submit again."))
		return err
	}
	// If already completed without reconciliation, skip wait and download/verify directly.
	if terminalSuccess(record.Status) && !record.ReconciliationRequired {
		delivered, dlErr := downloadMissingRecordedArtifacts(recordPath, outputDir, svc)
		writeReceipt(output, delivered)
		return dlErr
	}
	var waitBuf bytes.Buffer
	waitErr := executeRecordedTask("resume", recordPath, taskRequest{}, 0, "", &waitBuf, svc)
	waited, parseErr := decodeInnerReceipt(&waitBuf)
	if waitErr != nil || parseErr != nil {
		if parseErr == nil {
			writeReceipt(output, withUnifiedResumeHint(waited, svc.host, recordPath, outputDir))
		} else {
			writeReceipt(output, validationFailure("Resume could not decode its receipt; preserve the task record and do not resubmit."))
		}
		if waitErr != nil {
			return waitErr
		}
		return errors.New("resume failed")
	}
	if !terminalSuccess(waited.Status) || waited.ReconciliationRequired {
		writeReceipt(output, withUnifiedResumeHint(waited, svc.host, recordPath, outputDir))
		return nil
	}
	delivered, dlErr := downloadMissingRecordedArtifacts(recordPath, outputDir, svc)
	writeReceipt(output, delivered)
	return dlErr
}
