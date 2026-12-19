package cmd

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// TestFallbackDoesNotExposeManagement 验证任意路径只返回固定页面，不出现管理接口或目录内容。
func TestFallbackDoesNotExposeManagement(t *testing.T) {
	var expected string
	for _, path := range []string{"/", "/api/auth/check", "/../config.json", "/routing"} {
		recorder := httptest.NewRecorder()
		fallbackHandler(recorder, httptest.NewRequest("GET", path, nil))
		body := recorder.Body.String()
		if expected == "" {
			expected = body
		}
		if recorder.Code != 200 || body != expected || !strings.Contains(body, "Welcome") {
			t.Fatal("回落服务返回了额外内容")
		}
	}
}

// TestFallbackRejectsPublicBind 验证回落页面入口不能绑定公网或任意地址。
func TestFallbackRejectsPublicBind(t *testing.T) {
	for _, host := range []string{"0.0.0.0", "::", "192.0.2.1", "example.com"} {
		command := newFallbackCommand()
		command.SetArgs([]string{"--host", host})
		if command.Execute() == nil {
			t.Fatalf("不应监听 %s", host)
		}
	}
}
