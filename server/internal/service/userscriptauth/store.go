// Package userscriptauth 油猴脚本「网页弹窗授权」的一次性会话存储。
//
// 用途：脚本在外部平台运行，需要本系统的登录态。原实现只靠 `window.opener.postMessage`
// 回传，一旦发起窗口在用户点「授权」前被刷新、关闭或跨域跳转，opener 关系被浏览器切断，
// 登录态就再也送不回去（界面提示「发起窗口已关闭」）。
//
// 本包提供一条不依赖窗口关系的送达通道：
//   - 脚本创建会话（匿名），拿到 session id 并在弹窗地址里带上；
//   - 用户在网页点「授权」，网页用已登录身份确认会话（只写用户 id，不上传令牌）；
//   - 脚本轮询会话，confirmed 时由服务端签发登录令牌，会话随即删除。
//
// 会话存在 Redis，5 分钟过期、一次性消费，不落数据库、不写审计；多副本共享。
package userscriptauth

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
)

const (
	// SessionTTL 会话有效期：与弹窗登录的等待超时一致，够用户登录并点一次授权。
	SessionTTL = 5 * time.Minute
)

// Status 授权会话状态。
type Status string

const (
	StatusPending   Status = "pending"
	StatusConfirmed Status = "confirmed"
	StatusExpired   Status = "expired"
)

// Session 是一次授权会话（对外只返回副本，内部字段不外泄）。
type Session struct {
	ID string
	// Origin 脚本侧平台的 origin，仅用于授权页展示「谁在请求授权」。
	Origin string
	Status Status
	// UserID 用户在网页确认后写入；脚本取走令牌后会话被删除。
	UserID    *int64
	ExpiresAt time.Time
}

// CanonicalID 把带连字符或 32 位紧凑 UUID 统一成带连字符的小写形式。
func CanonicalID(raw string) (string, bool) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return "", false
	}
	return id.String(), true
}

func sessionKey(id string) string { return redisx.Key("userscript", "sess", id) }

func cacheUnavailable() error {
	return apperr.New("CACHE_UNAVAILABLE", "缓存服务暂不可用，请稍后重试")
}

var createScript = goredis.NewScript(`
redis.call("HSET", KEYS[1], "status", ARGV[1], "origin", ARGV[2], "expires_at", ARGV[4])
redis.call("PEXPIRE", KEYS[1], ARGV[3])
return 1`)

// Create 新建一个待授权的会话；origin 只做展示与格式校验，不参与鉴权。
func Create(ctx context.Context, origin string) (string, time.Time, error) {
	if !redisx.Ready() {
		return "", time.Time{}, cacheUnavailable()
	}
	id := security.UUID4()
	expires := time.Now().Add(SessionTTL)
	err := createScript.Run(ctx, redisx.Default.RDB(), []string{sessionKey(id)},
		string(StatusPending), origin, SessionTTL.Milliseconds(), strconv.FormatInt(expires.UnixMilli(), 10)).Err()
	if err != nil {
		return "", time.Time{}, cacheUnavailable()
	}
	return id, expires, nil
}

func stringValue(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case []byte:
		return string(value)
	default:
		return ""
	}
}

func sessionFromValues(id string, values []any) (*Session, Status) {
	if len(values) < 4 || values[0] == nil {
		return nil, StatusExpired
	}
	status, _ := values[0].(string)
	if status == "" {
		return nil, StatusExpired
	}
	expiresMs, _ := strconv.ParseInt(stringValue(values[2]), 10, 64)
	session := &Session{
		ID:        id,
		Origin:    stringValue(values[3]),
		Status:    Status(status),
		ExpiresAt: time.UnixMilli(expiresMs),
	}
	if uidRaw := stringValue(values[1]); uidRaw != "" {
		if uid, err := strconv.ParseInt(uidRaw, 10, 64); err == nil {
			session.UserID = &uid
		}
	}
	return session, session.Status
}

