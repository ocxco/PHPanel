package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"phpanel/internal/updater"
)

const updateInterval = 6 * time.Hour

type updateSnapshot struct {
	Status    updater.Status  `json:"status"`
	Release   updater.Release `json:"release"`
	AssetPath string          `json:"assetPath,omitempty"`
}

type appUpdateController struct {
	mu          sync.Mutex
	op          sync.Mutex
	root        string
	installDir  string
	mode        string
	current     string
	statePath   string
	resultPath  string
	client      *http.Client
	fetcher     updater.Fetcher
	status      updater.Status
	release     updater.Release
	assetPath   string
	autoEnabled func() bool
	emit        func()
	cancel      context.CancelFunc
}

func (a *App) startAppUpdates(parent context.Context) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	controller := newAppUpdateController(filepath.Dir(exe), a.manager, a.manager.Snapshot().Root, currentAppVersion())
	controller.autoEnabled = func() bool { return a.manager.Snapshot().Settings.AutoUpdate }
	controller.emit = func() { wailsruntime.EventsEmit(a.ctx, "app-update:changed") }
	controller.cancel = cancel
	a.updates = controller
	go controller.run(ctx)
}

func (a *App) stopAppUpdates() {
	if a.updates != nil && a.updates.cancel != nil {
		a.updates.cancel()
	}
}

func newAppUpdateController(installDir string, manager interface{ HTTPClient() *http.Client }, root, current string) *appUpdateController {
	mode := updater.ModeDevelopment
	if _, err := os.Stat(filepath.Join(installDir, "portable.flag")); err == nil {
		mode = updater.ModePortable
	} else if _, err := os.Stat(filepath.Join(installDir, "uninstall.exe")); err == nil {
		mode = updater.ModeInstalled
	}
	client := manager.HTTPClient()
	statePath := filepath.Join(root, "state", "app-update.json")
	controller := &appUpdateController{
		root: root, installDir: installDir, mode: mode, current: current, client: client,
		statePath: statePath, resultPath: filepath.Join(root, "state", "app-update-result.json"),
		fetcher: updater.Fetcher{Client: client, CurrentVersion: current, Mode: mode},
	}
	controller.status = updater.Status{CurrentVersion: current, Mode: mode, State: "idle", CanInstall: runtime.GOOS == "windows" && mode != updater.ModeDevelopment}
	controller.load()
	return controller
}

func (u *appUpdateController) load() {
	body, err := os.ReadFile(u.statePath)
	if err == nil {
		var saved updateSnapshot
		if json.Unmarshal(body, &saved) == nil && saved.Status.CurrentVersion != "" {
			saved.Status.CurrentVersion = u.current
			saved.Status.Mode = u.mode
			saved.Status.CanInstall = runtime.GOOS == "windows" && u.mode != updater.ModeDevelopment
			u.status, u.release, u.assetPath = saved.Status, saved.Release, saved.AssetPath
			savedVersion := u.status.LatestVersion
			if savedVersion != "" {
				if newer, compareErr := updater.IsNewer(savedVersion, u.current); compareErr == nil && !newer && (u.status.State == "ready" || u.status.State == "installing" || u.status.State == "downloading") {
					u.status.State, u.status.UpdateAvailable, u.status.Error, u.status.InstallReady = "up_to_date", false, "", false
					u.release, u.assetPath = updater.Release{}, ""
				}
			}
			if u.status.State == "checking" || u.status.State == "downloading" {
				u.status.State = "idle"
				u.status.UpdateAvailable = false
			}
			if u.status.State == "ready" {
				if _, err := updater.FileDigest(u.assetPath, u.release.SHA256); err != nil {
					u.status.State, u.status.Error, u.status.InstallReady = "available", "已下载的更新文件不完整，请重新下载", false
					u.assetPath = ""
				} else {
					u.status.InstallReady = true
				}
			}
		}
	}
	// Result is written by the temporary updater after the previous process exits.
	if body, err := os.ReadFile(u.resultPath); err == nil {
		_ = os.Remove(u.resultPath)
		var result updater.UpdateResult
		if json.Unmarshal(body, &result) == nil {
			u.status.CheckedAt = result.At
			if result.Success && result.Version == u.current {
				u.status.State, u.status.UpdateAvailable, u.status.Error, u.status.InstallReady = "up_to_date", false, "", false
				u.status.LatestVersion = result.Version
				u.release, u.assetPath = updater.Release{}, ""
			} else if !result.Success && result.Error != "" {
				u.status.State, u.status.Error, u.status.UpdateAvailable = "error", "自动更新失败："+result.Error, true
				if _, digestErr := updater.FileDigest(u.assetPath, u.release.SHA256); digestErr == nil {
					u.status.InstallReady = true
				} else {
					u.status.InstallReady = false
				}
			}
		}
	}
	_ = u.persist()
}

