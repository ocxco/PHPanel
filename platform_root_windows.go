//go:build windows

package main

import (
	"path/filepath"
)

func defaultDataRoot(executable string) (string, error) {
	return filepath.Abs(filepath.Dir(executable))
}

func platformSupportsElevation() bool { return true }

func platformLabel() string         { return "Windows · x64" }
func platformArchiveFilter() string { return "*.zip" }
func extensionImportFilter() string { return "*.dll;*.zip" }
func extensionImportTitle() string  { return "导入 PHP 扩展 DLL 或 ZIP" }
