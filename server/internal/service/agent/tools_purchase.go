package agent

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/cache"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/codelib"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/material"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/plantemplate"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/purchaserequest"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

const (
	modulePurchaseKey = "purchase"
	modulePurchase    = "申购管理"
	maxPageSize       = 50
	defaultPageSize   = 20
)

func today() jtype.Date { return jtype.DateOf(time.Now().In(common.Shanghai)) }

func paging(page, size int64) (int64, int64) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = defaultPageSize
	}
	if size > maxPageSize {
		size = maxPageSize
	}
	return page, size
}

func pageResult(items []map[string]any, page, size, total int64) map[string]any {
	return map[string]any{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": size,
		"has_more":  page*size < total,
	}
}

func planItem(r schema.PurchaseMaterialRead) map[string]any {
	return map[string]any{
		"id":                   r.ID,
		"version":              r.Version,
		"plan_no":              r.PlanNo,
		"plan_date":            r.PlanDate,
		"material_code":        r.MaterialCode,
		"category":             r.Category,
		"urgency":              r.Urgency,
		"demand_department":    r.DemandDepartment,
		"name":                 r.Name,
		"model_spec":           r.ModelSpec,
		"unit_name":            r.UnitName,
		"planned_qty":          r.PlannedQty,
		"actual_demand_person": r.ActualDemandPerson,
		"purchase_responsible": r.PurchaseResponsible,
		"usage":                r.Usage,
		"subitem_no":           r.SubitemNo,
		"remark":               r.Remark,
		"status":               r.Status,
		"moved_to_record":      r.MovedToRecord,
	}
}

func recordItem(r schema.PurchaseRecordRead) map[string]any {
	return map[string]any{
		"line_id":              r.LineID,
		"version":              r.Version,
		"plan_no":              r.PlanNo,
		"plan_date":            r.PlanDate,
		"purchase_order_no":    r.PurchaseOrderNo,
		"trace_no":             r.TraceNo,
		"contract_no":          r.ContractNo,
		"vessel_no":            r.VesselNo,
		"consolidation_date":   r.ConsolidationDate,
		"consolidation_port":   r.ConsolidationPort,
		"sailing_date":         r.SailingDate,
		"contract_sign_date":   r.ContractSignDate,
		"purchase_date":        r.PurchaseDate,
		"status":               r.Status,
		"material_code":        r.MaterialCode,
		"category":             r.Category,
		"demand_department":    r.DemandDepartment,
		"material_name":        r.MaterialName,
		"model_spec":           r.ModelSpec,
		"unit_name":            r.UnitName,
		"purchase_qty":         r.PurchaseQty,
		"unit_price":           r.UnitPrice,
		"actual_demand_person": r.ActualDemandPerson,
		"purchase_responsible": r.PurchaseResponsible,
		"salesperson":          r.Salesperson,
		"plan_remark":          r.PlanRemark,
		"record_remark":        r.RecordRemark,
		"usage":                r.Usage,
		"subitem_no":           r.SubitemNo,
	}
}

func templateItem(r schema.PurchasePlanTemplateRead) map[string]any {
	return map[string]any{
		"id":                   r.ID,
		"version":              r.Version,
		"material_code":        r.MaterialCode,
		"category":             r.Category,
		"urgency":              r.Urgency,
		"demand_department":    r.DemandDepartment,
		"name":                 r.Name,
		"model_spec":           r.ModelSpec,
		"unit_name":            r.UnitName,
		"planned_qty":          r.PlannedQty,
		"actual_demand_person": r.ActualDemandPerson,
		"purchase_responsible": r.PurchaseResponsible,
		"usage":                r.Usage,
		"subitem_no":           r.SubitemNo,
		"remark":               r.Remark,
	}
}

func bumpPurchaseOptions(s *db.Session) {
	pid := s.ProjectIDOrZero()
	if pid <= 0 {
		return
	}
	cache.BumpAfterCommit(s, cache.Scope("purchase", "options", strconv.FormatInt(pid, 10)))
}

