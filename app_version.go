package main

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
)

//go:embed frontend/package.json
var frontendPackageJSON []byte

var (
	versionOnce    sync.Once
	versionCurrent string
)

// currentAppVersion reads the same package.json that Vite exposes as __APP_VERSION__.
func currentAppVersion() string {
	versionOnce.Do(func() {
		var metadata struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(frontendPackageJSON, &metadata) == nil {
			versionCurrent = strings.TrimSpace(metadata.Version)
		}
		if versionCurrent == "" {
			versionCurrent = "0.0.0"
		}
	})
	return versionCurrent
}
