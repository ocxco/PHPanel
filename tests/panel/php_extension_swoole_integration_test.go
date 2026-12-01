//go:build windows && integration

package panel

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeSwooleExtension(t *testing.T) {
	fixtures := os.Getenv("PHPANEL_EXTENSION_FIXTURES_DIR")
	if fixtures == "" {
		t.Skip("set PHPANEL_EXTENSION_FIXTURES_DIR to official Swoole ZIP fixtures")
	}
	for index, version := range []string{"8.3.36-1", "8.4.27-1", "8.5.12-1"} {
		t.Run(version, func(t *testing.T) {
			m := nativeManager(t)
			p := copiedPHPForOnlineTest(t, m, version)
			p.Port = 19960 + index
			p.Status = "stopped"
			if err := writePHPBaseConfig(p); err != nil {
				t.Fatal(err)
			}
			if err := m.change(func(s *State) error {
				for n := range s.Packages {
					if s.Packages[n].ID == p.ID {
						s.Packages[n] = p
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			i := instanceFromPackage(p)
			online, err := m.GetPHPOnlineExtensions(i.ID, false)
			if err != nil {
				t.Fatal(err)
			}
			var artifact PHPExtensionArtifact
			for _, a := range online.Items {
				if a.Name == "swoole" {
					artifact = a
					break
				}
			}
			if artifact.ID == "" {
				t.Fatal("Swoole is absent from the compatible online catalog")
			}
			fixture := filepath.Join(fixtures, fmt.Sprintf("swoole-%s-%s.zip", artifact.PHPBranch, artifact.Version))
			hash, err := fileHash(fixture)
			if err != nil || hash != artifact.SHA256 {
				t.Fatal("fixture differs from pinned official package", hash, err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.ServeFile(w, r, fixture)
			}))
			defer server.Close()
			artifact.Sources = []Source{{Name: "verified Swoole fixture", URL: server.URL + "/swoole.zip"}}
			if err = m.change(func(s *State) error { mergeExtensionArtifacts(s, []PHPExtensionArtifact{artifact}); return nil }); err != nil {
				t.Fatal(err)
			}
			if err = m.StartInstance(i.ID); err != nil {
				t.Fatal(err)
			}
			report, err := m.GetPHPExtensions(i.ID)
			if err != nil {
				t.Fatal(err)
			}
			taskID, err := m.InstallPHPExtension(i.ID, artifact.ID, report.Revision, true)
			if err != nil {
				t.Fatal(err)
			}
			task := waitExtensionTask(t, m, taskID)
			if task.Status != "completed" || task.Warning != "" {
				t.Fatalf("Swoole installation failed: %+v", task)
			}
			report, err = m.GetPHPExtensions(i.ID)
			if err != nil {
				t.Fatal(err)
			}
			assertSwoole := func(report PHPExtensionReport, loaded bool) {
				t.Helper()
				for _, row := range report.Extensions {
					if row.Name == "swoole" {
						if !row.Editable || !row.Configured || row.Loaded != loaded || row.Version != artifact.Version {
							t.Fatalf("unexpected Swoole state: %+v", row)
						}
						return
					}
				}
				t.Fatal("installed Swoole missing from local extensions")
			}
			assertSwoole(report, false)
			ini := phpINIPath(i)
			probe, warnings, err := probePHP(p, ini, "", i.Path)
			if err != nil || warnings != "" || probe.Modules["swoole"] != artifact.Version {
				t.Fatalf("CLI failed to load Swoole: version=%s warnings=%s error=%v", probe.Modules["swoole"], warnings, err)
			}
			if err = m.RestartPHPWithExtensions(i.ID, report.Revision); err != nil {
				t.Fatal(err)
			}
			report, err = m.GetPHPExtensions(i.ID)
			if err != nil || !report.RuntimeKnown || report.Pending {
				t.Fatal("FastCGI state unavailable after explicit restart", report.RuntimeError, err)
			}
			assertSwoole(report, true)
			if err = m.StopInstance(i.ID); err != nil {
				t.Fatal(err)
			}
			m.Close()
			reopened, err := New(m.root)
			if err != nil {
				t.Fatal("manager reload failed with installed Swoole", err)
			}
			defer reopened.Close()
			report, err = reopened.GetPHPExtensions(i.ID)
			if err != nil {
				t.Fatal(err)
			}
			assertSwoole(report, false)
			t.Logf("PHP %s: Swoole %s verified via HTTP download, SHA-256, CLI, FastCGI and manager reload", report.Version, artifact.Version)
		})
	}
}