func containsText(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func archivedForbiddenTool() error {
	return &ToolError{Code: "ARCHIVED_PURCHASE_PLAN_FORBIDDEN", Message: "仅系统管理员可查询已归档申购计划"}
}

func checkPlanStatusFilter(caller Caller, status []string) ([]string, error) {
	if len(status) == 0 {
		status = []string{domain.PlanStatusNormal}
	}
	if !caller.IsSystemAdmin() && containsText(status, domain.PlanStatusArchived) {
		return nil, archivedForbiddenTool()
	}
	return status, nil
}

// ---------------- 申购计划 ----------------

type searchPurchasePlansArgs struct {
	Keyword             *string  `json:"keyword" v:"max=255"`
	Name                *string  `json:"name" v:"max=128"`
	ModelSpec           *string  `json:"model_spec" v:"max=255"`
	Category            *string  `json:"category" v:"max=64"`
	ActualDemandPerson  *string  `json:"actual_demand_person" v:"max=128"`
	PurchaseResponsible *string  `json:"purchase_responsible" v:"max=128"`
	SubitemNo           *string  `json:"subitem_no" v:"max=64"`
	Status              []string `json:"status"`
	Moved               *bool    `json:"moved"`
	Coded               *bool    `json:"coded"`
	Page                int64    `json:"page" v:"ge=1"`
	PageSize            int64    `json:"page_size" v:"ge=1,max=50"`
}

type getPurchasePlanArgs struct {
	ID int64 `json:"id" v:"required,gt=0"`
}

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

type updatePurchasePlanArgs struct {
	ID                  int64          `json:"id" v:"required,gt=0"`
	Version             int64          `json:"version" v:"required,ge=1"`
	PlanDate            *jtype.Date    `json:"plan_date"`
	MaterialCode        *string        `json:"material_code" v:"blanknil,min=1,max=64"`
	Category            *string        `json:"category" v:"blanknil,min=1,max=64"`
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

func searchPurchasePlans(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := searchPurchasePlansArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	status, err := checkPlanStatusFilter(caller, args.Status)
	if err != nil {
		return nil, err
	}
	page, size := paging(args.Page, args.PageSize)
	moved := false
	if args.Moved != nil {
		moved = *args.Moved
	}
	items, total, err := material.SearchPurchases(s, material.PurchaseSearch{
		Keyword: args.Keyword, Name: args.Name, ModelSpec: args.ModelSpec, Category: args.Category,
		ActualDemandPerson: args.ActualDemandPerson, PurchaseResponsible: args.PurchaseResponsible,
		SubitemNo: args.SubitemNo, Status: status, Coded: args.Coded, Moved: &moved,
		Page: page, PageSize: size,
	})
	if err != nil {
		return nil, err
	}
	reads, err := material.PurchaseReads(s, items)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(reads))
	for i, r := range reads {
		out[i] = planItem(r)
	}
	return pageResult(out, page, size, total), nil
}

func getPurchasePlan(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := getPurchasePlanArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	item, err := material.GetPurchase(s, args.ID)
	if err != nil {
		return nil, err
	}
	if item.StatusValue() == domain.PlanStatusArchived && !caller.IsSystemAdmin() {
		return nil, archivedForbiddenTool()
	}
	read, err := material.PurchaseRead(s, item, nil)
	if err != nil {
		return nil, err
	}
	return map[string]any{"item": planItem(read)}, nil
}

func createPurchasePlan(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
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
	return map[string]any{"item": planItem(read)}, nil
}

func strPtr(v string) *string { return &v }

func updatePurchasePlan(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := updatePurchasePlanArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	changed := args.PlanDate != nil || args.MaterialCode != nil || args.Category != nil ||
		args.Urgency != nil || args.DemandDepartment != nil || args.Name != nil || args.ModelSpec != nil ||
		args.UnitName != nil || args.ActualDemandPerson != nil || args.PurchaseResponsible != nil ||
		args.PlannedQty != nil || args.Usage != nil || args.SubitemNo != nil || args.Remark != nil || args.Status != nil
	if !changed {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "至少提供一个要修改的字段"}
	}
	item, err := material.GetPurchase(s, args.ID)
	if err != nil {
		return nil, err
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
		data.MaterialCode = args.MaterialCode
	}
	if args.Category != nil {
		data.Category = args.Category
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
	return map[string]any{"item": planItem(read)}, nil
}

type listUncodedArgs struct {
	Keyword  *string `json:"keyword" v:"max=255"`
	Name     *string `json:"name" v:"max=128"`
	Page     int64   `json:"page" v:"ge=1"`
	PageSize int64   `json:"page_size" v:"ge=1,max=50"`
}

func listUncodedPurchasePlans(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := listUncodedArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	status, err := checkPlanStatusFilter(caller, nil)
	if err != nil {
		return nil, err
	}
	coded := false
	page, size := paging(args.Page, args.PageSize)
	items, total, err := material.SearchPurchases(s, material.PurchaseSearch{
		Keyword: args.Keyword, Name: args.Name, Status: status, Coded: &coded, Page: page, PageSize: size,
	})
	if err != nil {
		return nil, err
	}
	reads, err := material.PurchaseReads(s, items)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(reads))
	for i, r := range reads {
		out[i] = planItem(r)
	}
	return pageResult(out, page, size, total), nil
}

