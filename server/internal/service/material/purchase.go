package material

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/events"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

// Purchase 是带图片关系的申购计划。
// 注意：嵌入的 model.PurchaseMaterial.Status 是数据库存储的枚举**名称**（NORMAL / DEFERRED / ARCHIVED），
// 对外的值用 StatusValue()。
type Purchase struct {
	model.PurchaseMaterial
	Images []Image
}

// StatusValue 状态值（正常 / 暂不申购 / 已归档）。
func (p *Purchase) StatusValue() string { return domain.PurchasePlanStatus.FromDB(p.Status) }

// ensurePlanWritable 阻断非系统管理员对已归档计划的写入或归档状态变更。
func ensurePlanWritable(currentValue, targetValue string, isAdmin bool) error {
	if isAdmin {
		return nil
	}
	if currentValue == domain.PlanStatusArchived || targetValue == domain.PlanStatusArchived {
		return apperr.New("ARCHIVED_PURCHASE_PLAN_WRITE_FORBIDDEN", "仅系统管理员可操作已归档申购计划").WithStatus(403)
	}
	return nil
}

// emptyPersonValues 视为「空」的需求人 / 负责人占位值。
var emptyPersonValues = []any{"", "\\", "/", "—", "-"}

// LoadPurchaseRelations 批量加载图片。
func LoadPurchaseRelations(s *db.Session, items []*Purchase) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	images, err := loadImages(s, "purchase_material_image", "material_id", ids)
	if err != nil {
		return err
	}
	for _, it := range items {
		it.Images = images[it.ID]
		if it.Images == nil {
			it.Images = []Image{}
		}
	}
	return nil
}

func wrapPurchases(rows []model.PurchaseMaterial) []*Purchase {
	items := make([]*Purchase, len(rows))
	for i := range rows {
		items[i] = &Purchase{PurchaseMaterial: rows[i]}
	}
	return items
}

// FindPurchase 按 id 读取（含关系），不存在返回 nil。
func FindPurchase(s *db.Session, materialID int64) (*Purchase, error) {
	scope, sargs, err := scopeAnd(s, "")
	if err != nil {
		return nil, err
	}
	var m model.PurchaseMaterial
	ok, err := s.Find(&m, "SELECT "+model.ColsPurchaseMaterial+" FROM purchase_material WHERE id = ?"+scope, append([]any{materialID}, sargs...)...)
	if err != nil || !ok {
		return nil, err
	}
	item := &Purchase{PurchaseMaterial: m}
	if err := LoadPurchaseRelations(s, []*Purchase{item}); err != nil {
		return nil, err
	}
	return item, nil
}

// GetPurchase 对应 get_purchase_material：不存在报 NOT_FOUND「申购计划不存在」。
func GetPurchase(s *db.Session, materialID int64) (*Purchase, error) {
	item, err := FindPurchase(s, materialID)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, apperr.NotFound("申购计划")
	}
	return item, nil
}

// PurchaseRead 把计划行转成接口结构。
func PurchaseRead(item *Purchase) schema.PurchaseMaterialRead {
	return schema.PurchaseMaterialRead{
		ID: item.ID, ProjectID: item.ProjectID, PlanDate: item.PlanDate, MaterialCode: item.MaterialCode, Category: item.Category,
		Urgency: item.Urgency, DemandDepartment: item.DemandDepartment, Name: item.Name, ModelSpec: item.ModelSpec,
		UnitName: item.UnitName, ActualDemandPerson: item.ActualDemandPerson, PurchaseResponsible: item.PurchaseResponsible,
		PlannedQty: item.PlannedQty, Usage: item.Usage, SubitemNo: item.SubitemNo, Remark: item.Remark,
		Status: item.StatusValue(), Images: FileReads(item.Images),
		CreatedAt: schema.NewAwareTime(item.CreatedAt), UpdatedAt: schema.NewAwareTime(item.UpdatedAt), Version: item.Version,
	}
}

// PurchaseReads 批量组装。
func PurchaseReads(items []*Purchase) []schema.PurchaseMaterialRead {
	out := make([]schema.PurchaseMaterialRead, len(items))
	for i, it := range items {
		out[i] = PurchaseRead(it)
	}
	return out
}

// castText 对应 SQLAlchemy cast(col, String)（PostgreSQL 的 CHAR 是 char(1)，必须写 VARCHAR）。
// CAST(x AS VARCHAR)（PostgreSQL 的 CHAR 是 char(1)，会截断）。
func castText(col string) string { return "CAST(" + col + " AS VARCHAR)" }

// todayShanghai 上海时区的今天。
func todayShanghai() jtype.Date { return jtype.DateOf(time.Now().In(common.Shanghai)) }

func firstNonEmpty(p *string, fallback string) string {
	if p != nil && *p != "" {
		return *p
	}
	return fallback
}

