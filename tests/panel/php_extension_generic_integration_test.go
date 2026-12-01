//go:build windows && integration

package panel

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func genericPHPRuntime(t *testing.T, m *Manager) (InstalledPackage, Instance) {
	t.Helper()
	return genericPHPRuntimeVersion(t, m, "8.5.12-1")
}

func genericPHPRuntimeVersion(t *testing.T, m *Manager, version string) (InstalledPackage, Instance) {
	t.Helper()
	p := copiedPHPForOnlineTest(t, m, version)
	port, err := m.allocateFreePort("php")
	if err != nil {
		t.Fatal(err)
	}
	p.Port, p.Status = port, "stopped"
	if err = writePHPBaseConfig(p); err != nil {
		t.Fatal(err)
	}
	if err = m.change(func(s *State) error {
		for n := range s.Packages {
			if s.Packages[n].ID == p.ID {
				s.Packages[n] = p
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return p, instanceFromPackage(p)
}

func TestNativeGenericExtensionSearchCache(t *testing.T) {
	m := nativeManager(t)
	_, instance := genericPHPRuntime(t, m)
	calls := map[string]int{}
	fail := false
	m.extensionSearchFetcher = func(_ context.Context, _ *http.Client, build PHPProbe, name, _ string) ([]PHPExtensionArtifact, []string) {
		calls[name]++
		if fail {
			return nil, []string{"fixture network unavailable"}
		}
		if name == "unavailable" {
			return []PHPExtensionArtifact{}, []string{}
		}
		body := []byte(fmt.Sprintf(`<a href="php_%s-2.3.1-%s-nts-%s-x64.zip">download</a>`, name, phpBranch(build.Version), phpCompiler(build.Build)))
		return peclExtensionArtifacts(body, name, "2.3.1"), []string{}
	}
	if _, err := m.SearchPHPOnlineExtensions(instance.ID, "../yaml", false); err == nil || len(calls) != 0 {
		t.Fatal("invalid query reached discovery", err, calls)
	}
	first, err := m.SearchPHPOnlineExtensions(instance.ID, " PHP_NEW_EXTENSION.DLL ", false)
	if err != nil || first.Query != "new_extension" || first.Extension == nil || first.Extension.Title != "new_extension" || len(first.Items) != 1 || first.UpdatedAt == "" {
		t.Fatal("first generic query failed", first, err)
	}
	cached, err := m.SearchPHPOnlineExtensions(instance.ID, "new_extension", false)
	if err != nil || calls["new_extension"] != 1 || cached.UpdatedAt != first.UpdatedAt || len(cached.Items) != 1 {
		t.Fatal("fresh search cache was not reused", calls, cached, err)
	}
	empty, err := m.SearchPHPOnlineExtensions(instance.ID, "unavailable", false)
	if err != nil || len(empty.Items) != 0 || empty.UpdatedAt == "" {
		t.Fatal("unavailable build response failed", empty, err)
	}
	if _, err = m.SearchPHPOnlineExtensions(instance.ID, "unavailable", false); err != nil || calls["unavailable"] != 1 {
		t.Fatal("negative compatible-build cache was not reused", calls, err)
	}
	fail = true
	offline, err := m.SearchPHPOnlineExtensions(instance.ID, "new_extension", true)
	if err != nil || len(offline.Items) != 1 || len(offline.Warnings) != 1 || offline.UpdatedAt != first.UpdatedAt {
		t.Fatal("offline refresh discarded cache or updated freshness", offline, err)
	}
	uncached, err := m.SearchPHPOnlineExtensions(instance.ID, "uncached_extension", false)
	if err != nil || uncached.UpdatedAt != "" || len(uncached.Warnings) != 1 || len(uncached.Items) != 0 {
		t.Fatal("failed query was cached as successful", uncached, err)
	}
	if _, err = m.SearchPHPOnlineExtensions(instance.ID, "uncached_extension", false); err != nil || calls["uncached_extension"] != 2 {
		t.Fatal("failed first query could not be retried", calls, err)
	}
}

func TestNativeGenericExtensionSearchCancellation(t *testing.T) {
	m := nativeManager(t)
	_, instance := genericPHPRuntime(t, m)
	started := make(chan struct{})
	m.extensionSearchFetcher = func(ctx context.Context, _ *http.Client, _ PHPProbe, _, _ string) ([]PHPExtensionArtifact, []string) {
		close(started)
		<-ctx.Done()
		return nil, []string{"cancelled"}
	}
	finished := make(chan error, 1)
	go func() { _, err := m.SearchPHPOnlineExtensions(instance.ID, "waiting", false); finished <- err }()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("query did not start")
	}
	m.Close()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("closing the manager did not cancel the active search")
	}
}

func TestLiveGenericPHPExtension(t *testing.T) {
	if os.Getenv("PHPANEL_LIVE_CATALOG_TEST") != "1" {
		t.Skip("set PHPANEL_LIVE_CATALOG_TEST=1")
	}
	const name = "yaml"
	if _, configured := phpExtensionMetadata[name]; configured {
		t.Fatal("generic integration extension must not have special metadata")
	}
	for _, a := range extensionSeed() {
		if a.Name == name {
			t.Fatal("generic integration extension must not be seeded")
		}
	}
	m := nativeManager(t)
	p, instance := genericPHPRuntime(t, m)
	for _, query := range []string{"mongodb", name} {
		online, err := m.SearchPHPOnlineExtensions(instance.ID, query, true)
		if err != nil || len(online.Warnings) != 0 || len(online.Items) == 0 || online.Query != query {
			t.Fatal("unregistered official extension was not discovered", query, online, err)
		}
		t.Logf("discovered %s %s for PHP %s", query, online.Items[0].Version, online.Version)
	}
	online, err := m.SearchPHPOnlineExtensions(instance.ID, " PHP_YAML.DLL ", false)
	if err != nil {
		t.Fatal(err)
	}
	artifact := online.Items[0]
	if artifact.SHA256 != "" {
		t.Fatal("test should exercise first official download without a pinned hash")
	}
	if err = m.StartInstance(instance.ID); err != nil {
		t.Fatal(err)
	}
	report, err := m.GetPHPExtensions(instance.ID)
	if err != nil {
		t.Fatal(err)
	}
	taskID, err := m.InstallPHPExtension(instance.ID, artifact.ID, report.Revision, true)
	if err != nil {
		t.Fatal(err)
	}
	task := waitExtensionTask(t, m, taskID)
	if task.Status != "completed" || task.Warning != "" || task.ExtensionArtifact == nil || !validHash(task.ExtensionArtifact.SHA256) {
		t.Fatalf("generic installation did not finish and pin the SHA-256: %+v", task)
	}
	probe, warnings, err := probePHP(p, phpINIPath(instance), "", instance.Path)
	if err != nil || warnings != "" || probe.Modules[name] != artifact.Version {
		t.Fatal("CLI did not load generic extension", probe.Modules[name], warnings, err)
	}
	report, err = m.GetPHPExtensions(instance.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.RestartPHPWithExtensions(instance.ID, report.Revision); err != nil {
		t.Fatal(err)
	}
	report, err = m.GetPHPExtensions(instance.ID)
	if err != nil || !report.RuntimeKnown || report.Pending {
		t.Fatal("FastCGI state failed", report.RuntimeError, err)
	}
	loaded := false
	for _, row := range report.Extensions {
		if row.Name == name && row.Configured && row.Loaded && row.Version == artifact.Version {
			loaded = true
		}
	}
	if !loaded {
		t.Fatal("generic extension not loaded by FastCGI after restart")
	}
	if err = m.StopInstance(instance.ID); err != nil {
		t.Fatal(err)
	}
	m.Close()
	reopened, err := New(m.root)
	if err != nil {
		t.Fatal("generic publication could not be restored", err)
	}
	defer reopened.Close()
	cache, err := reopened.SearchPHPOnlineExtensions(instance.ID, name, false)
	if err != nil || len(cache.Items) == 0 || !validHash(cache.Items[0].SHA256) || !strings.Contains(cache.Items[0].Verification, "SHA-256") {
		t.Fatal("generic catalog/hash was not persisted", cache, err)
	}
	t.Logf("PHP %s: unregistered %s %s discovered, downloaded, pinned, installed, loaded by CLI/FastCGI and persisted", report.Version, name, artifact.Version)
}
