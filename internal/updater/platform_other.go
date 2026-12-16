//go:build !windows && !linux

package updater

import "fmt"

func releasePlatformName() (string, error) {
	return "", fmt.Errorf("当前操作系统不支持应用自动更新")
}

func releaseAssetFor(string, string) (string, string, string, error) {
	return "", "", "", fmt.Errorf("当前操作系统不支持应用自动更新")
}