// CreatePurchase 对应 create_purchase_material。
func CreatePurchase(s *db.Session, data schema.PurchaseMaterialCreate, isAdmin bool) (*Purchase, error) {
	responsible := firstNonEmpty(data.PurchaseResponsible, "\\")
	if err := common.ValidateQuantityPrecision(data.PlannedQty); err != nil {
		return nil, err
	}
	files, err := Files(s, data.ImageIDs)
	if err != nil {
		return nil, err
	}
	pid, err := s.ProjectID()
	if err != nil {
		return nil, err
	}
	planDate := todayShanghai()
	if data.PlanDate != nil {
		planDate = *data.PlanDate
	}
	status := data.Status
	if status == "" {
		status = domain.PlanStatusNormal
	}
	if err := ensurePlanWritable("", status, isAdmin); err != nil {
		return nil, err
	}
	item, err := insertPurchase(s, pid, planDate, responsible, status, data, files)
	if err != nil {
		return nil, err
	}
	common.BumpPurchaseOptions(s)
	return item, nil
}

func insertPurchase(s *db.Session, pid int64, planDate jtype.Date, responsible, status string, data schema.PurchaseMaterialCreate, files []model.FileObject) (*Purchase, error) {
	now := common.UTCNow()
	m := model.PurchaseMaterial{
		PlanDate: planDate, MaterialCode: data.MaterialCode, Category: data.Category,
		Urgency: data.Urgency, DemandDepartment: data.DemandDepartment, Name: data.Name, ModelSpec: data.ModelSpec,
		UnitName: data.UnitName, ActualDemandPerson: firstNonEmpty(data.ActualDemandPerson, responsible),
		PurchaseResponsible: responsible, PlannedQty: data.PlannedQty, Usage: data.Usage, SubitemNo: data.SubitemNo,
		Remark: data.Remark, Status: domain.PurchasePlanStatus.ToDB(status),
		ProjectID: pid, CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	id, err := s.Insert("INSERT INTO purchase_material (plan_date, material_code, category, urgency, demand_department, name, model_spec, unit_name, actual_demand_person, purchase_responsible, planned_qty, `usage`, subitem_no, remark, status, project_id, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		m.PlanDate, m.MaterialCode, m.Category, m.Urgency, m.DemandDepartment, m.Name, m.ModelSpec, m.UnitName,
		m.ActualDemandPerson, m.PurchaseResponsible, m.PlannedQty, m.Usage, m.SubitemNo, m.Remark,
		m.Status, m.ProjectID, m.CreatedAt, m.UpdatedAt, m.Version)
	if err != nil {
		return nil, err
	}
	m.ID = id
	if err := insertImages(s, "purchase_material_image", "material_id", id, files); err != nil {
		return nil, err
	}
	if err := events.Publish(s, domain.EventPurchasePlanCreated, map[string]any{
		"id": id, "name": m.Name, "model_spec": m.ModelSpec,
		"planned_qty": m.PlannedQty.String(), "status": domain.PurchasePlanStatus.FromDB(m.Status),
	}); err != nil {
		return nil, err
	}
	return &Purchase{PurchaseMaterial: m, Images: imagesFromFiles(files)}, nil
}

func lockPurchase(s *db.Session, materialID int64) (*Purchase, error) {
	scope, sargs, err := scopeAnd(s, "")
	if err != nil {
		return nil, err
	}
	var m model.PurchaseMaterial
	found, err := s.Find(&m, "SELECT "+model.ColsPurchaseMaterial+" FROM purchase_material WHERE id = ?"+scope+" FOR UPDATE", append([]any{materialID}, sargs...)...)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.NotFound("申购计划")
	}
	item := &Purchase{PurchaseMaterial: m}
	if err := LoadPurchaseRelations(s, []*Purchase{item}); err != nil {
		return nil, err
	}
	return item, nil
}

func savePurchase(s *db.Session, item *Purchase, prevProjectID int64) error {
	prev := item.Version
	item.Version = prev + 1
	item.UpdatedAt = common.UTCNow()
	res, err := s.Exec("UPDATE purchase_material SET plan_date = ?, material_code = ?, category = ?, urgency = ?, demand_department = ?, name = ?, model_spec = ?, unit_name = ?, actual_demand_person = ?, purchase_responsible = ?, planned_qty = ?, `usage` = ?, subitem_no = ?, remark = ?, status = ?, project_id = ?, version = ?, updated_at = ? WHERE id = ? AND project_id = ? AND version = ?",
		item.PlanDate, item.MaterialCode, item.Category, item.Urgency, item.DemandDepartment, item.Name,
		item.ModelSpec, item.UnitName, item.ActualDemandPerson, item.PurchaseResponsible, item.PlannedQty, item.Usage,
		item.SubitemNo, item.Remark, item.Status, item.ProjectID, item.Version, item.UpdatedAt, item.ID, prevProjectID, prev)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.New("VERSION_CONFLICT", "数据已被其他用户修改，请刷新后重试").WithStatus(409).
			WithDetails(apperr.D{"expected": prev})
	}
	return nil
}

