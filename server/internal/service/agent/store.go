package agent

import (
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

const (
	RoleUser      = "user"
	RoleAssistant = "assistant"

	MessageComplete    = "COMPLETE"
	MessageFailed      = "FAILED"
	MessageInterrupted = "INTERRUPTED"
)

// MessageTraceEntry 是一条工具调用轨迹（用于界面展示，不参与后续模型上下文）。
type MessageTraceEntry struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Status     string `json:"status"` // running / done / error
	DurationMS int64  `json:"duration_ms,omitempty"`
	Error      string `json:"error,omitempty"`
}

// CreateConversation 新建会话并绑定使用的智能体；agent_id 写入历史占位值，实际关联在 agent_profile_id。
func CreateConversation(s *db.Session, userID int64, profile *model.AgentProfile) (*model.AgentConversation, error) {
	now := common.UTCNow()
	profileID := profile.ID
	row := &model.AgentConversation{
		UserID: userID, AgentID: AgentLegacyID, AgentProfileID: &profileID, Title: "",
		CreatedAt: now, UpdatedAt: now,
	}
	id, err := s.Insert("INSERT INTO agent_conversation (user_id, agent_id, agent_profile_id, title, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
		row.UserID, row.AgentID, row.AgentProfileID, row.Title, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		return nil, err
	}
	row.ID = id
	return row, nil
}

// SetConversationProfile 为历史会话（agent_profile_id 为空）绑定智能体。
func SetConversationProfile(s *db.Session, conversationID, profileID int64) error {
	_, err := s.Exec("UPDATE agent_conversation SET agent_profile_id = ? WHERE id = ? AND agent_profile_id IS NULL", profileID, conversationID)
	return err
}

// GetConversation 读取当前用户自己的会话；不存在或不属于该用户都按 NOT_FOUND。
func GetConversation(s *db.Session, userID, conversationID int64) (*model.AgentConversation, error) {
	var row model.AgentConversation
	found, err := s.Find(&row, "SELECT "+model.ColsAgentConversation+" FROM agent_conversation WHERE id = ? AND user_id = ?", conversationID, userID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.NotFound("会话")
	}
	return &row, nil
}

