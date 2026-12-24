package agent

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/project"
)

// BotCommand 是微信内支持的一条命令（供 /help 与网页端命令清单共用）。
type BotCommand struct {
	Name        string
	Usage       string
	Description string
}

var wechatBotCommands = []BotCommand{
	{Name: "help", Usage: "/help", Description: "查看可用命令"},
	{Name: "status", Usage: "/status", Description: "查看当前智能体与会话"},
	{Name: "clear", Usage: "/clear（或 /new）", Description: "结束当前会话，重新开始"},
	{Name: "agent", Usage: "/agent [序号|名称]", Description: "列出或切换智能体"},
}

// WeChatBotCommands 返回微信内命令清单（副本，避免调用方修改）。
func WeChatBotCommands() []BotCommand {
	out := make([]BotCommand, len(wechatBotCommands))
	copy(out, wechatBotCommands)
	return out
}

type parsedBotCommand struct {
	Name     string
	Argument string
}

// parseBotCommand 解析 /命令 [参数]；非命令返回 ok=false。
func parseBotCommand(text string) (parsedBotCommand, bool) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "/") {
		return parsedBotCommand{}, false
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return parsedBotCommand{}, false
	}
	name := strings.ToLower(strings.TrimPrefix(fields[0], "/"))
	if name == "" {
		return parsedBotCommand{}, false
	}
	argument := strings.TrimSpace(strings.TrimPrefix(trimmed, fields[0]))
	return parsedBotCommand{Name: name, Argument: argument}, true
}

// handleBotCommand 处理微信命令；第二个返回值表示是否是命令（是命令时 reply 为回复文本）。
func handleBotCommand(ctx context.Context, binding *model.AgentBotBinding, chatKey, text string) (string, bool) {
	cmd, ok := parseBotCommand(text)
	if !ok {
		return "", false
	}
	switch cmd.Name {
	case "help":
		return botHelpText(), true
	case "status":
		reply, err := botStatusText(ctx, binding, chatKey)
		if err != nil {
			return botCommandErrorText(err), true
		}
		return reply, true
	case "clear", "new":
		reply, err := botClearConversation(ctx, binding, chatKey)
		if err != nil {
			return botCommandErrorText(err), true
		}
		return reply, true
	case "agent":
		reply, err := botAgentCommand(ctx, binding, chatKey, cmd.Argument)
		if err != nil {
			return botCommandErrorText(err), true
		}
		return reply, true
	default:
		return "未知命令：/" + cmd.Name + "\n发送 /help 查看可用命令。", true
	}
}

func botHelpText() string {
	var b strings.Builder
	b.WriteString("可用命令：\n")
	for _, cmd := range wechatBotCommands {
		b.WriteString("- " + cmd.Usage + "：" + cmd.Description + "\n")
	}
	b.WriteString("直接发送文字即可与智能体对话。")
	return b.String()
}

func botStatusText(ctx context.Context, binding *model.AgentBotBinding, chatKey string) (string, error) {
	s := db.NewSession(ctx)
	defer s.Close()
	caller, err := botCaller(s, binding)
	if err != nil {
		return "", err
	}
	if !caller.HasPermission(domain.PermAIUse) {
		return "", apperr.New("PERMISSION_DENIED", "当前账号没有使用 AI 能力的权限").WithStatus(403)
	}
	conv, profile, err := EnsureBotChatConversation(s, binding, chatKey)
	if err != nil {
		return "", err
	}
	messages, err := ListMessages(s, conv.ID)
	if err != nil {
		return "", err
	}
	projectName := "（未指定）"
	if caller.ProjectID > 0 {
		if p, err := project.Get(s, caller.ProjectID); err == nil && p != nil {
			projectName = p.Name
		}
	}
	if err := s.Commit(); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("智能体：" + profile.Name + "\n")
	title := strings.TrimSpace(conv.Title)
	if title == "" {
		title = "新对话"
	}
	b.WriteString(fmt.Sprintf("当前会话：%s（%d 条消息）\n", title, len(messages)))
	b.WriteString("申购项目：" + projectName + "\n")
	b.WriteString("绑定微信：" + displayBotExternalUserID(binding) + "\n")
	b.WriteString("发送 /help 查看可用命令。")
	return b.String(), nil
}

func botClearConversation(ctx context.Context, binding *model.AgentBotBinding, chatKey string) (string, error) {
	s := db.NewSession(ctx)
	defer s.Close()
	caller, err := botCaller(s, binding)
	if err != nil {
		return "", err
	}
	if !caller.HasPermission(domain.PermAIUse) {
		return "", apperr.New("PERMISSION_DENIED", "当前账号没有使用 AI 能力的权限").WithStatus(403)
	}
	existingChat, err := FindBotChat(s, binding.ID, chatKey)
	if err != nil {
		return "", err
	}
	conv, profile, err := EnsureBotChatConversation(s, binding, chatKey)
	if err != nil {
		return "", err
	}
	if existingChat != nil {
		if _, err := SetConversationArchived(s, binding.UserID, conv.ID, true); err != nil {
			return "", err
		}
	}
	if _, err := SwitchBotChatAgent(s, binding, chatKey, profile); err != nil {
		return "", err
	}
	if err := s.Commit(); err != nil {
		return "", err
	}
	return "已归档上一段对话，新的对话开始（智能体：" + profile.Name + "）。\n发送 /help 查看可用命令。", nil
}

