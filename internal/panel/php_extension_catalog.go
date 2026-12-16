package panel

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

//go:embed php_extension_catalog.seed.json
var extensionSeedJSON []byte

func extensionSeed() []PHPExtensionArtifact {
	if runtime.GOOS != "windows" {
		return []PHPExtensionArtifact{}
	}
	items := []PHPExtensionArtifact{}
	_ = json.Unmarshal(extensionSeedJSON, &items)
	return items
}

type PHPOnlineExtensions struct {
	Query          string                  `json:"query"`
	ReleaseChannel string                  `json:"releaseChannel"`
	Extension      *PHPOnlineExtensionInfo `json:"extension,omitempty"`
	Version        string                  `json:"version"`
	Build          string                  `json:"build"`
	ZendBuild      string                  `json:"zendBuild"`
	Items          []PHPExtensionArtifact  `json:"items"`
	UpdatedAt      string                  `json:"updatedAt"`
	Warnings       []string                `json:"warnings"`
}

var peclVersionPattern = regexp.MustCompile(`href=["'](` + phpExtensionVersionExpression + `)/["']`)
var peclExtensionPattern = regexp.MustCompile(`^php_([a-z][a-z0-9_]*)-(` + phpExtensionVersionExpression + `)-([0-9]+\.[0-9]+)-(nts|ts)-(vc[0-9]+|vs[0-9]+)-(x64|x86)\.zip$`)
var peclHrefPattern = regexp.MustCompile(`href=["']([^"'/]+\.zip)["']`)
var xdebugLinkPattern = regexp.MustCompile(`<a\s+title="SHA256:(?:&nbsp;|\s)*([a-fA-F0-9]{64})"\s+href=['"](/files/[^'"]+\.dll)['"]`)
var xdebugFilePattern = regexp.MustCompile(`^php_xdebug-(` + phpExtensionVersionExpression + `)-([0-9]+\.[0-9]+)-(nts|ts)-(vs[0-9]+|vc[0-9]+)-x86_64\.dll$`)

func peclExtensionArtifacts(body []byte, name, version string) []PHPExtensionArtifact {
	out := []PHPExtensionArtifact{}
	if !validPHPExtensionName(name) || !phpExtensionVersionPattern.MatchString(version) {
		return out
	}
	seen := map[string]bool{}
	for _, href := range peclHrefPattern.FindAllStringSubmatch(string(body), 300) {
		file := href[1]
		parts := peclExtensionPattern.FindStringSubmatch(file)
		if len(parts) == 0 || parts[1] != name || !strings.EqualFold(parts[2], version) || seen[file] {
			continue
		}
		seen[file] = true
		bits := 64
		if parts[6] == "x86" {
			bits = 32
		}
		kind := phpExtensionInfo(name).Kind
		a := PHPExtensionArtifact{Name: name, Version: parts[2], ReleaseChannel: phpExtensionReleaseChannel(parts[2]), PHPBranch: parts[3], ThreadSafe: parts[4] == "ts", Bits: bits, Compiler: parts[5], Kind: kind, Format: "zip", Publisher: "PHP Windows / PECL", Verification: "PHP 官方 HTTPS 来源；安装后记录 SHA-256", Sources: []Source{{Name: "PHP Windows 官方", URL: "https://downloads.php.net/~windows/pecl/releases/" + name + "/" + version + "/" + file}}}
		a.ID = extensionArtifactID(a)
		out = append(out, a)
	}
	return out
}
func xdebugExtensionArtifacts(body []byte) []PHPExtensionArtifact {
	out := []PHPExtensionArtifact{}
	seen := map[string]bool{}
	for _, link := range xdebugLinkPattern.FindAllStringSubmatch(string(body), 200) {
		parts := xdebugFilePattern.FindStringSubmatch(strings.TrimPrefix(link[2], "/files/"))
		if len(parts) == 0 {
			continue
		}
		a := PHPExtensionArtifact{Name: "xdebug", Version: parts[1], ReleaseChannel: phpExtensionReleaseChannel(parts[1]), PHPBranch: parts[2], ThreadSafe: parts[3] == "ts", Bits: 64, Compiler: parts[4], Kind: "zend", Format: "dll", Publisher: "Xdebug 官方", SHA256: strings.ToLower(link[1]), Verification: "Xdebug 官方发布 SHA-256", Sources: []Source{{Name: "Xdebug 官方", URL: "https://xdebug.org" + link[2]}}}
		a.ID = extensionArtifactID(a)
		if !seen[a.ID] {
			out = append(out, a)
			seen[a.ID] = true
		}
	}
	return out
}
func (m *Manager) GetPHPOnlineExtensions(key string, refresh bool) (PHPOnlineExtensions, error) {
	return m.phpOnlineExtensions(key, "", "stable", refresh)
}

