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
	Idempotent      bool
	InputSchema     map[string]any
	OutputSchema    map[string]any
	handler         func(s *db.Session, caller Caller, args json.RawMessage) (any, error)
}

// ToolError 是工具执行的可预期失败。SuggestedNext 是给模型的下一步调用建议，
// 与业务 details 一起返回，避免模型只能根据错误码猜测如何重试。
type ToolError struct {
	Code          string
	Message       string
	Details       any
	SuggestedNext []map[string]any
}

func (e *ToolError) Error() string { return e.Message }

func toolErrorf(code, format string, args ...any) *ToolError {
	return &ToolError{Code: code, Message: fmt.Sprintf(format, args...)}
}

func toolErrorWithNext(code, message string, details any, next ...map[string]any) *ToolError {
	return &ToolError{Code: code, Message: message, Details: details, SuggestedNext: next}
}

func nextAction(tool, reason string, arguments map[string]any) map[string]any {
	out := map[string]any{"tool": tool}
	if reason != "" {
		out["reason"] = reason
	}
	if len(arguments) > 0 {
		out["arguments"] = arguments
	}
	return out
}

// toolDescription 统一工具描述结构：用途、何时使用、关键规则、返回。描述面向模型编写，
// 明确工具职责与边界、参数约束与错误语义，避免依赖模型自行猜测隐含行为。
func toolDescription(purpose, whenToUse, rules, returns string) string {
	sections := []string{"用途：" + purpose}
	if whenToUse != "" {
		sections = append(sections, "何时使用："+whenToUse)
	}
	if rules != "" {
		sections = append(sections, "关键规则："+rules)
	}
	if returns != "" {
		sections = append(sections, "返回："+returns)
	}
	return strings.Join(sections, "\n")
}

// ToolErrorPayload 返回给模型 / MCP 客户端的紧凑错误对象（code / message / details / suggested_next）。
func ToolErrorPayload(err error) map[string]any {
	if err == nil {
		return nil
	}
	var te *ToolError
	if !errors.As(err, &te) {
		normalized := normalizeToolError(err)
		errors.As(normalized, &te)
	}
	if te == nil {
		return map[string]any{"code": "TOOL_EXECUTION_FAILED", "message": "工具执行失败，请稍后重试"}
	}
	out := map[string]any{"code": te.Code, "message": te.Message}
	if te.Details != nil {
		out["details"] = te.Details
	}
	if len(te.SuggestedNext) > 0 {
		out["suggested_next"] = te.SuggestedNext
	}
	return out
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
