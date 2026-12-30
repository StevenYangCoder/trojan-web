package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/syndtr/goleveldb/leveldb"
	"trojan/core"
)

// homeSection 保存一个支持多语言的公开板块。
type homeSection struct {
	// Title 是板块标题。
	Title string `json:"title"`
	// TitleEN 是英文标题，留空时回退到已有标题。
	TitleEN string `json:"title_en"`
	// Body 是保留换行的正文。
	Body string `json:"body"`
	// BodyEN 是英文正文，支持与默认正文相同的 HTML。
	BodyEN string `json:"body_en"`
	// Enabled 控制是否对外展示。
	Enabled bool `json:"enabled"`
}

// homeContent 仅包含管理员明确设置的公开内容。
type homeContent struct {
	// Title 是公开页面标题。
	Title string `json:"title"`
	// TitleEN 是英文标题，留空时回退到已有标题。
	TitleEN string `json:"title_en"`
	// Sections 按数组顺序展示。
	Sections []homeSection `json:"sections"`
}

// readHome 兼容原有自定义标题，不使用包含产品名称的默认标题。
func readHome(get func(string) (string, error)) (homeContent, error) {
	result := homeContent{Sections: []homeSection{}}
	text, err := get("public_home")
	if err != nil && !errors.Is(err, leveldb.ErrNotFound) {
		return result, err
	}
	if text != "" {
		err = json.Unmarshal([]byte(text), &result)
		return result, err
	}
	result.Title, err = get("login_title")
	if errors.Is(err, leveldb.ErrNotFound) {
		err = nil
	}
	return result, err
}

// publicHome 只返回启用的公开板块，隐藏内容不下发给匿名访问者。
func publicHome(c *gin.Context) {
	content, err := readHome(core.GetValue)
	if err != nil {
		c.AbortWithStatus(503)
		return
	}
	visible := []homeSection{}
	for _, section := range content.Sections {
		if section.Enabled {
			visible = append(visible, section)
		}
	}
	content.Sections = visible
	c.JSON(http.StatusOK, content)
}

// manageHome 读取或完整保存首页内容，调用方必须先验证管理员身份。
func manageHome(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		content, err := readHome(core.GetValue)
		if err != nil {
			c.AbortWithStatus(503)
			return
		}
		c.JSON(http.StatusOK, content)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512*1024)
	var content homeContent
	if c.ShouldBindJSON(&content) != nil || (utf8.RuneCountInString(content.Title) > 100 || utf8.RuneCountInString(content.TitleEN) > 100) || len(content.Sections) > 20 {
		c.AbortWithStatusJSON(400, gin.H{"message": "标题最多 100 字，最多 20 个板块"})
		return
	}
	for _, section := range content.Sections {
		if utf8.RuneCountInString(section.Title) > 100 || utf8.RuneCountInString(section.TitleEN) > 100 || utf8.RuneCountInString(section.Body) > 5000 || utf8.RuneCountInString(section.BodyEN) > 5000 {
			c.AbortWithStatusJSON(400, gin.H{"message": "板块标题最多 100 字，正文最多 5000 字"})
			return
		}
	}
	text, err := json.Marshal(content)
	if err == nil {
		err = core.SetValue("public_home", string(text))
	}
	if err != nil {
		c.AbortWithStatus(503)
		return
	}
	c.JSON(http.StatusOK, content)
}