func (u *appUpdateController) persist() error {
	u.mu.Lock()
	snapshot := updateSnapshot{Status: u.status, Release: u.release, AssetPath: u.assetPath}
	u.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(u.statePath), 0700); err != nil {
		return err
	}
	body, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	tmp := u.statePath + ".tmp"
	if err := os.WriteFile(tmp, body, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, u.statePath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (u *appUpdateController) Status() updater.Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status
}

func (u *appUpdateController) changed() {
	_ = u.persist()
	if u.emit != nil {
		u.emit()
	}
}

func (u *appUpdateController) Check(ctx context.Context, automatic bool) (updater.Status, error) {
	if !u.op.TryLock() {
		return u.Status(), nil
	}
	defer u.op.Unlock()
	if current := u.Status(); current.State == "ready" && current.InstallReady {
		return current, nil
	}
	u.mu.Lock()
	u.status.State, u.status.Error, u.status.InstallReady = "checking", "", false
	u.mu.Unlock()
	u.changed()
	release, found, err := u.fetcher.Latest(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return u.Status(), ctx.Err()
		}
		u.mu.Lock()
		u.status.State, u.status.Error = "error", "检查更新失败："+err.Error()
		u.mu.Unlock()
		u.changed()
		return u.Status(), err
	}
	now := updater.CheckedAt()
	u.mu.Lock()
	u.status.CheckedAt, u.status.Downloaded, u.status.Total = now, 0, 0
	if !found {
		u.status.State, u.status.UpdateAvailable, u.status.LatestVersion = "up_to_date", false, u.current
		u.status.ReleaseTitle, u.status.ReleaseNotes, u.status.ReleaseURL, u.status.PublishedAt, u.status.AssetName = "", "", "", "", ""
		u.status.Error = ""
		u.release, u.assetPath = updater.Release{}, ""
		u.mu.Unlock()
		u.changed()
		return u.Status(), nil
	}
	u.release = release
	u.assetPath = ""
	u.status.State, u.status.UpdateAvailable, u.status.LatestVersion = "available", true, release.Version
	u.status.ReleaseTitle, u.status.ReleaseNotes, u.status.ReleaseURL, u.status.PublishedAt = release.Title, release.Notes, release.URL, release.PublishedAt
	u.status.AssetName, u.status.Total, u.status.Error = release.AssetName, release.Size, ""
	auto := u.autoEnabled != nil && u.autoEnabled()
	canInstall := u.status.CanInstall
	u.mu.Unlock()
	u.changed()
	if automatic || auto {
		if !canInstall {
			u.mu.Lock()
			u.status.Error = "当前为开发运行方式，请在 GitHub 发行页下载更新包"
			u.mu.Unlock()
			u.changed()
			return u.Status(), nil
		}
		return u.download(ctx, release)
	}
	return u.Status(), nil
}

func (u *appUpdateController) Download(ctx context.Context) (updater.Status, error) {
	if !u.op.TryLock() {
		return u.Status(), fmt.Errorf("正在检查或下载更新，请稍候")
	}
	defer u.op.Unlock()
	u.mu.Lock()
	release := u.release
	canInstall := u.status.CanInstall
	ready := u.status.State == "ready"
	u.mu.Unlock()
	if ready {
		return u.Status(), nil
	}
	if release.Version == "" {
		return u.Status(), fmt.Errorf("没有可下载的更新，请先检查更新")
	}
	if !canInstall {
		return u.Status(), fmt.Errorf("当前为开发运行方式，请在 GitHub 发行页下载更新包")
	}
	return u.download(ctx, release)
}

func (u *appUpdateController) download(ctx context.Context, release updater.Release) (updater.Status, error) {
	u.mu.Lock()
	u.status.State, u.status.Downloaded, u.status.Total, u.status.Error, u.status.InstallReady = "downloading", 0, release.Size, "", false
	u.mu.Unlock()
	u.changed()
	dir := filepath.Join(u.root, "downloads", "app-updates", release.Version)
	path, err := updater.Download(ctx, u.client, release, dir, func(downloaded, total int64) {
		u.mu.Lock()
		u.status.Downloaded, u.status.Total = downloaded, total
		u.mu.Unlock()
		if u.emit != nil {
			u.emit()
		}
	})
	if err != nil {
		if ctx.Err() != nil {
			u.mu.Lock()
			u.status.State = "available"
			u.mu.Unlock()
			return u.Status(), ctx.Err()
		}
		u.mu.Lock()
		u.status.State, u.status.Error = "error", "下载更新失败："+err.Error()
		u.mu.Unlock()
		u.changed()
		return u.Status(), err
	}
	u.mu.Lock()
	u.assetPath, u.status.State, u.status.Downloaded, u.status.Total, u.status.Error, u.status.InstallReady = path, "ready", release.Size, release.Size, "", true
	u.mu.Unlock()
	u.changed()
	return u.Status(), nil
}

