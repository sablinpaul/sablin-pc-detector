package main

import "strings"

const bytesPerGB = 1_000_000_000

type gpuReading struct {
	name      string
	dedicated uint64
}

func preferGPU(current, candidate gpuReading) gpuReading {
	if candidate.dedicated > current.dedicated || current.name == "" {
		return candidate
	}
	return current
}

func (g gpuReading) apply(profile *hardwareProfile) {
	profile.GPU = strings.Join(strings.Fields(g.name), " ")
	profile.VRAMGB = memoryGB(g.dedicated)
}

func memoryGB(bytes uint64) *float64 {
	if bytes == 0 {
		return nil
	}
	value := float64(bytes) / bytesPerGB
	return &value
}

func setHomeDisk(profile *hardwareProfile, available uint64) {
	value := float64(available) / bytesPerGB
	profile.DiskGB = &value
	profile.DiskLabel = "Home volume"
}
