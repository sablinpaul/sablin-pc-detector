package main

import "testing"

func TestMacDoesNotTreatSharedMemoryAsVRAM(t *testing.T) {
	data := []byte(`{"SPDisplaysDataType":[{"_name":"Intel Iris","spdisplays_vram_shared":"1536 MB"},` +
		`{"_name":"AMD Radeon","spdisplays_vram":"8 GB"}]}`)
	intel := parseMacGPUs(data, false)
	if intel.name != "AMD Radeon" || intel.dedicated != 8<<30 {
		t.Fatalf("expected dedicated AMD GPU with 8 GiB, got %#v", intel)
	}
	arm := parseMacGPUs([]byte(`{"SPDisplaysDataType":[{"_name":"Apple M4","spdisplays_vram":"16 GB"}]}`), true)
	if arm.name != "Apple M4" || arm.dedicated != 0 {
		t.Fatalf("dedicated VRAM must be unavailable with unified memory, got %#v", arm)
	}
}