func copyUpdateHelper(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func (u *appUpdateController) Install() error {
	if !u.op.TryLock() {
		return fmt.Errorf("正在处理更新，请稍候")
	}
	defer u.op.Unlock()
	u.mu.Lock()
	status, release, asset := u.status, u.release, u.assetPath
	u.mu.Unlock()
	if !status.InstallReady || (status.State != "ready" && status.State != "error") || release.Version == "" || asset == "" {
		return fmt.Errorf("更新尚未下载完成")
	}
	if !status.CanInstall {
		return fmt.Errorf("当前为开发运行方式，请在 GitHub 发行页下载更新包")
	}
	if _, err := updater.FileDigest(asset, release.SHA256); err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	if err := os.MkdirAll(filepath.Join(cache, "PHPanel", "updater"), 0700); err != nil {
		return err
	}
	helperDir, err := os.MkdirTemp(filepath.Join(cache, "PHPanel", "updater"), "apply-")
	if err != nil {
		return err
	}
	helper := filepath.Join(helperDir, "phpanel-updater.exe")
	if err = copyUpdateHelper(filepath.Join(u.installDir, "phpanel-service.exe"), helper); err != nil {
		return fmt.Errorf("准备更新程序失败: %w", err)
	}
	args := []string{"--apply-update", "--parent-pid", fmt.Sprint(os.Getpid()), "--update-version", release.Version,
		"--update-mode", release.Kind, "--data-root", u.root, "--install-dir", u.installDir, "--update-asset", asset, "--update-name", release.AssetName, "--update-sha256", release.SHA256}
	cmd := exec.Command(helper, args...)
	if runtime.GOOS == "windows" {
		hideUpdateChild(cmd)
	}
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("启动更新程序失败: %w", err)
	}
	u.mu.Lock()
	u.status.State, u.status.Error = "installing", ""
	u.mu.Unlock()
	u.changed()
	return nil
}

func (u *appUpdateController) run(ctx context.Context) {
	check := func() {
		if u.autoEnabled == nil || !u.autoEnabled() {
			return
		}
		u.mu.Lock()
		state, checked := u.status.State, u.status.CheckedAt
		u.mu.Unlock()
		if state == "ready" || state == "installing" {
			return
		}
		if checked != "" {
			if at, err := time.Parse(time.RFC3339, checked); err == nil && time.Since(at) < updateInterval {
				return
			}
		}
		_, _ = u.Check(ctx, true)
	}
	initial := time.NewTimer(2500 * time.Millisecond)
	defer initial.Stop()
	select {
	case <-ctx.Done():
		return
	case <-initial.C:
		check()
	}
	ticker := time.NewTicker(updateInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			check()
		}
	}
}

func (a *App) GetAppUpdateStatus() (updater.Status, error) {
	if err := a.ready(); err != nil {
		return updater.Status{}, err
	}
	if a.updates == nil {
		return updater.Status{CurrentVersion: currentAppVersion(), State: "idle"}, nil
	}
	return a.updates.Status(), nil
}

func (a *App) CheckForUpdate() (updater.Status, error) {
	if err := a.ready(); err != nil {
		return updater.Status{}, err
	}
	if a.updates == nil {
		return updater.Status{}, fmt.Errorf("更新服务尚未初始化")
	}
	status, err := a.updates.Check(a.ctx, false)
	return status, err
}

func (a *App) DownloadAppUpdate() error {
	if err := a.ready(); err != nil {
		return err
	}
	if a.updates == nil {
		return fmt.Errorf("更新服务尚未初始化")
	}
	_, err := a.updates.Download(a.ctx)
	return err
}

func (a *App) InstallAppUpdate() error {
	if err := a.ready(); err != nil {
		return err
	}
	if a.updates == nil {
		return fmt.Errorf("更新服务尚未初始化")
	}
	if err := a.updates.Install(); err != nil {
		return err
	}
	a.desktop.exit()
	return nil
}

func (a *App) SetAutoUpdate(enabled bool) error {
	if err := a.ready(); err != nil {
		return err
	}
	if err := a.manager.SetAutoUpdate(enabled); err != nil {
		return err
	}
	if enabled && a.updates != nil {
		go func() { _, _ = a.updates.Check(a.ctx, true) }()
	}
	return nil
}

func (a *App) OpenProjectHome() {
	if a.ctx != nil {
		wailsruntime.BrowserOpenURL(a.ctx, updater.RepoURL)
	}
}
