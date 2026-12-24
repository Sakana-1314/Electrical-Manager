package agent

import (
	"errors"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

// BotProviderWeChatClaw 是当前唯一支持的智能体 Bot 渠道（腾讯微信 ClawBot / iLink Bot API）。
const BotProviderWeChatClaw = "wechat_clawbot"

// 绑定状态：ACTIVE 正常轮询；EXPIRED 凭证失效（ret -14），需重新扫码。
const (
	BotStatusActive  = "ACTIVE"
	BotStatusExpired = "EXPIRED"
)

// FindBotBinding 读取当前用户在指定渠道的绑定；不存在时返回 nil。
func FindBotBinding(s *db.Session, userID int64, provider string) (*model.AgentBotBinding, error) {
	var row model.AgentBotBinding
	found, err := s.Find(&row, "SELECT "+model.ColsAgentBotBinding+" FROM agent_bot_binding WHERE user_id = ? AND provider = ?", userID, provider)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

// FindBotBindingByID 按 id 读取绑定（后台任务用）。
func FindBotBindingByID(s *db.Session, id int64) (*model.AgentBotBinding, error) {
	var row model.AgentBotBinding
	found, err := s.Find(&row, "SELECT "+model.ColsAgentBotBinding+" FROM agent_bot_binding WHERE id = ?", id)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

// ListActiveBotBindings 列出指定渠道所有可轮询的绑定（后台任务用，系统上下文）。
func ListActiveBotBindings(s *db.Session, provider string) ([]model.AgentBotBinding, error) {
	var rows []model.AgentBotBinding
	err := s.Select(&rows, "SELECT "+model.ColsAgentBotBinding+" FROM agent_bot_binding WHERE provider = ? AND status = ? ORDER BY id ASC", provider, BotStatusActive)
	return rows, err
}

// SaveBotBinding 写入 / 更新一个渠道绑定：同一用户同一渠道只保留一条，
// 重新绑定会覆盖凭证、清空游标并恢复 ACTIVE。
func SaveBotBinding(s *db.Session, userID int64, provider, botID, externalUserID, baseURL, tokenEnc string) (*model.AgentBotBinding, error) {
	now := common.UTCNow()
	_, err := s.Exec(
		"INSERT INTO agent_bot_binding (user_id, provider, status, bot_id, external_user_id, base_url, token_enc, cursor, last_error, created_at, updated_at, version) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, '', NULL, ?, ?, 1) "+
			"ON CONFLICT (user_id, provider) DO UPDATE SET status = ?, bot_id = EXCLUDED.bot_id, external_user_id = EXCLUDED.external_user_id, "+
			"base_url = EXCLUDED.base_url, token_enc = EXCLUDED.token_enc, cursor = '', last_error = NULL, "+
			"updated_at = EXCLUDED.updated_at, version = agent_bot_binding.version + 1",
		userID, provider, BotStatusActive, botID, externalUserID, baseURL, tokenEnc, now, now,
		BotStatusActive,
	)
	if err != nil {
		return nil, err
	}
	return FindBotBinding(s, userID, provider)
}

// DeleteBotBinding 解绑并级联删除渠道会话映射；历史会话保留。
func DeleteBotBinding(s *db.Session, userID int64, provider string) (bool, error) {
	res, err := s.Exec("DELETE FROM agent_bot_binding WHERE user_id = ? AND provider = ?", userID, provider)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// DeleteBotBindingByID 后台任务清理用（例如用户已删除）。
func DeleteBotBindingByID(s *db.Session, id int64) error {
	_, err := s.Exec("DELETE FROM agent_bot_binding WHERE id = ?", id)
	return err
}

// MarkBotBindingExpired 标记凭证失效并记录原因；重复执行幂等。
func MarkBotBindingExpired(s *db.Session, id int64, reason string) error {
	_, err := s.Exec(
		"UPDATE agent_bot_binding SET status = ?, last_error = ?, updated_at = ? WHERE id = ? AND status = ?",
		BotStatusExpired, reason, common.UTCNow(), id, BotStatusActive,
	)
	return err
}

// UpdateBotCursor 持久化消息长轮询游标（不递增 version）。
func UpdateBotCursor(s *db.Session, id int64, cursor string) error {
	_, err := s.Exec("UPDATE agent_bot_binding SET cursor = ? WHERE id = ?", cursor, id)
	return err
}

// TouchBotBinding 记录最近一次处理微信消息的时间（不递增 version）。
func TouchBotBinding(s *db.Session, id int64, at time.Time) error {
	_, err := s.Exec("UPDATE agent_bot_binding SET last_active_at = ? WHERE id = ?", at, id)
	return err
}

// FindBotChat 读取绑定 + 渠道会话对应的智能体会话映射；不存在时返回 nil。
func FindBotChat(s *db.Session, bindingID int64, chatKey string) (*model.AgentBotChat, error) {
	var row model.AgentBotChat
	found, err := s.Find(&row, "SELECT "+model.ColsAgentBotChat+" FROM agent_bot_chat WHERE binding_id = ? AND chat_key = ?", bindingID, chatKey)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

// UpsertBotChatConversation 写入 / 更新「绑定 + 渠道会话 → 智能体会话」映射。
func UpsertBotChatConversation(s *db.Session, bindingID int64, chatKey string, conversationID int64) error {
	now := common.UTCNow()
	_, err := s.Exec(
		"INSERT INTO agent_bot_chat (binding_id, chat_key, conversation_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?) "+
			"ON CONFLICT (binding_id, chat_key) DO UPDATE SET conversation_id = EXCLUDED.conversation_id, updated_at = EXCLUDED.updated_at",
		bindingID, chatKey, conversationID, now, now,
	)
	return err
}

// DeleteBotChats 删除一个绑定下所有渠道会话映射（换绑到不同微信号时使用）。
func DeleteBotChats(s *db.Session, bindingID int64) error {
	_, err := s.Exec("DELETE FROM agent_bot_chat WHERE binding_id = ?", bindingID)
	return err
}

// botCaller 把绑定用户转换成智能体调用者：权限按用户现有权限位，项目上下文用默认项目
// （与站内 WebSocket 连接缺省 project_id 的行为一致）。
func botCaller(s *db.Session, binding *model.AgentBotBinding) (Caller, error) {
	u, err := auth.GetUser(s, binding.UserID)
	if err != nil {
		return Caller{}, err
	}
	caller := Caller{
		UserID:        u.ID,
		Username:      u.Username,
		DisplayName:   u.DisplayName,
		Permissions:   domain.Permission(u.Permissions).Normalize(),
		ProjectSource: "wechat_bot",
	}
	if p, err := auth.DefaultProject(s); err == nil && p != nil {
		caller.ProjectID = p.ID
	}
	return caller, nil
}

// EnsureBotChatConversation 解析绑定 + 渠道会话对应的智能体会话：
// 已有会话可继续则复用；会话被删除 / 已归档 / 智能体不可用时透明新建一个。
func EnsureBotChatConversation(s *db.Session, binding *model.AgentBotBinding, chatKey string) (*model.AgentConversation, *model.AgentProfile, error) {
	if chat, err := FindBotChat(s, binding.ID, chatKey); err != nil {
		return nil, nil, err
	} else if chat != nil {
		conv, err := GetConversation(s, binding.UserID, chat.ConversationID)
		if err != nil && !isNotFoundError(err) {
			return nil, nil, err
		}
		if err == nil && conv.ArchivedAt == nil {
			if profile, err := ResolveConversationProfile(s, conv); err == nil && ProfileUsable(profile) {
				return conv, profile, nil
			}
		}
	}
	profile, err := DefaultProfile(s)
	if err != nil {
		return nil, nil, err
	}
	if !ProfileUsable(profile) {
		return nil, nil, agentUnavailable("暂无可用的智能体（已停用或未配置提示词）")
	}
	conv, err := CreateConversation(s, binding.UserID, profile)
	if err != nil {
		return nil, nil, err
	}
	if err := UpsertBotChatConversation(s, binding.ID, chatKey, conv.ID); err != nil {
		return nil, nil, err
	}
	return conv, profile, nil
}

// SwitchBotChatAgent 为绑定会话切换到指定智能体：新建会话并更新映射，历史会话保留。
func SwitchBotChatAgent(s *db.Session, binding *model.AgentBotBinding, chatKey string, profile *model.AgentProfile) (*model.AgentConversation, error) {
	conv, err := CreateConversation(s, binding.UserID, profile)
	if err != nil {
		return nil, err
	}
	if err := UpsertBotChatConversation(s, binding.ID, chatKey, conv.ID); err != nil {
		return nil, err
	}
	return conv, nil
}

// maskBotExternalUserID 脱敏渠道用户标识，界面展示用。
func maskBotExternalUserID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	runes := []rune(raw)
	if len(runes) <= 10 {
		return "***"
	}
	return string(runes[:6]) + "***" + string(runes[len(runes)-4:])
}

// MaskBotExternalUserID 脱敏渠道用户标识（接口展示用）。
func MaskBotExternalUserID(raw string) string { return maskBotExternalUserID(raw) }

func isNotFoundError(err error) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Code == "NOT_FOUND"
}
