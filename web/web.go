package web

import (
	"context"
	"fmt"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"trojan/core"
	"trojan/util"
	"trojan/web/controller"
)

func userRouter(router *gin.Engine) {
	user := router.Group("/trojan/user")
	{
		user.GET("", func(c *gin.Context) {
			requestUser := RequestUsername(c)
			c.JSON(200, controller.UserList(requestUser))
		})
		// 用户查询保留本人视图，账号增删改和完整列表由管理员操作。
		user.Use(requireAdmin)
		user.GET("/page", func(c *gin.Context) {
			curPageStr := c.DefaultQuery("curPage", "1")
			pageSizeStr := c.DefaultQuery("pageSize", "10")
			curPage, _ := strconv.Atoi(curPageStr)
			pageSize, _ := strconv.Atoi(pageSizeStr)
			c.JSON(200, controller.PageUserList(curPage, pageSize))
		})
		user.POST("", func(c *gin.Context) {
			username := c.PostForm("username")
			password := c.PostForm("password")
			c.JSON(200, controller.CreateUser(username, password))
		})
		user.POST("/update", func(c *gin.Context) {
			sid := c.PostForm("id")
			username := c.PostForm("username")
			password := c.PostForm("password")
			id, _ := strconv.Atoi(sid)
			c.JSON(200, controller.UpdateUser(uint(id), username, password))
		})
		user.POST("/expire", func(c *gin.Context) {
			sid := c.PostForm("id")
			sDays := c.PostForm("useDays")
			id, _ := strconv.Atoi(sid)
			useDays, _ := strconv.Atoi(sDays)
			c.JSON(200, controller.SetExpire(uint(id), uint(useDays)))
		})
		user.DELETE("/expire", func(c *gin.Context) {
			sid := c.Query("id")
			id, _ := strconv.Atoi(sid)
			c.JSON(200, controller.CancelExpire(uint(id)))
		})
		user.DELETE("", func(c *gin.Context) {
			stringId := c.Query("id")
			id, _ := strconv.Atoi(stringId)
			c.JSON(200, controller.DelUser(uint(id)))
		})
	}
}

func trojanRouter(router *gin.Engine) {
	admin := router.Group("/trojan", requireAdmin)
	admin.POST("/start", func(c *gin.Context) {
		c.JSON(200, controller.Start())
	})
	admin.POST("/stop", func(c *gin.Context) {
		c.JSON(200, controller.Stop())
	})
	admin.POST("/restart", func(c *gin.Context) {
		c.JSON(200, controller.Restart())
	})
	admin.GET("/loglevel", func(c *gin.Context) {
		c.JSON(200, controller.GetLogLevel())
	})
	admin.GET("/export", func(c *gin.Context) {
		result := controller.ExportCsv(c)
		if result != nil {
			c.JSON(200, result)
		}
	})
	admin.POST("/import", func(c *gin.Context) {
		c.JSON(200, controller.ImportCsv(c))
	})
	admin.POST("/update", func(c *gin.Context) {
		c.JSON(200, controller.Update())
	})
	admin.POST("/switch", func(c *gin.Context) {
		c.JSON(http.StatusForbidden, gin.H{"code": http.StatusForbidden, "message": "内核固定为 trojan-go，不支持切换类型"})
	})
	admin.POST("/loglevel", func(c *gin.Context) {
		slevel := c.DefaultPostForm("level", "1")
		level, _ := strconv.Atoi(slevel)
		c.JSON(200, controller.SetLogLevel(level))
	})
	admin.POST("/domain", func(c *gin.Context) {
		c.JSON(200, controller.SetDomain(c.PostForm("domain")))
	})
	admin.GET("/log", func(c *gin.Context) {
		controller.Log(c)
	})
}

func dataRouter(router *gin.Engine) {
	data := router.Group("/trojan/data")
	data.Use(requireAdmin)
	{
		data.POST("", func(c *gin.Context) {
			sID := c.PostForm("id")
			sQuota := c.PostForm("quota")
			id, _ := strconv.Atoi(sID)
			quota, _ := strconv.Atoi(sQuota)
			c.JSON(200, controller.SetData(uint(id), quota))
		})
		data.DELETE("", func(c *gin.Context) {
			sID := c.Query("id")
			id, _ := strconv.Atoi(sID)
			c.JSON(200, controller.CleanData(uint(id)))
		})
		data.POST("/resetDay", func(c *gin.Context) {
			dayStr := c.DefaultPostForm("day", "1")
			day, _ := strconv.Atoi(dayStr)
			c.JSON(200, controller.UpdateResetDay(uint(day)))
		})
		data.GET("/resetDay", func(c *gin.Context) {
			c.JSON(200, controller.GetResetDay())
		})
	}
}

