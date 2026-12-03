package main

import (
	"crypto/tls"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	largeUploadThresholdBytes = 256 << 10 // 256 KiB
	largeUploadTotalTimeout   = 5 * time.Minute
	uploadDialTimeout         = 15 * time.Second
	uploadTLSHandshakeTimeout = 15 * time.Second
	uploadRespHeaderTimeout   = 90 * time.Second
	uploadBufferBytes         = 64 << 10
)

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
