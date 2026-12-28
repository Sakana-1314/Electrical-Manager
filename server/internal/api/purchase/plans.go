package purchase

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/cache"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/codelib"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/excelexport"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/exportjob"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/file"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/huaxing"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/material"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/price"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/purchaserequest"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

const planSearchFields = "plan_date|material_code|category|name|model_spec|unit_name|planned_qty|usage|subitem_no|remark"

// planResultHeaders 申购计划结果导出列 → 表头。
var planResultHeaders = map[string]string{
	"plan_date":            "需求日期",
	"material_code":        "物料编码",
	"category":             "类别",
	"urgency":              "紧急程度",
	"demand_department":    "需求部门",
	"name":                 "名称",
	"model_spec":           "型号规格",
	"planned_qty":          "计划数量",
	"unit_name":            "计量单位",
	"actual_demand_person": "提报员工",
	"purchase_responsible": "实际需求人",
	"subitem_no":           "子项号",
	"usage":                "用途",
	"images":               "图片",
}

func archivedForbidden() error {
	return apperr.New("ARCHIVED_PURCHASE_PLAN_FORBIDDEN", "仅系统管理员可查询已归档申购计划").WithStatus(403)
}

func isSystemAdmin(c *web.Ctx) bool { return auth.HasPermission(c, domain.PermSystemAdmin) }

func containsStr(items []string, s string) bool {
	for _, it := range items {
		if it == s {
			return true
		}
	}
	return false
}

// normalStatusFor 非系统管理员只能看「正常」状态的计划（nil 表示不过滤）。
func normalStatusFor(c *web.Ctx) *string {
	if isSystemAdmin(c) {
		return nil
	}
	v := domain.PlanStatusNormal
	return &v
}

// purchaseOptionsVersion 是申购筛选项（计划 / 记录 / 模板）的缓存版本作用域；
// 写操作（含系统上下文跨项目写入）统一递增全局版本，三个接口的所有参数变体与各项目视图一起失效。
func purchaseOptionsVersion(c *web.Ctx) string {
	return common.PurchaseOptionsScope(0)
}

// imagePaths 计划 / 记录附带的、磁盘上真实存在的原图路径（缺失的跳过）。
func imagePaths(images []material.Image) excelexport.ImagePaths {
	out := excelexport.ImagePaths{}
	for _, img := range images {
		if file.FileExists(img.File.ID) {
			out = append(out, file.FilePath(img.File.ID))
		}
	}
	return out
}

func imageCount(rows []map[string]any) int {
	n := 0
	for _, r := range rows {
		if paths, ok := r["images"].(excelexport.ImagePaths); ok {
			n += len(paths)
		}
	}
	return n
}

func listMaterials(c *web.Ctx) error {
	p := c.Params()
	page, size := p.Page()
	keyword := p.QueryStr("keyword", "")
	searchField := p.QueryStr("search_field", "oneof="+planSearchFields)
	searchValue := p.QueryStr("search_value", "max=255")
	name := p.QueryStr("name", "max=128")
	modelSpec := p.QueryStr("model_spec", "max=255")
	materialCode := p.QueryStr("material_code", "max=64")
	actualDemandPerson := p.QueryStr("actual_demand_person", "max=128")
	emptyActualDemandPerson := p.QueryBool("empty_actual_demand_person", false)
	purchaseResponsible := p.QueryStr("purchase_responsible", "max=128")
	subitemNo := p.QueryStr("subitem_no", "max=64")
	emptySubitemNo := p.QueryBool("empty_subitem_no", false)
	category := p.QueryStr("category", "max=64")
	urgency := p.QueryStr("urgency", "max=64")
	demandDepartment := p.QueryStr("demand_department", "max=128")
	planDateFrom := p.QueryDate("plan_date_from")
	planDateTo := p.QueryDate("plan_date_to")
	status := p.QueryStrList("status", "oneof=正常|暂不申购|已归档")
	coded := p.QueryBoolPtr("coded")
	sortBy := p.QueryStr("sort_by", "oneof="+schema.PurchasePlanResultColumns)
	sortOrder := p.QueryStrDefault("sort_order", "asc", "oneof=asc|desc")
	if err := p.Err(); err != nil {
		return err
	}
	if !isSystemAdmin(c) {
		if containsStr(status, domain.PlanStatusArchived) {
			return archivedForbidden()
		}
		if len(status) == 0 {
			status = []string{domain.PlanStatusNormal}
		}
	}
	items, total, err := material.SearchPurchases(c.DB, material.PurchaseSearch{
		Keyword: keyword, SearchField: searchField, SearchValue: searchValue, Name: name, ModelSpec: modelSpec,
		MaterialCode:       materialCode,
		ActualDemandPerson: actualDemandPerson, EmptyActualDemandPerson: emptyActualDemandPerson,
		PurchaseResponsible: purchaseResponsible, SubitemNo: subitemNo, EmptySubitemNo: emptySubitemNo,
		Category: category, Urgency: urgency, DemandDepartment: demandDepartment,
		PlanDateFrom: planDateFrom, PlanDateTo: planDateTo,
		Status: status, Coded: coded, Page: page, PageSize: size,
		SortBy: sortBy, SortOrder: sortOrder,
	})
	if err != nil {
		return err
	}
	return c.OK(schema.NewPage(material.PurchaseReads(items), page, size, total))
}

