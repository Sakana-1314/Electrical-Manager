// Package agent 是智能体相关的管理端接口：工具能力目录 / 启停、智能体配置、会话与流式对话。
package agent

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"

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

// Register 注册 /agent/profile、/agent/agents、/agent/tools、资源与提示词模板、/agent/conversations 路由。
func Register(r *web.Router) {
	// 能力目录与配置：管理端能力页由系统管理员访问，业务端需要 ai:use 读取可用智能体。
	caps := r.Group("/agent", auth.AICapabilityReader)

	agents := caps.Group("/agents")
	agents.GET("", listAgents)
	agents.POST("", createAgent, auth.SystemAdmin)
	agents.PATCH("/{agent_id}", updateAgent, auth.SystemAdmin)
	agents.DELETE("/{agent_id}", deleteAgent, auth.SystemAdmin)

	tools := caps.Group("/tools")
	tools.GET("", listAgentTools)
	tools.PATCH("/{tool_name}", updateAgentTool, auth.SystemAdmin)

	resources := caps.Group("/resources")
	resources.GET("", listAgentResources)
	resources.POST("", createAgentResource, auth.SystemAdmin)
	resources.PATCH("/{resource_name}", updateAgentResource, auth.SystemAdmin)
	resources.DELETE("/{resource_name}", deleteAgentResource, auth.SystemAdmin)

	prompts := caps.Group("/prompt-templates")
	prompts.GET("", listAgentPromptTemplates)
	prompts.POST("", createAgentPromptTemplate, auth.SystemAdmin)
	prompts.PATCH("/{prompt_name}", updateAgentPromptTemplate, auth.SystemAdmin)
	prompts.DELETE("/{prompt_name}", deleteAgentPromptTemplate, auth.SystemAdmin)
	prompts.POST("/{prompt_name}/render", renderAgentPromptTemplate)

	// 智能体对话与个人会话：业务端能力，统一要求 ai:use。
	ai := r.Group("/agent", auth.AIUser)
	ai.GET("/profile", getAgentProfile)
	conv := ai.Group("/conversations")
	conv.GET("", listConversations)
	conv.POST("", createConversation)
	conv.GET("/{conversation_id}", getConversation)
	conv.PATCH("/{conversation_id}", updateConversation)
	conv.DELETE("/{conversation_id}", deleteConversation)
	registerBotRoutes(ai)
	registerWS(r)

	if os.Getenv("APP_TEST_HOOKS") == "1" {
		// 测试钩子：运行时覆盖模型接口配置，供集成测试指向本地桩服务（仅 APP_TEST_HOOKS=1 可调用）。
		r.Raw().POST("/../../__test__/agent/llm", setAgentLLMTestConfig)
		// 测试钩子：手动触发一次会话归档 / 过期清理，便于黑盒测试不依赖系统时钟。
		hooks := r.Group("/__test__/agent")
		hooks.POST("/conversation-maintenance", func(c *web.Ctx) error {
			archived, deleted, err := agent.RunConversationMaintenanceOnce(c.Std())
			if err != nil {
				return err
			}
			return c.OK(map[string]any{"archived": archived, "deleted": deleted})
		})
		// 测试钩子：把微信 Bot 客户端指向本地桩服务，并手动驱动一轮取消息 / 处理。
		hooks.POST("/wechat/config", func(c *web.Ctx) error {
			p := c.Params()
			var data struct {
				BaseURL string `json:"base_url"`
			}
			p.Body(&data)
			if err := p.Err(); err != nil {
				return err
			}
			agent.SetTestWeChatBotBaseURL(data.BaseURL)
			return c.OK(map[string]any{"ok": true})
		})
		hooks.POST("/wechat/run-once", func(c *web.Ctx) error {
			bindings, messages, err := agent.RunWeChatBotOnce(c.Std())
			if err != nil {
				return err
			}
			return c.OK(map[string]any{"bindings": bindings, "messages": messages})
		})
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

// ---------------- 智能体配置 ----------------

func agentRead(row model.AgentProfile, caller agent.Caller) schema.AgentRead {
	systemPrompt := ""
	if caller.IsSystemAdmin() {
		systemPrompt = row.SystemPrompt
	}
	return schema.AgentRead{
		ID: row.ID, Name: row.Name, Description: row.Description, SystemPrompt: systemPrompt,
		ToolsEnabled: row.ToolsEnabled, Enabled: row.Enabled, Usable: agent.ProfileUsable(&row),
		Version: row.Version, UpdatedAt: schema.NewAwareTime(row.UpdatedAt),
	}
}

func listAgents(c *web.Ctx) error {
	caller := callerOf(c)
	rows, err := agent.ListProfiles(c.DB)
	if err != nil {
		return err
	}
	visible, _, err := agent.VisibleTools(c.DB, caller)
	if err != nil {
		return err
	}
	items := make([]schema.AgentRead, len(rows))
	for i, row := range rows {
		items[i] = agentRead(row, caller)
	}
	return c.OK(schema.AgentListRead{
		Items: items, LLMConfigured: agent.LLMConfigured(), ToolCount: len(visible),
	})
}

func createAgent(c *web.Ctx) error {
	p := c.Params()
	var data schema.AgentCreate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	enabled := true
	if data.Enabled != nil {
		enabled = *data.Enabled
	}
	toolsEnabled := true
	if data.ToolsEnabled != nil {
		toolsEnabled = *data.ToolsEnabled
	}
	row, err := agent.CreateProfile(c.DB, agent.ProfileInput{
		Name: data.Name, Description: data.Description, SystemPrompt: data.SystemPrompt,
		ToolsEnabled: toolsEnabled, Enabled: enabled,
	})
	if err != nil {
		return err
	}
	return c.Created(agentRead(*row, callerOf(c)))
}

func updateAgent(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("agent_id")
	var data schema.AgentUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	row, err := agent.UpdateProfile(c.DB, id, agent.ProfilePatch{
		Name: data.Name, Description: data.Description, SystemPrompt: data.SystemPrompt,
		ToolsEnabled: data.ToolsEnabled, Enabled: data.Enabled, Version: data.Version,
	})
	if err != nil {
		return err
	}
	return c.OK(agentRead(*row, callerOf(c)))
}

func deleteAgent(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("agent_id")
	version := p.QueryIntRequired("version", "ge=0")
	if err := p.Err(); err != nil {
		return err
	}
	if err := agent.DeleteProfile(c.DB, id, version); err != nil {
		return err
	}
	return c.NoContent()
}

// getAgentProfile 返回默认智能体概要（兼容旧版单智能体客户端；新版使用 GET /agent/agents）。
func getAgentProfile(c *web.Ctx) error {
	visible, _, err := agent.VisibleTools(c.DB, callerOf(c))
	if err != nil {
		return err
	}
	rows, err := agent.ListProfiles(c.DB)
	if err != nil {
		return err
	}
	var profile *model.AgentProfile
	for i := range rows {
		if agent.ProfileUsable(&rows[i]) {
			profile = &rows[i]
			break
		}
	}
	display := profile
	if display == nil && len(rows) > 0 {
		display = &rows[0]
	}
	name, description := "", ""
	if display != nil {
		name, description = display.Name, display.Description
	}
	llmConfigured := agent.LLMConfigured()
	available := true
	reason := ""
	toolCount := len(visible)
	if profile != nil && !profile.ToolsEnabled {
		toolCount = 0
	}
	switch {
	case !llmConfigured:
		available = false
		reason = "模型接口未配置"
	case profile == nil:
		available = false
		reason = "暂无可用的智能体（已停用或未配置提示词）"
	case profile.ToolsEnabled && len(visible) == 0:
		available = false
		reason = "当前账号没有可用的工具（无权限或工具已停用）"
	}
	return c.OK(schema.AgentProfileRead{
		Name: name, Description: description, Available: available,
		UnavailableReason: reason, ToolCount: toolCount, LLMConfigured: llmConfigured,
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

func profileLookup(rows []model.AgentProfile) (map[int64]model.AgentProfile, *model.AgentProfile) {
	byID := make(map[int64]model.AgentProfile, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	var fallback *model.AgentProfile
	for i := range rows {
		if agent.ProfileUsable(&rows[i]) {
			fallback = &rows[i]
			break
		}
	}
	if fallback == nil && len(rows) > 0 {
		fallback = &rows[0]
	}
	return byID, fallback
}

func conversationProfile(row model.AgentConversation, byID map[int64]model.AgentProfile, fallback *model.AgentProfile) *model.AgentProfile {
	if row.AgentProfileID != nil {
		if profile, ok := byID[*row.AgentProfileID]; ok {
			return &profile
		}
	}
	return fallback
}

func conversationRead(row model.AgentConversation, profile *model.AgentProfile) schema.AgentConversationRead {
	var agentID int64
	agentName := ""
	if profile != nil {
		agentID = profile.ID
		agentName = profile.Name
	}
	var archivedAt *schema.AwareTime
	if row.ArchivedAt != nil {
		v := schema.NewAwareTime(*row.ArchivedAt)
		archivedAt = &v
	}
	return schema.AgentConversationRead{
		ID: row.ID, AgentID: agentID, AgentName: agentName, Title: row.Title,
		ArchivedAt: archivedAt,
		CreatedAt:  schema.NewAwareTime(row.CreatedAt), UpdatedAt: schema.NewAwareTime(row.UpdatedAt),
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
	var data schema.AgentConversationCreate
	raw, err := c.RawBody()
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		if errs := web.DecodeJSONBody(raw, &data, []any{"body"}); len(errs) > 0 {
			return &web.ValidationError{Errors: errs}
		}
	}
	profile, err := agent.ResolveProfileForConversation(c.DB, data.AgentID)
	if err != nil {
		return err
	}
	row, err := agent.CreateConversation(c.DB, c.UserID, profile)
	if err != nil {
		return err
	}
	return c.Created(conversationRead(*row, profile))
}

func listConversations(c *web.Ctx) error {
	p := c.Params()
	page, size := p.Page()
	archived := p.QueryBool("archived", false)
	if err := p.Err(); err != nil {
		return err
	}
	rows, total, err := agent.ListConversations(c.DB, c.UserID, archived, page, size)
	if err != nil {
		return err
	}
	profiles, err := agent.ListProfiles(c.DB)
	if err != nil {
		return err
	}
	byID, fallback := profileLookup(profiles)
	items := make([]schema.AgentConversationRead, len(rows))
	for i, row := range rows {
		items[i] = conversationRead(row, conversationProfile(row, byID, fallback))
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
	profiles, err := agent.ListProfiles(c.DB)
	if err != nil {
		return err
	}
	byID, fallback := profileLookup(profiles)
	out := schema.AgentConversationDetail{
		AgentConversationRead: conversationRead(*row, conversationProfile(*row, byID, fallback)),
	}
	out.Messages = make([]schema.AgentMessageRead, len(messages))
	for i, msg := range messages {
		out.Messages[i] = messageRead(msg)
	}
	return c.OK(out)
}

func updateConversation(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("conversation_id")
	var data schema.AgentConversationUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	row, err := agent.SetConversationArchived(c.DB, c.UserID, id, *data.Archived)
	if err != nil {
		return err
	}
	profiles, err := agent.ListProfiles(c.DB)
	if err != nil {
		return err
	}
	byID, fallback := profileLookup(profiles)
	return c.OK(conversationRead(*row, conversationProfile(*row, byID, fallback)))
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
