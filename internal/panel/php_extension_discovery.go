package panel

import (
	"context"
	"net/http"
	"sort"
	"strings"
)

const phpExtensionVersionScanLimit = 64
const phpExtensionDiscoveryConcurrency = 4

func extensionCatalogNames(items []PHPExtensionArtifact) []string {
	seen := map[string]bool{}
	names := []string{}
	for _, a := range items {
		if validPHPExtensionName(a.Name) && !seen[a.Name] {
			seen[a.Name] = true
			names = append(names, a.Name)
		}
	}
	sort.Strings(names)
	return names
}

func fetchPHPOnlineExtension(ctx context.Context, client *http.Client, build PHPProbe, name string) ([]PHPExtensionArtifact, []string) {
	return fetchPHPOnlineExtensionByChannel(ctx, client, build, name, "stable")
}

func fetchPHPOnlineExtensionByChannel(ctx context.Context, client *http.Client, build PHPProbe, name, channel string) ([]PHPExtensionArtifact, []string) {
	items := []PHPExtensionArtifact{}
	warnings := []string{}
	var err error
	channel, err = normalizePHPExtensionChannel(channel)
	if err != nil {
		return items, []string{err.Error()}
	}
	if !validPHPExtensionName(name) {
		return items, []string{"扩展名称无效"}
	}
	if phpExtensionInfo(name).Provider == "xdebug" {
		if body, err := catalogueBody(ctx, client, "https://xdebug.org/download", 2<<20); err == nil {
			candidates := []PHPExtensionArtifact{}
			for _, a := range xdebugExtensionArtifacts(body) {
				if phpExtensionMatchesChannel(a.Version, channel) {
					candidates = append(candidates, a)
				}
			}
			for _, a := range candidates {
				if extensionCompatible(a, build) {
					return candidates, warnings
				}
			}
		}
	}
	root := "https://downloads.php.net/~windows/pecl/releases/" + name + "/"
	body, err := catalogueBody(ctx, client, root, 2<<20)
	if err != nil {
		if strings.Contains(err.Error(), "HTTP 404") {
			return items, []string{"PHP 官方目录中未找到 " + name + " 的 Windows 发行包，请确认 PECL 扩展名称"}
		}
		return items, []string{name + " 目录查询失败：" + err.Error()}
	}
	versions := []string{}
	seen := map[string]bool{}
	for _, match := range peclVersionPattern.FindAllStringSubmatch(string(body), 2000) {
		if !seen[strings.ToLower(match[1])] && phpExtensionMatchesChannel(match[1], channel) {
			seen[strings.ToLower(match[1])] = true
			versions = append(versions, match[1])
		}
	}
	sort.Slice(versions, func(i, j int) bool { return phpExtensionVersionLess(versions[j], versions[i]) })
	limited := len(versions) > phpExtensionVersionScanLimit
	if limited {
		versions = versions[:phpExtensionVersionScanLimit]
	}
	// Search newest-first in bounded batches. Unlike a fixed four-release
	// window this also finds compatible releases for older PHP branches.
	for start := 0; start < len(versions); start += phpExtensionDiscoveryConcurrency {
		if ctx.Err() != nil {
			warnings = append(warnings, name+" 查询超时或已取消，请重试")
			return items, warnings
		}
		end := min(start+phpExtensionDiscoveryConcurrency, len(versions))
		type result struct {
			items []PHPExtensionArtifact
			err   error
		}
		results := make([]chan result, end-start)
		for n, version := range versions[start:end] {
			results[n] = make(chan result, 1)
			go func(version string, output chan<- result) {
				page, err := catalogueBody(ctx, client, root+version+"/", 2<<20)
				output <- result{peclExtensionArtifacts(page, name, version), err}
			}(version, results[n])
		}
		matched := false
		for n, output := range results {
			r := <-output
			if r.err != nil && !matched {
				warnings = append(warnings, name+" "+versions[start+n]+" 目录查询失败："+r.err.Error())
			}
			for _, a := range r.items {
				if extensionCompatible(a, build) {
					matched = true
				}
			}
			items = append(items, r.items...)
		}
		if matched {
			return items, warnings
		}
	}
	if limited {
		warnings = append(warnings, "已检查所选通道（"+phpExtensionChannelLabel(channel)+"）的最新 64 个版本，仍未找到兼容构建；更早的发行包可能尚未检查")
	}
	return items, warnings
}

func fetchPHPOnlineCatalog(ctx context.Context, client *http.Client, build PHPProbe, names ...string) ([]PHPExtensionArtifact, []string) {
	if len(names) == 0 {
		names = extensionCatalogNames(extensionSeed())
	}
	items := []PHPExtensionArtifact{}
	warnings := []string{}
	for _, name := range names {
		candidates, notices := fetchPHPOnlineExtension(ctx, client, build, name)
		items = append(items, candidates...)
		warnings = append(warnings, notices...)
	}
	return items, warnings
}