// UpdatePurchase 对应 update_purchase_material：先锁定计划行，image_ids 为 nil 时不动图片；status 只有显式传入才修改。
func UpdatePurchase(s *db.Session, item *Purchase, data schema.PurchaseMaterialUpdate, isAdmin bool) (*Purchase, error) {
	locked, err := lockPurchase(s, item.ID)
	if err != nil {
		return nil, err
	}
	item = locked
	if err := apperr.ValidateVersion(&data.Version, item.Version); err != nil {
		return nil, err
	}
	targetStatus := item.StatusValue()
	if status, ok := data.StatusValue(); ok {
		targetStatus = status
	}
	if err := ensurePlanWritable(item.StatusValue(), targetStatus, isAdmin); err != nil {
		return nil, err
	}
	oldProjectID := item.ProjectID
	if data.ProjectID != nil && *data.ProjectID != oldProjectID {
		target, err := auth.RequireProjectByID(s, *data.ProjectID)
		if err != nil {
			return nil, err
		}
		item.ProjectID = target.ID
	}
	responsible := firstNonEmpty(data.PurchaseResponsible, item.PurchaseResponsible)
	if err := common.ValidateQuantityPrecision(data.PlannedQty); err != nil {
		return nil, err
	}
	var files []model.FileObject
	if data.ImageIDs != nil {
		if files, err = Files(s, *data.ImageIDs); err != nil {
			return nil, err
		}
	}
	item.MaterialCode = data.MaterialCode
	item.Category = data.Category
	item.Urgency = data.Urgency
	item.DemandDepartment = data.DemandDepartment
	item.Name = data.Name
	item.ModelSpec = data.ModelSpec
	item.UnitName = data.UnitName
	item.PlannedQty = data.PlannedQty
	item.Usage = data.Usage
	item.SubitemNo = data.SubitemNo
	item.Remark = data.Remark
	if data.PlanDate != nil {
		item.PlanDate = *data.PlanDate
	}
	if data.ActualDemandPerson != nil {
		item.ActualDemandPerson = *data.ActualDemandPerson
	}
	if status, ok := data.StatusValue(); ok {
		item.Status = domain.PurchasePlanStatus.ToDB(status)
	}
	item.PurchaseResponsible = responsible
	if err := savePurchase(s, item, oldProjectID); err != nil {
		return nil, err
	}
	if data.ImageIDs != nil {
		if err := replaceImages(s, "purchase_material_image", "material_id", item.ID, files); err != nil {
			return nil, err
		}
		item.Images = imagesFromFiles(files)
	}
	if err := events.Publish(s, domain.EventPurchasePlanUpdated, map[string]any{
		"id": item.ID, "name": item.Name, "model_spec": item.ModelSpec,
		"planned_qty": item.PlannedQty.String(), "status": domain.PurchasePlanStatus.FromDB(item.Status),
	}); err != nil {
		return nil, err
	}
	common.BumpPurchaseOptions(s)
	return item, nil
}

// BatchUpdatePurchases 对应 batch_update_purchase_materials：锁定全部计划后按请求顺序逐条校验版本并更新。
func BatchUpdatePurchases(s *db.Session, data schema.BatchUpdatePurchasePlansRequest, isAdmin bool) ([]*Purchase, error) {
	if data.PlannedQty.Present() {
		if err := common.ValidateQuantityPrecision(data.PlannedQty.V); err != nil {
			return nil, err
		}
	}
	if data.MaterialCode.Set && !data.MaterialCode.Null && strings.TrimSpace(data.MaterialCode.V) != "" {
		return nil, apperr.New("VALIDATION_ERROR", "物料编码只能修改为空").WithStatus(422)
	}
	ids := make([]int64, len(data.Materials))
	for i, ref := range data.Materials {
		ids[i] = ref.ID
	}
	scope, sargs, err := scopeAnd(s, "")
	if err != nil {
		return nil, err
	}
	var rows []model.PurchaseMaterial
	if err := s.SelectIn(&rows, "SELECT "+model.ColsPurchaseMaterial+" FROM purchase_material WHERE id IN (?)"+scope+" ORDER BY id FOR UPDATE", append([]any{ids}, sargs...)...); err != nil {
		return nil, err
	}
	items := wrapPurchases(rows)
	byID := map[int64]*Purchase{}
	for _, it := range items {
		byID[it.ID] = it
	}
	if len(byID) != len(ids) {
		return nil, apperr.NotFound("申购计划")
	}
	if err := LoadPurchaseRelations(s, items); err != nil {
		return nil, err
	}
	updated := make([]*Purchase, 0, len(data.Materials))
	for _, ref := range data.Materials {
		item := byID[ref.ID]
		v := ref.Version
		if err := apperr.ValidateVersion(&v, item.Version); err != nil {
			return nil, err
		}
		targetStatus := item.StatusValue()
		if data.Status.Present() {
			targetStatus = data.Status.V
		}
		if err := ensurePlanWritable(item.StatusValue(), targetStatus, isAdmin); err != nil {
			return nil, err
		}
		if data.PlanDate.Present() {
			item.PlanDate = data.PlanDate.V
		}
		if data.MaterialCode.Set {
			// 批量修改物料编码只允许清空。
			item.MaterialCode = nil
		}
		if data.Category.Set {
			item.Category = data.Category.Ptr()
		}
		if data.Urgency.Present() {
			item.Urgency = data.Urgency.V
		}
		if data.DemandDepartment.Present() {
			item.DemandDepartment = data.DemandDepartment.V
		}
		if data.ActualDemandPerson.Present() {
			item.ActualDemandPerson = data.ActualDemandPerson.V
		}
		if data.PurchaseResponsible.Present() {
			item.PurchaseResponsible = data.PurchaseResponsible.V
		}
		if data.PlannedQty.Present() {
			item.PlannedQty = data.PlannedQty.V
		}
		if data.SubitemNo.Set {
			item.SubitemNo = data.SubitemNo.Ptr()
		}
		if data.Usage.Present() {
			item.Usage = data.Usage.V
		}
		if data.Status.Present() {
			item.Status = domain.PurchasePlanStatus.ToDB(data.Status.V)
		}
		if err := savePurchase(s, item, item.ProjectID); err != nil {
			return nil, err
		}
		updated = append(updated, item)
	}
	common.BumpPurchaseOptions(s)
	return updated, nil
}

