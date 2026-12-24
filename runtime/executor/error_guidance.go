package main

import (
	"net/http"
	"strings"
)

// This is a local orchestration hint, never authorization to create a task.
// Recompute after record persistence/handoff checks, which can change success.
func guideReceipt(result receipt) receipt {
	result = guideFailure(result)
	result.NextStep = ""
	if result.Kind == "" {
		return result
	}
	switch {
	case !result.OK && result.Validation != nil && result.LocalErrorCode == "media_request_invalid" && result.FailurePhase == "validation" && result.SubmissionOutcome == "not_submitted" && result.TaskID == "" && !result.ReconciliationRequired:
		result.NextStep = "correct_request"
	case !result.OK:
		result.WaitOutcome = ""
		result.NextStep = "await_user"
		if imageLinkFallbackEligible(result) {
			result.NextStep = "download_link"
		}
	case result.DownloadLink != nil && result.DeliveryStatus == "link_available":
		result.NextStep = "present_link"
	case result.DeliveryStatus == "delivered":
		result.NextStep = "done"
	case len(result.DownloadedPaths) > 0:
		result.NextStep = "deliver"
	case result.TaskID == "":
		result.NextStep = "await_user"
	case result.ReconciliationRequired || terminalFailure(result.Status) || result.Status == "unknown":
		result.NextStep = "await_user"
	case terminalSuccess(result.Status):
		result.NextStep = "content"
	case result.WaitOutcome == "retry_deferred" || result.WaitWindowsCompleted >= effectiveAutoWaitWindows(result.Kind, result.Model, result.WaitUntilComplete, ""):
		result.NextStep = "await_user"
	default:
		result.NextStep = "wait"
	}
	return result
}

// Curated actions only. Never derive a diagnosis or an action from raw server text.
func apiErrorAction(code string, status int) string {
	switch code {
	case "insufficient_quota":
		return "Visit the Pure Tokens official Wallet & Recharge page at https://console.puretokensx.com/wallet to check your wallet and recharge as needed. Also check this API key's allowance: a quota error does not identify which limit is exhausted, and recharging does not necessarily resolve a key limit."
	case "insufficient_balance":
		return "Visit the Pure Tokens official Wallet & Recharge page at https://console.puretokensx.com/wallet to check your balance and recharge as needed. No missing amount or successful retry is guaranteed."
	case "auth_required", "invalid_api_key", "authentication_error":
		return "Check the selected Pure Tokens connection in the host's own settings and its credential validity (or run puretokens-api auth status / auth set in a local terminal if using a unified connection file). Do not paste credentials into chat."
	case "permission_denied", "query_denied", "model_not_allowed":
		return "Check this API key's permission for the requested endpoint or model; for model-permission rejections, run anonymous models --groups to look up the Pure Tokens Switch group, then either add that group in Switch (retaining existing groups) or add a model-scoped supplementary key in your local terminal via puretokens-api auth set --host <host> --name <profile> --models <model-list> (never paste keys into chat). Do not replace the connection or switch models automatically."
	case "model_not_found":
		return "Check the exact model ID and run anonymous models --groups to see which Pure Tokens Switch group lists it; then either add that group in Switch (retaining existing groups) or add a model-scoped supplementary key in your local terminal via puretokens-api auth set --host <host> --name <profile> --models <model-list> (never paste keys into chat). Choose an alternative model only with the user's agreement."
	case "request_body_incomplete":
		return "The upload was interrupted before task creation. Check the connection before a new submission."
	case "submission_conflict":
		return "Keep the original submission record. Do not automatically submit another task."
	case "invalid_request", "invalid_request_error", "invalid_parameter", "unsupported_parameter", "unsupported_operation":
		return "Check the selected model's declared fields, values and operation, then correct the request while preserving the user's intent. Use preflight only if a separate check is requested."
	case "request_too_large":
		return "The request exceeded a size limit. Preserve the originals. Use a public HTTPS reference only if supplied by the user and allowed by the model. Do not infer billing or repeat the submission."
	case "invalid_image_header":
		return "Check that the original image is complete and readable. Select a valid image before submitting again."
	case "invalid_image_dimensions":
		return "Check the reference image dimensions and reduce its pixel count before submitting again."
	case "invalid_image_mask":
		return "Use one valid local PNG mask with the original image. Do not supply a mask URL."
	case "invalid_reference_media", "media_upload_ticket_error":
		return "Check that the local media file uses a supported format and size limit, then try again or provide a public HTTPS URL. No task was created."
	case "content_policy_violation", "content_moderation", "moderation_blocked":
		return "Explain the content rejection and ask the user to revise the request. Do not change models or rewrite it automatically to bypass the rejection."
	case "rate_limit", "rate_limited", "rate_limit_exceeded":
		return "Honor the returned retry_not_before or Retry-After before any further read. If none was returned, offer a later retry without inventing a wait time."
	case "upstream_unavailable", "service_unavailable", "internal_error":
		return "The service could not complete this request. Offer a later retry or contact Pure Tokens support if it persists; do not infer a credential or balance problem."
	case "task_not_found", "task_expired":
		return "Check the original task ID, media kind and receipt. Do not search for other tasks or assume a refund; contact Pure Tokens support if the original task should remain available."
	case "artifact_gone":
		return "The generated image has expired past its 24-hour retention period (or an earlier unarchived artifact is no longer available). Do not call download-link, retry content, or automatically resubmit; ask the user to start a new generation if they still need an image."
	}
	// HTTP status describes this request only; never invent a public API code.
	switch {
	case status == 401:
		return "This endpoint rejected authentication. Check the current connection in the host's settings (or run puretokens-api auth status / auth set in a local terminal if using a unified connection file) without sharing credentials; this does not establish a balance problem."
	case status == 402:
		return "The service returned HTTP 402 (payment or balance required). Visit the Pure Tokens official Wallet & Recharge page at https://console.puretokensx.com/wallet to check your balance and recharge as needed; also check this API key's allowance. No missing amount or successful retry is guaranteed."
	case status == 403:
		return "This endpoint denied the request. Check its permissions (run anonymous models --groups to look up the Switch group, then either add that group in Switch retaining existing groups or add a model-scoped supplementary key locally via puretokens-api auth set --host <host> --name <profile> --models <model-list>) or contact Pure Tokens support; do not assume the credential itself is invalid."
	case status == 404:
		return "The service returned HTTP 404 (endpoint or model not available in this API key's active groups). Run anonymous models --groups to check which Pure Tokens Switch group lists this exact model, then add that group in Switch (retaining existing groups) or add a model-scoped supplementary key in your local terminal via puretokens-api auth set --host <host> --name <profile> --models <model-list> (never paste keys into chat). Do not switch models or resubmit automatically."
	case status == 413:
		return "HTTP 413 indicates an oversized request. Preserve the originals and check the total request size. Only use a user-supplied public HTTPS reference if the model permits it. Do not infer billing or repeat the submission."
	case status == 410:
		return "The generated image has expired past its 24-hour retention period (HTTP 410; or an earlier unarchived artifact is no longer available). Do not call download-link, retry content, or automatically resubmit; ask the user to start a new generation if they still need an image."
	case status == 429:
		return "Honor any returned retry_not_before or Retry-After. Otherwise offer a later retry; do not infer insufficient balance from HTTP 429."
	case status >= 500:
		return "The service could not complete the request. Offer a later retry or contact Pure Tokens support; do not infer a credential or balance problem."
	}
	return ""
}

