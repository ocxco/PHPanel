//go:build linux

package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"time"
)

type nginxRuntimeRequest struct {
	Method string `json:"method"`
}
type nginxRuntimeResponse struct {
	Error string `json:"error,omitempty"`
}

func requestNginxReload(root string, i Instance) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := dialRuntimeSocket(ctx, "nginx", root, i.ID, 15*time.Second)
	if runtimeSocketMissing(err) {
		return fmt.Errorf("Nginx 服务未提供重载通道，请更新 %s 并停止、重新启动 Nginx 系统服务后重试", serviceHelperName())
	}
	if err != nil {
		return fmt.Errorf("无法连接 Nginx 服务重载通道: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if err := json.NewEncoder(conn).Encode(nginxRuntimeRequest{Method: "reload"}); err != nil {
		return err
	}
	var response nginxRuntimeResponse
	if err := json.NewDecoder(io.LimitReader(conn, 64*1024)).Decode(&response); err != nil {
		return fmt.Errorf("读取 Nginx 服务重载结果失败: %w", err)
	}
	if response.Error != "" {
		return fmt.Errorf("%s", response.Error)
	}
	return nil
}

func serveNginxRuntime(m *Manager, i Instance, proc *managedProcess) (runtimeServer, error) {
	listener, err := listenRuntimeSocket("nginx", m.root, i.ID)
	if err != nil {
		return nil, fmt.Errorf("无法建立 Nginx 本地重载通道: %w", err)
	}
	go func() {
		for {
			conn, err := listener.(*runtimeSocketListener).Accept()
			if err != nil {
				return
			}
			go handleNginxRuntime(m, i, proc, conn)
		}
	}()
	return listener, nil
}

func handleNginxRuntime(m *Manager, i Instance, proc *managedProcess, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	var request nginxRuntimeRequest
	if err := json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&request); err != nil {
		return
	}
	var err error
	if request.Method != "reload" {
		err = fmt.Errorf("不支持的 Nginx 管理操作")
	} else {
		err = m.reloadOwnedNginx(i, proc)
	}
	response := nginxRuntimeResponse{}
	if err != nil {
		response.Error = err.Error()
	}
	_ = json.NewEncoder(conn).Encode(response)
}

func (m *Manager) reloadOwnedNginx(i Instance, proc *managedProcess) error {
	m.mu.Lock()
	if m.closing || proc == nil || m.processes[i.ID] != proc || m.operations[i.ID] {
		m.mu.Unlock()
		return fmt.Errorf("Nginx 已退出或正在变更，请稍后重试")
	}
	m.operations[i.ID] = true
	m.wg.Add(1)
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.operations, i.ID)
		m.mu.Unlock()
		m.wg.Done()
	}()
	current, pkg, err := m.lookupInstance(i.ID)
	if err != nil {
		return err
	}
	return m.reloadSiteConfig(siteConfigChange{instance: current, pkg: pkg, path: filepath.Join(current.Path, "config", "nginx.conf")})
}
