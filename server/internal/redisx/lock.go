package redisx

import (
	"context"
	"errors"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// ErrLockBusy 表示锁已被其他请求持有。
var ErrLockBusy = errors.New("redis lock busy")

// ErrLockLost 表示续期时发现锁已过期或被其他请求持有。
var ErrLockLost = errors.New("redis lock lost")

// Lock 是一把带令牌的 Redis 锁（SET NX PX）；释放时只删自己持有的那把。
type Lock struct {
	client *Client
	key    string
	token  string
	ttl    time.Duration
}

var releaseLockScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("DEL", KEYS[1])
end
return 0`)

var renewLockScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("PEXPIRE", KEYS[1], ARGV[2])
end
return 0`)

// TryLock 尝试获取锁；ok=false 表示已被其他持有者占用。
func (c *Client) TryLock(ctx context.Context, key string, ttl time.Duration) (*Lock, bool, error) {
	if c == nil {
		return nil, false, ErrUnavailable
	}
	if ttl <= 0 {
		ttl = 15 * time.Second
	}
	token := Token()
	ok, err := c.rdb.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, nil
	}
	return &Lock{client: c, key: key, token: token, ttl: ttl}, true, nil
}

// Acquire 获取锁；锁被占用时返回 ErrLockBusy，Redis 不可用时返回 ErrUnavailable。
func (c *Client) Acquire(ctx context.Context, key string, ttl time.Duration) (*Lock, error) {
	lock, ok, err := c.TryLock(ctx, key, ttl)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrLockBusy
	}
	return lock, nil
}

// Renew 为仍由自己持有的锁续期；令牌不匹配或锁已过期时返回 ErrLockLost。
func (l *Lock) Renew(ctx context.Context) error {
	if l == nil || l.client == nil {
		return ErrLockLost
	}
	n, err := renewLockScript.Run(ctx, l.client.rdb, []string{l.key}, l.token, l.ttl.Milliseconds()).Int()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrLockLost
	}
	return nil
}

// Release 释放锁（令牌不匹配时什么也不做，避免误删别人的锁）。
func (l *Lock) Release(ctx context.Context) error {
	if l == nil || l.client == nil {
		return nil
	}
	err := releaseLockScript.Run(ctx, l.client.rdb, []string{l.key}, l.token).Err()
	if errors.Is(err, goredis.Nil) {
		return nil
	}
	return err
}

// WithLock 在拿到锁后执行 fn；没拿到锁时返回 ok=false（不执行）。
// 锁 TTL 应覆盖 fn 的最长执行时间；临界区过长时调用方应自行续期或改用数据库行锁。
func (c *Client) WithLock(ctx context.Context, key string, ttl time.Duration, fn func(context.Context) error) (bool, error) {
	lock, ok, err := c.TryLock(ctx, key, ttl)
	if err != nil || !ok {
		return ok, err
	}
	defer func() {
		// 释放失败只影响锁的自然过期，不应覆盖业务结果。
		_ = lock.Release(context.WithoutCancel(ctx))
	}()
	return true, fn(ctx)
}
