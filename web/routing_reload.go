package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"trojan/core"
)

// checkRoutingHotReload 单独探测热更新能力，避免旧内核静默回退到全量重启。
func checkRoutingHotReload(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, core.CoreBinaryPath(), "-user-routing-reload-capabilities").Output()
	var result struct {
		// Reload 是内核声明的热更新接口版本。
		Reload int `json:"user_routing_reload"`
	}
	if err != nil || json.Unmarshal(data, &result) != nil || result.Reload != 1 {
		return fmt.Errorf("需要升级支持热更新的二开 trojan-go 内核；不会自动重启服务")
	}
	return nil
}

// reloadRoutingEngine 通过配置旁的私有 Unix socket 请求更新，不修改服务或监听端口。
func reloadRoutingEngine(ctx context.Context, userHash string) error {
	path, err := filepath.Abs(core.ServerConfigPath())
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("无法读取待应用配置")
	}
	digest := sha256.Sum256(data)
	body, _ := json.Marshal(map[string]string{"config_sha256": hex.EncodeToString(digest[:]), "user_hash": userHash})
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	transport := &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path+".routing.sock")
	}}
	defer transport.CloseIdleConnections()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://routing/reload", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Transport: transport}).Do(request)
	if err != nil {
		return fmt.Errorf("无法连接内核热更新接口，请确认运行中的内核已升级并使用同一配置路径")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("内核未接受路由更新（HTTP %d），未确认应用，请重试", response.StatusCode)
	}
	var result struct {
		// OK 表示内核已完成原子切换。
		OK bool `json:"ok"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 1024)).Decode(&result) != nil || !result.OK {
		return fmt.Errorf("内核热更新应答无效")
	}
	return nil
}
