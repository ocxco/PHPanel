//go:build linux

package panel

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

type runtimeSocketListener struct {
	*net.UnixListener
	path string
}

func (l *runtimeSocketListener) Close() error {
	if l == nil || l.UnixListener == nil {
		return nil
	}
	err := l.UnixListener.Close()
	_ = os.Remove(l.path)
	return err
}

func runtimeSocketDirectory() (string, error) {
	dir := filepath.Join(os.TempDir(), "phpanel-"+strconv.Itoa(os.Getuid()))
	if len(dir) > 72 {
		dir = filepath.Join("/tmp", "phpanel-"+strconv.Itoa(os.Getuid()))
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("PHPanel 运行时目录不安全: %s", dir)
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && int(stat.Uid) != os.Getuid() {
		return "", fmt.Errorf("PHPanel 运行时目录不属于当前用户")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}

func runtimeSocketPath(kind, root, id string) (string, error) {
	dir, err := runtimeSocketDirectory()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(filepath.Clean(root) + "\x00" + id))
	path := filepath.Join(dir, kind+"-"+fmt.Sprintf("%x", sum[:12])+".sock")
	if len(path) >= 104 {
		return "", fmt.Errorf("运行时套接字路径过长")
	}
	return path, nil
}

func dialRuntimeSocket(ctx context.Context, kind, root, id string, timeout time.Duration) (net.Conn, error) {
	path, err := runtimeSocketPath(kind, root, id)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: timeout}
	return dialer.DialContext(ctx, "unix", path)
}

func runtimeSocketMissing(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED)
}

func listenRuntimeSocket(kind, root, id string) (runtimeServer, error) {
	path, err := runtimeSocketPath(kind, root, id)
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(path); err == nil {
		conn, dialErr := net.DialTimeout("unix", path, 200*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			return nil, fmt.Errorf("此实例的管理通道已被占用")
		}
		_ = os.Remove(path)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0600); err != nil {
		_ = listener.Close()
		_ = os.Remove(path)
		return nil, err
	}
	return &runtimeSocketListener{UnixListener: listener, path: path}, nil
}
