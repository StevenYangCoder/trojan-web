package web

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	"github.com/syndtr/goleveldb/leveldb"
	"sync"
	"time"
	"trojan/core"
	"trojan/util"
	"trojan/web/controller"
)

const identityKey = "id"

// Login auth用户验证结构体
type Login struct {
	Username string `form:"username" json:"username" binding:"required"`
	Password string `form:"password" json:"password" binding:"required"`
	// PasswordFormat 为 plain 时在服务端转换，默认保持旧前端提交哈希的行为。
	PasswordFormat string `form:"password_format" json:"password_format"`
}

// adminSetupMu 防止首次管理员注册在同一进程中并发覆盖。
var adminSetupMu sync.Mutex

func getSecretKey() string {
	sk, _ := core.GetValue("secretKey")
	if sk == "" {
		sk = util.RandString(15, util.ALL)
		core.SetValue("secretKey", sk)
	}
	return sk
}

// sessionError 统一认证失败响应，不返回内部错误或服务名称。
func sessionError(c *gin.Context, code int) {
	c.Header("WWW-Authenticate", "JWT realm=session")
	c.AbortWithStatusJSON(code, gin.H{"code": code, "message": "Unauthorized"})
}

// newSession 使用指定密钥验证会话，避免不同实例共享认证中间件。
func newSession(timeout int, secret string) *jwt.GinJWTMiddleware {
	authMiddleware, err := jwt.New(&jwt.GinJWTMiddleware{
		Realm:          "session",
		Key:            []byte(secret),
		Timeout:        time.Minute * time.Duration(timeout),
		MaxRefresh:     time.Minute * time.Duration(timeout),
		IdentityKey:    identityKey,
		SendCookie:     true,
		CookieHTTPOnly: true,
		PayloadFunc: func(data interface{}) jwt.MapClaims {
			if v, ok := data.(*Login); ok {
				return jwt.MapClaims{
					identityKey: v.Username,
				}
			}
			return jwt.MapClaims{}
		},
		IdentityHandler: func(c *gin.Context) interface{} {
			claims := jwt.ExtractClaims(c)
			return &Login{
				Username: claims[identityKey].(string),
			}
		},
		Authenticator: func(c *gin.Context) (interface{}, error) {
			var (
				password  string
				loginVals Login
			)
			if err := c.ShouldBind(&loginVals); err != nil {
				return "", jwt.ErrMissingLoginValues
			}
			userID := loginVals.Username
			pass := loginVals.Password
			// 独立设置页通过 HTTPS 提交密码，使用标准库转换成现有认证格式。
			if loginVals.PasswordFormat == "plain" {
				hash := sha256.Sum224([]byte(pass))
				pass = fmt.Sprintf("%x", hash)
			} else if loginVals.PasswordFormat != "" && loginVals.PasswordFormat != "hash" {
				return nil, jwt.ErrFailedAuthentication
			}
			if userID != "admin" {
				mysql := core.GetMysql()
				user := mysql.GetUserByName(userID)
				if user == nil {
					return nil, jwt.ErrFailedAuthentication
				}
				password = user.EncryptPass
			} else {
				var readErr error
				if password, readErr = core.GetValue(userID + "_pass"); readErr != nil {
					return nil, jwt.ErrFailedAuthentication
				}
			}
			if password == pass {
				return &loginVals, nil
			}
			return nil, jwt.ErrFailedAuthentication
		},
		Authorizator: func(data interface{}, c *gin.Context) bool {
			if _, ok := data.(*Login); ok {
				return true
			}
			return false
		},
		Unauthorized: func(c *gin.Context, code int, _ string) {
			sessionError(c, code)
		},
		TokenLookup:   "header: Authorization, query: token, cookie: jwt",
		TokenHeadName: "Bearer",
		TimeFunc:      time.Now,
	})

	if err != nil {
		panic(err)
	}
	return authMiddleware
}

func updateUser(c *gin.Context) {
	responseBody := controller.ResponseBody{Msg: "success"}
	defer controller.TimeCost(time.Now(), &responseBody)
	username := c.DefaultPostForm("username", "admin")
	pass := c.PostForm("password")
	err := core.SetValue(fmt.Sprintf("%s_pass", username), pass)
	if err != nil {
		responseBody.Msg = err.Error()
	}
	c.JSON(200, responseBody)
}

