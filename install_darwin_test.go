package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMacBundlePath(t *testing.T) {
	bundle := "/Users/example/Downloads/Sablin PC Detector.app"
	got, err := macBundlePath(bundle + "/Contents/MacOS/sablin-pc-detector")
	if err != nil || got != bundle {
		t.Fatalf("bundle path = %q, %v, want %q", got, err, bundle)
	}
	if _, err := macBundlePath("/tmp/sablin-pc-detector"); err == nil {
		t.Fatal("unbundled executable was accepted")
	}
}

func TestMacBundleRegistrationRetriesAfterCopy(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "PC Detector.app")
	contents := filepath.Join(bundle, "Contents")
	if err := os.MkdirAll(filepath.Join(contents, "MacOS"), 0700); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>tech.sablin.pcdetector</string><key>CFBundleExecutable</key><string>sablin-pc-detector</string></dict></plist>`
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(contents, "MacOS", "sablin-pc-detector"), []byte("test executable"), 0700); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "Sablin PC Detector.app")
	failure := errors.New("registration unavailable")
	if err := installAndRegisterMacBundle(bundle, destination, func(string) error {
		return failure
	}); !errors.Is(err, failure) {
		t.Fatalf("first registration error = %v, want %v", err, failure)
	}
	installed, err := os.Stat(destination)
	if err != nil {
		t.Fatal(err)
	}
	var registered string
	if err := installAndRegisterMacBundle(bundle, destination, func(path string) error {
		registered = path
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	afterRetry, err := os.Stat(destination)
	if err != nil || !os.SameFile(installed, afterRetry) {
		t.Fatalf("already copied bundle was replaced: %v", err)
	}
	if registered != destination {
		t.Fatalf("registered %q, want %q", registered, destination)
	}
}
