package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyWindowsDetectorUpdatesInstalledExecutable(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "Sablin PC Detector Setup.exe")
	destination := filepath.Join(directory, "PC Detector", "SablinPCDetector.exe")
	for _, contents := range []string{"first version", "updated version"} {
		if err := os.WriteFile(source, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if err := copyWindowsDetector(source, destination); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(destination)
		if err != nil || string(data) != contents {
			t.Fatalf("installed file = %q, %v, want %q", data, err, contents)
		}
	}
}