func (m *Manager) SearchPHPOnlineExtensions(key, query string, refresh bool) (PHPOnlineExtensions, error) {
	return m.SearchPHPOnlineExtensionsByChannel(key, query, "stable", refresh)
}

func (m *Manager) SearchPHPOnlineExtensionsByChannel(key, query, channel string, refresh bool) (PHPOnlineExtensions, error) {
	channel, err := normalizePHPExtensionChannel(channel)
	if err != nil {
		return PHPOnlineExtensions{}, err
	}
	name, err := normalizePHPExtensionQuery(query)
	if err != nil {
		return PHPOnlineExtensions{}, err
	}
	return m.phpOnlineExtensions(key, name, channel, refresh)
}

func (m *Manager) phpOnlineExtensions(key, name, channel string, refresh bool) (PHPOnlineExtensions, error) {
	i, p, release, err := m.reservePHPOperation(key)
	if err != nil {
		return PHPOnlineExtensions{}, err
	}
	base, _, err := probePHP(p, "", "", i.Path)
	release()
	if err != nil {
		return PHPOnlineExtensions{}, err
	}
	if runtime.GOOS != "windows" {
		report := PHPOnlineExtensions{Query: name, ReleaseChannel: channel, Version: base.Version, Build: base.Build, ZendBuild: base.ZendBuild, Items: []PHPExtensionArtifact{}, Warnings: []string{"当前系统不提供在线预编译扩展目录；请在搜索结果中导入与当前 PHP ABI 匹配的 .so 扩展，或通过系统包管理器安装"}}
		if name != "" {
			info := phpExtensionInfo(name)
			report.Extension = &info
			report.Items = []PHPExtensionArtifact{{
				ID: "php-extension-local-" + name + "-" + base.Version, Name: name, Version: "local",
				ReleaseChannel: phpExtensionReleaseChannel("0.0.0"), PHPBranch: phpBranch(base.Version), ThreadSafe: base.ThreadSafe, Bits: base.Bits,
				Compiler: phpCompiler(base.Build), Kind: info.Kind, Format: extensionBinaryFormat, Publisher: "本地导入", Verification: "本地导入并校验实际加载",
				Sources: []Source{},
			}}
		}
		return report, nil
	}
	buildKey := extensionBuildKey(base)
	state := m.Snapshot()
	if name != "" {
		buildKey += "/" + name
		if channel != "stable" {
			buildKey += "/" + channel
		}
		updated, parseErr := time.Parse(time.RFC3339, state.ExtensionCatalogUpdated[buildKey])
		hours := state.Settings.CatalogUpdateHours
		if hours <= 0 {
			hours = 6
		}
		refresh = refresh || parseErr != nil || state.Settings.CatalogAutoUpdate && time.Since(updated) > time.Duration(hours)*time.Hour
	}
	warnings := []string{}
	if refresh {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		m.mu.Lock()
		if m.closing || m.extensionRefresh[buildKey] != nil || len(m.extensionRefresh) >= 4 {
			m.mu.Unlock()
			cancel()
			return PHPOnlineExtensions{}, fmt.Errorf("扩展目录正在刷新或应用正在退出")
		}
		m.extensionRefresh[buildKey] = cancel
		m.wg.Add(1)
		m.mu.Unlock()
		defer func() { cancel(); m.mu.Lock(); delete(m.extensionRefresh, buildKey); m.mu.Unlock(); m.wg.Done() }()
		client := m.httpClient()
		defer client.CloseIdleConnections()
		var items []PHPExtensionArtifact
		if name != "" {
			fetcher := m.extensionSearchFetcher
			if fetcher == nil {
				fetcher = fetchPHPOnlineExtensionByChannel
			}
			items, warnings = fetcher(ctx, client, base, name, channel)
		} else if m.extensionCatalogFetcher != nil {
			items, warnings = m.extensionCatalogFetcher(ctx, client, base)
		} else {
			items, warnings = fetchPHPOnlineCatalog(ctx, client, base, extensionCatalogNames(state.ExtensionArtifacts)...)
		}
		if err = m.change(func(s *State) error {
			mergeExtensionArtifacts(s, items)
			if len(warnings) == 0 {
				s.ExtensionCatalogUpdated[buildKey] = timestamp()
			}
			return nil
		}); err != nil {
			return PHPOnlineExtensions{}, err
		}
	}
	state = m.Snapshot()
	items := []PHPExtensionArtifact{}
	for _, a := range state.ExtensionArtifacts {
		if (name == "" || a.Name == name) && extensionCompatible(a, base) && phpExtensionMatchesChannel(a.Version, channel) {
			a.ReleaseChannel = phpExtensionReleaseChannel(a.Version)
			items = append(items, a)
		}
	}
	sort.Slice(items, func(a, b int) bool {
		if items[a].Name != items[b].Name {
			return items[a].Name < items[b].Name
		}
		if items[a].Version != items[b].Version {
			return phpExtensionVersionLess(items[b].Version, items[a].Version)
		}
		return items[a].Format == "dll" && items[b].Format != "dll"
	})
	report := PHPOnlineExtensions{Query: name, ReleaseChannel: channel, Version: base.Version, Build: base.Build, ZendBuild: base.ZendBuild, Items: items, Warnings: warnings, UpdatedAt: state.ExtensionCatalogUpdated[buildKey]}
	if name != "" {
		info := phpExtensionInfo(name)
		report.Extension = &info
	}
	return report, nil
}
func trustedExtensionSource(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Host == "downloads.php.net" {
		const root = "/~windows/pecl/releases/"
		if !strings.HasPrefix(u.Path, root) || u.RawPath != "" {
			return false
		}
		parts := strings.Split(strings.TrimPrefix(u.Path, root), "/")
		if len(parts) != 3 || !validPHPExtensionName(parts[0]) || !phpExtensionVersionPattern.MatchString(parts[1]) {
			return false
		}
		file := peclExtensionPattern.FindStringSubmatch(parts[2])
		return len(file) != 0 && file[1] == parts[0] && strings.EqualFold(file[2], parts[1])
	}
	return u.Host == "xdebug.org" && strings.HasPrefix(u.Path, "/files/") && xdebugFilePattern.MatchString(strings.TrimPrefix(u.Path, "/files/"))
}

