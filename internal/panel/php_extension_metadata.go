package panel

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Metadata only customizes presentation and exceptional providers. A package
// absent from this file uses the generic PECL discovery/installation pipeline.
//
//go:embed php_extension_metadata.json
var phpExtensionMetadataJSON []byte

type PHPOnlineExtensionInfo struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Warning     string `json:"warning"`
	Kind        string `json:"kind"`
	Provider    string `json:"provider"`
}

var phpExtensionMetadata = func() map[string]PHPOnlineExtensionInfo {
	metadata := map[string]PHPOnlineExtensionInfo{}
	if err := json.Unmarshal(phpExtensionMetadataJSON, &metadata); err != nil {
		panic("invalid embedded PHP extension metadata: " + err.Error())
	}
	return metadata
}()

var phpExtensionNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var phpExtensionVersionPattern = regexp.MustCompile(`^` + phpExtensionVersionExpression + `$`)
var phpExtensionBranchPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)
var phpExtensionCompilerPattern = regexp.MustCompile(`^(?:vc|vs)[0-9]+$`)

func validPHPExtensionName(name string) bool {
	if !phpExtensionNamePattern.MatchString(name) {
		return false
	}
	switch name {
	case "con", "prn", "aux", "nul":
		return false
	}
	return !(len(name) == 4 && (strings.HasPrefix(name, "com") || strings.HasPrefix(name, "lpt")) && name[3] >= '1' && name[3] <= '9')
}

func normalizePHPExtensionQuery(query string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(query))
	name = strings.TrimSuffix(name, ".dll")
	name = strings.TrimSuffix(name, ".so")
	name = strings.TrimPrefix(name, "php_")
	if !validPHPExtensionName(name) {
		return "", fmt.Errorf("请输入有效的 PECL 扩展名称，仅支持字母、数字和下划线，最长 64 个字符")
	}
	return name, nil
}

func phpExtensionInfo(name string) PHPOnlineExtensionInfo {
	info := phpExtensionMetadata[name]
	info.Name = name
	if info.Title == "" {
		info.Title = name
	}
	if info.Description == "" {
		info.Description = "查找与当前 PHP 构建兼容的扩展发行包。"
	}
	if info.Kind == "" {
		info.Kind = "extension"
	}
	if info.Provider == "" {
		info.Provider = "pecl"
	}
	return info
}
