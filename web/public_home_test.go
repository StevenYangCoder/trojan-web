package web

import (
	"github.com/syndtr/goleveldb/leveldb"
	"strings"
	"testing"
)

// TestHomeCompatibility 验证旧标题被保留，公开内容不读取任何产品默认值。
func TestHomeCompatibility(t *testing.T) {
	get := func(key string) (string, error) {
		if key == "login_title" {
			return "公开标题", nil
		}
		return "", leveldb.ErrNotFound
	}
	content, err := readHome(get)
	if err != nil || content.Title != "公开标题" || len(content.Sections) != 0 {
		t.Fatal(content, err)
	}
	content, err = readHome(func(string) (string, error) { return "", leveldb.ErrNotFound })
	if err != nil || content.Title != "" {
		t.Fatal(content, err)
	}
	_, err = readHome(func(string) (string, error) { return "{invalid", nil })
	if err == nil {
		t.Fatal("损坏配置未被拒绝")
	}
	if strings.Contains(content.Title, "trojan") {
		t.Fatal("包含默认产品标题")
	}
}

// TestHomeTranslations 验证多语言字段能从同一份配置中完整读取，不覆盖旧内容。
func TestHomeTranslations(t *testing.T) {
	value := `{"title":"中文标题","title_en":"English title","sections":[{"title":"公告","title_en":"Notice","body":"旧正文","body_en":"<p>English</p>","enabled":true}]}`
	content, err := readHome(func(string) (string, error) { return value, nil })
	if err != nil || content.Title != "中文标题" || content.TitleEN != "English title" || len(content.Sections) != 1 {
		t.Fatal(content, err)
	}
	section := content.Sections[0]
	if section.TitleEN != "Notice" || section.BodyEN != "<p>English</p>" || section.Body != "旧正文" {
		t.Fatal(section)
	}
}
