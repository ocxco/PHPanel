//go:build linux

package panel

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/sys/unix"
)

type runtimeLease struct {
	file *os.File
	once sync.Once
}

// The lock is advisory and attached to an open file description, so the kernel
// releases it automatically if a GUI, service host or helper process crashes.
func acquireRuntimeLease(root string, i Instance) (*runtimeLease, error) {
	sum := sha256.Sum256([]byte(filepath.Clean(root) + "\x00" + instanceStartKey(i)))
	dir := filepath.Join(root, "state", "runtime", "leases")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, fmt.Sprintf("%x.lock", sum[:16]))
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = file.Close()
		if err == unix.EWOULDBLOCK || err == unix.EAGAIN {
			return nil, fmt.Errorf("此环境已有实例正在运行或变更（包括 systemd 系统服务）")
		}
		return nil, fmt.Errorf("无法取得实例运行锁: %w", err)
	}
	return &runtimeLease{file: file}, nil
}

func (l *runtimeLease) release() {
	if l == nil || l.file == nil {
		return
	}
	l.once.Do(func() {
		_ = unix.Flock(int(l.file.Fd()), unix.LOCK_UN)
		_ = l.file.Close()
	})
}
