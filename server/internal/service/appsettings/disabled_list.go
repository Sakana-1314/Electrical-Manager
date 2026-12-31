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

// DisabledListDef 描述一组「代码内固定目录、只允许管理员启停」的停用名单配置。
// 名单保存在 system_setting 的独立键里，值为 JSON 对象：{"<field>": ["被停用的名称或 id"]}。
type DisabledListDef struct {
	Key        string
	Field      string
	CacheScope string
}

// 智能体工具、智能体与提示词模板的启停配置（目录本身都在代码侧固定）。
var (
	ToolSettingsDef = DisabledListDef{
		Key:        "agent_tool_settings",
		Field:      "disabled_tools",
		CacheScope: "platform:agent-tool-settings",
	}
	ProfileSettingsDef = DisabledListDef{
		Key:        "agent_profile_settings",
		Field:      "disabled_profiles",
		CacheScope: "platform:agent-profile-settings",
	}
	PromptTemplateSettingsDef = DisabledListDef{
		Key:        "agent_prompt_template_settings",
		Field:      "disabled_prompt_templates",
		CacheScope: "platform:agent-prompt-template-settings",
	}
)

// DisabledListSettings 是一组启停配置（未列出的项默认启用）。
type DisabledListSettings struct {
	Disabled  []string       `json:"disabled"`
	UpdatedAt *jtype.UTCTime `json:"updated_at"`
	Version   int64          `json:"version"`
}

// DisabledSet 返回便于查询的集合。
func (d *DisabledListSettings) DisabledSet() map[string]bool {
	out := make(map[string]bool, len(d.Disabled))
	for _, name := range d.Disabled {
		out[name] = true
	}
	return out
}

func normalizeDisabled(names []string) []string {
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

func defaultsDisabledList() *DisabledListSettings {
	return &DisabledListSettings{Disabled: []string{}}
}

func disabledListFromData(def DisabledListDef, data map[string]any, version int64, updatedAt *jtype.UTCTime) *DisabledListSettings {
	settings := defaultsDisabledList()
	settings.Version = version
	settings.UpdatedAt = updatedAt
	raw, ok := data[def.Field].([]any)
	if !ok {
		return settings
	}
	names := make([]string, 0, len(raw))
	for _, item := range raw {
		if name, ok := item.(string); ok {
			names = append(names, name)
		}
	}
	settings.Disabled = normalizeDisabled(names)
	return settings
}

// GetDisabledList 读取一组启停配置；未配置时全部启用。
func GetDisabledList(s *db.Session, def DisabledListDef) (*DisabledListSettings, error) {
	var row model.SystemSetting
	found, err := s.Find(&row, "SELECT "+model.ColsSystemSetting+" FROM system_setting WHERE setting_key = ?", def.Key)
	if err != nil {
		return nil, err
	}
	if !found {
		return defaultsDisabledList(), nil
	}
	updated := jtype.NewUTC(row.UpdatedAt)
	return disabledListFromData(def, jsonObject(row.SettingValue), row.Version, &updated), nil
}

// GetDisabledListCached 读取启停配置（Redis 版本化缓存；未命中时用独立短会话查库）。
func GetDisabledListCached(ctx context.Context, def DisabledListDef) (*DisabledListSettings, error) {
	return cache.GetOrLoad(ctx, def.CacheScope, 5*time.Minute,
		func(loadCtx context.Context) (*DisabledListSettings, error) {
			s := db.NewSession(loadCtx)
			defer s.Close()
			return GetDisabledList(s, def)
		})
}

// UpdateDisabledList 保存停用名单（乐观锁 + upsert）。
func UpdateDisabledList(s *db.Session, def DisabledListDef, disabled []string, version int64) (*DisabledListSettings, error) {
	current, err := GetDisabledList(s, def)
	if err != nil {
		return nil, err
	}
	if err := apperr.ValidateVersion(&version, current.Version); err != nil {
		return nil, err
	}
	now := common.UTCNow()
	updated := jtype.NewUTC(now)
	next := &DisabledListSettings{
		Disabled:  normalizeDisabled(disabled),
		UpdatedAt: &updated,
		Version:   current.Version + 1,
	}
	value, err := jtype.ToJSON(map[string]any{def.Field: next.Disabled})
	if err != nil {
		return nil, err
	}
	var exists int
	found, err := s.Find(&exists, "SELECT 1 FROM system_setting WHERE setting_key = ?", def.Key)
	if err != nil {
		return nil, err
	}
	if found {
		res, err := s.Exec("UPDATE system_setting SET setting_value = ?, version = ?, updated_at = ? WHERE setting_key = ? AND version = ?",
			value, next.Version, now, def.Key, current.Version)
		if err != nil {
			return nil, err
		}
		if err := common.RequireVersionWrite(s, res, current.Version, "SELECT version FROM system_setting WHERE setting_key = ?", def.Key); err != nil {
			return nil, err
		}
	} else {
		res, err := s.Exec("INSERT INTO system_setting (setting_key, setting_value, version, updated_at) VALUES (?, ?, ?, ?) ON CONFLICT (setting_key) DO NOTHING",
			def.Key, value, next.Version, now)
		if err != nil {
			return nil, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return nil, err
		}
		if n == 0 {
			var actual int64
			ok, err := s.Find(&actual, "SELECT version FROM system_setting WHERE setting_key = ?", def.Key)
			if err != nil {
				return nil, err
			}
			if ok {
				return nil, apperr.VersionConflict(version, actual)
			}
		}
	}
	cache.BumpAfterCommit(s, def.CacheScope)
	return next, nil
}
