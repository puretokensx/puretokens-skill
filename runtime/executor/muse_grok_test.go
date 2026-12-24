package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"testing"
)

func orderedURLs(n int) []any {
	refs := make([]any, n)
	for i := range refs {
		refs[i] = fmt.Sprintf("https://example.com/image/%d.png", i)
	}
	return refs
}

func TestMuseAndGrokEditsPreserveOrderAndLimits(t *testing.T) {
	for _, tc := range []struct {
		id, field    string
		limit, count int
		options      map[string]any
	}{
		{"muse-image-2.0", "images", 10, 4, map[string]any{"aspect_ratio": "3:2", "output_format": "jpeg"}},
		{"grok-imagine-image-2.0", "image", 14, 1, map[string]any{"aspect_ratio": "4:3", "resolution": "4k"}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			svc, transport := catalogProfileService(t, readInstalledProfileFixture(t, "image", tc.id))
			tc.options[tc.field] = orderedURLs(tc.limit)
			req := taskRequest{Kind: "image", Model: tc.id, Operation: "edit", Prompt: "preserve order", Parameters: tc.options, RequestedCount: tc.count}
			if err := prepareProfileRequest(&req, svc); err != nil {
				t.Fatal(err)
			}
			path, typ, body, err := taskRequestBody(req)
			if err != nil || path != "/v1/images/edits" || typ != "application/json" {
				t.Fatal(path, typ, err)
			}
			var payload map[string]any
			if json.NewDecoder(body).Decode(&payload) != nil || payload["model"] != tc.id || payload["async"] != true || req.RequestedCount != tc.count {
				t.Fatal("edit request changed")
			}
			got, _ := json.Marshal(payload[tc.field])
			want, _ := json.Marshal(orderedURLs(tc.limit))
			if !bytes.Equal(got, want) {
				t.Fatal("reference order changed")
			}
			if tc.count == 4 && (payload["n"] != float64(4) || payload["output_format"] != "jpeg") {
				t.Fatal("lost count or output format")
			}
			if tc.count == 1 && payload["resolution"] != "4k" {
				t.Fatal("lost explicit resolution")
			}
			req.Parameters[tc.field] = orderedURLs(tc.limit + 1)
			if prepareProfileRequest(&req, svc) == nil {
				t.Fatal("excess references accepted")
			}
			req.Parameters[tc.field] = orderedURLs(tc.limit)
			req.Parameters["n"] = tc.count + 1
			req.RequestedCount = 0
			if prepareProfileRequest(&req, svc) == nil || transport.calls != 0 {
				t.Fatal("count limit or offline validation failed")
			}
		})
	}
}

