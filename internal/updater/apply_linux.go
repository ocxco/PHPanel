//go:build linux

package updater

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func writeUpdateResult(root string, result UpdateResult) error {
	directory := filepath.Join(root, "state")
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	body, err := json.Marshal(result)
	if err != nil {
		return err
	}
	target := filepath.Join(directory, "app-update-result.json")
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, body, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

func linuxProcessRunning(pid int) bool {
	if pid <= 0 {
		return false
	}
	if state, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat")); err == nil {
		text := string(state)
		if end := strings.LastIndex(text, ")"); end >= 0 && end+2 < len(text) {
			if text[end+2] == 'Z' || text[end+2] == 'X' {
				return false
			}
		}
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func waitForPanelExit(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("原面板进程参数无效")
	}
	deadline := time.Now().Add(120 * time.Second)
	for time.Now().Before(deadline) {
		if !linuxProcessRunning(pid) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("等待原面板退出超时，已取消更新")
}

func detachedCommand(exe string, args ...string) *exec.Cmd {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

func launchPanel(installDir, root string) error {
	exe := filepath.Join(installDir, "PHPanel")
	info, err := os.Stat(exe)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return fmt.Errorf("更新后的 PHPanel 不存在或不可执行")
	}
	cmd := detachedCommand(exe, "--phpanel-data-root="+root)
	cmd.Dir = installDir
	return cmd.Start()
}

func extractLinuxUpdate(asset, installDir string) (string, error) {
	file, err := os.Open(asset)
	if err != nil {
		return "", fmt.Errorf("打开 Linux 更新包失败: %w", err)
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return "", fmt.Errorf("打开 Linux 更新包失败: %w", err)
	}
	defer gzipReader.Close()
	stage, err := os.MkdirTemp(installDir, ".phpanel-update-")
	if err != nil {
		return "", err
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(stage)
		}
	}()
	wanted := map[string]bool{"PHPanel": false, "phpanel-cli": false, "phpanel-service": false}
	reader := tar.NewReader(gzipReader)
	var total int64
	entries := 0
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("读取 Linux 更新包失败: %w", err)
		}
		entries++
		if entries > 256 {
			return "", fmt.Errorf("Linux 更新包包含过多条目")
		}
		clean := filepath.ToSlash(filepath.Clean(strings.ReplaceAll(header.Name, "\\", "/")))
		clean = strings.TrimPrefix(clean, "./")
		if clean == "." || clean == "" {
			continue
		}
		if strings.HasPrefix(clean, "/") || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
			continue
		}
		parts := strings.Split(clean, "/")
		if len(parts) > 2 {
			continue
		}
		base := parts[len(parts)-1]
		if _, ok := wanted[base]; !ok {
			continue
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			return "", fmt.Errorf("更新包中的 %s 不是普通文件", base)
		}
		if header.Size < 0 || header.Size > MaxUpdateSize || total > MaxUpdateSize-header.Size {
			return "", fmt.Errorf("Linux 更新文件过大")
		}
		total += header.Size
		target := filepath.Join(stage, base)
		output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if err != nil {
			return "", err
		}
		_, copyErr := io.Copy(output, io.LimitReader(reader, header.Size+1))
		closeErr := output.Close()
		if copyErr != nil {
			return "", fmt.Errorf("解压 Linux 更新失败: %w", copyErr)
		}
		if closeErr != nil {
			return "", closeErr
		}
		if err := os.Chmod(target, 0700); err != nil {
			return "", err
		}
		wanted[base] = true
	}
	for name, found := range wanted {
		if !found {
			return "", fmt.Errorf("Linux 更新包缺少 %s", name)
		}
	}
	success = true
	return stage, nil
}

func replacePortable(stage, installDir string) error {
	names := []string{"PHPanel", "phpanel-cli", "phpanel-service"}
	type move struct {
		target, backup    string
		hadOld, installed bool
	}
	moves := make([]move, 0, len(names))
	rollback := func() {
		for i := len(moves) - 1; i >= 0; i-- {
			m := moves[i]
			if m.installed {
				_ = os.Remove(m.target)
			}
			if m.hadOld {
				_ = os.Rename(m.backup, m.target)
			}
		}
	}
	for _, name := range names {
		m := move{target: filepath.Join(installDir, name), backup: filepath.Join(installDir, "."+name+".update-backup")}
		_ = os.Remove(m.backup)
		if _, err := os.Stat(m.target); err == nil {
			if err = os.Rename(m.target, m.backup); err != nil {
				rollback()
				return fmt.Errorf("暂存旧版 %s 失败: %w", name, err)
			}
			m.hadOld = true
		} else if !os.IsNotExist(err) {
			rollback()
			return err
		}
		moves = append(moves, m)
		if err := os.Rename(filepath.Join(stage, name), m.target); err != nil {
			rollback()
			return fmt.Errorf("替换 %s 失败: %w", name, err)
		}
		moves[len(moves)-1].installed = true
	}
	for _, m := range moves {
		if m.hadOld {
			_ = os.Remove(m.backup)
		}
	}
	return nil
}

// Apply waits for the running panel to close, replaces only the three program
// files from the verified Linux archive, and relaunches the new version.
func Apply(req ApplyRequest) error {
	if req.Version == "" || req.ParentPID <= 0 || !filepath.IsAbs(req.InstallDir) || !filepath.IsAbs(req.Root) || !filepath.IsAbs(req.AssetPath) {
		return fmt.Errorf("自动更新参数无效")
	}
	if req.Mode != ModeInstalled && req.Mode != ModePortable {
		return fmt.Errorf("此运行方式不支持自动安装更新，请从 GitHub 下载发行包")
	}
	if req.AssetName == "" || filepath.Base(req.AssetName) != req.AssetName {
		return fmt.Errorf("更新文件名无效")
	}
	parentErr := waitForPanelExit(req.ParentPID)
	result := UpdateResult{Version: req.Version, At: time.Now().Format(time.RFC3339)}
	var installErr error
	if parentErr == nil {
		if _, err := FileDigest(req.AssetPath, req.SHA256); err != nil {
			installErr = err
		} else {
			var stage string
			stage, installErr = extractLinuxUpdate(req.AssetPath, req.InstallDir)
			if installErr == nil {
				installErr = replacePortable(stage, req.InstallDir)
				_ = os.RemoveAll(stage)
			}
		}
	} else {
		installErr = parentErr
	}
	if installErr != nil {
		result.Error = installErr.Error()
		_ = writeUpdateResult(req.Root, result)
		if parentErr == nil {
			_ = launchPanel(req.InstallDir, req.Root)
		}
		return installErr
	}
	result.Success = true
	_ = writeUpdateResult(req.Root, result)
	_ = os.Remove(req.AssetPath)
	if err := launchPanel(req.InstallDir, req.Root); err != nil {
		result.Success = false
		result.Error = err.Error()
		_ = writeUpdateResult(req.Root, result)
		return err
	}
	return nil
}
