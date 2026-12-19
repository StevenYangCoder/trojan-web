package trojan

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"trojan/asset"
)

// TestInstallerRejectsUnsupportedCore 验证安装预检拒绝原版、错误版本及伪造格式且不覆盖现有文件。
func TestInstallerRejectsUnsupportedCore(t *testing.T) {
	for _, item := range []struct {
		// name 表示候选内核返回的能力内容。
		name string
		// supported 表示是否属于本项目支持的能力版本。
		supported bool
	}{{`{"user_routing":1}`, true}, {`{"user_routing":0}`, false}, {`{"user_routing":10}`, false}, {`not-json "user_routing":1}`, false}, {`{}`, false}} {
		t.Run(item.name, func(t *testing.T) {
			dir := t.TempDir()
			candidate := filepath.Join(dir, "candidate")
			installed := filepath.Join(dir, "installed")
			if err := os.WriteFile(candidate, []byte("#!/bin/sh\nprintf '%s' '"+item.name+"'\n"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(installed, []byte("existing-core"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TROJAN_CORE_SOURCE", candidate)
			t.Setenv("TROJAN_CORE_BIN", installed)
			command := exec.Command("bash", "-s", "--", "--check")
			command.Stdin = strings.NewReader(string(asset.GetAsset("trojan-install.sh")))
			output, err := command.CombinedOutput()
			if (err == nil) != item.supported {
				t.Fatalf("预检结果错误: %v %s", err, output)
			}
			data, err := os.ReadFile(installed)
			if err != nil || string(data) != "existing-core" {
				t.Fatal("预检改动了已安装内核")
			}
		})
	}
}

// TestInstallerDoesNotFallback 验证二开仓库没有发行版时直接失败，禁止回退下载上游。
func TestInstallerDoesNotFallback(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "download-url")
	script := "#!/bin/sh\nprintf '%s\n' \"$@\" > \"$INSTALL_TEST_LOG\"\nprintf '[]'\n"
	if err := os.WriteFile(filepath.Join(dir, "curl"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("INSTALL_TEST_LOG", logPath)
	t.Setenv("TROJAN_CORE_SOURCE", "")
	command := exec.Command("bash", "-s", "--", "--check")
	command.Stdin = strings.NewReader(string(asset.GetAsset("trojan-install.sh")))
	output, err := command.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "未找到") {
		t.Fatalf("应拒绝无发行版的更新: %v %s", err, output)
	}
	data, err := os.ReadFile(logPath)
	if err != nil || !strings.Contains(string(data), "repos/StevenYangCoder/trojan-go/releases") || strings.Contains(string(data), "p4gefau1t") {
		t.Fatalf("下载来源错误: %s %v", data, err)
	}
}

// TestLocalUpdateDoesNotDownload 验证本地模式不允许网页更新覆盖正在测试的内核。
func TestLocalUpdateDoesNotDownload(t *testing.T) {
	t.Setenv("TROJAN_LOCAL_MODE", "1")
	if err := InstallTrojan(""); err == nil {
		t.Fatal("本地模式不应下载安装")
	}
}
