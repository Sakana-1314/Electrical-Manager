package agent

import (
	"encoding/base64"
	"strconv"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

const (
	modulePurchaseKey = "purchase"
	modulePurchase    = "申购管理"

	defaultLimit = 10
	maxLimit     = 50
	maxPlanBatch = 200

	planStageUncoded = "uncoded"
	planStageReady   = "ready_to_transfer"
	planStageDefer   = "deferred"
	planStageArchive = "archived"
)

func todayDate() jtype.Date {
	return jtype.DateOf(time.Now().In(common.Shanghai))
}

// ---------------- 分页游标 ----------------

func encodeCursor(page int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte("page:" + strconv.FormatInt(page, 10)))
}

func parseCursor(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 1, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return 0, &ToolError{Code: "VALIDATION_ERROR", Message: "cursor 无效，请使用上一次返回的 next_cursor"}
	}
	text := string(data)
	n, err := strconv.ParseInt(strings.TrimPrefix(text, "page:"), 10, 64)
	if err != nil || !strings.HasPrefix(text, "page:") || n < 1 {
		return 0, &ToolError{Code: "VALIDATION_ERROR", Message: "cursor 无效，请使用上一次返回的 next_cursor"}
	}
	return n, nil
}

func paging(limit int64, cursor string) (page, size int64, err error) {
	page, err = parseCursor(cursor)
	if err != nil {
		return 0, 0, err
	}
	size = limit
	if size <= 0 {
		size = defaultLimit
	}
	if size > maxLimit {
		size = maxLimit
	}
	return page, size, nil
}

// ---------------- 申购计划视图 ----------------

type planStageInfo struct {
	Stage    string
	Label    string
	Blockers []string
}

func planStageOf(r schema.PurchaseMaterialRead) planStageInfo {
	switch r.Status {
	case domain.PlanStatusArchived:
		return planStageInfo{Stage: planStageArchive, Label: "已归档", Blockers: []string{"计划已归档"}}
	}
	if r.Status == domain.PlanStatusDeferred {
		return planStageInfo{Stage: planStageDefer, Label: "暂不申购", Blockers: []string{"计划状态为暂不申购"}}
	}
	if r.MaterialCode == nil || strings.TrimSpace(*r.MaterialCode) == "" {
		return planStageInfo{Stage: planStageUncoded, Label: "待编码", Blockers: []string{"缺少物料编码，不能转入申购记录"}}
	}
	return planStageInfo{Stage: planStageReady, Label: "可转记录", Blockers: []string{}}
}

func canUseTool(caller Caller, name string) bool {
	t := ToolByName(name)
	return t != nil && ToolAllowed(caller, t)
}

func planActions(r schema.PurchaseMaterialRead, caller Caller) []string {
	stage := planStageOf(r).Stage
	actions := []string{}
	if canUseTool(caller, "purchase_get_plan") {
		actions = append(actions, "purchase_get_plan")
	}
	if stage == planStageUncoded && canUseTool(caller, "purchase_lookup_material_code") {
		actions = append(actions, "purchase_lookup_material_code")
	}
	if stage != planStageArchive && canUseTool(caller, "purchase_update_plan") {
		actions = append(actions, "purchase_update_plan")
	}
	if stage == planStageReady && canUseTool(caller, "purchase_transfer_plans") {
		actions = append(actions, "purchase_transfer_plans")
	}
	return actions
}

func compactPlan(r schema.PurchaseMaterialRead, caller Caller) map[string]any {
	stage := planStageOf(r)
	out := map[string]any{
		"ref":               encodePlanRef(r.ID, caller.ProjectID),
		"version":           r.Version,
		"name":              r.Name,
		"model_spec":        r.ModelSpec,
		"unit_name":         r.UnitName,
		"planned_qty":       r.PlannedQty,
		"plan_date":         r.PlanDate,
		"status":            r.Status,
		"workflow_stage":    stage.Stage,
		"stage_label":       stage.Label,
		"blocking_reasons":  stage.Blockers,
		"available_actions": planActions(r, caller),
	}
	putStringPtr(out, "material_code", r.MaterialCode)
	putStringPtr(out, "category", r.Category)
	putString(out, "urgency", r.Urgency)
	putString(out, "demand_department", r.DemandDepartment)
	putString(out, "actual_demand_person", r.ActualDemandPerson)
	putString(out, "purchase_responsible", r.PurchaseResponsible)
	return out
}

