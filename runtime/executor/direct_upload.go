package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

var errLocalMask = errors.New("Use one valid local PNG mask up to 14 MiB. No task was submitted.")

const directUploadTicketPath = "/v1/media/uploads"

type directUploadTicketRequest struct {
	Kind     string `json:"kind"`
	MimeType string `json:"mime_type"`
	ByteSize int64  `json:"byte_size"`
	Filename string `json:"filename,omitempty"`
}

type directUploadTicket struct {
	AssetID         string            `json:"asset_id"`
	Kind            string            `json:"kind"`
	MimeType        string            `json:"mime_type"`
	ByteSize        int64             `json:"byte_size"`
	UploadURL       string            `json:"upload_url"`
	UploadMethod    string            `json:"upload_method"`
	UploadHeaders   map[string]string `json:"upload_headers"`
	UploadExpiresAt string            `json:"upload_expires_at"`
	AssetExpiresAt  string            `json:"asset_expires_at"`
}

type preparedDirectAttachment struct {
	field    string
	kind     string
	mimeType string
	filename string
	byteSize int64
	memBytes []byte
	filePath string
	isTemp   bool
}

func directUploadKindForMIME(mimeType string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0])) {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return "image", true
	case "video/mp4", "video/webm", "video/quicktime":
		return "video", true
	case "audio/mpeg", "audio/wav", "audio/mp4":
		return "audio", true
	default:
		return "", false
	}
}

func directUploadEligible(svc service, request taskRequest) bool {
	if !svc.enableDirectUpload || len(request.Attachments) == 0 {
		return false
	}
	if request.Kind != "image" && request.Kind != "video" {
		return false
	}
	policy := reviewedMediaPolicies()[request.Model]
	if policy.LocalFileEncoding == "data_url" {
		return policy.PreferDirectImageUpload && typedDirectUploadEligible(request)
	}
	// Only reviewed edits can mix uploaded originals with an inline mask.
	masks, originals := 0, 0
	for _, att := range request.Attachments {
		switch normalizeDirectUploadField(att.Field) {
		case "mask":
			masks++
		case "image":
			originals++
		}
	}
	if masks > 0 {
		op, err := requestedMediaOperation(request)
		return err == nil && request.Kind == "image" && request.Operation == "edit" &&
			op == "image_edit" && endpointFor(request) == "/v1/images/edits" &&
			policy.LocalMaskEncoding == "data_url" && masks == 1 && originals > 0 &&
			originals+1 == len(request.Attachments) && request.Parameters["mask"] == nil &&
			request.Parameters["image"] == nil && request.Parameters["images"] == nil && request.Parameters["image_urls"] == nil
	}
	if request.MediaOperation == "masked_image_edit" {
		return false
	}
	switch endpointFor(request) {
	case "/v1/images/generations", "/v1/images/edits", "/v1/videos", "/v1/videos/edits", "/v1/video/generations":
		return true
	default:
		return false
	}
}

// Profile validation has already checked which operations and reference counts
// the exact model accepts. Restrict direct uploads to the reviewed JSON roles.
func typedDirectUploadEligible(r taskRequest) bool {
	op, err := requestedMediaOperation(r)
	if err != nil {
		return false
	}
	var roles []string
	switch {
	case r.Kind == "image" && r.Operation == "edit" && endpointFor(r) == "/v1/images/edits" && op == "image_edit":
		roles = []string{"images"}
	case r.Kind == "video" && r.Operation == "generate" && endpointFor(r) == "/v1/videos":
		switch op {
		case "image_to_video":
			roles = []string{"first_frame_image"}
		case "first_last_frame_video":
			roles = []string{"first_frame_image", "last_frame_image"}
		case "reference_image_video":
			roles = []string{"reference_images"}
		default:
			return false
		}
	default:
		return false
	}
	for _, att := range r.Attachments {
		if !contains(roles, att.Field) || r.Parameters[att.Field] != nil {
			return false
		}
	}
	return true
}

func validDirectUploadURL(rawURL string, apiBaseURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" {
		return false
	}
	if strings.EqualFold(parsed.Scheme, "https") {
		return true
	}
	// Permit http:// upload URLs only when the test harness itself uses an http:// baseURL.
	if strings.EqualFold(parsed.Scheme, "http") && strings.HasPrefix(strings.ToLower(strings.TrimSpace(apiBaseURL)), "http://") {
		return true
	}
	return false
}

func normalizeDirectUploadField(field string) string {
	trimmed := strings.TrimSpace(field)
	if strings.HasSuffix(trimmed, "[]") {
		return strings.TrimSuffix(trimmed, "[]")
	}
	return trimmed
}

func isPluralDirectUploadField(field string) bool {
	switch field {
	case "images", "image_urls", "reference_images", "reference_videos", "reference_audios":
		return true
	default:
		return false
	}
}

