package agent

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/cache"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/material"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/purchaserequest"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

func strPtr(v string) *string { return &v }

func bumpPurchaseOptions(s *db.Session) {
	pid := s.ProjectIDOrZero()
	if pid <= 0 {
		return
	}
	cache.BumpAfterCommit(s, cache.Scope("purchase", "options", strconv.FormatInt(pid, 10)))
}

func versionConflictError(tool string, id int64, currentVersion int64, idArg string) *ToolError {
	details := map[string]any{"current_version": currentVersion}
	details[idArg] = id
	nextTool := "purchase_get_plan"
	reason := "重新查看最新内容与 version 后再决定是否重试"
	if tool == "purchase_update_record" {
		nextTool = "purchase_get_record"
	}
	return toolErrorWithNext("VERSION_CONFLICT", "数据已被其他用户修改，请先查看最新内容后重试", details,
		nextAction(nextTool, reason, map[string]any{idArg: id}))
}

// ---------------- 新增 / 编辑申购计划 ----------------

type createPurchasePlanArgs struct {
	PlanDate            *jtype.Date   `json:"plan_date"`
	MaterialCode        *string       `json:"material_code" v:"blanknil,min=1,max=64"`
	Category            *string       `json:"category" v:"blanknil,min=1,max=64"`
	Urgency             string        `json:"urgency" v:"min=1,max=32"`
	DemandDepartment    string        `json:"demand_department" v:"min=1,max=128"`
	Name                string        `json:"name" v:"required,min=1,max=128"`
	ModelSpec           string        `json:"model_spec" v:"required,min=1,max=255"`
	UnitName            string        `json:"unit_name" v:"required,min=1,max=32"`
	ActualDemandPerson  *string       `json:"actual_demand_person" v:"min=1,max=128"`
	PurchaseResponsible *string       `json:"purchase_responsible" v:"min=1,max=128"`
	PlannedQty          jtype.Decimal `json:"planned_qty" v:"required,gt=0,digits=18,places=1"`
	Usage               string        `json:"usage" v:"required,min=1,max=500"`
	SubitemNo           *string       `json:"subitem_no" v:"min=1,max=64"`
	Remark              *string       `json:"remark" v:"max=1000"`
	Status              string        `json:"status" v:"oneof=正常|暂不申购|已归档"`
}

func purchaseCreatePlan(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := createPurchasePlanArgs{
		Urgency:          "正常",
		DemandDepartment: "HXNI 检修维护部",
		Status:           "正常",
	}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	data := schema.NewPurchaseMaterialCreate()
	data.PlanDate = args.PlanDate
	data.MaterialCode = args.MaterialCode
	data.Category = args.Category
	data.Urgency = args.Urgency
	data.DemandDepartment = args.DemandDepartment
	data.Name = args.Name
	data.ModelSpec = args.ModelSpec
	data.UnitName = args.UnitName
	data.ActualDemandPerson = args.ActualDemandPerson
	data.PurchaseResponsible = args.PurchaseResponsible
	data.PlannedQty = args.PlannedQty
	data.Usage = args.Usage
	data.SubitemNo = args.SubitemNo
	data.Remark = args.Remark
	data.Status = args.Status
	data.ImageIDs = []string{}
	item, err := material.CreatePurchase(s, data)
	if err != nil {
		return nil, err
	}
	bumpPurchaseOptions(s)
	read, err := material.PurchaseRead(s, item, nil)
	if err != nil {
		return nil, err
	}
	stage := planStageOf(read)
	summary := fmt.Sprintf("已创建申购计划 #%d「%s」，当前阶段：%s", read.ID, read.Name, stage.Label)
	next := []map[string]any{}
	if stage.Stage == planStageUncoded {
		next = append(next, nextAction("purchase_lookup_material_code", "补充物料编码后才能转入申购记录",
			map[string]any{"query": read.Name}))
	}
	if stage.Stage == planStageReady {
		next = append(next, nextAction("purchase_transfer_plans", "如确认可转入申购记录，先预检再执行",
			map[string]any{"plan_ids": []int64{read.ID}, "dry_run": true}))
	}
	return map[string]any{
		"item":           planDetail(read, caller),
		"summary":        summary,
		"suggested_next": next,
	}, nil
}

