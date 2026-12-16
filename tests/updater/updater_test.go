//go:build windows

package updater

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionOrderingAndChecksums(t *testing.T) {
	for _, x := range []struct {
		latest, current string
		want            bool
	}{{"v0.2.0", "0.1.9", true}, {"1.10.0", "1.9.9", true}, {"0.1.2", "v0.1.2", false}, {"0.1.1", "0.1.2", false}} {
		got, err := IsNewer(x.latest, x.current)
		if err != nil || got != x.want {
			t.Fatalf("%+v: %v %v", x, got, err)
		}
	}
	for _, v := range []string{"1.2", "v1.02.0", "1.2.3-beta", "1.2.70000"} {
		if _, err := normalizeVersion(v); err == nil {
			t.Fatalf("invalid %q", v)
		}
	}
	a := strings.Repeat("a", 64)
	b := strings.Repeat("B", 64)
	manifest := []byte(a + "  setup.exe\n" + b + " *portable.zip\n")
	if got, err := ParseChecksum(manifest, "portable.zip"); err != nil || got != strings.ToLower(b) {
		t.Fatal(got, err)
	}
	if _, err := ParseChecksum(manifest, "missing.exe"); err == nil {
		t.Fatal("missing accepted")
	}
	if _, err := ParseChecksum([]byte(a+" setup.exe\n"+strings.Repeat("c", 64)+" setup.exe\n"), "setup.exe"); err == nil {
		t.Fatal("conflict accepted")
	}
	if _, err := ParseChecksum(manifest, "../setup.exe"); err == nil {
		t.Fatal("path accepted")
	}
}

type roundTripFunc func(*http.Request) *http.Response

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }
func fixtureResponse(r *http.Request, body string, status int) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}
}
func fixture(t *testing.T, version, payload string, checksum bool) (*http.Client, [32]byte) {
	t.Helper()
	sum := sha256.Sum256([]byte(payload))
	base := "PHPanel-" + version + "-windows-x64"
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) *http.Response {
		if strings.HasSuffix(r.URL.Path, "/api") {
			assets := []map[string]any{}
			for _, suffix := range []string{"setup.exe", "portable.zip"} {
				assets = append(assets, map[string]any{"name": base + "-" + suffix, "browser_download_url": "https://github.com/test/download/" + base + "-" + suffix, "size": len(payload)})
			}
			if checksum {
				assets = append(assets, map[string]any{"name": base + "-SHA256SUMS.txt", "browser_download_url": "https://github.com/test/download/" + base + "-SHA256SUMS.txt", "size": 100})
			}
			body, _ := json.Marshal(map[string]any{"tag_name": "v" + version, "name": "PHPanel " + version, "body": "Notes", "assets": assets})
			return fixtureResponse(r, string(body), 200)
		}
		if strings.HasSuffix(r.URL.Path, "-SHA256SUMS.txt") {
			return fixtureResponse(r, fmt.Sprintf("%x  %s-setup.exe\n%x  %s-portable.zip\n", sum, base, sum, base), 200)
		}
		return fixtureResponse(r, payload, 200)
	})}
	return client, sum
}
func TestFetcherSelectsCompatibleVerifiedAsset(t *testing.T) {
	payload := "fixture update payload"
	client, sum := fixture(t, "0.2.0", payload, true)
	f := Fetcher{Client: client, CurrentVersion: "0.1.2", Mode: ModeInstalled, APIURL: "https://github.com/test/api", DownloadPrefix: "https://github.com/test/download/"}
	rel, found, err := f.Latest(context.Background())
	if err != nil || !found {
		t.Fatal(found, err)
	}
	if rel.Version != "0.2.0" || rel.AssetName != "PHPanel-0.2.0-windows-x64-setup.exe" || rel.Kind != ModeInstalled || rel.Size != int64(len(payload)) {
		t.Fatalf("%+v", rel)
	}
	if rel.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatal(rel.SHA256)
	}
	f.Mode = ModePortable
	rel, found, err = f.Latest(context.Background())
	if err != nil || !found || rel.Kind != ModePortable || !strings.HasSuffix(rel.AssetName, "-portable.zip") {
		t.Fatal(rel, found, err)
	}
	f.CurrentVersion = "0.2.0"
	if _, found, err = f.Latest(context.Background()); err != nil || found {
		t.Fatal("current offered", found, err)
	}
	f.CurrentVersion = "0.1.2"
	f.DownloadPrefix = "https://untrusted.invalid/"
	if _, _, err = f.Latest(context.Background()); err == nil {
		t.Fatal("untrusted accepted")
	}
	f.CurrentVersion = "0.1.2"
	f.Client, _ = fixture(t, "0.3.0", payload, false)
	f.APIURL, f.DownloadPrefix = "https://github.com/test/api", "https://github.com/test/download/"
	if _, _, err = f.Latest(context.Background()); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("missing checksum: %v", err)
	}
}
func TestDownloadVerifiesBeforePublishing(t *testing.T) {
	payload := []byte("complete update bytes")
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) *http.Response { return fixtureResponse(r, string(payload), 200) })}
	sum := sha256.Sum256(payload)
	rel := Release{AssetName: "update.exe", ChecksumName: "checksums.txt", AssetURL: "https://github.com/test/update.exe", Size: int64(len(payload)), SHA256: hex.EncodeToString(sum[:]), Compatible: true}
	dir := t.TempDir()
	var progress int64
	path, err := Download(context.Background(), client, rel, dir, func(n, _ int64) { progress = n })
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil || string(body) != string(payload) || progress != int64(len(payload)) {
		t.Fatalf("%q %d %v", body, progress, err)
	}
	rel.SHA256 = strings.Repeat("0", 64)
	if _, err = Download(context.Background(), client, rel, t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("bad digest accepted: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			t.Fatal("partial remains")
		}
	}
}
func TestPortablePackageOnlyPublishesExpectedBinaries(t *testing.T) {
	asset := filepath.Join(t.TempDir(), "update.zip")
	file, err := os.Create(asset)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range map[string]string{"PHPanel-0.2.0-windows-x64-portable/PHPanel.exe": "new-panel", "PHPanel-0.2.0-windows-x64-portable/phpanel-cli.exe": "new-cli", "PHPanel-0.2.0-windows-x64-portable/phpanel-service.exe": "new-service", "PHPanel-0.2.0-windows-x64-portable/../escape.txt": "ignored"} {
		w, _ := writer.Create(name)
		_, _ = io.WriteString(w, content)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	install := t.TempDir()
	for _, n := range []string{"PHPanel.exe", "phpanel-cli.exe", "phpanel-service.exe"} {
		if err = os.WriteFile(filepath.Join(install, n), []byte("old-"+n), 0700); err != nil {
			t.Fatal(err)
		}
	}
	stage, err := extractPortable(asset, install)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(stage, "PHPanel.exe")); err != nil {
		t.Fatal(err)
	}
	if err = replacePortable(stage, install); err != nil {
		t.Fatal(err)
	}
	for n, want := range map[string]string{"PHPanel.exe": "new-panel", "phpanel-cli.exe": "new-cli", "phpanel-service.exe": "new-service"} {
		body, err := os.ReadFile(filepath.Join(install, n))
		if err != nil || string(body) != want {
			t.Fatalf("%s=%q %v", n, body, err)
		}
	}
}
