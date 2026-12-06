package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type brokenInstallReader struct{}

func (brokenInstallReader) Read([]byte) (int, error) {
	return 0, errors.New("test copy failure")
}

func TestWriteInstallFilePreservesPreviousCopyOnFailure(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "installed", "detector")
	if err := writeInstallFile(destination, 0700, strings.NewReader("previous")); err != nil {
		t.Fatal(err)
	}
	if err := writeInstallFile(destination, 0700, brokenInstallReader{}); err == nil {
		t.Fatal("expected the failed write to be reported")
	}
	data, err := os.ReadFile(destination)
	if err != nil || string(data) != "previous" {
		t.Fatalf("previous copy changed: %q, %v", data, err)
	}
	if err := writeInstallFile(destination, 0700, strings.NewReader("update")); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(destination)
	if err != nil || string(data) != "update" {
		t.Fatalf("update not installed: %q, %v", data, err)
	}
	entries, err := os.ReadDir(filepath.Dir(destination))
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected only the installed file: %v, %v", entries, err)
	}
}

func TestRemoveDetectorFileRequiresOwnershipAndIsIdempotent(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "detector")
	if err := os.WriteFile(path, []byte("installed executable"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := removeDetectorFile(root, "detector", false); err == nil {
		t.Fatal("removal succeeded without proof of ownership")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "installed executable" {
		t.Fatalf("unowned file changed: %q, %v", data, err)
	}
	if err := removeDetectorFile(root, "detector", true); err != nil {
		t.Fatal(err)
	}
	if err := removeDetectorFile(root, "detector", false); err != nil {
		t.Fatalf("an already absent file should be safe to remove: %v", err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("detector file was not removed: %v", err)
	}
}

func TestRemoveDetectorFileLeavesSymlinkAndItsTarget(t *testing.T) {
	directory := t.TempDir()
	outside := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(directory, "detector")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := removeDetectorFile(root, "detector", true); err == nil {
		t.Fatal("removal accepted a symlink")
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("unrelated link changed: %v, %v", info, err)
	}
	if text, err := os.ReadFile(outside); err != nil || string(text) != "outside" {
		t.Fatalf("target changed: %q, %v", text, err)
	}
}
