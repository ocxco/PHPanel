//go:build windows && integration

package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitForPHPStatus(t *testing.T, backend phpRuntimeBackend, i Instance, matches func(phpRuntimeStatus) bool) phpRuntimeStatus {
	t.Helper()
	var status phpRuntimeStatus
	var err error
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); time.Sleep(25 * time.Millisecond) {
		status, err = backend.Query(i)
		if err == nil && matches(status) {
			return status
		}
	}
	t.Fatalf("unexpected PHP status: %+v, %v", status, err)
	return status
}

func killPHPWorker(t *testing.T, pid int) {
	t.Helper()
	if pid <= 0 {
		t.Fatal("missing PHP-CGI PID")
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	defer process.Release()
	if err := process.Kill(); err != nil {
		t.Fatal(err)
	}
}

func TestNativePHPWorkerRecovery(t *testing.T) {
	testNativePHPWorkerRecovery(t, true)
}

func TestNativeLocalPHPWorkerRecovery(t *testing.T) {
	testNativePHPWorkerRecovery(t, false)
}

func testNativePHPWorkerRecovery(t *testing.T, detached bool) {
	t.Helper()
	// Check that the managed worker overrides an inherited request limit.
	t.Setenv("PHP_FCGI_MAX_REQUESTS", "500")
	m := nativeManager(t)
	if detached {
		configureNativePHPBackend(t, m)
	} else {
		m.detachedPHP = false
	}
	p, i := genericPHPRuntime(t, m)
	if !detached {
		// The in-process manager can run the installed binary with isolated configuration.
		p.Executable = filepath.Join(os.Getenv("PHPANEL_NATIVE_PACKAGES_DIR"), "package-php"+p.Version, "php-cgi.exe")
		if err := m.change(func(s *State) error { s.Packages[0].Executable = p.Executable; return nil }); err != nil {
			t.Fatal(err)
		}
		// Avoid sharing Windows OPcache memory with any running instance of this binary.
		f, err := os.OpenFile(phpINIPath(i), os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, writeErr := f.WriteString("\nopcache.enable=0\n")
		if err := f.Close(); err != nil || writeErr != nil {
			t.Fatal(writeErr, err)
		}
	}
	backend := m.phpBackend()
	runningAfter := func(pid int) phpRuntimeStatus {
		return waitForPHPStatus(t, backend, i, func(s phpRuntimeStatus) bool {
			return s.Exists && s.Status == "running" && s.PID > 0 && s.PID != pid
		})
	}
	start := func() phpRuntimeStatus {
		if err := m.StartInstance(i.ID); err != nil {
			log, _ := m.ReadLog(i.ID)
			t.Fatalf("PHP start: %v\n%s", err, log)
		}
		return runningAfter(0)
	}
	initial := start()
	for n := 1; n <= 510; n++ {
		if _, err := backend.Diagnostic(i); err != nil {
			t.Fatalf("FastCGI request %d: %v", n, err)
		}
	}
	if after := runningAfter(0); after.PID != initial.PID {
		t.Fatalf("FastCGI request limit replaced PID %d with %d", initial.PID, after.PID)
	}

	killPHPWorker(t, initial.PID)
	replacement := runningAfter(initial.PID)
	if _, err := backend.Diagnostic(i); err != nil {
		t.Fatalf("replacement did not serve FastCGI on port %d: %v", i.Port, err)
	}
	killPHPWorker(t, replacement.PID)
	waitForPHPStatus(t, backend, i, func(s phpRuntimeStatus) bool { return s.Exists && s.Status == "starting" })
	if lease, err := acquireRuntimeLease(m.root, i); err == nil {
		lease.release()
		t.Fatal("runtime lease was released between PHP-CGI workers")
	}
	if err := m.StopInstance(i.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	if status, err := backend.Query(i); err != nil || status.Exists || status.Status == "error" {
		t.Fatalf("stop left PHP scheduled for recovery: %+v, %v", status, err)
	}
	if err := checkPort(i.Port); err != nil {
		t.Fatal(err)
	}

	worker := start()
	for range 3 {
		killPHPWorker(t, worker.PID)
		worker = runningAfter(worker.PID)
	}
	killPHPWorker(t, worker.PID)
	waitForPHPStatus(t, backend, i, func(s phpRuntimeStatus) bool { return !s.Exists })
	m.RefreshSystemServices()
	if current, _, err := m.lookupInstance(i.ID); err != nil || current.Status != "error" ||
		!strings.Contains(current.Error, "已尝试 3 次") || !strings.Contains(current.Error, "退出码") {
		t.Fatalf("panel did not retain recovery failure: %+v, %v", current, err)
	}
	start()
	if err := m.StopInstance(i.ID); err != nil {
		t.Fatal(err)
	}
}
