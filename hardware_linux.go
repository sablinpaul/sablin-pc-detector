package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func collectHardware(ctx context.Context) hardwareProfile {
	profile := hardwareProfile{OS: "linux"}
	if ctx.Err() != nil {
		return profile
	}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		profile.RAMGB = memoryGB(parseLinuxRAM(string(data)))
	}
	if home, err := os.UserHomeDir(); err == nil && localLinuxHome(home) {
		var info syscall.Statfs_t
		if syscall.Statfs(home, &info) == nil {
			blockSize := info.Frsize
			if blockSize <= 0 {
				blockSize = info.Bsize
			}
			if blockSize > 0 {
				setHomeDisk(&profile, info.Bavail*uint64(blockSize))
			}
		}
	}
	preferGPU(linuxDRM(), linuxNvidia(ctx)).apply(&profile)
	return profile
}

func parseLinuxRAM(data string) uint64 {
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "MemTotal:" && fields[2] == "kB" {
			kib, err := strconv.ParseUint(fields[1], 10, 54)
			if err == nil {
				return kib * 1024
			}
		}
	}
	return 0
}

func localLinuxHome(home string) bool {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil || !filepath.IsAbs(home) {
		return false
	}
	// Mountinfo provides mount points without opening any remote filesystem.
	// Compare the most specific mount, including a separate /home if present.
	escapes := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	home = filepath.Clean(home)
	filesystem, longest := "", 0
	for _, line := range strings.Split(string(data), "\n") {
		left, right, ok := strings.Cut(line, " - ")
		fields, tail := strings.Split(left, " "), strings.Fields(right)
		if !ok || len(fields) < 5 || len(tail) == 0 {
			continue
		}
		mount := escapes.Replace(fields[4])
		if len(mount) >= longest && (mount == "/" || home == mount || strings.HasPrefix(home, mount+"/")) {
			filesystem, longest = tail[0], len(mount)
		}
	}
	switch filesystem {
	case "btrfs", "ext2", "ext3", "ext4", "exfat", "f2fs", "ntfs3", "overlay", "ramfs", "tmpfs", "vfat", "xfs", "zfs":
		return true
	}
	return false
}

func linuxDRM() gpuReading {
	const drmClass = "/sys/class/drm"
	entries, _ := os.ReadDir(drmClass)
	best := gpuReading{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "card") {
			continue
		}
		if _, err := strconv.ParseUint(strings.TrimPrefix(name, "card"), 10, 32); err != nil {
			continue
		}
		device := filepath.Join(drmClass, name, "device")
		vendor, _ := os.ReadFile(filepath.Join(device, "vendor"))
		gpu := gpuReading{}
		switch strings.TrimSpace(string(vendor)) {
		case "0x1002":
			gpu.name = "AMD GPU"
			if product, err := os.ReadFile(filepath.Join(device, "product_name")); err == nil && len(strings.TrimSpace(string(product))) > 0 {
				gpu.name = strings.TrimSpace(string(product))
			}
			// The amdgpu driver exposes a VRAM pool separately from shared GTT.
			if bytes, err := os.ReadFile(filepath.Join(device, "mem_info_vram_total")); err == nil {
				if total, err := strconv.ParseUint(strings.TrimSpace(string(bytes)), 10, 64); err == nil {
					gpu.dedicated = total
				}
			}
		case "0x8086":
			gpu.name = "Intel GPU"
		case "0x10de":
			gpu.name = "NVIDIA GPU"
		}
		best = preferGPU(best, gpu)
	}
	return best
}

func linuxNvidia(ctx context.Context) gpuReading {
	probe, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// Fixed executable paths avoid resolving a similarly named program from PATH.
	for _, path := range []string{"/usr/bin/nvidia-smi", "/usr/lib/wsl/lib/nvidia-smi"} {
		out, err := exec.CommandContext(probe, path,
			"--query-gpu=name,memory.total", "--format=csv,noheader,nounits").Output()
		if err == nil {
			return parseNvidiaGPUs(string(out))
		}
	}
	return gpuReading{}
}

func parseNvidiaGPUs(output string) gpuReading {
	best := gpuReading{}
	for _, line := range strings.Split(output, "\n") {
		separator := strings.LastIndexByte(line, ',')
		if separator < 0 {
			continue
		}
		name := strings.Trim(strings.TrimSpace(line[:separator]), `"`)
		if name == "" {
			continue
		}
		candidate := gpuReading{name: name}
		if mib, err := strconv.ParseUint(strings.TrimSpace(line[separator+1:]), 10, 44); err == nil {
			candidate.dedicated = mib << 20
		}
		best = preferGPU(best, candidate)
	}
	return best
}
