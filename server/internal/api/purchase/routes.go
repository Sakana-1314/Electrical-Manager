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
	// 未编码物资 / WMS 申购表 / 申购评审表导出是跨全部项目的全局导出，不按申购项目筛选
	// （未编码物资按全局状态查询，后两者按勾选的物料 id 查询）。
	u := r.Group("/procurement/plans", auth.SystemScope)
	u.GET("/export-uncoded", exportUncodedMaterials, auth.PurchaseReader)
	u.POST("/export-purchase-application", exportPurchaseApplication, auth.PurchaseReader)
	u.POST("/export-purchase-approval", exportPurchaseApproval, auth.PurchaseReader)

	m := r.Group("/procurement/plans")
	m.GET("", listMaterials, auth.PurchaseReader, auth.OptionalProject)
	m.GET("/filter-options", materialFilterOptions, auth.PurchaseReader, auth.OptionalProject)
	m.POST("", createMaterial, auth.PurchaseWriter, auth.OptionalProject)
	m.POST("/export-results", exportMaterialResults, auth.PurchaseReader, auth.OptionalProject)
	m.POST("/batch-move-to-record", batchMoveToRecord, auth.PurchaseWriter, auth.OptionalProject)
	m.POST("/copy", copyMaterials, auth.PurchaseWriter, auth.OptionalProject)
	m.PATCH("/batch", batchUpdateMaterials, auth.PurchaseWriter, auth.OptionalProject)
	m.PATCH("/order", reorderMaterials, auth.PurchaseWriter, auth.OptionalProject)
	m.GET("/{material_id}", materialDetail, auth.PurchaseReader, auth.OptionalProject)
	m.GET("/{material_id}/share-image", materialShareImage, auth.PurchaseReader, auth.OptionalProject)
	m.PATCH("/{material_id}", updateMaterial, auth.PurchaseWriter, auth.OptionalProject)
	m.DELETE("/{material_id}", deleteMaterial, auth.PurchaseWriter, auth.OptionalProject)
	m.POST("/{material_id}/move-to-record", moveToRecord, auth.PurchaseWriter, auth.OptionalProject)

	t := r.Group("/procurement/plan-templates")
	t.GET("", listTemplates, auth.PurchaseReader)
	t.GET("/filter-options", templateFilterOptions, auth.PurchaseReader)
	t.POST("", createTemplate, auth.PurchaseWriter)
	t.POST("/batch-generate", batchGeneratePurchasePlans, auth.PurchaseWriter, auth.RequireProject)
	t.GET("/{template_id}", templateDetail, auth.PurchaseReader)
	t.PATCH("/{template_id}", updateTemplate, auth.PurchaseWriter)
	t.DELETE("/{template_id}", deleteTemplate, auth.PurchaseWriter)
	t.POST("/{template_id}/generate", generatePurchasePlan, auth.PurchaseWriter, auth.RequireProject)

	s := r.Group("/procurement")
	s.GET("/record-sync/targets", syncTargets, auth.PurchaseWriter, auth.OptionalProject)
	s.POST("/record-sync/trace/{trace_no}", syncTrace, auth.PurchaseWriter, auth.OptionalProject)
	s.GET("/record-sync/order-targets", syncOrderTargets, auth.PurchaseWriter, auth.OptionalProject)
	s.POST("/record-sync/orders/{purchase_order_no}/apply", syncOrderApply, auth.PurchaseWriter, auth.OptionalProject)

	q := r.Group("/procurement")
	q.GET("/records", listPurchaseRecords, auth.PurchaseReader, auth.OptionalProject)
	q.GET("/records/filter-options", purchaseRecordFilterOptions, auth.PurchaseReader, auth.OptionalProject)
	q.POST("/records/export-results", exportPurchaseRecordResults, auth.PurchaseReader, auth.OptionalProject)
	q.PATCH("/records/batch", batchEditPurchaseRecords, auth.PurchaseWriter, auth.OptionalProject)
	q.PATCH("/records/order", reorderPurchaseRecords, auth.PurchaseWriter, auth.OptionalProject)
	q.GET("/records/{line_id}", purchaseRecordDetail, auth.PurchaseReader, auth.OptionalProject)
	q.GET("/records/{line_id}/share-image", purchaseRecordShareImage, auth.PurchaseReader, auth.OptionalProject)
	q.POST("/records/{line_id}/restore-to-plan", restorePurchaseRecordToPlan, auth.PurchaseWriter, auth.OptionalProject)
	q.PATCH("/records/{line_id}", editPurchaseRecord, auth.PurchaseWriter, auth.OptionalProject)
	q.DELETE("/records/{line_id}", deletePurchaseRecord, auth.PurchaseWriter, auth.OptionalProject)

	registerTestHooks(r)
}
