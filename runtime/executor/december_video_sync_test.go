package main

import (
	"encoding/json"
	"io"
	"testing"
)

func TestDecemberVideoCatalog(t *testing.T) {
	const first, last = "https://example.com/first.png", "https://example.com/last.png"
	for _, tc := range []struct {
		id, resolution, invalidResolution string
		maxSeconds                        int
	}{
		{"seedance-2.6", "4k", "480p", 30},
		{"seedance-2.6-flash", "1080p", "4k", 30},
		{"kling-4.5-preview", "1080p", "720p", 45},
	} {
		t.Run(tc.id, func(t *testing.T) {
			profile := readInstalledProfileFixture(t, "video", tc.id)
			svc, transport := catalogProfileService(t, profile)
			request := func(params map[string]any) taskRequest {
				return taskRequest{Kind: "video", Operation: "generate", Model: tc.id, Prompt: "fixture", MediaOperation: "video_generation", Parameters: params}
			}
			for _, params := range []map[string]any{
				{}, {"first_frame_image": first},
				{"first_frame_image": first, "last_frame_image": last, "generate_audio": false,
					"duration": tc.maxSeconds, "resolution": tc.resolution, "aspect_ratio": "16:9"},
			} {
				r := request(params)
				if err := prepareProfileRequest(&r, svc); err != nil {
					t.Fatal(err)
				}
				route, contentType, body, err := taskRequestBody(r)
				if err != nil || route != "/v1/videos" || contentType != "application/json" {
					t.Fatalf("wrong video route: %v", err)
				}
				data, err := io.ReadAll(body)
				var payload map[string]any
				if err != nil || json.Unmarshal(data, &payload) != nil || payload["model"] != tc.id || payload["prompt"] != "fixture" {
					t.Fatal("incorrect video payload")
				}
				if len(params) > 1 && (payload["generate_audio"] != false || payload["first_frame_image"] != first || payload["last_frame_image"] != last || payload["resolution"] != tc.resolution || payload["duration"] != float64(tc.maxSeconds)) {
					t.Fatal("frame role or control changed")
				}
			}
			for _, params := range []map[string]any{
				{"duration": 3}, {"duration": tc.maxSeconds + 1}, {"duration": 5.5}, {"resolution": tc.invalidResolution},
				{"aspect_ratio": "auto"}, {"generate_audio": "false"}, {"last_frame_image": last},
				{"first_frame_image": first, "last_frame_image": first},
				{"first_frame_image": first, "reference_images": []any{last}},
			} {
				r := request(params)
				if prepareProfileRequest(&r, svc) == nil {
					t.Fatalf("accepted invalid controls %v", params)
				}
			}
			r := request(nil)
			r.MediaOperation = "last_frame_video"
			r.Attachments = []attachment{{Field: "last_frame_image", Path: "/fixture.png"}}
			if prepareProfileRequest(&r, svc) == nil {
				t.Fatal("accepted standalone local end frame")
			}
			mixed := map[string]any{}
			for field, limit := range map[string]int{"reference_images": 30, "reference_videos": 10, "reference_audios": 10} {
				refs := make([]any, limit)
				for i := range refs {
					refs[i] = "https://example.com/reference"
				}
				mixed[field] = refs
				r := request(map[string]any{field: append(refs, first)})
				if prepareProfileRequest(&r, svc) == nil {
					t.Fatalf("exceeded %s limit", field)
				}
			}
			r = request(mixed)
			if err := prepareProfileRequest(&r, svc); (err == nil) != (tc.id != "kling-4.5-preview") {
				t.Fatalf("mixed inputs: %v", err)
			}
			if transport.calls != 0 {
				t.Fatalf("installed contract triggered %d catalog lookups", transport.calls)
			}
			delete(profile.Parameters.Constraints, "frame_exclusivity")
			svc, transport = catalogProfileService(t, profile)
			svc.profilesRoot = ""
			r = request(map[string]any{"last_frame_image": last})
			if prepareProfileRequest(&r, svc) == nil || transport.calls != 1 {
				t.Fatal("live fallback lost the frame requirement")
			}
		})
	}
}
