package appsettings

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/cache"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

// toolSettingsKey 是智能体工具启停配置在 system_setting 里的独立键。
// 工具清单本身由代码定义；这里只保存被管理员停用的工具名。
const toolSettingsKey = "agent_tool_settings"

const toolSettingsCacheScope = "platform:agent-tool-settings"

type toolSettingsPayload struct {
	DisabledTools []string `json:"disabled_tools"`
}

// ToolSettings 是工具能力的全局启停配置。
type ToolSettings struct {
	DisabledTools []string       `json:"disabled_tools"`
	UpdatedAt     *jtype.UTCTime `json:"updated_at"`
	Version       int64          `json:"version"`
}

// DisabledSet 返回便于查询的集合。
func (t *ToolSettings) DisabledSet() map[string]bool {
	out := make(map[string]bool, len(t.DisabledTools))
	for _, name := range t.DisabledTools {
		out[name] = true
	}
	return out
}

func normalizeToolNames(names []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func defaultsToolSettings() *ToolSettings {
	return &ToolSettings{DisabledTools: []string{}}
}

func toolSettingsFromData(data map[string]any, version int64, updatedAt *jtype.UTCTime) *ToolSettings {
	settings := defaultsToolSettings()
	settings.Version = version
	settings.UpdatedAt = updatedAt
	raw, ok := data["disabled_tools"].([]any)
	if !ok {
		return settings
	}
	names := make([]string, 0, len(raw))
	for _, item := range raw {
		if name, ok := item.(string); ok {
			names = append(names, name)
		}
	}
	settings.DisabledTools = normalizeToolNames(names)
	return settings
}

// GetToolSettings 读取工具启停配置；未配置时所有工具默认启用。
func GetToolSettings(s *db.Session) (*ToolSettings, error) {
	var row model.SystemSetting
	found, err := s.Find(&row, "SELECT "+model.ColsSystemSetting+" FROM system_setting WHERE setting_key = ?", toolSettingsKey)
	if err != nil {
		return nil, err
	}
	if !found {
		return defaultsToolSettings(), nil
	}
	updated := jtype.NewUTC(row.UpdatedAt)
	return toolSettingsFromData(jsonObject(row.SettingValue), row.Version, &updated), nil
}

// GetToolSettingsCached 读取工具启停配置（Redis 版本化缓存；未命中时用独立短会话查库）。
func GetToolSettingsCached(ctx context.Context) (*ToolSettings, error) {
	return cache.GetOrLoad(ctx, toolSettingsCacheScope, 5*time.Minute,
		func(loadCtx context.Context) (*ToolSettings, error) {
			s := db.NewSession(loadCtx)
			defer s.Close()
			return GetToolSettings(s)
		})
}

// UpdateToolSettings 保存被停用的工具名（乐观锁 + upsert）。
func UpdateToolSettings(s *db.Session, disabled []string, version int64) (*ToolSettings, error) {
	current, err := GetToolSettings(s)
	if err != nil {
		return nil, err
	}
	if err := apperr.ValidateVersion(&version, current.Version); err != nil {
		return nil, err
	}
	now := common.UTCNow()
	updated := jtype.NewUTC(now)
	next := &ToolSettings{
		DisabledTools: normalizeToolNames(disabled),
		UpdatedAt:     &updated,
		Version:       current.Version + 1,
	}
	value, err := jtype.ToJSON(toolSettingsPayload{DisabledTools: next.DisabledTools})
	if err != nil {
		return nil, err
	}
	var exists int
	found, err := s.Find(&exists, "SELECT 1 FROM system_setting WHERE setting_key = ?", toolSettingsKey)
	if err != nil {
		return nil, err
	}
	if found {
		res, err := s.Exec("UPDATE system_setting SET setting_value = ?, version = ?, updated_at = ? WHERE setting_key = ? AND version = ?",
			value, next.Version, now, toolSettingsKey, current.Version)
		if err != nil {
			return nil, err
		}
		if err := common.RequireVersionWrite(s, res, current.Version, "SELECT version FROM system_setting WHERE setting_key = ?", toolSettingsKey); err != nil {
			return nil, err
		}
	} else {
		res, err := s.Exec("INSERT INTO system_setting (setting_key, setting_value, version, updated_at) VALUES (?, ?, ?, ?) ON CONFLICT (setting_key) DO NOTHING",
			toolSettingsKey, value, next.Version, now)
		if err != nil {
			return nil, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return nil, err
		}
		if n == 0 {
			var actual int64
			ok, err := s.Find(&actual, "SELECT version FROM system_setting WHERE setting_key = ?", toolSettingsKey)
			if err != nil {
				return nil, err
			}
			if ok {
				return nil, apperr.VersionConflict(version, actual)
			}
		}
	}
	cache.BumpAfterCommit(s, toolSettingsCacheScope)
	return next, nil
}
