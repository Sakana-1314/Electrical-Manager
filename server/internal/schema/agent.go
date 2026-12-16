package schema

import "github.com/Sakana-1314/Electrical-Manager/server/internal/web"

// ---------------- 工具能力 ----------------

type AgentToolRead struct {
	Name            string         `json:"name"`
	Title           string         `json:"title"`
	Description     string         `json:"description"`
	Module          string         `json:"module"`
	ModuleKey       string         `json:"module_key"`
	Permission      string         `json:"permission"`
	PermissionLabel string         `json:"permission_label"`
	RequiresProject bool           `json:"requires_project"`
	ReadOnly        bool           `json:"read_only"`
	Destructive     bool           `json:"destructive"`
	Enabled         bool           `json:"enabled"`
	Allowed         bool           `json:"allowed"`
	InputSchema     map[string]any `json:"input_schema"`
	OutputSchema    map[string]any `json:"output_schema"`
}

type AgentToolListRead struct {
	Items   []AgentToolRead `json:"items"`
	Version int64           `json:"version"`
}

type AgentToolUpdateRequest struct {
	Enabled *bool `json:"enabled"`
	Version int64 `json:"version" v:"ge=0"`
}

func (r *AgentToolUpdateRequest) Validate(loc []any) []web.FieldError {
	if r.Enabled == nil {
		return []web.FieldError{web.ValueError(loc, "enabled is required", nil)}
	}
	return nil
}

type AgentToolUpdateRead struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Version int64  `json:"version"`
}

// ---------------- 内置智能体 ----------------

type AgentRead struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	SuggestedPrompts  []string `json:"suggested_prompts"`
	Permission        string   `json:"permission"`
	PermissionLabel   string   `json:"permission_label"`
	Available         bool     `json:"available"`
	UnavailableReason string   `json:"unavailable_reason"`
	ToolCount         int      `json:"tool_count"`
}

type AgentListRead struct {
	Items         []AgentRead `json:"items"`
	LLMConfigured bool        `json:"llm_configured"`
}

// ---------------- 会话与消息 ----------------

type AgentConversationCreate struct {
	AgentID string `json:"agent_id" v:"required,min=1,max=64"`
}

type AgentConversationRead struct {
	ID        int64     `json:"id"`
	AgentID   string    `json:"agent_id"`
	Title     string    `json:"title"`
	CreatedAt AwareTime `json:"created_at"`
	UpdatedAt AwareTime `json:"updated_at"`
}

type AgentMessageCreate struct {
	Content         string `json:"content" v:"required,min=1,max=8000"`
	ClientMessageID string `json:"client_message_id" v:"required,min=1,max=64"`
}

type AgentMessageRead struct {
	ID           int64                 `json:"id"`
	Role         string                `json:"role"`
	Content      string                `json:"content"`
	Status       string                `json:"status"`
	ErrorMessage *string               `json:"error_message"`
	ToolTrace    []AgentToolTraceEntry `json:"tool_trace"`
	CreatedAt    AwareTime             `json:"created_at"`
}

type AgentToolTraceEntry struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	DurationMS int64  `json:"duration_ms,omitempty"`
	Error      string `json:"error,omitempty"`
}

type AgentConversationDetail struct {
	AgentConversationRead
	Messages []AgentMessageRead `json:"messages"`
}

type AgentConversationPage = Page[AgentConversationRead]
