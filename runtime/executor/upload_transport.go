package main

import (
	"context"
	"crypto/tls"
	"errors"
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
	largeUploadTotalTimeout   = 10*time.Minute + uploadRespHeaderTimeout
	uploadDialTimeout         = 15 * time.Second
	uploadTLSHandshakeTimeout = 15 * time.Second
	uploadRespHeaderTimeout   = 120 * time.Second
	uploadBufferBytes         = 64 << 10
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
// high-latency/proxied uplinks, and separates upload duration from the 120s
// post-upload ResponseHeaderTimeout.
func newLargeUploadClient(base *http.Client) *http.Client {
	if base != nil && base.Transport != nil {
		// Preserve custom test transports while extending the overall timeout.
		cloned := *base
		cloned.CheckRedirect = rejectRedirect
		if cloned.Timeout < largeUploadTotalTimeout {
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
	// Preserve supported reference files on both direct and fallback paths.
	originalFits := (mimeType == "video/mp4" || mimeType == "video/quicktime") && srcSize <= videoMaxUncompressedBytes
	if originalFits || srcSize <= videoOptimizeMinBytes || strings.HasPrefix(mimeType, "image/") || strings.HasPrefix(mimeType, "audio/") || !isVideoAttachmentExt(srcPath) {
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
