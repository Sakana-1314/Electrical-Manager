// Package redisx 是 Redis 访问的薄封装：连接、键前缀、分布式锁与固定窗口计数。
//
// 后端只在启动时初始化一次（cmd/server），业务代码通过包级 Default 使用；
// 进程内不保存任何跨请求业务状态，会话 / 限流 / 幂等 / 缓存都落在这里。
package redisx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// ErrUnavailable 表示 Redis 尚未初始化或当前不可用。
var ErrUnavailable = errors.New("redis unavailable")

// Client 是一次 Redis 连接与其键前缀。
type Client struct {
	rdb    *goredis.Client
	prefix string
}

// Default 是进程级连接；由 Open 在启动时填充，测试可替换为 miniredis 客户端。
var Default *Client

// Open 连接 Redis 并做一次 PING（失败即返回错误，由调用方决定退出进程）。
func Open(ctx context.Context, rawURL, prefix string) (*Client, error) {
	opts, err := goredis.ParseURL(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("APP_REDIS_URL 无法解析: %w", err)
	}
	rdb := goredis.NewClient(opts)
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("Redis 连接失败: %w", err)
	}
	c := &Client{rdb: rdb, prefix: normalizePrefix(prefix)}
	Default = c
	return c, nil
}

// New 用已有客户端构造封装（测试传 miniredis 的客户端）。
func New(rdb *goredis.Client, prefix string) *Client {
	return &Client{rdb: rdb, prefix: normalizePrefix(prefix)}
}

func normalizePrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		prefix = "em:"
	}
	if !strings.HasSuffix(prefix, ":") {
		prefix += ":"
	}
	return prefix
}

// Ready 表示连接已初始化。
func Ready() bool { return Default != nil && Default.rdb != nil }

// Prefix 返回当前键前缀（测试与运维排查用）。
func Prefix() string {
	if Default == nil {
		return ""
	}
	return Default.prefix
}

// Key 用当前前缀拼接键：Key("qr", "sess", id) → em:qr:sess:<id>。
func Key(parts ...string) string {
	prefix := "em:"
	if Default != nil {
		prefix = Default.prefix
	}
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.Trim(part, ":"); part != "" {
			cleaned = append(cleaned, part)
		}
	}
	return prefix + strings.Join(cleaned, ":")
}

// RDB 暴露原始客户端，供 cache 等需要 pipeline / 脚本的包使用。
func (c *Client) RDB() *goredis.Client {
	if c == nil {
		return nil
	}
	return c.rdb
}

// Ping 探活（健康检查用）。
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.rdb == nil {
		return ErrUnavailable
	}
	return c.rdb.Ping(ctx).Err()
}

// Close 关闭连接。
func (c *Client) Close() error {
	if c == nil || c.rdb == nil {
		return nil
	}
	return c.rdb.Close()
}

// Get 读取字符串；键不存在时返回 ("", false, nil)。
func (c *Client) Get(ctx context.Context, key string) (string, bool, error) {
	if c == nil {
		return "", false, ErrUnavailable
	}
	value, err := c.rdb.Get(ctx, key).Result()
	if errors.Is(err, goredis.Nil) {
		return "", false, nil
	}
	return value, err == nil, err
}

// Set 写入字符串并设置 TTL。
func (c *Client) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	if c == nil {
		return ErrUnavailable
	}
	return c.rdb.Set(ctx, key, value, ttl).Err()
}

// GetDel 原子读取并删除（一次性票据 / 一次性会话）。
func (c *Client) GetDel(ctx context.Context, key string) (string, bool, error) {
	if c == nil {
		return "", false, ErrUnavailable
	}
	value, err := getDelScript.Run(ctx, c.rdb, []string{key}).Text()
	if errors.Is(err, goredis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

var getDelScript = goredis.NewScript(`local v = redis.call("GET", KEYS[1]); if v then redis.call("DEL", KEYS[1]) end; return v`)

// Del 删除一个或多个键。
func (c *Client) Del(ctx context.Context, keys ...string) error {
	if c == nil {
		return ErrUnavailable
	}
	if len(keys) == 0 {
		return nil
	}
	return c.rdb.Del(ctx, keys...).Err()
}

// Exists 判断键是否存在。
func (c *Client) Exists(ctx context.Context, key string) (bool, error) {
	if c == nil {
		return false, ErrUnavailable
	}
	n, err := c.rdb.Exists(ctx, key).Result()
	return n > 0, err
}

// IncrWithTTL 在固定窗口内自增计数并返回当前值与剩余 TTL（首次写入时设置 TTL）。
func (c *Client) IncrWithTTL(ctx context.Context, key string, ttl time.Duration) (int64, time.Duration, error) {
	if c == nil {
		return 0, 0, ErrUnavailable
	}
	values, err := incrWithTTLScript.Run(ctx, c.rdb, []string{key}, ttl.Milliseconds()).Slice()
	if err != nil {
		return 0, 0, err
	}
	if len(values) != 2 {
		return 0, 0, fmt.Errorf("redis INCR 返回格式异常")
	}
	count, _ := values[0].(int64)
	ttlMs, _ := values[1].(int64)
	return count, time.Duration(ttlMs) * time.Millisecond, nil
}

var incrWithTTLScript = goredis.NewScript(`
local n = redis.call("INCR", KEYS[1])
if n == 1 then redis.call("PEXPIRE", KEYS[1], ARGV[1]) end
return {n, redis.call("PTTL", KEYS[1])}`)

// DeleteByPattern 用 SCAN 批量删除（只给测试钩子 / 缓存清理使用，禁止在请求路径按前缀删业务数据）。
func (c *Client) DeleteByPattern(ctx context.Context, pattern string) (int64, error) {
	if c == nil {
		return 0, ErrUnavailable
	}
	var cursor uint64
	var deleted int64
	for {
		keys, next, err := c.rdb.Scan(ctx, cursor, pattern, 200).Result()
		if err != nil {
			return deleted, err
		}
		if len(keys) > 0 {
			n, err := c.rdb.Del(ctx, keys...).Result()
			if err != nil {
				return deleted, err
			}
			deleted += n
		}
		cursor = next
		if cursor == 0 {
			return deleted, nil
		}
	}
}

// Token 生成锁令牌 / 请求标识。
func Token() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}