// ---------------- 转入申购记录 / 申购记录 ----------------

type movePlansArgs struct {
	MaterialIDs       []int64     `json:"material_ids" v:"required,min=1,max=200"`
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

func movePurchasePlansToRecord(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := movePlansArgs{Status: "已申购"}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	for _, id := range args.MaterialIDs {
		if id <= 0 {
			return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "material_ids 必须是正整数"}
		}
		if seen[id] {
			return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "material_ids 不能重复"}
		}
		seen[id] = true
	}
	purchaseDate := today()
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
	data := schema.BatchMovePurchasePlansRequest{MovePurchasePlanRequest: req, MaterialIDs: args.MaterialIDs}
	lines, err := purchaserequest.BatchMovePlansToRecord(s, data)
	if err != nil {
		return nil, err
	}
	bumpPurchaseOptions(s)
	reads := purchaserequest.PurchaseRecordReads(lines)
	items := make([]map[string]any, len(reads))
	for i, r := range reads {
		items[i] = recordItem(r)
	}
	return map[string]any{"items": items, "count": len(items)}, nil
}

type searchPurchaseRecordsArgs struct {
	Keyword             *string `json:"keyword" v:"max=255"`
	Status              *string `json:"status" v:"max=128"`
	PurchaseOrderNo     *string `json:"purchase_order_no" v:"max=255"`
	TraceNo             *string `json:"trace_no" v:"max=255"`
	Name                *string `json:"name" v:"max=128"`
	ModelSpec           *string `json:"model_spec" v:"max=255"`
	Category            *string `json:"category" v:"max=64"`
	Salesperson         *string `json:"salesperson" v:"max=128"`
	ActualDemandPerson  *string `json:"actual_demand_person" v:"max=128"`
	PurchaseResponsible *string `json:"purchase_responsible" v:"max=128"`
	Page                int64   `json:"page" v:"ge=1"`
	PageSize            int64   `json:"page_size" v:"ge=1,max=50"`
}

type getPurchaseRecordArgs struct {
	LineID int64 `json:"line_id" v:"required,gt=0"`
}

func searchPurchaseRecords(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := searchPurchaseRecordsArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	page, size := paging(args.Page, args.PageSize)
	lines, total, err := purchaserequest.SearchPurchaseRecords(s, purchaserequest.RecordSearch{
		Status: args.Status, Keyword: args.Keyword, PurchaseOrderNo: args.PurchaseOrderNo, TraceNo: args.TraceNo,
		Name: args.Name, ModelSpec: args.ModelSpec, Category: args.Category, Salesperson: args.Salesperson,
		ActualDemandPerson: args.ActualDemandPerson, PurchaseResponsible: args.PurchaseResponsible,
		Page: page, PageSize: size,
	})
	if err != nil {
		return nil, err
	}
	reads := purchaserequest.PurchaseRecordReads(lines)
	out := make([]map[string]any, len(reads))
	for i, r := range reads {
		out[i] = recordItem(r)
	}
	return pageResult(out, page, size, total), nil
}

func getPurchaseRecord(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := getPurchaseRecordArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	line, err := purchaserequest.GetPurchaseRecord(s, args.LineID, false)
	if err != nil {
		return nil, err
	}
	return map[string]any{"item": recordItem(purchaserequest.PurchaseRecordRead(line))}, nil
}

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

