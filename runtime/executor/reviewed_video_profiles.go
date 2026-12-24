package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
)

// Source-reviewed compatibility is separate from public availability. Embed
// these profiles so missing/stale installed files cannot bypass their limits.
// Existing-task reads never consult these submission profiles.
//
//go:embed reviewed-video-profiles.json
var reviewedVideoProfileJSON []byte

var reviewedVideoProfiles = sync.OnceValue(func() map[string]modelProfile {
	var document struct {
		Models []modelProfile `json:"models"`
	}
	if json.Unmarshal(reviewedVideoProfileJSON, &document) != nil {
		panic("Invalid reviewed video profiles")
	}
	profiles := make(map[string]modelProfile)
	for _, profile := range document.Models {
		profiles[profile.ID] = profile
	}
	return profiles
})

func reviewedVideoProfile(id string) (modelProfile, bool) {
	profile, exists := reviewedVideoProfiles()[id]
	return profile, exists
}

func reviewedVideoAllowsEmptyPrompt(request taskRequest) bool {
	if request.Kind == "video" && request.Operation == "generate" && request.Model == "grok-imagine-video-1.5" {
		first,_:=request.Parameters["first_frame_image"].(string)
        last,_:=request.Parameters["last_frame_image"].(string)
        return request.MediaOperation=="image_to_video" && first!="" ||
            request.MediaOperation=="last_frame_video" && last!=""
	}
	if request.Kind == "video" && request.Operation == "generate" && request.MediaOperation == "reference_video" &&
		contains([]string{"kling-video-motion-control-v3.0", "kling-video-motion-control-v2.6"}, request.Model) {
		return true
	}
	profile, exists := reviewedVideoProfile(request.Model)
	if !exists || request.Kind != "video" || request.Operation != "generate" ||
		profile.Parameters.Properties["prompt"]["required"] != false {
		return false
	}
	operation, exists := profile.Parameters.Operations[request.MediaOperation]
	return exists && !contains(operation.Required, "prompt")
}

func prepareReviewedVideoOperation(request *taskRequest) error {
	profile, exists := reviewedVideoProfile(request.Model)
	if !exists || request.Kind != "video" {
		return nil
	}
	if strings.TrimSpace(request.Prompt) == "" && !reviewedVideoAllowsEmptyPrompt(*request) {
		return errors.New("This model operation requires the user's prompt.")
	}
	if request.MediaOperation != "" || request.Operation != "generate" {
		return nil
	}
	if _, exists := profile.Parameters.Operations["video_generation"]; !exists {
		return errors.New("This model requires a declared image/reference operation and its inputs; text-only video generation is unsupported.")
	}
	request.MediaOperation = "video_generation"
	return nil
}

var reviewedVideoTypicalDurations = map[string]int{
	"grok-imagine-video":             120,
	"grok-imagine-video-1.5-preview": 240,
	"kling-video-motion-control-v2.6": 240,
	"kling-video-motion-control-v3.0": 240,
	"kling-video-v3":                 240,
	"kling-video-v3-omni":            360,
	"kling-video-v3-turbo":           120,
	"kling-video-v4":                 360,
	"MiniMax-H3":                     240,
	"omni-flash":                     120,
	"seedance-2.0":                   240,
	"seedance-2.0-fast":              120,
	"seedance-2.0-mini":              120,
	"seedance-2.5":                   240,
	"seedance-2.5-flash":             120,
	"Super Vega 1.0-lite":            120,
	"Super Vega 1.0-pro":             360,
	"Super Vega 1.0-pro-fast":        120,
	"Super Vega 1.0-pro-mini":        120,
	"Super Vega 1.5-pro":             360,
	"veo-3.1":                        240,
	"veo-3.1-fast":                   120,
	"veo-3.1-lite":                   120,
	"viduq3-pro":                     240,
	"viduq3-turbo":                   120,
	"viduq4-preview":                 240,
	"wan3.0-video":                   240,
	"wan3.0-video-prime":             360,
}

func videoTypicalDurationSeconds(model, profilesRoot string) int {
	if profilesRoot != "" && validModelID(model) {
		file := filepath.Join(profilesRoot, "puretokens-video", "references", "profiles", model+".json")
		var p modelProfile
		if body, err := readBoundedFile(file, maxResponseBytes); err == nil && json.Unmarshal(body, &p) == nil && p.TypicalDurationSeconds >= 15 && p.TypicalDurationSeconds <= 600 {
			return p.TypicalDurationSeconds
		}
	}
	return reviewedVideoTypicalDurations[model]
}
