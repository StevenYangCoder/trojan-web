package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
)

// TestCoreSwitchForbidden 验证管理员也不能通过旧接口切换或重新安装内核。
func TestCoreSwitchForbidden(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("JWT_PAYLOAD", jwt.MapClaims{"id": "admin"}) })
	trojanRouter(router)
	for _, body := range []string{"", "type=trojan", "type=trojan-go", "type=unknown"} {
		request := httptest.NewRequest(http.MethodPost, "/api/trojan/switch", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		deploymentHandler(router).ServeHTTP(response, request)
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "trojan-go") {
			t.Fatalf("切换请求未被拒绝: %d %s", response.Code, response.Body.String())
		}
	}
}