var pollScript = goredis.NewScript(`
return redis.call("HMGET", KEYS[1], "status", "user_id", "expires_at", "origin")`)

// Poll 读取会话状态（不消费）。
func Poll(ctx context.Context, rawID string) (*Session, Status, error) {
	id, ok := CanonicalID(rawID)
	if !ok {
		return nil, StatusExpired, nil
	}
	if !redisx.Ready() {
		return nil, StatusExpired, cacheUnavailable()
	}
	values, err := pollScript.Run(ctx, redisx.Default.RDB(), []string{sessionKey(id)}).Slice()
	if err != nil {
		return nil, StatusExpired, cacheUnavailable()
	}
	session, status := sessionFromValues(id, values)
	return session, status, nil
}

var takeScript = goredis.NewScript(`
local v = redis.call("HMGET", KEYS[1], "status", "user_id", "expires_at", "origin")
if v[1] == "confirmed" then redis.call("DEL", KEYS[1]) end
return v`)

// Take 脚本侧轮询并消费：pending 原样返回，confirmed 返回后会话被删除。
func Take(ctx context.Context, rawID string) (*Session, Status, error) {
	id, ok := CanonicalID(rawID)
	if !ok {
		return nil, StatusExpired, nil
	}
	if !redisx.Ready() {
		return nil, StatusExpired, cacheUnavailable()
	}
	values, err := takeScript.Run(ctx, redisx.Default.RDB(), []string{sessionKey(id)}).Slice()
	if err != nil {
		return nil, StatusExpired, cacheUnavailable()
	}
	session, status := sessionFromValues(id, values)
	return session, status, nil
}

// confirmScript 返回值：-1 不存在；-2 被其他账号确认；0 同一账号重复确认；1 确认成功。
var confirmScript = goredis.NewScript(`
local status = redis.call("HGET", KEYS[1], "status")
if not status then return -1 end
local uid = redis.call("HGET", KEYS[1], "user_id")
if status == "confirmed" then
  if uid and tonumber(uid) == tonumber(ARGV[1]) then return 0 end
  return -2
end
redis.call("HSET", KEYS[1], "status", "confirmed", "user_id", ARGV[1])
return 1`)

// Confirm 网页侧确认授权：把当前登录用户写进会话。
func Confirm(ctx context.Context, rawID string, userID int64) error {
	id, ok := CanonicalID(rawID)
	if !ok {
		return sessionExpired()
	}
	if !redisx.Ready() {
		return cacheUnavailable()
	}
	result, err := confirmScript.Run(ctx, redisx.Default.RDB(), []string{sessionKey(id)}, userID).Int64()
	if err != nil {
		return cacheUnavailable()
	}
	switch result {
	case 0, 1:
		return nil
	case -2:
		return apperr.New("USER_SCRIPT_SESSION_CONFLICT", "该授权窗口已被其他账号确认，请重新打开授权窗口").WithStatus(409)
	default:
		return sessionExpired()
	}
}

func sessionExpired() error {
	return apperr.New("USER_SCRIPT_SESSION_EXPIRED", "授权会话已过期或已被使用，请回到脚本重新打开授权窗口").WithStatus(400)
}

// NormalizeOrigin 把 origin 规范成 `协议//域名[:端口]`；带路径 / 查询 / 非 http(s) 一律视为空。
// 空字符串表示脚本未声明来源（旧版脚本），只影响授权页的展示，不参与任何鉴权判断。
func NormalizeOrigin(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" || value == "null" {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	// 只接受纯 origin：带路径、查询或 hash 的值一律丢弃。
	if u.Path != "" && u.Path != "/" {
		return ""
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// ResetForTest 清空授权会话（仅供单测使用）。
func ResetForTest(ctx context.Context) {
	if !redisx.Ready() {
		return
	}
	_, _ = redisx.Default.DeleteByPattern(ctx, redisx.Key("userscript", "*"))
}
