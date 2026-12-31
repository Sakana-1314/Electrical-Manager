package appsettings

import (
	"context"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
)

// ToolSettings 是工具能力的全局启停配置；工具清单本身由代码定义，这里只保存被管理员停用的工具名。
type ToolSettings = DisabledListSettings

// GetToolSettings 读取工具启停配置；未配置时所有工具默认启用。
func GetToolSettings(s *db.Session) (*ToolSettings, error) {
	return GetDisabledList(s, ToolSettingsDef)
}

// GetToolSettingsCached 读取工具启停配置（Redis 版本化缓存；未命中时用独立短会话查库）。
func GetToolSettingsCached(ctx context.Context) (*ToolSettings, error) {
	return GetDisabledListCached(ctx, ToolSettingsDef)
}

// UpdateToolSettings 保存被停用的工具名（乐观锁 + upsert）。
func UpdateToolSettings(s *db.Session, disabled []string, version int64) (*ToolSettings, error) {
	return UpdateDisabledList(s, ToolSettingsDef, disabled, version)
}

// GetProfileSettings 读取智能体启停配置；未配置时全部智能体默认启用。
func GetProfileSettings(s *db.Session) (*DisabledListSettings, error) {
	return GetDisabledList(s, ProfileSettingsDef)
}

// GetProfileSettingsCached 读取智能体启停配置（Redis 版本化缓存）。
func GetProfileSettingsCached(ctx context.Context) (*DisabledListSettings, error) {
	return GetDisabledListCached(ctx, ProfileSettingsDef)
}

// UpdateProfileSettings 保存被停用的智能体 id 字符串（乐观锁 + upsert）。
func UpdateProfileSettings(s *db.Session, disabled []string, version int64) (*DisabledListSettings, error) {
	return UpdateDisabledList(s, ProfileSettingsDef, disabled, version)
}

// GetPromptTemplateSettings 读取提示词模板启停配置；未配置时全部模板默认启用。
func GetPromptTemplateSettings(s *db.Session) (*DisabledListSettings, error) {
	return GetDisabledList(s, PromptTemplateSettingsDef)
}

// GetPromptTemplateSettingsCached 读取提示词模板启停配置（Redis 版本化缓存）。
func GetPromptTemplateSettingsCached(ctx context.Context) (*DisabledListSettings, error) {
	return GetDisabledListCached(ctx, PromptTemplateSettingsDef)
}

// UpdatePromptTemplateSettings 保存被停用的模板名称（乐观锁 + upsert）。
func UpdatePromptTemplateSettings(s *db.Session, disabled []string, version int64) (*DisabledListSettings, error) {
	return UpdateDisabledList(s, PromptTemplateSettingsDef, disabled, version)
}
