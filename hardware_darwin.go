package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func collectHardware(ctx context.Context) hardwareProfile {
	profile := hardwareProfile{OS: "macos"}
	if ctx.Err() != nil {
		return profile
	}
	if out, err := macProbe(ctx, "/usr/sbin/sysctl", "-n", "hw.memsize"); err == nil {
		bytes, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
		if err == nil {
			profile.RAMGB = memoryGB(bytes)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		macHomeDisk(&profile, home)
	}
	unified := runtime.GOARCH == "arm64"
	if !unified {
		// Apple silicon can also run the Intel build through Rosetta.
		out, _ := macProbe(ctx, "/usr/sbin/sysctl", "-n", "hw.optional.arm64")
		unified = strings.TrimSpace(string(out)) == "1"
	}
	if out, err := macProbe(ctx, "/usr/sbin/system_profiler", "-json", "-detailLevel", "mini", "SPDisplaysDataType"); err == nil {
		parseMacGPUs(out, unified).apply(&profile)
	}
	if profile.GPU == "" && unified {
		profile.GPU = "Apple silicon GPU"
	}
	return profile
}

func macProbe(ctx context.Context, program string, args ...string) ([]byte, error) {
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return exec.CommandContext(probe, program, args...).Output()
}

func macHomeDisk(profile *hardwareProfile, home string) {
	if !filepath.IsAbs(home) {
		return
	}
	// Cached mount information identifies a network home without querying it.
	const mountNoWait, mountLocal = 2, 0x00001000
	count, err := syscall.Getfsstat(nil, mountNoWait)
	if err != nil || count <= 0 {
		return
	}
	mounts := make([]syscall.Statfs_t, count+1)
	count, err = syscall.Getfsstat(mounts, mountNoWait)
	if err != nil || count >= len(mounts) {
		return
	}
	home = filepath.Clean(home)
	closest, index := 0, -1
	for i, entry := range mounts[:count] {
		name := make([]byte, 0, len(entry.Mntonname))
		for _, v := range entry.Mntonname {
			if v == 0 {
				break
			}
			name = append(name, byte(v))
		}
		mount := string(name)
		if len(mount) >= closest && (mount == "/" || home == mount || strings.HasPrefix(home, mount+"/")) {
			closest, index = len(mount), i
		}
	}
	if index < 0 || mounts[index].Flags&mountLocal == 0 {
		return
	}
	// Statfs on the exact directory reports the real Data volume on APFS.
	var info syscall.Statfs_t
	if syscall.Statfs(home, &info) == nil && info.Bsize > 0 {
		setHomeDisk(profile, info.Bavail*uint64(info.Bsize))
	}
}

func parseMacGPUs(data []byte, unified bool) gpuReading {
	var response struct {
		GPU []struct {
			Name      string `json:"_name"`
			Model     string `json:"sppci_model"`
			Dedicated string `json:"spdisplays_vram"`
			Shared    string `json:"spdisplays_vram_shared"`
		} `json:"SPDisplaysDataType"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return gpuReading{}
	}
	best := gpuReading{}
	for _, gpu := range response.GPU {
		name := gpu.Model
		if name == "" {
			name = gpu.Name
		}
		var dedicated uint64
		if !unified && gpu.Shared == "" {
			dedicated = macVRAMBytes(gpu.Dedicated)
		}
		best = preferGPU(best, gpuReading{name: name, dedicated: dedicated})
	}
	return best
}

func macVRAMBytes(raw string) uint64 {
	parts := strings.Fields(raw)
	if len(parts) != 2 {
		return 0
	}
	amount, err := strconv.ParseUint(parts[0], 10, 34)
	if err != nil {
		return 0
	}
	switch parts[1] {
	case "MB", "MiB":
		return amount << 20
	case "GB", "GiB":
		return amount << 30
	default:
		return 0
	}
}
