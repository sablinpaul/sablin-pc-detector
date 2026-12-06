package main

import "testing"

func TestDedicatedMemoryStaysWithOneGPU(t *testing.T) {
	biggest := preferGPU(gpuReading{name: "Shared GPU"}, gpuReading{name: "Discrete GPU", dedicated: 24 << 30})
	biggest = preferGPU(biggest, gpuReading{name: "Second GPU", dedicated: 12 << 30})
	var profile hardwareProfile
	biggest.apply(&profile)
	if profile.GPU != "Discrete GPU" || profile.VRAMGB == nil || *profile.VRAMGB != float64(24<<30)/bytesPerGB {
		t.Fatalf("expected one 24 GiB GPU expressed in decimal GB, got %#v", profile)
	}
}

func TestUnreportedVRAMStaysUnknown(t *testing.T) {
	var profile hardwareProfile
	gpuReading{name: "Shared GPU"}.apply(&profile)
	if profile.GPU != "Shared GPU" || profile.VRAMGB != nil {
		t.Fatalf("expected a GPU name without dedicated VRAM, got %#v", profile)
	}
}

func TestDecimalDiskGBIncludesFullVolume(t *testing.T) {
	var profile hardwareProfile
	setHomeDisk(&profile, 1_000_000_000)
	if profile.DiskGB == nil || *profile.DiskGB != 1 || profile.DiskLabel != "Home volume" {
		t.Fatalf("expected decimal GB and a generic location label, got %#v", profile)
	}
	setHomeDisk(&profile, 0)
	if profile.DiskGB == nil || *profile.DiskGB != 0 {
		t.Fatalf("zero free space is known, got %#v", profile)
	}
}
