package panel

import (
	"context"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
)

func TestPHPExtensionReleaseVersions(t *testing.T) {
	for _, test := range []struct{ version, channel string }{
		{"6.3.0", "stable"}, {"1.0", "stable"}, {"1.2.3.4", "stable"},
		{"6.4.0RC2", "rc"}, {"6.4.0rc10", "rc"}, {"1.0.0beta2", "beta"},
		{"1.0.0Beta", "beta"}, {"1.0.0alpha1", "alpha"}, {"1.0.0-ALPHA2", "alpha"},
	} {
		if !phpExtensionVersionPattern.MatchString(test.version) || phpExtensionReleaseChannel(test.version) != test.channel {
			t.Fatalf("release classification failed: %+v", test)
		}
	}
	for _, version := range []string{"", "../6.4.0RC2", "6.4.0RC2/foo", "6.4.0dev", "6.4.0RC2.exe", "6.4.0-", "6.4.0RC-1", "6.4.0 beta1"} {
		if phpExtensionVersionPattern.MatchString(version) || phpExtensionReleaseChannel(version) != "" {
			t.Fatalf("unsafe or unknown release accepted: %q", version)
		}
	}
	for _, channel := range []string{"stable", "rc", "beta", "alpha", "all"} {
		actual, err := normalizePHPExtensionChannel(strings.ToUpper(channel))
		if err != nil || actual != channel {
			t.Fatal(channel, actual, err)
		}
	}
	if actual, err := normalizePHPExtensionChannel(""); err != nil || actual != "stable" {
		t.Fatal(actual, err)
	}
	if _, err := normalizePHPExtensionChannel("preview/../"); err == nil {
		t.Fatal("invalid channel accepted")
	}
	versions := []string{"6.4.0RC10", "6.4.0", "6.4.0beta10", "6.4.0alpha2", "6.3.0", "6.4.0RC2", "6.4.0beta2", "6.4.0alpha1", "6.10.0"}
	sort.Slice(versions, func(i, j int) bool { return phpExtensionVersionLess(versions[i], versions[j]) })
	want := "6.3.0,6.4.0alpha1,6.4.0alpha2,6.4.0beta2,6.4.0beta10,6.4.0RC2,6.4.0RC10,6.4.0,6.10.0"
	if strings.Join(versions, ",") != want {
		t.Fatal("release ordering:", versions)
	}
	if phpExtensionVersionLess("6.4.0RC2", "6.4.0rc2") || phpExtensionVersionLess("6.4.0rc2", "6.4.0RC2") {
		t.Fatal("casing changed precedence")
	}
}

func TestPECLPrereleaseSourceIdentity(t *testing.T) {
	for _, version := range []string{"6.4.0RC2", "6.4.0Beta2", "6.4.0Alpha1"} {
		file := "php_redis-" + strings.ToLower(version) + "-8.6-nts-vs18-x64.zip"
		items := peclExtensionArtifacts([]byte(`<a href="`+file+`">download</a>`), "redis", version)
		if len(items) != 1 {
			t.Fatal("case mismatch between directory and file", version, items)
		}
		a := items[0]
		if validateExtensionArtifact(a) != nil || a.ReleaseChannel != phpExtensionReleaseChannel(version) {
			t.Fatal("prerelease artifact rejected", a)
		}
		if !trustedExtensionArtifactSource(a.Sources[0].URL, a) {
			t.Fatal("official prerelease source rejected", a)
		}
		// Both uppercase directory names and lowercase ZIP names must remain valid.
		upperDirectory := strings.Replace(a.Sources[0].URL, "/"+version+"/", "/"+strings.ToUpper(version)+"/", 1)
		if !trustedExtensionArtifactSource(upperDirectory, a) {
			t.Fatal("case-insensitive directory rejected", upperDirectory)
		}
		for _, address := range []string{
			strings.Replace(a.Sources[0].URL, "/"+version+"/", "/6.4.0RC3/", 1),
			strings.Replace(a.Sources[0].URL, "-8.6-", "-8.5-", 1),
			strings.Replace(a.Sources[0].URL, "-nts-", "-ts-", 1),
			strings.Replace(a.Sources[0].URL, "-vs18-", "-vs17-", 1),
			strings.Replace(a.Sources[0].URL, "-x64.", "-x86.", 1),
		} {
			if trustedExtensionArtifactSource(address, a) {
				t.Fatal("mismatched prerelease source accepted", address)
			}
		}
		a.ReleaseChannel = "stable"
		if validateExtensionArtifact(a) == nil {
			t.Fatal("wrong release channel accepted")
		}
	}
}

