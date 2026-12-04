package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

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
	if policy.LocalFileEncoding == "data_url" || (request.MediaOperation == "masked_image_edit" && policy.LocalMaskEncoding == "data_url") {
		return false
	}
	switch endpointFor(request) {
	case "/v1/images/generations", "/v1/images/edits", "/v1/videos", "/v1/videos/edits", "/v1/video/generations":
		return true
	default:
		return false
	}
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

// tryDirectUploadRequestBody attempts to upload all local attachments directly
// to Cloudflare R2 using POST /v1/media/uploads presigned PUT tickets, then
// returns an application/json submission body containing opaque ptp_ref_v1_
// asset IDs. When direct upload is unavailable, unsupported for a MIME type,
// or rejected by the edge/network, it returns ok=false with err=nil so the
// caller seamlessly falls back to multipart/form-data.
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

	for i, att := range request.Attachments {
		partName := filepath.Base(att.Path)
		partMIME := files[i].mimeType
		partSize := files[i].info.Size()
		var memBytes []byte
		filePath := att.Path
		isTemp := false

		if (partMIME == "image/png" || partMIME == "image/jpeg") && partSize > imageOptimizeMinBytes && !strings.EqualFold(att.Field, "mask") {
			var raw bytes.Buffer
			if copyErr := files[i].copyTo(&raw); copyErr != nil {
				return "", "", nil, false, copyErr
			}
			memBytes, partMIME, partName = maybeOptimizeReferenceImage(raw.Bytes(), partMIME, att.Field, partName)
			partSize = int64(len(memBytes))
		} else if request.Kind == "video" && !strings.HasPrefix(partMIME, "image/") && isVideoAttachmentExt(att.Path) && partSize > videoOptimizeMinBytes {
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
		prepared = append(prepared, preparedDirectAttachment{
			field:    normalizeDirectUploadField(att.Field),
			kind:     kind,
			mimeType: partMIME,
			filename: partName,
			byteSize: partSize,
			memBytes: memBytes,
			filePath: filePath,
			isTemp:   isTemp,
		})
	}

	fieldAssets := make(map[string][]string, len(prepared))
	fieldOrder := make([]string, 0, len(prepared))
	for _, item := range prepared {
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
	for _, field := range fieldOrder {
		ids := fieldAssets[field]
		if isPluralDirectUploadField(field) || len(ids) > 1 {
			payload[field] = ids
		} else if len(ids) == 1 {
			payload[field] = ids[0]
		}
	}
	encoded, marshalErr := json.Marshal(payload)
	if marshalErr != nil {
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
	if ticket.ByteSize > 0 && ticket.ByteSize != item.byteSize {
		return directUploadTicket{}, false
	}
	return ticket, true
}

func putDirectUploadBytes(ctx context.Context, svc service, ticket directUploadTicket, item preparedDirectAttachment) bool {
	var bodyReader io.Reader
	var fileToClose *os.File
	if item.memBytes != nil {
		bodyReader = bytes.NewReader(item.memBytes)
	} else {
		f, err := os.Open(item.filePath)
		if err != nil {
			return false
		}
		fileToClose = f
		bodyReader = io.LimitReader(f, item.byteSize)
	}
	if fileToClose != nil {
		defer fileToClose.Close()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, ticket.UploadURL, bodyReader)
	if err != nil {
		return false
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
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}
