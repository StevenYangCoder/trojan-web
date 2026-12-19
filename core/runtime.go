package core

import "os"

// runtimePath 为本地启动提供独立路径，未设置时保持原安装路径。
func runtimePath(key, fallback string) string {
	if path := os.Getenv(key); path != "" {
		return path
	}
	return fallback
}

// ServerConfigPath 返回当前管理的内核配置文件路径。
func ServerConfigPath() string { return configPath }

// CoreBinaryPath 返回要查询和启动的内核，不更改系统安装。
func CoreBinaryPath() string {
	return runtimePath("TROJAN_CORE_BIN", "/usr/bin/trojan/trojan")
}
