//go:build linux

package main

import (
	"os/exec"
	"path/filepath"
	"phpanel/internal/panel"
)

func openLocation(location panel.Location) error {
	target := location.Path
	if location.IsFile {
		target = filepath.Dir(target)
	}
	command := exec.Command("xdg-open", target)
	if err := command.Start(); err != nil {
		return err
	}
	go func() { _ = command.Wait() }()
	return nil
}
