package web

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestSetupWithoutUsername 验证首次初始化无需客户端提交管理员账号，并保持旧客户端兼容性。
func TestSetupWithoutUsername(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, username := range []string{"", "admin", "other"} {
		t.Run("username="+username, func(t *testing.T) {
			writes := 0
			router := gin.New()
			router.POST("/auth/register", func(c *gin.Context) {
				registerAdminWithStore(c, func(string) (string, error) { return "", nil }, func(key, value string) error {
					if key != "admin_pass" || value != "password-hash" {
						t.Fatal("unexpected stored credential")
					}
					writes++
					return nil
				})
			})
			form := url.Values{"password": {"password-hash"}}
			if username != "" {
				form.Set("username", username)
			}
			request := httptest.NewRequest("POST", "/auth/register", strings.NewReader(form.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if username == "other" {
				if response.Code != 403 || writes != 0 {
					t.Fatal("accepted unsupported setup account")
				}
			} else if response.Code != 200 || writes != 1 {
				t.Fatal("setup without fixed client account failed")
			}
		})
	}
}
