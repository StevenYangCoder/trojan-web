//go:build !webui && !privateui

package web

import "embed"

// f 在纯后端构建中为空，不要求存在前端构建产物。
var f embed.FS
