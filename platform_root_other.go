//go:build !windows && !linux

package main

import "path/filepath"

func defaultDataRoot(executable string) (string, error) {
	return filepath.Abs(filepath.Dir(executable))
}

func platformSupportsElevation() bool { return false }

func platformLabel() string {
	return runtime.GOOS + " · " + runtime.GOARCH
}
func platformArchiveFilter() string { return "*.zip;*.tar.gz;*.tgz;*.tar.xz;*.txz;*.tar" }
func extensionImportFilter() string { return "*.so;*.zip" }
func extensionImportTitle() string  { return "导入 PHP 扩展或 ZIP" }