func planDetail(r schema.PurchaseMaterialRead, caller Caller) map[string]any {
	out := compactPlan(r, caller)
	putString(out, "usage", r.Usage)
	putStringPtr(out, "subitem_no", r.SubitemNo)
	putStringPtr(out, "remark", r.Remark)
	out["image_count"] = len(r.Images)
	return out
}

// ---------------- 申购记录视图 ----------------

func recordActions(caller Caller) []string {
	actions := []string{}
	if canUseTool(caller, "purchase_get_record") {
		actions = append(actions, "purchase_get_record")
	}
	if canUseTool(caller, "purchase_update_record") {
		actions = append(actions, "purchase_update_record")
	}
	return actions
}

func compactRecord(r schema.PurchaseRecordRead, caller Caller) map[string]any {
	out := map[string]any{
		"ref":               encodeRecordRef(r.LineID, caller.ProjectID),
		"version":           r.Version,
		"material_name":     r.MaterialName,
		"model_spec":        r.ModelSpec,
		"unit_name":         r.UnitName,
		"purchase_qty":      r.PurchaseQty,
		"status":            r.Status,
		"available_actions": recordActions(caller),
	}
	putStringPtr(out, "purchase_order_no", r.PurchaseOrderNo)
	putStringPtr(out, "trace_no", r.TraceNo)
	putStringPtr(out, "contract_no", r.ContractNo)
	putStringPtr(out, "vessel_no", r.VesselNo)
	putStringPtr(out, "material_code", r.MaterialCode)
	putStringPtr(out, "category", r.Category)
	if r.PurchaseDate != nil {
		out["purchase_date"] = *r.PurchaseDate
	}
	putStringPtr(out, "salesperson", r.Salesperson)
	return out
}

func recordDetailMap(r schema.PurchaseRecordRead, caller Caller) map[string]any {
	out := compactRecord(r, caller)
	out["plan_date"] = r.PlanDate
	putString(out, "demand_department", r.DemandDepartment)
	putString(out, "actual_demand_person", r.ActualDemandPerson)
	putString(out, "purchase_responsible", r.PurchaseResponsible)
	putString(out, "usage", r.Usage)
	putStringPtr(out, "subitem_no", r.SubitemNo)
	putStringPtr(out, "plan_remark", r.PlanRemark)
	putStringPtr(out, "record_remark", r.RecordRemark)
	if r.UnitPrice != nil {
		out["unit_price"] = *r.UnitPrice
	}
	if r.ConsolidationDate != nil {
		out["consolidation_date"] = *r.ConsolidationDate
	}
	putStringPtr(out, "consolidation_port", r.ConsolidationPort)
	if r.SailingDate != nil {
		out["sailing_date"] = *r.SailingDate
	}
	if r.ContractSignDate != nil {
		out["contract_sign_date"] = *r.ContractSignDate
	}
	out["image_count"] = len(r.Images)
	return out
}

// ---------------- 小工具 ----------------

func putString(out map[string]any, key, value string) {
	if strings.TrimSpace(value) != "" {
		out[key] = value
	}
}

func putStringPtr(out map[string]any, key string, value *string) {
	if value != nil && strings.TrimSpace(*value) != "" {
		out[key] = *value
	}
}

func propArray(desc string, items map[string]any) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": items}
}

func outputObject(props map[string]any, required ...string) map[string]any {
	return jsonSchemaObject(props, required...)
}

func compactPlanSchema() map[string]any {
	return jsonSchemaObject(map[string]any{
		"ref":               propString(refDesc),
		"version":           propInt("乐观锁版本号（编辑时使用）"),
		"name":              propString("物资名称"),
		"model_spec":        propString("型号规格"),
		"material_code":     propString("物料编码（待编码计划没有该字段）"),
		"category":          propString("物资类别"),
		"urgency":           propString("紧急程度"),
		"demand_department": propString("需求部门"),
		"unit_name":         propString("计量单位"),
		"planned_qty":       propString("计划数量"),
		"plan_date":         propString("需求日期"),
		"status":            propString("状态值：正常 / 暂不申购 / 已归档"),
		"workflow_stage": propEnum("流程阶段", planStageUncoded, planStageReady,
			planStageDefer, planStageArchive),
		"stage_label":          propString("流程阶段中文说明"),
		"blocking_reasons":     propStringArray("当前不能继续流转的原因（空数组表示可转记录）"),
		"available_actions":    propStringArray("当前账号可对此计划调用的工具名"),
		"actual_demand_person": propString("提报员工"),
		"purchase_responsible": propString("实际需求人"),
	}, "ref", "version", "name", "workflow_stage", "available_actions")
}

