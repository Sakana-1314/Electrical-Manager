// Package agent 是智能体相关的管理端接口：工具能力目录 / 启停、内置智能体、会话与流式对话。
package agent

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/agent"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/appsettings"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// Register 注册 /agent-tools、/agents 与 /agent-conversations 路由。
func Register(r *web.Router) {
	tools := r.Group("/agent-tools")
	tools.GET("", listAgentTools, auth.CurrentUser)
	tools.PATCH("/{tool_name}", updateAgentTool, auth.SystemAdmin)

	agents := r.Group("/agents")
	agents.GET("", listAgents, auth.CurrentUser)

	conv := r.Group("/agent-conversations")
	conv.GET("", listConversations, auth.CurrentUser)
	conv.POST("", createConversation, auth.CurrentUser)
	conv.GET("/{conversation_id}", getConversation, auth.CurrentUser)
	conv.DELETE("/{conversation_id}", deleteConversation, auth.CurrentUser)
	conv.Stream("POST", "/{conversation_id}/messages", streamMessage, auth.CurrentUser, auth.RequireProject)

	if os.Getenv("APP_TEST_HOOKS") == "1" {
		// 测试钩子：运行时覆盖模型接口配置，供集成测试指向本地桩服务（仅 APP_TEST_HOOKS=1 可调用）。
		r.Raw().POST("/../../__test__/agent/llm", setAgentLLMTestConfig)
	}
}

func setAgentLLMTestConfig(g *gin.Context) {
	var body struct {
		Enabled bool   `json:"enabled"`
		BaseURL string `json:"base_url"`
		APIKey  string `json:"api_key"`
		Model   string `json:"model"`
	}
	if err := json.NewDecoder(g.Request.Body).Decode(&body); err != nil {
		g.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	agent.SetTestLLMConfig(body.Enabled, body.BaseURL, body.APIKey, body.Model)
	g.JSON(http.StatusOK, gin.H{"ok": true})
}

func callerOf(c *web.Ctx) agent.Caller {
	u := auth.User(c)
	caller := agent.Caller{UserID: c.UserID, ProjectID: c.ProjectID}
	if u != nil {
		caller.Username = u.Username
		caller.DisplayName = u.DisplayName
		caller.Permissions = domain.Permission(u.Permissions).Normalize()
	}
	return caller
}

func permissionLabel(key string) string {
	for _, def := range domain.PermissionCatalog {
		if def.Key == key {
			return def.Label
		}
	}
	return ""
}

// ---------------- 工具能力 ----------------

func listAgentTools(c *web.Ctx) error {
	entries, version, err := agent.ToolCatalog(c.DB, callerOf(c))
	if err != nil {
		return err
	}
	items := make([]schema.AgentToolRead, len(entries))
	for i, e := range entries {
		items[i] = schema.AgentToolRead{
			Name: e.Name, Title: e.Title, Description: e.Description, Module: e.Module, ModuleKey: e.ModuleKey,
			Permission: e.Permission, PermissionLabel: e.PermissionLabel, RequiresProject: e.RequiresProject,
			ReadOnly: e.ReadOnly, Destructive: e.Destructive, Enabled: e.Enabled, Allowed: e.Allowed,
			InputSchema: e.InputSchema, OutputSchema: e.OutputSchema,
		}
	}
	return c.OK(schema.AgentToolListRead{Items: items, Version: version})
}

func updateAgentTool(c *web.Ctx) error {
	p := c.Params()
	name := p.PathStr("tool_name", "max=64")
	var data schema.AgentToolUpdateRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	if agent.ToolByName(name) == nil {
		return apperr.NotFound("工具能力")
	}
	current, err := appsettings.GetToolSettings(c.DB)
	if err != nil {
		return err
	}
	disabled := make([]string, 0, len(current.DisabledTools)+1)
	for _, n := range current.DisabledTools {
		if n == name {
			continue
		}
		disabled = append(disabled, n)
	}
	if !*data.Enabled {
		disabled = append(disabled, name)
	}
	next, err := appsettings.UpdateToolSettings(c.DB, disabled, data.Version)
	if err != nil {
		return err
	}
	return c.OK(schema.AgentToolUpdateRead{Name: name, Enabled: *data.Enabled, Version: next.Version})
}

// ---------------- 内置智能体 ----------------

func listAgents(c *web.Ctx) error {
	caller := callerOf(c)
	visible, _, err := agent.VisibleTools(c.DB, caller)
	if err != nil {
		return err
	}
	visibleSet := make(map[string]bool, len(visible))
	for _, t := range visible {
		visibleSet[t.Name] = true
	}
	llmConfigured := agent.LLMConfigured()
	items := make([]schema.AgentRead, 0, len(agent.BuiltinAgents()))
	for _, def := range agent.BuiltinAgents() {
		names := def.AgentToolSet()
		count := 0
		for name := range names {
			if visibleSet[name] {
				count++
			}
		}
		available := true
		reason := ""
		if !llmConfigured {
			available = false
			reason = "模型接口未配置"
		} else if !agent.AgentAllowed(caller, def) {
			available = false
			reason = "当前账号没有使用该智能体的权限"
		} else if count == 0 {
			available = false
			reason = "当前账号没有可用的工具（无权限或工具已停用）"
		}
		prompts := append([]string{}, def.SuggestedPrompts...)
		items = append(items, schema.AgentRead{
			ID: def.ID, Name: def.Name, Description: def.Description, SuggestedPrompts: prompts,
			Permission: def.PermissionKey, PermissionLabel: permissionLabel(def.PermissionKey),
			Available: available, UnavailableReason: reason, ToolCount: count,
		})
	}
	return c.OK(schema.AgentListRead{Items: items, LLMConfigured: llmConfigured})
}

// ---------------- 会话 ----------------

func conversationRead(row model.AgentConversation) schema.AgentConversationRead {
	return schema.AgentConversationRead{
		ID: row.ID, AgentID: row.AgentID, Title: row.Title,
		CreatedAt: schema.NewAwareTime(row.CreatedAt), UpdatedAt: schema.NewAwareTime(row.UpdatedAt),
	}
}

func traceEntries(raw jtype.JSON) []schema.AgentToolTraceEntry {
	var entries []agent.MessageTraceEntry
	if len(raw) == 0 || json.Unmarshal([]byte(raw), &entries) != nil {
		return []schema.AgentToolTraceEntry{}
	}
	out := make([]schema.AgentToolTraceEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, schema.AgentToolTraceEntry{
			ID: e.ID, Name: e.Name, Title: e.Title, Status: e.Status, DurationMS: e.DurationMS, Error: e.Error,
		})
	}
	return out
}

