package main

import (
	"bytes"
	"net/http"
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
	if transport.ResponseHeaderTimeout != 90*time.Second {
		t.Fatalf("expected 90s ResponseHeaderTimeout, got %v", transport.ResponseHeaderTimeout)
	}
	if transport.WriteBufferSize != uploadBufferBytes {
		t.Fatalf("expected %d write buffer, got %d", uploadBufferBytes, transport.WriteBufferSize)
	}
}
