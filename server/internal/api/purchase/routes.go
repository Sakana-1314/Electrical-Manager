// Package purchase 是申购相关接口：申购计划（`/procurement/plans`）、周期性计划
// （`/procurement/plan-templates`）、申购记录同步（`/procurement/record-sync`）与申购记录
// （`/procurement/records`）。
package purchase

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// Register 注册申购模块全部路由（顺序与原 api/v1/__init__.py 一致）。
func Register(r *web.Router) {
	// 未编码物资 / 采购申请表 / 申购审批表导出是跨全部项目的全局导出，不按申购项目筛选
	// （未编码物资按全局状态查询，后两者按勾选的物料 id 查询）。
	u := r.Group("/procurement/plans", auth.SystemScope)
	u.GET("/export-uncoded", exportUncodedMaterials, auth.PurchaseReader)
	u.POST("/export-purchase-application", exportPurchaseApplication, auth.PurchaseReader)
	u.POST("/export-purchase-approval", exportPurchaseApproval, auth.PurchaseReader)

	m := r.Group("/procurement/plans", auth.OptionalProject)
	m.GET("", listMaterials, auth.PurchaseReader)
	m.GET("/filter-options", materialFilterOptions, auth.PurchaseReader)
	m.POST("", createMaterial, auth.PurchaseWriter)
	m.POST("/export-results", exportMaterialResults, auth.PurchaseReader)
	m.POST("/batch-move-to-record", batchMoveToRecord, auth.PurchaseWriter)
	m.PATCH("/batch", batchUpdateMaterials, auth.PurchaseWriter)
	m.GET("/{material_id}", materialDetail, auth.PurchaseReader)
	m.PATCH("/{material_id}", updateMaterial, auth.PurchaseWriter)
	m.DELETE("/{material_id}", deleteMaterial, auth.PurchaseWriter)
	m.POST("/{material_id}/move-to-record", moveToRecord, auth.PurchaseWriter)

	t := r.Group("/procurement/plan-templates")
	t.GET("", listTemplates, auth.PurchaseReader)
	t.GET("/filter-options", templateFilterOptions, auth.PurchaseReader)
	t.POST("", createTemplate, auth.PurchaseWriter)
	t.POST("/batch-generate", batchGeneratePurchasePlans, auth.RequireProject, auth.PurchaseWriter)
	t.GET("/{template_id}", templateDetail, auth.PurchaseReader)
	t.PATCH("/{template_id}", updateTemplate, auth.PurchaseWriter)
	t.DELETE("/{template_id}", deleteTemplate, auth.PurchaseWriter)
	t.POST("/{template_id}/generate", generatePurchasePlan, auth.RequireProject, auth.PurchaseWriter)

	s := r.Group("/procurement", auth.OptionalProject)
	s.GET("/record-sync/targets", syncTargets, auth.PurchaseWriter)
	s.POST("/record-sync/trace/{trace_no}", syncTrace, auth.PurchaseWriter)
	s.GET("/record-sync/order-targets", syncOrderTargets, auth.PurchaseWriter)
	s.POST("/record-sync/orders/{purchase_order_no}/apply", syncOrderApply, auth.PurchaseWriter)

	q := r.Group("/procurement", auth.OptionalProject)
	q.GET("/records", listPurchaseRecords, auth.PurchaseReader)
	q.GET("/records/filter-options", purchaseRecordFilterOptions, auth.PurchaseReader)
	q.POST("/records/export-results", exportPurchaseRecordResults, auth.PurchaseReader)
	q.PATCH("/records/batch", batchEditPurchaseRecords, auth.PurchaseWriter)
	q.GET("/records/{line_id}", purchaseRecordDetail, auth.PurchaseReader)
	q.POST("/records/{line_id}/restore-to-plan", restorePurchaseRecordToPlan, auth.PurchaseWriter)
	q.PATCH("/records/{line_id}", editPurchaseRecord, auth.PurchaseWriter)
	q.DELETE("/records/{line_id}", deletePurchaseRecord, auth.PurchaseWriter)

	registerTestHooks(r)
}
