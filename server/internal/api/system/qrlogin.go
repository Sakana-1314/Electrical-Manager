package system

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/appsettings"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/dictionary"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/miniprogram"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/qrlogin"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// createQrSession 创建扫码登录会话（匿名）：返回 session id 与过期时间，二维码图片另行拉取。
func createQrSession(c *web.Ctx) error {
	id, expires, err := qrlogin.Create(c.Std())
	if err != nil {
		return err
	}
	return c.Created(schema.QrLoginSessionRead{SessionID: id, ExpiresAt: jtype.NewUTC(expires)})
}

// qrLoginResult 在会话确认后签发管理端令牌并读取用户资料（一次性登录结果）。
func qrLoginResult(ctx context.Context, userID int64) (*schema.QrLoginResultRead, error) {
	s := db.NewSession(ctx)
	defer s.Close()
	u, err := auth.GetUser(s, userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, nil
	}
	access := security.CreateAccessToken(u.ID)
	refresh := security.CreateRefreshToken(u.ID, u.Version)
	read, err := dictionary.UserRead(s, u)
	if err != nil {
		return nil, err
	}
	if err := s.Commit(); err != nil {
		return nil, err
	}
	return &schema.QrLoginResultRead{
		Status:       string(qrlogin.StatusConfirmed),
		AccessToken:  &access,
		RefreshToken: &refresh,
		TokenType:    "Bearer",
		User:         &read,
	}, nil
}

// writeQrSSEHeaders 设置 SSE 响应头：no-transform 与 X-Accel-Buffering 防止 CDN / 反向代理
// 缓冲或改写事件流，心跳注释才能按时穿透到浏览器。
func writeQrSSEHeaders(w gin.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
}

// writeQrSSE 写出一个 SSE 事件并立即 flush。
func writeQrSSE(w gin.ResponseWriter, event string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
		return err
	}
	w.Flush()
	return nil
}

// writeQrSSEComment 写出 SSE 注释行（心跳）并立即 flush；客户端解析时忽略注释。
func writeQrSSEComment(w gin.ResponseWriter, text string) error {
	if _, err := io.WriteString(w, ": "+text+"\n\n"); err != nil {
		return err
	}
	w.Flush()
	return nil
}

// qrSessionEvents 网页扫码登录 SSE 长连接（匿名）：
//   - 等待期间每 qrlogin.HeartbeatInterval 发一次注释心跳，防止 CDN / 代理因空闲超时中断；
//   - confirmed 事件携带一次性登录凭据并关闭会话；expired 事件表示二维码已过期或已被消费。
func qrSessionEvents(c *web.Ctx, w gin.ResponseWriter) error {
	p := c.Params()
	raw := p.PathStr("session_id", "min=32,max=36")
	if err := p.Err(); err != nil {
		return err
	}
	ctx := c.Std()
	started := false
	start := func() error {
		if started {
			return nil
		}
		writeQrSSEHeaders(w)
		w.WriteHeader(http.StatusOK)
		started = true
		if err := writeQrSSEComment(w, "connected"); err != nil {
			return err
		}
		return nil
	}
	session, status, err := qrlogin.Wait(ctx, raw, qrlogin.HeartbeatInterval, start, func() error {
		return writeQrSSEComment(w, "heartbeat")
	})
	if err != nil {
		if started {
			// 响应头已写出，无法再改返回 JSON 错误：直接结束连接，由客户端自动重连。
			return nil
		}
		return err
	}
	if err := start(); err != nil {
		return nil
	}
	if status == qrlogin.StatusConfirmed && session != nil && session.UserID != nil {
		result, err := qrLoginResult(ctx, *session.UserID)
		if err != nil {
			return nil
		}
		if result != nil {
			_ = writeQrSSE(w, "confirmed", result)
			return nil
		}
	}
	_ = writeQrSSE(w, "expired", schema.QrLoginResultRead{Status: string(qrlogin.StatusExpired)})
	return nil
}

// qrSessionCode 返回扫码登录用的小程序码 PNG（匿名，同一会话缓存生成结果）。
func qrSessionCode(c *web.Ctx) error {
	p := c.Params()
	raw := p.PathStr("session_id", "min=32,max=36")
	if err := p.Err(); err != nil {
		return err
	}
	session, status, err := qrlogin.Poll(c.Std(), raw)
	if err != nil {
		return err
	}
	if status == qrlogin.StatusExpired || session == nil {
		return apperr.New("QR_SESSION_EXPIRED", "登录二维码已过期，请刷新后重新扫码").WithStatus(400)
	}
	if code, ok, err := qrlogin.Code(c.Std(), session.ID); err != nil {
		return err
	} else if ok {
		return qrCodeResponse(c, code)
	}
	env := appsettings.GetMiniProgramCodeEnv()
	appID, err := appsettings.GetMiniProgramCodeAppID()
	if err != nil {
		return err
	}
	code, err := miniprogram.GenerateLoginCode(c.DB.Ctx(), session.ID, env, appID)
	if err != nil {
		return err
	}
	if _, err := qrlogin.SetCode(c.Std(), session.ID, code); err != nil {
		return err
	}
	return qrCodeResponse(c, code)
}

func qrCodeResponse(c *web.Ctx, code []byte) error {
	return c.Bytes(200, "image/png", code, map[string]string{
		"Cache-Control":       "no-store",
		"Content-Disposition": `inline; filename="qr-login.png"`,
	})
}

// qrSessionScheme 返回移动端网页登录用的小程序 URL Scheme（匿名，同一会话缓存生成结果）。
// 手机扫码不方便，前端用 weixin:// 链接直接拉起小程序授权页。
func qrSessionScheme(c *web.Ctx) error {
	p := c.Params()
	raw := p.PathStr("session_id", "min=32,max=36")
	if err := p.Err(); err != nil {
		return err
	}
	session, status, err := qrlogin.Poll(c.Std(), raw)
	if err != nil {
		return err
	}
	if status == qrlogin.StatusExpired || session == nil {
		return apperr.New("QR_SESSION_EXPIRED", "登录二维码已过期，请刷新后重新扫码").WithStatus(400)
	}
	if scheme, ok, err := qrlogin.Scheme(c.Std(), session.ID); err != nil {
		return err
	} else if ok {
		return c.OK(schema.QrLoginSchemeRead{URLScheme: scheme})
	}
	env := appsettings.GetMiniProgramCodeEnv()
	appID, err := appsettings.GetMiniProgramCodeAppID()
	if err != nil {
		return err
	}
	scheme, err := miniprogram.GenerateLoginScheme(c.DB.Ctx(), session.ID, env, appID)
	if err != nil {
		return err
	}
	if _, err := qrlogin.SetScheme(c.Std(), session.ID, scheme); err != nil {
		return err
	}
	return c.OK(schema.QrLoginSchemeRead{URLScheme: scheme})
}
