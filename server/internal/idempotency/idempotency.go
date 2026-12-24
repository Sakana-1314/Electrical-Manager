// Package idempotency 用 Redis 记录「写请求的幂等键 → 已提交响应」。
//
// 协议：
//   - 所有非安全 HTTP 方法（POST/PUT/PATCH/DELETE）都必须带 Idempotency-Key；
//     键的作用域为「项目 + 用户 + 方法 + 路径 + 客户端键」，请求指纹包含查询参数与请求体；
//   - 服务端在依赖执行后、处理函数前 BEGIN：SET NX PX 占位（值里带请求体哈希）；
//   - 事务提交成功后 COMPLETE：把状态码 / Content-Type / 响应体写回 Redis；
//   - 处理失败 / 回滚 / 非 2xx 时 ABORT：删掉占位，允许修正后重试；
//   - 同一把键再次到达时：处理中返回 409 REQUEST_IN_PROGRESS，已完成则重放原响应。
//
// 同 key 不同请求体返回 409 IDEMPOTENCY_KEY_REUSED，避免把上一次的结果错误地当成这一次的。
package idempotency

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

const (
	// DefaultProcessingTTL 占位时长：覆盖最慢的同步写请求；超过后允许其它请求重新尝试。
	DefaultProcessingTTL = 2 * time.Minute
	// DefaultDoneTTL 已完成响应的重放窗口。
	DefaultDoneTTL = 24 * time.Hour
	// DefaultMaxBodyBytes 单个响应体的存储上限；超过则不存（避免 Redis 被大响应打满）。
	DefaultMaxBodyBytes = 512 << 10
)

// ErrBodyTooLarge 表示响应体超过存储上限。
var ErrBodyTooLarge = errors.New("idempotency response body too large")

// State 是 BEGIN 的结果。
type State int

const (
	StateNew        State = iota // 首次请求，继续执行
	StateProcessing              // 同一请求正在处理中
	StateDone                    // 已完成，可直接重放
	StateKeyReused               // 同 key 但请求体不同
)

// StoredResponse 是提交成功后保存的响应。
type StoredResponse struct {
	Status      int    `json:"status"`
	ContentType string `json:"content_type,omitempty"`
	Body        []byte `json:"body,omitempty"`
	// Encrypted 表示 Body 是 Fernet 加密后的响应体（登录令牌 / 接口令牌等敏感响应不以明文落 Redis）。
	Encrypted   bool   `json:"encrypted,omitempty"`
	RequestHash string `json:"request_hash"`
}

// Store 是 Redis 幂等记录。
type Store struct {
	client        *redisx.Client
	processingTTL time.Duration
	doneTTL       time.Duration
	maxBodyBytes  int
}

// New 构造幂等存储；client 为 nil 时所有调用返回 redisx.ErrUnavailable（调用方 fail-open）。
func New(client *redisx.Client) *Store {
	return &Store{
		client:        client,
		processingTTL: DefaultProcessingTTL,
		doneTTL:       DefaultDoneTTL,
		maxBodyBytes:  DefaultMaxBodyBytes,
	}
}

// Key 生成幂等键：项目 + 用户 + 方法 + 路径 + 客户端键（客户端键哈希后入键，避免特殊字符）。
func Key(projectID, userID int64, method, path, rawKey string) string {
	sum := sha256.Sum256([]byte(rawKey))
	return redisx.Key("idem",
		strconv.FormatInt(projectID, 10),
		strconv.FormatInt(userID, 10),
		strings.ToLower(method),
		strings.TrimPrefix(path, "/"),
		hex.EncodeToString(sum[:16]),
	)
}

// RequestHash 是请求指纹（同 key 不同请求目标 / 查询参数 / 请求体时用于拒绝重放）。
// query 必须是规范化后的查询串（如 url.Values.Encode() 的结果）。
func RequestHash(method, path, query string, body []byte) string {
	h := sha256.New()
	h.Write([]byte(strings.ToUpper(method) + " " + path))
	if query != "" {
		h.Write([]byte("?" + query))
	}
	h.Write([]byte("\n"))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

var beginScript = goredis.NewScript(`
local v = redis.call("GET", KEYS[1])
if not v then
  redis.call("SET", KEYS[1], "p:" .. ARGV[1], "PX", ARGV[2])
  return {1, ""}
end
local kind = string.sub(v, 1, 1)
local rest = string.sub(v, 3)
if kind == "p" then
  if rest == ARGV[1] then return {2, ""} end
  return {4, ""}
end
return {3, rest}`)

// Begin 尝试占用幂等键。
func (s *Store) Begin(ctx context.Context, key, requestHash string) (State, *StoredResponse, error) {
	if s == nil || s.client == nil {
		return StateNew, nil, redisx.ErrUnavailable
	}
	values, err := beginScript.Run(ctx, s.client.RDB(), []string{key},
		requestHash, s.processingTTL.Milliseconds()).Slice()
	if err != nil {
		return StateNew, nil, err
	}
	if len(values) != 2 {
		return StateNew, nil, fmt.Errorf("幂等 BEGIN 返回格式异常")
	}
	state, _ := values[0].(int64)
	payload, _ := values[1].(string)
	switch state {
	case 1:
		return StateNew, nil, nil
	case 2:
		return StateProcessing, nil, nil
	case 4:
		return StateKeyReused, nil, nil
	case 3:
		var stored StoredResponse
		if err := json.Unmarshal([]byte(payload), &stored); err != nil {
			// 记录损坏时删除后按未处理对待，避免请求永远拿不到结果；损坏的 d: 记录也要真正清掉。
			_ = deleteCorruptRecordScript.Run(ctx, s.client.RDB(), []string{key}).Err()
			return StateNew, nil, nil
		}
		if stored.RequestHash != requestHash {
			return StateKeyReused, nil, nil
		}
		return StateDone, &stored, nil
	default:
		return StateNew, nil, nil
	}
}

var completeScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  redis.call("SET", KEYS[1], ARGV[2], "PX", ARGV[3])
  return 1
end
return 0`)

// Complete 保存成功响应；如果占位已过期或被别的请求接管则不覆盖。
func (s *Store) Complete(ctx context.Context, key, requestHash string, resp StoredResponse) error {
	if s == nil || s.client == nil {
		return redisx.ErrUnavailable
	}
	if len(resp.Body) > s.maxBodyBytes {
		_ = s.Abort(ctx, key, requestHash)
		return ErrBodyTooLarge
	}
	resp.RequestHash = requestHash
	payload, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	return completeScript.Run(ctx, s.client.RDB(), []string{key},
		"p:"+requestHash, "d:"+string(payload), s.doneTTL.Milliseconds()).Err()
}

var abortScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("DEL", KEYS[1])
end
return 0`)

var deleteCorruptRecordScript = goredis.NewScript(`
local v = redis.call("GET", KEYS[1])
if v and string.sub(v, 1, 2) == "d:" then
  return redis.call("DEL", KEYS[1])
end
return 0`)

// Abort 删除本次占位（失败、回滚、非 2xx 时调用）。
func (s *Store) Abort(ctx context.Context, key, requestHash string) error {
	if s == nil || s.client == nil {
		return redisx.ErrUnavailable
	}
	return abortScript.Run(ctx, s.client.RDB(), []string{key}, "p:"+requestHash).Err()
}