type updatePurchasePlanArgs struct {
	ID                  int64          `json:"id" v:"required,gt=0"`
	Version             int64          `json:"version" v:"required,ge=1"`
	PlanDate            *jtype.Date    `json:"plan_date"`
	MaterialCode        *string        `json:"material_code" v:"max=64"`
	Category            *string        `json:"category" v:"max=64"`
	Urgency             *string        `json:"urgency" v:"min=1,max=32"`
	DemandDepartment    *string        `json:"demand_department" v:"min=1,max=128"`
	Name                *string        `json:"name" v:"min=1,max=128"`
	ModelSpec           *string        `json:"model_spec" v:"min=1,max=255"`
	UnitName            *string        `json:"unit_name" v:"min=1,max=32"`
	ActualDemandPerson  *string        `json:"actual_demand_person" v:"max=128"`
	PurchaseResponsible *string        `json:"purchase_responsible" v:"max=128"`
	PlannedQty          *jtype.Decimal `json:"planned_qty" v:"gt=0,digits=18,places=1"`
	Usage               *string        `json:"usage" v:"min=1,max=500"`
	SubitemNo           *string        `json:"subitem_no" v:"max=64"`
	Remark              *string        `json:"remark" v:"max=1000"`
	Status              *string        `json:"status" v:"oneof=正常|暂不申购|已归档"`
}

func (a *updatePurchasePlanArgs) changedFields() []string {
	fields := []struct {
		name string
		set  bool
	}{
		{"plan_date", a.PlanDate != nil}, {"material_code", a.MaterialCode != nil},
		{"category", a.Category != nil}, {"urgency", a.Urgency != nil},
		{"demand_department", a.DemandDepartment != nil}, {"name", a.Name != nil},
		{"model_spec", a.ModelSpec != nil}, {"unit_name", a.UnitName != nil},
		{"actual_demand_person", a.ActualDemandPerson != nil}, {"purchase_responsible", a.PurchaseResponsible != nil},
		{"planned_qty", a.PlannedQty != nil}, {"usage", a.Usage != nil},
		{"subitem_no", a.SubitemNo != nil}, {"remark", a.Remark != nil}, {"status", a.Status != nil},
	}
	out := []string{}
	for _, f := range fields {
		if f.set {
			out = append(out, f.name)
		}
	}
	return out
}

