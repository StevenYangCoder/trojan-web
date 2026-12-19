package cmd

import (
	"errors"
	"github.com/syndtr/goleveldb/leveldb"
	"strings"
	"testing"
)

// TestInitializeAdminPreservesExisting 验证更新过程不覆盖现有管理员或重设密钥。
func TestInitializeAdminPreservesExisting(t *testing.T) {
	writes := 0
	err := initializeAdmin("", func(string) (string, error) { return "existing-hash", nil }, func(string, string) error { writes++; return nil })
	if err != nil || writes != 0 {
		t.Fatalf("覆盖了既有管理员：%v", err)
	}
}

// TestInitializeAdminRejectsInvalidPassword 验证首次初始化拒绝弱密码与换行数据。
func TestInitializeAdminRejectsInvalidPassword(t *testing.T) {
	for _, password := range []string{"", "short", "long-password\nextra"} {
		err := initializeAdmin(password, func(string) (string, error) { return "", leveldb.ErrNotFound }, func(string, string) error { t.Fatal("无效密码不应写入"); return nil })
		if err == nil {
			t.Fatal("无效密码被接受")
		}
	}
}

// TestInitializeAdminStorageFailure 验证读取失败不会被当作未初始化而覆盖管理员。
func TestInitializeAdminStorageFailure(t *testing.T) {
	err := initializeAdmin("new-long-password", func(string) (string, error) { return "", errors.New("unavailable") }, func(string, string) error { t.Fatal("读取失败不应写入"); return nil })
	if err == nil {
		t.Fatal("存储错误未上报")
	}
}

// TestInitializeAdminHashesPassword 验证管理员使用现有 SHA224 格式且不存储明文。
func TestInitializeAdminHashesPassword(t *testing.T) {
	err := initializeAdmin("new-long-password", func(string) (string, error) { return "", leveldb.ErrNotFound }, func(key, value string) error {
		if key != "admin_pass" || len(value) != 56 || strings.Contains(value, "password") {
			t.Fatal("管理员存储格式错误")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
