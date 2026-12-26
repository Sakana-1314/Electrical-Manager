package agent

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

const (
	maxAgentNameRunes   = 120
	maxAgentDescRunes   = 1000
	maxAgentPromptRunes = 50000
)

// ProfileInput 是新建智能体的字段。
type ProfileInput struct {
	Name         string
	Description  string
	SystemPrompt string
	ToolsEnabled bool
	Enabled      bool
}

// ProfilePatch 是修改智能体的字段；空指针表示保持原值。
type ProfilePatch struct {
	Name         *string
	Description  *string
	SystemPrompt *string
	ToolsEnabled *bool
	Enabled      *bool
	Version      int64
}

// ProfileUsable 判断智能体是否可用于对话：已启用且配置了非空提示词。
func ProfileUsable(row *model.AgentProfile) bool {
	return row != nil && row.Enabled && strings.TrimSpace(row.SystemPrompt) != ""
}

func validateProfileFields(name, description, systemPrompt string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxAgentNameRunes {
		return capabilityValidation("名称不能为空且不超过 120 个字符")
	}
	if utf8.RuneCountInString(description) > maxAgentDescRunes {
		return capabilityValidation("说明不超过 1000 个字符")
	}
	if strings.TrimSpace(systemPrompt) == "" || utf8.RuneCountInString(systemPrompt) > maxAgentPromptRunes {
		return capabilityValidation("提示词不能为空且不超过 50000 个字符")
	}
	return nil
}

func agentUnavailable(message string) *apperr.Error {
	if message == "" {
		message = "智能体不可用（已停用或未配置提示词）"
	}
	return apperr.New("AGENT_UNAVAILABLE", message).WithStatus(400)
}

// ListProfiles 按创建顺序列出全部智能体配置。
func ListProfiles(s *db.Session) ([]model.AgentProfile, error) {
	var rows []model.AgentProfile
	err := s.Select(&rows, "SELECT "+model.ColsAgentProfile+" FROM agent_profile ORDER BY id ASC")
	return rows, err
}

// GetProfile 按 id 读取智能体配置；不存在时返回 NOT_FOUND。
func GetProfile(s *db.Session, id int64) (*model.AgentProfile, error) {
	var row model.AgentProfile
	found, err := s.Find(&row, "SELECT "+model.ColsAgentProfile+" FROM agent_profile WHERE id = ?", id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.NotFound("智能体")
	}
	return &row, nil
}

// DefaultProfile 返回第一个可用（已启用且有提示词）的智能体；没有时返回 nil。
func DefaultProfile(s *db.Session) (*model.AgentProfile, error) {
	rows, err := ListProfiles(s)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if ProfileUsable(&rows[i]) {
			return &rows[i], nil
		}
	}
	return nil, nil
}

func profileNameExists(s *db.Session, name string, excludeID int64) (bool, error) {
	var id int64
	found, err := s.Find(&id, "SELECT id FROM agent_profile WHERE name = ? AND id <> ?", name, excludeID)
	if err != nil || !found {
		return false, err
	}
	return true, nil
}

// CreateProfile 新建智能体配置；名称重复返回 409 DATA_CONFLICT，提示词不能为空。
func CreateProfile(s *db.Session, in ProfileInput) (*model.AgentProfile, error) {
	in.Name = strings.TrimSpace(in.Name)
	if err := validateProfileFields(in.Name, in.Description, in.SystemPrompt); err != nil {
		return nil, err
	}
	exists, err := profileNameExists(s, in.Name, 0)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, apperr.New("DATA_CONFLICT", "智能体名称已存在").WithStatus(409)
	}
	now := common.UTCNow()
	row := &model.AgentProfile{
		Name: in.Name, Description: in.Description, SystemPrompt: in.SystemPrompt,
		ToolsEnabled: in.ToolsEnabled, Enabled: in.Enabled, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	id, err := s.Insert("INSERT INTO agent_profile (name, description, system_prompt, tools_enabled, enabled, version, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		row.Name, row.Description, row.SystemPrompt, row.ToolsEnabled, row.Enabled, row.Version, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		return nil, err
	}
	row.ID = id
	return row, nil
}

