package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testOrigin = "https://sablin.tech"

func TestListenerCanStartAfterPreviousDetectorCloses(t *testing.T) {
	previous, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer previous.Close()
	address := previous.Addr().String()
	release := time.AfterFunc(100*time.Millisecond, func() { _ = previous.Close() })
	defer release.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	listener, err := openDetectorListener(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
}

func request(method, path, host, origin, remote, body string) *http.Request {
	r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
	r.RemoteAddr = remote
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", "application/json")
	return r
}

func TestScanOnlyForTrustedLoopbackOrigin(t *testing.T) {
	probes := 0
	completed := make(chan struct{})
	handler := scanHandler(context.Background(), listenAddress, testOrigin, func(context.Context) hardwareProfile {
		probes++
		ram := 32.0
		return hardwareProfile{OS: "windows", RAMGB: &ram}
	}, completed)
	for _, tc := range []struct {
		name, host, origin, remote, path, method, body string
		status                                         int
	}{
		{"foreign site", listenAddress, "https://other.invalid", "127.0.0.1:12", scanPath, "POST", `{"version":1}`, 403},
		{"missing origin", listenAddress, "", "127.0.0.1:12", scanPath, "POST", `{"version":1}`, 403},
		{"host mismatch", "other.invalid", testOrigin, "127.0.0.1:12", scanPath, "POST", `{"version":1}`, 403},
		{"nonloopback", listenAddress, testOrigin, "192.0.2.1:12", scanPath, "POST", `{"version":1}`, 403},
		{"other path", listenAddress, testOrigin, "127.0.0.1:12", "/", "POST", `{"version":1}`, 404},
		{"query", listenAddress, testOrigin, "127.0.0.1:12", scanPath + "?data=1", "POST", `{"version":1}`, 404},
		{"get", listenAddress, testOrigin, "127.0.0.1:12", scanPath, "GET", "", 405},
		{"extra data", listenAddress, testOrigin, "127.0.0.1:12", scanPath, "POST", `{"version":1,"path":"anything"}`, 400},
		{"more than one value", listenAddress, testOrigin, "127.0.0.1:12", scanPath, "POST", `{"version":1}{}`, 400},
		{"future version", listenAddress, testOrigin, "127.0.0.1:12", scanPath, "POST", `{"version":2}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, request(tc.method, tc.path, tc.host, tc.origin, tc.remote, tc.body))
			if w.Code != tc.status {
				t.Fatalf("got %d, want %d", w.Code, tc.status)
			}
			if tc.status == 403 && w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("denied request was granted CORS access")
			}
		})
	}
	preflight := request("OPTIONS", scanPath, listenAddress, testOrigin, "127.0.0.1:12", "")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	preflight.Header.Set("Access-Control-Request-Private-Network", "true")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, preflight)
	if w.Code != 204 || w.Header().Get("Access-Control-Allow-Origin") != testOrigin ||
		w.Header().Get("Access-Control-Allow-Private-Network") != "true" || probes != 0 {
		t.Fatalf("unexpected preflight status, headers or probe count: %d / %v / %d", w.Code, w.Header(), probes)
	}
	for range 2 {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, request("POST", scanPath, listenAddress, testOrigin, "127.0.0.1:12", `{"version":1}`))
		var result scanResponse
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Version != 1 ||
			result.RAMGB == nil || *result.RAMGB != 32 || result.VRAMGB != nil {
			t.Fatalf("unexpected profile response: %s", w.Body.String())
		}
	}
	if probes != 1 {
		t.Fatalf("scan repeated: %d probes", probes)
	}
	select {
	case <-completed:
	default:
		t.Fatal("completion not signaled")
	}
}

func TestCancelledScanIsNotCached(t *testing.T) {
	requestContext, cancelRequest := context.WithCancel(context.Background())
	defer cancelRequest()
	probes := 0
	handler := scanHandler(context.Background(), listenAddress, testOrigin, func(context.Context) hardwareProfile {
		probes++
		if probes == 1 {
			cancelRequest()
		}
		value := float64(probes)
		return hardwareProfile{OS: "windows", RAMGB: &value}
	}, make(chan struct{}))
	post := func() *http.Request {
		return request("POST", scanPath, listenAddress, testOrigin, "127.0.0.1:12", `{"version":1}`)
	}
	cancelled := httptest.NewRecorder()
	handler.ServeHTTP(cancelled, post().WithContext(requestContext))
	if cancelled.Body.Len() != 0 {
		t.Fatal("cancelled scan returned a profile")
	}
	retry := httptest.NewRecorder()
	handler.ServeHTTP(retry, post())
	if probes != 2 || !strings.Contains(retry.Body.String(), `"ram_gb":2`) {
		t.Fatalf("retry did not collect a new profile: %s", retry.Body.String())
	}
}
