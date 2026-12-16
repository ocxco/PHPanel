//go:build linux

package panel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type linuxServices struct {
	root   string
	helper string
	run    func(context.Context, string, ...string) (string, error)
}

func newSystemServiceBackend(root string) systemServiceBackend {
	helper, _ := serviceHelperPath()
	return &linuxServices{root: root, helper: helper, run: runSystemctl}
}

func systemctlEnv() []string {
	env := os.Environ()
	hasRuntime := false
	for _, item := range env {
		if strings.HasPrefix(item, "XDG_RUNTIME_DIR=") {
			hasRuntime = true
			break
		}
	}
	if !hasRuntime {
		dir := filepath.Join("/run/user", strconv.Itoa(os.Getuid()))
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			env = append(env, "XDG_RUNTIME_DIR="+dir)
		}
	}
	return env
}

func runSystemctl(ctx context.Context, name string, args ...string) (string, error) {
	argv := append([]string{"--user", "--no-pager", "--no-ask-password", name}, args...)
	cmd := exec.CommandContext(ctx, "systemctl", argv...)
	cmd.Env = systemctlEnv()
	output, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(output))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return text, fmt.Errorf("%s", text)
	}
	return text, nil
}

func linuxUnitDirectory() (string, error) {
	config, err := linuxConfigHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "systemd", "user"), nil
}

func (b *linuxServices) unitName(i Instance) string {
	return systemServiceName(b.root, i) + ".service"
}

func (b *linuxServices) unitPath(i Instance) (string, error) {
	dir, err := linuxUnitDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, b.unitName(i)), nil
}

func systemdEscapeArg(value string) string {
	value = strings.ReplaceAll(value, "%", "%%")
	value = strings.ReplaceAll(value, "$", "$$")
	if value != "" && !strings.ContainsAny(value, " \t\n\"'\\") {
		return value
	}
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "\"", "\\\"")
	return "\"" + value + "\""
}

func linuxServiceArgs(root, helper string, i Instance) []string {
	return []string{helper, "--root", root, "--instance", i.ID, "--name", systemServiceName(root, i)}
}

func linuxServiceExecStart(root, helper string, i Instance) string {
	args := linuxServiceArgs(root, helper, i)
	quoted := make([]string, len(args))
	for n, arg := range args {
		quoted[n] = systemdEscapeArg(arg)
	}
	return "ExecStart=" + strings.Join(quoted, " ")
}

func linuxServiceUnit(root, helper string, i Instance) string {
	return fmt.Sprintf(`# Managed by PHPanel.
[Unit]
Description=PHPanel - %s %s (%s)
After=network.target

[Service]
Type=simple
%s
Restart=no
KillMode=control-group
TimeoutStopSec=35

[Install]
WantedBy=default.target
`, i.Name, i.Version, i.Component, linuxServiceExecStart(root, helper, i))
}

func (b *linuxServices) verifyUnit(i Instance) (string, error) {
	path, err := b.unitPath(i)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return path, err
	}
	if !info.Mode().IsRegular() {
		return path, fmt.Errorf("systemd 服务文件不是普通文件")
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return path, err
	}
	expected := linuxServiceExecStart(b.root, b.helper, i)
	found := false
	for _, line := range strings.Split(string(body), "\n") {
		if strings.TrimSpace(line) == expected {
			found = true
			break
		}
	}
	if !found {
		return path, fmt.Errorf("systemd 服务命令或软件位置已变化，拒绝控制；请注销后重新注册")
	}
	return path, nil
}

func parseSystemctlProperties(text string) map[string]string {
	values := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok {
			values[key] = value
		}
	}
	return values
}

func (b *linuxServices) show(i Instance) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	output, err := b.run(ctx, "show", "--property=LoadState", "--property=ActiveState", "--property=SubState", "--property=MainPID", "--property=UnitFileState", b.unitName(i))
	if err != nil {
		return nil, fmt.Errorf("无法查询 systemd 用户服务: %w", err)
	}
	return parseSystemctlProperties(output), nil
}

func (b *linuxServices) Query(i Instance) (systemServiceStatus, error) {
	_, err := b.verifyUnit(i)
	if os.IsNotExist(err) {
		return systemServiceStatus{}, nil
	}
	if err != nil {
		return systemServiceStatus{Exists: true}, err
	}
	props, err := b.show(i)
	if err != nil {
		return systemServiceStatus{Exists: true}, err
	}
	if props["LoadState"] == "not-found" {
		return systemServiceStatus{Exists: true}, fmt.Errorf("systemd 服务文件尚未加载，请执行 systemctl --user daemon-reload 或重新注册")
	}
	result := systemServiceStatus{Exists: true, AutoStart: props["UnitFileState"] == "enabled" || props["UnitFileState"] == "enabled-runtime"}
	if pid, convErr := strconv.Atoi(props["MainPID"]); convErr == nil {
		result.PID = pid
	}
	switch props["ActiveState"] {
	case "active", "reloading":
		result.Status = "running"
	case "activating":
		result.Status = "starting"
	case "deactivating":
		result.Status = "stopping"
	case "inactive":
		result.Status, result.PID = "stopped", 0
		if props["SubState"] == "failed" || props["Result"] == "exit-code" || props["Result"] == "signal" {
			result.Error = "systemd 服务上次运行失败，请查看实例日志和 journalctl --user -u " + b.unitName(i)
		}
	case "failed":
		// Match the Windows backend's stopped-with-exit-error semantics so the
		// user can start the service again or unregister it after a failure.
		result.Status, result.PID = "stopped", 0
		result.Error = "systemd 服务上次运行失败，请查看实例日志和 journalctl --user -u " + b.unitName(i)
	default:
		result.Status, result.PID = "error", 0
		result.Error = "systemd 服务处于未知状态"
	}
	return result, nil
}