// Upload tickets may already have been issued. No task POST has started.
func attachmentPreparationFailure(r taskRequest, err error) receipt {
	message := "The current attachment could not be prepared. No task was submitted."
	if errors.Is(err, errLocalMask) {
		message = errLocalMask.Error()
	}
	result := mergeFailure(taskReceipt(r, "", ""), validationFailure(message))
	result.SubmissionOutcome = "not_submitted"
	return result
}

// tryDirectUploadRequestBody attempts to upload eligible originals directly
// to Cloudflare R2 using POST /v1/media/uploads presigned PUT tickets, then
// returns an application/json submission body containing opaque ptp_ref_v1_
// asset IDs. When direct upload is unavailable, unsupported for a MIME type,
// or rejected by the edge/network, it returns ok=false with err=nil so the
// caller can use the original model encoding before the single task POST.
func tryDirectUploadRequestBody(ctx context.Context, svc service, request taskRequest) (path, contentType string, body io.Reader, ok bool, err error) {
	if !directUploadEligible(svc, request) {
		return "", "", nil, false, nil
	}
	files, openErr := openAttachments(request)
	if openErr != nil {
		return "", "", nil, false, openErr
	}
	prepared := make([]preparedDirectAttachment, 0, len(request.Attachments))
	cleanup := func() {
		for _, item := range prepared {
			if item.isTemp && item.filePath != "" {
				_ = os.Remove(item.filePath)
			}
		}
		closeAttachments(files)
	}
	defer cleanup()

	typedImages := reviewedMediaPolicies()[request.Model].PreferDirectImageUpload
	encodedSize := 0
	var inlineMask string
	for i, att := range request.Attachments {
		partName := filepath.Base(att.Path)
		partMIME := files[i].mimeType
		partSize := files[i].info.Size()
		var memBytes []byte
		filePath := att.Path
		isTemp := false

		if normalizeDirectUploadField(att.Field) == "mask" {
			if partMIME == "image/jpeg" || partMIME == "image/webp" || (partMIME == "image/png" && partSize > 14<<20) {
				// Preserve the original multipart contract outside the JSON profile.
				return "", "", nil, false, nil
			}
			raw, valid := typedRasterSnapshot(files[i], att.Path, 0)
			if !valid || partMIME != "image/png" {
				return "", "", nil, false, errLocalMask
			}
			inlineMask = "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
			continue
		}
		if typedImages {
			var valid bool
			memBytes, valid = typedRasterSnapshot(files[i], att.Path, encodedSize)
			if !valid {
				return "", "", nil, false, errors.New("invalid local image reference")
			}
			encodedSize += len("data:;base64,") + len(partMIME) + base64.StdEncoding.EncodedLen(len(memBytes))
		} else if strings.HasPrefix(partMIME, "image/") {
			var raw bytes.Buffer
			if copyErr := files[i].copyTo(&raw); copyErr != nil {
				return "", "", nil, false, copyErr
			}
			memBytes = raw.Bytes()
			partSize = int64(len(memBytes))
		} else if request.Kind == "video" && att.Field == "reference_videos" && partSize > videoOptimizeMinBytes {
			if tmpPath, vidMIME, vidName, newSize, transcoded := maybeOptimizeReferenceVideo(att.Path, partSize, partMIME, partName); transcoded {
				filePath = tmpPath
				partMIME = vidMIME
				partName = vidName
				partSize = newSize
				isTemp = true
			}
		}

		kind, supported := directUploadKindForMIME(partMIME)
		if !supported || partSize < 1 {
			return "", "", nil, false, nil
		}
		item := preparedDirectAttachment{
			field:    normalizeDirectUploadField(att.Field),
			kind:     kind,
			mimeType: partMIME,
			filename: partName,
			byteSize: partSize,
			memBytes: memBytes,
			filePath: filePath,
			isTemp:   isTemp,
		}
		prepared = append(prepared, item)
		if kind != "image" && request.Kind == "image" {
			return "", "", nil, false, nil
		}
		if kind != "image" {
			if !allowsDirectAV(request, item) {
				return "", "", nil, false, nil
			}
			if !item.isTemp && !validDirectAV(files[i], att.Path) {
				return "", "", nil, false, errors.New("invalid local media reference")
			}
		}
	}

	payload := map[string]any{"model": request.Model, "prompt": request.Prompt}
	for key, value := range request.Parameters {
		if key == "model" || key == "prompt" || key == "async" {
			return "", "", nil, false, nil
		}
		payload[key] = value
	}
	if request.Kind == "image" {
		payload["async"] = true
	}
	if inlineMask != "" {
		payload["mask"] = inlineMask
	}
	if typedImages {
		// Empty slots include all JSON delimiters. Base64 and MIME prefixes
		// need no JSON escaping, so we can check the full size without encoding.
		for _, item := range prepared {
			if !addTypedReference(payload, item.field, "") {
				return "", "", nil, false, errors.New("duplicate local image role")
			}
		}
		envelope, err := json.Marshal(payload)
		if err != nil || encodedSize+len(envelope) > 20<<20 {
			return "", "", nil, false, errors.New("invalid local image request size")
		}
	}

	fieldAssets := make(map[string][]string, len(prepared))
	fieldOrder := make([]string, 0, len(prepared))
	for i, item := range prepared {
		if item.kind != "image" && !item.isTemp {
			// Hold only the current AV file in memory. Read from the pinned
			// descriptor and recheck its digest before sending any bytes.
			var snapshot bytes.Buffer
			snapshot.Grow(int(item.byteSize))
			if err := files[i].copyTo(&snapshot); err != nil {
				return "", "", nil, false, err
			}
			item.memBytes = snapshot.Bytes()
		}
		ticket, ticketOK := requestDirectUploadTicket(ctx, svc, item)
		if !ticketOK {
			return "", "", nil, false, nil
		}
		if !putDirectUploadBytes(ctx, svc, ticket, item) {
			return "", "", nil, false, nil
		}
		if _, exists := fieldAssets[item.field]; !exists {
			fieldOrder = append(fieldOrder, item.field)
		}
		fieldAssets[item.field] = append(fieldAssets[item.field], ticket.AssetID)
	}

	for _, field := range fieldOrder {
		ids := fieldAssets[field]
		if isPluralDirectUploadField(field) || len(ids) > 1 {
			payload[field] = ids
		} else if len(ids) == 1 {
			payload[field] = ids[0]
		}
	}
	encoded, marshalErr := json.Marshal(payload)
	if marshalErr != nil || (inlineMask != "" && len(encoded) > 20<<20) {
		return "", "", nil, false, nil
	}
	return endpointFor(request), "application/json", bytes.NewReader(encoded), true, nil
}

