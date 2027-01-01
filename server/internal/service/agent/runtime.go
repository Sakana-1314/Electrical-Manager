package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/project"
)

const (
	maxToolRounds         = 6
	maxHistoryMessages    = 24
	maxHistoryMessageRune = 8000
)

var errAgentNotConfigured = apperr.New("AGENT_NOT_CONFIGURED", "智能体模型接口尚未配置，请联系管理员设置 APP_AGENT_LLM_* 环境变量").WithStatus(503)

// PreparedTurn 是一轮已校验、已写入用户消息的对话上下文。
type PreparedTurn struct {
	Conversation *model.AgentConversation
	Agent        *AgentProfile
	Caller       Caller
	Replay       *model.AgentMessage
	turnID       string
	messages     []llmMessage
	tools        []*Tool
}

// PrepareTurn 校验会话归属 / 智能体可用性 / 模型配置，按 turn_id 幂等写入用户消息，并准备模型上下文。
func PrepareTurn(ctx context.Context, caller Caller, conversationID int64, turnID, content string) (*PreparedTurn, error) {
	if !caller.HasPermission(domain.PermAIUse) {
		return nil, apperr.New("PERMISSION_DENIED", "没有使用 AI 能力的权限").WithStatus(403)
	}
	if !llmConfigured() {
		return nil, errAgentNotConfigured
	}
	s := db.NewSession(ctx)
	defer s.Close()
	conv, err := GetConversation(s, caller.UserID, conversationID)
	if err != nil {
		return nil, err
	}
	profile, err := ResolveConversationProfile(s, conv)
	if err != nil {
		return nil, err
	}
	var tools []*Tool
	if profile.ToolsEnabled {
		visible, err := VisibleToolsForProfile(s, caller, profile)
		if err != nil {
			return nil, err
		}
		tools = visible
		if len(tools) == 0 {
			return nil, apperr.New("PERMISSION_DENIED", "当前账号没有可用的智能体工具（无权限或工具已被停用）").WithStatus(403)
		}
	}

	bindProfile := func() error {
		if conv.AgentProfileID != nil {
			return nil
		}
		if err := SetConversationProfile(s, conv.ID, profile.ID); err != nil {
			return err
		}
		id := profile.ID
		conv.AgentProfileID = &id
		return nil
	}

	if _, assistant, err := FindTurn(s, conv.ID, turnID); err != nil {
		return nil, err
	} else if assistant != nil {
		// 幂等重放：同一 turn 已完成 / 已失败，直接返回已保存的助手消息。
		if err := bindProfile(); err != nil {
			return nil, err
		}
		if err := s.Commit(); err != nil {
			return nil, err
		}
		return &PreparedTurn{Conversation: conv, Agent: profile, Caller: caller, Replay: assistant, turnID: turnID}, nil
	}
	if conv.ArchivedAt != nil {
		return nil, apperr.New("CONVERSATION_ARCHIVED", "该会话已归档，请先取消归档后再继续对话").WithStatus(409)
	}
	userMsg, existing, err := AddUserMessage(s, caller.UserID, conv.ID, turnID, content)
	if err != nil {
		return nil, err
	}
	if existing {
		_, assistant, err := FindTurn(s, conv.ID, turnID)
		if err != nil {
			return nil, err
		}
		if assistant != nil {
			if err := bindProfile(); err != nil {
				return nil, err
			}
			if err := s.Commit(); err != nil {
				return nil, err
			}
			return &PreparedTurn{Conversation: conv, Agent: profile, Caller: caller, Replay: assistant, turnID: turnID}, nil
		}
		return nil, apperr.New("REQUEST_IN_PROGRESS", "该消息仍在处理中，请稍候").WithStatus(409)
	}
	if err := bindProfile(); err != nil {
		return nil, err
	}
	rows, err := ListMessages(s, conv.ID)
	if err != nil {
		return nil, err
	}
	projectName := ""
	if caller.ProjectID > 0 {
		if p, err := project.Get(s, caller.ProjectID); err == nil && p != nil {
			projectName = p.Name
		}
	}
	if err := s.Commit(); err != nil {
		return nil, err
	}
	now := time.Now().In(common.Shanghai).Format("2006-01-02 15:04")
	system := buildSystemPrompt(profile, caller, projectName, tools, now)
	messages := buildLLMMessages(system, rows)
	if len(messages) == 0 || messages[len(messages)-1].Role != "user" {
		// 理论上新消息已在上面的 rows 里；兜底补上当前用户输入。
		messages = append(messages, llmMessage{Role: "user", Content: userMsg.Content})
	}
	return &PreparedTurn{Conversation: conv, Agent: profile, Caller: caller, turnID: turnID, messages: messages, tools: tools}, nil
}

