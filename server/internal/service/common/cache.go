package common

import (
	"strconv"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/cache"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
)

// PurchaseOptionsScope 申购筛选项（计划 / 记录 / 模板）的缓存版本作用域。
func PurchaseOptionsScope(projectID int64) string {
	return cache.Scope("purchase", "options", strconv.FormatInt(projectID, 10))
}

// BumpPurchaseOptions 在业务事务提交后递增申购筛选项缓存版本。
// 所有项目视图共用全局版本号：系统上下文（项目 0）的写入也能同时失效各项目的筛选项缓存。
func BumpPurchaseOptions(s *db.Session) {
	cache.BumpAfterCommit(s, PurchaseOptionsScope(0))
}
