package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"

	"trojan/core"
)

// routingFixture 创建不会访问系统数据库或重启实际服务的接口测试环境。
func routingFixture(t *testing.T) (*gin.Engine, *routingHandlers, *int) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"run_type":"server"}`), 0600); err != nil {
		t.Fatal(err)
	}
	users := []*core.User{{ID: 1, Username: "alice", EncryptPass: strings.Repeat("a", 56)}, {ID: 2, Username: "bob", EncryptPass: strings.Repeat("b", 56)}}
	restarts := new(int)
	h := &routingHandlers{
		store:    core.RoutingStore{Path: path},
		identity: func(c *gin.Context) string { return c.GetHeader("X-Test-User") },
		findUser: func(_ context.Context, name string) (*core.User, error) {
			for _, user := range users {
				if user.Username == name {
					return user, nil
				}
			}
			return nil, errors.New("missing user")
		},
		listUsers:   func(context.Context) ([]*core.User, error) { return users, nil },
		checkEngine: func(context.Context) error { return nil },
	}
	h.checkHotReload = func(ctx context.Context) error { return h.checkEngine(ctx) }
	h.reload = func(context.Context, string) error { *restarts++; return nil }
	router := gin.New()
	registerRoutingRoutes(router, h)
	return router, h, restarts
}

// routingRequestForTest 通过 HTTP 编解码执行真实路由处理器。
func routingRequestForTest(router http.Handler, actor, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Test-User", actor)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

// TestRoutingOwnership 验证浏览器无法读取或覆盖其他用户的出口。
func TestRoutingOwnership(t *testing.T) {
	router, h, restarts := routingFixture(t)
	valid := `{"proxies":[{"name":"jp","type":"socks5","server":"192.0.2.1","port":1080,"username":"upstream","password":"private-exit-password"}],"rules":["MATCH,jp"],"version":0}`
	response := routingRequestForTest(router, "alice", "PUT", "/trojan/user/routing", valid)
	if response.Code != 200 {
		t.Fatalf("save failed: %d %s", response.Code, response.Body)
	}
	if *restarts != 0 {
		t.Fatal("ordinary save restarted the service")
	}
	for _, method := range []string{"GET", "PUT"} {
		response = routingRequestForTest(router, "bob", method, "/trojan/user/routing?username=alice", valid)
		if response.Code != 403 {
			t.Fatalf("cross-user %s allowed: %d", method, response.Code)
		}
	}
	response = routingRequestForTest(router, "bob", "GET", "/trojan/user/routing", "")
	if response.Code != 200 || strings.Contains(response.Body.String(), "private-exit-password") || strings.Contains(response.Body.String(), "192.0.2.1") {
		t.Fatal("another user's upstream credentials leaked")
	}
	response = routingRequestForTest(router, "alice", "GET", "/trojan/user/routing", "")
	if response.Header().Get("Cache-Control") != "no-store" || strings.Contains(response.Body.String(), strings.Repeat("a", 56)) || strings.Contains(response.Body.String(), `"hash"`) {
		t.Fatal("response exposed or cached authenticated identity")
	}
	response = routingRequestForTest(router, "alice", "PUT", "/trojan/user/routing", valid)
	if response.Code != 409 {
		t.Fatal("stale edit overwrote saved config")
	}
	for _, path := range []string{"accounts", "apply"} {
		method := "GET"
		if path == "apply" {
			method = "POST"
		}
		if response := routingRequestForTest(router, "alice", method, "/trojan/user/routing/"+path+"?username=bob", "{}"); response.Code != 403 {
			t.Fatalf("ordinary user accessed %s", path)
		}
	}
	h.checkEngine = func(context.Context) error { return errors.New("unsupported engine") }
	if response := routingRequestForTest(router, "admin", "POST", "/trojan/user/routing/apply?username=alice", "{}"); response.Code != 409 || *restarts != 0 {
		t.Fatal("unsupported engine was restarted or marked applied")
	}
	h.checkEngine = func(context.Context) error { return nil }
	if response := routingRequestForTest(router, "admin", "POST", "/trojan/user/routing/apply?username=alice", "{}"); response.Code != 200 || *restarts != 1 {
		t.Fatalf("admin apply failed: %s", response.Body)
	}
}

// TestRoutingInputBoundary 验证不能注入认证身份、不支持的节点选项或跨站请求。
func TestRoutingInputBoundary(t *testing.T) {
	router, _, _ := routingFixture(t)
	for _, body := range []string{
		`{"hash":"forged","rules":["MATCH,DIRECT"]}`,
		`{"username":"bob","rules":["MATCH,DIRECT"]}`,
		`{"proxies":[{"name":"jp","type":"socks5","server":"192.0.2.1","port":1080,"tls":true}],"rules":["MATCH,jp"]}`,
		`{"rules":["MATCH,DIRECT"]} {}`,
	} {
		if response := routingRequestForTest(router, "alice", "PUT", "/trojan/user/routing", body); response.Code != 400 {
			t.Fatalf("unsupported input accepted: %d %s", response.Code, body)
		}
	}
	if response := routingRequestForTest(router, "", "GET", "/trojan/user/routing", ""); response.Code != 401 {
		t.Fatal("unauthenticated access accepted")
	}
	if response := routingRequestForTest(router, "alice", "POST", "/trojan/user/routing/validate", `{"rules":["GEOIP,CN,DIRECT","MATCH,DIRECT"]}`); response.Code != 422 {
		t.Fatal("unsupported rule silently accepted")
	}
	request := httptest.NewRequest("PUT", "/trojan/user/routing", strings.NewReader(`{"rules":["MATCH,DIRECT"]}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Test-User", "alice")
	request.Header.Set("Origin", "https://another.example")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 403 {
		t.Fatal("cross-origin mutation accepted")
	}
}

