package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIsLargeMediaUploadDetection(t *testing.T) {
	smallJSON, _ := http.NewRequest(http.MethodPost, "https://api.puretokensx.com/v1/images/generations", bytes.NewReader([]byte(`{"prompt":"circle"}`)))
	if isLargeMediaUpload(smallJSON, "application/json") {
		t.Fatal("small JSON POST should not be classified as large media upload")
	}

	multipartReq, _ := http.NewRequest(http.MethodPost, "https://api.puretokensx.com/v1/images/edits", bytes.NewReader([]byte("x")))
	if !isLargeMediaUpload(multipartReq, "multipart/form-data; boundary=abc") {
		t.Fatal("multipart POST must use large media upload transport")
	}

	largeJSON, _ := http.NewRequest(http.MethodPost, "https://api.puretokensx.com/v1/images/edits", bytes.NewReader(make([]byte, largeUploadThresholdBytes)))
	if !isLargeMediaUpload(largeJSON, "application/json") {
		t.Fatal("large JSON POST (>=256 KiB) must use large media upload transport")
	}

	getReq, _ := http.NewRequest(http.MethodGet, "https://api.puretokensx.com/v1/models", nil)
	if isLargeMediaUpload(getReq, "") {
		t.Fatal("GET request must not be classified as large media upload")
	}
}

func TestNewLargeUploadClientForcesHTTP11AndSplitsTimeouts(t *testing.T) {
	client := newLargeUploadClient(nil)
	if client.Timeout != largeUploadTotalTimeout {
		t.Fatalf("expected total timeout %v, got %v", largeUploadTotalTimeout, client.Timeout)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", client.Transport)
	}
	if transport.ForceAttemptHTTP2 {
		t.Fatal("large upload transport must disable HTTP/2 attempt")
	}
	if transport.TLSNextProto == nil || len(transport.TLSNextProto) != 0 {
		t.Fatal("large upload transport must set empty non-nil TLSNextProto to force HTTP/1.1")
	}
	if transport.ResponseHeaderTimeout != 120*time.Second {
		t.Fatalf("expected 120s ResponseHeaderTimeout, got %v", transport.ResponseHeaderTimeout)
	}
	if transport.WriteBufferSize != uploadBufferBytes {
		t.Fatalf("expected %d write buffer, got %d", uploadBufferBytes, transport.WriteBufferSize)
	}
}

func makeTestPNG(t *testing.T, width, height int, transparent bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	var state uint32 = 0x12345678
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			alpha := uint8(255)
			if transparent && x == 0 && y == 0 {
				alpha = 128
			}
			// Smooth gradient + subtle film grain (realistic photo-like PNG > 1 MiB, JPEG ~5x smaller).
			state = state*1664525 + 1013904223
			grain := int((state >> 24) & 0x0f)
			r := uint8((x*255/width + grain) & 0xff)
			g := uint8((y*255/height + grain) & 0xff)
			b := uint8((((x + y) * 127 / (width + height)) + grain) & 0xff)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: alpha})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestMaybeOptimizeReferenceImage(t *testing.T) {
	largeOpaque := makeTestPNG(t, 2500, 1250, false)
	if len(largeOpaque) <= imageOptimizeMinBytes {
		t.Fatalf("expected test PNG > 1 MiB, got %d bytes", len(largeOpaque))
	}

	out, mime, name := maybeOptimizeReferenceImage(largeOpaque, "image/png", "image", "ref.png")
	if mime != "image/jpeg" || name != "ref.jpg" || len(out) >= len(largeOpaque) {
		t.Fatalf("expected smaller JPEG for large opaque PNG, got mime=%s name=%s len=%d (orig=%d)", mime, name, len(out), len(largeOpaque))
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(out))
	if err != nil || cfg.Width != 2048 || cfg.Height != 1024 {
		t.Fatalf("expected 2048x1024 downscaled JPEG, got %dx%d err=%v", cfg.Width, cfg.Height, err)
	}

	// Masks must never be converted to JPEG.
	maskOut, maskMime, maskName := maybeOptimizeReferenceImage(largeOpaque, "image/png", "mask", "mask.png")
	if maskMime != "image/png" || maskName != "mask.png" || !bytes.Equal(maskOut, largeOpaque) {
		t.Fatal("mask PNG must stay byte-for-byte unchanged")
	}

	// Transparent PNGs must stay PNG.
	largeTransparent := makeTestPNG(t, 1024, 1024, true)
	trOut, trMime, trName := maybeOptimizeReferenceImage(largeTransparent, "image/png", "image", "alpha.png")
	if trMime != "image/png" || trName != "alpha.png" || !bytes.Equal(trOut, largeTransparent) {
		t.Fatal("transparent PNG must stay byte-for-byte unchanged")
	}

	// Small PNGs (<= 1 MiB) stay unchanged.
	small := makeTestPNG(t, 32, 32, false)
	smOut, smMime, smName := maybeOptimizeReferenceImage(small, "image/png", "image", "small.png")
	if smMime != "image/png" || smName != "small.png" || !bytes.Equal(smOut, small) {
		t.Fatal("small PNG must stay byte-for-byte unchanged")
	}

	// Small videos (<= 8 MiB) skip transcoding cleanly.
	if tmp, _, _, sz, ok := maybeOptimizeReferenceVideo("/nonexistent/clip.mp4", 4<<20, "video/mp4", "clip.mp4"); ok || tmp != "" || sz != 4<<20 {
		t.Fatal("video <= 8 MiB should not trigger transcoding optimization")
	}
}

func TestVideoTooLargeUncompressedFailsFast(t *testing.T) {
	if !isVideoAttachmentExt("clip.MOV") || !isVideoAttachmentExt("clip.mkv") || isVideoAttachmentExt("photo.png") {
		t.Fatal("unexpected video extension classification")
	}
	if !isNativeOSVideoExt("clip.mp4") || !isNativeOSVideoExt("clip.MOV") || isNativeOSVideoExt("clip.mkv") {
		t.Fatal("unexpected native OS video extension classification")
	}
	if got := replaceExtWithMP4("movie.mov"); got != "movie.mp4" {
		t.Fatalf("replaceExtWithMP4=%s", got)
	}

	// Sparse > 50 MiB invalid MKV cannot be transcoded and must fail fast before HTTP.
	dir := t.TempDir()
	bigPath := filepath.Join(dir, "huge.mkv")
	f, err := os.Create(bigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(videoMaxUncompressedBytes + 1024); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	_, _, _, err = taskRequestBody(taskRequest{
		Kind:        "video",
		Operation:   "generate",
		Model:       "sora-2",
		Prompt:      "fixture",
		Attachments: []attachment{{Field: "video", Path: bigPath}},
	})
	if !errors.Is(err, errVideoTooLargeUncompressed) {
		t.Fatalf("expected errVideoTooLargeUncompressed, got %v", err)
	}
	rec := videoTooLargeFailure()
	if rec.OK || rec.SubmissionOutcome != "not_submitted" || rec.FailurePhase != "validation" {
		t.Fatalf("unexpected failure receipt: %+v", rec)
	}
	for _, want := range []string{"50 MiB", "winget install Gyan.FFmpeg", "brew install ffmpeg", "HTTPS"} {
		if !strings.Contains(rec.NextAction, want) {
			t.Fatalf("NextAction missing %q: %s", want, rec.NextAction)
		}
	}
}