// RequestUsername 获取请求接口的用户名
func RequestUsername(c *gin.Context) string {
	claims := jwt.ExtractClaims(c)
	username, _ := claims[identityKey].(string)
	return username
}

// requireAdmin 限制原有管理接口，避免普通用户间接改动他人的账号或运行配置。
func requireAdmin(c *gin.Context) {
	if RequestUsername(c) != "admin" {
		c.AbortWithStatusJSON(403, gin.H{"code": 403, "message": "仅管理员可以执行此操作"})
	}
}

// registerAdmin 仅允许首次安装时创建管理员，禁止匿名重置既有管理员密码。
func registerAdmin(c *gin.Context) {
	registerAdminWithStore(c, core.GetValue, core.SetValue)
}

// registerAdminWithStore 串行执行首次注册，存储依赖可替换以验证匿名覆盖防护。
func registerAdminWithStore(c *gin.Context, get func(string) (string, error), set func(string, string) error) {
	adminSetupMu.Lock()
	defer adminSetupMu.Unlock()
	password, err := get("admin_pass")
	if err != nil && !errors.Is(err, leveldb.ErrNotFound) {
		c.JSON(503, gin.H{"message": "无法读取管理员状态"})
		return
	}
	if password != "" || c.DefaultPostForm("username", "admin") != "admin" {
		c.JSON(403, gin.H{"message": "管理员已配置，请登录后修改"})
		return
	}
	if c.PostForm("password") == "" {
		c.JSON(400, gin.H{"message": "管理员密码不能为空"})
		return
	}
	if err := set("admin_pass", c.PostForm("password")); err != nil {
		c.JSON(503, gin.H{"message": "保存管理员密码失败"})
		return
	}
	c.JSON(200, controller.ResponseBody{Msg: "success"})
}

// Auth 权限router
func Auth(r *gin.Engine, timeout int) *jwt.GinJWTMiddleware {
	return registerSessionRoutes(r, newSession(timeout, getSecretKey()), core.GetValue)
}

// registerSessionRoutes 分离公开的初始化状态与需要登录的管理资源。
func registerSessionRoutes(r *gin.Engine, authMiddleware *jwt.GinJWTMiddleware, get func(string) (string, error)) *jwt.GinJWTMiddleware {

	newInstall := gin.H{"code": 201, "message": "Setup required", "data": nil}
	r.GET("/auth/check", func(c *gin.Context) {
		result, readErr := get("admin_pass")
		if readErr != nil && !errors.Is(readErr, leveldb.ErrNotFound) {
			c.AbortWithStatus(503)
			return
		}
		if result == "" {
			c.JSON(201, newInstall)
		} else {
			c.JSON(200, gin.H{"code": 200, "message": "success", "data": gin.H{"title": "登录"}})
		}
	})
	r.GET("/auth/homepage", publicHome)
	r.POST("/auth/login", authMiddleware.LoginHandler)
	r.POST("/auth/register", registerAdmin)
	authO := r.Group("/auth")
	authO.Use(authMiddleware.MiddlewareFunc())
	{
		// 管理端资源与自定义标题都必须在验证身份后读取。
		authO.GET("/ui/:asset", privateAsset)
		authO.GET("/loginUser", func(c *gin.Context) {
			result, readErr := get("admin_pass")
			if readErr != nil && !errors.Is(readErr, leveldb.ErrNotFound) {
				c.AbortWithStatus(503)
				return
			}
			if result == "" {
				c.JSON(201, newInstall)
			} else {
				home, homeErr := readHome(get)
				if homeErr != nil {
					c.AbortWithStatus(503)
					return
				}
				title := home.Title
				c.JSON(200, gin.H{
					"code":    200,
					"message": "success",
					"data": map[string]string{
						"username": RequestUsername(c),
						"title":    title,
						"title_en": home.TitleEN,
					},
				})
			}
		})
		authO.POST("/reset_pass", requireAdmin, updateUser)
		authO.POST("/logout", authMiddleware.LogoutHandler)
		authO.POST("/refresh_token", authMiddleware.RefreshHandler)
	}
	return authMiddleware
}
