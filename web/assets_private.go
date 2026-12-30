//go:build privateui && !webui

package web

import "embed"

// f 在分离部署时仅包含必须通过身份验证的管理资源。
//
//go:embed templates/private/app.js templates/private/app.css
var f embed.FS
