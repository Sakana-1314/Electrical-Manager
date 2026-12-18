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

// Register 注册 /agent/profile、/agent/tools、资源与提示词模板、/agent/conversations 路由。
func Register(r *web.Router) {
	r.GET("/agent/profile", getAgentProfile, auth.CurrentUser)

	tools := r.Group("/agent/tools")
	tools.GET("", listAgentTools, auth.CurrentUser)
	tools.PATCH("/{tool_name}", updateAgentTool, auth.SystemAdmin)

	resources := r.Group("/agent/resources")
	resources.GET("", listAgentResources, auth.CurrentUser)
	resources.POST("", createAgentResource, auth.SystemAdmin)
	resources.PATCH("/{resource_name}", updateAgentResource, auth.SystemAdmin)
	resources.DELETE("/{resource_name}", deleteAgentResource, auth.SystemAdmin)

	prompts := r.Group("/agent/prompt-templates")
	prompts.GET("", listAgentPromptTemplates, auth.CurrentUser)
	prompts.POST("", createAgentPromptTemplate, auth.SystemAdmin)
	prompts.PATCH("/{prompt_name}", updateAgentPromptTemplate, auth.SystemAdmin)
	prompts.DELETE("/{prompt_name}", deleteAgentPromptTemplate, auth.SystemAdmin)
	prompts.POST("/{prompt_name}/render", renderAgentPromptTemplate, auth.CurrentUser)

	conv := r.Group("/agent/conversations")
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

// ---------------- 唯一智能体 ----------------

func getAgentProfile(c *web.Ctx) error {
	visible, _, err := agent.VisibleTools(c.DB, callerOf(c))
	if err != nil {
		return err
	}
	llmConfigured := agent.LLMConfigured()
	available := true
	reason := ""
	if !llmConfigured {
		available = false
		reason = "模型接口未配置"
	} else if len(visible) == 0 {
		available = false
		reason = "当前账号没有可用的工具（无权限或工具已停用）"
	}
	def := agent.AgentProfile()
	return c.OK(schema.AgentProfileRead{
		Name: def.Name, Description: def.Description, Available: available,
		UnavailableReason: reason, ToolCount: len(visible), LLMConfigured: llmConfigured,
	})
}

// ---------------- 资源与提示词模板 ----------------

func resourceRead(row model.AgentResource, caller agent.Caller) schema.AgentResourceRead {
	allowed := agent.CapabilityAllowed(caller, row.Permission)
	content := row.Content
	if !caller.IsSystemAdmin() && (!allowed || !row.Enabled) {
		content = ""
	}
	return schema.AgentResourceRead{
		Name: row.Name, Title: row.Title, Description: row.Description, Content: content,
		MimeType: row.MimeType, Permission: row.Permission, PermissionLabel: permissionLabel(row.Permission),
		Enabled: row.Enabled, Allowed: allowed, Version: row.Version, UpdatedAt: schema.NewAwareTime(row.UpdatedAt),
	}
}

func listAgentResources(c *web.Ctx) error {
	rows, err := agent.ListResources(c.DB)
	if err != nil {
		return err
	}
	caller := callerOf(c)
	items := make([]schema.AgentResourceRead, len(rows))
	for i, row := range rows {
		items[i] = resourceRead(row, caller)
	}
	return c.OK(schema.AgentResourceListRead{Items: items})
}

func createAgentResource(c *web.Ctx) error {
	p := c.Params()
	var data schema.AgentResourceCreate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	enabled := true
	if data.Enabled != nil {
		enabled = *data.Enabled
	}
	row, err := agent.CreateResource(c.DB, agent.ResourceInput{
		Name: data.Name, Title: data.Title, Description: data.Description, Content: data.Content,
		MimeType: data.MimeType, Permission: data.Permission, Enabled: enabled,
	})
	if err != nil {
		return err
	}
	return c.Created(resourceRead(*row, callerOf(c)))
}

func updateAgentResource(c *web.Ctx) error {
	p := c.Params()
	name := p.PathStr("resource_name", "max=64")
	var data schema.AgentResourceUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	row, err := agent.UpdateResource(c.DB, name, agent.ResourcePatch{
		Title: data.Title, Description: data.Description, Content: data.Content,
		MimeType: data.MimeType, Permission: data.Permission, Enabled: data.Enabled, Version: data.Version,
	})
	if err != nil {
		return err
	}
	return c.OK(resourceRead(*row, callerOf(c)))
}

func deleteAgentResource(c *web.Ctx) error {
	p := c.Params()
	name := p.PathStr("resource_name", "max=64")
	version := p.QueryIntRequired("version", "ge=0")
	if err := p.Err(); err != nil {
		return err
	}
	if err := agent.DeleteResource(c.DB, name, version); err != nil {
		return err
	}
	return c.NoContent()
}

func promptTemplateRead(row model.AgentPromptTemplate, caller agent.Caller) schema.AgentPromptTemplateRead {
	allowed := agent.CapabilityAllowed(caller, row.Permission)
	content := row.Content
	if !caller.IsSystemAdmin() && (!allowed || !row.Enabled) {
		content = ""
	}
	args := agent.PromptTemplateArguments(&row)
	items := make([]schema.AgentPromptArgument, len(args))
	for i, arg := range args {
		items[i] = schema.AgentPromptArgument{Name: arg.Name, Description: arg.Description, Required: arg.Required}
	}
	return schema.AgentPromptTemplateRead{
		Name: row.Name, Title: row.Title, Description: row.Description, Content: content, Arguments: items,
		Permission: row.Permission, PermissionLabel: permissionLabel(row.Permission),
		Enabled: row.Enabled, Allowed: allowed, Version: row.Version, UpdatedAt: schema.NewAwareTime(row.UpdatedAt),
	}
}

func promptArgumentsInput(in []schema.AgentPromptArgument) []agent.PromptArgument {
	out := make([]agent.PromptArgument, len(in))
	for i, arg := range in {
		out[i] = agent.PromptArgument{Name: arg.Name, Description: arg.Description, Required: arg.Required}
	}
	return out
}

func listAgentPromptTemplates(c *web.Ctx) error {
	rows, err := agent.ListPromptTemplates(c.DB)
	if err != nil {
		return err
	}
	caller := callerOf(c)
	items := make([]schema.AgentPromptTemplateRead, len(rows))
	for i, row := range rows {
		items[i] = promptTemplateRead(row, caller)
	}
	return c.OK(schema.AgentPromptTemplateListRead{Items: items})
}

func createAgentPromptTemplate(c *web.Ctx) error {
	p := c.Params()
	var data schema.AgentPromptTemplateCreate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	enabled := true
	if data.Enabled != nil {
		enabled = *data.Enabled
	}
	row, err := agent.CreatePromptTemplate(c.DB, agent.PromptTemplateInput{
		Name: data.Name, Title: data.Title, Description: data.Description, Content: data.Content,
		Arguments: promptArgumentsInput(data.Arguments), Permission: data.Permission, Enabled: enabled,
	})
	if err != nil {
		return err
	}
	return c.Created(promptTemplateRead(*row, callerOf(c)))
}

func updateAgentPromptTemplate(c *web.Ctx) error {
	p := c.Params()
	name := p.PathStr("prompt_name", "max=64")
	var data schema.AgentPromptTemplateUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	var args *[]agent.PromptArgument
	if data.Arguments != nil {
		converted := promptArgumentsInput(*data.Arguments)
		args = &converted
	}
	row, err := agent.UpdatePromptTemplate(c.DB, name, agent.PromptTemplatePatch{
		Title: data.Title, Description: data.Description, Content: data.Content, Arguments: args,
		Permission: data.Permission, Enabled: data.Enabled, Version: data.Version,
	})
	if err != nil {
		return err
	}
	return c.OK(promptTemplateRead(*row, callerOf(c)))
}

func deleteAgentPromptTemplate(c *web.Ctx) error {
	p := c.Params()
	name := p.PathStr("prompt_name", "max=64")
	version := p.QueryIntRequired("version", "ge=0")
	if err := p.Err(); err != nil {
		return err
	}
	if err := agent.DeletePromptTemplate(c.DB, name, version); err != nil {
		return err
	}
	return c.NoContent()
}

func renderAgentPromptTemplate(c *web.Ctx) error {
	p := c.Params()
	name := p.PathStr("prompt_name", "max=64")
	var data schema.AgentPromptRenderRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	if data.Arguments == nil {
		data.Arguments = map[string]string{}
	}
	content, err := agent.RenderPromptForCaller(c.DB, callerOf(c), name, data.Arguments)
	if err != nil {
		return err
	}
	return c.OK(schema.AgentPromptRenderRead{Name: name, Content: content})
}

// ---------------- 会话 ----------------

func conversationRead(row model.AgentConversation) schema.AgentConversationRead {
	return schema.AgentConversationRead{
		ID: row.ID, Title: row.Title,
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
	if !agent.LLMConfigured() {
		return agent.LLMNotConfiguredError()
	}
	row, err := agent.CreateConversation(c.DB, c.UserID)
	if err != nil {
		return err
	}
	return c.Created(conversationRead(*row))
}

func listConversations(c *web.Ctx) error {
	p := c.Params()
	page, size := p.Page()
	if err := p.Err(); err != nil {
		return err
	}
	rows, total, err := agent.ListConversations(c.DB, c.UserID, page, size)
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
	if content == "" {
		return &web.ValidationError{Errors: []web.FieldError{web.ValueError([]any{"body", "content"}, "content 不能为空", data.Content)}}
	}
	// 流式响应复用统一的 Idempotency-Key 请求头作为本轮消息幂等键（落库为 turn_id）。
	clientID, err := web.RequireIdempotencyKey(c)
	if err != nil {
		return err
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
