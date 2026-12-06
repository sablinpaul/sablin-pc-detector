package main

import "testing"

func TestLinuxKernelTotalMemory(t *testing.T) {
	data := "MemAvailable: 100000 kB\nMemTotal: 16777216 kB\n"
	if got := parseLinuxRAM(data); got != 16<<30 {
		t.Fatalf("expected 16 GiB from the MemTotal field, got %d bytes", got)
	}
	if got := parseLinuxRAM("MemTotal: 9223372036854775808 kB"); got != 0 {
		t.Fatalf("oversized amount must remain unknown, got %d", got)
	}
}

func TestNvidiaMissingOrUnreliableMemory(t *testing.T) {
	parsed := parseNvidiaGPUs("NVIDIA No Reading, [N/A]\nNVIDIA Invalid Reading, 999999999999999999999\nNVIDIA Supported, 24576\n")
	if parsed.name != "NVIDIA Supported" || parsed.dedicated != 24<<30 {
		t.Fatalf("expected the only GPU with a valid, explicit 24 GiB value, got %#v", parsed)
	}
}
