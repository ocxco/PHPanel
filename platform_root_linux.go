//go:build linux

package main

import (
	"os"
	"path/filepath"
	"runtime"
)

func defaultDataRoot(executable string) (string, error) {
	dir := filepath.Dir(executable)
	if _, err := os.Stat(filepath.Join(dir, "installed.flag")); err != nil {
		return filepath.Abs(dir)
	}
	if value := os.Getenv("XDG_DATA_HOME"); value != "" && filepath.IsAbs(value) {
		return filepath.Join(value, "PHPanel"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "PHPanel"), nil
}

func platformSupportsElevation() bool { return false }

func platformLabel() string {
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	return "Linux · " + arch
}
func platformArchiveFilter() string { return "*.zip;*.tar.gz;*.tgz;*.tar.xz;*.txz;*.tar" }
func extensionImportFilter() string { return "*.so;*.zip" }
func extensionImportTitle() string  { return "导入 PHP 扩展 .so 或 ZIP" }
