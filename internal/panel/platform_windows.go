//go:build windows

package panel

import (
	"debug/pe"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
)

const extensionBinaryFormat = "dll"

func runtimeExecutableName(component string) string {
	switch component {
	case "php":
		return "php-cgi.exe"
	case "nginx":
		return "nginx.exe"
	case "mysql":
		return "mysqld.exe"
	case "redis":
		return "redis-server.exe"
	}
	return ""
}

func cliHelperName() string               { return "phpanel-cli.exe" }
func serviceHelperName() string           { return "phpanel-service.exe" }
func phpCLIName() string                  { return "php.exe" }
func commandEntryName(name string) string { return name + ".exe" }
func mysqlAdminName() string              { return "mysqladmin.exe" }

func phpModuleFilename(name string) string { return "php_" + name + ".dll" }
func isPHPModuleFilename(name string) bool { return filepath.Ext(name) == ".dll" }
func extensionFormatSupported(format string) bool {
	return format == "dll" || format == "zip"
}
func phpExtensionSourceLabel() string { return "随包 / 本地 DLL" }

func phpExtensionDirectory(p InstalledPackage) string {
	return filepath.Join(filepath.Dir(p.Executable), "ext")
}

// Windows PHP packages conventionally resolve extension_dir relative to the
// process working directory (the package root for managed runtimes).
func phpExtensionDirSetting(InstalledPackage) string { return "ext" }

func validateRuntimeBinary(path, component string) error {
	name := runtimeExecutableName(component)
	binary, err := pe.Open(path)
	if err != nil {
		return fmt.Errorf("%s 不是有效的 Windows 可执行文件", filepath.Base(path))
	}
	defer binary.Close()
	if binary.Machine != pe.IMAGE_FILE_MACHINE_AMD64 && !(component == "nginx" && binary.Machine == pe.IMAGE_FILE_MACHINE_I386) {
		return fmt.Errorf("当前安装包架构不受支持，Windows 版本需要 x64 程序（%s）", name)
	}
	return nil
}

func validatePHPModuleBinary(path string, bits int) error {
	binary, err := pe.Open(path)
	if err != nil {
		return fmt.Errorf("扩展不是有效的 Windows DLL: %w", err)
	}
	defer binary.Close()
	machine := binary.Machine
	if binary.Characteristics&pe.IMAGE_FILE_DLL == 0 || bits == 64 && machine != pe.IMAGE_FILE_MACHINE_AMD64 || bits == 32 && machine != pe.IMAGE_FILE_MACHINE_I386 {
		return fmt.Errorf("扩展 DLL 架构不兼容")
	}
	return nil
}

func prepareDetachedCommand(*exec.Cmd) {}

func phpSearchExecutableNames() []string {
	return []string{"php.exe", "php.cmd", "php.bat", "composer.exe", "composer.cmd", "composer.bat"}
}

func windowsUnicodePathError(root string) error {
	for _, r := range root {
		if r > 127 {
			return errors.New("该 Windows 发行包的路径兼容性有限，请将 PHPANEL_DATA_DIR 设置为英文目录（可以包含空格），例如 D:\\PHPanelData")
		}
	}
	return nil
}