func mergeSyncFailureAction(apiCode string, status int, networkErr bool, baseAction string) string {
	if action := apiErrorAction(apiCode, status); action != "" {
		return strings.TrimSpace(action + " " + baseAction)
	}
	if networkErr && status == 0 {
		return strings.TrimSpace("Check whether this client session permits outbound HTTPS access to api.puretokensx.com and check local proxy/network connectivity. " + baseAction)
	}
	return baseAction
}

func guideFailure(result receipt) receipt {
	if result.OK {
		return result
	}
	if result.taskFailureConfirmed && result.FailureCategory == "" {
		result.FailureCategory = taskFailureCategory(result.APIErrorCode)
	}
	// Preserve command-specific local diagnoses, especially the balance exception.
	if result.LocalErrorCode == "" {
		if action := apiErrorAction(result.APIErrorCode, result.HTTPStatus); action != "" {
			result.NextAction = action
		}
	}
	if result.Kind == "image" && result.TaskID != "" && result.FailurePhase == "content" && result.HTTPStatus == http.StatusServiceUnavailable && result.LocalErrorCode == "" {
		result.NextAction = "Image retrieval is temporarily unavailable. This does not establish expiry. Do not call download-link."
	}
	var boundary string
	switch {
	case result.SubmissionOutcome == "unknown" && result.SubmissionID != "":
		boundary = "The original task is unconfirmed. Do not repeat the POST automatically or infer billing. On explicit continuation use resume with this record to look up the same submission."
	case result.SubmissionOutcome == "unknown":
		boundary = "Submission may have started. Do not repeat the POST automatically or infer billing; a new paid request requires explicit user agreement."
	case result.TaskID != "" && result.ReconciliationRequired:
		boundary = "Keep this task ID. Stop automatic waiting; on explicit continuation check this same task once. Never submit a replacement or infer a refund."
	case imageLinkFallbackEligible(result):
		boundary = "The image is generated but attachment download failed. Preserve these download diagnostics. Run download-link once for this same task and index, then present only the validated temporary link for the user to click. Do not fetch the link, retry content, mark delivered or generate again. Link failure stops; refresh only on explicit user request."
	case result.TaskID != "" && result.FailurePhase == "content" && (result.APIErrorCode == "artifact_gone" || result.HTTPStatus == http.StatusGone):
		boundary = "Stop automatic retrieval. Do not call download-link, retry content, or submit a replacement automatically; ask the user whether they want to start a new generation."
	case result.TaskID != "" && result.FailurePhase == "content":
		boundary = "Stop automatic retrieval. Keep this task ID and index; another retrieval requires an explicit user request. Repeated failure requires investigation of existing sanitized support, timings_ms and content_transfer, not repeated continuation prompts or diagnostic refetches. Reuse a verified local file when available. Do not submit a replacement or switch models."
	case result.TaskID != "" && terminalFailure(result.Status):
		boundary = "Keep this task ID and its failed state. Do not continue polling a terminal failure or automatically create another task."
	case result.TaskID != "":
		boundary = "Keep this task ID and the original operation/count. Continue only this same task when appropriate; do not submit a replacement."
	case result.Kind != "" && result.SubmissionOutcome == "rejected":
		boundary = "The submission was rejected. Do not automatically repeat it, switch models or create another paid task."
	}
	if boundary != "" && !strings.Contains(result.NextAction, boundary) {
		result.NextAction = strings.TrimSpace(result.NextAction + " " + boundary)
	}
	return result
}
