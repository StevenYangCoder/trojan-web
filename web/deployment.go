package web

import (
	"net/http"
	"net/url"
	"os"
	"strings"
)

// allowedWebOrigin 允许同源或显式配置的前端来源，默认不开放跨站访问。
func allowedWebOrigin(request *http.Request) bool {
	origin := request.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return false
	}
	if strings.EqualFold(parsed.Host, request.Host) {
		return true
	}
	for _, allowed := range strings.Split(os.Getenv("TROJAN_WEB_ORIGINS"), ",") {
		if strings.TrimRight(strings.TrimSpace(allowed), "/") == strings.TrimRight(origin, "/") {
			return true
		}
	}
	return false
}

// isAPIPath 识别管理接口，避免跨域规则影响静态资源或开放任意路由。
func isAPIPath(path string) bool {
	return strings.HasPrefix(path, "/auth/") || strings.HasPrefix(path, "/trojan/") || strings.HasPrefix(path, "/common/")
}

// deploymentHandler 为两种部署方式提供一致的 /api 前缀及严格来源校验。
func deploymentHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		path := request.URL.Path
		if path == "/api" || strings.HasPrefix(path, "/api/") {
			path = strings.TrimPrefix(path, "/api")
			// 未知路径保留原前缀交给统一鉴权，不能借前缀访问静态文件。
			if isAPIPath(path) {
				copy := request.Clone(request.Context())
				copy.URL.Path, copy.URL.RawPath = path, ""
				request = copy
			}
		}
		if request.URL.Path != "/" && !strings.HasPrefix(request.URL.Path, "/static/") {
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Add("Vary", "Origin")
			if !allowedWebOrigin(request) {
				http.Error(w, "frontend origin is not allowed", http.StatusForbidden)
				return
			}
			if origin := request.Header.Get("Origin"); origin != "" {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			}
			if request.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, request)
	})
}
