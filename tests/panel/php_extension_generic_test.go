package panel

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestGenericPECLArtifacts(t *testing.T) {
	for _, name := range []string{"mongodb", "imagick", "yaml", "pdo_sqlsrv", "new_extension"} {
		t.Run(name, func(t *testing.T) {
			body := []byte(`<a href="php_` + name + `-2.3.1-8.5-nts-vs17-x64.zip">compatible</a>
<a href="php_` + name + `-2.3.1-8.5-ts-vs17-x64.zip">TS</a>
<a href="php_` + name + `-2.3.1-8.4-nts-vs17-x64.zip">old PHP</a>
<a href="php_` + name + `-2.3.1RC1-8.5-nts-vs17-x64.zip">preview</a>`)
			items := peclExtensionArtifacts(body, name, "2.3.1")
			if len(items) != 3 {
				t.Fatalf("extension absent from built-in lists was not discovered: %+v", items)
			}
			for _, a := range items {
				if err := validateExtensionArtifact(a); err != nil {
					t.Fatal("generic artifact rejected", err)
				}
				if !trustedExtensionSource(a.Sources[0].URL) {
					t.Fatal("official source rejected")
				}
			}
		})
	}
}

func TestGenericExtensionNames(t *testing.T) {
	for _, name := range []string{"yaml", "pdo_sqlsrv", "new_extension", "extension42"} {
		if !validPHPExtensionName(name) {
			t.Fatal("valid name rejected", name)
		}
	}
	for _, name := range []string{"", "../yaml", "yaml/../../other", "yaml.dll", "yaml?foo", "yaml%2fother", "CON", "con", "aux", "nul", "com1", "lpt9", "yaml ", "yaml\x00", strings.Repeat("a", 65)} {
		if validPHPExtensionName(name) {
			t.Fatal("unsafe extension name accepted", name)
		}
	}
}

func TestGenericPECLVersionFormats(t *testing.T) {
	for _, version := range []string{"1.0", "1.2.3", "1.2.3.4"} {
		items := peclExtensionArtifacts([]byte(`<a href="php_new_extension-`+version+`-8.5-nts-vs17-x64.zip">download</a>`), "new_extension", version)
		if len(items) != 1 || validateExtensionArtifact(items[0]) != nil {
			t.Fatal("stable numeric version rejected", version, items)
		}
	}
}

func TestGenericPECLSourceIdentity(t *testing.T) {
	items := peclExtensionArtifacts([]byte(`<a href="php_yaml-2.3.0-8.5-nts-vs17-x64.zip">download</a>`), "yaml", "2.3.0")
	if len(items) != 1 {
		t.Fatal("generic parser did not discover yaml")
	}
	a := items[0]
	for _, address := range []string{
		"https://downloads.php.net/~windows/pecl/releases/redis/2.3.0/php_yaml-2.3.0-8.5-nts-vs17-x64.zip",
		"https://downloads.php.net/~windows/pecl/releases/yaml/2.4.0/php_yaml-2.3.0-8.5-nts-vs17-x64.zip",
		"https://downloads.php.net/~windows/pecl/releases/yaml/2.3.0/../php_yaml-2.3.0-8.5-nts-vs17-x64.zip",
		"https://downloads.php.net/~windows/pecl/releases/yaml/2.3.0/php_yaml-2.3.0-8.4-nts-vs17-x64.zip",
		"https://downloads.php.net:444/~windows/pecl/releases/yaml/2.3.0/php_yaml-2.3.0-8.5-nts-vs17-x64.zip",
	} {
		copy := a
		copy.Sources = []Source{{Name: "official", URL: address}}
		if validateExtensionArtifact(copy) == nil {
			t.Fatal("source with wrong artifact identity accepted", address)
		}
	}
}

type genericExtensionTransport func(*http.Request) (*http.Response, error)

func (f genericExtensionTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGenericPECLStableFallback(t *testing.T) {
	var mu sync.Mutex
	requests := []string{}
	client := &http.Client{Transport: genericExtensionTransport(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		requests = append(requests, r.URL.Path)
		mu.Unlock()
		body := ""
		switch r.URL.Path {
		case "/~windows/pecl/releases/new_extension/":
			body = `<a href="3.0.0/">new</a><a href="2.9.0/">new</a><a href="2.8.0/">new</a><a href="2.7.0/">new</a><a href="2.6.0/">old PHP</a><a href="4.0.0RC1/">preview</a>`
		case "/~windows/pecl/releases/new_extension/2.6.0/":
			body = `<a href="php_new_extension-2.6.0-7.4-nts-vc15-x64.zip">compatible</a>`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}
	items, warnings := fetchPHPOnlineExtension(context.Background(), client, PHPProbe{Version: "7.4.33", Bits: 64, Build: "API20190902,NTS,VC15"}, "new_extension")
	if len(warnings) != 0 || len(items) != 1 || items[0].Version != "2.6.0" {
		t.Fatalf("failed to search beyond four releases: items=%+v warnings=%v", items, warnings)
	}
	for _, path := range requests {
		if strings.Contains(path, "RC") {
			t.Fatal("preview version queried", path)
		}
	}
}
