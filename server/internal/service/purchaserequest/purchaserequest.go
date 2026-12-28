// Package purchaserequest 对应原 services/purchase_request_service.py + repositories/purchase_request_repository.py：
// 申购计划转入申购记录、申购记录读写 / 批量编辑 / 退回计划，以及记录列表与筛选项查询。
package purchaserequest

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/events"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/material"
)

// Line 是带 selectin 关系（所属申购单头、图片）的申购记录行。
type Line struct {
	model.PurchaseRequestLine
	Request *model.PurchaseRequest
	Images  []material.Image
}

// scopeAnd 返回 " AND <alias>project_id = ?"（系统上下文返回空串）。
func scopeAnd(s *db.Session, alias string) (string, []any, error) {
	cond, args, err := s.ScopeFilter(alias)
	if err != nil {
		return "", nil, err
	}
	if cond == "1=1" {
		return "", nil, nil
	}
	return " AND " + cond, args, nil
}

// DefaultPurchaseOrderNo 对应 default_purchase_order_no：「申购 YYYY/M/D」（上海时区）。
func DefaultPurchaseOrderNo() string {
	now := time.Now().In(common.Shanghai)
	return fmt.Sprintf("申购 %d/%d/%d", now.Year(), int(now.Month()), now.Day())
}

// nextDefaultPurchaseOrderNo 生成当天唯一的默认申购单号：基础号未占用直接用，否则依次追加 -2、-3。
// 用全局 Redis 锁串行化默认号生成，避免同日同项目/跨项目并发转入得到相同单号。
func nextDefaultPurchaseOrderNo(s *db.Session) (string, error) {
	if _, err := common.AcquireRequiredLock(s, redisx.Key("lock", "purchase-order-no"), 30*time.Second); err != nil {
		return "", err
	}
	base := DefaultPurchaseOrderNo()
	for n := 1; n <= 10000; n++ {
		candidate := base
		if n > 1 {
			candidate = fmt.Sprintf("%s-%d", base, n)
		}
		var one int
		found, err := s.Find(&one, "SELECT 1 FROM purchase_request WHERE purchase_order_no = ? LIMIT 1", candidate)
		if err != nil {
			return "", err
		}
		if !found {
			return candidate, nil
		}
	}
	return "", apperr.New("DATA_CONFLICT", "申购单号生成冲突，请稍后重试").WithStatus(409)
}

// PurchaseRecordRead 对应 purchase_record_read（line 的 Request / Images 必须已加载）。
func PurchaseRecordRead(line *Line) schema.PurchaseRecordRead {
	req := line.Request
	updated := req.UpdatedAt
	if line.UpdatedAt.After(updated) {
		updated = line.UpdatedAt
	}
	return schema.PurchaseRecordRead{
		LineID: line.ID, ProjectID: req.ProjectID, PurchaseRequestID: req.ID,
		PlanDate: line.PlanDateSnapshot, PurchaseOrderNo: req.PurchaseOrderNo,
		TraceNo: line.TraceNo, ContractNo: req.ContractNo, VesselNo: line.VesselNo,
		ConsolidationDate: req.ConsolidationDate, ConsolidationPort: req.ConsolidationPort, SailingDate: req.SailingDate,
		ContractSignDate: line.ContractSignDate, UnitPrice: line.UnitPrice, Status: line.Status,
		MaterialCode: line.MaterialCodeSnapshot, Category: line.CategorySnapshot,
		DemandDepartment: line.DemandDepartmentSnapshot, MaterialName: line.MaterialNameSnapshot,
		ModelSpec: line.ModelSpecSnapshot, UnitName: line.UnitNameSnapshot, PurchaseQty: line.PurchaseQty,
		ActualDemandPerson: line.ActualDemandPersonSnapshot, PurchaseResponsible: line.PurchaseResponsibleSnapshot,
		Salesperson: line.Salesperson, PlanRemark: line.PlanRemarkSnapshot, RecordRemark: req.Remark,
		Usage: line.Usage, SubitemNo: line.SubitemNo, Images: material.FileReads(line.Images),
		PurchaseDate: req.PurchaseDate,
		CreatedAt:    schema.NewAwareTime(req.CreatedAt), UpdatedAt: schema.NewAwareTime(updated), Version: req.Version,
	}
}

// PurchaseRecordReads 批量组装。
func PurchaseRecordReads(lines []*Line) []schema.PurchaseRecordRead {
	out := make([]schema.PurchaseRecordRead, len(lines))
	for i, l := range lines {
		out[i] = PurchaseRecordRead(l)
	}
	return out
}

// ---------------- 关系加载 ----------------

func wrapLines(rows []model.PurchaseRequestLine) []*Line {
	out := make([]*Line, len(rows))
	for i := range rows {
		out[i] = &Line{PurchaseRequestLine: rows[i]}
	}
	return out
}

type imageRow struct {
	OwnerID   int64 `db:"link_owner_id"`
	SortOrder int64 `db:"link_sort_order"`
	model.FileObject
}

// loadLineImages 一次 IN 查询加载多行的图片（按 sort_order）。
func loadLineImages(s *db.Session, lineIDs []int64) (map[int64][]material.Image, error) {
	out := map[int64][]material.Image{}
	if len(lineIDs) == 0 {
		return out, nil
	}
	var rows []imageRow
	q := "SELECT i.line_id AS link_owner_id, i.sort_order AS link_sort_order, " + model.Prefixed("f", model.ColsFileObject) +
		" FROM purchase_request_line_image i JOIN file_object f ON f.id = i.file_id WHERE i.line_id IN (?)" +
		" ORDER BY i.line_id, i.sort_order"
	if err := s.SelectIn(&rows, q, lineIDs); err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.OwnerID] = append(out[r.OwnerID], material.Image{FileID: r.FileObject.ID, SortOrder: r.SortOrder, File: r.FileObject})
	}
	return out, nil
}

// loadRequests 按 id 批量加载申购单头（可加行锁）。
func loadRequests(s *db.Session, ids []int64, forUpdate bool) (map[int64]*model.PurchaseRequest, error) {
	out := map[int64]*model.PurchaseRequest{}
	if len(ids) == 0 {
		return out, nil
	}
	scope, sargs, err := scopeAnd(s, "")
	if err != nil {
		return nil, err
	}
	q := "SELECT " + model.ColsPurchaseRequest + " FROM purchase_request WHERE id IN (?)" + scope + " ORDER BY id"
	if forUpdate {
		q += " FOR UPDATE"
	}
	var rows []model.PurchaseRequest
	if err := s.SelectIn(&rows, q, append([]any{ids}, sargs...)...); err != nil {
		return nil, err
	}
	for i := range rows {
		out[rows[i].ID] = &rows[i]
	}
	return out, nil
}

