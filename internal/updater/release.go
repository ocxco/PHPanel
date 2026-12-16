package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Fetcher discovers the latest stable release from the project's GitHub repository.
type Fetcher struct {
	Client         *http.Client
	CurrentVersion string
	Mode           string
	APIURL         string
	DownloadPrefix string
}

// Release is a verified update candidate. SHA256 is obtained from the release checksum manifest.
type Release struct {
	Version      string
	TagName      string
	Title        string
	Notes        string
	URL          string
	PublishedAt  string
	AssetName    string
	AssetURL     string
	ChecksumName string
	ChecksumURL  string
	SHA256       string
	Size         int64
	Kind         string
	Compatible   bool
}

func normalizeVersion(value string) (string, error) {
	value = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(value, "v"), "V"))
	parts := strings.Split(value, ".")
	if len(parts) != 3 {
		return "", fmt.Errorf("版本号格式无效: %q", value)
	}
	for _, part := range parts {
		if part == "" || (len(part) > 1 && part[0] == '0') {
			return "", fmt.Errorf("版本号格式无效: %q", value)
		}
		if _, err := strconv.ParseUint(part, 10, 16); err != nil {
			return "", fmt.Errorf("版本号格式无效: %q", value)
		}
	}
	return value, nil
}

// IsNewer compares three-part release versions numerically.
func IsNewer(latest, current string) (bool, error) {
	a, err := normalizeVersion(latest)
	if err != nil {
		return false, err
	}
	b, err := normalizeVersion(current)
	if err != nil {
		return false, err
	}
	aa, bb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		x, _ := strconv.Atoi(aa[i])
		y, _ := strconv.Atoi(bb[i])
		if x != y {
			return x > y, nil
		}
	}
	return false, nil
}

type githubRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Size               int64  `json:"size"`
		Digest             string `json:"digest"`
	} `json:"assets"`
}

func (f Fetcher) get(ctx context.Context, address string, limit int64) ([]byte, http.Header, int, error) {
	client := f.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", RepoName+"/"+f.CurrentVersion)
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.Header, resp.StatusCode, fmt.Errorf("GitHub 返回 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, resp.Header, resp.StatusCode, err
	}
	if int64(len(body)) > limit {
		return nil, resp.Header, resp.StatusCode, fmt.Errorf("GitHub 响应过大")
	}
	return body, resp.Header, resp.StatusCode, nil
}

// Latest returns a newer compatible release and its checksum. A repository without a published release is up to date.
func (f Fetcher) Latest(ctx context.Context) (Release, bool, error) {
	current, err := normalizeVersion(f.CurrentVersion)
	if err != nil {
		return Release{}, false, err
	}
	api := f.APIURL
	if api == "" {
		api = defaultAPIURL
	}
	body, _, status, err := f.get(ctx, api, 2<<20)
	if status == http.StatusNotFound {
		return Release{}, false, nil
	}
	if err != nil {
		return Release{}, false, err
	}
	var doc githubRelease
	if err := json.Unmarshal(body, &doc); err != nil {
		return Release{}, false, fmt.Errorf("读取 GitHub 发行信息失败: %w", err)
	}
	if doc.Draft || doc.Prerelease {
		return Release{}, false, nil
	}
	version, err := normalizeVersion(doc.TagName)
	if err != nil {
		return Release{}, false, err
	}
	newer, err := IsNewer(version, current)
	if err != nil {
		return Release{}, false, err
	}
	if !newer {
		return Release{}, false, nil
	}
	prefix := f.DownloadPrefix
	if prefix == "" {
		prefix = defaultDownloadPrefix
	}
	base := "PHPanel-" + version + "-windows-x64"
	assetName := base + "-setup.exe"
	checksumName := base + "-SHA256SUMS.txt"
	portable := false
	if f.Mode == ModePortable || f.Mode == ModeDevelopment {
		assetName = base + "-portable.zip"
		portable = true
	}
	find := func(name string) (string, int64, bool) {
		for _, asset := range doc.Assets {
			if asset.Name == name && strings.HasPrefix(asset.BrowserDownloadURL, prefix) {
				return asset.BrowserDownloadURL, asset.Size, true
			}
		}
		return "", 0, false
	}
	assetURL, size, ok := find(assetName)
	if !ok {
		// A portable build can still be installed through the setup asset if only one format was published.
		alt := base + "-setup.exe"
		if assetName != alt {
			if candidate, candidateSize, found := find(alt); found {
				assetName, assetURL, size, portable = alt, candidate, candidateSize, false
				ok = true
			}
		}
	}
	if !ok {
		return Release{}, false, fmt.Errorf("版本 %s 没有 Windows x64 更新包", version)
	}
	checksumURL, _, ok := find(checksumName)
	if !ok {
		return Release{}, false, fmt.Errorf("版本 %s 缺少 SHA-256 校验清单，已停止自动更新", version)
	}
	checksumBody, _, _, err := f.get(ctx, checksumURL, 128<<10)
	if err != nil {
		return Release{}, false, fmt.Errorf("下载更新校验清单失败: %w", err)
	}
	sum, err := ParseChecksum(checksumBody, assetName)
	if err != nil {
		return Release{}, false, err
	}
	kind := ModeInstalled
	if portable {
		kind = ModePortable
	}
	if size <= 0 || size > MaxUpdateSize {
		return Release{}, false, fmt.Errorf("更新包大小无效")
	}
	title := doc.Name
	if strings.TrimSpace(title) == "" {
		title = "PHPanel " + version
	}
	return Release{
		Version: version, TagName: doc.TagName, Title: title, Notes: strings.TrimSpace(doc.Body), URL: doc.HTMLURL, PublishedAt: doc.PublishedAt,
		AssetName: assetName, AssetURL: assetURL, ChecksumName: checksumName, ChecksumURL: checksumURL, SHA256: sum, Size: size, Kind: kind, Compatible: true,
	}, true, nil
}

// CheckedAt returns the persisted time in the same format as the panel API.
func CheckedAt() string { return time.Now().Format(time.RFC3339) }
