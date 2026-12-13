package domain

// 领域事件目录：事件值、展示名、所属模块与说明。
//
// 生产者在业务事务内写 domain_event（events.Publish），后台 dispatcher 认领后交给订阅者
// （环境变量 Webhook、管理端自定义推送）。管理端「自定义推送」按这里的目录勾选事件。
type EventDefinition struct {
	Key         string
	Label       string
	Module      string
	Description string
}

const (
	EventPurchasePlanCreated   = "purchase.plan.created"
	EventPurchasePlanUpdated   = "purchase.plan.updated"
	EventPurchaseRecordCreated = "purchase.record.created"
	EventHazardCreated         = "hazard.created"
	EventHazardUpdated         = "hazard.updated"
	EventLedgerItemCreated     = "ledger.item.created"
	EventLedgerItemUpdated     = "ledger.item.updated"
	EventWorkTaskCreated       = "work.task.created"
	EventWorkTaskUpdated       = "work.task.updated"
	EventUserCreated           = "user.created"
	EventUserMerged            = "user.merged"
)

// EventCatalog 按模块分组列出可订阅事件（顺序即管理端勾选列表顺序）。
var EventCatalog = []EventDefinition{
	{EventStockInboundCreated, "二级库入库", "二级库", "新建入库单据后触发"},
	{EventStockOutboundCreated, "二级库出库", "二级库", "新建出库单据后触发"},
	{EventMiniProgramUserBound, "小程序用户绑定", "用户", "小程序首次注册并绑定三方账号后触发"},
	{EventUserCreated, "用户创建", "用户", "管理端新建用户后触发"},
	{EventUserMerged, "用户合并", "用户", "合并用户并转移三方账号后触发"},
	{EventPurchasePlanCreated, "申购计划创建", "申购", "新建申购计划后触发"},
	{EventPurchasePlanUpdated, "申购计划更新", "申购", "申购计划字段或状态变化后触发"},
	{EventPurchaseRecordCreated, "申购记录创建", "申购", "计划转入申购记录后触发"},
	{EventHazardCreated, "隐患登记", "隐患", "新建隐患后触发"},
	{EventHazardUpdated, "隐患状态更新", "隐患", "隐患整改状态或内容变化后触发"},
	{EventLedgerItemCreated, "台账建档", "台账", "新建台账记录后触发"},
	{EventLedgerItemUpdated, "台账更新", "台账", "台账记录内容或图片变化后触发"},
	{EventWorkTaskCreated, "工作任务创建", "工作管理", "新建工作任务后触发"},
	{EventWorkTaskUpdated, "工作任务更新", "工作管理", "任务状态或内容变化后触发"},
}

// EventDefinitionByKey 按事件值查目录项。
func EventDefinitionByKey(key string) (EventDefinition, bool) {
	for _, def := range EventCatalog {
		if def.Key == key {
			return def, true
		}
	}
	return EventDefinition{}, false
}
