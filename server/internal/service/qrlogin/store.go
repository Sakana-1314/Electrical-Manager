// Package qrlogin 网页端「小程序扫码登录」的临时会话存储。
//
// 会话存在 Redis（5 分钟 TTL）：session id 为 UUID，网页创建后展示小程序码，
// 并通过 SSE 长连接等待结果；小程序确认时写入用户 id 并经 Redis Pub/Sub 通知等待方，
// SSE 取走一次性登录结果后立即删除。不落数据库、不写审计；多副本共享同一份状态，
// 进程重启后已发起的会话仍可继续。
package qrlogin

import (
	"context"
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
	// SessionTTL 二维码有效期：足够用户扫码、打开小程序并确认。
	SessionTTL = 5 * time.Minute
)

// HeartbeatInterval SSE 心跳注释间隔：远小于常见 CDN / 反向代理的空闲超时（60 秒），
// 保证扫码等待期间长连接不会被判定为挂死而中断。变量形式便于单测缩短间隔。
var HeartbeatInterval = 15 * time.Second

// Status 扫码登录会话状态。
type Status string

const (
	StatusPending   Status = "pending"
	StatusConfirmed Status = "confirmed"
	StatusExpired   Status = "expired"
)

// Session 是一次扫码登录会话（只读副本返回给调用方，内部字段不外泄）。
type Session struct {
	ID        string
	Status    Status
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

// Scene 小程序码 scene：去掉连字符的 32 位小写 UUID。
func Scene(id string) string {
	u, err := uuid.Parse(id)
	if err != nil {
		return ""
	}
	return strings.ReplaceAll(u.String(), "-", "")
}

func sessionKey(id string) string { return redisx.Key("qr", "sess", id) }
func codeKey(id string) string    { return redisx.Key("qr", "code", id) }
func schemeKey(id string) string  { return redisx.Key("qr", "sess", id, "scheme") }
func eventsKey(id string) string  { return redisx.Key("qr", "sess", id, "events") }

func cacheUnavailable() error {
	return apperr.New("CACHE_UNAVAILABLE", "缓存服务暂不可用，请稍后重试")
}

var createScript = goredis.NewScript(`
redis.call("HSET", KEYS[1], "status", ARGV[1], "expires_at", ARGV[3])
redis.call("PEXPIRE", KEYS[1], ARGV[2])
return 1`)

// Create 新建一个待扫码会话。
func Create(ctx context.Context) (string, time.Time, error) {
	if !redisx.Ready() {
		return "", time.Time{}, cacheUnavailable()
	}
	id := security.UUID4()
	expires := time.Now().Add(SessionTTL)
	err := createScript.Run(ctx, redisx.Default.RDB(), []string{sessionKey(id)},
		string(StatusPending), SessionTTL.Milliseconds(), strconv.FormatInt(expires.UnixMilli(), 10)).Err()
	if err != nil {
		return "", time.Time{}, cacheUnavailable()
	}
	return id, expires, nil
}

// sessionFromValues 解析 HMGET(status, user_id, expires_at) 的结果；空 status 视为过期。
func sessionFromValues(id string, values []any) (*Session, Status) {
	if len(values) < 3 || values[0] == nil {
		return nil, StatusExpired
	}
	status, _ := values[0].(string)
	if status == "" {
		return nil, StatusExpired
	}
	expiresMs, _ := strconv.ParseInt(stringValue(values[2]), 10, 64)
	session := &Session{ID: id, Status: Status(status), ExpiresAt: time.UnixMilli(expiresMs)}
	if uidRaw := stringValue(values[1]); uidRaw != "" {
		if uid, err := strconv.ParseInt(uidRaw, 10, 64); err == nil {
			session.UserID = &uid
		}
	}
	return session, session.Status
}

func stringValue(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case []byte:
		return string(value)
	case nil:
		return ""
	default:
		return ""
	}
}

var pollScript = goredis.NewScript(`
return redis.call("HMGET", KEYS[1], "status", "user_id", "expires_at")`)

