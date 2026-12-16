//go:build linux

package updater

import "fmt"

func releasePlatformName() (string, error) {
	return "linux-x64", nil
}

func releaseAssetFor(version, mode string) (asset, kind, alternate string, err error) {
	if mode != ModeInstalled && mode != ModePortable && mode != ModeDevelopment {
		return "", "", "", fmt.Errorf("未知的应用运行方式")
	}
	kind = mode
	if kind == ModeDevelopment {
		kind = ModePortable
	}
	return "PHPanel-" + version + "-linux-x64.tar.gz", kind, "", nil
}