const (
	purchaseCopyNameSuffix = "_副本"
	purchaseNameMaxRunes   = 128
)

// copiedPurchaseName 复制出的计划名称：原名称追加「_副本」；原名过长时截断以适配列长度上限。
func copiedPurchaseName(name string) string {
	suffix := []rune(purchaseCopyNameSuffix)
	runes := []rune(name)
	maxBase := purchaseNameMaxRunes - len(suffix)
	if len(runes) > maxBase {
		runes = runes[:maxBase]
	}
	return string(runes) + purchaseCopyNameSuffix
}

// CopyPurchases 批量复制申购计划：每条源计划复制为一条新计划，名称追加「_副本」，
// 其余字段（含所属项目、状态、sort_order、图片关联）保持不变；图片按 file_id 复用，不复制文件本体。
// 任一 id 不存在或无权复制时整批失败回滚。
func CopyPurchases(s *db.Session, materialIDs []int64, isAdmin bool) ([]*Purchase, error) {
	if len(materialIDs) == 0 {
		return nil, apperr.New("VALIDATION_ERROR", "请选择至少一条申购计划").WithStatus(422)
	}
	scope, sargs, err := scopeAnd(s, "")
	if err != nil {
		return nil, err
	}
	var rows []model.PurchaseMaterial
	if err := s.SelectIn(&rows, "SELECT "+model.ColsPurchaseMaterial+" FROM purchase_material WHERE id IN (?)"+scope+" ORDER BY id FOR UPDATE", append([]any{materialIDs}, sargs...)...); err != nil {
		return nil, err
	}
	items := wrapPurchases(rows)
	byID := make(map[int64]*Purchase, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	if len(byID) != len(materialIDs) {
		return nil, apperr.NotFound("申购计划")
	}
	for _, id := range materialIDs {
		if byID[id] == nil {
			return nil, apperr.NotFound("申购计划")
		}
	}
	if err := LoadPurchaseRelations(s, items); err != nil {
		return nil, err
	}
	now := common.UTCNow()
	out := make([]*Purchase, 0, len(materialIDs))
	for _, id := range materialIDs {
		src := byID[id]
		if err := ensurePlanWritable("", src.StatusValue(), isAdmin); err != nil {
			return nil, err
		}
		copied, err := copyPurchase(s, src, now)
		if err != nil {
			return nil, err
		}
		out = append(out, copied)
	}
	common.BumpPurchaseOptions(s)
	return out, nil
}

func copyPurchase(s *db.Session, src *Purchase, now time.Time) (*Purchase, error) {
	m := src.PurchaseMaterial
	m.ID = 0
	m.Name = copiedPurchaseName(src.Name)
	m.CreatedAt = now
	m.UpdatedAt = now
	m.Version = 1
	id, err := s.Insert("INSERT INTO purchase_material (plan_date, material_code, category, urgency, demand_department, name, model_spec, unit_name, actual_demand_person, purchase_responsible, planned_qty, `usage`, subitem_no, remark, status, sort_order, project_id, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		m.PlanDate, m.MaterialCode, m.Category, m.Urgency, m.DemandDepartment, m.Name, m.ModelSpec, m.UnitName,
		m.ActualDemandPerson, m.PurchaseResponsible, m.PlannedQty, m.Usage, m.SubitemNo, m.Remark,
		m.Status, m.SortOrder, m.ProjectID, m.CreatedAt, m.UpdatedAt, m.Version)
	if err != nil {
		return nil, err
	}
	m.ID = id
	images := make([]Image, len(src.Images))
	copy(images, src.Images)
	if len(images) > 0 {
		values := make([]string, len(images))
		args := make([]any, 0, len(images)*3)
		for i, img := range images {
			values[i] = "(?, ?, ?)"
			args = append(args, id, img.FileID, img.SortOrder)
		}
		if _, err := s.Exec("INSERT INTO purchase_material_image (material_id, file_id, sort_order) VALUES "+strings.Join(values, ", "), args...); err != nil {
			return nil, err
		}
	}
	if err := events.Publish(s, domain.EventPurchasePlanCreated, map[string]any{
		"id": id, "name": m.Name, "model_spec": m.ModelSpec,
		"planned_qty": m.PlannedQty.String(), "status": domain.PurchasePlanStatus.FromDB(m.Status),
	}); err != nil {
		return nil, err
	}
	return &Purchase{PurchaseMaterial: m, Images: images}, nil
}

// DeletePurchase 对应 delete_purchase_material：锁定计划行校验版本后直接删除。
func DeletePurchase(s *db.Session, item *Purchase, version *int64, isAdmin bool) error {
	locked, err := lockPurchase(s, item.ID)
	if err != nil {
		return err
	}
	if err := apperr.ValidateVersion(version, locked.Version); err != nil {
		return err
	}
	if err := ensurePlanWritable(locked.StatusValue(), locked.StatusValue(), isAdmin); err != nil {
		return err
	}
	if _, err := s.Exec("DELETE FROM purchase_material_image WHERE material_id = ?", locked.ID); err != nil {
		return err
	}
	var res sql.Result
	if version != nil {
		res, err = s.Exec("DELETE FROM purchase_material WHERE id = ? AND project_id = ? AND version = ?", locked.ID, locked.ProjectID, *version)
	} else {
		res, err = s.Exec("DELETE FROM purchase_material WHERE id = ? AND project_id = ?", locked.ID, locked.ProjectID)
	}
	if err != nil {
		return err
	}
	if version != nil {
		if err := common.RequireVersionWrite(s, res, *version, "SELECT version FROM purchase_material WHERE id = ? AND project_id = ?", locked.ID, locked.ProjectID); err != nil {
			return err
		}
	}
	if err := events.Publish(s, domain.EventPurchasePlanUpdated, map[string]any{
		"id": locked.ID, "name": locked.Name, "deleted": true,
	}); err != nil {
		return err
	}
	common.BumpPurchaseOptions(s)
	return nil
}

// ReorderPurchases 调整申购计划展示顺序：ids 是按新顺序排列的行 id 子集（通常是当前页全部行），
// 其余计划保持原有相对位置。为避免并发调整互相覆盖，事务内先按 id 升序锁定全部计划行（固定加锁顺序
// 避免与其它按 id 批量加锁的写操作死锁），按当前展示顺序回填后整体写回 1..N 的 sort_order
// （值越小越靠前；新计划 sort_order=0 仍在最前）。调用方负责请求级事务提交。
func ReorderPurchases(s *db.Session, ids []int64) error {
	if len(ids) <= 1 {
		return nil
	}
	var rows []struct {
		ID        int64 `db:"id"`
		ProjectID int64 `db:"project_id"`
		SortOrder int64 `db:"sort_order"`
	}
	if err := s.Select(&rows, "SELECT id, project_id, sort_order FROM purchase_material ORDER BY id FOR UPDATE"); err != nil {
		return err
	}
	projects := make(map[int64]int64, len(rows))
	oldSort := make(map[int64]int64, len(rows))
	for _, r := range rows {
		projects[r.ID] = r.ProjectID
		oldSort[r.ID] = r.SortOrder
	}
	pid := s.ProjectIDOrZero()
	for _, id := range ids {
		projectID, ok := projects[id]
		if !ok || (!s.IsSystem() && projectID != pid) {
			return apperr.NotFound("申购计划")
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].SortOrder != rows[j].SortOrder {
			return rows[i].SortOrder < rows[j].SortOrder
		}
		return rows[i].ID > rows[j].ID
	})
	order := make([]int64, len(rows))
	wanted := make(map[int64]bool, len(ids))
	for i, r := range rows {
		order[i] = r.ID
	}
	for _, id := range ids {
		wanted[id] = true
	}
	slots := make([]int, 0, len(ids))
	for i, id := range order {
		if wanted[id] {
			slots = append(slots, i)
		}
	}
	if len(slots) != len(ids) {
		return apperr.New("VALIDATION_ERROR", "申购计划 id 不能重复").WithStatus(422)
	}
	for i, slot := range slots {
		order[slot] = ids[i]
	}
	updates := make([]sortUpdate, 0, len(order))
	for i, id := range order {
		rank := int64(i + 1)
		if oldSort[id] != rank {
			updates = append(updates, sortUpdate{ID: id, SortOrder: rank})
		}
	}
	return applySortUpdates(s, "purchase_material", updates)
}

