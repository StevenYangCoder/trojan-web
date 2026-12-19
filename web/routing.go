package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"time"

	"github.com/gin-gonic/gin"

	"trojan/core"
)

// routingHandlers 封装页面接口依赖，便于独立验证权限和持久化行为。
type routingHandlers struct {
	// store 负责原子保存草稿和生成运行配置。
	store core.RoutingStore
	// identity 从经过 JWT 验证的请求中取得用户。
	identity func(*gin.Context) string
	// findUser 只查询指定账号的数据库身份。
	findUser func(context.Context, string) (*core.User, error)
	// listUsers 供管理员生成当前身份快照。
	listUsers func(context.Context) ([]*core.User, error)
	// checkEngine 确认正在使用的内核支持用户路由。
	checkEngine func(context.Context) error
	// probeProxy 可替换的临时节点连通性检查，不保存凭据。
	probeProxy func(context.Context, core.RoutingProxy) proxyProbeResult
	// resolveProxy 在保存前解析自动协议，不把 auto 交给内核。
	resolveProxy func(context.Context, core.RoutingProxy) (core.RoutingProxy, error)
	// checkOutbounds 确认内核支持 HTTP/HTTPS 出站。
	checkOutbounds func(context.Context) error
	// checkHotReload 确认内核支持无重启路由更新。
	checkHotReload func(context.Context) error
	// reload 仅通过本机控制接口更新内核路由。
	reload func(context.Context, string) error
}

// routingRequest 是允许浏览器提交的完整字段集合，不接受用户哈希。
type routingRequest struct {
	// RoutingPolicy 包含当前用户自己的出口和规则。
	core.RoutingPolicy
	// Version 用于防止覆盖其他页面的编辑。
	Version uint64 `json:"version"`
}

// routingReply 返回当前页面所需的设置和明确的生效状态。
type routingReply struct {
	// RoutingSnapshot 包含用户草稿及版本，不包含认证身份。
	core.RoutingSnapshot
	// Username 是当前正在编辑的账号名称。
	Username string `json:"username"`
}

// routingRouter 将独立页面的接口接入现有 JWT 认证之后。
func routingRouter(router *gin.Engine) {
	h := &routingHandlers{
		identity: RequestUsername,
		findUser: func(ctx context.Context, name string) (*core.User, error) {
			cfg := core.GetConfig()
			if cfg == nil {
				return nil, fmt.Errorf("服务端配置不可用")
			}
			return cfg.Mysql.RoutingUserByName(ctx, name)
		},
		listUsers: func(ctx context.Context) ([]*core.User, error) {
			cfg := core.GetConfig()
			if cfg == nil {
				return nil, fmt.Errorf("服务端配置不可用")
			}
			return cfg.Mysql.RoutingUsers(ctx)
		},
		checkEngine:    checkRoutingEngine,
		checkHotReload: checkRoutingHotReload,
		checkOutbounds: checkRoutingOutbounds,
		reload:         reloadRoutingEngine,
	}
	registerRoutingRoutes(router, h)
}

// checkRoutingEngine 通过无副作用能力查询阻止旧内核静默忽略新配置。
func checkRoutingEngine(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, core.CoreBinaryPath(), "-user-routing-capabilities").Output()
	var version struct {
		// UserRouting 是内核声明的配置版本。
		UserRouting int `json:"user_routing"`
	}
	if err != nil || json.Unmarshal(data, &version) != nil || version.UserRouting != 1 {
		return fmt.Errorf("需要使用 StevenYangCoder/trojan-go 二开内核（user_routing=1），请检查 TROJAN_CORE_BIN")
	}
	return nil
}

// registerRoutingRoutes 登记受认证保护的路由设置接口。
func registerRoutingRoutes(router *gin.Engine, h *routingHandlers) {
	group := router.Group("/trojan/user/routing")
	group.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if h.identity(c) == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "请先登录"})
			return
		}
		// 设置接口使用同源 JSON 写入，拒绝跨站表单借用登录 Cookie。
		if c.Request.Method != http.MethodGet {
			if c.ContentType() != "application/json" || !allowedWebOrigin(c.Request) {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"message": "请从当前站点提交 JSON 设置"})
			}
		}
	})
	group.GET("/session", h.session)
	group.GET("/accounts", h.accounts)
	group.GET("", h.get)
	group.PUT("", h.save)
	group.POST("/validate", h.validate)
	group.POST("/test-proxy", h.testProxy)
	group.POST("/apply", h.apply)
	group.POST("/commit", h.commit)
}

