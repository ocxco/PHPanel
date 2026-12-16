package updater

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// ParseChecksum extracts one unambiguous SHA-256 digest for the named published asset.
func ParseChecksum(manifest []byte, filename string) (string, error) {
	if strings.ContainsAny(filename, `/\\`) || filename == "" {
		return "", fmt.Errorf("更新文件名无效")
	}
	var found string
	scanner := bufio.NewScanner(bytes.NewReader(manifest))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		if name != filename {
			continue
		}
		raw := fields[0]
		if len(raw) != sha256.Size*2 {
			return "", fmt.Errorf("更新校验清单格式无效")
		}
		if _, err := hex.DecodeString(raw); err != nil {
			return "", fmt.Errorf("更新校验清单格式无效")
		}
		raw = strings.ToLower(raw)
		if found != "" && found != raw {
			return "", fmt.Errorf("更新校验清单包含冲突的摘要")
		}
		found = raw
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("更新校验清单中没有 %s", filename)
	}
	return found, nil
}
