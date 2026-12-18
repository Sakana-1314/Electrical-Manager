// Package plantemplate 对应原 services/purchase_plan_template_service.py + repositories/purchase_plan_template_repository.py：
// 周期性计划（申购计划模板）维护与「一键生成申购计划」。
//
// 「生成申购计划」把模板完整复制为一条新的 purchase_material（plan_date / status 在生成时赋值，
// plan_date = 生成当天），模板本身不删除、可反复使用，也不改动既有申购计划。
package plantemplate

import (
	"database/sql"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/material"
)

// Template 是带图片关系的周期性计划。
type Template struct {
	model.PurchasePlanTemplate
	Images []material.Image
}

type imageRow struct {
	OwnerID   int64 `db:"link_owner_id"`
	SortOrder int64 `db:"link_sort_order"`
	model.FileObject
}

func loadImages(s *db.Session, ids []int64) (map[int64][]material.Image, error) {
	out := map[int64][]material.Image{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []imageRow
	q := "SELECT i.plan_id AS link_owner_id, i.sort_order AS link_sort_order, " + model.Prefixed("f", model.ColsFileObject) +
		" FROM purchase_plan_template_image i JOIN file_object f ON f.id = i.file_id WHERE i.plan_id IN (?)" +
		" ORDER BY i.plan_id, i.sort_order"
	if err := s.SelectIn(&rows, q, ids); err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.OwnerID] = append(out[r.OwnerID], material.Image{FileID: r.FileObject.ID, SortOrder: r.SortOrder, File: r.FileObject})
	}
	return out, nil
}

// LoadRelations 批量加载图片。
func LoadRelations(s *db.Session, items []*Template) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	images, err := loadImages(s, ids)
	if err != nil {
		return err
	}
	for _, it := range items {
		it.Images = images[it.ID]
		if it.Images == nil {
			it.Images = []material.Image{}
		}
	}
	return nil
}

// TemplateRead 对应 template_read。
func TemplateRead(t *Template) schema.PurchasePlanTemplateRead {
	return schema.PurchasePlanTemplateRead{
		ID: t.ID, MaterialCode: t.MaterialCode, Category: t.Category, Urgency: t.Urgency,
		DemandDepartment: t.DemandDepartment, Name: t.Name, ModelSpec: t.ModelSpec, UnitName: t.UnitName,
		ActualDemandPerson: t.ActualDemandPerson, PurchaseResponsible: t.PurchaseResponsible, PlannedQty: t.PlannedQty,
		Usage: t.Usage, SubitemNo: t.SubitemNo, Remark: t.Remark, Images: material.FileReads(t.Images),
		CreatedAt: schema.NewAwareTime(t.CreatedAt), UpdatedAt: schema.NewAwareTime(t.UpdatedAt), Version: t.Version,
	}
}

// GetTemplate 对应 get_template：不存在报 NOT_FOUND「周期性计划不存在」。
func GetTemplate(s *db.Session, templateID int64) (*Template, error) {
	var row model.PurchasePlanTemplate
	ok, err := s.Find(&row, "SELECT "+model.ColsPurchasePlanTemplate+" FROM purchase_plan_template WHERE id = ?", templateID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.NotFound("周期性计划")
	}
	t := &Template{PurchasePlanTemplate: row}
	if err := LoadRelations(s, []*Template{t}); err != nil {
		return nil, err
	}
	return t, nil
}

func imagesFromFiles(files []model.FileObject) []material.Image {
	out := make([]material.Image, len(files))
	for i, f := range files {
		out[i] = material.Image{FileID: f.ID, SortOrder: int64(i), File: f}
	}
	return out
}

func insertImages(s *db.Session, table, ownerCol string, ownerID int64, images []material.Image) error {
	if len(images) == 0 {
		return nil
	}
	values := make([]string, len(images))
	args := make([]any, 0, len(images)*3)
	for i, img := range images {
		values[i] = "(?, ?, ?)"
		args = append(args, ownerID, img.FileID, img.SortOrder)
	}
	_, err := s.Exec("INSERT INTO "+table+" ("+ownerCol+", file_id, sort_order) VALUES "+strings.Join(values, ", "), args...)
	return err
}

func firstNonEmpty(p *string, fallback string) string {
	if p != nil && *p != "" {
		return *p
	}
	return fallback
}

