package main

import (
	"context"
	"testing"
	"unsafe"
)

func TestWindowsMemoryAndDXGIABI(t *testing.T) {
	desc := dxgiAdapterDesc1{}
	if unsafe.Sizeof(memoryStatusEx{}) != 64 || unsafe.Sizeof(desc) != 312 ||
		unsafe.Offsetof(desc.dedicatedVideo) != 272 || unsafe.Offsetof(desc.flags) != 304 {
		t.Fatal("Go structures do not match the 64-bit Win32 ABI")
	}
	profile := collectHardware(context.Background())
	if profile.OS != "windows" || profile.RAMGB == nil || *profile.RAMGB <= 0 {
		t.Fatalf("Windows failed to report total physical memory: %#v", profile)
	}
}
