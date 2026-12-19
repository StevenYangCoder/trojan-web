package trojan

import "testing"

// TestFixedCoreType 验证默认内核及旧切换入口不会执行安装或改变类型。
func TestFixedCoreType(t *testing.T) {
	if Type() != "trojan-go" {
		t.Fatal("默认内核必须为 trojan-go")
	}
	for _, target := range []string{"", "trojan", "trojan-go", "unknown"} {
		if SwitchType(target) == nil {
			t.Fatalf("不应允许切换到 %q", target)
		}
		if Type() != "trojan-go" {
			t.Fatal("切换请求改变了固定类型")
		}
	}
}