// CreateTemplate 对应 create_template。
func CreateTemplate(s *db.Session, data schema.PurchasePlanTemplateCreate) (*Template, error) {
	responsible := firstNonEmpty(data.PurchaseResponsible, "\\")
	if err := common.ValidateQuantityPrecision(data.PlannedQty); err != nil {
		return nil, err
	}
	files, err := material.Files(s, data.ImageIDs)
	if err != nil {
		return nil, err
	}
	now := common.UTCNow()
	t := model.PurchasePlanTemplate{
		MaterialCode: data.MaterialCode, Category: data.Category, Urgency: data.Urgency,
		DemandDepartment: data.DemandDepartment, Name: data.Name, ModelSpec: data.ModelSpec, UnitName: data.UnitName,
		ActualDemandPerson: firstNonEmpty(data.ActualDemandPerson, responsible), PurchaseResponsible: responsible,
		PlannedQty: data.PlannedQty, Usage: data.Usage, SubitemNo: data.SubitemNo, Remark: data.Remark,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	id, err := s.Insert("INSERT INTO purchase_plan_template (material_code, category, urgency, demand_department, name, model_spec, unit_name, actual_demand_person, purchase_responsible, planned_qty, `usage`, subitem_no, remark, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		t.MaterialCode, t.Category, t.Urgency, t.DemandDepartment, t.Name, t.ModelSpec, t.UnitName, t.ActualDemandPerson,
		t.PurchaseResponsible, t.PlannedQty, t.Usage, t.SubitemNo, t.Remark,
		t.CreatedAt, t.UpdatedAt, t.Version)
	if err != nil {
		return nil, err
	}
	t.ID = id
	images := imagesFromFiles(files)
	if err := insertImages(s, "purchase_plan_template_image", "plan_id", id, images); err != nil {
		return nil, err
	}
	common.BumpPurchaseOptions(s)
	return &Template{PurchasePlanTemplate: t, Images: images}, nil
}

// UpdateTemplate 对应 update_template：image_ids 为 nil 时不动图片。
func UpdateTemplate(s *db.Session, t *Template, data schema.PurchasePlanTemplateUpdate) (*Template, error) {
	v := data.Version
	if err := apperr.ValidateVersion(&v, t.Version); err != nil {
		return nil, err
	}
	responsible := firstNonEmpty(data.PurchaseResponsible, t.PurchaseResponsible)
	if err := common.ValidateQuantityPrecision(data.PlannedQty); err != nil {
		return nil, err
	}
	var files []model.FileObject
	var err error
	if data.ImageIDs != nil {
		if files, err = material.Files(s, *data.ImageIDs); err != nil {
			return nil, err
		}
	}
	t.MaterialCode = data.MaterialCode
	t.Category = data.Category
	t.Urgency = data.Urgency
	t.DemandDepartment = data.DemandDepartment
	t.Name = data.Name
	t.ModelSpec = data.ModelSpec
	t.UnitName = data.UnitName
	t.PlannedQty = data.PlannedQty
	t.Usage = data.Usage
	t.SubitemNo = data.SubitemNo
	t.Remark = data.Remark
	if data.ActualDemandPerson != nil {
		t.ActualDemandPerson = *data.ActualDemandPerson
	}
	t.PurchaseResponsible = responsible
	prevVersion := t.Version
	t.Version++
	t.UpdatedAt = common.UTCNow()
	res, err := s.Exec("UPDATE purchase_plan_template SET material_code = ?, category = ?, urgency = ?, demand_department = ?, name = ?, model_spec = ?, unit_name = ?, actual_demand_person = ?, purchase_responsible = ?, planned_qty = ?, `usage` = ?, subitem_no = ?, remark = ?, version = ?, updated_at = ? WHERE id = ? AND version = ?",
		t.MaterialCode, t.Category, t.Urgency, t.DemandDepartment, t.Name, t.ModelSpec, t.UnitName, t.ActualDemandPerson,
		t.PurchaseResponsible, t.PlannedQty, t.Usage, t.SubitemNo, t.Remark, t.Version, t.UpdatedAt,
		t.ID, prevVersion)
	if err != nil {
		return nil, err
	}
	if err := common.RequireVersionWrite(s, res, prevVersion, "SELECT version FROM purchase_plan_template WHERE id = ?", t.ID); err != nil {
		return nil, err
	}
	if data.ImageIDs != nil {
		if _, err := s.Exec("DELETE FROM purchase_plan_template_image WHERE plan_id = ?", t.ID); err != nil {
			return nil, err
		}
		images := imagesFromFiles(files)
		if err := insertImages(s, "purchase_plan_template_image", "plan_id", t.ID, images); err != nil {
			return nil, err
		}
		t.Images = images
	}
	common.BumpPurchaseOptions(s)
	return t, nil
}

// DeleteTemplate 对应 delete_template。
func DeleteTemplate(s *db.Session, t *Template, version *int64) error {
	if err := apperr.ValidateVersion(version, t.Version); err != nil {
		return err
	}
	if _, err := s.Exec("DELETE FROM purchase_plan_template_image WHERE plan_id = ?", t.ID); err != nil {
		return err
	}
	var res sql.Result
	var err error
	if version != nil {
		res, err = s.Exec("DELETE FROM purchase_plan_template WHERE id = ? AND version = ?", t.ID, *version)
	} else {
		res, err = s.Exec("DELETE FROM purchase_plan_template WHERE id = ?", t.ID)
	}
	if err != nil {
		return err
	}
	if version != nil {
		if err := common.RequireVersionWrite(s, res, *version, "SELECT version FROM purchase_plan_template WHERE id = ?", t.ID); err != nil {
			return err
		}
	}
	common.BumpPurchaseOptions(s)
	return nil
}

// generatePlanFromTemplate 把单个模板复制为一条指定项目的今日计划（不刷新筛选项缓存，由调用方统一处理）。
func generatePlanFromTemplate(s *db.Session, t *Template, pid int64, today jtype.Date, now time.Time) (*material.Purchase, error) {
	m := model.PurchaseMaterial{
		PlanDate: today, MaterialCode: t.MaterialCode, Category: t.Category, Urgency: t.Urgency,
		DemandDepartment: t.DemandDepartment, Name: t.Name, ModelSpec: t.ModelSpec, UnitName: t.UnitName,
		ActualDemandPerson: t.ActualDemandPerson, PurchaseResponsible: t.PurchaseResponsible, PlannedQty: t.PlannedQty,
		Usage: t.Usage, SubitemNo: t.SubitemNo, Remark: t.Remark,
		Status: domain.PurchasePlanStatus.ToDB(domain.PlanStatusNormal), ProjectID: pid, CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	id, err := s.Insert("INSERT INTO purchase_material (plan_date, material_code, category, urgency, demand_department, name, model_spec, unit_name, actual_demand_person, purchase_responsible, planned_qty, `usage`, subitem_no, remark, status, project_id, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		m.PlanDate, m.MaterialCode, m.Category, m.Urgency, m.DemandDepartment, m.Name, m.ModelSpec, m.UnitName,
		m.ActualDemandPerson, m.PurchaseResponsible, m.PlannedQty, m.Usage, m.SubitemNo, m.Remark,
		m.Status, m.ProjectID, m.CreatedAt, m.UpdatedAt, m.Version)
	if err != nil {
		return nil, err
	}
	m.ID = id
	// 生成时按引用复制镜像：复用同一 file_id，不复制文件本体。
	images := make([]material.Image, len(t.Images))
	copy(images, t.Images)
	if err := insertImages(s, "purchase_material_image", "material_id", id, images); err != nil {
		return nil, err
	}
	return &material.Purchase{PurchaseMaterial: m, Images: images}, nil
}

// GeneratePurchasePlan 对应 generate_purchase_plan：把模板完整复制为一条今天（上海时区）的申购计划。模板不改动、不删除。
func GeneratePurchasePlan(s *db.Session, t *Template) (*material.Purchase, error) {
	today := jtype.DateOf(time.Now().In(common.Shanghai))
	pid, err := s.ProjectID()
	if err != nil {
		return nil, err
	}
	item, err := generatePlanFromTemplate(s, t, pid, today, common.UTCNow())
	if err != nil {
		return nil, err
	}
	common.BumpPurchaseOptions(s)
	return item, nil
}

// GeneratePurchasePlans 批量把模板复制为今天的申购计划：校验全部模板存在，任一失败整批回滚。
func GeneratePurchasePlans(s *db.Session, templateIDs []int64) ([]*material.Purchase, error) {
	if len(templateIDs) == 0 {
		return nil, apperr.New("VALIDATION_ERROR", "请选择至少一条周期性计划").WithStatus(422)
	}
	pid, err := s.ProjectID()
	if err != nil {
		return nil, err
	}
	var rows []model.PurchasePlanTemplate
	if err := s.SelectIn(&rows, "SELECT "+model.ColsPurchasePlanTemplate+" FROM purchase_plan_template WHERE id IN (?)", templateIDs); err != nil {
		return nil, err
	}
	byID := make(map[int64]*Template, len(rows))
	all := make([]*Template, len(rows))
	for i := range rows {
		t := &Template{PurchasePlanTemplate: rows[i]}
		byID[t.ID] = t
		all[i] = t
	}
	if err := LoadRelations(s, all); err != nil {
		return nil, err
	}
	for _, id := range templateIDs {
		if byID[id] == nil {
			return nil, apperr.NotFound("周期性计划")
		}
	}
	today := jtype.DateOf(time.Now().In(common.Shanghai))
	now := common.UTCNow()
	out := make([]*material.Purchase, 0, len(templateIDs))
	for _, id := range templateIDs {
		item, err := generatePlanFromTemplate(s, byID[id], pid, today, now)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	common.BumpPurchaseOptions(s)
	return out, nil
}

// ---------------- 查询 ----------------

// SortColumns 列表可排序列白名单（sort_by → 列）。
var SortColumns = map[string]string{
	"material_code":        "material_code",
	"category":             "category",
	"urgency":              "urgency",
	"demand_department":    "demand_department",
	"name":                 "name",
	"model_spec":           "model_spec",
	"unit_name":            "unit_name",
	"actual_demand_person": "actual_demand_person",
	"purchase_responsible": "purchase_responsible",
	"planned_qty":          "planned_qty",
	"subitem_no":           "subitem_no",
	"usage":                "`usage`",
}

// Search 是 search_templates 的参数。
type Search struct {
	Keyword             *string
	Name                *string
	ModelSpec           *string
	ActualDemandPerson  *string
	PurchaseResponsible *string
	Category            *string
	Page                int64
	PageSize            int64
	SortBy              *string
	SortOrder           string
}

// SearchTemplates 对应 search_templates。
func SearchTemplates(s *db.Session, q Search) ([]*Template, int64, error) {
	w := common.Where{}
	w.ContainsAny([]string{"name", "model_spec", "material_code", "category", "unit_name", "actual_demand_person",
		"purchase_responsible", "`usage`", "subitem_no"}, q.Keyword)
	w.ContainsAny([]string{"name"}, q.Name)
	w.ContainsAny([]string{"model_spec"}, q.ModelSpec)
	w.ContainsAny([]string{"actual_demand_person"}, q.ActualDemandPerson)
	w.ContainsAny([]string{"purchase_responsible"}, q.PurchaseResponsible)
	if q.Category != nil && *q.Category != "" {
		w.Add("TRIM(category) = ?", strings.TrimFunc(*q.Category, common.PyIsSpace))
	}
	var total int64
	if err := s.Get(&total, "SELECT COUNT(*) FROM purchase_plan_template"+w.SQL(), w.Args...); err != nil {
		return nil, 0, err
	}
	order := "id DESC"
	if q.SortBy != nil && *q.SortBy != "" {
		if col, ok := SortColumns[*q.SortBy]; ok {
			dir := "ASC"
			if q.SortOrder != "asc" {
				dir = "DESC"
			}
			order = col + " " + dir + ", id DESC"
		}
	}
	var rows []model.PurchasePlanTemplate
	args := append(append([]any{}, w.Args...), q.PageSize, common.Offset(q.Page, q.PageSize))
	if err := s.Select(&rows, "SELECT "+model.ColsPurchasePlanTemplate+" FROM purchase_plan_template"+w.SQL()+" ORDER BY "+order+" LIMIT ? OFFSET ?", args...); err != nil {
		return nil, 0, err
	}
	items := make([]*Template, len(rows))
	for i := range rows {
		items[i] = &Template{PurchasePlanTemplate: rows[i]}
	}
	if err := LoadRelations(s, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

var emptyPersonValues = []any{"", "\\", "/", "—", "-"}

// FilterOptions 对应 template_filter_options：（实际需求人, 采购负责人, 分类）。
func FilterOptions(s *db.Session) (actualDemandPersons, purchaseResponsibles, categories []string, err error) {
	query := func(col, cond string, args ...any) ([]string, error) {
		w := common.Where{}
		w.Add(cond, args...)
		var vals []*string
		if err := s.Select(&vals, "SELECT DISTINCT "+col+" FROM purchase_plan_template"+w.SQL()+" ORDER BY "+col, w.Args...); err != nil {
			return nil, err
		}
		out := []string{}
		for _, v := range vals {
			if v != nil {
				out = append(out, *v)
			}
		}
		return out, nil
	}
	if actualDemandPersons, err = query("actual_demand_person", "TRIM(actual_demand_person) NOT IN (?, ?, ?, ?, ?)", emptyPersonValues...); err != nil {
		return
	}
	if purchaseResponsibles, err = query("purchase_responsible", "TRIM(purchase_responsible) != ?", ""); err != nil {
		return
	}
	categories, err = query("category", "category IS NOT NULL AND TRIM(category) != ?", "")
	return
}