type sortUpdate struct {
	ID        int64
	SortOrder int64
}

// applySortUpdates 分块批量回写 sort_order（200 行一批），避免逐行往返；不刷新 version / updated_at。
func applySortUpdates(s *db.Session, table string, updates []sortUpdate) error {
	const chunkSize = 200
	for start := 0; start < len(updates); start += chunkSize {
		end := start + chunkSize
		if end > len(updates) {
			end = len(updates)
		}
		placeholders := make([]string, 0, end-start)
		args := make([]any, 0, (end-start)*2)
		for _, u := range updates[start:end] {
			placeholders = append(placeholders, "(CAST(? AS BIGINT), CAST(? AS BIGINT))")
			args = append(args, u.ID, u.SortOrder)
		}
		q := "UPDATE `" + table + "` AS t SET sort_order = v.sort_order FROM (VALUES " +
			strings.Join(placeholders, ", ") + ") AS v(id, sort_order) WHERE t.id = v.id"
		if _, err := s.Exec(q, args...); err != nil {
			return err
		}
	}
	return nil
}

// ---------------- 查询 ----------------

// PurchaseSortColumns 申购计划列表可排序列白名单（sort_by → 列）。
var PurchaseSortColumns = map[string]string{
	"plan_date":            "plan_date",
	"material_code":        "material_code",
	"category":             "category",
	"urgency":              "urgency",
	"demand_department":    "demand_department",
	"name":                 "name",
	"model_spec":           "model_spec",
	"unit_name":            "unit_name",
	"planned_qty":          "planned_qty",
	"actual_demand_person": "actual_demand_person",
	"purchase_responsible": "purchase_responsible",
	"subitem_no":           "subitem_no",
	"usage":                "`usage`",
}