func updatePurchaseRecord(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := updatePurchaseRecordArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	changed := args.Status != nil || args.PurchaseDate != nil || args.PurchaseOrderNo != nil ||
		args.TraceNo != nil || args.ContractNo != nil || args.VesselNo != nil || args.ConsolidationDate != nil ||
		args.ConsolidationPort != nil || args.SailingDate != nil || args.ContractSignDate != nil ||
		args.UnitPrice != nil || args.Salesperson != nil || args.ActualDemandPerson != nil ||
		args.PurchaseResponsible != nil || args.SubitemNo != nil || args.RecordRemark != nil
	if !changed {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "至少提供一个要修改的字段"}
	}
	line, err := purchaserequest.GetPurchaseRecord(s, args.LineID, true)
	if err != nil {
		return nil, err
	}
	r := purchaserequest.PurchaseRecordRead(line)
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
	return map[string]any{"item": recordItem(purchaserequest.PurchaseRecordRead(updated))}, nil
}

// ---------------- 物料编码库 / 周期性计划 ----------------

type searchMaterialCodesArgs struct {
	Keyword      *string `json:"keyword" v:"max=255"`
	MaterialCode *string `json:"material_code" v:"max=64"`
	Name         *string `json:"name" v:"max=128"`
	ModelSpec    *string `json:"model_spec" v:"max=255"`
	Page         int64   `json:"page" v:"ge=1"`
	PageSize     int64   `json:"page_size" v:"ge=1,max=50"`
}

func searchMaterialCodes(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := searchMaterialCodesArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	page, size := paging(args.Page, args.PageSize)
	items, total, err := codelib.Search(s, codelib.SearchParams{
		Keyword: args.Keyword, MaterialCode: args.MaterialCode, Name: args.Name, ModelSpec: args.ModelSpec,
		Page: page, PageSize: size,
	})
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(items))
	for i, it := range items {
		out[i] = map[string]any{
			"id":            it.ID,
			"material_code": it.MaterialCode,
			"name":          it.Name,
			"model_spec":    it.ModelSpec,
			"unit_name":     it.UnitName,
			"unit_price":    it.UnitPrice,
		}
	}
	return pageResult(out, page, size, total), nil
}

type searchTemplatesArgs struct {
	Keyword   *string `json:"keyword" v:"max=255"`
	Name      *string `json:"name" v:"max=128"`
	ModelSpec *string `json:"model_spec" v:"max=255"`
	Category  *string `json:"category" v:"max=64"`
	Page      int64   `json:"page" v:"ge=1"`
	PageSize  int64   `json:"page_size" v:"ge=1,max=50"`
}

func searchPurchaseTemplates(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := searchTemplatesArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	page, size := paging(args.Page, args.PageSize)
	items, total, err := plantemplate.SearchTemplates(s, plantemplate.Search{
		Keyword: args.Keyword, Name: args.Name, ModelSpec: args.ModelSpec, Category: args.Category,
		Page: page, PageSize: size, SortOrder: "asc",
	})
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(items))
	for i, it := range items {
		out[i] = templateItem(plantemplate.TemplateRead(it))
	}
	return pageResult(out, page, size, total), nil
}

// ---------------- 注册 ----------------

