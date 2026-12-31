package agent

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/appsettings"
)

var (
	registryOnce sync.Once
	registry     []*Tool
	byName       map[string]*Tool
)

func toolRegistry() []*Tool {
	registryOnce.Do(func() {
		registry = append(purchaseTools(), ledgerTools()...)
		byName = make(map[string]*Tool, len(registry))
		for _, t := range registry {
			if t.PermissionKey != "" {
				perm, ok := domain.PermissionForKey(t.PermissionKey)
				if !ok {
					panic("agent: 未知权限键 " + t.PermissionKey + "（工具 " + t.Name + "）")
				}
				t.Permission = perm
			}
			if _, dup := byName[t.Name]; dup {
				panic("agent: 工具名重复 " + t.Name)
			}
			byName[t.Name] = t
		}
	})
	return registry
}

// ListTools 返回全部内置工具（固定顺序）。
func ListTools() []*Tool { return toolRegistry() }

// ToolByName 按名称获取工具；不存在返回 nil。
func ToolByName(name string) *Tool {
	toolRegistry()
	return byName[name]
}

// ToolAllowed 判断调用者是否拥有该工具要求的权限。
func ToolAllowed(caller Caller, tool *Tool) bool {
	return tool.Permission == 0 || caller.HasPermission(tool.Permission)
}

// ToolEnabled 判断工具是否未被管理员停用。
func ToolEnabled(settings *appsettings.ToolSettings, name string) bool {
	return !settings.DisabledSet()[name]
}

// ToolBoundToProfile 判断工具是否属于智能体写死的工具范围：模块必须匹配，只读智能体只能调用只读工具。
func ToolBoundToProfile(profile *AgentProfile, tool *Tool) bool {
	if profile == nil || !profile.ToolsEnabled || tool == nil {
		return false
	}
	matched := false
	for _, module := range profile.ToolModules {
		if module == tool.ModuleKey {
			matched = true
			break
		}
	}
	if !matched {
		return false
	}
	if profile.ReadOnlyTools && !tool.ReadOnly {
		return false
	}
	return true
}

// visibleToolsWithSettings 返回调用者可用且已启用的工具；profile 非 nil 时再按智能体写死的工具范围过滤。
func visibleToolsWithSettings(caller Caller, profile *AgentProfile, settings *appsettings.ToolSettings) []*Tool {
	disabled := settings.DisabledSet()
	out := make([]*Tool, 0, len(ListTools()))
	for _, t := range ListTools() {
		if disabled[t.Name] || !ToolAllowed(caller, t) {
			continue
		}
		if profile != nil && !ToolBoundToProfile(profile, t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// VisibleTools 返回调用者可用且已启用的工具。
func VisibleTools(s *db.Session, caller Caller) ([]*Tool, *appsettings.ToolSettings, error) {
	settings, err := appsettings.GetToolSettingsCached(s.Ctx())
	if err != nil {
		return nil, nil, err
	}
	return visibleToolsWithSettings(caller, nil, settings), settings, nil
}

// VisibleToolsForProfile 返回调用者在指定智能体下可用且已启用的工具（按智能体写死的工具范围过滤）。
func VisibleToolsForProfile(s *db.Session, caller Caller, profile *AgentProfile) ([]*Tool, error) {
	settings, err := appsettings.GetToolSettingsCached(s.Ctx())
	if err != nil {
		return nil, err
	}
	return visibleToolsWithSettings(caller, profile, settings), nil
}

// ListVisibleTools 用独立短会话读取启停配置后返回调用者可用工具。
func ListVisibleTools(ctx context.Context, caller Caller) ([]*Tool, error) {
	s := db.NewSession(ctx)
	defer s.Close()
	tools, _, err := VisibleTools(s, caller)
	return tools, err
}

// ExecuteTool 执行一个工具：校验权限 / 启停 / 项目上下文后用独立短事务直连 service。
func ExecuteTool(ctx context.Context, caller Caller, name string, args json.RawMessage) (any, error) {
	tool := ToolByName(name)
	if tool == nil {
		return nil, &ToolError{Code: "TOOL_NOT_FOUND", Message: "工具不存在：" + name}
	}
	if !ToolAllowed(caller, tool) {
		return nil, &ToolError{Code: "PERMISSION_DENIED", Message: "没有执行此工具的权限"}
	}
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	s := db.NewSession(ctx)
	defer s.Close()
	settings, err := appsettings.GetToolSettingsCached(s.Ctx())
	if err != nil {
		return nil, normalizeToolError(err)
	}
	if !ToolEnabled(settings, name) {
		return nil, &ToolError{Code: "TOOL_DISABLED", Message: "工具已被管理员停用：" + name}
	}
	if tool.RequiresProject {
		if caller.ProjectID <= 0 {
			return nil, &ToolError{Code: "PROJECT_REQUIRED", Message: "该工具需要项目上下文"}
		}
		s.SetProject(caller.ProjectID)
	}
	result, err := tool.handler(s, caller, args)
	if err != nil {
		s.Rollback()
		return nil, normalizeToolError(err)
	}
	if err := s.Commit(); err != nil {
		s.Rollback()
		return nil, normalizeToolError(err)
	}
	if result == nil {
		result = map[string]any{}
	}
	return result, nil
}

// CatalogEntry 是工具能力页面展示的目录项（含启停状态与当前用户是否可用）。
type CatalogEntry struct {
	Name            string
	Title           string
	Description     string
	Module          string
	ModuleKey       string
	Permission      string
	PermissionLabel string
	RequiresProject bool
	ReadOnly        bool
	Destructive     bool
	Enabled         bool
	Allowed         bool
	InputSchema     map[string]any
	OutputSchema    map[string]any
}

func catalogEntry(t *Tool, settings *appsettings.ToolSettings, caller Caller) CatalogEntry {
	permissionLabel := ""
	if t.PermissionKey != "" {
		for _, def := range domain.PermissionCatalog {
			if def.Key == t.PermissionKey {
				permissionLabel = def.Label
				break
			}
		}
	}
	return CatalogEntry{
		Name: t.Name, Title: t.Title, Description: t.Description, Module: t.Module, ModuleKey: t.ModuleKey,
		Permission: t.PermissionKey, PermissionLabel: permissionLabel,
		RequiresProject: t.RequiresProject, ReadOnly: t.ReadOnly, Destructive: t.Destructive,
		Enabled: ToolEnabled(settings, t.Name), Allowed: ToolAllowed(caller, t),
		InputSchema: t.InputSchema, OutputSchema: t.OutputSchema,
	}
}

// ToolCatalog 返回工具能力页面所需的完整目录。
func ToolCatalog(s *db.Session, caller Caller) ([]CatalogEntry, int64, error) {
	settings, err := appsettings.GetToolSettingsCached(s.Ctx())
	if err != nil {
		return nil, 0, err
	}
	tools := ListTools()
	out := make([]CatalogEntry, 0, len(tools))
	for _, t := range tools {
		out = append(out, catalogEntry(t, settings, caller))
	}
	return out, settings.Version, nil
}

// LLMConfigured 模型接口是否已配置。
func LLMConfigured() bool { return llmConfigured() }

// LLMNotConfiguredError 模型未配置时返回的统一错误。
func LLMNotConfiguredError() error { return errAgentNotConfigured }
