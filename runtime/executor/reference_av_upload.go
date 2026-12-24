package main

import (
	"net/http"
	"os"
)

// Match the gateway's canonical MIME types, using only bytes included in the
// attachment digest. Keep AV detection out of masks and image-only operations.
func referenceMIME(prefix []byte, kind, field string) string {
	const unknown = "application/octet-stream"
	if kind == "video" && (field == "reference_videos" || field == "reference_audios") {
		if len(prefix) >= 12 && string(prefix[4:8]) == "ftyp" {
			switch string(prefix[8:12]) {
			case "M4A ":
				return "audio/mp4"
			case "qt  ":
				return "video/quicktime"
			case "isom", "iso2", "iso3", "iso4", "iso5", "iso6", "iso7", "iso8", "iso9", "mp41", "mp42", "avc1", "M4V ", "MSNV", "dash":
				return "video/mp4"
			}
			return unknown
		}
		if validMediaPrefix(prefix, "video/webm") {
			return "video/webm"
		}
		if validMediaPrefix(prefix, "audio/wav") {
			return "audio/wav"
		}
		if validMediaPrefix(prefix, "audio/mpeg") {
			return "audio/mpeg"
		}
		return unknown
	}
	switch detected := http.DetectContentType(prefix); detected {
	case "image/png", "image/jpeg", "image/webp":
		return detected
	}
	return unknown
}

// Local AV inputs are declared as multipart. Only use asset IDs if the
// same profile also allows HTTPS in the corresponding JSON generation field.
func allowsDirectAV(r taskRequest, item preparedDirectAttachment) bool {
	if r.Kind != "video" || r.Operation != "generate" || r.referenceSchema == nil || r.MediaOperation != "reference_"+item.kind || item.field != r.MediaOperation+"s" {
		return false
	}
	generation := r.referenceSchema.Operations["video_generation"]
	input, ok := generation.Inputs[item.field]
	if generation.Request.Method != "POST" || generation.Request.ContentType != "application/json" || generation.Request.Path != endpointFor(r) {
		return false
	}
	if !ok || input.Field != item.field || len(r.Attachments) < input.Min || (input.Max > 0 && len(r.Attachments) > input.Max) {
		return false
	}
	if !contains(input.Transports, "https_url") && !contains(input.Transports, "public_https_url") {
		return false
	}
	limits := r.referenceSchema.Constraints[r.MediaOperation]
	if types := array(limits["mime_types"]); len(types) > 0 && !hasValue(types, item.mimeType) {
		return false
	}
	for _, v := range array(limits["max_bytes"]) {
		if n, ok := number(v); ok && float64(item.byteSize) > n {
			return false
		}
	}
	return item.byteSize <= videoMaxUncompressedBytes
}

// Check every original before issuing the first ticket. ReadAt leaves the
// verified descriptor at offset zero for the digest-checked upload.
func validDirectAV(file openAttachment, path string) bool {
	current, err := os.Lstat(path)
	if err != nil || !sameAttachment(file.info, current) {
		return false
	}
	if _, err := os.Lstat(path + ".incomplete"); !os.IsNotExist(err) {
		return false
	}
	size := file.info.Size()
	switch file.mimeType {
	case "audio/mpeg", "audio/wav":
		data := make([]byte, size)
		if _, err := file.file.ReadAt(data, 0); err != nil {
			return false
		}
		if file.mimeType == "audio/mpeg" {
			return validMP3(data)
		}
		return validWAV(data)
	case "video/mp4", "video/quicktime", "audio/mp4":
		return validISOContainer(file.file, size, false)
	case "video/webm":
		return validWebM(file.file, size)
	}
	return false
}