func TestPECLDiscoveryReleaseChannels(t *testing.T) {
	build := PHPProbe{Version: "8.6.0", Bits: 64, Build: "API20261112,NTS,VS18"}
	for _, channel := range []string{"stable", "rc", "beta", "alpha", "all"} {
		t.Run(channel, func(t *testing.T) {
			var mu sync.Mutex
			requests := []string{}
			client := &http.Client{Transport: genericExtensionTransport(func(r *http.Request) (*http.Response, error) {
				mu.Lock()
				requests = append(requests, r.URL.Path)
				mu.Unlock()
				body := `<a href="6.3.0/">stable</a><a href="6.4.0RC2/">rc2</a><a href="6.4.0RC10/">rc10</a><a href="6.4.0beta2/">beta</a><a href="6.4.0alpha1/">alpha</a>`
				if !strings.HasSuffix(r.URL.Path, "/redis/") {
					segments := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
					version := segments[len(segments)-1]
					branch, compiler := "8.6", "vs18"
					if version == "6.3.0" {
						branch, compiler = "8.5", "vs17"
					}
					body = `<a href="php_redis-` + strings.ToLower(version) + "-" + branch + "-nts-" + compiler + `-x64.zip">download</a>`
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
			})}
			items, warnings := fetchPHPOnlineExtensionByChannel(context.Background(), client, build, "redis", channel)
			if len(warnings) != 0 {
				t.Fatal(warnings)
			}
			compatible := []PHPExtensionArtifact{}
			for _, a := range items {
				if !phpExtensionMatchesChannel(a.Version, channel) {
					t.Fatal("wrong channel leaked", a)
				}
				if extensionCompatible(a, build) {
					compatible = append(compatible, a)
				}
			}
			if channel == "stable" && len(compatible) != 0 {
				t.Fatal("PHP 8.5 artifact offered to PHP 8.6")
			}
			if channel != "stable" && len(compatible) == 0 {
				t.Fatal("compatible prerelease not found", channel, items)
			}
			sort.Slice(compatible, func(i, j int) bool { return phpExtensionVersionLess(compatible[j].Version, compatible[i].Version) })
			if (channel == "rc" || channel == "all") && compatible[0].Version != "6.4.0rc10" {
				t.Fatal("RC numeric ordering failed", compatible)
			}
			for _, address := range requests[1:] {
				segments := strings.Split(strings.Trim(address, "/"), "/")
				if !phpExtensionMatchesChannel(segments[len(segments)-1], channel) {
					t.Fatal("unselected release directory fetched", address)
				}
			}
		})
	}
}

func TestXdebugDiscoveryReleaseChannels(t *testing.T) {
	sha := strings.Repeat("a", 64)
	client := &http.Client{Transport: genericExtensionTransport(func(r *http.Request) (*http.Response, error) {
		body := ""
		for _, version := range []string{"3.6.0", "3.7.0RC2", "3.7.0beta2", "3.7.0alpha1"} {
			body += `<a title="SHA256:` + sha + `" href='/files/php_xdebug-` + version + `-8.6-nts-vs18-x86_64.dll'>download</a>`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}
	for _, channel := range []string{"stable", "rc", "beta", "alpha", "all"} {
		items, warnings := fetchPHPOnlineExtensionByChannel(context.Background(), client, PHPProbe{Version: "8.6.0", Bits: 64, Build: "API20261112,NTS,VS18"}, "xdebug", channel)
		want := 1
		if channel == "all" {
			want = 4
		}
		if len(items) != want || len(warnings) != 0 {
			t.Fatal(channel, items, warnings)
		}
		for _, a := range items {
			if !phpExtensionMatchesChannel(a.Version, channel) || validateExtensionArtifact(a) != nil {
				t.Fatal(channel, a)
			}
		}
	}
}
