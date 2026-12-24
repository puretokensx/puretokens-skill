package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

const imageSubmissionPath = "/v1/images/submissions/"

func newSubmissionID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func (r taskRecord) canLookupSubmission(command string) bool {
	return (command == "status" || command == "resume" || command == "wait") &&
		r.Kind == "image" && r.TaskID == "" && r.SubmissionOutcome == "unknown" &&
		canonicalRequestID.MatchString(r.SubmissionID) && r.Model != ""
}

func isInterruptedTransfer(err error) bool {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return false
	}
	switch transportErrorCode(err) {
	case "api_request_timeout", "api_connection_failed":
		return true
	}
	return false
}

// A miss may race the original commit. Only a positive, matching receipt
// authorizes continuation. Never send a second generation POST.
func (svc service) lookupImageSubmission(id, model string) string {
	if !canonicalRequestID.MatchString(id) || model == "" {
		return ""
	}
	parent := svc.parentCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	data, status, _, _, _, err := svc.request(ctx, http.MethodGet, imageSubmissionPath+id, nil, "")
	if err != nil || status != http.StatusOK {
		return ""
	}
	var response struct {
		ID           string `json:"id"`
		SubmissionID string `json:"submission_id"`
		Object       string `json:"object"`
		Model        string `json:"model"`
		Outcome      string `json:"submission_outcome"`
		JobStatus    string `json:"job_status"`
	}
	if json.Unmarshal(data, &response) != nil || response.SubmissionID != id || response.Object != "image" ||
		response.Outcome != "accepted" || response.Model != model || !validTaskID(response.ID) {
		return ""
	}
	switch response.JobStatus {
	case "queued", "submitting", "confirming", "submitted", "succeeded", "failed", "cancelled":
		return response.ID
	}
	return ""
}
