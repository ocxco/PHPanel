//go:build windows

package updater

import "fmt"

func releasePlatformName() (string, error) {
	return "windows-x64", nil
}

func releaseAssetFor(version, mode string) (asset, kind, alternate string, err error) {
	base := "PHPanel-" + version + "-windows-x64"
	if mode == ModeInstalled {
		return base + "-setup.exe", ModeInstalled, "", nil
	}
	if mode == ModePortable || mode == ModeDevelopment {
		return base + "-portable.zip", ModePortable, base + "-setup.exe", nil
	}
	return "", "", "", fmt.Errorf("未知的应用运行方式")
}
