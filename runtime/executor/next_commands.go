package main

import (
	"os"
	"path/filepath"
	"strconv"
)

// Next-command hints are local orchestration conveniences only. They copy
// identifiers the caller already holds (host, explicit record path, index and
// output directory) so a host can run the same-task step without hand
// assembly. They never authorize a new task, contain credentials or prompts,
// or replace the next_step stop conditions.

func executorCommandPath() string {
	path, err := os.Executable()
	if err != nil || !filepath.IsAbs(path) {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil && filepath.IsAbs(resolved) {
		return resolved
	}
	return path
}

func withRecordedNextCommands(result receipt, host, recordPath string, record taskRecord, index int) receipt {
	result.NextCommand, result.AfterHandoffCommand, result.NextRequest = nil, nil, nil
	executable := executorCommandPath()
	if executable == "" || recordPath == "" || !filepath.IsAbs(recordPath) || result.TaskID == "" {
		return result
	}
	command := func(name string, extra ...string) []string {
		argv := []string{executable, name}
		if host != "" {
			argv = append(argv, "--host", host)
		}
		argv = append(argv, "--record", recordPath)
		return append(argv, extra...)
	}
	switch result.NextStep {
	case "wait":
		if host != "" {
			result.NextCommand = command("resume")
		}
	case "content":
		next, ok := nextContentIndex(record)
		if !ok || host == "" {
			return result
		}
		directory := record.OutputDir
		if directory == "" || !filepath.IsAbs(directory) {
			directory = filepath.Dir(recordPath)
		}
		result.NextCommand = command("content", "--index", strconv.Itoa(next), "--output-dir", directory)
	case "download_link":
		if host != "" && validOutputIndex(record.request(), index) {
			result.NextCommand = command("download-link", "--index", strconv.Itoa(index))
		}
	case "deliver":
		// Do not pre-fill a delivery method in after_handoff_command: the host
		// must explicitly record whether it actually attached, rendered inline,
		// or only presented a verified local path (--method <tier>).
		if len(result.DownloadedIndexes) > 0 {
			result.AfterHandoffCommand = nil
		}
	}
	return result
}

// The smallest requested index that is neither delivered nor already
// downloaded. Downloaded-but-undelivered files are handed off first instead.
func nextContentIndex(record taskRecord) (int, bool) {
	if record.PendingRedeliveryIndex != nil {
		return 0, false
	}
	count := taskOutputCount(record.request())
	delivered := map[int]bool{}
	for _, index := range record.Delivered {
		delivered[index] = true
	}
	for index := 0; index < count; index++ {
		if delivered[index] {
			continue
		}
		if _, downloaded := record.Downloaded[index]; downloaded {
			return 0, false
		}
		return index, true
	}
	return 0, false
}

// Without an explicit record, return the exact same-task request JSON that the
// host should write to a new file for the next wait or content command. The
// caller adds only output_dir for content; nothing here enables submission.
func nextSameTaskRequest(result receipt) map[string]any {
	if !result.OK || result.TaskID == "" || result.Kind == "" || result.ReconciliationRequired {
		return nil
	}
	if result.NextStep != "wait" && result.NextStep != "content" {
		return nil
	}
	if result.NextStep == "content" && len(result.DownloadedIndexes) > 0 {
		return nil
	}
	request := map[string]any{"kind": result.Kind, "task_id": result.TaskID}
	if result.OriginalOperation != "" {
		request["original_operation"] = result.OriginalOperation
	}
	if result.Model != "" {
		request["model"] = result.Model
	}
	if result.RequestedCount > 0 {
		request["requested_count"] = result.RequestedCount
	}
	if len(result.Parameters) > 0 {
		request["parameters"] = result.Parameters
	}
	switch result.NextStep {
	case "wait":
		if result.RetryNotBefore != "" {
			request["retry_not_before"] = result.RetryNotBefore
		}
		if result.WaitWindowsCompleted > 0 {
			request["wait_windows_completed"] = result.WaitWindowsCompleted
		}
		if result.WaitUntilComplete {
			request["poll"] = map[string]any{"wait_until_complete": true}
		}
	case "content":
		if result.Kind == "image" && result.RequestedCount == 0 {
			return nil
		}
		request["task_status"] = "completed"
		request["index"] = 0
	}
	return request
}
