//go:build linux

package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxUpdateAssetSelection(t *testing.T) {
	asset, kind, alternate, err := releaseAssetFor("0.2.0", ModePortable)
	if err != nil {
		t.Fatal(err)
	}
	if asset != "PHPanel-0.2.0-linux-x64.tar.gz" || kind != ModePortable || alternate != "" {
		t.Fatal(asset, kind, alternate)
	}
	platform, err := releasePlatformName()
	if err != nil || platform != "linux-x64" {
		t.Fatal(platform, err)
	}
}

func TestLinuxUpdateExtractsOnlyProgramFiles(t *testing.T) {
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	for name, body := range map[string]string{
		"PHPanel-0.2.0-linux-x64/PHPanel":         "new-panel",
		"PHPanel-0.2.0-linux-x64/phpanel-cli":     "new-cli",
		"PHPanel-0.2.0-linux-x64/phpanel-service": "new-service",
		"PHPanel-0.2.0-linux-x64/README.md":       "ignored",
	} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	install := t.TempDir()
	asset := filepath.Join(t.TempDir(), "update.tar.gz")
	if err := os.WriteFile(asset, buffer.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	stage, err := extractLinuxUpdate(asset, install)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"PHPanel", "phpanel-cli", "phpanel-service"} {
		if _, err := os.Stat(filepath.Join(stage, name)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(stage, "README.md")); !os.IsNotExist(err) {
		t.Fatal("unexpected archive file extracted")
	}
}

func TestLinuxUpdateApplyReplacesOnlyProgramFiles(t *testing.T) {
	install := t.TempDir()
	for name, body := range map[string]string{"PHPanel": "old-panel", "phpanel-cli": "old-cli", "phpanel-service": "old-service", "portable.flag": "keep"} {
		if err := os.WriteFile(filepath.Join(install, name), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	for name, body := range map[string]string{
		"PHPanel-0.2.0-linux-x64/PHPanel":         "#!/bin/sh\nexit 0\n",
		"PHPanel-0.2.0-linux-x64/phpanel-cli":     "new-cli",
		"PHPanel-0.2.0-linux-x64/phpanel-service": "new-service",
	} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	asset := filepath.Join(t.TempDir(), "PHPanel-0.2.0-linux-x64.tar.gz")
	if err := os.WriteFile(asset, buffer.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	digest := sumHex(buffer.Bytes())
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "state"), 0700); err != nil {
		t.Fatal(err)
	}
	req := ApplyRequest{ParentPID: 999999, Version: "0.2.0", Mode: ModePortable, Root: root, InstallDir: install, AssetPath: asset, AssetName: filepath.Base(asset), SHA256: digest}
	if err := Apply(req); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"PHPanel": "#!/bin/sh\nexit 0\n", "phpanel-cli": "new-cli", "phpanel-service": "new-service", "portable.flag": "keep"} {
		body, err := os.ReadFile(filepath.Join(install, name))
		if err != nil || string(body) != want {
			t.Fatalf("%s=%q err=%v", name, body, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "state", "app-update-result.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(asset); !os.IsNotExist(err) {
		t.Fatal("downloaded update archive should be removed after applying")
	}
}

func sumHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