func trustedExtensionArtifactSource(address string, artifact PHPExtensionArtifact) bool {
	if !trustedExtensionSource(address) {
		return false
	}
	u, _ := url.Parse(address)
	if u.Host == "downloads.php.net" {
		parts := peclExtensionPattern.FindStringSubmatch(u.Path[strings.LastIndex(u.Path, "/")+1:])
		return artifact.Name == parts[1] && strings.EqualFold(artifact.Version, parts[2]) && artifact.PHPBranch == parts[3] && artifact.ThreadSafe == (parts[4] == "ts") && artifact.Compiler == parts[5] && artifact.Bits == map[string]int{"x64": 64, "x86": 32}[parts[6]] && artifact.Format == "zip"
	}
	parts := xdebugFilePattern.FindStringSubmatch(strings.TrimPrefix(u.Path, "/files/"))
	return artifact.Name == "xdebug" && strings.EqualFold(artifact.Version, parts[1]) && artifact.PHPBranch == parts[2] && artifact.ThreadSafe == (parts[3] == "ts") && artifact.Compiler == parts[4] && artifact.Bits == 64 && artifact.Format == "dll"
}
func (m *Manager) AddPHPExtensionMirror(artifactID, name, address, hash string) error {
	if !validLabel(name) || !validCatalogURL(address) {
		return fmt.Errorf("镜像名称不能为空，地址须为 HTTPS")
	}
	return m.change(func(s *State) error {
		for n := range s.ExtensionArtifacts {
			a := &s.ExtensionArtifacts[n]
			if a.ID != artifactID {
				continue
			}
			if a.SHA256 == "" {
				if !validHash(hash) {
					return fmt.Errorf("此构建尚无已知摘要，请填写可信的 SHA-256 后再使用镜像")
				}
				a.SHA256 = strings.ToLower(hash)
				a.Verification = "用户提供 SHA-256"
			} else if hash != "" && !strings.EqualFold(hash, a.SHA256) {
				return fmt.Errorf("镜像摘要与已有制品不一致")
			}
			if len(a.Sources) >= 12 {
				return fmt.Errorf("下载来源最多 12 个")
			}
			for _, s := range a.Sources {
				if s.URL == address {
					return nil
				}
			}
			a.Sources = append(a.Sources, Source{Name: "自定义 · " + name, URL: address})
			return nil
		}
		return fmt.Errorf("扩展制品不存在")
	})
}
