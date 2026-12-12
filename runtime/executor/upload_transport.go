package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	largeUploadThresholdBytes = 256 << 10 // 256 KiB
	largeUploadTotalTimeout   = 5 * time.Minute
	uploadDialTimeout         = 15 * time.Second
	uploadTLSHandshakeTimeout = 15 * time.Second
	uploadRespHeaderTimeout   = 120 * time.Second
	uploadBufferBytes         = 64 << 10
	imageOptimizeMinBytes     = 1 << 20 // 1 MiB
	imageOptimizeMaxEdge      = 2048
	imageOptimizeJPEGQuality  = 88
	videoOptimizeMinBytes     = 8 << 20  // 8 MiB
	videoMaxUncompressedBytes = 50 << 20 // 50 MiB fail-fast safety ceiling
	videoOptimizeTimeout      = 60 * time.Second
)

var errVideoTooLargeUncompressed = errors.New("reference video exceeds direct-upload safety limit")

type attachmentValidationError struct {
	message    string
	nextAction string
}

func (e *attachmentValidationError) Error() string {
	return e.message
}

func isLargeMediaUpload(req *http.Request, contentType string) bool {
	if req == nil || req.Method != http.MethodPost {
		return false
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "multipart/") {
		return true
	}
	return req.ContentLength >= largeUploadThresholdBytes
}

// newLargeUploadClient returns an HTTP client tuned for multi-megabyte media
// uploads (reference images, masks, videos, audio). It forces HTTP/1.1 with a
// 64 KiB write buffer to avoid HTTP/2 single-stream flow-control stalls on
// high-latency/proxied uplinks, and separates upload duration from the 90s
// post-upload ResponseHeaderTimeout.
func newLargeUploadClient(base *http.Client) *http.Client {
	if base != nil && base.Transport != nil {
		// Preserve custom test transports while extending the overall timeout.
		cloned := *base
		cloned.CheckRedirect = rejectRedirect
		if cloned.Timeout > 0 && cloned.Timeout < largeUploadTotalTimeout {
			cloned.Timeout = largeUploadTotalTimeout
		}
		return &cloned
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   uploadDialTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     false,
		TLSNextProto:          make(map[string]func(string, *tls.Conn) http.RoundTripper),
		MaxIdleConns:          4,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   uploadTLSHandshakeTimeout,
		ResponseHeaderTimeout: uploadRespHeaderTimeout,
		ExpectContinueTimeout: 2 * time.Second,
		WriteBufferSize:       uploadBufferBytes,
		ReadBufferSize:        uploadBufferBytes,
	}
	return &http.Client{
		Transport:     transport,
		Timeout:       largeUploadTotalTimeout,
		CheckRedirect: rejectRedirect,
	}
}

func isOpaqueImage(img image.Image) bool {
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a != 0xffff {
				return false
			}
		}
	}
	return true
}

// scaleDownBilinear resizes img proportionally so its longest edge equals maxEdge.
func scaleDownBilinear(src image.Image, maxEdge int) image.Image {
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= maxEdge && srcH <= maxEdge {
		return src
	}
	var dstW, dstH int
	if srcW >= srcH {
		dstW = maxEdge
		dstH = max(1, (srcH*maxEdge+srcW/2)/srcW)
	} else {
		dstH = maxEdge
		dstW = max(1, (srcW*maxEdge+srcH/2)/srcH)
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	xRatio := float64(srcW-1) / float64(max(1, dstW-1))
	yRatio := float64(srcH-1) / float64(max(1, dstH-1))
	for dy := 0; dy < dstH; dy++ {
		sy := float64(dy) * yRatio
		y0 := int(sy)
		y1 := min(y0+1, srcH-1)
		wy := sy - float64(y0)
		for dx := 0; dx < dstW; dx++ {
			sx := float64(dx) * xRatio
			x0 := int(sx)
			x1 := min(x0+1, srcW-1)
			wx := sx - float64(x0)

			r00, g00, b00, _ := src.At(b.Min.X+x0, b.Min.Y+y0).RGBA()
			r10, g10, b10, _ := src.At(b.Min.X+x1, b.Min.Y+y0).RGBA()
			r01, g01, b01, _ := src.At(b.Min.X+x0, b.Min.Y+y1).RGBA()
			r11, g11, b11, _ := src.At(b.Min.X+x1, b.Min.Y+y1).RGBA()

			lerp := func(c00, c10, c01, c11 uint32) uint8 {
				top := float64(c00)*(1-wx) + float64(c10)*wx
				bot := float64(c01)*(1-wx) + float64(c11)*wx
				val := (top*(1-wy) + bot*wy) / 257.0
				if val < 0 {
					return 0
				}
				if val > 255 {
					return 255
				}
				return uint8(val + 0.5)
			}
			dst.SetRGBA(dx, dy, color.RGBA{
				R: lerp(r00, r10, r01, r11),
				G: lerp(g00, g10, g01, g11),
				B: lerp(b00, b10, b01, b11),
				A: 255,
			})
		}
	}
	return dst
}

// maybeOptimizeReferenceImage compresses large (> 1 MiB) opaque non-mask PNG
// and oversized (> 2048px) JPEG reference images into high-quality JPEG (q=88)
// purely in memory before upload, cutting multi-megabyte uploads and R2 storage
// by ~5-10x without modifying the user's file on disk. Masks, transparent PNGs,
// and images <= 1 MiB are always transmitted byte-for-byte unchanged.
func maybeOptimizeReferenceImage(raw []byte, mimeType, field, filename string) ([]byte, string, string) {
	if len(raw) <= imageOptimizeMinBytes || strings.EqualFold(strings.TrimSpace(field), "mask") {
		return raw, mimeType, filename
	}
	var img image.Image
	var err error
	switch mimeType {
	case "image/png":
		img, err = png.Decode(bytes.NewReader(raw))
		if err != nil || !isOpaqueImage(img) {
			return raw, mimeType, filename
		}
	case "image/jpeg":
		img, err = jpeg.Decode(bytes.NewReader(raw))
		if err != nil {
			return raw, mimeType, filename
		}
		b := img.Bounds()
		if b.Dx() <= imageOptimizeMaxEdge && b.Dy() <= imageOptimizeMaxEdge {
			// Already <= 2048px JPEG; only re-encode if still very large (> 2 MiB).
			if len(raw) <= 2<<20 {
				return raw, mimeType, filename
			}
		}
	default:
		return raw, mimeType, filename
	}
	resized := scaleDownBilinear(img, imageOptimizeMaxEdge)
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, resized, &jpeg.Options{Quality: imageOptimizeJPEGQuality}); err != nil {
		return raw, mimeType, filename
	}
	if encoded.Len() == 0 || encoded.Len() >= len(raw) {
		return raw, mimeType, filename
	}
	outName := filename
	if ext := filepath.Ext(filename); strings.EqualFold(ext, ".png") || strings.EqualFold(ext, ".jpeg") {
		outName = strings.TrimSuffix(filename, ext) + ".jpg"
	}
	return encoded.Bytes(), "image/jpeg", outName
}

func isVideoAttachmentExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mov", ".webm", ".mkv", ".m4v":
		return true
	default:
		return false
	}
}

func isNativeOSVideoExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mov", ".m4v":
		return true
	default:
		return false
	}
}

func runVideoTranscoder(srcSize int64, fn func(ctx context.Context, tmpName string) error) (string, int64, bool) {
	tmp, err := os.CreateTemp("", "puretokens-vid-*.mp4")
	if err != nil {
		return "", 0, false
	}
	tmpName := tmp.Name()
	_ = tmp.Close()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), videoOptimizeTimeout)
	defer cancel()
	if err := fn(ctx, tmpName); err != nil {
		return "", 0, false
	}
	info, err := os.Stat(tmpName)
	if err != nil || info.Size() <= 0 || info.Size() >= srcSize {
		return "", 0, false
	}
	cleanup = false
	return tmpName, info.Size(), true
}

func transcodeVideoWithFFmpeg(srcPath string, srcSize int64) (string, int64, bool) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", 0, false
	}
	return runVideoTranscoder(srcSize, func(ctx context.Context, tmpName string) error {
		cmd := exec.CommandContext(ctx, ffmpegPath,
			"-y", "-v", "error",
			"-i", srcPath,
			"-vf", "scale='min(1920,iw)':'min(1920,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2",
			"-c:v", "libx264", "-preset", "fast", "-crf", "26", "-pix_fmt", "yuv420p",
			"-movflags", "+faststart",
			"-c:a", "aac", "-b:a", "128k",
			tmpName,
		)
		return cmd.Run()
	})
}

func transcodeVideoWithMacOSAVConvert(srcPath string, srcSize int64) (string, int64, bool) {
	if runtime.GOOS != "darwin" || !isNativeOSVideoExt(srcPath) {
		return "", 0, false
	}
	avconvertPath, err := exec.LookPath("avconvert")
	if err != nil {
		return "", 0, false
	}
	return runVideoTranscoder(srcSize, func(ctx context.Context, tmpName string) error {
		cmd := exec.CommandContext(ctx, avconvertPath,
			"--preset", "Preset1920x1080",
			"--source", srcPath,
			"--output", tmpName,
			"--replace",
		)
		return cmd.Run()
	})
}