func purchaseUpdatePlan(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := updatePurchasePlanArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	changed := args.changedFields()
	if len(changed) == 0 {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "至少提供一个要修改的字段"}
	}
	item, err := material.FindPurchase(s, args.ID)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, toolErrorWithNext("PLAN_NOT_FOUND", fmt.Sprintf("申购计划 #%d 不存在", args.ID),
			map[string]any{"id": args.ID},
			nextAction("purchase_search_plans", "按物资名称或型号查找该计划", map[string]any{"bucket": "all"}))
	}
	if args.Version != item.Version {
		return nil, versionConflictError("purchase_update_plan", item.ID, item.Version, "id")
	}
	data := schema.NewPurchaseMaterialUpdate()
	data.Version = args.Version
	data.PlanDate = &item.PlanDate
	data.MaterialCode = item.MaterialCode
	data.Category = item.Category
	data.Urgency = item.Urgency
	data.DemandDepartment = item.DemandDepartment
	data.Name = item.Name
	data.ModelSpec = item.ModelSpec
	data.UnitName = item.UnitName
	data.ActualDemandPerson = strPtr(item.ActualDemandPerson)
	data.PurchaseResponsible = strPtr(item.PurchaseResponsible)
	data.PlannedQty = item.PlannedQty
	data.Usage = item.Usage
	data.SubitemNo = item.SubitemNo
	data.Remark = item.Remark
	data.ImageIDs = nil

	if args.PlanDate != nil {
		data.PlanDate = args.PlanDate
	}
	if args.MaterialCode != nil {
		if strings.TrimSpace(*args.MaterialCode) == "" {
			data.MaterialCode = nil
		} else {
			data.MaterialCode = args.MaterialCode
		}
	}
	if args.Category != nil {
		if strings.TrimSpace(*args.Category) == "" {
			data.Category = nil
		} else {
			data.Category = args.Category
		}
	}
	if args.Urgency != nil {
		data.Urgency = *args.Urgency
	}
	if args.DemandDepartment != nil {
		data.DemandDepartment = *args.DemandDepartment
	}
	if args.Name != nil {
		data.Name = *args.Name
	}
	if args.ModelSpec != nil {
		data.ModelSpec = *args.ModelSpec
	}
	if args.UnitName != nil {
		data.UnitName = *args.UnitName
	}
	if args.ActualDemandPerson != nil {
		data.ActualDemandPerson = args.ActualDemandPerson
	}
	if args.PurchaseResponsible != nil {
		data.PurchaseResponsible = args.PurchaseResponsible
	}
	if args.PlannedQty != nil {
		data.PlannedQty = *args.PlannedQty
	}
	if args.Usage != nil {
		data.Usage = *args.Usage
	}
	if args.SubitemNo != nil {
		data.SubitemNo = args.SubitemNo
	}
	if args.Remark != nil {
		data.Remark = args.Remark
	}
	if args.Status != nil {
		data.Status = web.Opt[string]{Set: true, V: *args.Status}
	}
	updated, err := material.UpdatePurchase(s, item, data)
	if err != nil {
		return nil, err
	}
	bumpPurchaseOptions(s)
	read, err := material.PurchaseRead(s, updated, nil)
	if err != nil {
		return nil, err
	}
	stage := planStageOf(read)
	summary := fmt.Sprintf("已更新申购计划 #%d「%s」，修改字段：%s；当前阶段：%s",
		read.ID, read.Name, strings.Join(changed, "、"), stage.Label)
	next := []map[string]any{}
	if stage.Stage == planStageReady {
		next = append(next, nextAction("purchase_transfer_plans", "该计划已具备转入条件，可先预检",
			map[string]any{"plan_ids": []int64{read.ID}, "dry_run": true}))
	}
	return map[string]any{
		"item":           planDetail(read, caller),
		"changed_fields": changed,
		"summary":        summary,
		"suggested_next": next,
	}, nil
}

// ---------------- 转入申购记录 ----------------

type transferPlansArgs struct {
	PlanIDs           []int64     `json:"plan_ids" v:"required,min=1,max=200"`
	DryRun            bool        `json:"dry_run"`
	PurchaseDate      *jtype.Date `json:"purchase_date"`
	PurchaseOrderNo   *string     `json:"purchase_order_no" v:"max=128"`
	TraceNo           *string     `json:"trace_no" v:"max=128"`
	ContractNo        *string     `json:"contract_no" v:"max=128"`
	VesselNo          *string     `json:"vessel_no" v:"max=128"`
	ConsolidationDate *jtype.Date `json:"consolidation_date"`
	ConsolidationPort *string     `json:"consolidation_port" v:"max=128"`
	SailingDate       *jtype.Date `json:"sailing_date"`
	ContractSignDate  *jtype.Date `json:"contract_sign_date"`
	Salesperson       *string     `json:"salesperson" v:"max=128"`
	Status            string      `json:"status" v:"min=1,max=128"`
	RecordRemark      *string     `json:"record_remark" v:"max=1000"`
}

