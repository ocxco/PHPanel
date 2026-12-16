//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxXDGAutostartEntry(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	registry := linuxStartupRegistry{}
	entry, err := registry.Read()
	if err != nil || entry.Exists {
		t.Fatal(entry, err)
	}
	command := startupCommand("/opt/PHPanel App/PHPanel", "/home/user/Data Dir")
	if !strings.Contains(command, "\"/opt/PHPanel App/PHPanel\"") || !strings.Contains(command, "\"--phpanel-data-root=/home/user/Data Dir\"") {
		t.Fatal(command)
	}
	if err := registry.Write(autorunEntry{Exists: true, Value: command, Kind: 1}); err != nil {
		t.Fatal(err)
	}
	entry, err = registry.Read()
	if err != nil || !entry.Exists || entry.Value != command {
		t.Fatal(entry, err)
	}
	body, err := os.ReadFile(filepath.Join(config, "autostart", "PHPanel.desktop"))
	if err != nil || !strings.Contains(string(body), "X-PHPanel-Managed=true") {
		t.Fatal(string(body), err)
	}
	if err := registry.Write(autorunEntry{}); err != nil {
		t.Fatal(err)
	}
	entry, err = registry.Read()
	if err != nil || entry.Exists {
		t.Fatal(entry, err)
	}
}