func messageRead(row model.AgentMessage) schema.AgentMessageRead {
	return schema.AgentMessageRead{
		ID: row.ID, Role: row.Role, Content: row.Content, Status: row.Status, ErrorMessage: row.ErrorMessage,
		ToolTrace: traceEntries(row.ToolTrace), CreatedAt: schema.NewAwareTime(row.CreatedAt),
	}
}

func createConversation(c *web.Ctx) error {
	p := c.Params()
	var data schema.AgentConversationCreate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	caller := callerOf(c)
	def := agent.BuiltinAgentByID(data.AgentID)
	if def == nil {
		return apperr.NotFound("内置智能体")
	}
	if !agent.AgentAllowed(caller, def) {
		return apperr.New("PERMISSION_DENIED", "没有使用该智能体的权限").WithStatus(403)
	}
	if !agent.LLMConfigured() {
		return agent.LLMNotConfiguredError()
	}
	row, err := agent.CreateConversation(c.DB, caller.UserID, def.ID)
	if err != nil {
		return err
	}
	return c.Created(conversationRead(*row))
}

func listConversations(c *web.Ctx) error {
	p := c.Params()
	page, size := p.Page()
	agentID := p.QueryStr("agent_id", "max=64")
	if err := p.Err(); err != nil {
		return err
	}
	filter := ""
	if agentID != nil {
		filter = *agentID
	}
	rows, total, err := agent.ListConversations(c.DB, c.UserID, filter, page, size)
	if err != nil {
		return err
	}
	items := make([]schema.AgentConversationRead, len(rows))
	for i, row := range rows {
		items[i] = conversationRead(row)
	}
	return c.OK(schema.NewPage(items, page, size, total))
}

func getConversation(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("conversation_id")
	if err := p.Err(); err != nil {
		return err
	}
	row, err := agent.GetConversation(c.DB, c.UserID, id)
	if err != nil {
		return err
	}
	messages, err := agent.ListMessages(c.DB, row.ID)
	if err != nil {
		return err
	}
	out := schema.AgentConversationDetail{AgentConversationRead: conversationRead(*row)}
	out.Messages = make([]schema.AgentMessageRead, len(messages))
	for i, msg := range messages {
		out.Messages[i] = messageRead(msg)
	}
	return c.OK(out)
}

func deleteConversation(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("conversation_id")
	if err := p.Err(); err != nil {
		return err
	}
	if err := agent.DeleteConversation(c.DB, c.UserID, id); err != nil {
		return err
	}
	return c.NoContent()
}

// ---------------- 流式对话 ----------------

func writeSSE(w gin.ResponseWriter, event string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
		return err
	}
	w.Flush()
	return nil
}

func streamMessage(c *web.Ctx, w gin.ResponseWriter) error {
	p := c.Params()
	conversationID := p.PathInt("conversation_id")
	var data schema.AgentMessageCreate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	content := strings.TrimSpace(data.Content)
	clientID := strings.TrimSpace(data.ClientMessageID)
	if content == "" {
		return &web.ValidationError{Errors: []web.FieldError{web.ValueError([]any{"body", "content"}, "content 不能为空", data.Content)}}
	}
	if clientID == "" {
		return &web.ValidationError{Errors: []web.FieldError{web.ValueError([]any{"body", "client_message_id"}, "client_message_id 不能为空", data.ClientMessageID)}}
	}
	leaseCtx, release, err := agent.AcquireConversationLease(c.Std(), conversationID)
	if err != nil {
		return err
	}
	defer release()
	prepared, err := agent.PrepareTurn(leaseCtx, callerOf(c), conversationID, clientID, content)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	w.Flush()
	_ = agent.RunTurn(leaseCtx, prepared, func(event string, payload any) error {
		return writeSSE(w, event, payload)
	})
	return nil
}

var _ = http.StatusOK
