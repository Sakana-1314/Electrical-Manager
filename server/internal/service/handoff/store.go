// Package handoff 是「小程序 → 网页版」一次性登录交接码存储。
//
// 小程序调用创建接口拿到短时有效的一次性 code，打开 `/web-open?code=…`；
// 网页调兑换接口用 code 换取与密码登录完全一致的 access + refresh 令牌对。
// code 存 Redis，60 秒过期、兑换即删除（GETDEL），不落数据库。
package handoff

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
)

const CodeTTL = time.Minute

func codeKey(id string) string { return redisx.Key("auth", "handoff", id) }

func cacheUnavailable() error {
	return apperr.New("CACHE_UNAVAILABLE", "缓存服务暂不可用，请稍后重试")
}

func invalidCode() error {
	return apperr.New("INVALID_HANDOFF_CODE", "登录交接码无效或已过期，请回到小程序重新进入").WithStatus(400)
}

// Create 为当前用户签发一次性登录交接码。
func Create(ctx context.Context, userID int64) (string, time.Time, error) {
	if !redisx.Ready() {
		return "", time.Time{}, cacheUnavailable()
	}
	code := security.UUID4()
	expires := time.Now().Add(CodeTTL)
	if err := redisx.Default.Set(ctx, codeKey(code), strconv.FormatInt(userID, 10), CodeTTL); err != nil {
		return "", time.Time{}, cacheUnavailable()
	}
	return code, expires, nil
}

// Exchange 兑换并消费登录交接码，返回用户 id；无效 / 过期 / 已使用时返回 INVALID_HANDOFF_CODE。
func Exchange(ctx context.Context, raw string) (int64, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return 0, invalidCode()
	}
	if !redisx.Ready() {
		return 0, cacheUnavailable()
	}
	value, found, err := redisx.Default.GetDel(ctx, codeKey(id.String()))
	if err != nil {
		return 0, cacheUnavailable()
	}
	if !found {
		return 0, invalidCode()
	}
	userID, err := strconv.ParseInt(value, 10, 64)
	if err != nil || userID <= 0 {
		return 0, invalidCode()
	}
	return userID, nil
}

// ResetForTest 清空登录交接码（仅供单测使用）。
func ResetForTest(ctx context.Context) {
	if !redisx.Ready() {
		return
	}
	_, _ = redisx.Default.DeleteByPattern(ctx, redisx.Key("auth", "handoff", "*"))
}
