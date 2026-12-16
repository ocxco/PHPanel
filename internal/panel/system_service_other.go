//go:build !windows && !linux

package panel

import "fmt"

func newSystemServiceBackend(string) systemServiceBackend { return nil }
func serveNginxRuntime(*Manager, Instance, *managedProcess) (runtimeServer, error) {
	return nil, nil
}
func RunSystemServiceHost(string, string, string) error {
	return fmt.Errorf("系统服务不受当前操作系统支持")
}