func uniqueRequestIDs(lines []*Line) []int64 {
	seen := map[int64]bool{}
	ids := []int64{}
	for _, l := range lines {
		if !seen[l.PurchaseRequestID] {
			seen[l.PurchaseRequestID] = true
			ids = append(ids, l.PurchaseRequestID)
		}
	}
	return ids
}

// LoadLineRelations 批量加载申购单头与图片（selectin）。
func LoadLineRelations(s *db.Session, lines []*Line) error {
	if len(lines) == 0 {
		return nil
	}
	requests, err := loadRequests(s, uniqueRequestIDs(lines), false)
	if err != nil {
		return err
	}
	ids := make([]int64, len(lines))
	for i, l := range lines {
		ids[i] = l.ID
	}
	images, err := loadLineImages(s, ids)
	if err != nil {
		return err
	}
	for _, l := range lines {
		l.Request = requests[l.PurchaseRequestID]
		l.Images = images[l.ID]
		if l.Images == nil {
			l.Images = []material.Image{}
		}
	}
	return nil
}

// LinesByIDs 按 id 读取申购记录行（含关系，按传入 id 不保证顺序）。
func LinesByIDs(s *db.Session, ids []int64) ([]*Line, error) {
	if len(ids) == 0 {
		return []*Line{}, nil
	}
	scope, sargs, err := scopeAnd(s, "")
	if err != nil {
		return nil, err
	}
	var rows []model.PurchaseRequestLine
	if err := s.SelectIn(&rows, "SELECT "+model.ColsPurchaseRequestLine+" FROM purchase_request_line WHERE id IN (?)"+scope, append([]any{ids}, sargs...)...); err != nil {
		return nil, err
	}
	lines := wrapLines(rows)
	if err := LoadLineRelations(s, lines); err != nil {
		return nil, err
	}
	return lines, nil
}

