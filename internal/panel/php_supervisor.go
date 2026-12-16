package panel

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const phpStableUptime = 30 * time.Second

func phpHostFailurePath(i Instance) string {
	return filepath.Join(i.Path, "logs", "php-host-error.txt")
}

func clearPHPHostFailure(i Instance) error {
	err := os.Remove(phpHostFailurePath(i))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (m *Manager) startManagedPHP(i Instance, p InstalledPackage, lease *runtimeLease) error {
	ctx, cancel := context.WithCancel(context.Background())
	proc := &managedProcess{done: make(chan struct{}), stopPHP: cancel}
	m.mu.Lock()
	if m.closing {
		m.mu.Unlock()
		cancel()
		lease.release()
		return fmt.Errorf("应用正在退出")
	}
	m.processes[i.ID] = proc
	m.mu.Unlock()

	started := make(chan error, 1)
	go m.supervisePHP(ctx, i, p, proc, lease, started)
	err := <-started
	if err != nil {
		<-proc.done
	}
	return err
}

// The supervisor owns the instance and its management pipe across child exits.
func (m *Manager) supervisePHP(ctx context.Context, i Instance, p InstalledPackage, proc *managedProcess, lease *runtimeLease, started chan<- error) {
	defer func() {
		proc.stopPHP()
		lease.release()
		m.mu.Lock()
		delete(m.processes, i.ID)
		close(proc.done)
		m.mu.Unlock()
	}()
	initialized := false
	var logfile *os.File
	var server runtimeServer
	err := func() error {
		if err := clearPHPHostFailure(i); err != nil {
			return err
		}
		status := phpRuntimeStatus{Status: "starting", Owner: m.phpHostOwner, Run: m.phpHostRun}
		if err := m.syncRemotePHP(i, status); err != nil {
			return err
		}
		var err error
		logfile, err = os.OpenFile(filepath.Join(i.Path, "logs", "console.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		server, err = servePHPRuntime(m, i, proc)
		if err != nil {
			return err
		}
		return m.runPHPWorkers(ctx, i, p, logfile, func() {
			initialized = true
			started <- nil
		})
	}()
	if ctx.Err() != nil {
		_ = m.syncRemotePHP(i, phpRuntimeStatus{Status: "stopped"})
	} else {
		if logfile != nil {
			fmt.Fprintf(logfile, "%s %v\n", timestamp(), err)
		}
		if initialized && m.serviceHost {
			// The desktop still needs the final error after this host closes its pipe.
			if saveErr := atomicConfigWrite(phpHostFailurePath(i), []byte(err.Error())); saveErr != nil {
				fmt.Fprintf(logfile, "%s 保存 PHP 恢复失败状态: %v\n", timestamp(), saveErr)
			}
		}
		_ = m.setInstance(i.ID, "error", err.Error(), 0)
	}
	if server != nil {
		_ = server.Close()
	}
	if logfile != nil {
		_ = logfile.Close()
	}
	if !initialized {
		started <- err
	}
}

func (m *Manager) runPHPWorkers(ctx context.Context, i Instance, p InstalledPackage, logfile *os.File, firstReady func()) error {
	delays := [...]time.Duration{0, time.Second, 2 * time.Second}
	restarts := 0
	served := false
	for ctx.Err() == nil {
		var readyAt time.Time
		err := runPHPWorker(ctx, i, p, logfile, func(pid int) error {
			if err := m.setInstance(i.ID, "running", "", pid); err != nil {
				return err
			}
			readyAt = time.Now()
			if !served {
				served = true
				firstReady()
			} else {
				fmt.Fprintf(logfile, "%s PHP-CGI 已恢复，PID %d\n", timestamp(), pid)
			}
			return nil
		})
		if !served || ctx.Err() != nil {
			return err
		}
		if !readyAt.IsZero() && time.Since(readyAt) >= phpStableUptime {
			restarts = 0
		}
		if restarts == len(delays) {
			return fmt.Errorf("PHP-CGI 连续恢复失败（已尝试 %d 次）: %w；请查看日志", restarts, err)
		}
		delay := delays[restarts]
		restarts++
		fmt.Fprintf(logfile, "%s %v，%v 后尝试恢复 PHP-CGI（%d/%d）\n", timestamp(), err, delay, restarts, len(delays))
		_ = m.setInstance(i.ID, "starting", "", 0)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return ctx.Err()
}

func runPHPWorker(ctx context.Context, i Instance, p InstalledPackage, logfile *os.File, ready func(int) error) error {
	if err := checkPort(i.Port); err != nil {
		return err
	}
	address := fmt.Sprintf("127.0.0.1:%d", i.Port)
	ini, scan := phpINIPath(i), phpConfDPath(i)
	cmd := exec.Command(p.Executable, "-c", nativePath(ini), "-b", address)
	cmd.Dir = nativePath(i.Path)
	cmd.Env = append(phpEnvironment(ini, scan, phpLibraryDirs(ini, scan)...), "PHP_FCGI_MAX_REQUESTS=0")
	cmd.Stdout, cmd.Stderr = logfile, logfile
	hideWindow(cmd)
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("PHP-CGI 启动失败（检查 VC++ 运行库和日志）: %w", err)
	}
	guard, err := guardProcess(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	defer func() {
		select {
		case <-exited:
		default:
			_ = guard.kill()
		}
		guard.close()
		<-exited
	}()
	if err := waitPHPWorkerReady(ctx, address, exited); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-exited:
		return fmt.Errorf("PHP-CGI 在监听前退出（退出码 %d）", cmd.ProcessState.ExitCode())
	default:
	}
	if err := ready(cmd.Process.Pid); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-exited:
		return fmt.Errorf("PHP-CGI 退出（退出码 %d）", cmd.ProcessState.ExitCode())
	}
}

func waitPHPWorkerReady(ctx context.Context, address string, exited <-chan struct{}) error {
	startup, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	dialer := net.Dialer{Timeout: 300 * time.Millisecond}
	for {
		conn, err := dialer.DialContext(startup, "tcp", address)
		if err == nil {
			_ = conn.Close()
		}
		select {
		case <-exited:
			// The caller has the process state and reports its exit code.
			return nil
		case <-startup.Done():
			if err := ctx.Err(); err != nil {
				return err
			}
			return fmt.Errorf("PHP-CGI 未在 25 秒内监听端口，请查看日志")
		case <-time.After(150 * time.Millisecond):
			if err == nil {
				return nil
			}
		}
	}
}
