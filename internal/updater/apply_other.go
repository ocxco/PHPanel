//go:build !windows && !linux

package updater

import "fmt"

func Apply(ApplyRequest) error { return fmt.Errorf("自动安装更新仅支持 Windows") }
