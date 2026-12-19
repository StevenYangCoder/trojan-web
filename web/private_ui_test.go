package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestPrivateConsole 验证匿名请求不能读取控制台标题、代码或带产品标识的认证错误。
func TestPrivateConsole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.RedirectTrailingSlash = false
	staticRouter(router)
	noTokenRouter(router)
	session := registerSessionRoutes(router, newSession(5, "unit-test-session"), func(key string) (string, error) {
		if key == "login_title" {
			return "Trojan 管理平台", nil
		}
		return "configured", nil
	})
	router.Use(session.MiddlewareFunc())
	userRouter(router)
	handler := deploymentHandler(router)
	for _, path := range []string{
		"/", "/api/auth/check", "/auth/check", "/api/auth/loginUser",
		"/auth/ui/app.js", "/api/auth/ui/app.css", "/api/trojan/user", "/trojan/user/",
		"/trojan/user/subscribe", "/api/trojan/user/subscribe?token=bad", "/private/app.js",
		"/static/../private/app.js", "/api/auth/ui/app.js?token=invalid",
	} {
		r := routingRequestForTest(handler, "", "GET", path, "")
		output := strings.ToLower(fmt.Sprint(r.Header()) + r.Body.String())
		if strings.Contains(output, "trojan") || strings.Contains(output, "clash") || strings.Contains(output, "管理平台") {
			t.Fatalf("private information returned at %s", path)
		}
		if path != "/" && !strings.HasSuffix(path, "/check") && r.Code < 400 {
			t.Fatalf("public access at %s: %d", path, r.Code)
		}
	}
	// 未登录时，受保护接口与未知地址应返回相同的认证响应。
	unknown := routingRequestForTest(handler, "", "GET", "/api/not-found", "")
	for _, path := range []string{"/api/trojan/user", "/api/trojan/user/subscribe", "/api/auth/ui/app.js"} {
		response := routingRequestForTest(handler, "", "GET", path, "")
		if response.Code != 401 || response.Code != unknown.Code || response.Body.String() != unknown.Body.String() || response.Header().Get("WWW-Authenticate") != unknown.Header().Get("WWW-Authenticate") {
			t.Fatalf("inconsistent authentication response for %s", path)
		}
	}
	token, _, err := session.TokenGenerator(&Login{Username: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"app.js", "app.css"} {
		request := httptest.NewRequest(http.MethodGet, "/api/auth/ui/"+file, nil)
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		contents, readErr := f.ReadFile("templates/private/" + file)
		if readErr != nil {
			if response.Code != 404 {
				t.Fatalf("missing asset status %d", response.Code)
			}
		} else if response.Code != 200 || response.Body.String() != string(contents) || !strings.Contains(response.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("invalid private asset response for %s", file)
		}
	}
}