func requestDirectUploadTicket(ctx context.Context, svc service, item preparedDirectAttachment) (directUploadTicket, bool) {
	reqBody, err := json.Marshal(directUploadTicketRequest{
		Kind:     item.kind,
		MimeType: item.mimeType,
		ByteSize: item.byteSize,
		Filename: item.filename,
	})
	if err != nil {
		return directUploadTicket{}, false
	}
	raw, status, _, _, _, err := svc.request(ctx, http.MethodPost, directUploadTicketPath, bytes.NewReader(reqBody), "application/json")
	if err != nil || status != http.StatusOK {
		return directUploadTicket{}, false
	}
	var ticket directUploadTicket
	if err := json.Unmarshal(raw, &ticket); err != nil {
		return directUploadTicket{}, false
	}
	if !strings.HasPrefix(strings.TrimSpace(ticket.AssetID), "ptp_ref_v1_") {
		return directUploadTicket{}, false
	}
	if ticket.UploadMethod != "" && !strings.EqualFold(strings.TrimSpace(ticket.UploadMethod), http.MethodPut) {
		return directUploadTicket{}, false
	}
	if !validDirectUploadURL(ticket.UploadURL, svc.baseURL) {
		return directUploadTicket{}, false
	}
	if (ticket.Kind != "" && ticket.Kind != item.kind) || (ticket.MimeType != "" && ticket.MimeType != item.mimeType) {
		return directUploadTicket{}, false
	}
	if ticket.ByteSize > 0 && ticket.ByteSize != item.byteSize {
		return directUploadTicket{}, false
	}
	return ticket, true
}

func putDirectUploadBytes(ctx context.Context, svc service, ticket directUploadTicket, item preparedDirectAttachment) bool {
	// Reopen only this attachment after a transport interruption. Reuse the
	// signed conditional PUT, never retry a generation or overwrite an object.
	ok, interrupted := putDirectUploadOnce(ctx, svc, ticket, item)
	if interrupted && ctx.Err() == nil && ticket.UploadHeaders["If-None-Match"] == "*" {
		ok, _ = putDirectUploadOnce(ctx, svc, ticket, item)
	}
	return ok
}

func putDirectUploadOnce(ctx context.Context, svc service, ticket directUploadTicket, item preparedDirectAttachment) (bool, bool) {
	var bodyReader io.Reader
	var fileToClose *os.File
	if item.memBytes != nil {
		bodyReader = bytes.NewReader(item.memBytes)
	} else {
		f, err := os.Open(item.filePath)
		if err != nil {
			return false, false
		}
		fileToClose = f
		bodyReader = io.LimitReader(f, item.byteSize)
	}
	if fileToClose != nil {
		defer fileToClose.Close()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, ticket.UploadURL, bodyReader)
	if err != nil {
		return false, false
	}
	req.ContentLength = item.byteSize
	hasContentType := false
	for k, v := range ticket.UploadHeaders {
		if strings.EqualFold(k, "Authorization") {
			continue
		}
		if strings.EqualFold(k, "Content-Type") {
			hasContentType = true
		}
		req.Header.Set(k, v)
	}
	if !hasContentType {
		req.Header.Set("Content-Type", item.mimeType)
	}
	req.Header.Del("Authorization")

	client := newLargeUploadClient(svc.client)
	resp, err := client.Do(req)
	if err != nil {
		return false, resp == nil && isInterruptedTransfer(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode >= 200 && resp.StatusCode < 300, false
}
