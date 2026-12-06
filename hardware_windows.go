package main

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// Kernel32 is a Windows KnownDLL.
var kernel32 = syscall.NewLazyDLL("kernel32.dll")

type memoryStatusEx struct {
	length, memoryLoad               uint32
	totalPhysical, availablePhysical uint64
	totalPageFile, availablePageFile uint64
	totalVirtual, availableVirtual   uint64
	availableExtendedVirtual         uint64
}

type dxgiObject struct {
	vtable *[13]uintptr
}

type dxgiAdapterDesc1 struct {
	description                                   [128]uint16
	vendor, device, subsystem, revision           uint32
	dedicatedVideo, dedicatedSystem, sharedSystem uintptr
	luidLow                                       uint32
	luidHigh                                      int32
	flags                                         uint32
}

func collectHardware(ctx context.Context) hardwareProfile {
	profile := hardwareProfile{OS: "windows"}
	if ctx.Err() != nil {
		return profile
	}
	status := memoryStatusEx{}
	status.length = uint32(unsafe.Sizeof(status))
	if ok, _, _ := kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&status))); ok != 0 {
		profile.RAMGB = memoryGB(status.totalPhysical)
	}
	windowsHomeDisk(&profile)
	windowsGPU(ctx).apply(&profile)
	return profile
}

func windowsHomeDisk(profile *hardwareProfile) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	volume := filepath.VolumeName(home)
	if len(volume) != 2 || volume[1] != ':' {
		return // UNC paths cannot be probed without contacting their server.
	}
	root, err := syscall.UTF16PtrFromString(volume + `\`)
	if err != nil {
		return
	}
	const driveRemovable, driveFixed = 2, 3
	drive, _, _ := kernel32.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(root)))
	if drive != driveRemovable && drive != driveFixed {
		return // Exclude mapped network drives as well.
	}
	path, err := syscall.UTF16PtrFromString(home)
	if err != nil {
		return
	}
	var available uint64
	ok, _, _ := kernel32.NewProc("GetDiskFreeSpaceExW").Call(
		uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&available)), 0, 0,
	)
	if ok != 0 {
		setHomeDisk(profile, available)
	}
}

func windowsGPU(ctx context.Context) gpuReading {
	if ctx.Err() != nil {
		return gpuReading{}
	}
	// Restrict both DXGI and its dependencies to the system directory.
	const loadLibrarySearchSystem32 = 0x00000800
	name, _ := syscall.UTF16PtrFromString("dxgi.dll")
	handle, _, _ := kernel32.NewProc("LoadLibraryExW").Call(
		uintptr(unsafe.Pointer(name)), 0, loadLibrarySearchSystem32)
	if handle == 0 {
		return gpuReading{}
	}
	dll := syscall.Handle(handle)
	defer syscall.FreeLibrary(dll)
	createFactory, err := syscall.GetProcAddress(dll, "CreateDXGIFactory1")
	if err != nil {
		return gpuReading{}
	}
	// IDXGIFactory1, as declared by the Windows SDK.
	iid := syscall.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba,
		Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	var factory *dxgiObject
	result, _, _ := syscall.SyscallN(createFactory, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&factory)))
	if int32(result) < 0 || factory == nil {
		return gpuReading{}
	}
	const release = 2          // IUnknown::Release
	const enumAdapters = 12    // IDXGIFactory1::EnumAdapters1
	const getDescription = 10  // IDXGIAdapter1::GetDesc1
	const remoteOrSoftware = 3 // DXGI_ADAPTER_FLAG_REMOTE | DXGI_ADAPTER_FLAG_SOFTWARE
	defer syscall.SyscallN(factory.vtable[release], uintptr(unsafe.Pointer(factory)))
	best := gpuReading{}
	for index := uintptr(0); index < 64 && ctx.Err() == nil; index++ {
		var adapter *dxgiObject
		result, _, _ := syscall.SyscallN(factory.vtable[enumAdapters],
			uintptr(unsafe.Pointer(factory)), index, uintptr(unsafe.Pointer(&adapter)))
		if int32(result) < 0 || adapter == nil {
			break
		}
		var desc dxgiAdapterDesc1
		result, _, _ = syscall.SyscallN(adapter.vtable[getDescription],
			uintptr(unsafe.Pointer(adapter)), uintptr(unsafe.Pointer(&desc)))
		syscall.SyscallN(adapter.vtable[release], uintptr(unsafe.Pointer(adapter)))
		if int32(result) >= 0 && desc.flags&remoteOrSoftware == 0 {
			best = preferGPU(best, gpuReading{
				name: syscall.UTF16ToString(desc.description[:]), dedicated: uint64(desc.dedicatedVideo),
			})
		}
	}
	return best
}