const windowsMediaTranscoderScript = `
$ErrorActionPreference = 'Stop'
$src = $env:PT_VID_SRC
$dst = $env:PT_VID_DST
if ([string]::IsNullOrWhiteSpace($src) -or [string]::IsNullOrWhiteSpace($dst)) { exit 2 }
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
  $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`1" + `'
})[0]
$asTaskAction = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
  $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncAction'
})[0]
function AwaitOp($op, $resultType) {
  $t = $asTaskGeneric.MakeGenericMethod($resultType).Invoke($null, @($op))
  $t.Wait() | Out-Null
  return $t.Result
}
function AwaitAction($act) {
  $t = $asTaskAction.Invoke($null, @($act))
  $t.Wait() | Out-Null
}
[void][Windows.Storage.StorageFile, Windows.Storage, ContentType=WindowsRuntime]
[void][Windows.Media.MediaProperties.MediaEncodingProfile, Windows.Media, ContentType=WindowsRuntime]
[void][Windows.Media.MediaProperties.VideoEncodingQuality, Windows.Media, ContentType=WindowsRuntime]
[void][Windows.Media.Transcoding.MediaTranscoder, Windows.Media, ContentType=WindowsRuntime]
$srcFile = AwaitOp ([Windows.Storage.StorageFile]::GetFileFromPathAsync($src)) ([Windows.Storage.StorageFile])
$dstDir = [System.IO.Path]::GetDirectoryName($dst)
$dstName = [System.IO.Path]::GetFileName($dst)
$dstFolder = AwaitOp ([Windows.Storage.StorageFolder]::GetFolderFromPathAsync($dstDir)) ([Windows.Storage.StorageFolder])
$dstFile = AwaitOp ($dstFolder.CreateFileAsync($dstName, [Windows.Storage.CreationCollisionOption]::ReplaceExisting)) ([Windows.Storage.StorageFile])
$profile = [Windows.Media.MediaProperties.MediaEncodingProfile]::CreateMp4([Windows.Media.MediaProperties.VideoEncodingQuality]::HD1080p)
$profile.Video.Bitrate = 4000000
$profile.Audio.Bitrate = 128000
$transcoder = New-Object Windows.Media.Transcoding.MediaTranscoder
$prep = AwaitOp ($transcoder.PrepareFileTranscodeAsync($srcFile, $dstFile, $profile)) ([Windows.Media.Transcoding.PrepareTranscodeResult])
if (-not $prep.CanTranscode) { exit 3 }
AwaitAction ($prep.TranscodeAsync())
`

func transcodeVideoWithWindowsMediaFoundation(srcPath string, srcSize int64) (string, int64, bool) {
	if runtime.GOOS != "windows" || !isNativeOSVideoExt(srcPath) {
		return "", 0, false
	}
	psPath, err := exec.LookPath("powershell.exe")
	if err != nil {
		return "", 0, false
	}
	return runVideoTranscoder(srcSize, func(ctx context.Context, tmpName string) error {
		cmd := exec.CommandContext(ctx, psPath,
			"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
			"-Command", windowsMediaTranscoderScript,
		)
		cmd.Env = append(os.Environ(), "PT_VID_SRC="+srcPath, "PT_VID_DST="+tmpName)
		return cmd.Run()
	})
}

// maybeOptimizeReferenceVideo opportunistically transcodes large (> 8 MiB)
// reference videos to a compact H.264/AAC MP4 (<= 1920px) in a private
// temporary file using a 3-tier strategy:
//  1. ffmpeg (cross-platform, all containers)
//  2. OS-native hardware transcoder: macOS avconvert / Windows MediaTranscoder (.mp4/.mov/.m4v)
//  3. Silent fallback to original bytes when unavailable or output is not smaller.
func maybeOptimizeReferenceVideo(srcPath string, srcSize int64, mimeType, filename string) (tempPath, outMIME, outName string, outSize int64, ok bool) {
	if srcSize <= videoOptimizeMinBytes || strings.HasPrefix(mimeType, "image/") || !isVideoAttachmentExt(srcPath) {
		return "", mimeType, filename, srcSize, false
	}
	if tmpName, newSize, transcoded := transcodeVideoWithFFmpeg(srcPath, srcSize); transcoded {
		return tmpName, "video/mp4", replaceExtWithMP4(filename), newSize, true
	}
	if tmpName, newSize, transcoded := transcodeVideoWithMacOSAVConvert(srcPath, srcSize); transcoded {
		return tmpName, "video/mp4", replaceExtWithMP4(filename), newSize, true
	}
	if tmpName, newSize, transcoded := transcodeVideoWithWindowsMediaFoundation(srcPath, srcSize); transcoded {
		return tmpName, "video/mp4", replaceExtWithMP4(filename), newSize, true
	}
	return "", mimeType, filename, srcSize, false
}

func replaceExtWithMP4(filename string) string {
	if oldExt := filepath.Ext(filename); oldExt != "" {
		return strings.TrimSuffix(filename, oldExt) + ".mp4"
	}
	return filename
}

func videoTooLargeFailure() receipt {
	return receipt{
		OK:                false,
		FailurePhase:      "validation",
		SubmissionOutcome: "not_submitted",
		ErrorMessage:      "The reference video exceeds the 50 MiB direct-upload safety limit and could not be compressed automatically; no API request was sent.",
		NextAction:        "Compress the video to 1080p MP4 (under 50 MiB) before retrying, install ffmpeg for automatic compression (Windows: winget install Gyan.FFmpeg; macOS: brew install ffmpeg), or provide a public HTTPS video URL instead.",
	}
}
