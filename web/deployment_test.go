package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestDeploymentPrefix 验证 /api 与旧接口共用处理逻辑，且前缀不能访问静态资源。
func TestDeploymentPrefix(t *testing.T) {
	router, _, _ := routingFixture(t)
	handler := deploymentHandler(router)
	for _, path := range []string{"/trojan/user/routing", "/api/trojan/user/routing"} {
		response := routingRequestForTest(handler, "alice", "GET", path, "")
		if response.Code != 200 || !strings.Contains(response.Body.String(), "MATCH,DIRECT") {
			t.Fatalf("prefix failed: %s %d", path, response.Code)
		}
		if response := routingRequestForTest(handler, "", "GET", path, ""); response.Code != 401 {
			t.Fatal("API prefix bypassed authentication")
		}
	}
	if response := routingRequestForTest(handler, "alice", "GET", "/api/static/example.js", ""); response.Code != 404 {
		t.Fatal("API prefix exposed static routes")
	}
}

// TestFrontendOrigins 验证精确来源白名单、预检和跨域实际写入。
func TestFrontendOrigins(t *testing.T) {
	t.Setenv("TROJAN_WEB_ORIGINS", "https://panel.example.com,http://127.0.0.1:5173")
	router, _, _ := routingFixture(t)
	handler := deploymentHandler(router)
	for _, origin := range []string{"https://panel.example.com", "https://panel.example.com.evil.test", "null"} {
		request := httptest.NewRequest(http.MethodOptions, "/api/trojan/user/routing", nil)
		request.Header.Set("Origin", origin)
		request.Header.Set("Access-Control-Request-Method", "PUT")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if origin == "https://panel.example.com" {
			if response.Code != 204 || response.Header().Get("Access-Control-Allow-Origin") != origin || !strings.Contains(response.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
				t.Fatal("allowed preflight failed")
			}
		} else if response.Code != 403 || response.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("untrusted origin accepted")
		}
	}
	request := httptest.NewRequest(http.MethodPut, "/api/trojan/user/routing", strings.NewReader(`{"version":0,"rules":["MATCH,DIRECT"]}`))
	request.Header.Set("Origin", "https://panel.example.com")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Test-User", "alice")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 200 {
		t.Fatalf("allowed frontend could not save: %d %s", response.Code, response.Body)
	}
}

// TestWebSocketPrefix 验证 WebSocket 路径和查询参数经过同一前缀处理且仍校验来源。
func TestWebSocketPrefix(t *testing.T) {
	t.Setenv("TROJAN_WEB_ORIGINS", "https://panel.example.com")
	handler := deploymentHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/trojan/log" || r.URL.Query().Get("token") != "example" || r.Header.Get("Upgrade") != "websocket" {
			t.Error("WebSocket request changed")
		}
		w.WriteHeader(101)
	}))
	request := httptest.NewRequest("GET", "/api/trojan/log?token=example", nil)
	request.Header.Set("Origin", "https://panel.example.com")
	request.Header.Set("Upgrade", "websocket")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 101 {
		t.Fatal("WebSocket prefix failed")
	}
}

// TestAPINotFound 验证未知接口不会返回前端 HTML 或泄露认证上下文。
func TestAPINotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	response := routingRequestForTest(deploymentHandler(gin.New()), "", "GET", "/api/unknown", "")
	if response.Code != 404 {
		t.Fatal("unknown API did not return 404")
	}
}