// ListConversations 分页列出当前用户指定归档状态的会话（未归档按最近更新，归档按归档时间倒序）。
func ListConversations(s *db.Session, userID int64, archived bool, page, pageSize int64) ([]model.AgentConversation, int64, error) {
	where := "user_id = ? AND archived_at IS NULL"
	orderBy := "updated_at DESC, id DESC"
	if archived {
		where = "user_id = ? AND archived_at IS NOT NULL"
		orderBy = "archived_at DESC, id DESC"
	}
	var total int64
	if err := s.Get(&total, "SELECT COUNT(*) FROM agent_conversation WHERE "+where, userID); err != nil {
		return nil, 0, err
	}
	var rows []model.AgentConversation
	if err := s.Select(&rows, "SELECT "+model.ColsAgentConversation+" FROM agent_conversation WHERE "+where+" ORDER BY "+orderBy+" LIMIT ? OFFSET ?", userID, pageSize, common.Offset(page, pageSize)); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// SetConversationArchived 归档或取消归档当前用户自己的会话。
// 归档只记录 archived_at，不改 updated_at；取消归档清空 archived_at 并把 updated_at 刷新为当前时间，
// 从而重新计算 3 天自动归档倒计时。重复执行保持幂等。
func SetConversationArchived(s *db.Session, userID, conversationID int64, archived bool) (*model.AgentConversation, error) {
	var row model.AgentConversation
	found, err := s.Find(&row, "SELECT "+model.ColsAgentConversation+" FROM agent_conversation WHERE id = ? AND user_id = ? FOR UPDATE", conversationID, userID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.NotFound("会话")
	}
	now := common.UTCNow()
	if archived {
		if row.ArchivedAt != nil {
			return &row, nil
		}
		if _, err := s.Exec("UPDATE agent_conversation SET archived_at = ? WHERE id = ? AND archived_at IS NULL", now, conversationID); err != nil {
			return nil, err
		}
		row.ArchivedAt = &now
		return &row, nil
	}
	if row.ArchivedAt == nil {
		return &row, nil
	}
	if _, err := s.Exec("UPDATE agent_conversation SET archived_at = NULL, updated_at = ? WHERE id = ?", now, conversationID); err != nil {
		return nil, err
	}
	row.ArchivedAt = nil
	row.UpdatedAt = now
	return &row, nil
}

// DeleteConversation 删除当前用户自己的会话（消息级联删除）。
func DeleteConversation(s *db.Session, userID, conversationID int64) error {
	if _, err := GetConversation(s, userID, conversationID); err != nil {
		return err
	}
	_, err := s.Exec("DELETE FROM agent_conversation WHERE id = ? AND user_id = ?", conversationID, userID)
	return err
}

// ListMessages 按顺序列出一个会话的全部消息。
func ListMessages(s *db.Session, conversationID int64) ([]model.AgentMessage, error) {
	var rows []model.AgentMessage
	err := s.Select(&rows, "SELECT "+model.ColsAgentMessage+" FROM agent_message WHERE conversation_id = ? ORDER BY seq ASC, id ASC", conversationID)
	return rows, err
}

// FindTurn 查找一轮对话（用户消息 + 助手消息）；不存在时返回 nil。
func FindTurn(s *db.Session, conversationID int64, turnID string) (*model.AgentMessage, *model.AgentMessage, error) {
	var rows []model.AgentMessage
	if err := s.Select(&rows, "SELECT "+model.ColsAgentMessage+" FROM agent_message WHERE conversation_id = ? AND turn_id = ? ORDER BY seq ASC", conversationID, turnID); err != nil {
		return nil, nil, err
	}
	var userMsg, assistantMsg *model.AgentMessage
	for i := range rows {
		switch rows[i].Role {
		case RoleUser:
			userMsg = &rows[i]
		case RoleAssistant:
			assistantMsg = &rows[i]
		}
	}
	return userMsg, assistantMsg, nil
}

func lockConversation(s *db.Session, userID, conversationID int64) error {
	var id int64
	found, err := s.Find(&id, "SELECT id FROM agent_conversation WHERE id = ? AND user_id = ? FOR UPDATE", conversationID, userID)
	if err != nil {
		return err
	}
	if !found {
		return apperr.NotFound("会话")
	}
	return nil
}

func nextSeq(s *db.Session, conversationID int64) (int64, error) {
	var seq int64
	if err := s.Get(&seq, "SELECT COALESCE(MAX(seq), 0) + 1 FROM agent_message WHERE conversation_id = ?", conversationID); err != nil {
		return 0, err
	}
	return seq, nil
}

func conversationTitle(content string) string {
	title := strings.Join(strings.Fields(content), " ")
	if title == "" {
		return "新对话"
	}
	runes := []rune(title)
	if len(runes) > 30 {
		title = string(runes[:30]) + "…"
	}
	return title
}

// AddUserMessage 幂等写入一轮对话的用户消息；已存在相同 turn_id 时返回旧记录（existing=true）。
func AddUserMessage(s *db.Session, userID, conversationID int64, turnID, content string) (*model.AgentMessage, bool, error) {
	if err := lockConversation(s, userID, conversationID); err != nil {
		return nil, false, err
	}
	var existing model.AgentMessage
	found, err := s.Find(&existing, "SELECT "+model.ColsAgentMessage+" FROM agent_message WHERE conversation_id = ? AND turn_id = ? AND role = ?",
		conversationID, turnID, RoleUser)
	if err != nil {
		return nil, false, err
	}
	if found {
		return &existing, true, nil
	}
	seq, err := nextSeq(s, conversationID)
	if err != nil {
		return nil, false, err
	}
	now := common.UTCNow()
	row := &model.AgentMessage{
		ConversationID: conversationID, TurnID: turnID, Seq: seq, Role: RoleUser,
		Content: content, Status: MessageComplete, ToolTrace: jtype.JSON("[]"), CreatedAt: now,
	}
	id, err := s.Insert("INSERT INTO agent_message (conversation_id, turn_id, seq, role, content, status, error_message, tool_trace, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		row.ConversationID, row.TurnID, row.Seq, row.Role, row.Content, row.Status, row.ErrorMessage, row.ToolTrace, row.CreatedAt)
	if err != nil {
		return nil, false, err
	}
	row.ID = id
	if _, err := s.Exec("UPDATE agent_conversation SET title = CASE WHEN title = '' THEN ? ELSE title END, updated_at = ? WHERE id = ?",
		conversationTitle(content), now, conversationID); err != nil {
		return nil, false, err
	}
	return row, false, nil
}

// AddAssistantMessage 写入助手消息（同一 turn_id 已存在时直接返回旧记录）。
func AddAssistantMessage(s *db.Session, userID, conversationID int64, turnID, content, status, errorMessage string, trace []MessageTraceEntry) (*model.AgentMessage, error) {
	if err := lockConversation(s, userID, conversationID); err != nil {
		return nil, err
	}
	var existing model.AgentMessage
	found, err := s.Find(&existing, "SELECT "+model.ColsAgentMessage+" FROM agent_message WHERE conversation_id = ? AND turn_id = ? AND role = ?",
		conversationID, turnID, RoleAssistant)
	if err != nil {
		return nil, err
	}
	if found {
		return &existing, nil
	}
	seq, err := nextSeq(s, conversationID)
	if err != nil {
		return nil, err
	}
	if trace == nil {
		trace = []MessageTraceEntry{}
	}
	traceJSON, err := jtype.ToJSON(trace)
	if err != nil {
		return nil, err
	}
	var errPtr *string
	if strings.TrimSpace(errorMessage) != "" {
		v := errorMessage
		errPtr = &v
	}
	now := common.UTCNow()
	row := &model.AgentMessage{
		ConversationID: conversationID, TurnID: turnID, Seq: seq, Role: RoleAssistant,
		Content: content, Status: status, ErrorMessage: errPtr, ToolTrace: traceJSON, CreatedAt: now,
	}
	id, err := s.Insert("INSERT INTO agent_message (conversation_id, turn_id, seq, role, content, status, error_message, tool_trace, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		row.ConversationID, row.TurnID, row.Seq, row.Role, row.Content, row.Status, row.ErrorMessage, row.ToolTrace, row.CreatedAt)
	if err != nil {
		return nil, err
	}
	row.ID = id
	if _, err := s.Exec("UPDATE agent_conversation SET updated_at = ? WHERE id = ?", now, conversationID); err != nil {
		return nil, err
	}
	return row, nil
}