func materialFilterOptions(c *web.Ctx) error {
	status := normalStatusFor(c)
	statusKey := "all"
	if status != nil {
		statusKey = *status
	}
	scope := cache.Scope("purchase", "plan-options", strconv.FormatInt(c.ProjectID, 10), statusKey)
	out, err := cache.GetOrLoadVersioned(c.Std(), scope, purchaseOptionsVersion(c), 5*time.Minute,
		func(context.Context) (schema.PurchaseFilterOptions, error) {
			persons, responsibles, departments, subitems, urgencies, categories, err := material.PurchaseFilterOptions(c.DB, status)
			if err != nil {
				return schema.PurchaseFilterOptions{}, err
			}
			return schema.PurchaseFilterOptions{
				ActualDemandPersons: persons, PurchaseResponsibles: responsibles, DemandDepartments: departments,
				SubitemNos: subitems, Urgencies: urgencies, Categories: categories,
			}, nil
		})
	if err != nil {
		return err
	}
	return c.OK(out)
}

func createMaterial(c *web.Ctx) error {
	p := c.Params()
	data := schema.NewPurchaseMaterialCreate()
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	item, err := material.CreatePurchase(c.DB, data, isSystemAdmin(c))
	if err != nil {
		return err
	}
	return c.Created(material.PurchaseRead(item))
}

func userIDPtr(c *web.Ctx) *int64 {
	id := auth.User(c).ID
	return &id
}

// exportMaterialResults 查询结果导出（含图片，耗时较长）：202 秒回任务，渲染在后台异步执行。
func exportMaterialResults(c *web.Ctx) error {
	p := c.Params()
	data := schema.NewPurchasePlanResultExportRequest()
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	exportStatus := data.StatusList()
	if !isSystemAdmin(c) {
		if containsStr(exportStatus, domain.PlanStatusArchived) {
			return archivedForbidden()
		}
		if len(exportStatus) == 0 {
			exportStatus = []string{domain.PlanStatusNormal}
		}
	}
	job, err := exportjob.EnqueueExport(c.DB, "PURCHASE_PLAN_RESULTS", data, materialExportProcessor(data, exportStatus, c.ProjectID), userIDPtr(c))
	if err != nil {
		return err
	}
	return c.JSON(202, job)
}

// exportSession 按导出请求捕获的项目上下文返回查询会话：0 表示全部项目（系统上下文）。
// 导出任务在后台用系统会话执行，必须显式恢复请求时的项目筛选。
func exportSession(s *db.Session, projectID int64) *db.Session {
	if projectID > 0 {
		return s.WithProject(projectID)
	}
	return s
}

func exportLimitExceeded(total int64) error {
	return apperr.New("EXPORT_RESULT_LIMIT_EXCEEDED", fmt.Sprintf("查询结果超过 %d 行，请缩小筛选范围后导出", common.ExportRowLimit)).
		WithStatus(400).WithDetails(apperr.D{"total": total, "limit": common.ExportRowLimit})
}