func transferArgsMap(args transferPlansArgs) map[string]any {
	out := map[string]any{"plan_ids": args.PlanIDs, "dry_run": false}
	if args.PurchaseDate != nil {
		out["purchase_date"] = args.PurchaseDate.String()
	}
	if args.PurchaseOrderNo != nil {
		out["purchase_order_no"] = *args.PurchaseOrderNo
	}
	if args.TraceNo != nil {
		out["trace_no"] = *args.TraceNo
	}
	if args.ContractNo != nil {
		out["contract_no"] = *args.ContractNo
	}
	if args.VesselNo != nil {
		out["vessel_no"] = *args.VesselNo
	}
	if args.ConsolidationDate != nil {
		out["consolidation_date"] = args.ConsolidationDate.String()
	}
	if args.ConsolidationPort != nil {
		out["consolidation_port"] = *args.ConsolidationPort
	}
	if args.SailingDate != nil {
		out["sailing_date"] = args.SailingDate.String()
	}
	if args.ContractSignDate != nil {
		out["contract_sign_date"] = args.ContractSignDate.String()
	}
	if args.Salesperson != nil {
		out["salesperson"] = *args.Salesperson
	}
	if strings.TrimSpace(args.Status) != "" {
		out["status"] = args.Status
	}
	if args.RecordRemark != nil {
		out["record_remark"] = *args.RecordRemark
	}
	return out
}

type blockedPlan struct {
	id        int64
	name      string
	modelSpec string
	codes     []string
	reasons   []string
	next      []map[string]any
}

func (b *blockedPlan) view() map[string]any {
	return map[string]any{
		"id":             b.id,
		"name":           b.name,
		"model_spec":     b.modelSpec,
		"codes":          b.codes,
		"reasons":        b.reasons,
		"suggested_next": b.next,
	}
}

