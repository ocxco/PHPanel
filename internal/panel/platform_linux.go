//go:build linux

package panel

import (
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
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

func cliHelperName() string               { return "phpanel-cli" }
func serviceHelperName() string           { return "phpanel-service" }
func phpCLIName() string                  { return "php" }
func commandEntryName(name string) string { return name }
func mysqlAdminName() string              { return "mysqladmin" }

func phpModuleFilename(name string) string { return name + ".so" }
func isPHPModuleFilename(name string) bool { return filepath.Ext(name) == ".so" }
func extensionFormatSupported(format string) bool {
	return format == "so" || format == "zip"
}
func phpExtensionSourceLabel() string { return "随包 / 本地扩展" }

func phpExtensionDirectory(p InstalledPackage) string {
	return filepath.Join(filepath.Dir(p.Executable), "ext")
}

func phpExtensionDirSetting(p InstalledPackage) string {
	return filepath.ToSlash(phpExtensionDirectory(p))
}

func linuxELFMachine(bits int) (elf.Machine, error) {
	if bits == 32 {
		switch runtime.GOARCH {
		case "386":
			return elf.EM_386, nil
		default:
			return 0, fmt.Errorf("当前 Linux 构建不支持 32 位扩展")
		}
	}
	switch runtime.GOARCH {
	case "amd64":
		return elf.EM_X86_64, nil
	case "arm64":
		return elf.EM_AARCH64, nil
	default:
		return 0, fmt.Errorf("当前 Linux 架构 %s 不受支持", runtime.GOARCH)
	}
}

func validateRuntimeBinary(path, _ string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s 不是普通 Linux 程序文件", filepath.Base(path))
	}
	if info.Mode().Perm()&0111 == 0 {
		if err := os.Chmod(path, info.Mode().Perm()|0755); err != nil {
			return fmt.Errorf("无法设置 %s 的可执行权限: %w", filepath.Base(path), err)
		}
	}
	binary, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("%s 不是有效的 Linux ELF 可执行文件", filepath.Base(path))
	}
	defer binary.Close()
	if binary.Type != elf.ET_EXEC && binary.Type != elf.ET_DYN {
		return fmt.Errorf("%s 不是可执行的 Linux ELF 文件", filepath.Base(path))
	}
	want, err := linuxELFMachine(64)
	if err != nil {
		return err
	}
	if binary.Machine != want {
		return fmt.Errorf("%s 的 ELF 架构与当前 Linux 系统不匹配", filepath.Base(path))
	}
	return nil
}

func validatePHPModuleBinary(path string, bits int) error {
	binary, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("扩展不是有效的 Linux ELF 共享库: %w", err)
	}
	defer binary.Close()
	if binary.Type != elf.ET_DYN {
		return fmt.Errorf("扩展不是 Linux 共享库")
	}
	want, err := linuxELFMachine(bits)
	if err != nil {
		return err
	}
	if binary.Machine != want {
		return fmt.Errorf("扩展架构不兼容")
	}
	return nil
}

func prepareDetachedCommand(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = false
	cmd.SysProcAttr.Setsid = true
}

func phpSearchExecutableNames() []string {
	return []string{"php", "composer"}
}

func windowsUnicodePathError(string) error { return nil }
