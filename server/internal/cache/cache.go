// Package cache 是 Redis 读缓存的薄封装：按「作用域 + 版本号」缓存 JSON，写后递增版本号失效。
//
// 适用：低频变化、重复读取的只读数据（筛选项、字典、标签树、项目与高级设置）。
// 不适用：余额、权限判定、按用户筛选的列表等强一致数据——这些不进缓存。
//
// Redis 不可用时全部 fail-open：直接执行 loader，不影响业务。
package cache

import (
	"context"
	"encoding/json"
	"log/slog"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

// DefaultTTL 是未显式指定时的缓存时长。
const DefaultTTL = 5 * time.Minute

var group singleflight.Group

// Scope 把作用域片段拼成 key（如 Scope("hazard", "options", "1")）。
func Scope(parts ...string) string {
	return strings.Join(parts, ":")
}

func versionKey(scope string) string { return redisx.Key("cache", "ver", scope) }

func dataKey(version, scope string) string {
	return redisx.Key("cache", "v"+version, scope)
}

// GetOrLoad 读取缓存；未命中时执行 loader 并写回。loader 报错不会写缓存。
func GetOrLoad[T any](ctx context.Context, scope string, ttl time.Duration, load func(context.Context) (T, error)) (T, error) {
	return GetOrLoadVersioned(ctx, scope, scope, ttl, load)
}

// GetOrLoadVersioned 与 GetOrLoad 相同，但数据键与版本键分开：
// 同一组筛选项的不同参数变体共用一个版本号，写操作只需递增一次版本即可全部失效。
func GetOrLoadVersioned[T any](ctx context.Context, scope, versionScope string, ttl time.Duration, load func(context.Context) (T, error)) (T, error) {
	var zero T
	if !redisx.Ready() {
		return load(ctx)
	}
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	if value, ok := get[T](ctx, scope, versionScope); ok {
		return value, nil
	}
	value, err, _ := group.Do(scope, func() (any, error) {
		// 双重检查：等待锁期间别的请求可能已经回填。
		if value, ok := get[T](ctx, scope, versionScope); ok {
			return value, nil
		}
		out, err := load(ctx)
		if err != nil {
			return nil, err
		}
		set(ctx, scope, versionScope, out, ttl)
		return out, nil
	})
	if err != nil {
		return zero, err
	}
	out, _ := value.(T)
	return out, nil
}

// get 读取当前版本下的缓存；任何 Redis / 反序列化问题都按未命中处理（fail-open）。
func get[T any](ctx context.Context, scope, versionScope string) (T, bool) {
	var zero T
	version, ok := currentVersion(ctx, versionScope)
	if !ok {
		return zero, false
	}
	raw, found, err := redisx.Default.Get(ctx, dataKey(version, scope))
	if err != nil || !found {
		return zero, false
	}
	var out T
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return zero, false
	}
	return out, true
}

// set 写入当前版本下的缓存；失败只记日志。
func set[T any](ctx context.Context, scope, versionScope string, value T, ttl time.Duration) {
	version, ok := currentVersion(ctx, versionScope)
	if !ok {
		return
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return
	}
	// TTL 加 0~20% 抖动：避免同一批 key 同时过期后一起回源。
	jitter := time.Duration(rand.Int63n(int64(ttl)/5 + 1))
	if err := redisx.Default.Set(ctx, dataKey(version, scope), string(raw), ttl+jitter); err != nil {
		slog.Warn("cache set failed", "scope", scope, "error", err)
	}
}

// currentVersion 读取作用域版本号；键不存在时用 INCR 初始化为 1。
func currentVersion(ctx context.Context, scope string) (string, bool) {
	raw, found, err := redisx.Default.Get(ctx, versionKey(scope))
	if err != nil {
		return "", false
	}
	if found {
		return raw, true
	}
	version, err := redisx.Default.RDB().Incr(ctx, versionKey(scope)).Result()
	if err != nil {
		return "", false
	}
	return strconv.FormatInt(version, 10), true
}

// Bump 递增作用域版本号：旧版本的数据键自然过期，不再被读取。
func Bump(ctx context.Context, scope string) error {
	if !redisx.Ready() {
		return nil
	}
	if err := redisx.Default.RDB().Incr(ctx, versionKey(scope)).Err(); err != nil {
		slog.Warn("cache invalidate failed", "scope", scope, "error", err)
		return err
	}
	return nil
}

// BumpAfterCommit 在事务提交后、写响应前递增版本号：保证「写完立刻读」不会读到旧缓存。
// Redis 很慢时最多等 1 秒，超时只记日志，不阻断响应。
func BumpAfterCommit(s *db.Session, scope string) {
	if !redisx.Ready() {
		return
	}
	s.AfterCommit(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(s.Ctx()), time.Second)
		defer cancel()
		_ = Bump(ctx, scope)
	})
}
