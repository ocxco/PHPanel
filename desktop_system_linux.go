//go:build linux

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type linuxStartupRegistry struct{}

func newStartupRegistry() startupRegistry { return linuxStartupRegistry{} }

func desktopExecArg(value string) string {
	value = strings.ReplaceAll(value, "%", "%%")
	if value != "" && !strings.ContainsAny(value, " \t\n\"'\\$`") {
		return value
	}
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "\"", "\\\"")
	value = strings.ReplaceAll(value, "`", "\\`")
	value = strings.ReplaceAll(value, "$", "\\$")
	return "\"" + value + "\""
}

func startupCommand(exe, root string) string {
	return desktopExecArg(exe) + " " + desktopExecArg(startupArgument) + " " + desktopExecArg(dataRootArgument+root)
}

func linuxAutostartPath() (string, error) {
	if value := os.Getenv("XDG_CONFIG_HOME"); value != "" && filepath.IsAbs(value) {
		return filepath.Join(value, "autostart", "PHPanel.desktop"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "autostart", "PHPanel.desktop"), nil
}

func (linuxStartupRegistry) Read() (autorunEntry, error) {
	path, err := linuxAutostartPath()
	if err != nil {
		return autorunEntry{}, err
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return autorunEntry{}, nil
	}
	if err != nil {
		return autorunEntry{}, err
	}
	if !info.Mode().IsRegular() {
		return autorunEntry{}, fmt.Errorf("开机启动项不是普通文件")
	}
	file, err := os.Open(path)
	if err != nil {
		return autorunEntry{}, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "Exec=") {
			return autorunEntry{Exists: true, Value: strings.TrimPrefix(line, "Exec="), Kind: 1}, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return autorunEntry{}, err
	}
	return autorunEntry{Exists: true}, nil
}

func (linuxStartupRegistry) Write(entry autorunEntry) error {
	path, err := linuxAutostartPath()
	if err != nil {
		return err
	}
	if !entry.Exists {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	body := fmt.Sprintf("[Desktop Entry]\nType=Application\nVersion=1.0\nName=PHPanel\nComment=PHPanel local development environment\nExec=%s\nTerminal=false\nX-GNOME-Autostart-enabled=true\nX-PHPanel-Managed=true\n", entry.Value)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(body), 0644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func newTrayIcon(func(), func()) (trayIcon, error) {
	return nil, fmt.Errorf("当前 Linux 桌面未启用系统托盘，关闭窗口时将退出程序")
}
