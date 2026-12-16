//go:build !windows && !linux

package main

import (
	"phpanel/internal/updater"
)

func detectUpdateMode(string) string  { return updater.ModeDevelopment }
func updateCanInstall() bool          { return false }
func updateHelperFileName() string    { return "phpanel-updater" }
func updateServiceBinaryName() string { return "phpanel-service" }