// UpdateProfile 修改智能体配置，使用版本号乐观锁。
func UpdateProfile(s *db.Session, id int64, patch ProfilePatch) (*model.AgentProfile, error) {
	var row model.AgentProfile
	found, err := s.Find(&row, "SELECT "+model.ColsAgentProfile+" FROM agent_profile WHERE id = ? FOR UPDATE", id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.NotFound("智能体")
	}
	if err := apperr.ValidateVersion(&patch.Version, row.Version); err != nil {
		return nil, err
	}
	if patch.Name != nil {
		row.Name = strings.TrimSpace(*patch.Name)
	}
	if patch.Description != nil {
		row.Description = *patch.Description
	}
	if patch.SystemPrompt != nil {
		row.SystemPrompt = *patch.SystemPrompt
	}
	if patch.ToolsEnabled != nil {
		row.ToolsEnabled = *patch.ToolsEnabled
	}
	if patch.Enabled != nil {
		row.Enabled = *patch.Enabled
	}
	if err := validateProfileFields(row.Name, row.Description, row.SystemPrompt); err != nil {
		return nil, err
	}
	exists, err := profileNameExists(s, row.Name, row.ID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, apperr.New("DATA_CONFLICT", "智能体名称已存在").WithStatus(409)
	}
	row.Version++
	row.UpdatedAt = common.UTCNow()
	_, err = s.Exec("UPDATE agent_profile SET name = ?, description = ?, system_prompt = ?, tools_enabled = ?, enabled = ?, version = ?, updated_at = ? WHERE id = ?",
		row.Name, row.Description, row.SystemPrompt, row.ToolsEnabled, row.Enabled, row.Version, row.UpdatedAt, row.ID)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// DeleteProfile 删除智能体配置；已有会话引用时返回 409 AGENT_IN_USE（提示改为停用）。
func DeleteProfile(s *db.Session, id, version int64) error {
	var row model.AgentProfile
	found, err := s.Find(&row, "SELECT "+model.ColsAgentProfile+" FROM agent_profile WHERE id = ? FOR UPDATE", id)
	if err != nil {
		return err
	}
	if !found {
		return apperr.NotFound("智能体")
	}
	if err := apperr.ValidateVersion(&version, row.Version); err != nil {
		return err
	}
	var used int64
	if err := s.Get(&used, "SELECT COUNT(*) FROM agent_conversation WHERE agent_profile_id = ?", id); err != nil {
		return err
	}
	if used > 0 {
		return apperr.New("AGENT_IN_USE", "该智能体已有会话记录，无法删除，请改为停用").WithStatus(409)
	}
	_, err = s.Exec("DELETE FROM agent_profile WHERE id = ? AND version = ?", row.ID, version)
	return err
}

// ResolveProfileForConversation 解析新建会话或首次对话使用的可用智能体；
// 指定 id 不存在返回 NOT_FOUND，停用或未配置提示词返回 AGENT_UNAVAILABLE。
func ResolveProfileForConversation(s *db.Session, profileID *int64) (*model.AgentProfile, error) {
	if profileID == nil || *profileID <= 0 {
		profile, err := DefaultProfile(s)
		if err != nil {
			return nil, err
		}
		if profile == nil {
			return nil, agentUnavailable("暂无可用的智能体（已停用或未配置提示词），请联系管理员配置")
		}
		return profile, nil
	}
	profile, err := GetProfile(s, *profileID)
	if err != nil {
		return nil, err
	}
	if !profile.Enabled {
		return nil, agentUnavailable("智能体「" + profile.Name + "」已停用，请选择其他智能体")
	}
	if strings.TrimSpace(profile.SystemPrompt) == "" {
		return nil, agentUnavailable("智能体「" + profile.Name + "」未配置提示词，无法使用")
	}
	return profile, nil
}

// ResolveConversationProfile 解析已有会话的智能体配置：历史会话（agent_profile_id 为空）回退默认可用智能体。
func ResolveConversationProfile(s *db.Session, conv *model.AgentConversation) (*model.AgentProfile, error) {
	if conv.AgentProfileID == nil {
		profile, err := DefaultProfile(s)
		if err != nil {
			return nil, err
		}
		if profile == nil {
			return nil, agentUnavailable("暂无可用的智能体（已停用或未配置提示词），请联系管理员配置")
		}
		return profile, nil
	}
	profile, err := GetProfile(s, *conv.AgentProfileID)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == "NOT_FOUND" {
			return nil, agentUnavailable("会话所属的智能体不存在或已删除")
		}
		return nil, err
	}
	if !profile.Enabled {
		return nil, agentUnavailable("智能体「" + profile.Name + "」已停用，请新建会话并选择其他智能体")
	}
	if strings.TrimSpace(profile.SystemPrompt) == "" {
		return nil, agentUnavailable("智能体「" + profile.Name + "」未配置提示词，无法使用")
	}
	return profile, nil
}
