//go:build linux

package panel

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func lockDataRoot(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = file.Close()
		if err == unix.EWOULDBLOCK || err == unix.EAGAIN {
			return nil, fmt.Errorf("无法独占数据目录（可能有另一个 PHPanel 正在运行）")
		}
		return nil, fmt.Errorf("无法锁定数据目录: %w", err)
	}
	return file, nil
}
