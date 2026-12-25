package agent

import (
	"fmt"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/material"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/purchaserequest"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// 工具面向大模型，不返回也不接受数据库内部 id：
// 模型用人类可读的业务字段（名称 + 型号、物料编码、采购单号、追溯号等）描述目标，
// 服务端按精确匹配解析；匹配多条时返回候选，由模型补充业务字段后再定位。

const ambiguityCandidateLimit = 6

// planSelector 是用业务字段定位一条申购计划的条件。
type planSelector struct {
	Name                *string        `json:"name" v:"min=1,max=128"`
	ModelSpec           *string        `json:"model_spec" v:"min=1,max=255"`
	MaterialCode        *string        `json:"material_code" v:"min=1,max=64"`
	PlanDate            *jtype.Date    `json:"plan_date"`
	PlannedQty          *jtype.Decimal `json:"planned_qty" v:"gt=0,digits=18,places=1"`
	UnitName            *string        `json:"unit_name" v:"min=1,max=32"`
	Category            *string        `json:"category" v:"min=1,max=64"`
	Urgency             *string        `json:"urgency" v:"min=1,max=32"`
	DemandDepartment    *string        `json:"demand_department" v:"min=1,max=128"`
	ActualDemandPerson  *string        `json:"actual_demand_person" v:"min=1,max=128"`
	PurchaseResponsible *string        `json:"purchase_responsible" v:"min=1,max=128"`
	Usage               *string        `json:"usage" v:"min=1,max=500"`
}

func (p *planSelector) Validate(loc []any) []web.FieldError {
	if p.Name == nil && p.ModelSpec == nil && p.MaterialCode == nil {
		return []web.FieldError{web.ValueError(loc, "至少提供 name、model_spec、material_code 之一（推荐 name + model_spec）", nil)}
	}
	return nil
}

func (p *planSelector) toLocator() material.PurchaseLocator {
	return material.PurchaseLocator{
		Name: p.Name, ModelSpec: p.ModelSpec, MaterialCode: p.MaterialCode,
		PlanDate: p.PlanDate, PlannedQty: p.PlannedQty, UnitName: p.UnitName,
		Category: p.Category, Urgency: p.Urgency, DemandDepartment: p.DemandDepartment,
		ActualDemandPerson: p.ActualDemandPerson, PurchaseResponsible: p.PurchaseResponsible,
		Usage: p.Usage,
	}
}

func (p *planSelector) view() map[string]any {
	out := map[string]any{}
	putStringPtr(out, "name", p.Name)
	putStringPtr(out, "model_spec", p.ModelSpec)
	putStringPtr(out, "material_code", p.MaterialCode)
	putStringPtr(out, "unit_name", p.UnitName)
	putStringPtr(out, "category", p.Category)
	putStringPtr(out, "urgency", p.Urgency)
	putStringPtr(out, "demand_department", p.DemandDepartment)
	putStringPtr(out, "actual_demand_person", p.ActualDemandPerson)
	putStringPtr(out, "purchase_responsible", p.PurchaseResponsible)
	putStringPtr(out, "usage", p.Usage)
	if p.PlanDate != nil {
		out["plan_date"] = p.PlanDate.String()
	}
	if p.PlannedQty != nil {
		out["planned_qty"] = p.PlannedQty.String()
	}
	return out
}

// recordSelector 是用业务字段定位一条申购记录的条件。
type recordSelector struct {
	PurchaseOrderNo     *string        `json:"purchase_order_no" v:"min=1,max=128"`
	TraceNo             *string        `json:"trace_no" v:"min=1,max=128"`
	ContractNo          *string        `json:"contract_no" v:"min=1,max=128"`
	MaterialCode        *string        `json:"material_code" v:"min=1,max=64"`
	MaterialName        *string        `json:"material_name" v:"min=1,max=128"`
	ModelSpec           *string        `json:"model_spec" v:"min=1,max=255"`
	UnitName            *string        `json:"unit_name" v:"min=1,max=32"`
	PurchaseQty         *jtype.Decimal `json:"purchase_qty" v:"gt=0,digits=18,places=1"`
	PurchaseDate        *jtype.Date    `json:"purchase_date"`
	Category            *string        `json:"category" v:"min=1,max=64"`
	Salesperson         *string        `json:"salesperson" v:"min=1,max=128"`
	VesselNo            *string        `json:"vessel_no" v:"min=1,max=128"`
	DemandDepartment    *string        `json:"demand_department" v:"min=1,max=128"`
	ActualDemandPerson  *string        `json:"actual_demand_person" v:"min=1,max=128"`
	PurchaseResponsible *string        `json:"purchase_responsible" v:"min=1,max=128"`
}

func (r *recordSelector) Validate(loc []any) []web.FieldError {
	if r.PurchaseOrderNo == nil && r.TraceNo == nil && r.ContractNo == nil && r.MaterialCode == nil && r.MaterialName == nil {
		return []web.FieldError{web.ValueError(loc, "至少提供 purchase_order_no、trace_no、contract_no、material_code、material_name 之一", nil)}
	}
	return nil
}

func (r *recordSelector) toLocator() purchaserequest.RecordLocator {
	return purchaserequest.RecordLocator{
		PurchaseOrderNo: r.PurchaseOrderNo, TraceNo: r.TraceNo, ContractNo: r.ContractNo,
		MaterialCode: r.MaterialCode, MaterialName: r.MaterialName, ModelSpec: r.ModelSpec,
		UnitName: r.UnitName, PurchaseQty: r.PurchaseQty, PurchaseDate: r.PurchaseDate,
		Category: r.Category, Salesperson: r.Salesperson, VesselNo: r.VesselNo,
		DemandDepartment: r.DemandDepartment, ActualDemandPerson: r.ActualDemandPerson,
		PurchaseResponsible: r.PurchaseResponsible,
	}
}

func (r *recordSelector) view() map[string]any {
	out := map[string]any{}
	putStringPtr(out, "purchase_order_no", r.PurchaseOrderNo)
	putStringPtr(out, "trace_no", r.TraceNo)
	putStringPtr(out, "contract_no", r.ContractNo)
	putStringPtr(out, "material_code", r.MaterialCode)
	putStringPtr(out, "material_name", r.MaterialName)
	putStringPtr(out, "model_spec", r.ModelSpec)
	putStringPtr(out, "unit_name", r.UnitName)
	putStringPtr(out, "category", r.Category)
	putStringPtr(out, "salesperson", r.Salesperson)
	putStringPtr(out, "vessel_no", r.VesselNo)
	putStringPtr(out, "demand_department", r.DemandDepartment)
	putStringPtr(out, "actual_demand_person", r.ActualDemandPerson)
	putStringPtr(out, "purchase_responsible", r.PurchaseResponsible)
	if r.PurchaseQty != nil {
		out["purchase_qty"] = r.PurchaseQty.String()
	}
	if r.PurchaseDate != nil {
		out["purchase_date"] = r.PurchaseDate.String()
	}
	return out
}

// planSelectorFromRead 从计划生成可直接复用的业务条件（用于 suggested_next 与阻塞项回显）。
func planSelectorFromRead(r schema.PurchaseMaterialRead) map[string]any {
	out := map[string]any{
		"name":        r.Name,
		"plan_date":   r.PlanDate.String(),
		"planned_qty": r.PlannedQty.String(),
	}
	putString(out, "model_spec", r.ModelSpec)
	putStringPtr(out, "material_code", r.MaterialCode)
	putString(out, "unit_name", r.UnitName)
	return out
}

// recordSelectorFromRead 从申购记录生成可直接复用的业务条件。
func recordSelectorFromRead(r schema.PurchaseRecordRead) map[string]any {
	out := map[string]any{
		"material_name": r.MaterialName,
		"purchase_qty":  r.PurchaseQty.String(),
	}
	putStringPtr(out, "purchase_order_no", r.PurchaseOrderNo)
	putStringPtr(out, "trace_no", r.TraceNo)
	putStringPtr(out, "material_code", r.MaterialCode)
	putString(out, "model_spec", r.ModelSpec)
	putString(out, "unit_name", r.UnitName)
	if r.PurchaseDate != nil {
		out["purchase_date"] = r.PurchaseDate.String()
	}
	return out
}

func planTitle(r schema.PurchaseMaterialRead) string {
	name := "「" + strings.TrimSpace(r.Name) + "」"
	if spec := strings.TrimSpace(r.ModelSpec); spec != "" {
		return name + "（型号 " + spec + "）"
	}
	return name
}

func recordTitle(r schema.PurchaseRecordRead) string {
	name := "「" + strings.TrimSpace(r.MaterialName) + "」"
	parts := []string{}
	if spec := strings.TrimSpace(r.ModelSpec); spec != "" {
		parts = append(parts, "型号 "+spec)
	}
	if r.PurchaseOrderNo != nil && strings.TrimSpace(*r.PurchaseOrderNo) != "" {
		parts = append(parts, "采购单号 "+strings.TrimSpace(*r.PurchaseOrderNo))
	}
	if len(parts) > 0 {
		return name + "（" + strings.Join(parts, "，") + "）"
	}
	return name
}

func locatePlanItems(s *db.Session, sel *planSelector, limit int64) ([]*material.Purchase, int64, error) {
	return material.LocatePurchases(s, sel.toLocator(), limit)
}

func locateRecordLines(s *db.Session, sel *recordSelector, limit int64) ([]*purchaserequest.Line, int64, error) {
	return purchaserequest.LocatePurchaseRecords(s, sel.toLocator(), limit)
}

func planNotFoundError(sel map[string]any) *ToolError {
	return toolErrorWithNext("PLAN_NOT_FOUND", "没有找到符合条件的申购计划", map[string]any{"plan": sel},
		nextAction("purchase_search_plans", "按物资名称或型号重新查找申购计划", map[string]any{"bucket": "all"}))
}

func planAmbiguousError(sel map[string]any, total int64, reads []schema.PurchaseMaterialRead, caller Caller) *ToolError {
	return toolErrorWithNext("PLAN_AMBIGUOUS",
		fmt.Sprintf("匹配到 %d 条申购计划，请从候选中选择能区分的业务字段（如 model_spec、material_code、plan_date、planned_qty 等）补充到 plan 条件后重试", total),
		map[string]any{"total": total, "plan": sel, "candidates": compactPlans(reads, caller)},
		nextAction("purchase_get_plan", "用候选中的业务字段补充 plan 条件精确查看", nil))
}

func recordNotFoundError(sel map[string]any) *ToolError {
	return toolErrorWithNext("RECORD_NOT_FOUND", "没有找到符合条件的申购记录", map[string]any{"record": sel},
		nextAction("purchase_search_records", "按采购单号、追溯号或物资名称重新查找申购记录", nil))
}

func recordAmbiguousError(sel map[string]any, total int64, reads []schema.PurchaseRecordRead, caller Caller) *ToolError {
	candidates := make([]map[string]any, len(reads))
	for i, r := range reads {
		candidates[i] = compactRecord(r, caller)
	}
	return toolErrorWithNext("RECORD_AMBIGUOUS",
		fmt.Sprintf("匹配到 %d 条申购记录，请从候选中选择能区分的业务字段（如 trace_no、contract_no、material_code、purchase_qty、purchase_date 等）补充到 record 条件后重试", total),
		map[string]any{"total": total, "record": sel, "candidates": candidates},
		nextAction("purchase_get_record", "用候选中的业务字段补充 record 条件精确查看", nil))
}

func versionConflictError(tool string, currentVersion int64, refKey string, ref map[string]any) *ToolError {
	nextTool := "purchase_get_plan"
	if tool == "purchase_update_record" {
		nextTool = "purchase_get_record"
	}
	return toolErrorWithNext("VERSION_CONFLICT", "数据已被其他用户修改，请先查看最新内容后重试",
		map[string]any{"current_version": currentVersion, refKey: ref},
		nextAction(nextTool, "重新查看最新内容与 version 后再决定是否重试", map[string]any{refKey: ref}))
}

func anyOfRequired(props map[string]any, keys ...string) map[string]any {
	schema := jsonSchemaObject(props)
	options := make([]any, len(keys))
	for i, key := range keys {
		options[i] = map[string]any{"required": []any{key}}
	}
	schema["anyOf"] = options
	return schema
}

func planSelectorSchema() map[string]any {
	schema := jsonSchemaObject(map[string]any{
		"name":                 propString("物资名称"),
		"model_spec":           propString("型号规格"),
		"material_code":        propString("物料编码"),
		"plan_date":            map[string]any{"type": "string", "format": "date", "description": "需求日期"},
		"planned_qty":          propDecimal("计划数量"),
		"unit_name":            propString("计量单位"),
		"category":             propString("物资类别"),
		"urgency":              propString("紧急程度"),
		"demand_department":    propString("需求部门"),
		"actual_demand_person": propString("提报员工"),
		"purchase_responsible": propString("实际需求人"),
		"usage":                propString("用途"),
	})
	schema["anyOf"] = []any{
		map[string]any{"required": []any{"name"}},
		map[string]any{"required": []any{"model_spec"}},
		map[string]any{"required": []any{"material_code"}},
	}
	return schema
}

func recordSelectorSchema() map[string]any {
	schema := jsonSchemaObject(map[string]any{
		"purchase_order_no":    propString("采购单号"),
		"trace_no":             propString("追溯号"),
		"contract_no":          propString("合同号"),
		"material_code":        propString("物料编码"),
		"material_name":        propString("物资名称"),
		"model_spec":           propString("型号规格"),
		"unit_name":            propString("计量单位"),
		"purchase_qty":         propDecimal("申购数量"),
		"purchase_date":        map[string]any{"type": "string", "format": "date", "description": "采购日期"},
		"category":             propString("物资类别"),
		"salesperson":          propString("业务员"),
		"vessel_no":            propString("船号"),
		"demand_department":    propString("需求部门"),
		"actual_demand_person": propString("提报员工"),
		"purchase_responsible": propString("实际需求人"),
	})
	schema["anyOf"] = []any{
		map[string]any{"required": []any{"purchase_order_no"}},
		map[string]any{"required": []any{"trace_no"}},
		map[string]any{"required": []any{"contract_no"}},
		map[string]any{"required": []any{"material_code"}},
		map[string]any{"required": []any{"material_name"}},
	}
	return schema
}
