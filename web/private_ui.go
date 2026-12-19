package web

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// privateAsset 只在已验证的会话内返回指定的管理资源，禁止缓存和任意文件读取。
func privateAsset(c *gin.Context) {
	name := c.Param("asset")
	var contentType string
	switch name {
	case "app.js":
		contentType = "text/javascript; charset=utf-8"
	case "app.css":
		contentType = "text/css; charset=utf-8"
	default:
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	data, err := f.ReadFile("templates/private/" + name)
	if err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, contentType, data)
}
