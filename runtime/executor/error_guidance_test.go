package main

import (
	"strings"
	"testing"
)

func TestFailureGuidanceCategoriesAndTaskBoundaries(t *testing.T) {
	for code := range publicErrorMessages {
		if apiErrorAction(code, 0) == "" {
			t.Errorf("missing guidance for %s", code)
		}
	}
	tests := []struct {
		name string
		in   receipt
		want string
	}{
		{"quota", receipt{APIErrorCode: "insufficient_quota", SubmissionOutcome: "rejected", Kind: "image"}, "wallet"},
		{"balance", receipt{APIErrorCode: "insufficient_balance"}, "recharge"},
		{"unknown submission", receipt{APIErrorCode: "rate_limit", SubmissionOutcome: "unknown"}, "Do not repeat the POST"},
		{"same task", receipt{APIErrorCode: "service_unavailable", TaskID: "task-1"}, "Keep this task ID"},
		{"terminal", receipt{TaskID: "task-1", Status: "failed"}, "Do not continue polling"},
		{"local exception", receipt{LocalErrorCode: "balance_usage_auth_rejected", HTTPStatus: 401, NextAction: "Keep the working media connection."}, "Keep the working media connection."},
		{"unknown code", receipt{APIErrorCode: "untrusted", NextAction: "existing safe action"}, "existing safe action"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := guideFailure(tt.in)
			if !strings.Contains(got.NextAction, tt.want) {
				t.Fatalf("action=%s", got.NextAction)
			}
			if guideFailure(got).NextAction != got.NextAction {
				t.Fatal("guidance is not idempotent")
			}
		})
	}
	for _, code := range []string{"insufficient_quota", "insufficient_balance"} {
		if !strings.Contains(apiErrorAction(code, 0), "https://console.puretokensx.com/wallet") {
			t.Errorf("missing official wallet recharge link for %s", code)
		}
	}
	for _, status := range []int{401, 402, 403, 404, 413, 429, 503} {
		if apiErrorAction("", status) == "" {
			t.Errorf("missing status guidance %d", status)
		}
	}
	if !strings.Contains(apiErrorAction("", 402), "https://console.puretokensx.com/wallet") {
		t.Fatal("HTTP 402 missing official wallet recharge link")
	}
	for _, code := range []string{"", "request_too_large"} {
		action := apiErrorAction(code, 413)
		if !strings.Contains(action, "Preserve the originals") || strings.Contains(action, "no task was created") || !strings.Contains(action, "HTTPS") {
			t.Fatal("unsafe 413 guidance", action)
		}
	}
	failed := guideReceipt(receipt{Kind: "image", FailurePhase: "content", HTTPStatus: 503, TaskID: "existing", Status: "completed", RequestedCount: 1})
	if failed.NextStep != "await_user" || !strings.Contains(failed.NextAction, "temporarily unavailable") || !strings.Contains(failed.NextAction, "Keep this task ID and index") || !strings.Contains(failed.NextAction, "Do not call download-link") {
		t.Fatal(failed)
	}
	for _, code := range []string{"invalid_reference_media", "media_upload_ticket_error"} {
		action := apiErrorAction(code, 400)
		if !strings.Contains(action, "supported format and size limit") || !strings.Contains(action, "No task was created") {
			t.Fatalf("%s missing actionable upload guidance: %s", code, action)
		}
	}
	if strings.Contains(apiErrorAction("", 429), "recharge") {
		t.Fatal("429 mistaken for balance failure")
	}
	if !strings.Contains(apiErrorAction("model_not_allowed", 403), "models --groups") {
		t.Fatal("model_not_allowed missing models --groups lookup guidance")
	}
	for _, tc := range []struct {
		code   string
		status int
	}{
		{"model_not_found", 404},
		{"", 404},
		{"model_not_allowed", 403},
	} {
		action := apiErrorAction(tc.code, tc.status)
		if !strings.Contains(action, "models --groups") || !strings.Contains(action, "auth set --host <host> --name") {
			t.Fatalf("code=%q status=%d missing group or scoped-key guidance: %s", tc.code, tc.status, action)
		}
		if strings.Contains(action, "wallet") || strings.Contains(action, "recharge") {
			t.Fatalf("code=%q status=%d unexpectedly mentioned recharge: %s", tc.code, tc.status, action)
		}
	}
	sync404 := mergeSyncFailureAction("model_not_found", 404, false, "Stop.")
	if !strings.Contains(sync404, "models --groups") || !strings.Contains(sync404, "Stop.") {
		t.Fatalf("sync 404 missing models --groups guidance or stop boundary: %s", sync404)
	}
	if !strings.Contains(apiErrorAction("invalid_api_key", 401), "auth status") {
		t.Fatal("invalid_api_key missing unified auth status/set troubleshooting hint")
	}
	sync402 := mergeSyncFailureAction("", 402, false, "Stop.")
	if !strings.Contains(sync402, "https://console.puretokensx.com/wallet") || !strings.Contains(sync402, "Stop.") {
		t.Fatalf("sync 402 missing recharge guidance or stop boundary: %s", sync402)
	}
	syncNet := mergeSyncFailureAction("", 0, true, "Stop.")
	if !strings.Contains(syncNet, "outbound HTTPS") || !strings.Contains(syncNet, "Stop.") {
		t.Fatalf("sync network failure missing HTTPS/proxy guidance: %s", syncNet)
	}
}

func TestImageDownloadFailureOffersOnlySameTaskLink(t *testing.T) {
	base := receipt{Kind: "image", TaskID: "image-existing", Status: "completed", RequestedCount: 1, FailurePhase: "content", LocalErrorCode: "media_download_stalled", HTTPStatus: 200}
	if got := guideReceipt(base); got.NextStep != "download_link" {
		t.Fatalf("completed image download did not offer bounded link recovery: %s", got.NextStep)
	}
	for _, change := range []func(*receipt){
		func(r *receipt) { r.Kind = "video" },
		func(r *receipt) { r.Status = "pending" },
		func(r *receipt) { r.ReconciliationRequired = true },
		func(r *receipt) { r.HTTPStatus = 403 },
		func(r *receipt) { r.HTTPStatus = 429 },
		func(r *receipt) { r.LocalErrorCode = "invalid_media_content" },
		func(r *receipt) { r.LocalErrorCode = "media_output_format_mismatch" },
		func(r *receipt) { r.LocalErrorCode = "download_link_unavailable" },
		func(r *receipt) { r.SubmissionOutcome = "unknown" },
		func(r *receipt) { r.RequestedCount = 0 },
		func(r *receipt) { r.RetryAfterSecs = 30 },
		func(r *receipt) { r.APIErrorCode = "permission_denied" },
	} {
		in := base
		change(&in)
		if got := guideReceipt(in); got.NextStep != "await_user" {
			t.Fatalf("unsupported recovery continued: %+v", got)
		}
	}
}
