package web

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/proxy"
	"trojan/core"
)

// proxyProbeTarget 固定连通性目标，不接受浏览器传入任意测试 URL。
const proxyProbeTarget = "https://www.gstatic.com/generate_204"

// proxyProbeSlots 限制管理端同时发起的代理测试数量。
var proxyProbeSlots = make(chan struct{}, 4)

// errProxyProbeDial 标识 SOCKS5 连接、认证或 CONNECT 阶段失败，不向浏览器回传底层凭据。
var errProxyProbeDial = errors.New("SOCKS5 connection failed")

// proxyProbeResult 描述服务器实际通过代理的 HTTPS 测试结果。
type proxyProbeResult struct {
	// OK 表示固定 HTTPS 目标返回预期状态。
	OK bool `json:"ok"`
	// ElapsedMS 包括 SOCKS5 握手、TLS 和 HTTP 请求的总耗时。
	ElapsedMS int64 `json:"elapsed_ms"`
	// Stage 是失败环节或完成状态。
	Stage string `json:"stage"`
	// Message 是不含凭据的用户提示。
	Message string `json:"message"`
	// Target 是固定测试目标。
	Target string `json:"target"`
}

// probeRoutingProxy 使用 SOCKS5 完成 HTTPS 请求，不使用系统代理、不重定向且不回退直连。
func probeRoutingProxy(ctx context.Context, node core.RoutingProxy, target string, tlsConfig *tls.Config) proxyProbeResult {
	started := time.Now()
	result := proxyProbeResult{Stage: "proxy", Target: target}
	var auth *proxy.Auth
	if node.Username != "" {
		auth = &proxy.Auth{User: node.Username, Password: node.Password}
	}
	dialer, err := proxy.SOCKS5("tcp", net.JoinHostPort(node.Server, strconv.Itoa(node.Port)), auth, &net.Dialer{Timeout: 5 * time.Second})
	if err != nil {
		result.Message = "SOCKS5 参数无效。"
		return result
	}
	contextDialer, ok := dialer.(proxy.ContextDialer)
	if !ok {
		result.Message = "当前环境无法执行代理测试。"
		return result
	}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			connection, err := contextDialer.DialContext(ctx, network, address)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", errProxyProbeDial, err)
			}
			return connection, nil
		},
		TLSClientConfig: tlsConfig, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 5 * time.Second, DisableKeepAlives: true,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		result.Message = "测试目标不可用。"
		return result
	}
	response, err := client.Do(request)
	result.ElapsedMS = time.Since(started).Milliseconds()
	if err != nil {
		if ctx.Err() != nil {
			result.Stage = "timeout"
			result.Message = "测试超时或已取消，请检查代理是否能访问测试目标。"
		} else if errors.Is(err, errProxyProbeDial) {
			result.Message = "SOCKS5 连接、认证或目标连接失败，请检查地址、端口及上游凭据。"
		} else {
			result.Stage = "https"
			result.Message = "代理已建立连接，但 HTTPS 请求失败，请检查代理的外网访问和证书信任。"
		}
		return result
	}
	defer response.Body.Close()
	result.Stage = "http"
	if response.StatusCode != http.StatusNoContent {
		result.Message = fmt.Sprintf("测试目标返回 HTTP %d，未通过连通性检查。", response.StatusCode)
		return result
	}
	result.OK = true
	result.Stage = "complete"
	result.Message = "代理可用，SOCKS5 与 HTTPS 访问均通过。"
	return result
}

// testProxy 校验当前用户与未保存节点，仅执行限时连通性检查，不修改数据库或路由。
func (h *routingHandlers) testProxy(c *gin.Context) {
	if _, ok := h.owner(c); !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	var request struct {
		// Proxy 是待测的临时节点，上游凭据不会持久化。
		Proxy core.RoutingProxy `json:"proxy"`
	}
	if err := decoder.Decode(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "代理参数格式无效"})
		return
	}
	if err := decoder.Decode(new(interface{})); err != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求只能包含一个代理对象"})
		return
	}
	// 名称只用于保存后的规则引用，连通性测试无需先填写节点名称。
	request.Proxy.Name = "probe"
	if _, err := core.ValidateRouting(core.RoutingPolicy{Proxies: []core.RoutingProxy{request.Proxy}, Rules: []string{"MATCH,probe"}}); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": err.Error()})
		return
	}
	select {
	case proxyProbeSlots <- struct{}{}:
		defer func() { <-proxyProbeSlots }()
	default:
		c.JSON(http.StatusTooManyRequests, gin.H{"message": "代理测试繁忙，请稍后重试"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	probe := h.probeProxy
	if probe == nil {
		probe = func(ctx context.Context, node core.RoutingProxy) proxyProbeResult {
			return probeRoutingProxy(ctx, node, proxyProbeTarget, nil)
		}
	}
	c.JSON(http.StatusOK, probe(ctx, request.Proxy))
}
