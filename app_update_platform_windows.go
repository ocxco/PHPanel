//go:build windows

package main

import (
	"os"
	"path/filepath"

	"phpanel/internal/updater"
)

func detectUpdateMode(installDir string) string {
	if info, err := os.Stat(filepath.Join(installDir, "portable.flag")); err == nil && info.Mode().IsRegular() {
		return updater.ModePortable
	}
	if info, err := os.Stat(filepath.Join(installDir, "uninstall.exe")); err == nil && info.Mode().IsRegular() {
		return updater.ModeInstalled
	}
	return updater.ModeDevelopment
}

func updateCanInstall() bool          { return true }
func updateHelperFileName() string    { return "phpanel-updater.exe" }
func updateServiceBinaryName() string { return "phpanel-service.exe" }