// linesBySourcePlanIDs 按来源计划 id 查找当前项目已有记录行，用于转换幂等重放。
func linesBySourcePlanIDs(s *db.Session, projectID int64, ids []int64) (map[int64]*Line, error) {
	out := map[int64]*Line{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []model.PurchaseRequestLine
	if err := s.SelectIn(&rows, "SELECT "+model.ColsPurchaseRequestLine+" FROM purchase_request_line WHERE project_id = ? AND source_plan_id IN (?)", append([]any{projectID}, ids)...); err != nil {
		return nil, err
	}
	lines := wrapLines(rows)
	if err := LoadLineRelations(s, lines); err != nil {
		return nil, err
	}
	for _, l := range lines {
		if l.SourcePlanID != nil {
			out[*l.SourcePlanID] = l
		}
	}
	return out, nil
}

// ---------------- 读取单条 ----------------

// FindPurchaseRecord 对应 repository.get_purchase_record：不存在返回 nil。
func FindPurchaseRecord(s *db.Session, lineID int64, forUpdate bool) (*Line, error) {
	scope, sargs, err := scopeAnd(s, "")
	if err != nil {
		return nil, err
	}
	q := "SELECT " + model.ColsPurchaseRequestLine + " FROM purchase_request_line WHERE id = ?" + scope
	if forUpdate {
		q += " FOR UPDATE"
	}
	var row model.PurchaseRequestLine
	ok, err := s.Find(&row, q, append([]any{lineID}, sargs...)...)
	if err != nil || !ok {
		return nil, err
	}
	line := &Line{PurchaseRequestLine: row}
	if err := LoadLineRelations(s, []*Line{line}); err != nil {
		return nil, err
	}
	return line, nil
}

// GetPurchaseRecord 对应 get_purchase_record：不存在报 NOT_FOUND「申购记录不存在」。
func GetPurchaseRecord(s *db.Session, lineID int64, forUpdate bool) (*Line, error) {
	line, err := FindPurchaseRecord(s, lineID, forUpdate)
	if err != nil {
		return nil, err
	}
	if line == nil {
		return nil, apperr.NotFound("申购记录")
	}
	return line, nil
}

// ---------------- 写入辅助 ----------------

func emptyToNil(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	return p
}

func saveRequest(s *db.Session, r *model.PurchaseRequest) error {
	prev := r.Version - 1
	r.UpdatedAt = common.UTCNow()
	res, err := s.Exec("UPDATE purchase_request SET purchase_order_no = ?, contract_no = ?, consolidation_date = ?, consolidation_port = ?, sailing_date = ?, remark = ?, purchase_date = ?, version = ?, updated_at = ? WHERE id = ? AND project_id = ? AND version = ?",
		r.PurchaseOrderNo, r.ContractNo, r.ConsolidationDate, r.ConsolidationPort, r.SailingDate, r.Remark,
		r.PurchaseDate, r.Version, r.UpdatedAt, r.ID, r.ProjectID, prev)
	if err != nil {
		return err
	}
	return common.RequireVersionWrite(s, res, prev, "SELECT version FROM purchase_request WHERE id = ? AND project_id = ?", r.ID, r.ProjectID)
}

// SaveRequest 写回申购单头（updated_at 置当前时间）。
func SaveRequest(s *db.Session, r *model.PurchaseRequest) error { return saveRequest(s, r) }

func saveLine(s *db.Session, l *model.PurchaseRequestLine) error {
	prev := l.Version - 1
	l.UpdatedAt = common.UTCNow()
	res, err := s.Exec("UPDATE purchase_request_line SET plan_date_snapshot = ?, material_code_snapshot = ?, category_snapshot = ?, demand_department_snapshot = ?, material_name_snapshot = ?, model_spec_snapshot = ?, unit_name_snapshot = ?, actual_demand_person_snapshot = ?, purchase_responsible_snapshot = ?, plan_remark_snapshot = ?, purchase_qty = ?, status = ?, `usage` = ?, subitem_no = ?, trace_no = ?, vessel_no = ?, salesperson = ?, contract_sign_date = ?, unit_price = ?, version = ?, updated_at = ? WHERE id = ? AND project_id = ? AND version = ?",
		l.PlanDateSnapshot, l.MaterialCodeSnapshot, l.CategorySnapshot,
		l.DemandDepartmentSnapshot, l.MaterialNameSnapshot, l.ModelSpecSnapshot, l.UnitNameSnapshot,
		l.ActualDemandPersonSnapshot, l.PurchaseResponsibleSnapshot, l.PlanRemarkSnapshot,
		l.PurchaseQty, l.Status, l.Usage, l.SubitemNo, l.TraceNo, l.VesselNo, l.Salesperson, l.ContractSignDate,
		l.UnitPrice, l.Version, l.UpdatedAt, l.ID, l.ProjectID, prev)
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

// SaveLine 写回申购记录行（updated_at 置当前时间）。
func SaveLine(s *db.Session, l *model.PurchaseRequestLine) error { return saveLine(s, l) }

func insertLineImages(s *db.Session, lineID int64, fileIDs []string) error {
	if len(fileIDs) == 0 {
		return nil
	}
	values := make([]string, len(fileIDs))
	args := make([]any, 0, len(fileIDs)*3)
	for i, id := range fileIDs {
		values[i] = "(?, ?, ?)"
		args = append(args, lineID, id, i)
	}
	_, err := s.Exec("INSERT INTO purchase_request_line_image (line_id, file_id, sort_order) VALUES "+strings.Join(values, ", "), args...)
	return err
}

func imagesFromFiles(files []model.FileObject) []material.Image {
	out := make([]material.Image, len(files))
	for i, f := range files {
		out[i] = material.Image{FileID: f.ID, SortOrder: int64(i), File: f}
	}
	return out
}

// ---------------- 转入申购记录 ----------------

// MovePlanToRecord 对应 move_plan_to_record。
func MovePlanToRecord(s *db.Session, materialID int64, data schema.MovePurchasePlanRequest, isAdmin bool) (*Line, error) {
	lines, err := MovePlansToRecord(s, []int64{materialID}, data, isAdmin)
	if err != nil {
		return nil, err
	}
	return lines[0], nil
}

// BatchMovePlansToRecord 对应 batch_move_plans_to_record。
func BatchMovePlansToRecord(s *db.Session, data schema.BatchMovePurchasePlansRequest, isAdmin bool) ([]*Line, error) {
	return MovePlansToRecord(s, data.MaterialIDs, data.MovePurchasePlanRequest, isAdmin)
}

// MovePlansToRecord 实时把计划转成记录：加项目级互斥锁后，校验/幂等判断 → 锁定计划 → 新建记录与快照 →
// 同事务删除计划。同一批次重试会按 source_plan_id 返回已生成的记录。
func MovePlansToRecord(s *db.Session, materialIDs []int64, data schema.MovePurchasePlanRequest, isAdmin bool) ([]*Line, error) {
	seen := map[int64]bool{}
	ids := []int64{}
	for _, id := range materialIDs {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	pid, err := s.ProjectID()
	if err != nil {
		return nil, err
	}
	if _, err := common.AcquireRequiredLock(s, redisx.Key("lock", "purchase-convert", strconv.FormatInt(pid, 10)), 30*time.Second); err != nil {
		return nil, err
	}
	existing, err := linesBySourcePlanIDs(s, pid, ids)
	if err != nil {
		return nil, err
	}
	if len(existing) > 0 {
		if len(existing) == len(ids) {
			out := make([]*Line, len(ids))
			for i, id := range ids {
				out[i] = existing[id]
			}
			return out, nil
		}
		moved := make([]int64, 0, len(existing))
		for id := range existing {
			moved = append(moved, id)
		}
		sort.Slice(moved, func(i, j int) bool { return moved[i] < moved[j] })
		return nil, apperr.New("PLAN_ALREADY_MOVED", "部分申购计划已转入申购记录").WithStatus(409).
			WithDetails(apperr.D{"material_ids": moved})
	}
	var rows []model.PurchaseMaterial
	if err := s.SelectIn(&rows, "SELECT "+model.ColsPurchaseMaterial+" FROM purchase_material WHERE id IN (?) AND project_id = ? ORDER BY id FOR UPDATE", ids, pid); err != nil {
		return nil, err
	}
	if len(rows) != len(ids) {
		return nil, apperr.NotFound("申购计划")
	}
	materials := make([]*material.Purchase, len(rows))
	for i := range rows {
		materials[i] = &material.Purchase{PurchaseMaterial: rows[i]}
	}
	if err := material.LoadPurchaseRelations(s, materials); err != nil {
		return nil, err
	}
	if !isAdmin {
		for _, m := range materials {
			if m.StatusValue() == domain.PlanStatusArchived {
				return nil, apperr.New("ARCHIVED_PURCHASE_PLAN_WRITE_FORBIDDEN", "仅系统管理员可操作已归档申购计划").WithStatus(403)
			}
		}
	}
	uncoded := []int64{}
	for _, m := range materials {
		if m.MaterialCode == nil || *m.MaterialCode == "" {
			uncoded = append(uncoded, m.ID)
		}
	}
	if len(uncoded) > 0 {
		return nil, apperr.New("MATERIAL_CODE_REQUIRED", "未编码物资不能转入申购记录").WithStatus(409).
			WithDetails(apperr.D{"material_ids": uncoded})
	}

	now := common.UTCNow()
	var orderNo *string
	if data.PurchaseOrderNo.Set {
		value := emptyToNil(data.PurchaseOrderNo.Ptr())
		if value != nil && strings.TrimSpace(*value) == DefaultPurchaseOrderNo() {
			// 前端预填 / 接口显式携带的「当天默认单号」按自动生成处理，保证同日不重号。
			generated, err := nextDefaultPurchaseOrderNo(s)
			if err != nil {
				return nil, err
			}
			orderNo = &generated
		} else {
			orderNo = value
		}
	} else {
		generated, err := nextDefaultPurchaseOrderNo(s)
		if err != nil {
			return nil, err
		}
		orderNo = &generated
	}
	req := &model.PurchaseRequest{
		PurchaseOrderNo: orderNo, ContractNo: emptyToNil(data.ContractNo),
		ConsolidationDate: data.ConsolidationDate, ConsolidationPort: emptyToNil(data.ConsolidationPort),
		SailingDate: data.SailingDate, Remark: data.RecordRemark, PurchaseDate: &data.PurchaseDate,
		ProjectID: pid, CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	reqID, err := s.Insert("INSERT INTO purchase_request (purchase_order_no, contract_no, consolidation_date, consolidation_port, sailing_date, remark, purchase_date, project_id, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		req.PurchaseOrderNo, req.ContractNo, req.ConsolidationDate, req.ConsolidationPort, req.SailingDate,
		req.Remark, req.PurchaseDate, req.ProjectID, req.CreatedAt, req.UpdatedAt, req.Version)
	if err != nil {
		return nil, err
	}
	req.ID = reqID
	lines := make([]*Line, 0, len(materials))
	for _, m := range materials {
		mid := m.ID
		l := model.PurchaseRequestLine{
			PurchaseRequestID: reqID, SourcePlanID: &mid, PlanDateSnapshot: m.PlanDate,
			MaterialCodeSnapshot: m.MaterialCode, CategorySnapshot: m.Category, UrgencySnapshot: m.Urgency,
			DemandDepartmentSnapshot: m.DemandDepartment,
			MaterialNameSnapshot:     m.Name, ModelSpecSnapshot: m.ModelSpec, UnitNameSnapshot: m.UnitName,
			ActualDemandPersonSnapshot: m.ActualDemandPerson, PurchaseResponsibleSnapshot: m.PurchaseResponsible,
			PlanRemarkSnapshot: m.Remark, PurchaseQty: m.PlannedQty,
			Status: data.Status, Usage: m.Usage, SubitemNo: m.SubitemNo,
			TraceNo: emptyToNil(data.TraceNo), VesselNo: emptyToNil(data.VesselNo),
			Salesperson: data.Salesperson, ContractSignDate: data.ContractSignDate,
			ProjectID: pid, CreatedAt: now, UpdatedAt: now, Version: 1,
		}
		id, err := s.Insert("INSERT INTO purchase_request_line (purchase_request_id, source_plan_id, plan_date_snapshot, material_code_snapshot, category_snapshot, urgency_snapshot, demand_department_snapshot, material_name_snapshot, model_spec_snapshot, unit_name_snapshot, actual_demand_person_snapshot, purchase_responsible_snapshot, plan_remark_snapshot, purchase_qty, status, `usage`, subitem_no, trace_no, vessel_no, salesperson, contract_sign_date, unit_price, project_id, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			l.PurchaseRequestID, l.SourcePlanID, l.PlanDateSnapshot, l.MaterialCodeSnapshot,
			l.CategorySnapshot, l.UrgencySnapshot, l.DemandDepartmentSnapshot, l.MaterialNameSnapshot, l.ModelSpecSnapshot, l.UnitNameSnapshot,
			l.ActualDemandPersonSnapshot, l.PurchaseResponsibleSnapshot, l.PlanRemarkSnapshot,
			l.PurchaseQty, l.Status, l.Usage, l.SubitemNo, l.TraceNo, l.VesselNo, l.Salesperson, l.ContractSignDate,
			l.UnitPrice, l.ProjectID, l.CreatedAt, l.UpdatedAt, l.Version)
		if err != nil {
			return nil, err
		}
		l.ID = id
		fileIDs := material.ImageIDs(m.Images)
		if err := insertLineImages(s, id, fileIDs); err != nil {
			return nil, err
		}
		images := make([]material.Image, len(m.Images))
		for i, img := range m.Images {
			images[i] = material.Image{FileID: img.FileID, SortOrder: int64(i), File: img.File}
		}
		lines = append(lines, &Line{PurchaseRequestLine: l, Request: req, Images: images})
	}
	if _, err := s.ExecIn("DELETE FROM purchase_material WHERE id IN (?) AND project_id = ?", ids, pid); err != nil {
		return nil, err
	}
	if err := events.Publish(s, domain.EventPurchaseRecordCreated, map[string]any{
		"id": reqID, "purchase_order_no": req.PurchaseOrderNo, "line_count": len(lines),
		"plan_ids": ids,
	}); err != nil {
		return nil, err
	}
	common.BumpPurchaseOptions(s)
	return lines, nil
}

// ---------------- 编辑 ----------------

// UpdatePurchaseRecord 对应 update_purchase_record：image_ids 为 nil 时不动图片。
func UpdatePurchaseRecord(s *db.Session, line *Line, data schema.PurchaseRecordUpdate) (*Line, error) {
	req := line.Request
	v := data.Version
	if err := apperr.ValidateVersion(&v, req.Version); err != nil {
		return nil, err
	}
	var files []model.FileObject
	if data.ImageIDs != nil {
		var err error
		if files, err = material.Files(s, *data.ImageIDs); err != nil {
			return nil, err
		}
	}
	req.PurchaseOrderNo = emptyToNil(data.PurchaseOrderNo)
	line.TraceNo = emptyToNil(data.TraceNo)
	req.ContractNo = emptyToNil(data.ContractNo)
	line.VesselNo = emptyToNil(data.VesselNo)
	req.ConsolidationDate = data.ConsolidationDate
	req.ConsolidationPort = emptyToNil(data.ConsolidationPort)
	req.SailingDate = data.SailingDate
	req.PurchaseDate = data.PurchaseDate
	line.Salesperson = data.Salesperson
	line.ContractSignDate = data.ContractSignDate
	line.UnitPrice = data.UnitPrice
	req.Remark = data.RecordRemark
	req.Version++
	line.PlanDateSnapshot = data.PlanDate
	line.MaterialCodeSnapshot = data.MaterialCode
	line.CategorySnapshot = data.Category
	line.DemandDepartmentSnapshot = data.DemandDepartment
	line.MaterialNameSnapshot = data.MaterialName
	line.ModelSpecSnapshot = data.ModelSpec
	line.UnitNameSnapshot = data.UnitName
	line.ActualDemandPersonSnapshot = data.ActualDemandPerson
	line.PurchaseResponsibleSnapshot = data.PurchaseResponsible
	line.PlanRemarkSnapshot = data.PlanRemark
	line.PurchaseQty = data.PurchaseQty
	line.Status = data.Status
	line.Usage = data.Usage
	line.SubitemNo = data.SubitemNo
	line.Version++
	if err := saveRequest(s, req); err != nil {
		return nil, err
	}
	if err := saveLine(s, &line.PurchaseRequestLine); err != nil {
		return nil, err
	}
	if data.ImageIDs != nil {
		if _, err := s.Exec("DELETE FROM purchase_request_line_image WHERE line_id = ?", line.ID); err != nil {
			return nil, err
		}
		if err := insertLineImages(s, line.ID, *data.ImageIDs); err != nil {
			return nil, err
		}
		line.Images = imagesFromFiles(files)
	}
	common.BumpPurchaseOptions(s)
	return line, nil
}

// BatchUpdatePurchaseRecords 对应 batch_update_purchase_records：锁定行与申购单头，按申购单头版本校验后批量改写。
func BatchUpdatePurchaseRecords(s *db.Session, data schema.BatchUpdatePurchaseRecordsRequest) ([]*Line, error) {
	lineIDs := make([]int64, len(data.Records))
	for i, r := range data.Records {
		lineIDs[i] = r.LineID
	}
	pid, err := s.ProjectID()
	if err != nil {
		return nil, err
	}
	var rows []model.PurchaseRequestLine
	if err := s.SelectIn(&rows, "SELECT "+model.ColsPurchaseRequestLine+" FROM purchase_request_line WHERE id IN (?) AND project_id = ? ORDER BY id FOR UPDATE", lineIDs, pid); err != nil {
		return nil, err
	}
	lines := wrapLines(rows)
	byID := map[int64]*Line{}
	for _, l := range lines {
		byID[l.ID] = l
	}
	if len(byID) != len(lineIDs) {
		return nil, apperr.NotFound("申购记录")
	}
	requests, err := loadRequests(s, uniqueRequestIDs(lines), true)
	if err != nil {
		return nil, err
	}
	for _, ref := range data.Records {
		v := ref.Version
		if err := apperr.ValidateVersion(&v, requests[byID[ref.LineID].PurchaseRequestID].Version); err != nil {
			return nil, err
		}
	}
	// 申购单头字段：选中的申购单全部改写并各自 version + 1（即使只改行字段也会 + 1）。
	selected := []int64{}
	seenReq := map[int64]bool{}
	for _, ref := range data.Records {
		rid := byID[ref.LineID].PurchaseRequestID
		if !seenReq[rid] {
			seenReq[rid] = true
			selected = append(selected, rid)
		}
	}
	for _, rid := range selected {
		r := requests[rid]
		if data.PurchaseOrderNo.Set {
			r.PurchaseOrderNo = emptyToNil(data.PurchaseOrderNo.Ptr())
		}
		if data.ContractNo.Set {
			r.ContractNo = emptyToNil(data.ContractNo.Ptr())
		}
		if data.ConsolidationDate.Set {
			r.ConsolidationDate = data.ConsolidationDate.Ptr()
		}
		if data.ConsolidationPort.Set {
			r.ConsolidationPort = emptyToNil(data.ConsolidationPort.Ptr())
		}
		if data.SailingDate.Set {
			r.SailingDate = data.SailingDate.Ptr()
		}
		if data.PurchaseDate.Set {
			r.PurchaseDate = data.PurchaseDate.Ptr()
		}
		if data.RecordRemark.Set {
			r.Remark = data.RecordRemark.Ptr()
		}
		r.Version++
		if err := saveRequest(s, r); err != nil {
			return nil, err
		}
	}

	updated := make([]*Line, 0, len(data.Records))
	for _, ref := range data.Records {
		line := byID[ref.LineID]
		dirty := false
		if data.PlanDate.Set && !data.PlanDate.V.Equal(line.PlanDateSnapshot.Time) {
			line.PlanDateSnapshot = data.PlanDate.V
			dirty = true
		}
		if data.ActualDemandPerson.Set {
			line.ActualDemandPersonSnapshot = data.ActualDemandPerson.V
			dirty = true
		}
		if data.PurchaseResponsible.Set {
			line.PurchaseResponsibleSnapshot = data.PurchaseResponsible.V
			dirty = true
		}
		if data.Status.Set {
			line.Status = data.Status.V
			dirty = true
		}
		if data.TraceNo.Set {
			line.TraceNo = emptyToNil(data.TraceNo.Ptr())
			dirty = true
		}
		if data.Salesperson.Set {
			line.Salesperson = data.Salesperson.Ptr()
			dirty = true
		}
		if data.VesselNo.Set {
			line.VesselNo = emptyToNil(data.VesselNo.Ptr())
			dirty = true
		}
		if data.ContractSignDate.Set {
			line.ContractSignDate = data.ContractSignDate.Ptr()
			dirty = true
		}
		if data.UnitPrice.Set {
			line.UnitPrice = data.UnitPrice.Ptr()
			dirty = true
		}
		if dirty {
			line.Version++
			if err := saveLine(s, &line.PurchaseRequestLine); err != nil {
				return nil, err
			}
		}
		updated = append(updated, line)
	}
	ids := make([]int64, len(lines))
	for i, l := range lines {
		ids[i] = l.ID
	}
	images, err := loadLineImages(s, ids)
	if err != nil {
		return nil, err
	}
	for _, l := range lines {
		l.Request = requests[l.PurchaseRequestID]
		l.Images = images[l.ID]
		if l.Images == nil {
			l.Images = []material.Image{}
		}
	}
	common.BumpPurchaseOptions(s)
	return updated, nil
}

// ---------------- 退回申购计划 ----------------

// insertPlanFromLine 从记录快照重建申购计划（原计划已被定时清理时使用）。
func insertPlanFromLine(s *db.Session, line *Line) (int64, error) {
	now := common.UTCNow()
	urgency := strings.TrimSpace(line.UrgencySnapshot)
	if urgency == "" {
		urgency = "正常"
	}
	id, err := s.Insert("INSERT INTO purchase_material (plan_date, material_code, category, urgency, demand_department, name, model_spec, unit_name, actual_demand_person, purchase_responsible, planned_qty, `usage`, subitem_no, remark, status, project_id, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		line.PlanDateSnapshot, line.MaterialCodeSnapshot, line.CategorySnapshot, urgency,
		line.DemandDepartmentSnapshot, line.MaterialNameSnapshot, line.ModelSpecSnapshot, line.UnitNameSnapshot,
		line.ActualDemandPersonSnapshot, line.PurchaseResponsibleSnapshot, line.PurchaseQty, line.Usage, line.SubitemNo,
		line.PlanRemarkSnapshot, domain.PurchasePlanStatus.ToDB(domain.PlanStatusNormal),
		line.ProjectID, now, now, 1)
	if err != nil {
		return 0, err
	}
	if len(line.Images) > 0 {
		values := make([]string, len(line.Images))
		args := make([]any, 0, len(line.Images)*3)
		for i, img := range line.Images {
			values[i] = "(?, ?, ?)"
			args = append(args, id, img.FileID, img.SortOrder)
		}
		if _, err := s.Exec("INSERT INTO purchase_material_image (material_id, file_id, sort_order) VALUES "+strings.Join(values, ", "), args...); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// RestorePurchaseRecordToPlan 对应 restore_purchase_record_to_plan：始终从记录快照重建新计划；
// 申购单只剩这一行时整单删除，否则删除该行并 version + 1。
func RestorePurchaseRecordToPlan(s *db.Session, line *Line, version *int64) (*material.Purchase, error) {
	requests, err := loadRequests(s, []int64{line.PurchaseRequestID}, true)
	if err != nil {
		return nil, err
	}
	req := requests[line.PurchaseRequestID]
	if req == nil {
		return nil, apperr.NotFound("申购记录")
	}
	if err := apperr.ValidateVersion(version, req.Version); err != nil {
		return nil, err
	}
	materialID, err := insertPlanFromLine(s, line)
	if err != nil {
		return nil, err
	}
	var otherID int64
	other, err := s.Find(&otherID, "SELECT id FROM purchase_request_line WHERE purchase_request_id = ? AND id != ? AND project_id = ? LIMIT 1", req.ID, line.ID, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if _, err := s.Exec("DELETE FROM purchase_request_line_image WHERE line_id = ?", line.ID); err != nil {
		return nil, err
	}
	if _, err := s.Exec("DELETE FROM purchase_request_line WHERE id = ? AND project_id = ?", line.ID, line.ProjectID); err != nil {
		return nil, err
	}
	if !other {
		if _, err := s.Exec("DELETE FROM purchase_request WHERE id = ? AND project_id = ? AND version = ?", req.ID, req.ProjectID, req.Version); err != nil {
			return nil, err
		}
	} else {
		req.Version++
		if err := saveRequest(s, req); err != nil {
			return nil, err
		}
	}
	common.BumpPurchaseOptions(s)
	return material.GetPurchase(s, materialID)
}

// DeletePurchaseRecord 物理删除一条申购记录行并解除图片关联；申购单无其他行时同时删除单头，
// 否则递增单头版本。不恢复申购计划，附件池中的 file_object 由清理任务处理。
func DeletePurchaseRecord(s *db.Session, line *Line, version *int64) error {
	requests, err := loadRequests(s, []int64{line.PurchaseRequestID}, true)
	if err != nil {
		return err
	}
	req := requests[line.PurchaseRequestID]
	if req == nil {
		return apperr.NotFound("申购记录")
	}
	if err := apperr.ValidateVersion(version, req.Version); err != nil {
		return err
	}
	var otherID int64
	other, err := s.Find(&otherID, "SELECT id FROM purchase_request_line WHERE purchase_request_id = ? AND id != ? AND project_id = ? LIMIT 1", req.ID, line.ID, req.ProjectID)
	if err != nil {
		return err
	}
	if _, err := s.Exec("DELETE FROM purchase_request_line_image WHERE line_id = ?", line.ID); err != nil {
		return err
	}
	if _, err := s.Exec("DELETE FROM purchase_request_line WHERE id = ? AND project_id = ?", line.ID, line.ProjectID); err != nil {
		return err
	}
	if !other {
		if _, err := s.Exec("DELETE FROM purchase_request WHERE id = ? AND project_id = ? AND version = ?", req.ID, req.ProjectID, req.Version); err != nil {
			return err
		}
	} else {
		req.Version++
		if err := saveRequest(s, req); err != nil {
			return err
		}
	}
	common.BumpPurchaseOptions(s)
	return nil
}

// ReorderPurchaseRecords 调整申购记录展示顺序：ids 是按新顺序排列的行 id 子集（通常是当前页全部行），
// 其余记录保持原有相对位置。事务内先按 id 升序锁记录行、再按 id 升序锁申购单头（与整单同步 / 删除等
// 写操作一致，避免死锁），再按当前默认展示顺序整体写回 1..N 的 sort_order（值越小越靠前；新记录
// sort_order=0 仍在最前）。调用方负责请求级事务提交。
func ReorderPurchaseRecords(s *db.Session, ids []int64) error {
	if len(ids) <= 1 {
		return nil
	}
	var rows []struct {
		ID        int64 `db:"id"`
		ProjectID int64 `db:"project_id"`
		SortOrder int64 `db:"sort_order"`
	}
	if err := s.Select(&rows, "SELECT id, project_id, sort_order FROM purchase_request_line ORDER BY id FOR UPDATE"); err != nil {
		return err
	}
	var headers []struct {
		ID int64 `db:"id"`
	}
	if err := s.Select(&headers, "SELECT id FROM purchase_request ORDER BY id FOR UPDATE"); err != nil {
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
			return apperr.NotFound("申购记录")
		}
	}
	// 当前顺序由数据库计算（与列表默认排序同一表达式，字符串比较沿用数据库排序规则）；
	// 过滤掉加锁后并发新增、未参与本次重排的记录。
	var current []struct {
		ID int64 `db:"id"`
	}
	q := "SELECT l.id FROM purchase_request_line l JOIN purchase_request r ON r.id = l.purchase_request_id" +
		" ORDER BY l.sort_order ASC, (r.purchase_order_no IS NULL OR TRIM(r.purchase_order_no) = ''), r.purchase_order_no DESC," +
		" (l.trace_no IS NULL OR TRIM(l.trace_no) = ''), l.trace_no DESC, l.id DESC"
	if err := s.Select(&current, q); err != nil {
		return err
	}
	order := make([]int64, 0, len(rows))
	for _, row := range current {
		if _, locked := oldSort[row.ID]; locked {
			order = append(order, row.ID)
		}
	}
	if len(order) != len(oldSort) {
		return apperr.New("DATA_CONFLICT", "申购记录列表已变化，请刷新后重试").WithStatus(409)
	}
	wanted := make(map[int64]bool, len(ids))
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
		return apperr.New("VALIDATION_ERROR", "申购记录 id 不能重复").WithStatus(422)
	}
	for i, slot := range slots {
		order[slot] = ids[i]
	}
	updates := make([]recordSortUpdate, 0, len(order))
	for i, id := range order {
		rank := int64(i + 1)
		if oldSort[id] != rank {
			updates = append(updates, recordSortUpdate{ID: id, SortOrder: rank})
		}
	}
	return applyRecordSortUpdates(s, updates)
}

type recordSortUpdate struct {
	ID        int64
	SortOrder int64
}

// applyRecordSortUpdates 分块批量回写 sort_order（200 行一批），不刷新 version / updated_at。
func applyRecordSortUpdates(s *db.Session, updates []recordSortUpdate) error {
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
		q := "UPDATE purchase_request_line AS l SET sort_order = v.sort_order FROM (VALUES " +
			strings.Join(placeholders, ", ") + ") AS v(id, sort_order) WHERE l.id = v.id"
		if _, err := s.Exec(q, args...); err != nil {
			return err
		}
	}
	return nil
}

// ---------------- 查询 ----------------

// PurchaseRecordSortColumns 申购记录列表可排序列白名单（sort_by → 列）。
var PurchaseRecordSortColumns = map[string]string{
	"plan_date":            "l.plan_date_snapshot",
	"category":             "l.category_snapshot",
	"demand_department":    "l.demand_department_snapshot",
	"material_name":        "l.material_name_snapshot",
	"model_spec":           "l.model_spec_snapshot",
	"material_code":        "l.material_code_snapshot",
	"actual_demand_person": "l.actual_demand_person_snapshot",
	"purchase_responsible": "l.purchase_responsible_snapshot",
	"purchase_date":        "r.purchase_date",
	"purchase_order_no":    "r.purchase_order_no",
	"contract_no":          "r.contract_no",
	"vessel_no":            "l.vessel_no",
	"consolidation_date":   "r.consolidation_date",
	"consolidation_port":   "r.consolidation_port",
	"sailing_date":         "r.sailing_date",
	"trace_no":             "l.trace_no",
	"contract_sign_date":   "l.contract_sign_date",
	"unit_price":           "l.unit_price",
	"purchase_qty":         "l.purchase_qty",
	"usage":                "l.`usage`",
	"subitem_no":           "l.subitem_no",
	"salesperson":          "l.salesperson",
	"status":               "l.status",
}

func castText(col string) string { return "CAST(" + col + " AS VARCHAR)" }

// PurchaseRecordSearchColumns search_field → 列表达式。
var PurchaseRecordSearchColumns = map[string]string{
	"plan_date":          castText("l.plan_date_snapshot"),
	"purchase_order_no":  "r.purchase_order_no",
	"trace_no":           "l.trace_no",
	"contract_no":        "r.contract_no",
	"vessel_no":          "l.vessel_no",
	"consolidation_date": castText("r.consolidation_date"),
	"consolidation_port": "r.consolidation_port",
	"sailing_date":       castText("r.sailing_date"),
	"contract_sign_date": castText("l.contract_sign_date"),
	"unit_price":         castText("l.unit_price"),
	"category":           "l.category_snapshot",
	"material_code":      "l.material_code_snapshot",
	"material_name":      "l.material_name_snapshot",
	"model_spec":         "l.model_spec_snapshot",
	"unit_name":          "l.unit_name_snapshot",
	"purchase_qty":       castText("l.purchase_qty"),
	"salesperson":        "l.salesperson",
	"status":             "l.status",
	"purchase_date":      castText("r.purchase_date"),
	"usage":              "l.`usage`",
	"subitem_no":         "l.subitem_no",
	"plan_remark":        "l.plan_remark_snapshot",
	"record_remark":      "r.remark",
}

var recordKeywordColumns = []string{
	"r.purchase_order_no", "l.trace_no", "r.contract_no", "l.vessel_no", castText("r.consolidation_date"),
	"r.consolidation_port", castText("r.sailing_date"), castText("l.contract_sign_date"), castText("l.unit_price"),
	"l.salesperson", "r.remark", castText("l.plan_date_snapshot"), "l.status",
	"l.material_code_snapshot", "l.category_snapshot", "l.material_name_snapshot", "l.model_spec_snapshot",
	"l.unit_name_snapshot", castText("l.purchase_qty"), "l.`usage`", "l.subitem_no", "l.actual_demand_person_snapshot",
	"l.purchase_responsible_snapshot", "l.plan_remark_snapshot", castText("r.purchase_date"),
}

const recordFrom = " FROM purchase_request_line l JOIN purchase_request r ON r.id = l.purchase_request_id"

func pyStrip(v string) string { return strings.TrimFunc(v, common.PyIsSpace) }

func recordScope(s *db.Session) (*common.Where, error) {
	w := &common.Where{}
	if err := w.Scope(s, "l."); err != nil {
		return nil, err
	}
	if err := w.Scope(s, "r."); err != nil {
		return nil, err
	}
	return w, nil
}

// RecordSearch 是 search_purchase_records 的参数。
type RecordSearch struct {
	Status              *string
	EmptyStatus         bool
	Keyword             *string
	SearchField         *string
	SearchValue         *string
	PurchaseOrderNo     *string
	TraceNo             *string
	Category            *string
	MaterialCode        *string
	Name                *string
	ModelSpec           *string
	Usage               *string
	ActualDemandPerson  *string
	PurchaseResponsible *string
	Salesperson         *string
	SubitemNo           *string
	EmptySubitemNo      bool
	Page                int64
	PageSize            int64
	SortBy              *string
	SortOrder           string // "asc"（默认）/ "desc"
}

func nonEmpty(p *string) bool { return p != nil && *p != "" }

// SearchPurchaseRecords 对应 search_purchase_records。
func SearchPurchaseRecords(s *db.Session, q RecordSearch) ([]*Line, int64, error) {
	w, err := recordScope(s)
	if err != nil {
		return nil, 0, err
	}
	if q.EmptyStatus {
		w.Add("(l.status IS NULL OR TRIM(l.status) = ?)", "")
	} else if nonEmpty(q.Status) {
		w.Add("l.status = ?", *q.Status)
	}
	w.ContainsAny(recordKeywordColumns, q.Keyword)
	if nonEmpty(q.SearchField) && nonEmpty(q.SearchValue) {
		col, ok := PurchaseRecordSearchColumns[*q.SearchField]
		if !ok {
			return nil, 0, fmt.Errorf("unknown purchase record search field %q", *q.SearchField)
		}
		w.ContainsAny([]string{col}, q.SearchValue)
	}
	if nonEmpty(q.Category) {
		w.Add("TRIM(l.category_snapshot) = ?", pyStrip(*q.Category))
	}
	if q.EmptySubitemNo {
		w.Add("(l.subitem_no IS NULL OR TRIM(l.subitem_no) = ?)", "")
	} else if nonEmpty(q.SubitemNo) {
		w.Add("TRIM(l.subitem_no) = ?", pyStrip(*q.SubitemNo))
	}
	w.ContainsAny([]string{"r.purchase_order_no"}, q.PurchaseOrderNo)
	w.ContainsAny([]string{"l.trace_no"}, q.TraceNo)
	w.ContainsAny([]string{"l.material_code_snapshot"}, q.MaterialCode)
	w.ContainsAny([]string{"l.material_name_snapshot"}, q.Name)
	w.ContainsAny([]string{"l.model_spec_snapshot"}, q.ModelSpec)
	w.ContainsAny([]string{"l.`usage`"}, q.Usage)
	w.ContainsAny([]string{"l.actual_demand_person_snapshot"}, q.ActualDemandPerson)
	w.ContainsAny([]string{"l.purchase_responsible_snapshot"}, q.PurchaseResponsible)
	w.ContainsAny([]string{"l.salesperson"}, q.Salesperson)
	var total int64
	if err := s.Get(&total, "SELECT COUNT(*)"+recordFrom+w.SQL(), w.Args...); err != nil {
		return nil, 0, err
	}
	var order string
	if col, ok := PurchaseRecordSortColumns[derefStr(q.SortBy)]; ok && nonEmpty(q.SortBy) {
		dir := "ASC"
		if q.SortOrder != "" && q.SortOrder != "asc" {
			dir = "DESC"
		}
		order = col + " " + dir + ", l.id DESC"
	} else {
		// 默认按手动维护的展示顺序（sort_order 越小越靠前）；都为 0（未调整过或新转入）时回落到
		// 原有的申购单号、追溯号倒序，保证未调整顺序时的展示与历史一致。
		order = "l.sort_order ASC, (r.purchase_order_no IS NULL OR TRIM(r.purchase_order_no) = ''), r.purchase_order_no DESC, " +
			"(l.trace_no IS NULL OR TRIM(l.trace_no) = ''), l.trace_no DESC, l.id DESC"
	}
	args := append(append([]any{}, w.Args...), q.PageSize, common.Offset(q.Page, q.PageSize))
	var rows []model.PurchaseRequestLine
	if err := s.Select(&rows, "SELECT "+model.Prefixed("l", model.ColsPurchaseRequestLine)+recordFrom+w.SQL()+" ORDER BY "+order+" LIMIT ? OFFSET ?", args...); err != nil {
		return nil, 0, err
	}
	lines := wrapLines(rows)
	if err := LoadLineRelations(s, lines); err != nil {
		return nil, 0, err
	}
	return lines, total, nil
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// RecordedMaterialCodes 返回申购记录中已出现过的物料编码集合（按当前会话的项目上下文过滤）。
func RecordedMaterialCodes(s *db.Session, codes []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(codes) == 0 {
		return out, nil
	}
	w := common.Where{}
	w.Add("material_code_snapshot IN ("+common.Placeholders(len(codes))+")", common.AnyArgs(codes)...)
	if err := w.Scope(s, ""); err != nil {
		return nil, err
	}
	var vals []*string
	if err := s.Select(&vals, "SELECT DISTINCT material_code_snapshot FROM purchase_request_line"+w.SQL(), w.Args...); err != nil {
		return nil, err
	}
	for _, v := range vals {
		if v != nil {
			out[*v] = true
		}
	}
	return out, nil
}

// InTransitQuantitiesByMaterialCodes 按物料编码汇总申购记录数量（不看状态；按当前会话的项目上下文，
// 系统上下文即全部项目）。只按物料编码快照精准匹配，库中无该编码时不返回。
func InTransitQuantitiesByMaterialCodes(s *db.Session, codes []string) (map[string]jtype.Decimal, error) {
	out := map[string]jtype.Decimal{}
	if len(codes) == 0 {
		return out, nil
	}
	w := common.Where{}
	w.Add("material_code_snapshot IN ("+common.Placeholders(len(codes))+")", common.AnyArgs(codes)...)
	if err := w.Scope(s, ""); err != nil {
		return nil, err
	}
	var rows []struct {
		MaterialCode string        `db:"material_code_snapshot"`
		Quantity     jtype.Decimal `db:"quantity"`
	}
	if err := s.Select(&rows,
		"SELECT material_code_snapshot, COALESCE(SUM(purchase_qty), 0) AS quantity FROM purchase_request_line"+w.SQL()+" GROUP BY material_code_snapshot",
		w.Args...); err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.MaterialCode != "" {
			out[r.MaterialCode] = r.Quantity
		}
	}
	return out, nil
}

// distinctLineValues SELECT DISTINCT col FROM purchase_request_line WHERE cond AND scope ORDER BY col（去掉 NULL）。
func distinctLineValues(s *db.Session, col, cond string, condArgs ...any) ([]string, error) {
	w := common.Where{}
	w.Add(cond, condArgs...)
	if err := w.Scope(s, ""); err != nil {
		return nil, err
	}
	var vals []*string
	if err := s.Select(&vals, "SELECT DISTINCT "+col+" FROM purchase_request_line"+w.SQL()+" ORDER BY "+col, w.Args...); err != nil {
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

// PurchaseSalespersonOptions 对应 purchase_salesperson_options。
func PurchaseSalespersonOptions(s *db.Session) ([]string, error) {
	return distinctLineValues(s, "salesperson", "salesperson IS NOT NULL AND TRIM(salesperson) != ?", "")
}

// PurchaseStatusOptions 对应 purchase_status_options。
func PurchaseStatusOptions(s *db.Session) ([]string, error) {
	return distinctLineValues(s, "status", "status IS NOT NULL AND TRIM(status) != ?", "")
}

// PurchaseSubitemOptions 对应 purchase_subitem_options。
func PurchaseSubitemOptions(s *db.Session) ([]string, error) {
	return distinctLineValues(s, "subitem_no", "subitem_no IS NOT NULL AND TRIM(subitem_no) != ?", "")
}

// PurchaseRecordCategoryOptions 申购记录行的类别去重（取快照列，空值不列）。
func PurchaseRecordCategoryOptions(s *db.Session) ([]string, error) {
	return distinctLineValues(s, "category_snapshot", "category_snapshot IS NOT NULL AND TRIM(category_snapshot) != ?", "")
}

// PurchaseActualDemandPersonOptions 申购记录行的提报员工去重（去掉「空提报员工」的占位值）。
func PurchaseActualDemandPersonOptions(s *db.Session) ([]string, error) {
	return distinctLineValues(s, "actual_demand_person_snapshot",
		"TRIM(actual_demand_person_snapshot) NOT IN (?, ?, ?, ?, ?)", emptyPersonValues...)
}

// PurchaseResponsibleOptions 申购记录行的实际需求人去重（取快照列）。
func PurchaseResponsibleOptions(s *db.Session) ([]string, error) {
	return distinctLineValues(s, "purchase_responsible_snapshot",
		"purchase_responsible_snapshot IS NOT NULL AND TRIM(purchase_responsible_snapshot) != ?", "")
}

var emptyPersonValues = []any{"", "\\", "/", "—", "-"}

// PurchaseRecordFilterOptions 对应 purchase_record_filter_options：（实际需求人, 采购负责人, 子项号, 分类）。
func PurchaseRecordFilterOptions(s *db.Session) (actualDemandPersons, purchaseResponsibles, subitemNos, categories []string, err error) {
	if actualDemandPersons, err = distinctLineValues(s, "actual_demand_person_snapshot", "TRIM(actual_demand_person_snapshot) NOT IN (?, ?, ?, ?, ?)", emptyPersonValues...); err != nil {
		return
	}
	if purchaseResponsibles, err = distinctLineValues(s, "purchase_responsible_snapshot", "TRIM(purchase_responsible_snapshot) != ?", ""); err != nil {
		return
	}
	if subitemNos, err = PurchaseSubitemOptions(s); err != nil {
		return
	}
	categories, err = distinctLineValues(s, "category_snapshot", "category_snapshot IS NOT NULL AND TRIM(category_snapshot) != ?", "")
	return
}

// QuantityText 对应 api 层 _quantity_text：format(value, "f").rstrip("0").rstrip(".") or "0"。
func QuantityText(v jtype.Decimal) string {
	var s string
	if exp := v.Exponent(); exp < 0 {
		s = v.StringFixed(-exp)
	} else {
		s = v.Decimal.String()
	}
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "" {
		return "0"
	}
	return s
}