func detailPlanSchema() map[string]any {
	props := compactPlanSchema()["properties"].(map[string]any)
	props["usage"] = propString("用途")
	props["subitem_no"] = propString("子项号")
	props["remark"] = propString("备注")
	props["image_count"] = propInt("图片数量（不返回图片内容）")
	return outputObject(props, "ref", "version", "name", "workflow_stage", "available_actions")
}

func compactRecordSchema() map[string]any {
	return jsonSchemaObject(map[string]any{
		"ref":               propString(refDesc),
		"version":           propInt("乐观锁版本号（编辑记录时使用）"),
		"purchase_order_no": propString("采购单号"),
		"trace_no":          propString("追溯号"),
		"contract_no":       propString("合同号"),
		"vessel_no":         propString("船号"),
		"material_name":     propString("物资名称"),
		"model_spec":        propString("型号规格"),
		"material_code":     propString("物料编码"),
		"category":          propString("物资类别"),
		"unit_name":         propString("计量单位"),
		"purchase_qty":      propString("申购数量"),
		"purchase_date":     propString("采购日期"),
		"status":            propString("申购状态，如 已申购 / 已采购 / 部分入库 / 已入库"),
		"salesperson":       propString("业务员"),
		"available_actions": propStringArray("当前账号可对此记录调用的工具名"),
	}, "version", "material_name", "status", "available_actions")
}

func detailRecordSchema() map[string]any {
	props := compactRecordSchema()["properties"].(map[string]any)
	for k, v := range map[string]any{
		"plan_date":            propString("计划日期快照"),
		"demand_department":    propString("需求部门快照"),
		"actual_demand_person": propString("提报员工快照"),
		"purchase_responsible": propString("实际需求人快照"),
		"usage":                propString("用途"),
		"subitem_no":           propString("子项号"),
		"plan_remark":          propString("计划备注"),
		"record_remark":        propString("记录备注"),
		"unit_price":           propString("单价"),
		"consolidation_date":   propString("集港日期"),
		"consolidation_port":   propString("集港港口"),
		"sailing_date":         propString("开船日期"),
		"contract_sign_date":   propString("合同签订日期"),
		"image_count":          propInt("图片数量（不返回图片内容）"),
	} {
		props[k] = v
	}
	return outputObject(props, "ref", "version", "material_name", "status", "available_actions")
}

func compactTemplateSchema() map[string]any {
	return jsonSchemaObject(map[string]any{
		"name":              propString("物资名称"),
		"model_spec":        propString("型号规格"),
		"unit_name":         propString("计量单位"),
		"planned_qty":       propString("计划数量"),
		"material_code":     propString("物料编码"),
		"category":          propString("物资类别"),
		"urgency":           propString("紧急程度"),
		"demand_department": propString("需求部门"),
		"usage":             propString("用途"),
	}, "name", "model_spec", "unit_name", "planned_qty")
}