// TestLegacyAdminBoundaries 验证普通用户不能通过旧接口间接修改他人账号。
func TestLegacyAdminBoundaries(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("JWT_PAYLOAD", jwt.MapClaims{"id": "alice"}) })
	userRouter(router)
	trojanRouter(router)
	dataRouter(router)
	commonRouter(router)
	for _, endpoint := range []struct {
		// method 是需要管理员身份的 HTTP 方法。
		method string
		// path 是原有敏感管理接口。
		path string
	}{{"GET", "/trojan/user/page"}, {"POST", "/trojan/user/update"}, {"POST", "/trojan/restart"}, {"POST", "/trojan/data"}, {"POST", "/common/clashRules"}} {
		if response := routingRequestForTest(router, "alice", endpoint.method, endpoint.path, "{}"); response.Code != 403 {
			t.Fatalf("ordinary user reached %s: %d", endpoint.path, response.Code)
		}
	}
}

// TestAnonymousAdminOverwrite 验证公开注册入口不能重置已存在的管理员。
func TestAnonymousAdminOverwrite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	writes := 0
	router.POST("/auth/register", func(c *gin.Context) {
		registerAdminWithStore(c, func(string) (string, error) { return "existing-admin-hash", nil }, func(string, string) error { writes++; return nil })
	})
	form := url.Values{"username": {"admin"}, "password": {"attacker-password"}}
	request := httptest.NewRequest("POST", "/auth/register", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 403 || writes != 0 {
		t.Fatal("anonymous caller overwrote admin password")
	}
}

// TestStaticRoutingPage 验证缺少原前端构建产物时仍有可访问的设置入口。
func TestStaticRoutingPage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	staticRouter(router)
	response := routingRequestForTest(router, "", "GET", "/", "")
	_, embedded := f.ReadFile("templates/index.html")
	if embedded == nil {
		if response.Code != 200 || !strings.Contains(response.Body.String(), `id="app"`) {
			t.Fatal("bundled Vue entry is unavailable")
		}
	} else if response.Code != 503 {
		t.Fatal("API-only build did not report missing UI")
	}
	response = routingRequestForTest(router, "", "GET", "/routing", "")
	if response.Code != 307 || response.Header().Get("Location") != "/#/user/routing" {
		t.Fatal("legacy route did not redirect to Vue")
	}
}
