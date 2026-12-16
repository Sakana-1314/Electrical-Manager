package system

import (
	"encoding/json"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/dictionary"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/handoff"
	svc "github.com/Sakana-1314/Electrical-Manager/server/internal/service/miniprogram"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/qrlogin"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// webBaseURL 网页端站点地址：登录响应带回给小程序，用于打开网页版入口。
func webBaseURL() string {
	return config.S.WebBaseURL
}

// wechatLogin 微信小程序登录：已绑定用户签发统一 access + refresh 令牌对；
// 未绑定用户只返回注册凭证（requires_profile=true），补充资料后签发同样的令牌对。
func wechatLogin(c *web.Ctx) error {
	p := c.Params()
	var data schema.WechatLoginRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	u, appID, openid, err := svc.LoginWithWechat(c.DB, data.Code, data.AppID)
	if err != nil {
		return err
	}
	if u == nil {
		token := security.CreateRegistrationToken(appID, openid)
		return c.OK(schema.WechatLoginResponse{
			RegistrationToken: &token,
			TokenType:         "Bearer",
			RequiresProfile:   true,
			WebBaseURL:        webBaseURL(),
		})
	}
	read, err := wechatSessionRead(c, &u.User, webBaseURL())
	if err != nil {
		return err
	}
	return c.OK(read)
}

// registerProfile 补充个人资料完成注册：签发与密码登录完全一致的 access + refresh 令牌对。
func registerProfile(c *web.Ctx) error {
	p := c.Params()
	var data schema.RegistrationRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	appID, openid := auth.Registration(c)
	u, err := svc.RegisterUser(c.DB, appID, openid, data.DisplayName, data.OrganizationID)
	if err != nil {
		return err
	}
	read, err := wechatSessionRead(c, &u.User, webBaseURL())
	if err != nil {
		return err
	}
	return c.OK(read)
}

// wechatSessionRead 组装统一会话响应：与密码登录相同的 access + refresh 令牌对 + UserRead。
func wechatSessionRead(c *web.Ctx, u *model.User, webURL string) (schema.WechatLoginResponse, error) {
	read, err := dictionary.UserRead(c.DB, u)
	if err != nil {
		return schema.WechatLoginResponse{}, err
	}
	access := security.CreateAccessToken(u.ID)
	refresh := security.CreateRefreshToken(u.ID, u.Version)
	return schema.WechatLoginResponse{
		AccessToken:     &access,
		RefreshToken:    &refresh,
		TokenType:       "Bearer",
		User:            &read,
		RequiresProfile: false,
		WebBaseURL:      webURL,
	}, nil
}

// confirmQrSession 已登录用户（通常是小程序端）确认网页扫码登录会话。
func confirmQrSession(c *web.Ctx) error {
	p := c.Params()
	raw := p.PathStr("session_id", "min=32,max=36")
	if err := p.Err(); err != nil {
		return err
	}
	if err := qrlogin.Confirm(c.Std(), raw, c.UserID); err != nil {
		return err
	}
	// 扫码登录同样是一次登录：刷新最近登录时间（与密码登录 / 小程序登录同一实现）。
	if u := auth.User(c); u != nil {
		if err := auth.MarkLastUsed(c.DB, u); err != nil {
			return err
		}
	}
	return c.OK(schema.QrLoginConfirmRead{Status: string(qrlogin.StatusConfirmed)})
}

// createHandoffCode 为当前用户签发一次性登录交接码（小程序 → 网页版）。
func createHandoffCode(c *web.Ctx) error {
	code, expires, err := handoff.Create(c.Std(), c.UserID)
	if err != nil {
		return err
	}
	return c.Created(schema.HandoffCodeRead{Code: code, ExpiresAt: jtype.NewUTC(expires)})
}

// exchangeHandoffCode 兑换一次性登录交接码，返回与密码登录相同的会话响应。
func exchangeHandoffCode(c *web.Ctx) error {
	p := c.Params()
	code := p.PathStr("code", "min=32,max=36")
	if err := p.Err(); err != nil {
		return err
	}
	userID, err := handoff.Exchange(c.Std(), code)
	if err != nil {
		return err
	}
	u, err := auth.GetUser(c.DB, userID)
	if err != nil {
		return err
	}
	if u == nil {
		return apperr.New("INVALID_HANDOFF_CODE", "登录交接码无效或已过期，请回到小程序重新进入").WithStatus(400)
	}
	read, err := dictionary.UserRead(c.DB, u)
	if err != nil {
		return err
	}
	return c.OK(schema.LoginResponse{
		AccessToken:  security.CreateAccessToken(u.ID),
		RefreshToken: security.CreateRefreshToken(u.ID, u.Version),
		TokenType:    "Bearer",
		User:         read,
	})
}

// setWechatUpstream 测试钩子：把微信接口改投到本地桩服务（{"base_url": ""} 恢复），同时清空缓存。
func setWechatUpstream(c *web.Ctx) error {
	var body struct {
		BaseURL string `json:"base_url"`
	}
	if raw, err := c.RawBody(); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			return err
		}
	}
	svc.SetTestWechatAPIBase(body.BaseURL)
	return c.OK(map[string]any{"ok": true})
}
