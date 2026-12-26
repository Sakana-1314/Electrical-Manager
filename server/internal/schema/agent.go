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

// ---------------- 智能体配置与兼容概要 ----------------

type AgentRead struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	SystemPrompt string    `json:"system_prompt"`
	ToolsEnabled bool      `json:"tools_enabled"`
	Enabled      bool      `json:"enabled"`
	Usable       bool      `json:"usable"`
	Version      int64     `json:"version"`
	UpdatedAt    AwareTime `json:"updated_at"`
}

type AgentListRead struct {
	Items         []AgentRead `json:"items"`
	LLMConfigured bool        `json:"llm_configured"`
	ToolCount     int         `json:"tool_count"`
}

type AgentCreate struct {
	Name         string `json:"name" v:"required,min=1,max=120"`
	Description  string `json:"description" v:"max=1000"`
	SystemPrompt string `json:"system_prompt" v:"required"`
	ToolsEnabled *bool  `json:"tools_enabled"`
	Enabled      *bool  `json:"enabled"`
}

type AgentUpdate struct {
	Name         *string `json:"name"`
	Description  *string `json:"description"`
	SystemPrompt *string `json:"system_prompt"`
	ToolsEnabled *bool   `json:"tools_enabled"`
	Enabled      *bool   `json:"enabled"`
	Version      int64   `json:"version" v:"ge=0"`
}

type AgentProfileRead struct {
	Name              string `json:"name"`
	Description       string `json:"description"`
	Available         bool   `json:"available"`
	UnavailableReason string `json:"unavailable_reason"`
	ToolCount         int    `json:"tool_count"`
	LLMConfigured     bool   `json:"llm_configured"`
}

// ---------------- 资源与提示词模板 ----------------

type AgentResourceRead struct {
	Name            string    `json:"name"`
	Title           string    `json:"title"`
	Description     string    `json:"description"`
	Content         string    `json:"content"`
	MimeType        string    `json:"mime_type"`
	Permission      string    `json:"permission"`
	PermissionLabel string    `json:"permission_label"`
	Enabled         bool      `json:"enabled"`
	Allowed         bool      `json:"allowed"`
	Version         int64     `json:"version"`
	UpdatedAt       AwareTime `json:"updated_at"`
}

type AgentResourceListRead struct {
	Items []AgentResourceRead `json:"items"`
}

type AgentResourceCreate struct {
	Name        string `json:"name" v:"required,min=1,max=64"`
	Title       string `json:"title" v:"required,min=1,max=120"`
	Description string `json:"description" v:"max=1000"`
	Content     string `json:"content"`
	MimeType    string `json:"mime_type" v:"max=100"`
	Permission  string `json:"permission" v:"max=64"`
	Enabled     *bool  `json:"enabled"`
}

type AgentResourceUpdate struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Content     *string `json:"content"`
	MimeType    *string `json:"mime_type"`
	Permission  *string `json:"permission"`
	Enabled     *bool   `json:"enabled"`
	Version     int64   `json:"version" v:"ge=0"`
}

type AgentPromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

type AgentPromptTemplateRead struct {
	Name            string                `json:"name"`
	Title           string                `json:"title"`
	Description     string                `json:"description"`
	Content         string                `json:"content"`
	Arguments       []AgentPromptArgument `json:"arguments"`
	Permission      string                `json:"permission"`
	PermissionLabel string                `json:"permission_label"`
	Enabled         bool                  `json:"enabled"`
	Allowed         bool                  `json:"allowed"`
	Version         int64                 `json:"version"`
	UpdatedAt       AwareTime             `json:"updated_at"`
}

type AgentPromptTemplateListRead struct {
	Items []AgentPromptTemplateRead `json:"items"`
}

type AgentPromptTemplateCreate struct {
	Name        string                `json:"name" v:"required,min=1,max=64"`
	Title       string                `json:"title" v:"required,min=1,max=120"`
	Description string                `json:"description"`
	Content     string                `json:"content" v:"required"`
	Arguments   []AgentPromptArgument `json:"arguments"`
	Permission  string                `json:"permission" v:"max=64"`
	Enabled     *bool                 `json:"enabled"`
}

type AgentPromptTemplateUpdate struct {
	Title       *string                `json:"title"`
	Description *string                `json:"description"`
	Content     *string                `json:"content"`
	Arguments   *[]AgentPromptArgument `json:"arguments"`
	Permission  *string                `json:"permission"`
	Enabled     *bool                  `json:"enabled"`
	Version     int64                  `json:"version" v:"ge=0"`
}

type AgentPromptRenderRequest struct {
	Arguments map[string]string `json:"arguments"`
}

type AgentPromptRenderRead struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// ---------------- 会话与消息 ----------------

type AgentConversationCreate struct {
	AgentID *int64 `json:"agent_id" v:"ge=1"`
}

type AgentConversationUpdate struct {
	Archived *bool `json:"archived"`
}

func (r *AgentConversationUpdate) Validate(loc []any) []web.FieldError {
	if r.Archived == nil {
		return []web.FieldError{web.ValueError(loc, "archived is required", nil)}
	}
	return nil
}

type AgentConversationRead struct {
	ID         int64      `json:"id"`
	AgentID    int64      `json:"agent_id"`
	AgentName  string     `json:"agent_name"`
	Title      string     `json:"title"`
	ArchivedAt *AwareTime `json:"archived_at"`
	CreatedAt  AwareTime  `json:"created_at"`
	UpdatedAt  AwareTime  `json:"updated_at"`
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
