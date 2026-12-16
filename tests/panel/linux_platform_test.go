//go:build linux

package panel

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulikunitz/xz"
)

func linuxTarGzFixture(t *testing.T, files map[string][]byte) string {
	t.Helper()
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fixture.tar.gz")
	if err := os.WriteFile(path, buffer.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLinuxTarGzRuntimeImport(t *testing.T) {
	binaryPath, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(binaryPath)
	if err != nil {
		t.Fatal(err)
	}
	archive := linuxTarGzFixture(t, map[string][]byte{"bundle/nginx": binary})
	m := testManager(t)
	p, err := m.ImportArchive("nginx", "1.0", archive, "")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p.Executable)
	if err != nil || info.Mode().Perm()&0111 == 0 {
		t.Fatalf("imported ELF was not executable: %v", err)
	}
}

func TestLinuxXZArchiveExtraction(t *testing.T) {
	var tarBuffer bytes.Buffer
	tw := tar.NewWriter(&tarBuffer)
	body := []byte("from-xz")
	if err := tw.WriteHeader(&tar.Header{Name: "bundle/readme.txt", Mode: 0600, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	xw, err := xz.NewWriter(&archive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := xw.Write(tarBuffer.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := xw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fixture.tar.xz")
	if err := os.WriteFile(path, archive.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	if err := extractArchive(path, dest); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "bundle", "readme.txt"))
	if err != nil || string(got) != "from-xz" {
		t.Fatalf("unexpected content %q: %v", got, err)
	}
}

func TestLinuxSystemdUnitContainsVerifiedCommand(t *testing.T) {
	i := Instance{ID: "instance-1", Name: "Web", Component: "nginx", Version: "1.28.3"}
	unit := linuxServiceUnit("/data root", "/app dir/phpanel-service", i)
	expected := linuxServiceExecStart("/data root", "/app dir/phpanel-service", i)
	if !strings.Contains(unit, "[Service]\nType=simple\n"+expected+"\n") {
		t.Fatalf("unit missing expected ExecStart:\n%s", unit)
	}
	if !strings.Contains(unit, "WantedBy=default.target") {
		t.Fatal("unit is not installable in the user manager")
	}
}

func TestLinuxManagedPanelPath(t *testing.T) {
	config := t.TempDir()
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("HOME", home)
	value := "/opt/tools/bin:/usr/bin"
	if err := writeUserPath(value); err != nil {
		t.Fatal(err)
	}
	got, system, err := readUserAndSystemPath()
	if err != nil || got != value || system == "" {
		t.Fatalf("got=%q system=%q err=%v", got, system, err)
	}
	envFile, err := phpPanelEnvFile()
	if err != nil {
		t.Fatal(err)
	}
	envBody, err := os.ReadFile(envFile)
	if err != nil || !strings.Contains(string(envBody), "export PATH='/opt/tools/bin:/usr/bin'") {
		t.Fatalf("env file=%q err=%v", envBody, err)
	}
	for _, name := range []string{".profile", ".bashrc"} {
		body, err := os.ReadFile(filepath.Join(home, name))
		if err != nil || !strings.Contains(string(body), phpPanelPathBlockBegin) {
			t.Fatalf("%s not updated: %q %v", name, body, err)
		}
	}
}

func TestLinuxTarExtractionRejectsTraversal(t *testing.T) {
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	body := []byte("x")
	_ = tw.WriteHeader(&tar.Header{Name: "../escape.txt", Mode: 0600, Size: 1, Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = gz.Close()
	path := filepath.Join(t.TempDir(), "bad.tar.gz")
	if err := os.WriteFile(path, buffer.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := extractArchive(path, t.TempDir()); err == nil {
		t.Fatal("path traversal archive accepted")
	}
}
func TestLinuxRuntimeLeaseIsExclusive(t *testing.T) {
	root := t.TempDir()
	instance := Instance{ID: "instance-1", Component: "redis", PackageID: "pkg-1"}
	first, err := acquireRuntimeLease(root, instance)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acquireRuntimeLease(root, instance); err == nil {
		t.Fatal("second runtime lease succeeded while first was held")
	}
	first.release()
	third, err := acquireRuntimeLease(root, instance)
	if err != nil {
		t.Fatal(err)
	}
	third.release()
}

func TestLinuxSystemdBackendQueryAndInstall(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	root := t.TempDir()
	helper := filepath.Join(t.TempDir(), "phpanel-service")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	instance := Instance{ID: "instance-1", Name: "Redis", Component: "redis", Version: "7.4.2"}
	var calls []string
	backend := &linuxServices{root: root, helper: helper, run: func(_ context.Context, command string, args ...string) (string, error) {
		calls = append(calls, command+" "+strings.Join(args, " "))
		if command == "show" {
			return "LoadState=loaded\nActiveState=active\nSubState=running\nMainPID=4321\nUnitFileState=enabled\n", nil
		}
		return "", nil
	}}
	missing, err := backend.Query(instance)
	if err != nil || missing.Exists {
		t.Fatalf("unregistered service status=%+v err=%v", missing, err)
	}
	if err := backend.Install(instance, true); err != nil {
		t.Fatal(err)
	}
	unitPath, err := backend.unitPath(instance)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(unitPath)
	if err != nil || !strings.Contains(string(body), linuxServiceExecStart(root, helper, instance)) {
		t.Fatalf("unit=%q err=%v", body, err)
	}
	status, err := backend.Query(instance)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Exists || status.Status != "running" || status.PID != 4321 || !status.AutoStart {
		t.Fatalf("status=%+v", status)
	}
	joined := strings.Join(calls, "\n")
	if !strings.Contains(joined, "daemon-reload") || !strings.Contains(joined, "enable ") {
		t.Fatalf("systemctl calls missing reload/enable: %s", joined)
	}
	if err := os.WriteFile(unitPath, []byte(strings.ReplaceAll(string(body), "phpanel-service", "other-service")), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.Query(instance); err == nil {
		t.Fatal("tampered unit was accepted")
	}
}
