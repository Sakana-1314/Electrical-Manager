package agent

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/agent"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// registerBotRoutes 注册智能体 Bot 绑定接口（当前仅微信 ClawBot）；全部要求 ai:use。
// 路径按模块资源命名：/agent/wechat-bot（绑定单例）+ /agent/wechat-bot/qr-sessions（扫码会话）。
func registerBotRoutes(ai *web.Router) {
	wechat := ai.Group("/wechat-bot")
	wechat.GET("", getWeChatBotBinding)
	wechat.POST("/qr-sessions", createWeChatBotQRSession)
	wechat.GET("/qr-sessions/{session_id}", pollWeChatBotQRSession)
	wechat.POST("/qr-sessions/{session_id}/verify", verifyWeChatBotCode)
	wechat.DELETE("", deleteWeChatBotBinding)
}

func botCommandsRead() []schema.AgentBotCommandRead {
	commands := agent.WeChatBotCommands()
	out := make([]schema.AgentBotCommandRead, len(commands))
	for i, cmd := range commands {
		out[i] = schema.AgentBotCommandRead{Name: cmd.Name, Usage: cmd.Usage, Description: cmd.Description}
	}
	return out
}

func botBindingRead(binding *model.AgentBotBinding) schema.AgentBotBindingRead {
	out := schema.AgentBotBindingRead{
		Provider:      agent.BotProviderWeChatClaw,
		ProviderLabel: "微信 ClawBot",
		Commands:      botCommandsRead(),
		LLMConfigured: agent.LLMConfigured(),
	}
	if binding == nil {
		return out
	}
	out.Bound = true
	out.Status = binding.Status
	out.BotID = binding.BotID
	out.ExternalUserID = agent.MaskBotExternalUserID(binding.ExternalUserID)
	boundAt := schema.NewAwareTime(binding.CreatedAt)
	out.BoundAt = &boundAt
	if binding.LastActiveAt != nil {
		lastActive := schema.NewAwareTime(*binding.LastActiveAt)
		out.LastActiveAt = &lastActive
	}
	out.LastError = binding.LastError
	return out
}

func getWeChatBotBinding(c *web.Ctx) error {
	binding, err := agent.FindBotBinding(c.DB, c.UserID, agent.BotProviderWeChatClaw)
	if err != nil {
		return err
	}
	return c.OK(botBindingRead(binding))
}

func createWeChatBotQRSession(c *web.Ctx) error {
	session, sessionID, image, err := agent.CreateBotBindSession(c.Std(), c.UserID, agent.BotProviderWeChatClaw)
	if err != nil {
		return err
	}
	return c.Created(schema.AgentBotQrSessionRead{
		SessionID:   sessionID,
		QrcodeImage: image,
		ContentURL:  session.ContentURL,
		ExpiresAt:   schema.NewAwareTime(session.ExpiresAt),
	})
}

func pollWeChatBotQRSession(c *web.Ctx) error {
	p := c.Params()
	sessionID := p.PathStr("session_id", "min=32,max=36")
	if err := p.Err(); err != nil {
		return err
	}
	result, err := agent.PollBotBindSession(c.Std(), c.UserID, sessionID)
	if err != nil {
		return err
	}
	session := result.Session
	out := schema.AgentBotQrStatusRead{
		SessionID:      sessionID,
		Status:         session.Status,
		VerifyRequired: session.Status == "need_verifycode",
		ExpiresAt:      schema.NewAwareTime(session.ExpiresAt),
	}
	if result.QrcodeImage != "" {
		image, contentURL := result.QrcodeImage, result.ContentURL
		out.QrcodeImage = &image
		out.ContentURL = &contentURL
	}
	if result.Binding != nil {
		read := botBindingRead(result.Binding)
		out.Binding = &read
	}
	return c.OK(out)
}

func verifyWeChatBotCode(c *web.Ctx) error {
	p := c.Params()
	sessionID := p.PathStr("session_id", "min=32,max=36")
	var data schema.AgentBotVerifyCodeRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	if err := agent.SubmitBotVerifyCode(c.Std(), c.UserID, sessionID, data.Code); err != nil {
		return err
	}
	return c.NoContent()
}

func deleteWeChatBotBinding(c *web.Ctx) error {
	if _, err := agent.DeleteBotBindingForUser(c.Std(), c.UserID, agent.BotProviderWeChatClaw); err != nil {
		return err
	}
	return c.NoContent()
}