// session 返回登录身份和内核能力，不返回任何认证凭据。
func (h *routingHandlers) session(c *gin.Context) {
	err := h.checkEngine(c.Request.Context())
	reason := ""
	if err != nil {
		reason = err.Error()
	}
	hotReloadSupported := false
	if h.checkHotReload != nil {
		if hotErr := h.checkHotReload(c.Request.Context()); hotErr == nil {
			hotReloadSupported = true
		} else if reason == "" {
			reason = hotErr.Error()
		}
	}
	c.JSON(http.StatusOK, gin.H{"username": h.identity(c), "is_admin": h.identity(c) == "admin", "engine_supported": err == nil, "hot_reload_supported": hotReloadSupported, "engine_message": reason})
}

// owner 在访问存储前确认账号归属，只有管理员能选择其他账号。
func (h *routingHandlers) owner(c *gin.Context) (*core.User, bool) {
	actor := h.identity(c)
	name := c.Query("username")
	if name == "" {
		name = actor
	}
	if name != actor && actor != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"message": "只能管理自己的出站和路由"})
		return nil, false
	}
	if name == "admin" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请选择要管理的代理用户"})
		return nil, false
	}
	user, err := h.findUser(c.Request.Context(), name)
	if err != nil || user == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "无法读取代理用户，请刷新后重试"})
		return nil, false
	}
	return user, true
}

// accounts 仅向管理员提供账号名称，不暴露用户密码和哈希。
func (h *routingHandlers) accounts(c *gin.Context) {
	if h.identity(c) != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"message": "仅管理员可查看账号列表"})
		return
	}
	users, err := h.listUsers(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "无法读取账号列表"})
		return
	}
	names := []string{}
	for _, user := range users {
		names = append(names, user.Username)
	}
	c.JSON(http.StatusOK, gin.H{"users": names})
}

// get 读取当前用户设置，浏览器响应不包含内核认证绑定。
func (h *routingHandlers) get(c *gin.Context) {
	user, ok := h.owner(c)
	if !ok {
		return
	}
	snapshot, err := h.store.Get(user)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "无法读取路由配置"})
		return
	}
	c.JSON(http.StatusOK, routingReply{RoutingSnapshot: snapshot, Username: user.Username})
}

// decodeRoutingRequest 限制请求体大小并拒绝身份伪造或不支持的节点字段。
func decodeRoutingRequest(c *gin.Context) (routingRequest, bool) {
	var request routingRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "配置格式无效或包含不支持的字段"})
		return request, false
	}
	if err := decoder.Decode(new(interface{})); err != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请求只能包含一个配置对象"})
		return request, false
	}
	return request, true
}

// validate 校验当前用户规则但不保存或建立上游连接。
func (h *routingHandlers) validate(c *gin.Context) {
	if _, ok := h.owner(c); !ok {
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
	c.JSON(http.StatusOK, gin.H{"policy": policy, "message": "规则检查通过"})
}

// save 保存当前用户草稿，明确告知需要管理员应用。
func (h *routingHandlers) save(c *gin.Context) {
	user, ok := h.owner(c)
	if !ok {
		return
	}
	request, ok := decodeRoutingRequest(c)
	if !ok {
		return
	}
	if _, err := core.ValidateRouting(request.RoutingPolicy); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": err.Error()})
		return
	}
	snapshot, err := h.store.Save(user, request.RoutingPolicy, request.Version)
	if errors.Is(err, core.ErrRoutingConflict) {
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "保存失败，原有设置未被覆盖"})
		return
	}
	c.JSON(http.StatusOK, routingReply{RoutingSnapshot: snapshot, Username: user.Username})
}

// apply 立即热更新当前用户并断开其旧连接，不应用其他用户草稿或中断其他用户。
func (h *routingHandlers) apply(c *gin.Context) {
	user, ok := h.owner(c)
	if !ok {
		return
	}
	if h.checkHotReload == nil || h.reload == nil {
		c.JSON(http.StatusConflict, gin.H{"message": "请先升级支持热更新的二开内核，路由应用不会回退到重启服务"})
		return
	}
	if err := h.checkHotReload(c.Request.Context()); err != nil {
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
		return
	}
	users, err := h.listUsers(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "无法读取用户身份，未应用配置"})
		return
	}
	if err = h.store.ApplyUser(user, users, func() error { return h.reload(c.Request.Context(), user.EncryptPass) }); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "当前用户路由已立即生效，该用户旧连接已断开，其他用户不受影响", "pending": false})
}