// materialExportProcessor 申购计划导出处理器：查库 + 拼行 + 渲染图片 Excel。
// projectID 为请求时筛选的项目（0 表示全部项目）。
func materialExportProcessor(data schema.PurchasePlanResultExportRequest, exportStatus []string, projectID int64) exportjob.Processor {
	return func(ctx context.Context, s *db.Session, target string) (map[string]any, error) {
		items, total, err := material.SearchPurchases(exportSession(s, projectID), material.PurchaseSearch{
			Name: data.Name, ModelSpec: data.ModelSpec, ActualDemandPerson: data.ActualDemandPerson,
			EmptyActualDemandPerson: data.EmptyActualDemandPerson, SubitemNo: data.SubitemNo,
			EmptySubitemNo: data.EmptySubitemNo, Category: data.Category, Status: exportStatus,
			Page: 1, PageSize: common.ExportRowLimit + 1, SortBy: data.SortBy, SortOrder: data.SortOrder,
		})
		if err != nil {
			return nil, err
		}
		if total > common.ExportRowLimit {
			return nil, exportLimitExceeded(total)
		}
		rows := make([]map[string]any, 0, len(items))
		for _, it := range items {
			rows = append(rows, map[string]any{
				"plan_date": it.PlanDate, "material_code": it.MaterialCode, "category": it.Category,
				"urgency": it.Urgency, "demand_department": it.DemandDepartment, "name": it.Name, "model_spec": it.ModelSpec,
				"planned_qty": it.PlannedQty, "unit_name": it.UnitName, "actual_demand_person": it.ActualDemandPerson,
				"purchase_responsible": it.PurchaseResponsible, "subitem_no": it.SubitemNo, "usage": it.Usage,
				"images": imagePaths(it.Images),
			})
		}
		columns := make([]excelexport.Column, len(data.Columns))
		for i, key := range data.Columns {
			columns[i] = excelexport.Column{Key: key, Label: planResultHeaders[key]}
		}
		var filename string
		if err := excelexport.WriteExportFileFrom(target, func(w io.Writer) error {
			var err error
			filename, err = excelexport.RenderResultExcelTo(w, "申购计划导出", columns, rows)
			return err
		}); err != nil {
			return nil, err
		}
		return map[string]any{"download_filename": filename, "rows": len(rows), "image_count": imageCount(rows)}, nil
	}
}

func exportUncodedMaterials(c *web.Ctx) error {
	p := c.Params()
	keyword := p.QueryStr("keyword", "")
	if err := p.Err(); err != nil {
		return err
	}
	coded := false
	normal := domain.PlanStatusNormal
	// 未编码物资导出是跨全部项目的全局导出，固定使用系统上下文，不按 project_id 筛选。
	materials, err := material.PurchasesForExport(c.DB.System(), material.PurchaseExportFilter{Keyword: keyword, Coded: &coded, Status: &normal})
	if err != nil {
		return err
	}
	rows := make([]map[string]any, len(materials))
	for i, it := range materials {
		rows[i] = map[string]any{
			"serial": i + 1, "name": it.Name, "model_spec": it.ModelSpec, "unit_name": it.UnitName,
			"warranty_managed": "否", "asset_category": "非资产", "application_reason": "当前无准确编码对应，需要新增编码",
			"department": "HXNI 检修维护部", "actual_demand_person": it.ActualDemandPerson,
		}
	}
	content, filename, err := excelexport.RenderExcel("material-code-application.json", rows)
	if err != nil {
		return err
	}
	return excelexport.ExcelResponse(c, content, filename)
}

// localDatePlus date.today() + timedelta(days=n)（服务器本地时区）。
func localDatePlus(days int) jtype.Date {
	return jtype.DateOf(time.Now().AddDate(0, 0, days))
}

func exportPurchaseApplication(c *web.Ctx) error {
	p := c.Params()
	var data schema.PurchasePlanExportRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	materials, err := material.PurchasesForExport(c.DB.System(), material.PurchaseExportFilter{MaterialIDs: data.MaterialIDs, Status: normalStatusFor(c)})
	if err != nil {
		return err
	}
	if err := material.ValidatePurchaseApplicationExport(materials); err != nil {
		return err
	}
	codes := make([]string, 0, len(materials))
	for _, it := range materials {
		if it.MaterialCode != nil && *it.MaterialCode != "" {
			codes = append(codes, *it.MaterialCode)
		}
	}
	recorded, err := purchaserequest.RecordedMaterialCodes(c.DB.System(), codes)
	if err != nil {
		return err
	}
	materialModels, err := codelib.ModelSpecsByCodes(c.DB.System(), codes)
	if err != nil {
		return err
	}
	rows := make([]map[string]any, len(materials))
	for i, it := range materials {
		overLimitReason := "首次申购"
		if it.MaterialCode != nil && recorded[*it.MaterialCode] {
			overLimitReason = "物料需求增加"
		}
		materialModel, planModelDisplay := purchaseModelFields(it, materialModels)
		rows[i] = map[string]any{
			"material_code": it.MaterialCode, "name": it.Name, "planned_qty": it.PlannedQty,
			"purchase_responsible": it.PurchaseResponsible, "demand_department": it.DemandDepartment,
			"required_arrival_date": localDatePlus(90), "urgency": it.Urgency, "usage": it.Usage,
			"over_limit_reason": overLimitReason, "remark": it.Remark, "subitem_no": it.SubitemNo,
			"material_model": materialModel, "plan_model_display": planModelDisplay,
		}
	}
	content, filename, err := excelexport.RenderExcel("purchase-application.json", rows)
	if err != nil {
		return err
	}
	return excelexport.ExcelResponse(c, content, filename)
}

