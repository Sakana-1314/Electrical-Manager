// Package dashboard 对应原 services/dashboard_service.py + repositories/dashboard_repository.py：工作台概览计数。
package dashboard

import (
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

// 在途申购只统计采购流转中的三个状态：已申购 / 已采购 / 部分入库。
// 不能写成 status <> '已入库'，否则已取消、已领用或任意错字状态都会被算在途。
var purchaseInProgressStatuses = []string{"已申购", "已采购", "部分入库"}

// todayRange 上海时区「今天」对应的 UTC 区间 [start, end)：stock_operation.occurred_at 按 UTC 无时区存储。
func todayRange(now time.Time) (time.Time, time.Time) {
	local := now.In(common.Shanghai)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, common.Shanghai).UTC()
	return start, start.Add(24 * time.Hour)
}

// Summary 对应 dashboard_summary：二级库 Pro 与二级库 Lite 同时计数，
// 前端按用户权限位选择展示哪些卡片（两种二级库没有运行模式，可能并存）。
//
// 所有计数合并成一条带标量子查询的语句：工作台每次进入都会调用，原来 4~5 次往返各扫一遍，
// 合并后一次往返完成，各子查询仍按 project_id 走各自索引。
func Summary(s *db.Session) (schema.DashboardSummaryRead, error) {
	var out schema.DashboardSummaryRead
	normal := domain.PurchasePlanStatus.ToDB(domain.PlanStatusNormal)
	start, end := todayRange(time.Now())
	inbound := domain.OperationType.ToDB(domain.OperationInbound)
	outbound := domain.OperationType.ToDB(domain.OperationOutbound)
	// 仓库 / 华星 / 二级库 Lite 是全局数据；申购计数也按全部项目汇总（工作台不属于申购模块）。
	query := "SELECT " +
		"(SELECT COUNT(id) FROM stock_material) AS stock_material_count, " +
		"(SELECT COUNT(id) FROM lite_inventory) AS lite_inventory_count, " +
		"(SELECT COUNT(m.id) FROM stock_material m JOIN stock_balance b ON m.id = b.stock_material_id JOIN stock_replenishment_policy p ON m.id = p.stock_material_id WHERE p.enabled = ? AND b.quantity <= p.minimum_qty) AS low_stock_count, " +
		"(SELECT COUNT(id) FROM purchase_material WHERE material_code IS NULL AND status = ?) AS uncoded_purchase_material_count, " +
		"(SELECT COUNT(id) FROM purchase_request_line) AS purchase_record_count, " +
		"(SELECT COUNT(pm.id) FROM purchase_material pm WHERE pm.status = ?) AS pending_purchase_plan_count, " +
		"(SELECT COUNT(id) FROM purchase_request_line WHERE status IN (?, ?, ?)) AS purchase_in_progress_count, " +
		"(SELECT COUNT(id) FROM stock_operation WHERE operation_type = ? AND reversal_of_id IS NULL AND occurred_at >= ? AND occurred_at < ?) AS today_inbound_count, " +
		"(SELECT COUNT(id) FROM stock_operation WHERE operation_type = ? AND reversal_of_id IS NULL AND occurred_at >= ? AND occurred_at < ?) AS today_outbound_count, " +
		"(SELECT COUNT(id) FROM ledger) AS ledger_item_count, " +
		"(SELECT COUNT(l.id) FROM ledger l WHERE EXISTS (SELECT 1 FROM ledger c WHERE c.parent_id = l.id)) AS ledger_parent_count, " +
		"(SELECT COUNT(l.id) FROM ledger l WHERE NOT EXISTS (SELECT 1 FROM ledger c WHERE c.parent_id = l.id)) AS ledger_leaf_count, " +
		"(SELECT COUNT(id) FROM ledger_tag) AS ledger_tag_count"
	args := []any{
		true,
		normal,
		normal,
		purchaseInProgressStatuses[0], purchaseInProgressStatuses[1], purchaseInProgressStatuses[2],
		inbound, start, end,
		outbound, start, end,
	}
	var row struct {
		StockMaterialCount           int64 `db:"stock_material_count"`
		LiteInventoryCount           int64 `db:"lite_inventory_count"`
		LowStockCount                int64 `db:"low_stock_count"`
		UncodedPurchaseMaterialCount int64 `db:"uncoded_purchase_material_count"`
		PurchaseRecordCount          int64 `db:"purchase_record_count"`
		PendingPurchasePlanCount     int64 `db:"pending_purchase_plan_count"`
		PurchaseInProgressCount      int64 `db:"purchase_in_progress_count"`
		TodayInboundCount            int64 `db:"today_inbound_count"`
		TodayOutboundCount           int64 `db:"today_outbound_count"`
		LedgerItemCount              int64 `db:"ledger_item_count"`
		LedgerParentCount            int64 `db:"ledger_parent_count"`
		LedgerLeafCount              int64 `db:"ledger_leaf_count"`
		LedgerTagCount               int64 `db:"ledger_tag_count"`
	}
	if err := s.Get(&row, query, args...); err != nil {
		return out, err
	}
	return schema.DashboardSummaryRead(row), nil
}
