package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const detectorEntry = detectorID + ".desktop"
const detectorMime = "x-scheme-handler/sablin-pc"
const linuxDetectorExecutable = "sablin/pc-detector/sablin-pc-detector"

func desktopExecPath(path string) (string, error) {
	if !filepath.IsAbs(path) || strings.ContainsRune(path, '=') || strings.IndexFunc(path, unicode.IsControl) != -1 {
		return "", fmt.Errorf("invalid PC Detector executable path")
	}
	var escaped strings.Builder
	escaped.WriteByte('"')
	for _, char := range path {
		// A desktop entry is unescaped before the Exec command is parsed.
		switch char {
		case '\\':
			escaped.WriteString(`\\\\`)
		case '"', '$', '`':
			escaped.WriteString(`\\`)
			escaped.WriteRune(char)
		case '%':
			escaped.WriteString("%%")
		default:
			escaped.WriteRune(char)
		}
	}
	escaped.WriteByte('"')
	return escaped.String(), nil
}

func linuxDataHome() (string, error) {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(dataHome) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dataHome = filepath.Join(home, ".local", "share")
	}
	return dataHome, nil
}

func linuxDesktopEntry(destination string) (string, error) {
	executable, err := desktopExecPath(destination)
	if err != nil {
		return "", err
	}
	return "[Desktop Entry]\nType=Application\nName=Sablin PC Detector\n" +
		"Exec=" + executable + " --scan %u\nMimeType=" + detectorMime + ";\nNoDisplay=true\nTerminal=false\n", nil
}

func installDetector() error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("open the installer as your regular desktop user")
	}
	source, err := os.Executable()
	if err != nil {
		return err
	}
	dataHome, err := linuxDataHome()
	if err != nil {
		return err
	}
	destination := filepath.Join(dataHome, linuxDetectorExecutable)
	desktopEntry, err := linuxDesktopEntry(destination)
	if err != nil {
		return err
	}
	if !runningFrom(source, destination) {
		file, err := os.Open(source)
		if err != nil {
			return err
		}
		defer file.Close()
		if err := writeInstallFile(destination, 0700, file); err != nil {
			return fmt.Errorf("copy PC Detector: %w", err)
		}
	}
	entry := filepath.Join(dataHome, "applications", detectorEntry)
	if err := writeInstallFile(entry, 0600, strings.NewReader(desktopEntry)); err != nil {
		return fmt.Errorf("write PC Detector desktop entry: %w", err)
	}
	if _, err := installCommand("xdg-mime", "default", detectorEntry, detectorMime); err != nil {
		return fmt.Errorf("register PC Detector link: %w", err)
	}
	handler, err := installCommand("xdg-mime", "query", "default", detectorMime)
	if err != nil {
		return fmt.Errorf("check PC Detector link: %w", err)
	}
	if handler != detectorEntry {
		return fmt.Errorf("your desktop did not select Sablin PC Detector as the link handler")
	}
	return nil
}

func uninstallDetector() error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("uninstall PC Detector as your regular desktop user")
	}
	dataHome, err := linuxDataHome()
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dataHome)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	destination := filepath.Join(dataHome, linuxDetectorExecutable)
	desktopEntry, err := linuxDesktopEntry(destination)
	if err != nil {
		return err
	}
	entry := filepath.Join("applications", detectorEntry)
	info, err := root.Lstat(entry)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	owned := err == nil
	if owned {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("cannot verify the PC Detector desktop entry")
		}
		file, err := root.Open(entry)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(file, int64(len(desktopEntry))+1))
		file.Close()
		if err != nil {
			return err
		}
		if string(data) != desktopEntry {
			return fmt.Errorf("the PC Detector desktop entry was changed")
		}
	} else {
		// The installed executable can finish removal after its desktop entry has gone.
		source, err := os.Executable()
		if err != nil {
			return err
		}
		owned = runningFrom(source, destination)
	}
	if err := removeDetectorFile(root, linuxDetectorExecutable, owned); err != nil {
		return err
	}
	// A missing desktop entry is ignored by MIME lookup. Leave other user defaults intact.
	return removeDetectorFile(root, entry, owned)
}