// purchaseModelFields 取导出表格的「物料型号」「计划型号」：物料型号来自编码库，
// 计划型号与之一致（去除首尾空白后）时显示「一致」，编码未收录或物料型号为空时保留计划型号。
func purchaseModelFields(it *material.Purchase, materialModels map[string]string) (string, string) {
	materialModel := ""
	if it.MaterialCode != nil {
		materialModel = materialModels[strings.TrimSpace(*it.MaterialCode)]
	}
	planModelDisplay := it.ModelSpec
	if materialModel != "" && materialModel == strings.TrimSpace(it.ModelSpec) {
		planModelDisplay = "一致"
	}
	return materialModel, planModelDisplay
}

// exportPurchaseApproval 申购评审表导出：请求期做必填校验，202 秒回任务。
func exportPurchaseApproval(c *web.Ctx) error {
	p := c.Params()
	var data schema.PurchasePlanExportRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	exportStatus := normalStatusFor(c)
	materials, err := material.PurchasesForExport(c.DB.System(), material.PurchaseExportFilter{MaterialIDs: data.MaterialIDs, Status: exportStatus})
	if err != nil {
		return err
	}
	if err := material.ValidatePurchaseApprovalExport(materials); err != nil {
		return err
	}
	job, err := exportjob.EnqueueExport(c.DB, "PURCHASE_APPROVAL", data, approvalExportProcessor(data, exportStatus), userIDPtr(c))
	if err != nil {
		return err
	}
	return c.JSON(202, job)
}

// approvalExportProcessor 申购评审表导出处理器：查库 + 必填校验 + 渲染后写盘。
func approvalExportProcessor(data schema.PurchasePlanExportRequest, exportStatus *string) exportjob.Processor {
	return func(ctx context.Context, s *db.Session, target string) (map[string]any, error) {
		materials, err := material.PurchasesForExport(s, material.PurchaseExportFilter{MaterialIDs: data.MaterialIDs, Status: exportStatus})
		if err != nil {
			return nil, err
		}
		if err := material.ValidatePurchaseApprovalExport(materials); err != nil {
			return nil, err
		}
		codes := make([]string, 0, len(materials))
		seen := map[string]bool{}
		for _, it := range materials {
			if it.MaterialCode != nil && *it.MaterialCode != "" && !seen[*it.MaterialCode] {
				seen[*it.MaterialCode] = true
				codes = append(codes, *it.MaterialCode)
			}
		}
		stockQuantities, err := huaxing.QuantitiesByMaterialCodes(s, codes)
		if err != nil {
			return nil, err
		}
		inTransitQuantities, err := purchaserequest.InTransitQuantitiesByMaterialCodes(s, codes)
		if err != nil {
			return nil, err
		}
		unitPrices, err := price.LoadUnitPrices(s, codes)
		if err != nil {
			return nil, err
		}
		zero := jtype.D(decimal.Zero)
		rate := decimal.NewFromInt(7)
		rows := make([]map[string]any, 0, len(materials))
		for i, it := range materials {
			var stockQty, inTransitQty, unitPrice, totalRMB, totalUSD any
			if it.MaterialCode != nil && *it.MaterialCode != "" {
				code := *it.MaterialCode
				stockQty = zero
				if v, ok := stockQuantities[code]; ok {
					stockQty = v
				}
				inTransitQty = zero
				if v, ok := inTransitQuantities[code]; ok {
					inTransitQty = v
				}
				totalRMB, totalUSD = zero, zero
				if p, ok := unitPrices[code]; ok {
					unitPrice = p
					total := jtype.D(it.PlannedQty.Mul(p.Decimal))
					totalRMB = total
					totalUSD = jtype.D(total.Div(rate))
				}
			}
			rows = append(rows, map[string]any{
				"serial": i + 1, "material_code": it.MaterialCode, "name": it.Name, "model_spec": it.ModelSpec,
				"planned_qty": it.PlannedQty, "unit_name": it.UnitName, "purchase_responsible": it.PurchaseResponsible,
				"department": "HXNI 检修维护部", "usage": it.Usage,
				"stock_qty": stockQty, "in_transit_qty": inTransitQty,
				"unit_price": unitPrice, "total_rmb": totalRMB, "total_usd": totalUSD,
				"required_arrival_date": localDatePlus(80), "urgency": it.Urgency, "remark": it.Remark,
				"subitem_no": it.SubitemNo,
			})
		}
		var filename string
		if err := excelexport.WriteExportFileFrom(target, func(w io.Writer) error {
			var err error
			filename, err = excelexport.RenderExcelTo(w, "purchase-approval.json", rows)
			return err
		}); err != nil {
			return nil, err
		}
		return map[string]any{"download_filename": filename, "rows": len(rows), "image_count": imageCount(rows)}, nil
	}
}

