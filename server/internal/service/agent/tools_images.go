package agent

import (
	"net/url"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
)

// agentImageURL 返回可供前端与 Markdown 图片直接加载的公开只读地址。
// GET /api/v1/files/images/{file_id} 不要求登录态；各客户端会按当前后端线路解析该路径。
func agentImageURL(fileID string) string {
	return "/api/v1/files/images/" + url.PathEscape(strings.TrimSpace(fileID))
}

func agentImageView(img schema.FileObjectRead) map[string]any {
	return map[string]any{
		"url":           agentImageURL(img.ID),
		"original_name": img.OriginalName,
		"mime_type":     img.MimeType,
		"size_bytes":    img.SizeBytes,
		"width":         img.Width,
		"height":        img.Height,
	}
}

func agentImageViews(images []schema.FileObjectRead) []map[string]any {
	out := make([]map[string]any, len(images))
	for i, img := range images {
		out[i] = agentImageView(img)
	}
	return out
}

func agentImageSchema() map[string]any {
	return jsonSchemaObject(map[string]any{
		"url":           propString("可直接用于 Markdown 图片语法展示的地址；原样使用，不要改写或编造。"),
		"original_name": propString("原始文件名"),
		"mime_type":     propString("图片类型"),
		"size_bytes":    propInt("图片字节数"),
		"width":         propInt("宽度"),
		"height":        propInt("高度"),
	}, "url", "original_name", "mime_type")
}
