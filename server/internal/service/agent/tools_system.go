package agent

import (
	"encoding/json"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/project"
)

const (
	moduleGeneralKey = "general"
	moduleGeneral    = "通用"
)

func systemTools() []*Tool {
	return []*Tool{
		{
			Name:        "get_current_user",
			Title:       "获取当前用户",
			Description: "查看当前调用者的用户名、显示名、权限与当前项目上下文。",
			Module:      moduleGeneral, ModuleKey: moduleGeneralKey,
			ReadOnly:    true,
			InputSchema: jsonSchemaObject(map[string]any{}),
			OutputSchema: jsonSchemaObject(map[string]any{
				"id":           propInt("用户 id"),
				"username":     propString("用户名"),
				"display_name": propString("显示名"),
				"permissions":  propStringArray("权限键列表"),
				"project_id":   propInt("当前项目 id"),
				"project_name": propString("当前项目名称"),
			}),
			handler: func(s *db.Session, caller Caller, args json.RawMessage) (any, error) {
				out := map[string]any{
					"id":           caller.UserID,
					"username":     caller.Username,
					"display_name": caller.DisplayName,
					"permissions":  caller.Permissions.Keys(),
				}
				if caller.ProjectID > 0 {
					out["project_id"] = caller.ProjectID
					if caller.ProjectSource != "" {
						out["project_source"] = caller.ProjectSource
					}
					p, err := project.Get(s, caller.ProjectID)
					if err != nil {
						return nil, err
					}
					out["project_name"] = p.Name
				}
				return out, nil
			},
		},
		{
			Name:        "list_projects",
			Title:       "查看项目列表",
			Description: "列出全部申购项目（含停用项目），用于确认项目名称与 id。",
			Module:      moduleGeneral, ModuleKey: moduleGeneralKey,
			ReadOnly:    true,
			InputSchema: jsonSchemaObject(map[string]any{}),
			OutputSchema: jsonSchemaObject(map[string]any{
				"items": map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
			}),
			handler: func(s *db.Session, caller Caller, args json.RawMessage) (any, error) {
				rows, err := project.List(s)
				if err != nil {
					return nil, err
				}
				items := make([]map[string]any, 0, len(rows))
				for _, p := range rows {
					items = append(items, map[string]any{
						"id":         p.ID,
						"name":       p.Name,
						"enabled":    p.Enabled,
						"is_default": p.IsDefault,
					})
				}
				return map[string]any{"items": items}, nil
			},
		},
	}
}
