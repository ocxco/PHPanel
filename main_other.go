//go:build !windows && !linux

package main

import "github.com/wailsapp/wails/v2/pkg/options"

func configurePlatformOptions(*options.App, string) {}