// Poll 读取会话状态（不消费）。confirmed 时返回用户 id 供轮询方生成令牌。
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
local v = redis.call("HMGET", KEYS[1], "status", "user_id", "expires_at")
if v[1] == "confirmed" then redis.call("DEL", KEYS[1]) end
return v`)

// Take 轮询并消费：pending 原样返回；confirmed 返回后会话被删除（登录结果只能用一次）。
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

// confirmScript 返回值：-1 会话不存在/已过期；-2 已被其他账号确认；0 同一账号重复确认；1 确认成功。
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

// Confirm 小程序用户确认登录；同一会话被不同账号确认时返回冲突。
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
	case 1, 0:
		// 通知正在等待该会话的 SSE 长连接；没有订阅者时 PUBLISH 返回 0，不影响确认结果。
		// 发送失败也不回滚确认：SSE 等待方会按心跳周期复查状态兜底。
		_ = redisx.Default.RDB().Publish(ctx, eventsKey(id), "confirmed").Err()
		return nil
	case -2:
		return sessionConflict()
	default:
		return sessionExpired()
	}
}

// Wait 等待扫码会话结果，供 SSE 长连接使用：
//   - 先订阅确认通知再读取当前状态，避免订阅建立前已完成的确认被漏掉；
//   - 会话仍为 pending 时才调用 onStart（此时连接已确认可用，可以写 SSE 响应头）；
//   - pending 期间每隔 heartbeat 调用 onHeartbeat 写心跳注释并 flush，同时顺带复查状态，
//     防止确认通知丢失时一直等下去；
//   - confirmed 时消费会话（一次性）并返回；过期 / 客户端取消返回 expired / ctx.Err()。
func Wait(ctx context.Context, rawID string, heartbeat time.Duration, onStart, onHeartbeat func() error) (*Session, Status, error) {
	id, ok := CanonicalID(rawID)
	if !ok {
		return nil, StatusExpired, nil
	}
	if !redisx.Ready() {
		return nil, StatusExpired, cacheUnavailable()
	}
	if heartbeat <= 0 {
		heartbeat = HeartbeatInterval
	}
	pubsub := redisx.Default.RDB().Subscribe(ctx, eventsKey(id))
	defer func() { _ = pubsub.Close() }()
	// 等待订阅确认建立后再读取状态 / 等待消息，否则订阅建立前的 PUBLISH 会丢失。
	if _, err := pubsub.Receive(ctx); err != nil {
		return nil, StatusExpired, cacheUnavailable()
	}
	messages := pubsub.Channel()

	session, status, err := Take(ctx, id)
	if err != nil {
		return nil, status, err
	}
	if status != StatusPending || session == nil {
		return session, status, nil
	}
	if onStart != nil {
		if err := onStart(); err != nil {
			return nil, StatusExpired, err
		}
	}

	expireTimer := time.NewTimer(time.Until(session.ExpiresAt))
	defer expireTimer.Stop()
	heartbeatTicker := time.NewTicker(heartbeat)
	defer heartbeatTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, StatusExpired, ctx.Err()
		case <-expireTimer.C:
			return nil, StatusExpired, nil
		case <-heartbeatTicker.C:
			if onHeartbeat != nil {
				if err := onHeartbeat(); err != nil {
					return nil, StatusExpired, err
				}
			}
			// 兜底复查：确认通知丢失或 PUBLISH 失败时仍能拿到结果。
			session, status, err := Take(ctx, id)
			if err != nil {
				return nil, status, err
			}
			if status != StatusPending {
				return session, status, nil
			}
		case _, open := <-messages:
			if !open {
				return nil, StatusExpired, cacheUnavailable()
			}
			session, status, err := Take(ctx, id)
			if err != nil {
				return nil, status, err
			}
			if status != StatusPending {
				return session, status, nil
			}
		}
	}
}

// SetCode 缓存小程序码 PNG（同一会话重复请求不再调微信接口）。
func SetCode(ctx context.Context, rawID string, code []byte) (bool, error) {
	id, ok := CanonicalID(rawID)
	if !ok {
		return false, nil
	}
	if !redisx.Ready() {
		return false, cacheUnavailable()
	}
	exists, err := redisx.Default.Exists(ctx, sessionKey(id))
	if err != nil {
		return false, cacheUnavailable()
	}
	if !exists {
		return false, nil
	}
	if err := redisx.Default.Set(ctx, codeKey(id), string(code), SessionTTL); err != nil {
		return false, cacheUnavailable()
	}
	return true, nil
}

// Code 读取已缓存的小程序码。
func Code(ctx context.Context, rawID string) ([]byte, bool, error) {
	id, ok := CanonicalID(rawID)
	if !ok {
		return nil, false, nil
	}
	if !redisx.Ready() {
		return nil, false, cacheUnavailable()
	}
	exists, err := redisx.Default.Exists(ctx, sessionKey(id))
	if err != nil {
		return nil, false, cacheUnavailable()
	}
	if !exists {
		return nil, false, nil
	}
	value, found, err := redisx.Default.Get(ctx, codeKey(id))
	if err != nil {
		return nil, false, cacheUnavailable()
	}
	if !found {
		return nil, false, nil
	}
	return []byte(value), true, nil
}

// SetScheme 缓存小程序 URL Scheme（同一会话重复获取不再调微信接口）。
func SetScheme(ctx context.Context, rawID, scheme string) (bool, error) {
	id, ok := CanonicalID(rawID)
	if !ok {
		return false, nil
	}
	if !redisx.Ready() {
		return false, cacheUnavailable()
	}
	exists, err := redisx.Default.Exists(ctx, sessionKey(id))
	if err != nil {
		return false, cacheUnavailable()
	}
	if !exists {
		return false, nil
	}
	if err := redisx.Default.Set(ctx, schemeKey(id), scheme, SessionTTL); err != nil {
		return false, cacheUnavailable()
	}
	return true, nil
}

// Scheme 读取已缓存的小程序 URL Scheme。
func Scheme(ctx context.Context, rawID string) (string, bool, error) {
	id, ok := CanonicalID(rawID)
	if !ok {
		return "", false, nil
	}
	if !redisx.Ready() {
		return "", false, cacheUnavailable()
	}
	exists, err := redisx.Default.Exists(ctx, sessionKey(id))
	if err != nil {
		return "", false, cacheUnavailable()
	}
	if !exists {
		return "", false, nil
	}
	value, found, err := redisx.Default.Get(ctx, schemeKey(id))
	if err != nil {
		return "", false, cacheUnavailable()
	}
	if !found {
		return "", false, nil
	}
	return value, true, nil
}

func sessionExpired() error {
	return apperr.New("QR_SESSION_EXPIRED", "登录二维码已过期，请刷新后重新扫码").WithStatus(400)
}

func sessionConflict() error {
	return apperr.New("QR_SESSION_CONFLICT", "该二维码已被其他账号确认，请刷新后重试").WithStatus(409)
}

// ResetForTest 清空扫码会话与二维码缓存（仅供单测使用）。
func ResetForTest(ctx context.Context) {
	if !redisx.Ready() {
		return
	}
	_, _ = redisx.Default.DeleteByPattern(ctx, redisx.Key("qr", "*"))
}
