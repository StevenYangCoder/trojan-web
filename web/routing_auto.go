package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"time"

	"github.com/gin-gonic/gin"
	"trojan/core"
	"trojan/internal/proxydial"
)

// checkRoutingOutbounds 防止旧内核收到无法识别的 HTTP/HTTPS 配置。
func checkRoutingOutbounds(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, core.CoreBinaryPath(), "-user-routing-outbound-capabilities").Output()
	var capability struct {
		// Version 是扩展出站协议能力版本。
		Version int `json:"user_routing_outbounds"`
	}
	if err != nil || json.Unmarshal(data, &capability) != nil || capability.Version != 1 {
		return fmt.Errorf("请先升级支持 HTTP/HTTPS 出站的二开内核（v0.3.0 或更新版本）")
	}
	return nil
}

// resolveRoutingProxy 通过真实握手自动识别，多个协议可用时固定优先 SOCKS5、HTTPS、HTTP。
func resolveRoutingProxy(ctx context.Context, node core.RoutingProxy) (core.RoutingProxy, error) {
	if node.Type != "auto" {
		return node, nil
	}
	for _, protocol := range []string{"socks5", "https", "http"} {
		if ctx.Err() != nil {
			break
		}
		attempt, cancel := context.WithTimeout(ctx, 3*time.Second)
		connection, err := proxydial.DialContext(attempt, proxydial.Config{Type: protocol, Server: node.Server, Port: node.Port, Username: node.Username, Password: node.Password}, "www.gstatic.com:443")
		cancel()
		if err == nil {
			connection.Close()
			node.Type = protocol
			if protocol != "socks5" {
				node.UDP = false
			}
			return node, nil
		}
	}
	return node, fmt.Errorf("自动识别失败：SOCKS5、HTTPS、HTTP 均未能完成上游认证和目标连接，请检查地址、端口、凭据及代理权限")
}

// commit 在一个请求中完成协议识别、保存及当前用户热更新，失败保留原配置。
func (h *routingHandlers) commit(c *gin.Context) {
	user, ok := h.owner(c)
	if !ok {
		return
	}
	request, ok := decodeRoutingRequest(c)
	if !ok {
		return
	}
	policy, err := core.ValidateRouting(request.RoutingPolicy)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": err.Error()})
		return
	}
	if h.checkHotReload == nil || h.reload == nil {
		c.JSON(http.StatusConflict, gin.H{"message": "请先升级支持热更新的内核"})
		return
	}
	if err = h.checkHotReload(c.Request.Context()); err != nil {
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
		return
	}

	// 每个保存请求均受总超时和共享并发上限保护，规则更新只探测明确标记为 auto 的节点。
	select {
	case proxyProbeSlots <- struct{}{}:
		defer func() { <-proxyProbeSlots }()
	default:
		c.JSON(http.StatusTooManyRequests, gin.H{"message": "配置处理繁忙，请稍后重试"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	snapshot, err := h.store.Get(user)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "读取当前配置失败"})
		return
	}
	if snapshot.Version != request.Version {
		c.JSON(http.StatusConflict, gin.H{"message": core.ErrRoutingConflict.Error()})
		return
	}
	resolve := h.resolveProxy
	if resolve == nil {
		resolve = resolveRoutingProxy
	}
	needsExtended := false
	for i, node := range policy.Proxies {
		if node.Type == "auto" {
			node, err = resolve(ctx, node)
			if err != nil {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"message": fmt.Sprintf("节点 %s：%s", policy.Proxies[i].Name, err.Error())})
				return
			}
			if node.Type != "socks5" && node.Type != "http" && node.Type != "https" {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "无法确定代理协议"})
				return
			}
			policy.Proxies[i] = node
		}
		needsExtended = needsExtended || node.Type != "socks5"
	}
	if needsExtended && h.checkOutbounds != nil {
		if err = h.checkOutbounds(ctx); err != nil {
			c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
			return
		}
	}
	users, err := h.listUsers(ctx)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "无法读取用户身份，配置未更改"})
		return
	}
	result, err := h.store.SaveAndApply(user, users, policy, request.Version, func() error { return h.reload(ctx, user.EncryptPass) })
	if errors.Is(err, core.ErrRoutingConflict) {
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, routingReply{RoutingSnapshot: result, Username: user.Username})
}
