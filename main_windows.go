//go:build windows

package main

import (
	"os"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

func configurePlatformOptions(appOptions *options.App, webviewProfile string) {
	appOptions.Windows = &windows.Options{
		WebviewGpuIsDisabled: os.Getenv("PHPANEL_SOFTWARE_RENDERING") != "0",
		WebviewUserDataPath:  webviewProfile,
	}
}