func purchaseTransferPlans(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := transferPlansArgs{Status: "已申购"}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	for _, id := range args.PlanIDs {
		if id <= 0 {
			return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "plan_ids 必须是正整数"}
		}
		if seen[id] {
			return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "plan_ids 不能重复"}
		}
		seen[id] = true
	}
	movedSet, err := material.PurchaseIDsMovedToRecord(s, args.PlanIDs)
	if err != nil {
		return nil, err
	}
	ready := []map[string]any{}
	blocked := []*blockedPlan{}
	for _, id := range args.PlanIDs {
		item, err := material.FindPurchase(s, id)
		if err != nil {
			return nil, err
		}
		if item == nil {
			blocked = append(blocked, &blockedPlan{
				id: id, codes: []string{"PLAN_NOT_FOUND"}, reasons: []string{"申购计划不存在"},
				next: []map[string]any{
					nextAction("purchase_search_plans", "重新查找要转入的计划", map[string]any{"bucket": "all"}),
				},
			})
			continue
		}
		read, err := material.PurchaseRead(s, item, movedSet)
		if err != nil {
			return nil, err
		}
		if movedSet[id] {
			blocked = append(blocked, &blockedPlan{
				id: item.ID, name: item.Name, modelSpec: item.ModelSpec,
				codes: []string{"PLAN_ALREADY_MOVED"}, reasons: []string{"该计划已转入申购记录"},
				next: []map[string]any{
					nextAction("purchase_get_plan", "查看已转入的申购计划及关联记录", map[string]any{"id": item.ID}),
				},
			})
			continue
		}
		if item.MaterialCode == nil || strings.TrimSpace(*item.MaterialCode) == "" {
			blocked = append(blocked, &blockedPlan{
				id: item.ID, name: item.Name, modelSpec: item.ModelSpec,
				codes: []string{"MATERIAL_CODE_REQUIRED"}, reasons: []string{"缺少物料编码，不能转入申购记录"},
				next: []map[string]any{
					nextAction("purchase_lookup_material_code", "先查找匹配的物料编码",
						map[string]any{"query": item.Name}),
				},
			})
			continue
		}
		if stage := planStageOf(read); stage.Stage != planStageReady {
			blocked = append(blocked, &blockedPlan{
				id: item.ID, name: item.Name, modelSpec: item.ModelSpec,
				codes:   []string{"PLAN_NOT_TRANSFERABLE"},
				reasons: []string{"计划状态为「" + read.Status + "」，只有状态为正常的计划可转入申购记录"},
				next: []map[string]any{
					nextAction("purchase_update_plan", "如需转入，先把计划状态改为正常", map[string]any{"id": item.ID}),
				},
			})
			continue
		}
		ready = append(ready, compactPlan(read, caller))
	}

	blockedViews := make([]map[string]any, len(blocked))
	for i, b := range blocked {
		blockedViews[i] = b.view()
	}
	next := []map[string]any{}
	if args.DryRun {
		canExecute := len(blocked) == 0 && len(ready) > 0
		summary := fmt.Sprintf("预检通过：%d 条计划可转入申购记录", len(ready))
		if len(blocked) > 0 {
			summary = fmt.Sprintf("预检未通过：%d 条可转入，%d 条存在阻塞，整批不会执行", len(ready), len(blocked))
			next = append(next, blocked[0].next...)
		}
		if canExecute {
			next = append(next, nextAction("purchase_transfer_plans", "确认无误后正式转入（dry_run=false）", transferArgsMap(args)))
		}
		return map[string]any{
			"dry_run":        true,
			"can_execute":    canExecute,
			"summary":        summary,
			"ready":          ready,
			"blocked":        blockedViews,
			"count":          0,
			"suggested_next": next,
		}, nil
	}

	if len(blocked) > 0 {
		return nil, toolErrorWithNext("TRANSFER_BLOCKED",
			fmt.Sprintf("有 %d 条计划不满足转入条件，整批未执行", len(blocked)),
			map[string]any{"ready": ready, "blocked": blockedViews},
			nextFromBlocked(blocked)...)
	}
	purchaseDate := todayDate()
	if args.PurchaseDate != nil {
		purchaseDate = *args.PurchaseDate
	}
	req := schema.NewMovePurchasePlanRequest()
	req.PurchaseDate = purchaseDate
	req.TraceNo = args.TraceNo
	req.ContractNo = args.ContractNo
	req.VesselNo = args.VesselNo
	req.ConsolidationDate = args.ConsolidationDate
	req.ConsolidationPort = args.ConsolidationPort
	req.SailingDate = args.SailingDate
	req.ContractSignDate = args.ContractSignDate
	req.Salesperson = args.Salesperson
	req.Status = args.Status
	req.RecordRemark = args.RecordRemark
	if args.PurchaseOrderNo != nil {
		req.PurchaseOrderNo = web.Opt[string]{Set: true, V: *args.PurchaseOrderNo}
	}
	data := schema.BatchMovePurchasePlansRequest{MovePurchasePlanRequest: req, MaterialIDs: args.PlanIDs}
	lines, err := purchaserequest.BatchMovePlansToRecord(s, data)
	if err != nil {
		return nil, err
	}
	bumpPurchaseOptions(s)
	reads := purchaserequest.PurchaseRecordReads(lines)
	records := make([]map[string]any, len(reads))
	for i, r := range reads {
		records[i] = compactRecord(r, caller)
	}
	orderNo := ""
	if len(lines) > 0 && lines[0].Request != nil && lines[0].Request.PurchaseOrderNo != nil {
		orderNo = *lines[0].Request.PurchaseOrderNo
	}
	summary := fmt.Sprintf("已将 %d 条申购计划转入申购记录", len(records))
	if orderNo != "" {
		summary += "，采购单号：" + orderNo
	}
	if len(records) > 0 {
		next = append(next, nextAction("purchase_get_record", "查看生成的申购记录详情",
			map[string]any{"line_id": records[0]["line_id"]}))
	}
	return map[string]any{
		"dry_run":        false,
		"can_execute":    true,
		"summary":        summary,
		"ready":          ready,
		"blocked":        []map[string]any{},
		"records":        records,
		"count":          len(records),
		"suggested_next": next,
	}, nil
}