func buildSystemPrompt(profile *AgentProfile, caller Caller, projectName string, tools []*Tool, now string) string {
	var b strings.Builder
	b.WriteString(profile.SystemPrompt)
	b.WriteString("\n\n当前上下文：\n")
	b.WriteString("- 当前时间：" + now + "（北京时间）\n")
	display := caller.DisplayName
	if display == "" {
		display = caller.Username
	}
	b.WriteString(fmt.Sprintf("- 当前用户：%s（%s）\n", display, caller.Username))
	if caller.ProjectID > 0 {
		b.WriteString(fmt.Sprintf("- 当前申购项目：%s；申购类工具都在该项目下读写。\n", projectName))
	}
	if len(tools) == 0 {
		b.WriteString("- 当前智能体未启用业务工具：不要尝试调用工具，直接回答用户；涉及系统业务数据时如实说明无法查询。")
		return b.String()
	}
	b.WriteString("- 可用工具：")
	names := make([]string, 0, len(tools))
	for _, t := range tools {
		names = append(names, t.Name+"（"+t.Title+"）")
	}
	b.WriteString(strings.Join(names, "、"))
	return b.String()
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "…"
}

func buildLLMMessages(system string, rows []model.AgentMessage) []llmMessage {
	out := []llmMessage{{Role: "system", Content: system}}
	start := 0
	if len(rows) > maxHistoryMessages {
		start = len(rows) - maxHistoryMessages
	}
	for _, row := range rows[start:] {
		switch row.Role {
		case RoleUser:
			out = append(out, llmMessage{Role: "user", Content: truncateRunes(row.Content, maxHistoryMessageRune)})
		case RoleAssistant:
			if row.Status != MessageComplete || strings.TrimSpace(row.Content) == "" {
				continue
			}
			out = append(out, llmMessage{Role: "assistant", Content: truncateRunes(row.Content, maxHistoryMessageRune)})
		}
	}
	// 历史窗口可能从助手消息开始，去掉开头的非用户消息。
	for len(out) > 1 && out[1].Role != "user" {
		out = append(out[:1], out[2:]...)
	}
	return out
}

