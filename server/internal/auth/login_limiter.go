package auth

import (
	"sync"
	"time"
)

// DefaultLoginMaxEntries 是限速器同时跟踪的客户端 IP 条目上限。
// 条目满时按「最早失败的条目」淘汰，避免大量来源 IP 打爆内存。
const DefaultLoginMaxEntries = 10000

const loginLimiterCleanupEvery = 1024

// loginAttempt 是一个客户端 IP 的固定窗口失败计数。
type loginAttempt struct {
	failures     int
	firstFailure time.Time
	lockedUntil  time.Time
	// seq 是创建顺序，用于条目满时按 FIFO 淘汰；仅靠时间戳在固定时钟下无法区分先后。
	seq uint64
}

func (a *loginAttempt) expired(now time.Time, lock time.Duration) bool {
	if !a.lockedUntil.IsZero() {
		return !now.Before(a.lockedUntil)
	}
	return now.Sub(a.firstFailure) >= lock
}

// LoginAttemptLimiter 按客户端 IP 在进程内记录登录失败次数并做临时锁定：
//
//   - 不按 username 锁定：否则攻击者可以用错误密码故意锁住别人的账号；
//   - 失败次数在固定窗口（时长等于锁定时间）内累计，成功登录清零；
//   - 达到上限的那次失败仍按普通失败处理，之后的请求在预检查阶段直接拒绝；
//   - 只保存在内存，不写数据库：登录失败会导致请求事务回滚，计数必须独立于 DB；
//   - 条目数和过期清理有上限，避免大量来源 IP 把内存打爆。
//
// 多副本部署时各自独立计数（同一 IP 的失败次数不跨进程累加），这是可接受的降级。
type LoginAttemptLimiter struct {
	mu         sync.Mutex
	now        func() time.Time
	maxEntries int
	entries    map[string]*loginAttempt
	sinceSweep int
	nextSeq    uint64
}

// NewLoginAttemptLimiter 创建限速器；now 传 nil 时使用 time.Now（测试可注入假时钟）。
func NewLoginAttemptLimiter(now func() time.Time) *LoginAttemptLimiter {
	if now == nil {
		now = time.Now
	}
	return &LoginAttemptLimiter{now: now, maxEntries: DefaultLoginMaxEntries, entries: map[string]*loginAttempt{}}
}

// LoginLimiter 是登录接口使用的进程级限速器。
var LoginLimiter = NewLoginAttemptLimiter(time.Now)

// Check 在查询数据库 / 校验口令之前调用：返回剩余锁定时间与是否仍处于锁定中。
func (l *LoginAttemptLimiter) Check(key string, max int, lock time.Duration) (time.Duration, bool) {
	if key == "" || max <= 0 || lock <= 0 {
		return 0, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.entries[key]
	if !ok {
		return 0, false
	}
	now := l.now()
	if !entry.lockedUntil.IsZero() && now.Before(entry.lockedUntil) {
		return entry.lockedUntil.Sub(now), true
	}
	if entry.expired(now, lock) {
		delete(l.entries, key)
	}
	return 0, false
}

// RecordFailure 记录一次失败；返回本次失败后是否已进入锁定（第 max 次失败仍应返回 401）。
func (l *LoginAttemptLimiter) RecordFailure(key string, max int, lock time.Duration) bool {
	if key == "" || max <= 0 || lock <= 0 {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	entry := l.entries[key]
	if entry != nil && entry.expired(now, lock) {
		delete(l.entries, key)
		entry = nil
	}
	if entry == nil {
		l.evictLocked(now, lock, key)
		l.nextSeq++
		entry = &loginAttempt{firstFailure: now, seq: l.nextSeq}
		l.entries[key] = entry
	}
	entry.failures++
	if entry.failures >= max {
		entry.lockedUntil = now.Add(lock)
		return true
	}
	return false
}

// Reset 在登录成功后清零该客户端 IP 的失败计数。
func (l *LoginAttemptLimiter) Reset(key string) {
	if key == "" {
		return
	}
	l.mu.Lock()
	delete(l.entries, key)
	l.mu.Unlock()
}

// ResetAll 清空全部计数（测试钩子使用）。
func (l *LoginAttemptLimiter) ResetAll() {
	l.mu.Lock()
	l.entries = map[string]*loginAttempt{}
	l.sinceSweep = 0
	l.nextSeq = 0
	l.mu.Unlock()
}

// evictLocked 保证插入新条目后仍不超过上限：先按当前 lock 清理过期条目，
// 仍满则按创建顺序淘汰最早的条目（不动本次要写入的 key）。
func (l *LoginAttemptLimiter) evictLocked(now time.Time, lock time.Duration, keep string) {
	l.sinceSweep++
	if l.sinceSweep < loginLimiterCleanupEvery && len(l.entries) < l.maxEntries {
		return
	}
	l.sinceSweep = 0
	for key, entry := range l.entries {
		if key != keep && entry.expired(now, lock) {
			delete(l.entries, key)
		}
	}
	if len(l.entries) < l.maxEntries {
		return
	}
	var oldestKey string
	var oldestSeq uint64
	for key, entry := range l.entries {
		if key == keep {
			continue
		}
		if oldestKey == "" || entry.seq < oldestSeq {
			oldestKey, oldestSeq = key, entry.seq
		}
	}
	if oldestKey != "" {
		delete(l.entries, oldestKey)
	}
}