func (b *linuxServices) reload() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err := b.run(ctx, "daemon-reload")
	return err
}

func (b *linuxServices) Install(i Instance, auto bool) error {
	info, err := os.Stat(b.helper)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return fmt.Errorf("缺少可执行的系统服务托管程序 %s，请使用完整构建包", serviceHelperName())
	}
	path, err := b.unitPath(i)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("同名 systemd 服务文件已存在，请先清理: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	body := []byte(linuxServiceUnit(b.root, b.helper, i))
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, body, 0644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	rollback := func(cause error) error {
		_ = os.Remove(path)
		_ = b.reload()
		return cause
	}
	if err := b.reload(); err != nil {
		return rollback(fmt.Errorf("重新加载 systemd 用户服务失败: %w", err))
	}
	if auto {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := b.run(ctx, "enable", b.unitName(i)); err != nil {
			return rollback(fmt.Errorf("启用开机启动失败: %w", err))
		}
	}
	return nil
}

func (b *linuxServices) SetAutoStart(i Instance, enabled bool) error {
	if _, err := b.verifyUnit(i); err != nil {
		return err
	}
	action := "disable"
	if enabled {
		action = "enable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := b.run(ctx, action, b.unitName(i)); err != nil {
		return fmt.Errorf("更新 systemd 开机启动失败: %w", err)
	}
	return nil
}

func (b *linuxServices) Remove(i Instance) error {
	path, err := b.verifyUnit(i)
	if err != nil {
		return err
	}
	status, err := b.Query(i)
	if err != nil {
		return err
	}
	if status.Status != "stopped" && status.Status != "error" {
		return fmt.Errorf("请先停止系统服务再注销")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, _ = b.run(ctx, "disable", b.unitName(i))
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return b.reload()
}

func (b *linuxServices) waitFor(i Instance, states map[string]bool, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		props, err := b.show(i)
		if err != nil {
			return err
		}
		state := props["ActiveState"]
		if states[state] {
			return nil
		}
		if states["active"] && state == "failed" {
			return fmt.Errorf("systemd 服务启动失败，请查看实例日志和 journalctl --user -u %s", b.unitName(i))
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("等待 systemd 服务状态超时，请稍后刷新或查看实例日志")
}

func (b *linuxServices) Start(i Instance) error {
	if _, err := b.verifyUnit(i); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := b.run(ctx, "start", b.unitName(i)); err != nil {
		return fmt.Errorf("启动 systemd 服务失败: %w", err)
	}
	return b.waitFor(i, map[string]bool{"active": true}, 160*time.Second)
}

func (b *linuxServices) Stop(i Instance) error {
	if _, err := b.verifyUnit(i); err != nil {
		return err
	}
	props, err := b.show(i)
	if err != nil {
		return err
	}
	if props["ActiveState"] == "inactive" || props["ActiveState"] == "failed" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := b.run(ctx, "stop", b.unitName(i)); err != nil {
		return fmt.Errorf("停止 systemd 服务失败: %w", err)
	}
	return b.waitFor(i, map[string]bool{"inactive": true, "failed": true}, 40*time.Second)
}

func (b *linuxServices) ReloadNginx(i Instance) error {
	if _, err := b.verifyUnit(i); err != nil {
		return err
	}
	return requestNginxReload(b.root, i)
}

func RunSystemServiceHost(root, instanceID, name string) error {
	m, instance, err := loadServiceHost(root, instanceID, name)
	if err != nil {
		return err
	}
	started := make(chan error, 1)
	go func() {
		if instance.Component == "nginx" {
			started <- m.startNginxLinked(instance.ID)
			return
		}
		started <- m.startInstance(instance.ID, false)
	}()
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(signals)
	select {
	case err := <-started:
		if err != nil {
			_ = appendServiceHostLog(instance, err)
			m.Close()
			return err
		}
	case sig := <-signals:
		_ = appendServiceHostLog(instance, fmt.Errorf("启动期间收到信号 %s", sig))
		m.Close()
		return nil
	}
	m.mu.Lock()
	proc := m.processes[instance.ID]
	m.mu.Unlock()
	if proc == nil {
		err := errors.New("实例启动后退出")
		_ = appendServiceHostLog(instance, err)
		m.Close()
		return err
	}
	select {
	case <-proc.done:
		err := errors.New("实例进程退出，请查看 console.log")
		_ = appendServiceHostLog(instance, err)
		m.Close()
		return err
	case sig := <-signals:
		_ = appendServiceHostLog(instance, fmt.Errorf("收到信号 %s，正在停止服务", sig))
		done := make(chan struct{})
		go func() {
			m.Close()
			if instance.Component == "nginx" {
				if err := m.stopLinkedPHP(instance.ID); err != nil {
					_ = appendServiceHostLog(instance, err)
				}
			}
			close(done)
		}()
		select {
		case <-done:
			return nil
		case <-time.After(32 * time.Second):
			return fmt.Errorf("服务停止超时")
		}
	}
}