func batchMoveToRecord(c *web.Ctx) error {
	p := c.Params()
	raw, _ := c.RawBody()
	data := schema.DecodeBatchMovePurchasePlans(p, raw)
	if err := p.Err(); err != nil {
		return err
	}
	lines, err := purchaserequest.BatchMovePlansToRecord(c.DB, data, isSystemAdmin(c))
	if err != nil {
		return err
	}
	return c.OK(purchaserequest.PurchaseRecordReads(lines))
}

func copyMaterials(c *web.Ctx) error {
	p := c.Params()
	var data schema.PurchasePlanCopyRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	items, err := material.CopyPurchases(c.DB, data.MaterialIDs, isSystemAdmin(c))
	if err != nil {
		return err
	}
	return c.OK(material.PurchaseReads(items))
}

func batchUpdateMaterials(c *web.Ctx) error {
	p := c.Params()
	var data schema.BatchUpdatePurchasePlansRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	items, err := material.BatchUpdatePurchases(c.DB, data, isSystemAdmin(c))
	if err != nil {
		return err
	}
	return c.OK(material.PurchaseReads(items))
}

// reorderMaterials 调整申购计划展示顺序：ids 为当前页按新顺序排列的计划 id。
// 行锁与 sort_order 重排都在 material.ReorderPurchases 内完成，处理器返回后统一提交事务。
func reorderMaterials(c *web.Ctx) error {
	p := c.Params()
	var data schema.PurchaseReorderRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	if err := material.ReorderPurchases(c.DB, data.IDs); err != nil {
		return err
	}
	return c.NoContent()
}

func materialDetail(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("material_id")
	if err := p.Err(); err != nil {
		return err
	}
	item, err := material.GetPurchase(c.DB, id)
	if err != nil {
		return err
	}
	if item.StatusValue() == domain.PlanStatusArchived && !isSystemAdmin(c) {
		return archivedForbidden()
	}
	return c.OK(material.PurchaseRead(item))
}

func updateMaterial(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("material_id")
	data := schema.NewPurchaseMaterialUpdate()
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	item, err := material.GetPurchase(c.DB, id)
	if err != nil {
		return err
	}
	if item, err = material.UpdatePurchase(c.DB, item, data, isSystemAdmin(c)); err != nil {
		return err
	}
	return c.OK(material.PurchaseRead(item))
}

func deleteMaterial(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("material_id")
	ifMatch := p.IfMatch()
	if err := p.Err(); err != nil {
		return err
	}
	item, err := material.GetPurchase(c.DB, id)
	if err != nil {
		return err
	}
	if err := material.DeletePurchase(c.DB, item, ifMatch, isSystemAdmin(c)); err != nil {
		return err
	}
	return c.NoContent()
}

func moveToRecord(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("material_id")
	data := schema.NewMovePurchasePlanRequest()
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	line, err := purchaserequest.MovePlanToRecord(c.DB, id, data, isSystemAdmin(c))
	if err != nil {
		return err
	}
	return c.OK(purchaserequest.PurchaseRecordRead(line))
}
