//go:build windows

package updater

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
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

func waitForPanelExit(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("原面板进程参数无效")
	}
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// A process that already exited is safe to continue past.
		if err == windows.ERROR_INVALID_PARAMETER {
			return nil
		}
		return err
	}
	defer windows.CloseHandle(process)
	status, err := windows.WaitForSingleObject(process, 120000)
	if err != nil {
		return err
	}
	if status == uint32(windows.WAIT_TIMEOUT) {
		return fmt.Errorf("等待原面板退出超时，已取消更新")
	}
	return nil
}

func hiddenCommand(exe string, args ...string) *exec.Cmd {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	return cmd
}

func launchPanel(installDir, root string) error {
	exe := filepath.Join(installDir, "PHPanel.exe")
	if info, err := os.Stat(exe); err != nil || info.IsDir() {
		return fmt.Errorf("更新后的 PHPanel.exe 不存在")
	}
	cmd := hiddenCommand(exe, "--phpanel-data-root="+root)
	cmd.Dir = installDir
	return cmd.Start()
}

func installSetup(ctx context.Context, req ApplyRequest) error {
	cmd := exec.CommandContext(ctx, req.AssetPath, "/S", "/D="+req.InstallDir)
	cmd.Dir = filepath.Dir(req.AssetPath)
	cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: true}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("运行更新安装程序失败: %w", err)
	}
	return nil
}

func extractPortable(asset, installDir string) (string, error) {
	archive, err := zip.OpenReader(asset)
	if err != nil {
		return "", fmt.Errorf("打开便携版更新包失败: %w", err)
	}
	defer archive.Close()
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
	wanted := map[string]bool{"PHPanel.exe": false, "phpanel-cli.exe": false, "phpanel-service.exe": false}
	var total int64
	for _, entry := range archive.File {
		name := strings.ReplaceAll(entry.Name, "\\", "/")
		parts := strings.Split(name, "/")
		if len(parts) != 2 {
			continue
		}
		base := parts[1]
		if _, ok := wanted[base]; !ok {
			continue
		}
		if entry.FileInfo().IsDir() || entry.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if entry.UncompressedSize64 > uint64(MaxUpdateSize) {
			return "", fmt.Errorf("便携版更新文件过大")
		}
		reader, err := entry.Open()
		if err != nil {
			return "", err
		}
		target := filepath.Join(stage, base)
		file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if err != nil {
			reader.Close()
			return "", err
		}
		n, copyErr := io.Copy(file, io.LimitReader(reader, MaxUpdateSize-total+1))
		total += n
		reader.Close()
		closeErr := file.Close()
		if copyErr != nil || closeErr != nil {
			return "", fmt.Errorf("解压便携版更新失败: %v %v", copyErr, closeErr)
		}
		if total > MaxUpdateSize {
			return "", fmt.Errorf("便携版更新解压后过大")
		}
		wanted[base] = true
	}
	for name, found := range wanted {
		if !found {
			return "", fmt.Errorf("便携版更新包缺少 %s", name)
		}
	}
	success = true
	return stage, nil
}

func replacePortable(stage, installDir string) error {
	names := []string{"PHPanel.exe", "phpanel-cli.exe", "phpanel-service.exe"}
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

// Apply waits for the running app to close, installs the verified package, and relaunches PHPanel.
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
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			if req.Mode == ModeInstalled {
				installErr = installSetup(ctx, req)
			} else {
				var stage string
				stage, installErr = extractPortable(req.AssetPath, req.InstallDir)
				if installErr == nil {
					installErr = replacePortable(stage, req.InstallDir)
					_ = os.RemoveAll(stage)
				}
			}
			cancel()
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