func purchaseTools() []*Tool {
	p := propString
	pageProps := func(extra map[string]any) map[string]any {
		out := map[string]any{
			"page":      propInt("页码，缺省 1"),
			"page_size": propInt("每页条数，缺省 20，上限 50"),
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	return []*Tool{
		{
			Name: "search_purchase_plans", Title: "查询申购计划",
			Description: "按关键字、物资名称、型号、类别、状态等查询申购计划，返回精简列表与分页信息。" +
				"缺省只看「正常」且尚未转入申购记录的计划（status=[\"正常\"], moved=false）；" +
				"查历史可显式传 status 和 moved=true。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true, ReadOnly: true,
			InputSchema: jsonSchemaObject(pageProps(map[string]any{
				"keyword":              p("跨单号、物资名称、型号规格等模糊匹配"),
				"name":                 p("物资名称模糊匹配"),
				"model_spec":           p("型号规格模糊匹配"),
				"category":             p("物资类别，如 工具 / 消耗物资 / 备品备件"),
				"actual_demand_person": p("提报员工"),
				"purchase_responsible": p("实际需求人"),
				"subitem_no":           p("子项号"),
				"status": map[string]any{"type": "array", "description": "状态列表，缺省 [\"正常\"]；非管理员不可查「已归档」",
					"items": map[string]any{"type": "string", "enum": []any{"正常", "暂不申购", "已归档"}}},
				"moved": propBool("是否已转入申购记录，缺省 false"),
				"coded": propBool("是否已有物料编码"),
			})),
			OutputSchema: listOutputSchema("申购计划列表"),
			handler:      searchPurchasePlans,
		},
		{
			Name: "get_purchase_plan", Title: "查看申购计划详情",
			Description: "按申购计划 id 查看详情（包含 id / version / 单号 / 状态 / 是否已转入等）。",
			Module:      modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true, ReadOnly: true,
			InputSchema:  jsonSchemaObject(map[string]any{"id": propInt("申购计划 id，来自查询结果")}, "id"),
			OutputSchema: jsonSchemaObject(map[string]any{"item": map[string]any{"type": "object"}}),
			handler:      getPurchasePlan,
		},
		{
			Name: "create_purchase_plan", Title: "新增申购计划",
			Description: "新增一条申购计划。plan_date 缺省今天，status 缺省「正常」，urgency 缺省「正常」，" +
				"demand_department 缺省「HXNI 检修维护部」。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:write", RequiresProject: true,
			InputSchema: jsonSchemaObject(map[string]any{
				"name":                 p("物资名称（必须）"),
				"model_spec":           p("型号规格（必须）"),
				"unit_name":            p("计量单位（必须）"),
				"planned_qty":          propDecimal("计划数量，必须大于 0，最多 1 位小数"),
				"usage":                p("用途（必须）"),
				"plan_date":            map[string]any{"type": "string", "format": "date", "description": "需求日期，缺省今天"},
				"material_code":        p("物料编码，可空"),
				"category":             p("物资类别"),
				"urgency":              propEnum("紧急程度，缺省「正常」", "正常", "紧急", "非常紧急"),
				"demand_department":    p("需求部门，缺省「HXNI 检修维护部」"),
				"actual_demand_person": p("提报员工"),
				"purchase_responsible": p("实际需求人"),
				"subitem_no":           p("子项号"),
				"remark":               p("备注"),
				"status":               propEnum("状态，缺省「正常」", "正常", "暂不申购", "已归档"),
			}, "name", "model_spec", "unit_name", "planned_qty", "usage"),
			OutputSchema: jsonSchemaObject(map[string]any{"item": map[string]any{"type": "object"}}),
			handler:      createPurchasePlan,
		},
		{
			Name: "update_purchase_plan", Title: "编辑申购计划",
			Description: "按 id 与 version 修改一条申购计划，只传需要修改的字段。需先用查询拿到最新 version（乐观锁）。",
			Module:      modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:write", RequiresProject: true,
			InputSchema: jsonSchemaObject(map[string]any{
				"id":                   propInt("申购计划 id"),
				"version":              propInt("列表 / 详情返回的版本号（乐观锁）"),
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
			}, "id", "version"),
			OutputSchema: jsonSchemaObject(map[string]any{"item": map[string]any{"type": "object"}}),
			handler:      updatePurchasePlan,
		},
		{
			Name: "list_uncoded_purchase_plans", Title: "查询未编码物资",
			Description: "列出还没有物料编码的申购计划（固定 coded=false，默认 status=[\"正常\"]，不按是否转入限制）。",
			Module:      modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true, ReadOnly: true,
			InputSchema: jsonSchemaObject(pageProps(map[string]any{
				"keyword": p("跨单号、物资名称、型号规格等模糊匹配"),
				"name":    p("物资名称模糊匹配"),
			})),
			OutputSchema: listOutputSchema("未编码申购计划列表"),
			handler:      listUncodedPurchasePlans,
		},
		{
			Name: "move_purchase_plans_to_record", Title: "转入申购记录",
			Description: "把一批申购计划转入申购记录。purchase_date 缺省今天，status 缺省「已申购」；" +
				"material_ids 来自查询结果，未编码或已转入的计划会报错。",
			Module: modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:write", RequiresProject: true,
			InputSchema: jsonSchemaObject(map[string]any{
				"material_ids": map[string]any{"type": "array", "minItems": 1, "maxItems": 200,
					"description": "申购计划 id 列表", "items": map[string]any{"type": "integer"}},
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
			}, "material_ids"),
			OutputSchema: jsonSchemaObject(map[string]any{
				"items": map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
				"count": propInt("转入的记录行数"),
			}),
			handler: movePurchasePlansToRecord,
		},
		{
			Name: "search_purchase_records", Title: "查询申购记录",
			Description: "按关键字、状态、采购单号、追溯号、物资名称、业务员等查询申购记录（采购进度），返回精简列表与分页信息。",
			Module:      modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true, ReadOnly: true,
			InputSchema: jsonSchemaObject(pageProps(map[string]any{
				"keyword":              p("跨单号、物资、单据号等模糊匹配"),
				"status":               p("申购状态，如 已申购 / 已到货 / 已入库"),
				"purchase_order_no":    p("采购单号"),
				"trace_no":             p("追溯号"),
				"name":                 p("物资名称"),
				"model_spec":           p("型号规格"),
				"category":             p("物资类别"),
				"salesperson":          p("业务员"),
				"actual_demand_person": p("提报员工"),
				"purchase_responsible": p("实际需求人"),
			})),
			OutputSchema: listOutputSchema("申购记录列表"),
			handler:      searchPurchaseRecords,
		},
		{
			Name: "get_purchase_record", Title: "查看申购记录详情",
			Description: "按 line_id 查看一条申购记录详情，包含 version（编辑时用于乐观锁）。",
			Module:      modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true, ReadOnly: true,
			InputSchema:  jsonSchemaObject(map[string]any{"line_id": propInt("申购记录行 id，来自查询结果")}, "line_id"),
			OutputSchema: jsonSchemaObject(map[string]any{"item": map[string]any{"type": "object"}}),
			handler:      getPurchaseRecord,
		},
		{
			Name: "update_purchase_record", Title: "编辑申购记录",
			Description: "按 line_id 与 version 修改一条申购记录，只传需要修改的字段。需先用查询拿到最新 version（乐观锁）。",
			Module:      modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:write", RequiresProject: true,
			InputSchema: jsonSchemaObject(map[string]any{
				"line_id":              propInt("申购记录行 id"),
				"version":              propInt("详情 / 列表返回的版本号（乐观锁）"),
				"status":               p("申购状态，如 已申购 / 已到货 / 已入库"),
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
			}, "line_id", "version"),
			OutputSchema: jsonSchemaObject(map[string]any{"item": map[string]any{"type": "object"}}),
			handler:      updatePurchaseRecord,
		},
		{
			Name: "search_material_codes", Title: "查询物料编码库",
			Description: "按物料编码、名称、型号规格查询物料编码库，用于给申购计划补物料编码。",
			Module:      modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true, ReadOnly: true,
			InputSchema: jsonSchemaObject(pageProps(map[string]any{
				"keyword":       p("跨编码、名称、型号规格模糊匹配"),
				"material_code": p("物料编码"),
				"name":          p("物资名称"),
				"model_spec":    p("型号规格"),
			})),
			OutputSchema: listOutputSchema("物料编码列表"),
			handler:      searchMaterialCodes,
		},
		{
			Name: "search_purchase_templates", Title: "查询周期性计划模板",
			Description: "查询周期性申购计划模板，返回精简列表与分页信息。",
			Module:      modulePurchase, ModuleKey: modulePurchaseKey, PermissionKey: "purchase:read", RequiresProject: true, ReadOnly: true,
			InputSchema: jsonSchemaObject(pageProps(map[string]any{
				"keyword":    p("关键字"),
				"name":       p("物资名称"),
				"model_spec": p("型号规格"),
				"category":   p("物资类别"),
			})),
			OutputSchema: listOutputSchema("周期性计划模板列表"),
			handler:      searchPurchaseTemplates,
		},
	}
}

func listOutputSchema(desc string) map[string]any {
	return jsonSchemaObject(map[string]any{
		"items": map[string]any{"type": "array", "description": desc,
			"items": map[string]any{"type": "object"}},
		"total":     propInt("总条数"),
		"page":      propInt("当前页码"),
		"page_size": propInt("每页条数"),
		"has_more":  propBool("是否还有下一页"),
	}, "items", "total", "page", "page_size", "has_more")
}