func commonRouter(router *gin.Engine) {
	common := router.Group("/common")
	common.Use(requireAdmin)
	{
		common.GET("/homepage", manageHome)
		common.PUT("/homepage", manageHome)
		common.GET("/version", func(c *gin.Context) {
			c.JSON(200, controller.Version())
		})
		common.GET("/serverInfo", func(c *gin.Context) {
			c.JSON(200, controller.ServerInfo())
		})
		common.GET("/clashRules", func(c *gin.Context) {
			c.JSON(200, controller.GetClashRules())
		})
		common.POST("/clashRules", func(c *gin.Context) {
			rules := c.PostForm("rules")
			c.JSON(200, controller.SetClashRules(rules))
		})
		common.DELETE("/clashRules", func(c *gin.Context) {
			c.JSON(200, controller.ResetClashRules())
		})
		common.POST("/loginInfo", func(c *gin.Context) {
			c.JSON(200, controller.SetLoginInfo(c.PostForm("title")))
		})
	}
}

// staticRouter 提供捆绑构建的原版前端，并兼容旧设置页入口。
func staticRouter(router *gin.Engine) {
	staticFS, err := fs.Sub(f, "templates/static")
	if err == nil {
		// 只允许读取公开构建目录的普通文件，不返回目录清单。
		router.GET("/static/*file", func(c *gin.Context) {
			name := strings.TrimPrefix(c.Param("file"), "/")
			if !fs.ValidPath(name) || strings.Contains(name, "/") || !(strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".css")) {
				c.AbortWithStatus(http.StatusNotFound)
				return
			}
			c.FileFromFS(name, http.FS(staticFS))
		})
	}
	router.GET("/", func(c *gin.Context) {
		index, err := f.ReadFile("templates/index.html")
		if err != nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, "text/html; charset=utf-8", index)
	})
	router.GET("/routing", func(c *gin.Context) { c.Redirect(http.StatusTemporaryRedirect, "/#/user/routing") })
}

func noTokenRouter(router *gin.Engine) {
	router.GET("/trojan/user/subscribe", func(c *gin.Context) {
		if !controller.ClashSubInfo(c) {
			sessionError(c, http.StatusUnauthorized)
		}
	})
}

// Start web启动入口
func Start(host string, port, timeout int, isSSL bool) {
	// 所有部署方式都要求二开内核，避免原版静默忽略用户路由配置。
	if err := checkRoutingEngine(context.Background()); err != nil {
		fmt.Println(err)
		return
	}
	// 本地启动使用独立配置和受管理子进程，不调用 Linux 服务或防火墙命令。
	if os.Getenv("TROJAN_LOCAL_MODE") == "1" {
		cfg := core.GetConfig()
		if cfg == nil {
			fmt.Println("无法读取本地配置")
			return
		}
		localCore = &coreProcess{binary: core.CoreBinaryPath(), config: core.ServerConfigPath(), address: net.JoinHostPort(cfg.LocalAddr, strconv.Itoa(cfg.LocalPort))}
	}
	router := gin.Default()
	router.SetTrustedProxies(nil)
	// 禁止自动纠正路径时在重定向链接中回显管理端接口名称。
	router.RedirectTrailingSlash = false
	router.Use(gzip.Gzip(gzip.DefaultCompression))
	if os.Getenv("TROJAN_WEB_API_ONLY") != "1" {
		staticRouter(router)
	}
	noTokenRouter(router)
	router.Use(Auth(router, timeout).MiddlewareFunc())
	trojanRouter(router)
	userRouter(router)
	routingRouter(router)
	trafficRouter(router)
	dataRouter(router)
	commonRouter(router)
	if localCore != nil {
		controller.CollectTask()
		if err := runLocal(deploymentHandler(router), host, port, isSSL); err != nil {
			fmt.Println(err)
		}
		return
	}
	controller.ScheduleTask()
	controller.CollectTask()
	util.OpenPort(port)
	server := &http.Server{Addr: net.JoinHostPort(host, strconv.Itoa(port)), Handler: deploymentHandler(router), ReadHeaderTimeout: 10 * time.Second}
	if isSSL {
		config := core.GetConfig()
		ssl := &config.SSl
		fmt.Println(server.ListenAndServeTLS(ssl.Cert, ssl.Key))
	} else {
		fmt.Println(server.ListenAndServe())
	}
}