func nextFromBlocked(blocked []*blockedPlan) []map[string]any {
	seen := map[string]bool{}
	out := []map[string]any{}
	for _, b := range blocked {
		for _, n := range b.next {
			key := fmt.Sprint(n["tool"], n["arguments"])
			if !seen[key] {
				seen[key] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// ---------------- 编辑申购记录 ----------------

type updatePurchaseRecordArgs struct {
	LineID              int64          `json:"line_id" v:"required,gt=0"`
	Version             int64          `json:"version" v:"required,ge=1"`
	Status              *string        `json:"status" v:"min=1,max=128"`
	PurchaseDate        *jtype.Date    `json:"purchase_date"`
	PurchaseOrderNo     *string        `json:"purchase_order_no" v:"max=128"`
	TraceNo             *string        `json:"trace_no" v:"max=128"`
	ContractNo          *string        `json:"contract_no" v:"max=128"`
	VesselNo            *string        `json:"vessel_no" v:"max=128"`
	ConsolidationDate   *jtype.Date    `json:"consolidation_date"`
	ConsolidationPort   *string        `json:"consolidation_port" v:"max=128"`
	SailingDate         *jtype.Date    `json:"sailing_date"`
	ContractSignDate    *jtype.Date    `json:"contract_sign_date"`
	UnitPrice           *jtype.Decimal `json:"unit_price" v:"ge=0,digits=18,places=2"`
	Salesperson         *string        `json:"salesperson" v:"max=128"`
	ActualDemandPerson  *string        `json:"actual_demand_person" v:"min=1,max=128"`
	PurchaseResponsible *string        `json:"purchase_responsible" v:"min=1,max=128"`
	SubitemNo           *string        `json:"subitem_no" v:"max=64"`
	RecordRemark        *string        `json:"record_remark" v:"max=1000"`
}

func (a *updatePurchaseRecordArgs) changedFields() []string {
	fields := []struct {
		name string
		set  bool
	}{
		{"status", a.Status != nil}, {"purchase_date", a.PurchaseDate != nil},
		{"purchase_order_no", a.PurchaseOrderNo != nil}, {"trace_no", a.TraceNo != nil},
		{"contract_no", a.ContractNo != nil}, {"vessel_no", a.VesselNo != nil},
		{"consolidation_date", a.ConsolidationDate != nil}, {"consolidation_port", a.ConsolidationPort != nil},
		{"sailing_date", a.SailingDate != nil}, {"contract_sign_date", a.ContractSignDate != nil},
		{"unit_price", a.UnitPrice != nil}, {"salesperson", a.Salesperson != nil},
		{"actual_demand_person", a.ActualDemandPerson != nil}, {"purchase_responsible", a.PurchaseResponsible != nil},
		{"subitem_no", a.SubitemNo != nil}, {"record_remark", a.RecordRemark != nil},
	}
	out := []string{}
	for _, f := range fields {
		if f.set {
			out = append(out, f.name)
		}
	}
	return out
}

func purchaseUpdateRecord(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := updatePurchaseRecordArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	changed := args.changedFields()
	if len(changed) == 0 {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "至少提供一个要修改的字段"}
	}
	line, err := purchaserequest.FindPurchaseRecord(s, args.LineID, true)
	if err != nil {
		return nil, err
	}
	if line == nil {
		return nil, toolErrorWithNext("RECORD_NOT_FOUND", fmt.Sprintf("申购记录 #%d 不存在", args.LineID),
			map[string]any{"line_id": args.LineID},
			nextAction("purchase_search_records", "按采购单号 / 追溯号 / 物资名称查找记录", nil))
	}
	r := purchaserequest.PurchaseRecordRead(line)
	if args.Version != r.Version {
		return nil, versionConflictError("purchase_update_record", line.ID, r.Version, "line_id")
	}
	data := schema.NewPurchaseRecordUpdate()
	data.Version = args.Version
	data.PlanDate = r.PlanDate
	data.MaterialCode = r.MaterialCode
	data.Category = r.Category
	data.DemandDepartment = r.DemandDepartment
	data.MaterialName = r.MaterialName
	data.ModelSpec = r.ModelSpec
	data.UnitName = r.UnitName
	data.ActualDemandPerson = r.ActualDemandPerson
	data.PurchaseResponsible = r.PurchaseResponsible
	data.PurchaseQty = r.PurchaseQty
	data.Usage = r.Usage
	data.SubitemNo = r.SubitemNo
	data.PlanRemark = r.PlanRemark
	data.ImageIDs = nil
	data.PurchaseOrderNo = r.PurchaseOrderNo
	data.TraceNo = r.TraceNo
	data.ContractNo = r.ContractNo
	data.VesselNo = r.VesselNo
	data.ConsolidationDate = r.ConsolidationDate
	data.ConsolidationPort = r.ConsolidationPort
	data.SailingDate = r.SailingDate
	data.ContractSignDate = r.ContractSignDate
	data.UnitPrice = r.UnitPrice
	data.PurchaseDate = r.PurchaseDate
	data.Salesperson = r.Salesperson
	data.Status = r.Status
	data.RecordRemark = r.RecordRemark

	if args.Status != nil {
		data.Status = *args.Status
	}
	if args.PurchaseDate != nil {
		data.PurchaseDate = args.PurchaseDate
	}
	if args.PurchaseOrderNo != nil {
		data.PurchaseOrderNo = args.PurchaseOrderNo
	}
	if args.TraceNo != nil {
		data.TraceNo = args.TraceNo
	}
	if args.ContractNo != nil {
		data.ContractNo = args.ContractNo
	}
	if args.VesselNo != nil {
		data.VesselNo = args.VesselNo
	}
	if args.ConsolidationDate != nil {
		data.ConsolidationDate = args.ConsolidationDate
	}
	if args.ConsolidationPort != nil {
		data.ConsolidationPort = args.ConsolidationPort
	}
	if args.SailingDate != nil {
		data.SailingDate = args.SailingDate
	}
	if args.ContractSignDate != nil {
		data.ContractSignDate = args.ContractSignDate
	}
	if args.UnitPrice != nil {
		data.UnitPrice = args.UnitPrice
	}
	if args.Salesperson != nil {
		data.Salesperson = args.Salesperson
	}
	if args.ActualDemandPerson != nil {
		data.ActualDemandPerson = *args.ActualDemandPerson
	}
	if args.PurchaseResponsible != nil {
		data.PurchaseResponsible = *args.PurchaseResponsible
	}
	if args.SubitemNo != nil {
		data.SubitemNo = args.SubitemNo
	}
	if args.RecordRemark != nil {
		data.RecordRemark = args.RecordRemark
	}
	updated, err := purchaserequest.UpdatePurchaseRecord(s, line, data)
	if err != nil {
		return nil, err
	}
	bumpPurchaseOptions(s)
	read := purchaserequest.PurchaseRecordRead(updated)
	summary := fmt.Sprintf("已更新申购记录 #%d「%s」，修改字段：%s；当前状态：%s",
		read.LineID, read.MaterialName, strings.Join(changed, "、"), read.Status)
	next := []map[string]any{}
	if read.PurchaseMaterialID != nil {
		next = append(next, nextAction("purchase_get_plan", "查看来源申购计划",
			map[string]any{"id": *read.PurchaseMaterialID}))
	}
	return map[string]any{
		"item":           recordDetailMap(read, caller),
		"changed_fields": changed,
		"summary":        summary,
		"suggested_next": next,
	}, nil
}