// PurchaseSearchColumns search_field → 列表达式。
var PurchaseSearchColumns = map[string]string{
	"plan_date":     castText("plan_date"),
	"material_code": "material_code",
	"category":      "category",
	"name":          "name",
	"model_spec":    "model_spec",
	"unit_name":     "unit_name",
	"planned_qty":   castText("planned_qty"),
	"usage":         "`usage`",
	"subitem_no":    "subitem_no",
	"remark":        "remark",
}

// PurchaseSearch 是 search_purchase_materials 的参数。Status 为状态**值**列表。
type PurchaseSearch struct {
	Keyword                 *string
	SearchField             *string
	SearchValue             *string
	Name                    *string
	ModelSpec               *string
	MaterialCode            *string
	ActualDemandPerson      *string
	EmptyActualDemandPerson bool
	PurchaseResponsible     *string
	SubitemNo               *string
	EmptySubitemNo          bool
	Category                *string
	Urgency                 *string
	DemandDepartment        *string
	PlanDateFrom            *jtype.Date
	PlanDateTo              *jtype.Date
	Status                  []string
	Coded                   *bool
	Page                    int64
	PageSize                int64
	SortBy                  *string
	SortOrder               string // "asc"（默认）/ "desc"
}

func pyStrip(v string) string { return strings.TrimFunc(v, common.PyIsSpace) }

func statusNames(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = domain.PurchasePlanStatus.ToDB(v)
	}
	return out
}

