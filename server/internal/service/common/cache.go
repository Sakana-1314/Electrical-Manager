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
func BumpPurchaseOptions(s *db.Session) {
	cache.BumpAfterCommit(s, PurchaseOptionsScope(0))
	if pid := s.ProjectIDOrZero(); pid > 0 {
		cache.BumpAfterCommit(s, PurchaseOptionsScope(pid))
	}
}
