//go:build !windows && !linux

package panel

import "fmt"

func readUserAndSystemPath() (string, string, error) {
	return "", "", fmt.Errorf("用户 PATH 功能不受当前操作系统支持")
}
func writeUserPath(string) error {
	return fmt.Errorf("用户 PATH 功能不受当前操作系统支持")
}
