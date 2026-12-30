package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"trojan/core"
	"trojan/internal/trafficstats"
)

// trafficHandlers 封装统计查询与身份校验依赖。
type trafficHandlers struct {
	// identity 读取已经认证的登录身份。
	identity func(*gin.Context) string
	// findUser 按名称读取稳定用户 ID。
	findUser func(context.Context, string) (*core.User, error)
	// open 打开由请求方关闭的连接池。
	open func() (*sql.DB, error)
	// now 为所有日期计算提供统一时刻。
	now func() time.Time
}

// trafficRouter 注册用户详情和管理员全局保存设置接口。
func trafficRouter(router *gin.Engine) {
	h := &trafficHandlers{identity: RequestUsername, now: time.Now,
		findUser: func(ctx context.Context, name string) (*core.User, error) {
			cfg := core.GetConfig()
			if cfg == nil {
				return nil, fmt.Errorf("配置不可用")
			}
			return cfg.Mysql.RoutingUserByName(ctx, name)
		},
		open: func() (*sql.DB, error) {
			cfg := core.GetConfig()
			if cfg == nil {
				return nil, fmt.Errorf("配置不可用")
			}
			db := cfg.Mysql.GetDB()
			if db == nil {
				return nil, fmt.Errorf("数据库不可用")
			}
			return db, nil
		}}
	registerTrafficRoutes(router, h)
}

// registerTrafficRoutes 为所有接口统一增加身份、缓存和写入来源限制。
func registerTrafficRoutes(router *gin.Engine, h *trafficHandlers) {
	group := router.Group("/trojan/user/traffic")
	group.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if h.identity(c) == "" {
			c.AbortWithStatusJSON(401, gin.H{"message": "请先登录"})
			return
		}
		if c.Request.Method != http.MethodGet && (c.ContentType() != "application/json" || !allowedWebOrigin(c.Request)) {
			c.AbortWithStatusJSON(403, gin.H{"message": "请从当前站点提交 JSON 设置"})
		}
	})
	group.GET("", h.series)
	group.GET("/minutes", h.minutes)
	group.GET("/settings", h.settings)
	group.PUT("/settings", h.settings)
}

// owner 在访问数据库前阻止跨用户访问。
func (h *trafficHandlers) owner(c *gin.Context) (*core.User, bool) {
	actor := h.identity(c)
	name := c.DefaultQuery("username", actor)
	if actor != "admin" && name != actor {
		c.JSON(403, gin.H{"message": "只能查看自己的流量统计"})
		return nil, false
	}
	if name == "admin" || name == "" {
		c.JSON(400, gin.H{"message": "请选择代理用户"})
		return nil, false
	}
	user, err := h.findUser(c.Request.Context(), name)
	if err != nil || user == nil {
		c.JSON(404, gin.H{"message": "找不到代理用户"})
		return nil, false
	}
	return user, true
}

// database 为请求设置超时并读取全局历史水位。
func (h *trafficHandlers) database(c *gin.Context) (trafficstats.Store, trafficstats.Settings, context.Context, func(), bool) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	db, err := h.open()
	if err != nil {
		cancel()
		c.JSON(503, gin.H{"message": "统计数据库不可用"})
		return trafficstats.Store{}, trafficstats.Settings{}, ctx, func() {}, false
	}
	close := func() { cancel(); db.Close() }
	store := trafficstats.Store{DB: db}
	cfg, err := store.Settings(ctx)
	if err != nil {
		close()
		c.JSON(503, gin.H{"message": "统计尚未初始化，请更新管理端和内核并执行安装初始化"})
		return store, cfg, ctx, func() {}, false
	}
	return store, cfg, ctx, close, true
}

// bounds 将查询范围限制到真实采集和保存期之内。
func bounds(cfg trafficstats.Settings, period trafficstats.Range, now time.Time) int64 {
	from := period.From
	if from < cfg.Cutoff(now) {
		from = cfg.Cutoff(now)
	}
	if from < cfg.Started {
		from = cfg.Started
	}
	if cfg.Started == 0 {
		from = period.To
	}
	if from > period.To {
		from = period.To
	}
	return from
}

