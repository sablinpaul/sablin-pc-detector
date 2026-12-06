package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	listenAddress     = "127.0.0.1:37965"
	scanPath          = "/v1/scan"
	protocol          = "sablin-pc://detect"
	scanVersion       = 1
	scanResponseGrace = 5 * time.Second
)

// Set only in local acceptance builds. Release builds accept the canonical web origin.
var webOrigin = "https://sablin.tech"

// Set by build.py independently of the browser protocol version.
var detectorVersion = "dev"

type hardwareProfile struct {
	OS        string   `json:"os"`
	RAMGB     *float64 `json:"ram_gb"`
	VRAMGB    *float64 `json:"vram_gb"`
	DiskGB    *float64 `json:"disk_gb"`
	GPU       string   `json:"gpu,omitempty"`
	DiskLabel string   `json:"disk_label,omitempty"`
}

type scanResponse struct {
	Version int `json:"version"`
	hardwareProfile
}

func isLoopback(address string) bool {
	host, _, err := net.SplitHostPort(address)
	ip := net.ParseIP(host)
	return err == nil && ip != nil && ip.IsLoopback()
}

func scanHandler(ctx context.Context, address, origin string, collect func(context.Context) hardwareProfile,
	completed chan<- struct{}) http.Handler {
	var notify sync.Once
	var mu sync.Mutex
	var cached *scanResponse
	var scanning bool
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != address || !isLoopback(r.RemoteAddr) || r.Header.Get("Origin") != origin {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if r.URL.Path != scanPath || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin, Access-Control-Request-Method, Access-Control-Request-Headers, Access-Control-Request-Private-Network")
		if r.Method == http.MethodOptions {
			if r.Header.Get("Access-Control-Request-Method") != http.MethodPost {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Access-Control-Allow-Methods", "POST")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			if r.Header.Get("Access-Control-Request-Private-Network") == "true" {
				w.Header().Set("Access-Control-Allow-Private-Network", "true")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST, OPTIONS")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			http.Error(w, "Expected JSON", http.StatusUnsupportedMediaType)
			return
		}
		var payload struct {
			Version int `json:"version"`
		}
		input := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128))
		input.DisallowUnknownFields()
		if err := input.Decode(&payload); err != nil || payload.Version != scanVersion || input.Decode(new(any)) != io.EOF {
			http.Error(w, "Invalid scan request", http.StatusBadRequest)
			return
		}
		mu.Lock()
		result := cached
		if result == nil && scanning {
			mu.Unlock()
			http.Error(w, "Scan in progress", http.StatusConflict)
			return
		}
		if result == nil {
			scanning = true
		}
		mu.Unlock()
		if result == nil {
			probe, cancel := context.WithTimeout(r.Context(), 14*time.Second)
			stop := context.AfterFunc(ctx, cancel)
			result = &scanResponse{Version: scanVersion, hardwareProfile: collect(probe)}
			stop()
			cancel()
			mu.Lock()
			scanning = false
			if r.Context().Err() == nil && ctx.Err() == nil {
				cached = result
			}
			mu.Unlock()
			if r.Context().Err() != nil || ctx.Err() != nil {
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(result); err == nil {
			notify.Do(func() { close(completed) })
		}
	})
}

func openDetectorListener(ctx context.Context, address string) (net.Listener, error) {
	// A recently completed detector may still be serving browser retries.
	retry, stop := context.WithTimeout(ctx, scanResponseGrace+time.Second)
	defer stop()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	var config net.ListenConfig
	for {
		listener, err := config.Listen(retry, "tcp4", address)
		if err == nil {
			return listener, nil
		}
		select {
		case <-retry.Done():
			return nil, err
		case <-ticker.C:
		}
	}
}

func serveDetector(ctx context.Context) error {
	listener, err := openDetectorListener(ctx, listenAddress)
	if err != nil {
		return fmt.Errorf("start local detector: %w", err)
	}
	defer listener.Close()
	completed := make(chan struct{})
	server := &http.Server{
		Handler:           scanHandler(ctx, listenAddress, webOrigin, collectHardware, completed),
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       4 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       3 * time.Second,
		MaxHeaderBytes:    4096,
	}
	serveError := make(chan error, 1)
	go func() { serveError <- server.Serve(listener) }()
	select {
	case <-completed:
		// Keep the same reading briefly if the browser retries the request.
		select {
		case <-time.After(scanResponseGrace):
		case <-ctx.Done():
		}
	case <-ctx.Done():
	case err := <-serveError:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return server.Shutdown(shutdown)
}

func run(args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	switch {
	case len(args) == 1 && args[0] == "--version":
		_, err := fmt.Fprintln(os.Stdout, "Sablin PC Detector", detectorVersion)
		return err
	case len(args) == 1 && args[0] == "--uninstall":
		return uninstallDetector()
	case len(args) == 1 && args[0] == "--print-profile":
		probe, stop := context.WithTimeout(ctx, 14*time.Second)
		defer stop()
		return json.NewEncoder(os.Stdout).Encode(scanResponse{Version: scanVersion, hardwareProfile: collectHardware(probe)})
	case len(args) == 0 || (len(args) == 1 && strings.HasPrefix(args[0], "-psn_")):
		if err := installDetector(); err != nil {
			if errors.Is(err, errInstallCanceled) {
				return nil
			}
			return fmt.Errorf("install Sablin PC Detector: %w", err)
		}
	case len(args) == 1 && args[0] == "--scan":
	case len(args) == 2 && args[0] == "--scan" && args[1] == protocol:
	default:
		return errors.New("unsupported launch arguments")
	}
	return serveDetector(ctx)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
