package auth

import (
	"testing"
	"time"
)

type fakeClock struct{ now time.Time }

func (f *fakeClock) Now() time.Time          { return f.now }
func (f *fakeClock) Advance(d time.Duration) { f.now = f.now.Add(d) }

func newTestLimiter(t *testing.T) (*LoginAttemptLimiter, *fakeClock) {
	t.Helper()
	clock := &fakeClock{now: time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)}
	return NewLoginAttemptLimiter(clock.Now), clock
}

func TestLoginLimiterLocksAfterMaxFailures(t *testing.T) {
	limiter, clock := newTestLimiter(t)
	const max, lock = 5, 15 * time.Minute

	for i := 1; i <= max-1; i++ {
		if locked := limiter.RecordFailure("203.0.113.10", max, lock); locked {
			t.Fatalf("第 %d 次失败不应锁定", i)
		}
		if _, locked := limiter.Check("203.0.113.10", max, lock); locked {
			t.Fatalf("第 %d 次失败后不应锁定", i)
		}
	}
	if locked := limiter.RecordFailure("203.0.113.10", max, lock); !locked {
		t.Fatalf("第 %d 次失败后应进入锁定", max)
	}
	retry, locked := limiter.Check("203.0.113.10", max, lock)
	if !locked || retry != lock {
		t.Fatalf("锁定预检查 = (%v, %v), want (%v, true)", retry, locked, lock)
	}
	clock.Advance(14 * time.Minute)
	if retry, locked := limiter.Check("203.0.113.10", max, lock); !locked || retry != time.Minute {
		t.Fatalf("剩余锁定 = (%v, %v), want (1m, true)", retry, locked)
	}
	clock.Advance(time.Minute)
	if retry, locked := limiter.Check("203.0.113.10", max, lock); locked || retry != 0 {
		t.Fatalf("锁定窗口结束后 = (%v, %v), want (0, false)", retry, locked)
	}
	// 窗口结束后的失败从 1 重新累计。
	if locked := limiter.RecordFailure("203.0.113.10", max, lock); locked {
		t.Fatal("锁定窗口结束后的第一次失败不应立即锁定")
	}
}

func TestLoginLimiterResetsOnSuccess(t *testing.T) {
	limiter, _ := newTestLimiter(t)
	const max, lock = 5, 15 * time.Minute
	for i := 0; i < max-1; i++ {
		limiter.RecordFailure("203.0.113.11", max, lock)
	}
	limiter.Reset("203.0.113.11")
	for i := 0; i < max-1; i++ {
		if locked := limiter.RecordFailure("203.0.113.11", max, lock); locked {
			t.Fatalf("成功登录清零后第 %d 次失败不应锁定", i+1)
		}
	}
	if locked := limiter.RecordFailure("203.0.113.11", max, lock); !locked {
		t.Fatal("清零后重新累计到上限应锁定")
	}
}

func TestLoginLimiterIsPerClientIP(t *testing.T) {
	limiter, _ := newTestLimiter(t)
	const max, lock = 2, 15 * time.Minute
	limiter.RecordFailure("203.0.113.10", max, lock)
	limiter.RecordFailure("203.0.113.10", max, lock)
	if _, locked := limiter.Check("203.0.113.10", max, lock); !locked {
		t.Fatal("203.0.113.10 应被锁定")
	}
	if _, locked := limiter.Check("203.0.113.11", max, lock); locked {
		t.Fatal("203.0.113.11 不应受 203.0.113.10 的失败影响")
	}
	if locked := limiter.RecordFailure("203.0.113.11", max, lock); locked {
		t.Fatal("203.0.113.11 的第一次失败不应锁定")
	}
}

func TestLoginLimiterExpiresUnlockedFailures(t *testing.T) {
	limiter, clock := newTestLimiter(t)
	const max, lock = 5, 15 * time.Minute
	limiter.RecordFailure("203.0.113.12", max, lock)
	clock.Advance(lock)
	if _, locked := limiter.Check("203.0.113.12", max, lock); locked {
		t.Fatal("计数窗口已过，不应锁定")
	}
	// 过期条目应被清理，之后重新累计。
	for i := 1; i <= max-1; i++ {
		if locked := limiter.RecordFailure("203.0.113.12", max, lock); locked {
			t.Fatalf("窗口过期后第 %d 次失败不应锁定", i)
		}
	}
	if _, exists := limiter.entries["203.0.113.12"]; !exists {
		t.Fatal("重新累计后应存在计数器")
	}
}

func TestLoginLimiterCapsEntries(t *testing.T) {
	limiter, _ := newTestLimiter(t)
	limiter.maxEntries = 3
	const max, lock = 5, 15 * time.Minute
	for _, name := range []string{"198.51.100.1", "198.51.100.2", "198.51.100.3", "198.51.100.4"} {
		limiter.RecordFailure(name, max, lock)
	}
	if len(limiter.entries) > 3 {
		t.Fatalf("条目数 = %d, want ≤ 3", len(limiter.entries))
	}
	if _, exists := limiter.entries["198.51.100.1"]; exists {
		t.Fatal("超出上限时应淘汰最早的条目")
	}
	for _, name := range []string{"198.51.100.2", "198.51.100.3", "198.51.100.4"} {
		if _, exists := limiter.entries[name]; !exists {
			t.Fatalf("新条目不应被误删：%s", name)
		}
	}
}

func TestLoginLimiterSweepsExpiredEntriesBeforeEvicting(t *testing.T) {
	limiter, clock := newTestLimiter(t)
	limiter.maxEntries = 2
	const max, lock = 5, time.Minute
	limiter.RecordFailure("stale-1", max, lock)
	limiter.RecordFailure("stale-2", max, lock)
	clock.Advance(lock)
	// 条目已满：先按过期时间清理，而不是淘汰仍有效的条目。
	limiter.RecordFailure("fresh", max, lock)
	if len(limiter.entries) != 1 {
		t.Fatalf("过期清理后条目数 = %d, want 1", len(limiter.entries))
	}
	if _, exists := limiter.entries["fresh"]; !exists {
		t.Fatal("新条目应保留")
	}
}

func TestLoginLimiterIgnoresInvalidArguments(t *testing.T) {
	limiter, _ := newTestLimiter(t)
	if _, locked := limiter.Check("", 5, time.Minute); locked {
		t.Fatal("空 key 不应锁定")
	}
	if locked := limiter.RecordFailure("", 5, time.Minute); locked {
		t.Fatal("空 key 不应记录")
	}
	if locked := limiter.RecordFailure("dave", 0, time.Minute); locked {
		t.Fatal("max<=0 不应锁定")
	}
	if locked := limiter.RecordFailure("dave", 5, 0); locked {
		t.Fatal("lock<=0 不应锁定")
	}
	limiter.ResetAll()
	if len(limiter.entries) != 0 {
		t.Fatal("ResetAll 应清空全部条目")
	}
}
