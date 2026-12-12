package webopen

// 小程序「进入网页版」的一次性登录交接。
//
// ## 为什么需要它
//
// 小程序的半屏 web-view 不能直接写网页的 localStorage，网页也读不到小程序的 storage。
// 于是改成两段握手：小程序先换一张**一次性票据**（短 TTL、用完即删、绑定 user 与项目），
// 再用票据拼 web 地址；网页带着票据打开时用票据换回真正的登录令牌（access + refresh）
// 并立刻消费掉票据。票据只能换一次，泄露也只能被用一次，且有效期只有 2 分钟。
//
// ## 与扫码登录的区别
//
// `service/qrlogin` 是「网页发起、小程序确认」，这里反过来是「小程序发起、网页领取」；
// 票据存在 Redis（2 分钟 TTL），多副本共享，不落库、不写审计。

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
)

// TicketTTL 票据有效期：小程序生成后立刻打开 web-view，2 分钟足够网络抖动。
const TicketTTL = 2 * time.Minute

// Ticket 是一张待领取的登录票据（只读副本，内部字段不外泄）。
type Ticket struct {
	Token     string
	UserID    int64
	ProjectID int64
	// Path 是网页端落地路由（站内相对路径），兑换后由前端跳转。
	Path      string
	ExpiresAt time.Time
}

func ticketKey(token string) string { return redisx.Key("webopen", "ticket", token) }

func cacheUnavailable() error {
	return apperr.New("CACHE_UNAVAILABLE", "缓存服务暂不可用，请稍后重试")
}

// Create 为指定用户与项目签发一张一次性票据，返回票据与过期时间。
func Create(ctx context.Context, userID, projectID int64, path string) (string, time.Time, error) {
	if !redisx.Ready() {
		return "", time.Time{}, cacheUnavailable()
	}
	token := security.UUID4()
	expires := time.Now().Add(TicketTTL)
	payload, err := json.Marshal(Ticket{
		Token: token, UserID: userID, ProjectID: projectID, Path: path, ExpiresAt: expires,
	})
	if err != nil {
		return "", time.Time{}, err
	}
	if err := redisx.Default.Set(ctx, ticketKey(token), string(payload), TicketTTL); err != nil {
		return "", time.Time{}, cacheUnavailable()
	}
	return token, expires, nil
}

// Take 消费票据：有效则返回票据并立即删除（一次性）；过期 / 不存在返回 false。
func Take(ctx context.Context, token string) (Ticket, bool, error) {
	if token == "" {
		return Ticket{}, false, nil
	}
	if !redisx.Ready() {
		return Ticket{}, false, cacheUnavailable()
	}
	value, ok, err := redisx.Default.GetDel(ctx, ticketKey(token))
	if err != nil {
		return Ticket{}, false, cacheUnavailable()
	}
	if !ok {
		return Ticket{}, false, nil
	}
	var ticket Ticket
	if err := json.Unmarshal([]byte(value), &ticket); err != nil {
		return Ticket{}, false, nil
	}
	if !time.Now().Before(ticket.ExpiresAt) {
		return Ticket{}, false, nil
	}
	return ticket, true, nil
}

// Reset 清空全部票据（仅测试用）。
func Reset(ctx context.Context) {
	if !redisx.Ready() {
		return
	}
	_, _ = redisx.Default.DeleteByPattern(ctx, redisx.Key("webopen", "*"))
}
