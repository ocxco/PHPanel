package panel

import (
	"fmt"
	"regexp"
	"strings"
)

// PECL release suffixes are case insensitive; directory and ZIP casing can differ.
const phpExtensionVersionExpression = `[0-9]+(?:\.[0-9]+){1,3}(?:-?(?i:alpha|beta|rc)[0-9]*)?`

var phpExtensionVersionParts = regexp.MustCompile(`(?i)^([0-9]+(?:\.[0-9]+){1,3})(?:-?(alpha|beta|rc)([0-9]*))?$`)

func normalizePHPExtensionChannel(channel string) (string, error) {
	channel = strings.ToLower(strings.TrimSpace(channel))
	if channel == "" {
		channel = "stable"
	}
	switch channel {
	case "stable", "rc", "beta", "alpha", "all":
		return channel, nil
	}
	return "", fmt.Errorf("无效的扩展发布通道，请选择稳定版、候选版（RC）、测试版（Beta）、早期测试版（Alpha）或全部版本")
}

func phpExtensionReleaseChannel(version string) string {
	parts := phpExtensionVersionParts.FindStringSubmatch(version)
	if len(parts) == 0 {
		return ""
	}
	if parts[2] == "" {
		return "stable"
	}
	return strings.ToLower(parts[2])
}

func phpExtensionMatchesChannel(version, channel string) bool {
	actual := phpExtensionReleaseChannel(version)
	return actual != "" && (channel == "all" || channel == actual)
}

func phpExtensionChannelLabel(channel string) string {
	return map[string]string{"stable": "稳定版", "rc": "候选版（RC）", "beta": "测试版（Beta）", "alpha": "早期测试版（Alpha）", "all": "全部版本"}[channel]
}

func comparePHPExtensionNumber(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return strings.Compare(a, b)
}

func phpExtensionVersionLess(a, b string) bool {
	ap, bp := phpExtensionVersionParts.FindStringSubmatch(a), phpExtensionVersionParts.FindStringSubmatch(b)
	if len(ap) == 0 || len(bp) == 0 {
		return a < b
	}
	an, bn := strings.Split(ap[1], "."), strings.Split(bp[1], ".")
	for i := 0; i < max(len(an), len(bn)); i++ {
		x, y := "0", "0"
		if i < len(an) {
			x = an[i]
		}
		if i < len(bn) {
			y = bn[i]
		}
		if compared := comparePHPExtensionNumber(x, y); compared != 0 {
			return compared < 0
		}
	}
	rank := map[string]int{"alpha": 0, "beta": 1, "rc": 2, "": 3}
	ar, br := rank[strings.ToLower(ap[2])], rank[strings.ToLower(bp[2])]
	if ar != br {
		return ar < br
	}
	return comparePHPExtensionNumber(ap[3], bp[3]) < 0
}