// series 使用小时、天归档返回图表及精确字节汇总。
func (h *trafficHandlers) series(c *gin.Context) {
	user, ok := h.owner(c)
	if !ok {
		return
	}
	now := h.now()
	name := c.DefaultQuery("range", "today")
	period, err := trafficstats.ParseRange(name, now)
	if err != nil {
		c.JSON(400, gin.H{"message": err.Error()})
		return
	}
	store, cfg, ctx, close, ok := h.database(c)
	if !ok {
		return
	}
	defer close()
	from := bounds(cfg, period, now)
	points, err := store.Series(ctx, uint64(user.ID), from, period.To, period.Grain)
	if err != nil {
		c.JSON(503, gin.H{"message": "读取流量统计失败"})
		return
	}
	var upload, download uint64
	for _, p := range points {
		upload += p.Upload
		download += p.Download
	}
	c.JSON(200, gin.H{"username": user.Username, "range": name, "timezone": "Asia/Shanghai", "from": period.From, "to": period.To, "as_of": now.Unix(), "effective_from": from, "collection_started_at": cfg.Started, "partial_history": from > period.From, "grain_seconds": period.Grain, "retention_days": cfg.Days, "points": points, "upload_bytes": strconv.FormatUint(upload, 10), "download_bytes": strconv.FormatUint(download, 10)})
}

// minutes 用时间游标分页返回非零分钟明细。
func (h *trafficHandlers) minutes(c *gin.Context) {
	user, ok := h.owner(c)
	if !ok {
		return
	}
	now := h.now()
	period, err := trafficstats.ParseRange(c.DefaultQuery("range", "today"), now)
	if err != nil {
		c.JSON(400, gin.H{"message": err.Error()})
		return
	}
	cursor, err := strconv.ParseInt(c.DefaultQuery("cursor", "0"), 10, 64)
	if err != nil || cursor < 0 {
		c.JSON(400, gin.H{"message": "分页游标无效"})
		return
	}
	store, cfg, ctx, close, ok := h.database(c)
	if !ok {
		return
	}
	defer close()
	points, more, err := store.Minutes(ctx, uint64(user.ID), bounds(cfg, period, now), period.To, cursor, 50)
	if err != nil {
		c.JSON(503, gin.H{"message": "读取分钟明细失败"})
		return
	}
	next := int64(0)
	if more {
		next = points[len(points)-1].Start
	}
	c.JSON(200, gin.H{"points": points, "next_cursor": next})
}

// settings 只有管理员可读取及修改全局保存策略，缩短时必须显式确认。
func (h *trafficHandlers) settings(c *gin.Context) {
	if h.identity(c) != "admin" {
		c.JSON(403, gin.H{"message": "仅管理员可修改统计设置"})
		return
	}
	store, cfg, ctx, close, ok := h.database(c)
	if !ok {
		return
	}
	defer close()
	if c.Request.Method == http.MethodGet {
		c.JSON(200, cfg)
		return
	}
	var input struct {
		// Days 是新保存天数。
		Days int `json:"retention_days"`
		// Version 用于防止并发覆盖。
		Version uint64 `json:"version"`
		// Confirm 明确确认永久缩短历史。
		Confirm bool `json:"confirm_shrink"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		c.JSON(400, gin.H{"message": "统计设置格式无效"})
		return
	}
	if decoder.Decode(new(interface{})) != io.EOF {
		c.JSON(400, gin.H{"message": "只接受一个设置对象"})
		return
	}
	if input.Days < 1 || input.Days > 36500 {
		c.JSON(400, gin.H{"message": "保存天数必须为 1 至 36500 的整数"})
		return
	}
	if input.Days < cfg.Days && !input.Confirm {
		c.JSON(400, gin.H{"message": "缩短保存期会永久删除历史，请先确认"})
		return
	}
	updated, err := store.SaveSettings(ctx, input.Days, input.Version, h.now())
	if errors.Is(err, trafficstats.ErrConflict) {
		c.JSON(409, gin.H{"message": err.Error()})
		return
	}
	if err != nil {
		c.JSON(503, gin.H{"message": "保存统计设置失败"})
		return
	}
	c.JSON(200, updated)
}