func paginationProps(extra map[string]any) map[string]any {
	out := map[string]any{
		"limit":  map[string]any{"type": "integer", "description": "每页条数，缺省 10，上限 50", "minimum": 1, "maximum": maxLimit},
		"cursor": propString("翻页游标，传上一次返回的 next_cursor；首次查询省略"),
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func listOutputSchema(itemSchema map[string]any, desc string) map[string]any {
	return outputObject(map[string]any{
		"items":       propArray(desc, itemSchema),
		"total":       propInt("总条数"),
		"limit":       propInt("本次返回上限"),
		"has_more":    propBool("是否还有下一页"),
		"next_cursor": propString("下一页游标；仅在 has_more=true 时返回"),
	}, "items", "total", "has_more")
}

// ---------------- 注册 ----------------

func purchaseTools() []*Tool {
	p := propString
	return []*Tool{
		{
			Name: "purchase_get_workbench", Title: "申购工作台概览",
			Description: "推荐作为第一步调用：返回当前用户 / 当前申购项目上下文、审核可用的操作权限、申购计划各阶段数量" +
				"（待编码 / 可转记录 / 暂不申购）、关注事项示例与推荐的下一步工具调用。" +
				"回答“现在有什么要处理”“还有哪些未编码/可转记录”前先调用本工具。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true,
			ReadOnly: true, Idempotent: true,
			InputSchema: jsonSchemaObject(map[string]any{}),
			OutputSchema: outputObject(map[string]any{
				"context":        map[string]any{"type": "object", "description": "当前用户、当前项目与可写权限"},
				"summary":        p("当前项目待办概况摘要"),
				"counts":         map[string]any{"type": "object", "description": "各阶段计划数量与申购记录总数"},
				"attention":      propArray("需要关注的待办项（附待编码/可转记录示例）", map[string]any{"type": "object"}),
				"options":        map[string]any{"type": "object", "description": "状态与可选值说明"},
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "context", "summary", "counts", "attention"),
			handler: purchaseGetWorkbench,
		},
		{
			Name: "purchase_search_plans", Title: "按阶段查询申购计划",
			Description: "按业务意图查询申购计划。bucket 缺省 active（正常）：" +
				"uncoded=待编码（正常且无物料编码）；ready_to_transfer=可转记录（正常且已编码）；" +
				"deferred=暂不申购；archived=已归档（仅管理员）；all=全部可见状态。" +
				"query 可搜物资名称、型号、编码、提报人、用途等；category 精确匹配类别。" +
				"返回精简列表（含 ref、workflow_stage、blocking_reasons、available_actions、version）与游标分页；" +
				"结果不返回内部 id，后续查看详情 / 修改 / 转入时原样传回条目中的 ref；" +
				"不要用本工具翻页做统计，数量请看 purchase_get_workbench。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true,
			ReadOnly: true, Idempotent: true,
			InputSchema: jsonSchemaObject(paginationProps(map[string]any{
				"query": p("物资名称、型号、物料编码、提报人、用途等模糊匹配"),
				"bucket": propEnum("业务阶段筛选，缺省 active",
					"active", planStageUncoded, planStageReady, planStageDefer, planStageArchive, "all"),
				"category": p("物资类别精确匹配"),
			})),
			OutputSchema: outputObject(map[string]any{
				"summary":        p("结果摘要（含当前 bucket 与总条数）"),
				"bucket":         p("本次使用的业务阶段"),
				"items":          propArray("申购计划精简列表", compactPlanSchema()),
				"total":          propInt("总条数"),
				"limit":          propInt("本次返回上限"),
				"has_more":       propBool("是否还有下一页"),
				"next_cursor":    p("下一页游标"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "summary", "bucket", "items", "total", "has_more"),
			handler: purchaseSearchPlans,
		},
		{
			Name: "purchase_get_plan", Title: "查看申购计划详情",
			Description: "查看一条申购计划详情、当前流程阶段、阻塞原因与可执行动作。工具不接受数据库内部 id：" +
				"传 ref（查询 / 详情结果中的限时签名引用，原样传回，有效期约 30 分钟）精确查看，" +
				"或传 query（名称 / 型号 / 编码等）模糊查找：匹配唯一时返回详情，匹配多条时返回 PLAN_AMBIGUOUS 和带 ref 的候选，" +
				"选定目标后用其 ref 重试。ref 被修改或不属于当前项目返回 REF_INVALID，过期返回 REF_EXPIRED，重新查询即可获取新 ref。" +
				"修改计划前用本工具或查询结果获取最新 version。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true,
			ReadOnly: true, Idempotent: true,
			InputSchema: anyOfRequired(map[string]any{
				"ref":   propString("申购计划的限时签名引用（与 query 二选一，原样传回，不要修改）"),
				"query": p("按名称 / 型号 / 物料编码 / 提报人 / 用途等模糊查找（与 ref 二选一）"),
			}, "ref", "query"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailPlanSchema(),
				"summary":        p("结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "item"),
			handler: purchaseGetPlan,
		},
		{
			Name: "purchase_lookup_material_code", Title: "查找物料编码",
			Description: "按物料编码、名称或型号在物料编码库中查找候选并给出匹配理由，用于给申购计划补物料编码前确认。" +
				"返回结果按匹配度排序并包含 exact_match / match_reason；没有结果时返回空列表和调整建议。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true,
			ReadOnly: true, Idempotent: true,
			InputSchema: jsonSchemaObject(map[string]any{
				"query": p("物料编码、名称或型号，建议直接使用计划中的物资名称 + 型号"),
				"limit": map[string]any{"type": "integer", "description": "最多返回条数，缺省 5，上限 20", "minimum": 1, "maximum": 20},
			}, "query"),
			OutputSchema: outputObject(map[string]any{
				"query":   p("查询词"),
				"summary": p("匹配结果摘要"),
				"items": propArray("按匹配度排序的编码候选", jsonSchemaObject(map[string]any{
					"material_code": p("物料编码"),
					"name":          p("物料名称"),
					"model_spec":    p("型号规格"),
					"unit_name":     p("记账单位"),
					"exact_match":   propBool("是否完全匹配"),
					"match_reason":  p("匹配理由"),
				}, "material_code", "exact_match", "match_reason")),
				"total":          propInt("匹配总数（最多统计到候选上限）"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "query", "summary", "items"),
			handler: purchaseLookupMaterialCode,
		},
		{
			Name: "purchase_create_plan", Title: "新增申购计划",
			Description: "新增一条申购计划。plan_date 缺省今天，status 缺省「正常」，urgency 缺省「正常」，" +
				"demand_department 缺省「HXNI 检修维护部」。仅在用户明确要求创建时调用；缺少 name / model_spec / " +
				"unit_name / planned_qty / usage 时先追问。返回新计划详情与下一步建议。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:write", RequiresProject: true,
			InputSchema: jsonSchemaObject(map[string]any{
				"name":                 p("物资名称（必须）"),
				"model_spec":           p("型号规格（必须）"),
				"unit_name":            p("计量单位（必须）"),
				"planned_qty":          propDecimal("计划数量，必须大于 0，最多 1 位小数"),
				"usage":                p("用途（必须）"),
				"plan_date":            map[string]any{"type": "string", "format": "date", "description": "需求日期，缺省今天"},
				"material_code":        p("物料编码，可空；不确定时先用 purchase_lookup_material_code 确认"),
				"category":             p("物资类别"),
				"urgency":              propEnum("紧急程度，缺省「正常」", "正常", "紧急", "非常紧急"),
				"demand_department":    p("需求部门，缺省「HXNI 检修维护部」"),
				"actual_demand_person": p("提报员工"),
				"purchase_responsible": p("实际需求人"),
				"subitem_no":           p("子项号"),
				"remark":               p("备注"),
				"status":               propEnum("状态，缺省「正常」", "正常", "暂不申购", "已归档"),
			}, "name", "model_spec", "unit_name", "planned_qty", "usage"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailPlanSchema(),
				"summary":        p("创建结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "item", "summary"),
			handler: purchaseCreatePlan,
		},
		{
			Name: "purchase_update_plan", Title: "编辑申购计划",
			Description: "按 ref 与最新 version 修改一条申购计划，只传需要修改的字段（乐观锁）。" +
				"ref 来自最近一次查询 / 详情结果，需原样传回（不要修改）；被篡改、跨类型或跨项目返回 REF_INVALID，过期返回 REF_EXPIRED，重新查询获取新 ref 即可。" +
				"version 必须来自最近一次查询 / 详情结果；版本冲突时返回 VERSION_CONFLICT 与 current_version，" +
				"先重新查看最新计划再决定是否重试。仅在用户明确要求修改时调用。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:write", RequiresProject: true,
			InputSchema: jsonSchemaObject(map[string]any{
				"ref":                  propString("申购计划的限时签名引用（来自查询 / 详情结果，原样传回，不要修改）"),
				"version":              propInt("最近查询 / 详情返回的版本号（乐观锁）"),
				"plan_date":            map[string]any{"type": "string", "format": "date", "description": "需求日期"},
				"material_code":        p("物料编码，传空串清空"),
				"category":             p("物资类别，传空串清空"),
				"urgency":              propEnum("紧急程度", "正常", "紧急", "非常紧急"),
				"demand_department":    p("需求部门"),
				"name":                 p("物资名称"),
				"model_spec":           p("型号规格"),
				"unit_name":            p("计量单位"),
				"actual_demand_person": p("提报员工"),
				"purchase_responsible": p("实际需求人"),
				"planned_qty":          propDecimal("计划数量"),
				"usage":                p("用途"),
				"subitem_no":           p("子项号"),
				"remark":               p("备注"),
				"status":               propEnum("状态", "正常", "暂不申购", "已归档"),
			}, "ref", "version"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailPlanSchema(),
				"changed_fields": propStringArray("本次实际修改的字段"),
				"summary":        p("更新结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "item", "changed_fields", "summary"),
			handler: purchaseUpdatePlan,
		},
		{
			Name: "purchase_transfer_plans", Title: "转入申购记录",
			Description: "把 1~200 条状态正常、已编码的申购计划转入申购记录（生成申购单与记录行）。" +
				"refs 是申购计划的限时签名引用列表（来自查询 / 详情结果，原样传回，不要修改；篡改或跨项目返回 REF_INVALID，过期返回 REF_EXPIRED）。" +
				"建议先用 dry_run=true 预检：逐条返回 ready 与 blocked（缺编码、状态不可转入、引用对应计划已不存在等），不写库；" +
				"确认后用 dry_run=false 执行。存在任何阻塞项时整批不执行，错误详情包含 blocked 与修复建议。" +
				"purchase_date 缺省今天，status 缺省「已申购」。仅在用户明确要求转入时执行。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:write", RequiresProject: true,
			InputSchema: jsonSchemaObject(map[string]any{
				"refs": map[string]any{"type": "array", "minItems": 1, "maxItems": maxPlanBatch,
					"description": "要转入的申购计划 ref 列表（来自查询 / 详情结果，原样传回，不要修改）",
					"items":       propString(refDesc)},
				"dry_run":            propBool("为 true 时只做预检不写库，缺省 false"),
				"purchase_date":      map[string]any{"type": "string", "format": "date", "description": "采购日期，缺省今天"},
				"purchase_order_no":  p("采购单号，缺省自动生成「申购 YYYY/M/D」"),
				"trace_no":           p("追溯号"),
				"contract_no":        p("合同号"),
				"vessel_no":          p("船号"),
				"consolidation_date": map[string]any{"type": "string", "format": "date", "description": "集港日期"},
				"consolidation_port": p("集港港口"),
				"sailing_date":       map[string]any{"type": "string", "format": "date", "description": "开船日期"},
				"contract_sign_date": map[string]any{"type": "string", "format": "date", "description": "合同签订日期"},
				"salesperson":        p("业务员"),
				"status":             p("申购状态，缺省「已申购」"),
				"record_remark":      p("记录备注"),
			}, "refs"),
			OutputSchema: outputObject(map[string]any{
				"dry_run":        propBool("是否仅预检"),
				"can_execute":    propBool("当前是否全部可执行"),
				"summary":        p("预检或执行结果摘要"),
				"ready":          propArray("可转入的计划精简列表", compactPlanSchema()),
				"blocked":        propArray("被阻塞的计划及原因", map[string]any{"type": "object"}),
				"records":        propArray("执行成功后生成的申购记录精简列表", compactRecordSchema()),
				"count":          propInt("执行成功生成的记录行数"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "dry_run", "summary"),
			handler: purchaseTransferPlans,
		},
		{
			Name: "purchase_search_records", Title: "查询申购记录",
			Description: "按关键字或状态查询申购记录（采购进度）。query 跨采购单号、追溯号、合同号、物资名称、" +
				"型号、编码、业务员等匹配；status 精确匹配申购状态（如 已申购 / 已采购 / 部分入库 / 已入库）。" +
				"返回精简记录与游标分页；结果不返回内部 id，后续查看详情 / 修改时原样传回条目的 ref；" +
				"需要完整字段时再调用 purchase_get_record。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true,
			ReadOnly: true, Idempotent: true,
			InputSchema: jsonSchemaObject(paginationProps(map[string]any{
				"query":  p("采购单号、追溯号、合同号、物资名称、型号、编码、业务员等模糊匹配"),
				"status": p("申购状态精确匹配，如 已申购 / 已采购 / 部分入库 / 已入库"),
			})),
			OutputSchema: outputObject(map[string]any{
				"summary":        p("结果摘要"),
				"items":          propArray("申购记录精简列表", compactRecordSchema()),
				"total":          propInt("总条数"),
				"limit":          propInt("本次返回上限"),
				"has_more":       propBool("是否还有下一页"),
				"next_cursor":    p("下一页游标"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "summary", "items", "total", "has_more"),
			handler: purchaseSearchRecords,
		},
		{
			Name: "purchase_get_record", Title: "查看申购记录详情",
			Description: "查看一条申购记录详情（含快照、采购与到货信息、可执行动作与最新 version）。工具不接受数据库内部 id：" +
				"传 ref（查询 / 详情结果中的限时签名引用，原样传回，有效期约 30 分钟）精确查看，" +
				"或传 query（采购单号 / 追溯号 / 物资名称等）模糊查找：匹配唯一时返回详情，" +
				"匹配多条时返回 RECORD_AMBIGUOUS 和带 ref 的候选，选定目标后用其 ref 重试。ref 被修改或类型 / 项目不匹配返回 REF_INVALID，过期返回 REF_EXPIRED。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true,
			ReadOnly: true, Idempotent: true,
			InputSchema: anyOfRequired(map[string]any{
				"ref":   propString("申购记录的限时签名引用（与 query 二选一，原样传回，不要修改）"),
				"query": p("采购单号、追溯号、物资名称等模糊查找（与 ref 二选一）"),
			}, "ref", "query"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailRecordSchema(),
				"summary":        p("结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "item"),
			handler: purchaseGetRecord,
		},
		{
			Name: "purchase_update_record", Title: "编辑申购记录",
			Description: "按 ref 与最新 version 修改一条申购记录，只传需要修改的字段（乐观锁）。" +
				"ref 来自最近一次查询 / 详情结果，需原样传回（不要修改）；被篡改、类型 / 项目不匹配返回 REF_INVALID，过期返回 REF_EXPIRED。" +
				"version 来自最近一次查询 / 详情；版本冲突时返回 VERSION_CONFLICT 与 current_version。" +
				"仅在用户明确要求修改记录时调用。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:write", RequiresProject: true,
			InputSchema: jsonSchemaObject(map[string]any{
				"ref":                  propString("申购记录的限时签名引用（来自查询 / 详情结果，原样传回，不要修改）"),
				"version":              propInt("最近查询 / 详情返回的版本号（乐观锁）"),
				"status":               p("申购状态，如 已申购 / 已采购 / 部分入库 / 已入库"),
				"purchase_date":        map[string]any{"type": "string", "format": "date", "description": "采购日期"},
				"purchase_order_no":    p("采购单号，传空串清空"),
				"trace_no":             p("追溯号"),
				"contract_no":          p("合同号"),
				"vessel_no":            p("船号"),
				"consolidation_date":   map[string]any{"type": "string", "format": "date", "description": "集港日期"},
				"consolidation_port":   p("集港港口"),
				"sailing_date":         map[string]any{"type": "string", "format": "date", "description": "开船日期"},
				"contract_sign_date":   map[string]any{"type": "string", "format": "date", "description": "合同签订日期"},
				"unit_price":           propDecimal("单价"),
				"salesperson":          p("业务员"),
				"actual_demand_person": p("提报员工"),
				"purchase_responsible": p("实际需求人"),
				"subitem_no":           p("子项号"),
				"record_remark":        p("记录备注"),
			}, "ref", "version"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailRecordSchema(),
				"changed_fields": propStringArray("本次实际修改的字段"),
				"summary":        p("更新结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "item", "changed_fields", "summary"),
			handler: purchaseUpdateRecord,
		},
		{
			Name: "purchase_search_templates", Title: "查询周期性计划模板",
			Description: "按关键字与物资类别查询周期性申购计划模板，用于复用历史常用物资信息。返回精简模板列表与游标分页。",
			Module:      modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true,
			ReadOnly: true, Idempotent: true,
			InputSchema: jsonSchemaObject(paginationProps(map[string]any{
				"query":    p("物资名称、型号、物料编码等模糊匹配"),
				"category": p("物资类别精确匹配"),
			})),
			OutputSchema: outputObject(map[string]any{
				"summary":        p("结果摘要"),
				"items":          propArray("周期性计划模板列表", compactTemplateSchema()),
				"total":          propInt("总条数"),
				"limit":          propInt("本次返回上限"),
				"has_more":       propBool("是否还有下一页"),
				"next_cursor":    p("下一页游标"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "summary", "items", "total", "has_more"),
			handler: purchaseSearchTemplates,
		},
	}
}
