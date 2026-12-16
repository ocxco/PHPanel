//go:build !windows && !linux

package panel

import (
	"fmt"
	"os/exec"
	"path/filepath"
)

const extensionBinaryFormat = "so"

func runtimeExecutableName(component string) string {
	switch component {
	case "php":
		return "php-cgi"
	case "nginx":
		return "nginx"
	case "mysql":
		return "mysqld"
	case "redis":
		return "redis-server"
	}
	return ""
}

func cliHelperName() string                { return "phpanel-cli" }
func serviceHelperName() string            { return "phpanel-service" }
func phpCLIName() string                   { return "php" }
func commandEntryName(name string) string  { return name }
func mysqlAdminName() string               { return "mysqladmin" }
func phpModuleFilename(name string) string { return name + ".so" }
func isPHPModuleFilename(name string) bool { return filepath.Ext(name) == ".so" }
func extensionFormatSupported(string) bool { return false }
func phpExtensionSourceLabel() string      { return "随包 / 本地扩展" }
func phpExtensionDirectory(p InstalledPackage) string {
	return filepath.Join(filepath.Dir(p.Executable), "ext")
}
func phpExtensionDirSetting(p InstalledPackage) string {
	return filepath.ToSlash(phpExtensionDirectory(p))
}
func validateRuntimeBinary(string, string) error { return fmt.Errorf("当前操作系统不受支持") }
func validatePHPModuleBinary(string, int) error  { return fmt.Errorf("当前操作系统不受支持") }
func prepareDetachedCommand(*exec.Cmd)           {}
func phpSearchExecutableNames() []string         { return []string{"php", "composer"} }
func windowsUnicodePathError(string) error       { return nil }
