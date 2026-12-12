package auth

import (
	"context"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

// LoginAttemptLimiter 按客户端 IP 记录登录失败次数并做临时锁定：
//
//   - 不按 username 锁定：否则攻击者可以用错误密码故意锁住别人的账号；
//   - 失败次数在固定窗口（时长等于锁定时间）内累计，成功登录清零；
//   - 达到上限的那次失败仍按普通失败处理，之后的请求在预检查阶段直接拒绝；
//   - 计数与锁定在 Redis 里，多副本共享同一份状态（进程重启也不会立刻解锁）。
//
// Redis 不可用时按 fail-open 处理（不锁定、不计数），由 /health 暴露依赖故障。
type LoginAttemptLimiter struct{}

// LoginLimiter 是登录接口使用的进程级入口（状态在 Redis）。
var LoginLimiter = &LoginAttemptLimiter{}

func loginFailKey(key string) string { return redisx.Key("login", "fail", key) }
func loginLockKey(key string) string { return redisx.Key("login", "lock", key) }

func validLoginLimitArgs(key string, max int, lock time.Duration) bool {
	return key != "" && max > 0 && lock > 0
}

// Check 在查询数据库 / 校验口令之前调用：返回剩余锁定时间与是否仍处于锁定中。
func (l *LoginAttemptLimiter) Check(ctx context.Context, key string, max int, lock time.Duration) (time.Duration, bool) {
	if !validLoginLimitArgs(key, max, lock) || !redisx.Ready() {
		return 0, false
	}
	ttl, err := redisx.Default.RDB().PTTL(ctx, loginLockKey(key)).Result()
	if err != nil {
		return 0, false
	}
	if ttl > 0 {
		return ttl, true
	}
	return 0, false
}

// RecordFailure 记录一次失败；返回本次失败后是否已进入锁定（第 max 次失败仍应返回 401）。
func (l *LoginAttemptLimiter) RecordFailure(ctx context.Context, key string, max int, lock time.Duration) bool {
	if !validLoginLimitArgs(key, max, lock) || !redisx.Ready() {
		return false
	}
	count, _, err := redisx.Default.IncrWithTTL(ctx, loginFailKey(key), lock)
	if err != nil {
		return false
	}
	if count < int64(max) {
		return false
	}
	if err := redisx.Default.Set(ctx, loginLockKey(key), "1", lock); err != nil {
		return false
	}
	return true
}

// Reset 在登录成功后清零该客户端 IP 的失败计数。
func (l *LoginAttemptLimiter) Reset(ctx context.Context, key string) {
	if key == "" || !redisx.Ready() {
		return
	}
	_ = redisx.Default.Del(ctx, loginFailKey(key), loginLockKey(key))
}

// ResetAll 清空全部计数（测试钩子使用）。
func (l *LoginAttemptLimiter) ResetAll() {
	if !redisx.Ready() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = redisx.Default.DeleteByPattern(ctx, redisx.Key("login", "*"))
}