func decodeTrace(raw any) []MessageTraceEntry {
	data, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var out []MessageTraceEntry
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

// RunTurn 执行一轮对话并通过 emit 推送 SSE 事件；emit 的 event 为 delta / tool / done / error。
func RunTurn(ctx context.Context, turn *PreparedTurn, emit func(event string, data any) error) error {
	if turn.Replay != nil {
		return replayTurn(turn.Replay, emit)
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var emitErr error
	safeEmit := func(event string, data any) bool {
		if emitErr != nil {
			return false
		}
		if err := emit(event, data); err != nil {
			emitErr = err
			cancel()
			return false
		}
		return true
	}

	messages := append([]llmMessage{}, turn.messages...)
	trace := []MessageTraceEntry{}
	var content strings.Builder
	var runErr error

	for round := 0; round <= maxToolRounds; round++ {
		result, err := streamLLM(runCtx, messages, turn.tools, func(delta string) {
			if emitErr != nil {
				return
			}
			content.WriteString(delta)
			safeEmit("delta", map[string]any{"text": delta})
		})
		if err != nil {
			runErr = err
			break
		}
		if len(result.ToolCalls) == 0 {
			runErr = nil
			break
		}
		if round == maxToolRounds {
			runErr = &ToolError{Code: "AGENT_TOOL_ROUNDS_EXCEEDED", Message: "工具调用轮次过多，已停止本次对话"}
			break
		}
		assistantCall := llmMessage{Role: "assistant", ToolCalls: result.ToolCalls}
		if result.Content != "" {
			assistantCall.Content = result.Content
		}
		messages = append(messages, assistantCall)
		for _, call := range result.ToolCalls {
			tool := findTool(turn.tools, call.Function.Name)
			title := call.Function.Name
			if tool != nil {
				title = tool.Title
			}
			entry := MessageTraceEntry{ID: call.ID, Name: call.Function.Name, Title: title, Status: "running"}
			if !safeEmit("tool", entry) {
				runErr = emitErr
				break
			}
			start := time.Now()
			var resultJSON string
			var execErr error
			if tool == nil {
				execErr = &ToolError{Code: "TOOL_NOT_FOUND", Message: "工具不存在或当前不可用：" + call.Function.Name}
			} else {
				res, err := ExecuteTool(runCtx, turn.Caller, call.Function.Name, json.RawMessage(call.Function.Arguments))
				if err != nil {
					execErr = err
				} else if b, err := json.Marshal(res); err != nil {
					execErr = err
				} else {
					resultJSON = string(b)
				}
			}
			entry.DurationMS = time.Since(start).Milliseconds()
			if execErr != nil {
				payload := ToolErrorPayload(execErr)
				code, _ := payload["code"].(string)
				slog.Warn("agent tool execution failed", "tool", call.Function.Name, "code", code, "error", execErr)
				entry.Status = "error"
				trace = append(trace, entry)
				safeEmit("tool", entry)
				resultBytes, _ := json.Marshal(map[string]any{"error": payload})
				resultJSON = string(resultBytes)
			} else {
				entry.Status = "done"
				trace = append(trace, entry)
				safeEmit("tool", entry)
			}
			messages = append(messages, llmMessage{
				Role: "tool", ToolCallID: call.ID, Name: call.Function.Name, Content: resultJSON,
			})
		}
		if runErr != nil || emitErr != nil {
			break
		}
	}

	if emitErr != nil {
		runErr = emitErr
	}
	if runErr != nil {
		status := MessageFailed
		if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) || runCtx.Err() != nil {
			status = MessageInterrupted
		}
		message := "生成失败，请稍后重试"
		errCode := "AGENT_UPSTREAM_ERROR"
		var te *ToolError
		var le *LLMError
		switch {
		case errors.As(runErr, &te):
			message, errCode = te.Message, te.Code
		case errors.As(runErr, &le):
			message = le.Message
		case errors.Is(runErr, context.Canceled), errors.Is(runErr, context.DeadlineExceeded):
			message = "已停止生成"
			errCode = "AGENT_INTERRUPTED"
		}
		assistant, persistErr := persistAssistant(ctx, turn, content.String(), status, message, trace)
		if emitErr != nil {
			// 传输已断开，无法再推送事件；中断状态仍已落库。
			return runErr
		}
		if persistErr != nil && assistant == nil {
			_ = safeEmit("error", map[string]any{"code": "AGENT_EXECUTION_FAILED", "message": "保存对话失败"})
			_ = safeEmit("done", donePayload(turn.Conversation.ID, 0, status))
			return persistErr
		}
		// 连接仍可写时（例如主动停止但连接保持）推送最终失败 / 中断事件与 done，便于客户端确认持久化状态。
		_ = safeEmit("error", map[string]any{"code": errCode, "message": message})
		_ = safeEmit("done", donePayload(turn.Conversation.ID, messageID(assistant), status))
		return runErr
	}

	assistant, err := persistAssistant(ctx, turn, content.String(), MessageComplete, "", trace)
	if err != nil {
		_ = safeEmit("error", map[string]any{"code": "AGENT_EXECUTION_FAILED", "message": "保存对话失败"})
		_ = safeEmit("done", donePayload(turn.Conversation.ID, 0, MessageFailed))
		return err
	}
	_ = safeEmit("done", donePayload(turn.Conversation.ID, messageID(assistant), MessageComplete))
	return nil
}

func messageID(m *model.AgentMessage) int64 {
	if m == nil {
		return 0
	}
	return m.ID
}

func donePayload(conversationID, messageID int64, status string) map[string]any {
	return map[string]any{"conversation_id": conversationID, "message_id": messageID, "status": status}
}

func findTool(tools []*Tool, name string) *Tool {
	for _, t := range tools {
		if t.Name == name {
			return t
		}
	}
	return nil
}

// persistAssistant 用独立短事务保存助手消息（即使请求被取消也能落库中断状态）。
func persistAssistant(parent context.Context, turn *PreparedTurn, content, status, errMsg string, trace []MessageTraceEntry) (*model.AgentMessage, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer cancel()
	s := db.NewSession(ctx)
	defer s.Close()
	msg, err := AddAssistantMessage(s, turn.Caller.UserID, turn.Conversation.ID, turnUserTurnID(turn), content, status, errMsg, trace)
	if err != nil {
		return nil, err
	}
	if err := s.Commit(); err != nil {
		return nil, err
	}
	return msg, nil
}

// turnUserTurnID 从对话上下文的最后一条用户消息获取 turn_id 不够可靠（重放时可能不是当前 turn），
// 因此 PreparedTurn 额外保存，这里通过消息列表回查缺失；实际由 prepare 写入时记录。
func turnUserTurnID(turn *PreparedTurn) string {
	return turn.turnID
}

func replayTurn(msg *model.AgentMessage, emit func(event string, data any) error) error {
	entries := decodeTrace(msg.ToolTrace)
	for _, entry := range entries {
		if err := emit("tool", entry); err != nil {
			return err
		}
	}
	if msg.Content != "" {
		if err := emit("delta", map[string]any{"text": msg.Content}); err != nil {
			return err
		}
	}
	if msg.Status != MessageComplete {
		message := ""
		if msg.ErrorMessage != nil {
			message = *msg.ErrorMessage
		}
		if message == "" {
			message = "上次生成未完成"
		}
		errCode := "AGENT_UPSTREAM_ERROR"
		if msg.Status == MessageInterrupted {
			errCode = "AGENT_INTERRUPTED"
		}
		_ = emit("error", map[string]any{"code": errCode, "message": message})
	}
	return emit("done", donePayload(msg.ConversationID, msg.ID, msg.Status))
}
