package panel

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSwooleArchiveWithDocumentation(t *testing.T) {
	for _, count := range []int{404, 1025} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			root := t.TempDir()
			archive := filepath.Join(root, "swoole.zip")
			file, err := os.Create(archive)
			if err != nil {
				t.Fatal(err)
			}
			writer := zip.NewWriter(file)
			for n := 0; n < count; n++ {
				name := fmt.Sprintf("examples/example-%d.php", n)
				if n == 0 {
					name = "php_swoole.dll"
				} else if n == 1 {
					name = "brotlienc.dll"
				}
				entry, err := writer.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = entry.Write([]byte("fixture")); err != nil {
					t.Fatal(err)
				}
			}
			if err = writer.Close(); err != nil {
				t.Fatal(err)
			}
			if err = file.Close(); err != nil {
				t.Fatal(err)
			}
			stage := filepath.Join(root, "stage")
			if err = os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			main, err := extensionStageMain(stage, "swoole", "zip", archive)
			if count > 1024 {
				if err == nil {
					t.Fatal("archive entry limit was bypassed")
				}
				return
			}
			if err != nil || main != filepath.Join(stage, "php_swoole.dll") {
				t.Fatal("official-sized archive rejected", main, err)
			}
			entries, err := os.ReadDir(stage)
			if err != nil || len(entries) != 2 {
				t.Fatal("only extension/dependency DLLs should be retained", entries, err)
			}
		})
	}
}

func TestSwooleCatalogMatching(t *testing.T) {
	body := []byte(`<a href="php_swoole-6.3.0-8.5-nts-vs17-x64.zip">NTS</a>
<a href="php_swoole-6.3.0-8.5-ts-vs17-x64.zip">TS</a>
<a href="php_swoole-6.3.0-8.4-nts-vs17-x64.zip">8.4</a>
<a href="php_swoole-6.3.0-8.5-nts-vs17-x64.zip">duplicate</a>
<a href="php_swoole-6.3.0RC2-8.5-nts-vs17-x64.zip">preview</a>
<a href="php_redis-6.3.0-8.5-nts-vs17-x64.zip">other extension</a>`)
	items := peclExtensionArtifacts(body, "swoole", "6.3.0")
	if len(items) != 3 {
		t.Fatalf("expected 3 stable Swoole builds, got %+v", items)
	}
	base := PHPProbe{Version: "8.5.12", Bits: 64, Build: "API20250925,NTS,VS17"}
	matches := 0
	for _, a := range items {
		if a.Kind != "extension" || validateExtensionArtifact(a) != nil || !trustedExtensionSource(a.Sources[0].URL) {
			t.Fatalf("Swoole cannot pass installation validation: %+v", a)
		}
		if extensionCompatible(a, base) {
			matches++
			if a.ThreadSafe || a.PHPBranch != "8.5" {
				t.Fatal("incompatible build selected", a)
			}
		}
	}
	if matches != 1 {
		t.Fatalf("expected one compatible build, got %d", matches)
	}
	a := items[0]
	a.Kind = "zend"
	if validateExtensionArtifact(a) == nil {
		t.Fatal("Swoole accepted as a Zend extension")
	}
	for _, address := range []string{
		"https://downloads.php.net.evil/~windows/pecl/releases/swoole/6.3.0/php_swoole-6.3.0-8.5-nts-vs17-x64.zip",
		"http://downloads.php.net/~windows/pecl/releases/swoole/6.3.0/php_swoole-6.3.0-8.5-nts-vs17-x64.zip",
		"https://downloads.php.net/~windows/pecl/releases/unknown/6.3.0/php_swoole-6.3.0-8.5-nts-vs17-x64.zip",
	} {
		if trustedExtensionSource(address) {
			t.Fatal("untrusted source accepted", address)
		}
	}
}

func TestSwooleSeedAvailability(t *testing.T) {
	for _, branch := range []string{"8.2", "8.3", "8.4", "8.5"} {
		t.Run(branch, func(t *testing.T) {
			for _, a := range extensionSeed() {
				if a.Name != "swoole" || a.PHPBranch != branch || a.ThreadSafe || a.Bits != 64 {
					continue
				}
				if a.ID != extensionArtifactID(a) || !validHash(a.SHA256) || validateExtensionArtifact(a) != nil {
					t.Fatal("invalid seed artifact", a)
				}
				if len(a.Sources) != 1 || !trustedExtensionSource(a.Sources[0].URL) {
					t.Fatal("seed lacks official source", a)
				}
				return
			}
			t.Fatal("no Swoole seed for PHP", branch)
		})
	}
}

type swooleCatalogTransport func(*http.Request) (*http.Response, error)

func (f swooleCatalogTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSwooleCatalogRefresh(t *testing.T) {
	client := &http.Client{Transport: swooleCatalogTransport(func(r *http.Request) (*http.Response, error) {
		body := ""
		switch r.URL.Path {
		case "/~windows/pecl/releases/swoole/":
			body = `<a href="6.3.0/">stable</a><a href="6.4.0RC1/">preview</a>`
		case "/~windows/pecl/releases/swoole/6.3.0/":
			body = `<a href="php_swoole-6.3.0-8.5-nts-vs17-x64.zip">download</a>`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}
	items, warnings := fetchPHPOnlineCatalog(context.Background(), client, PHPProbe{Version: "8.5.12", Bits: 64, Build: "API20250925,NTS,VS17"})
	if len(warnings) != 0 || len(items) != 1 || items[0].Name != "swoole" || items[0].Version != "6.3.0" {
		t.Fatalf("refresh did not discover stable Swoole: items=%+v warnings=%v", items, warnings)
	}
}
