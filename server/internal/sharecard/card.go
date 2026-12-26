// Package sharecard 把小程序详情页顶部摘要卡渲染成 PNG 分享图。
//
// 卡片只接收已经整理好的展示字段（标题、标签、页脚指标），不访问数据库；
// 业务模块在各自的 share-image 接口里按 id 读取最新详情后组装 Card，再交给 Render。
package sharecard

import (
	"fmt"
	"strings"
	"time"
)

// TagTheme 是标签配色，对应小程序 TDesign 标签主题。
type TagTheme string

const (
	TagDefault TagTheme = ""
	TagPrimary TagTheme = "primary"
	TagSuccess TagTheme = "success"
	TagWarning TagTheme = "warning"
	TagDanger  TagTheme = "danger"
)

// Tag 是卡片上的一枚状态 / 分类标签。
type Tag struct {
	Text  string
	Theme TagTheme
}

// FooterBlock 是卡片页脚的一项指标。
type FooterBlock struct {
	Label    string
	Value    string
	Unit     string
	Emphasis bool
}

// Card 是一张详情页顶部摘要卡的展示数据。
type Card struct {
	TopLine       string
	Tags          []Tag
	Title         string
	TitleTags     []Tag
	TitleMaxLines int
	Subtitle      string
	Note          string
	MetaTags      []Tag
	MetaNote      string
	Footer        []FooterBlock
	Progress      *int
}

// Lang 是分享图文案语言（按下载请求的 Accept-Language 选择）。
type Lang string

const (
	LangZH Lang = "zh-CN"
	LangID Lang = "id-ID"
)

// ParseLang 解析 Accept-Language：识别到 id / in 开头时使用印尼语，其余回退中文。
func ParseLang(header string) Lang {
	value := strings.ToLower(strings.TrimSpace(header))
	if strings.HasPrefix(value, "id") || strings.HasPrefix(value, "in") {
		return LangID
	}
	return LangZH
}

// Pick 按当前语言选择中文或印尼语文案。
func (l Lang) Pick(zh, id string) string {
	if l == LangID {
		return id
	}
	return zh
}

// Present 清洗字段展示值：去首尾空白，单一占位符（- / \ / / / — 等）视为空串，
// 与小程序 utils/display.js 的 present 口径一致。
func Present(v string) string {
	t := strings.TrimSpace(v)
	switch t {
	case "-", "\\", "/", "—", "–", "－":
		return ""
	}
	return t
}

// PresentPtr 对可空字符串做 Present 清洗。
func PresentPtr(v *string) string {
	if v == nil {
		return ""
	}
	return Present(*v)
}

// DateLabel 把 YYYY-MM-DD 显示成 YYYY/MM/DD（与小程序详情页日期格式一致）。
func DateLabel(value string) string {
	return strings.ReplaceAll(strings.TrimSpace(value), "-", "/")
}

// FormatDateTime 按北京时间格式化为 YYYY/MM/DD HH:mm。
func FormatDateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(time.FixedZone("CST", 8*3600)).Format("2006/01/02 15:04")
}

// CountLabel 生成流水物资明细数量文案。
func CountLabel(lang Lang, count int) string {
	if lang == LangID {
		return fmt.Sprintf("%d material", count)
	}
	return fmt.Sprintf("%d 项物资", count)
}

// ResponseHeaders 是分享图响应的公共响应头：实时渲染不缓存，以内联 PNG 返回。
func ResponseHeaders(filename string) map[string]string {
	return map[string]string{
		"Cache-Control":       "no-store",
		"Content-Disposition": fmt.Sprintf(`inline; filename="%s"`, filename),
	}
}
