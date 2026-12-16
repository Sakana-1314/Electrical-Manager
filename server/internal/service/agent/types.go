// Package agent 实现智能体工具能力与内置智能体：工具直接调用各业务 service（不经 HTTP），
// 同一份注册表同时供 MCP 与站内智能体使用。
package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// Caller 是一次工具调用的调用者身份与项目上下文。
type Caller struct {
	UserID        int64
	Username      string
	DisplayName   string
	Permissions   domain.Permission
	ProjectID     int64
	ProjectSource string
}

// HasPermission 是否拥有全部指定权限位。
func (c Caller) HasPermission(perm domain.Permission) bool { return c.Permissions.Has(perm) }

// IsSystemAdmin 是否拥有系统管理权限位。
func (c Caller) IsSystemAdmin() bool { return c.HasPermission(domain.PermSystemAdmin) }

// Tool 是一项工具能力。处理函数私有，只能通过 ExecuteTool 调用。
type Tool struct {
	Name            string
	Title           string
	Description     string
	Module          string
	ModuleKey       string
	PermissionKey   string
	Permission      domain.Permission
	RequiresProject bool
	ReadOnly        bool
	Destructive     bool
	InputSchema     map[string]any
	OutputSchema    map[string]any
	handler         func(s *db.Session, caller Caller, args json.RawMessage) (any, error)
}

// ToolError 是工具执行的可预期失败（模型与调用方可以据此调整）。
type ToolError struct {
	Code    string
	Message string
	Details any
}

func (e *ToolError) Error() string { return e.Message }

func toolErrorf(code, format string, args ...any) *ToolError {
	return &ToolError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// normalizeToolError 保留业务错误码与中文提示；未预期错误不向模型泄露底层细节。
func normalizeToolError(err error) error {
	if err == nil {
		return nil
	}
	var te *ToolError
	if errors.As(err, &te) {
		return te
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return &ToolError{Code: ae.Code, Message: ae.Message, Details: ae.Details}
	}
	return &ToolError{Code: "TOOL_EXECUTION_FAILED", Message: "工具执行失败，请稍后重试"}
}

func decodeToolArgs(raw json.RawMessage, dst any) error {
	if len(strings.TrimSpace(string(raw))) == 0 {
		raw = []byte("{}")
	}
	errs := web.DecodeJSONBody(raw, dst, []any{"arguments"})
	if len(errs) == 0 {
		return nil
	}
	msgs := make([]string, 0, len(errs))
	for _, e := range errs {
		loc := make([]string, 0, len(e.Loc))
		for _, part := range e.Loc {
			loc = append(loc, fmt.Sprint(part))
		}
		msgs = append(msgs, strings.Join(loc, ".")+": "+e.Msg)
	}
	return &ToolError{Code: "VALIDATION_ERROR", Message: "参数校验失败：" + strings.Join(msgs, "；"), Details: errs}
}

func jsonSchemaObject(props map[string]any, required ...string) map[string]any {
	out := map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		req := make([]any, len(required))
		for i, r := range required {
			req[i] = r
		}
		out["required"] = req
	}
	return out
}

func propString(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func propInt(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func propBool(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func propEnum(desc string, values ...string) map[string]any {
	items := make([]any, len(values))
	for i, v := range values {
		items[i] = v
	}
	return map[string]any{"type": "string", "description": desc, "enum": items}
}

func propStringArray(desc string) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": map[string]any{"type": "string"}}
}

// propDecimal 接受 JSON 数字或十进制字符串。
func propDecimal(desc string) map[string]any {
	return map[string]any{
		"description": desc,
		"anyOf": []any{
			map[string]any{"type": "number"},
			map[string]any{"type": "string", "description": "十进制字符串（避免浮点误差）"},
		},
	}
}