// SearchPurchases 对应 search_purchase_materials。
func SearchPurchases(s *db.Session, q PurchaseSearch) ([]*Purchase, int64, error) {
	w := common.Where{}
	if err := w.Scope(s, ""); err != nil {
		return nil, 0, err
	}
	w.ContainsAny([]string{
		castText("plan_date"), "name", "model_spec", "material_code", "category", "unit_name",
		castText("planned_qty"), "actual_demand_person", "purchase_responsible", "`usage`", "subitem_no", "remark",
	}, q.Keyword)
	if q.SearchField != nil && *q.SearchField != "" && q.SearchValue != nil && *q.SearchValue != "" {
		col, ok := PurchaseSearchColumns[*q.SearchField]
		if !ok {
			return nil, 0, fmt.Errorf("unknown purchase search field %q", *q.SearchField)
		}
		w.ContainsAny([]string{col}, q.SearchValue)
	}
	w.ContainsAny([]string{"name"}, q.Name)
	w.ContainsAny([]string{"model_spec"}, q.ModelSpec)
	w.ContainsAny([]string{"material_code"}, q.MaterialCode)
	if q.EmptyActualDemandPerson {
		w.Add("(actual_demand_person IS NULL OR TRIM(actual_demand_person) IN (?, ?, ?, ?, ?))", emptyPersonValues...)
	} else {
		w.ContainsAny([]string{"actual_demand_person"}, q.ActualDemandPerson)
	}
	w.ContainsAny([]string{"purchase_responsible"}, q.PurchaseResponsible)
	if q.EmptySubitemNo {
		w.Add("(subitem_no IS NULL OR TRIM(subitem_no) = ?)", "")
	} else if q.SubitemNo != nil && *q.SubitemNo != "" {
		w.Add("TRIM(subitem_no) = ?", pyStrip(*q.SubitemNo))
	}
	if q.Category != nil && *q.Category != "" {
		w.Add("TRIM(category) = ?", pyStrip(*q.Category))
	}
	if q.Urgency != nil && *q.Urgency != "" {
		w.Add("TRIM(urgency) = ?", pyStrip(*q.Urgency))
	}
	if q.DemandDepartment != nil && *q.DemandDepartment != "" {
		w.Add("TRIM(demand_department) = ?", pyStrip(*q.DemandDepartment))
	}
	if q.PlanDateFrom != nil {
		w.Add("plan_date >= ?", *q.PlanDateFrom)
	}
	if q.PlanDateTo != nil {
		w.Add("plan_date <= ?", *q.PlanDateTo)
	}
	if len(q.Status) > 0 {
		w.Add("status IN ("+common.Placeholders(len(q.Status))+")", statusNames(q.Status)...)
	}
	if q.Coded != nil {
		if *q.Coded {
			w.Add("material_code IS NOT NULL")
		} else {
			w.Add("material_code IS NULL")
		}
	}
	var total int64
	if err := s.Get(&total, "SELECT COUNT(*) FROM purchase_material"+w.SQL(), w.Args...); err != nil {
		return nil, 0, err
	}
	// 默认按手动维护的展示顺序（sort_order 越小越靠前）；sort_order 都为 0（未调整过或新插入）时
	// 回落到原有的 id 倒序，保证未调整顺序时的展示与历史一致。
	order := "sort_order ASC, id DESC"
	if q.SortBy != nil {
		if col, ok := PurchaseSortColumns[*q.SortBy]; ok {
			dir := "ASC"
			if q.SortOrder != "" && q.SortOrder != "asc" {
				dir = "DESC"
			}
			order = col + " " + dir + ", id DESC"
		}
	}
	var rows []model.PurchaseMaterial
	args := append(append([]any{}, w.Args...), q.PageSize, common.Offset(q.Page, q.PageSize))
	if err := s.Select(&rows, "SELECT "+model.ColsPurchaseMaterial+" FROM purchase_material"+w.SQL()+" ORDER BY "+order+" LIMIT ? OFFSET ?", args...); err != nil {
		return nil, 0, err
	}
	items := wrapPurchases(rows)
	if err := LoadPurchaseRelations(s, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// PurchaseFilterOptions 对应 purchase_filter_options：返回（实际需求人, 采购负责人, 需求部门, 子项号, 紧急程度, 分类）去重排序列表。
// status 为状态**值**（nil 表示不过滤）。
func PurchaseFilterOptions(s *db.Session, status *string) (actualDemandPersons, purchaseResponsibles, demandDepartments, subitemNos, urgencies, categories []string, err error) {
	extra := common.Where{}
	if err = extra.Scope(s, ""); err != nil {
		return
	}
	if status != nil {
		extra.Add("status = ?", domain.PurchasePlanStatus.ToDB(*status))
	}
	query := func(col, cond string, condArgs ...any) ([]string, error) {
		w := common.Where{}
		w.Add(cond, condArgs...)
		if !extra.Empty() {
			w.Add(strings.TrimPrefix(extra.SQL(), " WHERE "), extra.Args...)
		}
		var vals []*string
		if err := s.Select(&vals, "SELECT DISTINCT "+col+" FROM purchase_material"+w.SQL()+" ORDER BY "+col, w.Args...); err != nil {
			return nil, err
		}
		out := []string{}
		for _, v := range vals {
			if v != nil && strings.TrimSpace(*v) != "" {
				out = append(out, strings.TrimSpace(*v))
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
	if demandDepartments, err = query("demand_department", "demand_department IS NOT NULL AND TRIM(demand_department) != ?", ""); err != nil {
		return
	}
	if subitemNos, err = query("subitem_no", "subitem_no IS NOT NULL AND TRIM(subitem_no) != ?", ""); err != nil {
		return
	}
	if urgencies, err = query("urgency", "urgency IS NOT NULL AND TRIM(urgency) != ?", ""); err != nil {
		return
	}
	categories, err = query("category", "category IS NOT NULL AND TRIM(category) != ?", "")
	return
}

// PurchaseExportFilter 是 purchase_materials_for_export 的参数：MaterialIDs 为 nil 表示不按 id 过滤
// （非 nil 的空切片等价于 Python 传入 []）；Status 为状态**值**。
type PurchaseExportFilter struct {
	MaterialIDs []int64
	Keyword     *string
	Coded       *bool
	Status      *string
}

// PurchasesForExport 对应 purchase_materials_for_export：按 id 升序；指定 id 有缺失时报 NOT_FOUND。
func PurchasesForExport(s *db.Session, f PurchaseExportFilter) ([]*Purchase, error) {
	if f.MaterialIDs != nil && len(f.MaterialIDs) == 0 {
		return []*Purchase{}, nil
	}
	w := common.Where{}
	if err := w.Scope(s, ""); err != nil {
		return nil, err
	}
	if f.MaterialIDs != nil {
		w.Add("id IN ("+common.Placeholders(len(f.MaterialIDs))+")", common.AnyArgs(f.MaterialIDs)...)
	}
	if f.Keyword != nil && *f.Keyword != "" {
		like := "%" + *f.Keyword + "%"
		w.Add("(name LIKE ? OR model_spec LIKE ? OR material_code LIKE ?)", like, like, like)
	}
	if f.Coded != nil {
		if *f.Coded {
			w.Add("material_code IS NOT NULL")
		} else {
			w.Add("material_code IS NULL")
		}
	}
	if f.Status != nil {
		w.Add("status = ?", domain.PurchasePlanStatus.ToDB(*f.Status))
	}
	var rows []model.PurchaseMaterial
	if err := s.Select(&rows, "SELECT "+model.ColsPurchaseMaterial+" FROM purchase_material"+w.SQL()+" ORDER BY id", w.Args...); err != nil {
		return nil, err
	}
	if f.MaterialIDs != nil {
		uniq := map[int64]bool{}
		for _, id := range f.MaterialIDs {
			uniq[id] = true
		}
		if len(rows) != len(uniq) {
			return nil, apperr.NotFound("申购计划")
		}
	}
	items := wrapPurchases(rows)
	if err := LoadPurchaseRelations(s, items); err != nil {
		return nil, err
	}
	return items, nil
}

// ---------------- 导出校验 ----------------

// orderedIDs 保持字段定义顺序输出 missing_fields（与 Python dict 一致）。
type orderedIDs struct {
	keys []string
	vals map[string][]int64
}

func (o orderedIDs) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := jtype.Marshal(k)
		vb, _ := jtype.Marshal(o.vals[k])
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

type exportCheck struct {
	field   string
	label   string
	missing func(p *Purchase) bool
}

func blankPtr(v *string) bool { return v == nil || pyStrip(*v) == "" }
func blankStr(v string) bool  { return pyStrip(v) == "" }

func validateExport(materials []*Purchase, checks []exportCheck, code, title string) error {
	missing := orderedIDs{vals: map[string][]int64{}}
	labels := []string{}
	for _, c := range checks {
		ids := []int64{}
		for _, m := range materials {
			if c.missing(m) {
				ids = append(ids, m.ID)
			}
		}
		if len(ids) > 0 {
			missing.keys = append(missing.keys, c.field)
			missing.vals[c.field] = ids
			labels = append(labels, c.label)
		}
	}
	if len(labels) > 0 {
		return apperr.New(code, title+strings.Join(labels, "、")).WithStatus(409).
			WithDetails(apperr.D{"missing_fields": missing})
	}
	return nil
}

// ValidatePurchaseApplicationExport 对应 validate_purchase_application_export：编码 / 子项号 / 用途必填。
func ValidatePurchaseApplicationExport(materials []*Purchase) error {
	return validateExport(materials, []exportCheck{
		{"material_code", "编码", func(p *Purchase) bool { return blankPtr(p.MaterialCode) }},
		{"subitem_no", "子项号", func(p *Purchase) bool { return blankPtr(p.SubitemNo) }},
		{"usage", "用途", func(p *Purchase) bool { return blankStr(p.Usage) }},
	}, "PURCHASE_APPLICATION_EXPORT_FIELDS_REQUIRED", "导出 WMS 申购表前请补全：")
}

// ValidatePurchaseApprovalExport 对应 validate_purchase_approval_export：子项号、物资名称、型号、申请数量、单位、用途必填。
func ValidatePurchaseApprovalExport(materials []*Purchase) error {
	return validateExport(materials, []exportCheck{
		{"subitem_no", "子项号", func(p *Purchase) bool { return blankPtr(p.SubitemNo) }},
		{"name", "物资名称", func(p *Purchase) bool { return blankStr(p.Name) }},
		{"model_spec", "型号", func(p *Purchase) bool { return blankStr(p.ModelSpec) }},
		{"planned_qty", "申请数量", func(p *Purchase) bool { return p.PlannedQty.IsZero() }},
		{"unit_name", "单位", func(p *Purchase) bool { return blankStr(p.UnitName) }},
		{"usage", "用途", func(p *Purchase) bool { return blankStr(p.Usage) }},
	}, "PURCHASE_APPROVAL_EXPORT_FIELDS_REQUIRED", "导出申购评审表前请补全：")
}

// monthsBefore anchor 往前退 n 个自然月的同一天；目标月没有该日时取该月最后一天。
func monthsBefore(anchor jtype.Date, months int) jtype.Date {
	idx := int(anchor.Month()) - 1 - months
	year := anchor.Year() + floorDiv(idx, 12)
	month := time.Month(floorMod(idx, 12) + 1)
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return jtype.NewDate(year, month, min(anchor.Day(), last))
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func floorMod(a, b int) int { return a - floorDiv(a, b)*b }
