//go:build windows && integration

package panel

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestNativeExtensionReleaseChannelCache(t *testing.T) {
	m := nativeManager(t)
	_, instance := genericPHPRuntime(t, m)
	calls := map[string]int{}
	fail := false
	m.extensionSearchFetcher = func(_ context.Context, _ *http.Client, build PHPProbe, name, channel string) ([]PHPExtensionArtifact, []string) {
		calls[channel]++
		if fail {
			return nil, []string{"fixture offline"}
		}
		versions := map[string]string{"stable": "6.3.0", "rc": "6.4.0RC10", "beta": "6.4.0beta2", "alpha": "6.4.0alpha1"}
		items := []PHPExtensionArtifact{}
		for stage, version := range versions {
			if channel != "all" && channel != stage {
				continue
			}
			body := []byte(fmt.Sprintf(`<a href="php_%s-%s-%s-nts-%s-x64.zip">download</a>`, name, strings.ToLower(version), phpBranch(build.Version), phpCompiler(build.Build)))
			items = append(items, peclExtensionArtifacts(body, name, version)...)
		}
		return items, []string{}
	}
	if _, err := m.SearchPHPOnlineExtensionsByChannel(instance.ID, "redis", "bad", false); err == nil || len(calls) != 0 {
		t.Fatal("invalid channel reached discovery", err, calls)
	}
	for _, channel := range []string{"stable", "rc", "beta", "alpha", "all"} {
		first, err := m.SearchPHPOnlineExtensionsByChannel(instance.ID, "redis", channel, false)
		want := 1
		if channel == "all" {
			want = 4
		}
		if err != nil || first.ReleaseChannel != channel || len(first.Items) != want || first.UpdatedAt == "" || calls[channel] != 1 {
			t.Fatal("channel search failed", channel, first, err, calls)
		}
		for _, a := range first.Items {
			if !phpExtensionMatchesChannel(a.Version, channel) {
				t.Fatal("channel contamination", channel, a)
			}
		}
		if channel == "all" && first.Items[0].Version != "6.4.0rc10" {
			t.Fatal("combined channel ordering", first.Items)
		}
		again, err := m.SearchPHPOnlineExtensionsByChannel(instance.ID, "redis", channel, false)
		if err != nil || len(again.Items) != want || calls[channel] != 1 {
			t.Fatal("channel cache not reused", channel, again, err, calls)
		}
	}
	legacy, err := m.SearchPHPOnlineExtensions(instance.ID, "redis", false)
	if err != nil || legacy.ReleaseChannel != "stable" || len(legacy.Items) != 1 || legacy.Items[0].Version != "6.3.0" || calls["stable"] != 1 {
		t.Fatal("legacy search leaked prereleases", legacy, err, calls)
	}
	previous, _ := m.SearchPHPOnlineExtensionsByChannel(instance.ID, "redis", "rc", false)
	fail = true
	offline, err := m.SearchPHPOnlineExtensionsByChannel(instance.ID, "redis", "rc", true)
	if err != nil || len(offline.Items) != 1 || offline.Items[0].ReleaseChannel != "rc" || len(offline.Warnings) != 1 || offline.UpdatedAt != previous.UpdatedAt {
		t.Fatal("offline cache crossed channels or lost data", offline, err)
	}
	m.Close()
	reopened, err := New(m.root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for _, channel := range []string{"stable", "rc", "beta", "alpha", "all"} {
		cached, err := reopened.SearchPHPOnlineExtensionsByChannel(instance.ID, "redis", channel, false)
		want := 1
		if channel == "all" {
			want = 4
		}
		if err != nil || len(cached.Items) != want || cached.ReleaseChannel != channel {
			t.Fatal("channel cache did not persist", channel, cached, err)
		}
	}
}

func TestLiveRedisReleaseChannelPHP86(t *testing.T) {
	if os.Getenv("PHPANEL_LIVE_CATALOG_TEST") != "1" {
		t.Skip("set PHPANEL_LIVE_CATALOG_TEST=1")
	}
	m := nativeManager(t)
	p, instance := genericPHPRuntimeVersion(t, m, "8.6.0")
	stable, err := m.SearchPHPOnlineExtensionsByChannel(instance.ID, "redis", "stable", true)
	if err != nil || len(stable.Warnings) != 0 || len(stable.Items) != 0 {
		t.Fatal("unexpected stable PHP 8.6 redis result", stable, err)
	}
	rc, err := m.SearchPHPOnlineExtensionsByChannel(instance.ID, "redis", "rc", true)
	if err != nil || len(rc.Warnings) != 0 || len(rc.Items) == 0 {
		t.Fatal("official RC discovery failed", rc, err)
	}
	artifact := rc.Items[0]
	if artifact.ReleaseChannel != "rc" || artifact.PHPBranch != "8.6" || artifact.Compiler != "vs18" || artifact.ThreadSafe || artifact.Bits != 64 {
		t.Fatal("wrong RC build", artifact)
	}
	t.Logf("discovered Redis %s for PHP %s from %s", artifact.Version, rc.Version, artifact.Sources[0].URL)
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
		t.Fatalf("RC install failed: %+v", task)
	}
	probe, warnings, err := probePHP(p, phpINIPath(instance), "", instance.Path)
	if err != nil || warnings != "" || !strings.EqualFold(probe.Modules["redis"], artifact.Version) {
		t.Fatal("CLI RC loading failed", probe.Modules["redis"], warnings, err)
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
		t.Fatal("FastCGI RC inspection failed", report.RuntimeError, err)
	}
	loaded := false
	for _, row := range report.Extensions {
		if row.Name == "redis" && row.Configured && row.Loaded && strings.EqualFold(row.Version, artifact.Version) {
			loaded = true
		}
	}
	if !loaded {
		t.Fatal("FastCGI did not load RC extension")
	}
	if err = m.StopInstance(instance.ID); err != nil {
		t.Fatal(err)
	}
	t.Logf("Redis %s downloaded, SHA-256 pinned, installed, CLI/FastCGI loaded on temporary PHP %s", artifact.Version, report.Version)
}
