package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"trojan/core"
	"trojan/internal/trafficstats"
)

// trafficFixture 注入身份和数据库依赖，不启动 HTTP 监听或代理服务。
func trafficFixture(t *testing.T) (*gin.Engine, *trafficHandlers) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := &trafficHandlers{identity: func(c *gin.Context) string { return c.GetHeader("X-Test-User") }, now: func() time.Time { return time.Date(2026, 12, 19, 12, 0, 0, 0, time.FixedZone("CN", 28800)) }, findUser: func(_ context.Context, name string) (*core.User, error) {
		if name == "alice" {
			return &core.User{ID: 1, Username: name}, nil
		}
		return nil, fmt.Errorf("missing")
	}, open: func() (*sql.DB, error) { t.Fatal("权限校验之前访问了数据库"); return nil, nil }}
	router := gin.New()
	registerTrafficRoutes(router, h)
	return router, h
}

// TestTrafficPermissions 验证匿名、越权、全局设置和非法范围在查询前被拒绝。
func TestTrafficPermissions(t *testing.T) {
	router, _ := trafficFixture(t)
	for _, tc := range []struct {
		// actor 是测试登录身份。
		actor string
		// method 是请求方法。
		method string
		// path 是请求路径。
		path string
		// code 是预期状态。
		code int
	}{{"", "GET", "", 401}, {"bob", "GET", "?username=alice", 403}, {"bob", "GET", "/minutes?username=alice", 403}, {"alice", "GET", "/settings", 403}, {"alice", "PUT", "/settings", 403}, {"alice", "GET", "?range=bad", 400}, {"alice", "GET", "/minutes?cursor=-1", 400}, {"admin", "GET", "", 400}} {
		response := routingRequestForTest(router, tc.actor, tc.method, "/trojan/user/traffic"+tc.path, "{}")
		if response.Code != tc.code {
			t.Fatalf("%+v: %d %s", tc, response.Code, response.Body)
		}
	}
}

// TestTrafficAPIWithMySQL 验证真实统计接口、JSON 大整数、游标和全局设置保护。
func TestTrafficAPIWithMySQL(t *testing.T) {
	dsn := os.Getenv("TRAFFIC_TEST_DSN")
	if dsn == "" {
		t.Skip("需要本地 TRAFFIC_TEST_DSN")
	}
	router, h := trafficFixture(t)
	admin, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("traffic_api_%d", time.Now().UnixNano())
	if _, err = admin.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec("DROP DATABASE " + name)
	db, err := sql.Open("mysql", dsn+name)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h.open = func() (*sql.DB, error) { return sql.Open("mysql", dsn+name) }
	if _, err = db.Exec(`CREATE TABLE users(id INT PRIMARY KEY,upload BIGINT UNSIGNED DEFAULT 0,download BIGINT UNSIGNED DEFAULT 0) ENGINE=InnoDB`); err != nil {
		t.Fatal(err)
	}
	db.Exec(`INSERT INTO users(id) VALUES(1)`)
	ctx := context.Background()
	store := trafficstats.Store{DB: db}
	if err = store.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	// 初始化管理端不会伪装内核已开始采集。
	response := routingRequestForTest(router, "alice", "GET", "/trojan/user/traffic", "")
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"collection_started_at":0`) {
		t.Fatal(response.Code, response.Body)
	}
	now := h.now()
	if err = store.StartCollection(ctx, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	writer, _ := trafficstats.NewWriterID()
	if err = store.WriteBatch(ctx, writer, 1, []trafficstats.Point{{UserID: 1, Start: now.Unix(), Upload: 9007199254740993, Download: 11}}, now); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{"alice", "admin"} {
		response = routingRequestForTest(router, actor, "GET", "/trojan/user/traffic?username=alice&range=1y", "")
		if response.Code != 200 || !strings.Contains(response.Body.String(), `"upload_bytes":"9007199254740993"`) || !strings.Contains(response.Body.String(), `"partial_history":true`) {
			t.Fatal(response.Code, response.Body)
		}
	}
	response = routingRequestForTest(router, "alice", "GET", "/trojan/user/traffic/minutes", "")
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"next_cursor":0`) {
		t.Fatal(response.Code, response.Body)
	}
	// 缩短必须确认，旧版本不能覆盖，来源限制拒绝跨站请求。
	response = routingRequestForTest(router, "admin", "PUT", "/trojan/user/traffic/settings", `{"retention_days":1,"version":0}`)
	if response.Code != 400 {
		t.Fatal(response.Code, response.Body)
	}
	response = routingRequestForTest(router, "admin", "PUT", "/trojan/user/traffic/settings", `{"retention_days":730,"version":0,"confirm_shrink":false}`)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body)
	}
	var cfg trafficstats.Settings
	if err = json.Unmarshal(response.Body.Bytes(), &cfg); err != nil || cfg.Days != 730 {
		t.Fatal(err, cfg)
	}
	response = routingRequestForTest(router, "admin", "PUT", "/trojan/user/traffic/settings", `{"retention_days":1,"version":0,"confirm_shrink":true}`)
	if response.Code != 409 {
		t.Fatal(response.Code, response.Body)
	}
}
