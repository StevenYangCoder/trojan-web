package trojan

import "runtime"

var (
	// MVersion 程序版本号
	MVersion string
	// BuildDate 编译时间
	BuildDate string
	// GoVersion 默认读取编译程序所用的 Go 版本。
	GoVersion = runtime.Version()
	// GitVersion git版本
	GitVersion string
)