func botAgentCommand(ctx context.Context, binding *model.AgentBotBinding, chatKey, argument string) (string, error) {
	s := db.NewSession(ctx)
	defer s.Close()
	caller, err := botCaller(s, binding)
	if err != nil {
		return "", err
	}
	if !caller.HasPermission(domain.PermAIUse) {
		return "", apperr.New("PERMISSION_DENIED", "当前账号没有使用 AI 能力的权限").WithStatus(403)
	}
	profiles, err := ListProfiles(s)
	if err != nil {
		return "", err
	}
	usable := make([]model.AgentProfile, 0, len(profiles))
	for i := range profiles {
		if ProfileUsable(&profiles[i]) {
			usable = append(usable, profiles[i])
		}
	}
	if len(usable) == 0 {
		return "", agentUnavailable("暂无可用的智能体（已停用或未配置提示词）")
	}
	_, current, err := EnsureBotChatConversation(s, binding, chatKey)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(argument) == "" {
		if err := s.Commit(); err != nil {
			return "", err
		}
		return botAgentListText(usable, current), nil
	}
	target, ok := matchBotAgent(usable, argument)
	if !ok {
		if err := s.Commit(); err != nil {
			return "", err
		}
		return "没有找到可用的智能体「" + argument + "」。\n\n" + botAgentListText(usable, current), nil
	}
	if current != nil && target.ID == current.ID {
		if err := s.Commit(); err != nil {
			return "", err
		}
		return "已经是当前智能体「" + target.Name + "」。", nil
	}
	if _, err := SwitchBotChatAgent(s, binding, chatKey, &target); err != nil {
		return "", err
	}
	if err := s.Commit(); err != nil {
		return "", err
	}
	return "已切换到「" + target.Name + "」，新的对话开始。\n发送 /help 查看可用命令。", nil
}

func botAgentListText(profiles []model.AgentProfile, current *model.AgentProfile) string {
	var b strings.Builder
	b.WriteString("可用智能体：\n")
	for i := range profiles {
		mark := ""
		if current != nil && profiles[i].ID == current.ID {
			mark = "（当前）"
		}
		b.WriteString(fmt.Sprintf("%d. %s%s\n", i+1, profiles[i].Name, mark))
	}
	b.WriteString("用 /agent 序号 或 /agent 名称 切换。")
	return b.String()
}

// matchBotAgent 按 1 起的序号或精确名称匹配智能体。
func matchBotAgent(profiles []model.AgentProfile, argument string) (model.AgentProfile, bool) {
	argument = strings.TrimSpace(argument)
	if n, err := strconv.Atoi(argument); err == nil {
		if n >= 1 && n <= len(profiles) {
			return profiles[n-1], true
		}
		return model.AgentProfile{}, false
	}
	for _, profile := range profiles {
		if profile.Name == argument {
			return profile, true
		}
	}
	return model.AgentProfile{}, false
}

func botCommandErrorText(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		switch ae.Code {
		case "PERMISSION_DENIED":
			return "当前账号没有使用智能体的权限，请联系管理员。"
		case "AGENT_NOT_CONFIGURED":
			return "智能体模型接口未配置，请联系管理员。"
		case "AGENT_UNAVAILABLE":
			return "暂无可用的智能体，请联系管理员在管理端配置。"
		case "RESOURCE_BUSY":
			return "当前会话正在生成回复，请稍后再试。"
		case "REQUEST_IN_PROGRESS":
			return "这条消息正在处理中，请稍候。"
		case "CACHE_UNAVAILABLE":
			return "服务暂时不可用，请稍后重试。"
		}
	}
	return "操作失败，请稍后重试。"
}

func displayBotExternalUserID(binding *model.AgentBotBinding) string {
	if binding == nil || strings.TrimSpace(binding.ExternalUserID) == "" {
		return "（未知）"
	}
	return maskBotExternalUserID(binding.ExternalUserID)
}

// splitBotReply 把模型回复切成微信适合的单条消息（≤1200 字，优先按换行切；最多 6 条）。
func splitBotReply(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	const chunkRunes = 1200
	const maxChunks = 6
	var chunks []string
	remaining := []rune(text)
	for len(remaining) > 0 && len(chunks) < maxChunks {
		if len(remaining) <= chunkRunes {
			chunks = append(chunks, string(remaining))
			remaining = nil
			break
		}
		cut := chunkRunes
		window := string(remaining[:chunkRunes])
		if idx := strings.LastIndex(window, "\n"); idx > chunkRunes/2 {
			cut = utf8.RuneCountInString(window[:idx])
		}
		chunks = append(chunks, string(remaining[:cut]))
		remaining = remaining[cut:]
	}
	if len(remaining) > 0 {
		chunks[len(chunks)-1] += "\n……（回复过长已截断）"
	}
	return chunks
}
