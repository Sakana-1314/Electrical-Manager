package agent

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
)

func capabilityTools() []*Tool {
	return []*Tool{
		{
			Name:  "resource_search",
			Title: "查找资源",
			Description: toolDescription(
				"按关键词查找当前账号可用且已启用的智能体知识资源，返回名称、标题、说明与 URI。",
				"需要知识资源但不知道确切资源名称时使用；已知名称时直接调用 resource_read。",
				"query 对名称、标题或说明做不区分大小写的子串匹配，省略时列出全部可用资源；limit 缺省 20、范围 1–50；结果自动按当前账号权限与启停状态过滤。",
				"items（name、title、description、uri）与 total；不返回资源正文。",
			),
			Module:     "知识资源",
			ModuleKey:  "resource",
			ReadOnly:   true,
			Idempotent: true,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "按名称、标题或说明做子串匹配；不传则列出全部可用资源。"},
					"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 50, "description": "返回条数；缺省 20，范围 1–50。"},
				},
				"additionalProperties": false,
			},
			OutputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"items": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"name":        map[string]any{"type": "string", "description": "资源唯一名称，用于 resource_read。"},
								"title":       map[string]any{"type": "string", "description": "资源标题。"},
								"description": map[string]any{"type": "string", "description": "资源用途说明。"},
								"uri":         map[string]any{"type": "string", "description": "资源的 MCP URI。"},
							},
							"required": []any{"name", "title", "uri"},
						},
					},
					"total": map[string]any{"type": "integer", "description": "匹配资源总数。"},
				},
				"required": []any{"items", "total"},
			},
			handler: resourceSearchTool,
		},
		{
			Name:  "resource_read",
			Title: "读取资源",
			Description: toolDescription(
				"读取一份当前账号可用且已启用的智能体知识资源正文。",
				"已知 resource_search 返回的资源名称时使用；名称不确定时先调用 resource_search。",
				"name 必须来自 resource_search；资源不存在、已停用或当前账号无权访问时统一返回 RESOURCE_NOT_FOUND，不区分具体原因。",
				"name、title、description、uri、mime_type 与 content。",
			),
			Module:     "知识资源",
			ModuleKey:  "resource",
			ReadOnly:   true,
			Idempotent: true,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{"type": "string", "description": "resource_search 返回的资源名称；原样传入。"},
				},
				"required":             []any{"name"},
				"additionalProperties": false,
			},
			OutputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":        map[string]any{"type": "string", "description": "资源唯一名称。"},
					"title":       map[string]any{"type": "string", "description": "资源标题。"},
					"description": map[string]any{"type": "string", "description": "资源用途说明。"},
					"uri":         map[string]any{"type": "string", "description": "资源的 MCP URI。"},
					"mime_type":   map[string]any{"type": "string", "description": "正文 MIME 类型。"},
					"content":     map[string]any{"type": "string", "description": "资源正文；受权限与启停状态保护。"},
				},
				"required": []any{"name", "title", "content"},
			},
			handler: resourceReadTool,
		},
	}
}

func resourceSearchTool(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	if args.Limit == 0 {
		args.Limit = 20
	}
	if args.Limit < 1 || args.Limit > 50 {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "limit 必须在 1 到 50 之间"}
	}
	rows, err := VisibleResources(s, caller)
	if err != nil {
		return nil, err
	}
	query := strings.ToLower(strings.TrimSpace(args.Query))
	items := make([]map[string]any, 0, args.Limit)
	total := 0
	for _, row := range rows {
		if query != "" && !strings.Contains(strings.ToLower(row.Name+" "+row.Title+" "+row.Description), query) {
			continue
		}
		total++
		if len(items) >= args.Limit {
			continue
		}
		items = append(items, map[string]any{
			"name": row.Name, "title": row.Title, "description": row.Description, "uri": ResourceURI(row.Name),
		})
	}
	return map[string]any{"items": items, "total": total}, nil
}

func resourceReadTool(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Name string `json:"name"`
	}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	args.Name = strings.TrimSpace(args.Name)
	if args.Name == "" {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "name 不能为空"}
	}
	row, err := GetResourceForCaller(s, caller, args.Name)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == "NOT_FOUND" {
			return nil, toolErrorWithNext("RESOURCE_NOT_FOUND", "资源不存在或当前账号无权访问："+args.Name, nil,
				nextAction("resource_search", "用关键词查找可用资源", nil))
		}
		return nil, err
	}
	return map[string]any{
		"name": row.Name, "title": row.Title, "description": row.Description,
		"uri": ResourceURI(row.Name), "mime_type": row.MimeType, "content": row.Content,
	}, nil
}
