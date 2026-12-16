package main

import (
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

	"phpanel/internal/updater"
)

type updateRoundTrip func(*http.Request) *http.Response

func (f updateRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }
func updateResponse(r *http.Request, body string, status int) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

type updateClientOwner struct{ client *http.Client }

func (o updateClientOwner) HTTPClient() *http.Client { return o.client }

func TestAppUpdateControllerDownloadsVerifiesAndRestoresState(t *testing.T) {
	payload := []byte("verified desktop update payload")
	sum := sha256.Sum256(payload)
	const version = "9.8.7"
	base := "PHPanel-" + version + "-windows-x64-portable.zip"
	checksum := "PHPanel-" + version + "-windows-x64-SHA256SUMS.txt"
	client := &http.Client{Transport: updateRoundTrip(func(r *http.Request) *http.Response {
		if strings.HasSuffix(r.URL.Path, "/api") {
			body, _ := json.Marshal(map[string]any{"tag_name": "v" + version, "name": "PHPanel " + version, "body": "Notes", "assets": []map[string]any{{"name": base, "browser_download_url": "https://github.com/test/download/" + base, "size": len(payload)}, {"name": checksum, "browser_download_url": "https://github.com/test/download/" + checksum, "size": 100}}})
			return updateResponse(r, string(body), 200)
		}
		if strings.HasSuffix(r.URL.Path, "-SHA256SUMS.txt") {
			return updateResponse(r, fmt.Sprintf("%x  %s\n", sum, base), 200)
		}
		return updateResponse(r, string(payload), 200)
	})}
	install := t.TempDir()
	if err := os.WriteFile(filepath.Join(install, "portable.flag"), []byte{}, 0600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	makeController := func(auto bool) *appUpdateController {
		c := newAppUpdateController(install, updateClientOwner{client}, root, "0.1.2")
		c.autoEnabled = func() bool { return auto }
		c.fetcher.APIURL, c.fetcher.DownloadPrefix = "https://github.com/test/api", "https://github.com/test/download/"
		return c
	}
	c := makeController(false)
	status, err := c.Check(context.Background(), false)
	if err != nil || status.State != "available" || status.LatestVersion != version || status.InstallReady {
		t.Fatal(status, err)
	}
	status, err = c.Download(context.Background())
	if err != nil || status.State != "ready" || !status.InstallReady || status.Mode != updater.ModePortable {
		t.Fatal(status, err)
	}
	restored := makeController(false).Status()
	if restored.State != "ready" || !restored.InstallReady || restored.LatestVersion != version {
		t.Fatal("ready update was not restored", restored)
	}
	if err := os.WriteFile(c.assetPath, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	damaged := makeController(false).Status()
	if damaged.State != "available" || damaged.InstallReady || !strings.Contains(damaged.Error, "不完整") {
		t.Fatal("tampered update remained installable", damaged)
	}
	auto := makeController(true)
	status, err = auto.Check(context.Background(), true)
	if err != nil || status.State != "ready" || !status.InstallReady {
		t.Fatal("automatic update did not stage", status, err)
	}
	if got := hex.EncodeToString(sum[:]); got == "" {
		t.Fatal("digest missing")
	}
}