func TestMuseAndGrokVideoRoles(t *testing.T) {
	const first, last = "https://example.com/first.png", "https://example.com/last.png"
	const muse, grok = "muse-video-2.0", "grok-imagine-video-1.5"
	for _, tc := range []struct {
		name, id, op, prompt string
		params               map[string]any
		valid                bool
	}{
		{"muse all", muse, "last_frame_video", "go", map[string]any{"first_frame_image": first, "last_frame_image": last, "reference_images": orderedURLs(18), "reference_videos": []any{"https://example.com/a.mp4"}, "reference_audios": []any{"https://example.com/b.wav"}, "mute_voice": false, "seed": 0, "duration": 30, "resolution": "720p", "prompt_policy": "strict"}, true},
		{"muse combined limit", muse, "last_frame_video", "go", map[string]any{"first_frame_image": first, "last_frame_image": last, "reference_images": orderedURLs(19)}, false},
		{"muse missing first", muse, "last_frame_video", "go", map[string]any{"last_frame_image": last}, false},
		{"muse prompt", muse, "image_to_video", "", map[string]any{"first_frame_image": first}, false},
		{"muse max", muse, "", "go", map[string]any{"reference_images": orderedURLs(20), "duration": 4}, true},
		{"muse duration", muse, "", "go", map[string]any{"duration": 31}, false},
		{"muse video count", muse, "video_generation", "go", map[string]any{"reference_videos": orderedURLs(6)}, false},
		{"muse audio count", muse, "video_generation", "go", map[string]any{"reference_audios": orderedURLs(6)}, false},
		{"grok first", grok, "image_to_video", "", map[string]any{"first_frame_image": first, "resolution": "1080p", "duration": 15}, true},
		{"grok last", grok, "last_frame_video", "", map[string]any{"last_frame_image": last, "resolution": "720p", "duration": 1}, true},
		{"grok mixed", grok, "last_frame_video", "", map[string]any{"first_frame_image": first, "last_frame_image": last, "reference_images": orderedURLs(14), "resolution": "720p"}, true},
		{"grok last resolution", grok, "last_frame_video", "go", map[string]any{"last_frame_image": last, "resolution": "1080p"}, false},
		{"grok reference resolution", grok, "image_to_video", "go", map[string]any{"first_frame_image": first, "reference_images": orderedURLs(1), "resolution": "1080p"}, false},
		{"grok reference count", grok, "reference_image_video", "go", map[string]any{"reference_images": orderedURLs(15)}, false},
		{"grok prompt", grok, "reference_image_video", "", map[string]any{"reference_images": orderedURLs(1)}, false},
		{"grok duration", grok, "video_generation", "go", map[string]any{"duration": 16}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			profile := readInstalledProfileFixture(t, "video", tc.id)
			svc, transport := catalogProfileService(t, profile)
			req := taskRequest{Kind: "video", Operation: "generate", Model: tc.id, MediaOperation: tc.op, Prompt: tc.prompt, Parameters: tc.params}
			expected := map[string]any{"model": tc.id, "prompt": tc.prompt}
			for k, v := range tc.params {
				expected[k] = v
			}
			want, _ := json.Marshal(expected)
			err := validateTaskRequest(req)
			if err == nil {
				err = prepareProfileRequest(&req, svc)
			}
			if (err == nil) != tc.valid || transport.calls != 0 {
				t.Fatalf("validation=%v catalog reads=%d", err, transport.calls)
			}
			if !tc.valid {
				return
			}
			path, typ, body, err := taskRequestBody(req)
			if err != nil || path != "/v1/videos" || typ != "application/json" {
				t.Fatal(path, typ, err)
			}
			got, err := io.ReadAll(body)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatal("video parameters, prompt or references changed")
			}
		})
	}
}

func TestFrameDiscoveryAndLiveFallbackAgree(t *testing.T) {
	for _, id := range []string{"grok-imagine-video-1.5", "muse-video-2.0"} {
		profile := readInstalledProfileFixture(t, "video", id)
		op := profile.Parameters.Operations["last_frame_video"]
		delete(op.Inputs, "reference_images")
		profile.Parameters.Constraints = nil
		svc, transport := catalogProfileService(t, profile)
		svc.profilesRoot = t.TempDir()
		var catalog map[string]any
		if json.Unmarshal(transport.body, &catalog) != nil {
			t.Fatal("invalid catalog")
		}
		entry := jsonObject(jsonArray(catalog["data"])[0])
		for _, valid := range []bool{true, false} {
			params := map[string]any{"first_frame_image": "https://example.com/a.png", "last_frame_image": "https://example.com/b.png", "reference_images": orderedURLs(1), "resolution": "720p"}
			if !valid {
				if id == "muse-video-2.0" {
					params["reference_images"] = orderedURLs(19)
				} else {
					params["resolution"] = "1080p"
				}
			}
			query := modelQuery{Kind: "video", Operation: "last_frame_video", Parameters: params}
			req := taskRequest{Kind: "video", Operation: "generate", Model: id, MediaOperation: query.Operation, Parameters: params, Prompt: "fixture"}
			matched, err := modelQueryMatches(query, entry), prepareProfileRequest(&req, svc)
			if matched != valid || (err == nil) != valid {
				t.Fatal("live constraints diverged", id, valid, matched, err)
			}
		}
		if transport.calls != 2 {
			t.Fatal("unexpected discovery count")
		}
	}
}
