//go:build webui

package web

import "embed"

// f 在完整构建时嵌入原版 Vue 前端的构建产物。
//
//go:embed all:templates
var f embed.FS
