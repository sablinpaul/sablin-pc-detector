package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const macAppName = "Sablin PC Detector.app"
const macExecutable = "sablin-pc-detector"
const launchServicesRegister = "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"

func installedMacBundle() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("could not find the user Applications folder")
	}
	return filepath.Join(home, "Applications", macAppName), nil
}

func macBundlePath(executable string) (string, error) {
	binDir := filepath.Dir(executable)
	contents := filepath.Dir(binDir)
	bundle := filepath.Dir(contents)
	if filepath.Base(executable) != macExecutable || filepath.Base(binDir) != "MacOS" ||
		filepath.Base(contents) != "Contents" || !strings.EqualFold(filepath.Ext(bundle), ".app") {
		return "", fmt.Errorf("open %s from the macOS download", macAppName)
	}
	return bundle, nil
}

func checkMacBundle(bundle string) error {
	info, err := os.Lstat(bundle)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("PC Detector bundle is not an application directory")
	}
	contents := filepath.Join(bundle, "Contents")
	info, err = os.Lstat(contents)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("PC Detector bundle has an invalid Contents directory")
	}
	plist := filepath.Join(contents, "Info.plist")
	info, err = os.Lstat(plist)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("PC Detector bundle has an invalid Info.plist")
	}
	id, err := installCommand("/usr/libexec/PlistBuddy", "-c", "Print :CFBundleIdentifier",
		plist)
	if err != nil {
		return err
	}
	if id != detectorID {
		return fmt.Errorf("application at the PC Detector location belongs to another bundle")
	}
	return nil
}

func installMacBundle(source, destination string) error {
	if err := checkMacBundle(source); err != nil {
		return err
	}
	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	previous := false
	if err := checkMacBundle(destination); err == nil {
		previous = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	staging, err := os.MkdirTemp(parent, ".sablin-pc-install-*")
	if err != nil {
		return err
	}
	keepBackup := false
	defer func() {
		if !keepBackup {
			os.RemoveAll(staging)
		}
	}()
	stagedBundle := filepath.Join(staging, macAppName)
	backup := filepath.Join(staging, "previous.app")
	// Copy the complete bundle so signed content and macOS attributes stay intact.
	if _, err := installCommand("/usr/bin/ditto", source, stagedBundle); err != nil {
		return err
	}
	if previous {
		if err := os.Rename(destination, backup); err != nil {
			return err
		}
	}
	if err := os.Rename(stagedBundle, destination); err != nil {
		if previous {
			if rollbackErr := os.Rename(backup, destination); rollbackErr != nil {
				keepBackup = true
				return fmt.Errorf("%w; previous PC Detector app was kept at %s: %v", err, backup, rollbackErr)
			}
		}
		return err
	}
	return nil
}

func installAndRegisterMacBundle(source, destination string, register func(string) error) error {
	const plist = "Contents/Info.plist"
	executable := filepath.Join("Contents", "MacOS", macExecutable)
	alreadyInstalled := runningFrom(filepath.Join(source, executable), filepath.Join(destination, executable))
	if !alreadyInstalled && macBundleFilesMatch(source, destination, plist, executable) {
		alreadyInstalled = checkMacBundle(destination) == nil
	}
	if !alreadyInstalled {
		if err := installMacBundle(source, destination); err != nil {
			return fmt.Errorf("install PC Detector application: %w", err)
		}
	}
	return register(destination)
}

func macBundleFilesMatch(source, destination string, files ...string) bool {
	for _, file := range files {
		from := filepath.Join(source, file)
		to := filepath.Join(destination, file)
		fromInfo, fromErr := os.Lstat(from)
		toInfo, toErr := os.Lstat(to)
		if fromErr != nil || toErr != nil || !fromInfo.Mode().IsRegular() || !toInfo.Mode().IsRegular() ||
			fromInfo.Size() != toInfo.Size() {
			return false
		}
		fromData, fromErr := os.ReadFile(from)
		toData, toErr := os.ReadFile(to)
		if fromErr != nil || toErr != nil || !bytes.Equal(fromData, toData) {
			return false
		}
	}
	return true
}

func installDetector() error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("open the installer as your regular desktop user")
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	source, err := macBundlePath(executable)
	if err != nil {
		return err
	}
	destination, err := installedMacBundle()
	if err != nil {
		return err
	}
	return installAndRegisterMacBundle(source, destination, func(path string) error {
		if _, err := installCommand(launchServicesRegister, "-f", path); err != nil {
			return fmt.Errorf("register PC Detector link: %w", err)
		}
		return nil
	})
}

func uninstallDetector() error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("uninstall PC Detector as your regular desktop user")
	}
	bundle, err := installedMacBundle()
	if err != nil {
		return err
	}
	applications := filepath.Dir(bundle)
	parent, err := os.Lstat(applications)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !parent.IsDir() {
		return fmt.Errorf("the user Applications folder is not an application directory")
	}
	if err := checkMacBundle(bundle); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	// LaunchServices may have already dropped the registration. Removing the
	// verified bundle also leaves no installed executable for the link to start.
	_, _ = installCommand(launchServicesRegister, "-u", bundle)
	if err := os.RemoveAll(bundle); err != nil {
		return fmt.Errorf("remove PC Detector application: %w", err)
	}
	return nil
}
