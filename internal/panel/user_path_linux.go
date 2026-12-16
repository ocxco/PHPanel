//go:build linux

package panel

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const phpPanelPathBlockBegin = "# >>> PHPanel PATH >>>"
const phpPanelPathBlockEnd = "# <<< PHPanel PATH <<<"

func linuxConfigHome() (string, error) {
	if value := os.Getenv("XDG_CONFIG_HOME"); value != "" && filepath.IsAbs(value) {
		return value, nil
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", fmt.Errorf("无法确定当前用户配置目录")
	}
	return filepath.Join(home, ".config"), nil
}

func phpPanelEnvFile() (string, error) {
	config, err := linuxConfigHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "php-anel", "env.sh"), nil
}

func shellSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func parseShellSingleQuote(value string) (string, bool) {
	if len(value) < 2 || value[0] != '\'' || value[len(value)-1] != '\'' {
		return "", false
	}
	return strings.ReplaceAll(value[1:len(value)-1], "'\\''", "'"), true
}

func readManagedLinuxPath() (string, error) {
	path, err := phpPanelEnvFile()
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("用户 PATH 配置文件不是普通文件")
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "export PATH=") {
			continue
		}
		value, ok := parseShellSingleQuote(strings.TrimPrefix(line, "export PATH="))
		if !ok {
			return "", fmt.Errorf("用户 PATH 配置文件格式无效")
		}
		return value, nil
	}
	return "", nil
}

func readUserAndSystemPath() (string, string, error) {
	user, err := readManagedLinuxPath()
	if err != nil {
		return "", "", err
	}
	system := os.Getenv("PATH")
	if user == "" {
		// The first save must preserve all directories from the current login
		// environment instead of replacing PATH with only PHPanel's cli folder.
		user = system
	}
	return user, system, nil
}

func upsertManagedShellBlock(path, block string) error {
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	mode := os.FileMode(0600)
	body := ""
	if err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s 不是普通文件", path)
		}
		mode = info.Mode().Perm()
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if len(raw) > 2<<20 {
			return fmt.Errorf("%s 过大，未修改", path)
		}
		body = string(raw)
	}
	begin := strings.Index(body, phpPanelPathBlockBegin)
	end := strings.Index(body, phpPanelPathBlockEnd)
	if begin >= 0 && end > begin {
		end += len(phpPanelPathBlockEnd)
		body = body[:begin] + block + body[end:]
	} else {
		if body != "" && !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
		body += block + "\n"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".php-anel-rc-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.WriteString(body); err == nil {
		err = tmp.Chmod(mode)
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, path)
}

func installLinuxPathHook(envFile string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	quoted := shellSingleQuote(envFile)
	block := phpPanelPathBlockBegin + "\nif [ -r " + quoted + " ]; then\n    . " + quoted + "\nfi\n" + phpPanelPathBlockEnd
	profiles := []string{filepath.Join(home, ".profile"), filepath.Join(home, ".bashrc")}
	zshrc := filepath.Join(home, ".zshrc")
	if _, statErr := os.Stat(zshrc); statErr == nil {
		profiles = append(profiles, zshrc)
	}
	for _, profile := range profiles {
		if err := upsertManagedShellBlock(profile, block); err != nil {
			return fmt.Errorf("更新 shell 启动文件 %s 失败: %w", profile, err)
		}
	}
	return nil
}

func writeUserPath(value string) error {
	if len(value) > 32768 || strings.ContainsAny(value, "\x00\r\n") {
		return fmt.Errorf("用户 PATH 无效或过长，无法添加命令入口")
	}
	path, err := phpPanelEnvFile()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("用户 PATH 配置文件不是普通文件")
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	body := "# Managed by PHPanel. Changes here are applied to new login shells.\nexport PATH=" + shellSingleQuote(value) + "\n"
	tmp, err := os.CreateTemp(dir, ".env-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.WriteString(body); err == nil {
		err = tmp.Chmod(0600)
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(name, path); err != nil {
		return err
	}
	return installLinuxPathHook(path)
}
