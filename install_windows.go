package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const windowsDetectorExecutable = `Sablin\PC Detector\SablinPCDetector.exe`
const windowsProtocolKey = `Software\Classes\sablin-pc`
const windowsProtocolTitle = "URL:Sablin PC Detector"

func windowsDetectorPaths() (string, string, error) {
	appData := os.Getenv("LOCALAPPDATA")
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(appData) || !filepath.IsAbs(root) || strings.ContainsAny(appData, "\"\r\n") {
		return "", "", fmt.Errorf("could not find the Windows user application and system folders")
	}
	return appData, filepath.Join(root, "System32", "reg.exe"), nil
}

func windowsProtocolCommand(destination string) string {
	return `"` + destination + `" --scan`
}

func windowsDetectorDialog(text string, buttons uintptr) (uintptr, error) {
	message, _ := syscall.UTF16PtrFromString(text)
	title, _ := syscall.UTF16PtrFromString("Sablin PC Detector")
	messageBox := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	answer, _, err := messageBox.Call(0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), buttons)
	return answer, err
}

func confirmWindowsInstallation() error {
	const buttons = 0x0001 | 0x0040 | 0x0100 | 0x10000 // OK/Cancel, information, default Cancel, foreground
	answer, err := windowsDetectorDialog("Install Sablin PC Detector for your Windows account?\n\n"+
		"The installer copies the app to your local application folder and registers the sablin-pc link. "+
		"The detector shares your PC specifications with the Sablin Index browser tab over a local connection. "+
		"It does not send them to a server. You can uninstall it from this setup file with --uninstall.", buttons)
	switch answer {
	case 1:
		return nil
	case 2:
		return errInstallCanceled
	default:
		return fmt.Errorf("show PC Detector installation notice: %w", err)
	}
}

func copyWindowsDetector(source, destination string) error {
	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(parent, ".sablin-pc-install-*.exe")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Close(); err != nil {
		return err
	}
	sourcePath, err := syscall.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	targetPath, err := syscall.UTF16PtrFromString(file.Name())
	if err != nil {
		return err
	}
	// The native copy preserves Windows file metadata, including alternate streams.
	copyFile := syscall.NewLazyDLL("kernel32.dll").NewProc("CopyFileW")
	result, _, callErr := copyFile.Call(uintptr(unsafe.Pointer(sourcePath)), uintptr(unsafe.Pointer(targetPath)), 0)
	if result == 0 {
		return callErr
	}
	return os.Rename(file.Name(), destination)
}

func installDetector() error {
	appData, reg, err := windowsDetectorPaths()
	if err != nil {
		return err
	}
	source, err := os.Executable()
	if err != nil {
		return err
	}
	destination := filepath.Join(appData, windowsDetectorExecutable)
	if !runningFrom(source, destination) {
		if err := confirmWindowsInstallation(); err != nil {
			return err
		}
		if err := copyWindowsDetector(source, destination); err != nil {
			return fmt.Errorf("copy PC Detector: %w", err)
		}
	}
	const key = `HKCU\` + windowsProtocolKey
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, entry := range [][]string{
		{key, "/ve", "/d", windowsProtocolTitle},
		{key, "/v", "URL Protocol", "/d", ""},
		{key + `\shell\open\command`, "/ve", "/d", windowsProtocolCommand(destination)},
	} {
		args := append([]string{"add"}, entry...)
		command := exec.CommandContext(ctx, reg, append(args, "/t", "REG_SZ", "/f")...)
		command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := command.Run(); err != nil {
			return fmt.Errorf("register PC Detector link: %w", err)
		}
	}
	return nil
}

func checkWindowsProtocolKey(path string, children uint32, values map[string]string) (bool, error) {
	subkey, _ := syscall.UTF16PtrFromString(path)
	var key syscall.Handle
	err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, subkey, 0, syscall.KEY_READ, &key)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer syscall.RegCloseKey(key)
	var subkeys, count uint32
	if err := syscall.RegQueryInfoKey(key, nil, nil, nil, &subkeys, nil, nil, &count, nil, nil, nil, nil); err != nil {
		return false, err
	}
	if subkeys != children || count != uint32(len(values)) {
		return false, fmt.Errorf("the Windows sablin-pc registration contains unexpected entries")
	}
	for name, expected := range values {
		valueName, _ := syscall.UTF16PtrFromString(name)
		expectedUTF16, _ := syscall.UTF16FromString(expected)
		buffer := make([]uint16, len(expectedUTF16))
		length := uint32(2 * len(buffer))
		var kind uint32
		if err := syscall.RegQueryValueEx(key, valueName, nil, &kind,
			(*byte)(unsafe.Pointer(&buffer[0])), &length); err != nil {
			return false, fmt.Errorf("read the Windows sablin-pc registration: %w", err)
		}
		if kind != syscall.REG_SZ || syscall.UTF16ToString(buffer) != expected {
			return false, fmt.Errorf("the Windows sablin-pc registration belongs to another application")
		}
	}
	return true, nil
}

func ownsWindowsProtocol(destination string) (bool, error) {
	registered, err := checkWindowsProtocolKey(windowsProtocolKey, 1, map[string]string{
		"": windowsProtocolTitle, "URL Protocol": "",
	})
	if err != nil || !registered {
		return false, err
	}
	for _, path := range []string{`\shell`, `\shell\open`, `\shell\open\command`} {
		children := uint32(1)
		var values map[string]string
		if strings.HasSuffix(path, `\command`) {
			children = 0
			values = map[string]string{"": windowsProtocolCommand(destination)}
		}
		valid, err := checkWindowsProtocolKey(windowsProtocolKey+path, children, values)
		if err != nil {
			return false, err
		}
		if !valid {
			return false, fmt.Errorf("the Windows sablin-pc registration is incomplete")
		}
	}
	return true, nil
}

func uninstallDetector() error {
	appData, reg, err := windowsDetectorPaths()
	if err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	destination := filepath.Join(appData, windowsDetectorExecutable)
	if runningFrom(executable, destination) {
		const message = "Windows cannot remove this running copy. Close PC Detector and run a separately downloaded setup EXE with --uninstall."
		_, _ = windowsDetectorDialog(message, 0x0030|0x10000) // Warning and foreground
		return errors.New(message)
	}
	owned, err := ownsWindowsProtocol(destination)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(appData)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if root != nil {
		defer root.Close()
		if err := removeDetectorFile(root, windowsDetectorExecutable, owned); err != nil {
			return fmt.Errorf("remove PC Detector executable: %w", err)
		}
	}
	if !owned {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, reg, "delete", `HKCU\`+windowsProtocolKey, "/f")
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := command.Run(); err != nil {
		return fmt.Errorf("remove PC Detector link: %w", err)
	}
	return nil
}
