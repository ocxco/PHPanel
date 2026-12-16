//go:build linux

package main

import (
	_ "embed"
	"os"

	"github.com/wailsapp/wails/v2/pkg/options"
	wailslinux "github.com/wailsapp/wails/v2/pkg/options/linux"
)

//go:embed build/appicon.png
var linuxAppIcon []byte

func configurePlatformOptions(appOptions *options.App, _ string) {
	policy := wailslinux.WebviewGpuPolicyAlways
	if os.Getenv("PHPANEL_SOFTWARE_RENDERING") != "0" {
		policy = wailslinux.WebviewGpuPolicyNever
	}
	appOptions.Linux = &wailslinux.Options{
		Icon:             linuxAppIcon,
		WebviewGpuPolicy: policy,
		ProgramName:      "PHPanel",
	}
}
