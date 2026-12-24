// Package repair 是检修作业：日常检修记录台账（报修 → 接单 → 完成 → 验收）。
//
// 规则要点：
//   - 报修登记需要 repair:create；报修人只能看 / 改 / 撤销 / 验收自己提交的单（repair:read / write），
//     repair:read_all / write_all 才覆盖全部工单与统计；创建与编辑是相互独立的权限位；
//   - 任务单号 = 报修时间 yyyymmddHHMMSS（上海时区），唯一，撞号时顺延一秒重试；
//   - 报修单位是组织架构节点 + 名称快照，报修 / 检修 / 验收人员都存姓名快照（用户删除后历史台账不变）；
//   - 状态机：待接单 →（接单）维修中 →（完成）待验收 →（报修人验收）已关闭；待接单可直接撤销；
//   - 报修字段仅报修人（待接单）或 write_all 可改；检修字段只有 write_all 可改；不做物理删除。
package repair

import (
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/organization"
)

const (
	tableReportImage     = "repair_report_image"
	tableCompletionImage = "repair_completion_image"
)

// Actor 是当前操作者：报修 / 接单 / 验收都按它判断归属。
//   - All：持有 repair:read_all / write_all，可看全部工单；
//   - CanCreate：持有 repair:create，可报修登记；
//   - CanEdit：持有 repair:write，可编辑 / 撤销 / 验收自己提交的单；
//   - CanHandle：持有 repair:write_all，可接单 / 完成 / 编辑 / 验收全部工单。
type Actor struct {
	ID        int64
	Name      string
	OrgID     int64
	OrgName   string
	All       bool
	CanCreate bool
	CanEdit   bool
	CanHandle bool
}

// 关键字搜索覆盖任务单号、子项、设备、故障描述、报修 / 检修人员与部门。
var keywordColumns = []string{
	"order_no", "sub_item_no", "sub_item_name", "equipment_no", "equipment_name",
	"fault_description", "reporter_name", "maintenance_leader_name", "report_department",
	"maintenance_department",
}

func trim(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	if t == "" {
		return nil
	}
	return &t
}

func trimValue(s string) string { return strings.TrimSpace(s) }

func orgOwner(org *model.Organization) *string {
	if org == nil || strings.TrimSpace(org.Name) == "" {
		return nil
	}
	name := org.Name
	return &name
}

func scoped(_ *db.Session, _ string) (*common.Where, error) {
	return &common.Where{}, nil
}

// shanghaiDayStart 业务日期（上海时区）的零点，换成 UTC 后与 reported_at 比较。
func shanghaiDayStart(d jtype.Date) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, common.Shanghai).UTC()
}

// monthStart 本自然月（上海时区）的起点，用于统计「本月」。
func monthStart() time.Time {
	now := time.Now().In(common.Shanghai)
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, common.Shanghai).UTC()
}

func utcPtr(t *time.Time) *jtype.UTCTime {
	if t == nil {
		return nil
	}
	v := common.UTC(*t)
	return &v
}

// ===== 读模型 =====

func read(m *model.RepairOrder, reportImages, completionImages []schema.FileObjectRead) schema.RepairRead {
	return schema.RepairRead{
		ID: m.ID, OrderNo: m.OrderNo, SubItemNo: m.SubItemNo, SubItemName: m.SubItemName,
		EquipmentNo: m.EquipmentNo, EquipmentName: m.EquipmentName,
		OrganizationID: m.OrganizationID, OrganizationName: m.OrganizationName,
		ReporterID: m.ReporterID, ReporterName: m.ReporterName, ReporterPhone: m.ReporterPhone,
		ReportDepartment: m.ReportDepartment, ReportedAt: common.UTC(m.ReportedAt),
		FaultDescription: m.FaultDescription, RiskControl: m.RiskControl,
		Status:                     domain.RepairStatus.FromDB(m.Status),
		MaintenanceDepartment:      m.MaintenanceDepartment,
		MaintenanceWorkshop:        m.MaintenanceWorkshop,
		MaintenanceLeaderName:      m.MaintenanceLeaderName,
		MaintenanceLeaderPhone:     m.MaintenanceLeaderPhone,
		AcceptedAt:                 utcPtr(m.AcceptedAt),
		MaintenanceParticipants:    m.MaintenanceParticipants,
		WorkshopSupport:            m.WorkshopSupport,
		FaultPhenomenon:            m.FaultPhenomenon,
		FaultCause:                 m.FaultCause,
		HandlingMethod:             m.HandlingMethod,
		MaintenanceResult:          m.MaintenanceResult,
		FaultCategory:              m.FaultCategory,
		PersonnelEvacuated:         m.PersonnelEvacuated,
		MaterialsChecked:           m.MaterialsChecked,
		TemporaryFacilitiesRemoved: m.TemporaryFacilitiesRemoved,
		SiteCleaned:                m.SiteCleaned,
		TrialRun:                   m.TrialRun,
		Delivered:                  m.Delivered,
		LeaderSignature:            m.LeaderSignature,
		FinishedAt:                 utcPtr(m.FinishedAt),
		AcceptanceResult:           m.AcceptanceResult,
		ServiceQuality:             m.ServiceQuality,
		AcceptorSignature:          m.AcceptorSignature,
		VerifiedAt:                 utcPtr(m.VerifiedAt),
		CancelReason:               m.CancelReason,
		CancelledAt:                utcPtr(m.CancelledAt),
		ReportImages:               nonNil(reportImages),
		CompletionImages:           nonNil(completionImages),
		CreatedAt:                  common.UTC(m.CreatedAt),
		UpdatedAt:                  common.UTC(m.UpdatedAt),
		Version:                    m.Version,
	}
}

func nonNil(items []schema.FileObjectRead) []schema.FileObjectRead {
	if items == nil {
		return []schema.FileObjectRead{}
	}
	return items
}

// reads 批量组装读模型（每侧图片一次 IN 查询，避免 N+1）。
func reads(s *db.Session, items []model.RepairOrder) ([]schema.RepairRead, error) {
	ids := make([]int64, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	reportImages, err := loadImages(s, tableReportImage, "repair_id", ids)
	if err != nil {
		return nil, err
	}
	completionImages, err := loadImages(s, tableCompletionImage, "repair_id", ids)
	if err != nil {
		return nil, err
	}
	out := make([]schema.RepairRead, len(items))
	for i := range items {
		out[i] = read(&items[i], reportImages[items[i].ID], completionImages[items[i].ID])
	}
	return out, nil
}

// Get 按 id 取任务单；不存在返回 (nil, nil)。
func Get(s *db.Session, id int64) (*model.RepairOrder, error) {
	var item model.RepairOrder
	ok, err := s.Find(&item, "SELECT "+model.ColsRepairOrder+" FROM repair_order WHERE id = ?", id)
	if err != nil || !ok {
		return nil, err
	}
	return &item, nil
}

func canView(item *model.RepairOrder, actor Actor) bool {
	if actor.All {
		return true
	}
	return item.ReporterID != nil && *item.ReporterID == actor.ID
}

func forbidden() error {
	return apperr.New("FORBIDDEN", "没有操作该报修单的权限").WithStatus(403)
}

// GetRead 读取单条任务单：报修人本人或 repair:read_all / write_all。
func GetRead(s *db.Session, id int64, actor Actor) (schema.RepairRead, error) {
	item, err := Get(s, id)
	if err != nil {
		return schema.RepairRead{}, err
	}
	if item == nil {
		return schema.RepairRead{}, apperr.NotFound("报修单")
	}
	if !canView(item, actor) {
		return schema.RepairRead{}, forbidden()
	}
	items := []model.RepairOrder{*item}
	out, err := reads(s, items)
	if err != nil {
		return schema.RepairRead{}, err
	}
	return out[0], nil
}

// ===== 列表 =====

// RepairFilter 任务单列表筛选条件（nil / 零值表示不限制）。
type RepairFilter struct {
	Status         *string
	OrganizationID *int64
	Keyword        *string
	ReporterID     *int64
	DateFrom       *jtype.Date
	DateTo         *jtype.Date
	// Mine 只看自己提交的单（报修页固定传 true；无 read_all 时强制生效）。
	Mine bool
	// Ascending 为 true 时按报修时间正序（接单队列：最早报修优先）。
	Ascending bool
}

func applyFilter(w *common.Where, f RepairFilter) {
	if f.Status != nil && *f.Status != "" {
		w.Add("status = ?", domain.RepairStatus.ToDB(*f.Status))
	}
	if f.OrganizationID != nil && *f.OrganizationID > 0 {
		w.Add("organization_id = ?", *f.OrganizationID)
	}
	if f.ReporterID != nil && *f.ReporterID > 0 {
		w.Add("reporter_id = ?", *f.ReporterID)
	}
	w.ContainsAny(keywordColumns, f.Keyword)
	if f.DateFrom != nil {
		w.Add("reported_at >= ?", shanghaiDayStart(*f.DateFrom))
	}
	if f.DateTo != nil {
		w.Add("reported_at < ?", shanghaiDayStart(*f.DateTo).AddDate(0, 0, 1))
	}
}

// ListRepairs 任务单列表：只看自己（mine）或无 read_all 权限时，强制只返回本人提交的单。
func ListRepairs(s *db.Session, f RepairFilter, actor Actor, page, pageSize int64) ([]schema.RepairRead, int64, error) {
	if f.Mine || !actor.All {
		f.ReporterID = &actor.ID
	}
	f.Keyword = trim(f.Keyword)
	w, err := scoped(s, "")
	if err != nil {
		return nil, 0, err
	}
	applyFilter(w, f)
	var total int64
	if err := s.Get(&total, "SELECT COUNT(id) FROM repair_order"+w.SQL(), w.Args...); err != nil {
		return nil, 0, err
	}
	order := " ORDER BY reported_at DESC, id DESC"
	if f.Ascending {
		order = " ORDER BY reported_at ASC, id ASC"
	}
	var items []model.RepairOrder
	args := append(append([]any{}, w.Args...), pageSize, common.Offset(page, pageSize))
	if err := s.Select(&items, "SELECT "+model.ColsRepairOrder+" FROM repair_order"+w.SQL()+order+" LIMIT ? OFFSET ?", args...); err != nil {
		return nil, 0, err
	}
	out, err := reads(s, items)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// ===== 统计 =====

// RepairStats 统计页概览：状态计数与本月报修 / 本月关闭（按上海时区自然月）。
func RepairStats(s *db.Session) (schema.RepairStatsRead, error) {
	start := monthStart()
	var row struct {
		Pending           int64 `db:"pending"`
		Processing        int64 `db:"processing"`
		PendingAcceptance int64 `db:"pending_acceptance"`
		MonthClosed       int64 `db:"month_closed"`
		MonthReported     int64 `db:"month_reported"`
	}
	query := "SELECT " +
		"COUNT(CASE WHEN status = ? THEN 1 END) AS pending, " +
		"COUNT(CASE WHEN status = ? THEN 1 END) AS processing, " +
		"COUNT(CASE WHEN status = ? THEN 1 END) AS pending_acceptance, " +
		"COUNT(CASE WHEN status = ? AND verified_at >= ? THEN 1 END) AS month_closed, " +
		"COUNT(CASE WHEN reported_at >= ? THEN 1 END) AS month_reported " +
		"FROM repair_order"
	if err := s.Get(&row, query,
		domain.RepairStatus.ToDB(domain.RepairStatusPending),
		domain.RepairStatus.ToDB(domain.RepairStatusProcessing),
		domain.RepairStatus.ToDB(domain.RepairStatusPendingAcceptance),
		domain.RepairStatus.ToDB(domain.RepairStatusClosed), start,
		start,
	); err != nil {
		return schema.RepairStatsRead{}, err
	}
	return schema.RepairStatsRead(row), nil
}

// ===== 写 =====

// resolveOrganization 报修单位：显式传入优先，否则用操作者所属组织，最后兜底默认组织。
func resolveOrganization(s *db.Session, organizationID *int64, actor Actor) (*model.Organization, error) {
	if organizationID != nil {
		return organization.Resolve(s, *organizationID)
	}
	if actor.OrgID > 0 {
		if org, err := organization.Get(s, actor.OrgID); err != nil {
			return nil, err
		} else if org != nil {
			return org, nil
		}
	}
	return organization.Default(s)
}

// nextOrderNo 生成任务单号：报修时间（上海时区）yyyymmddHHMMSS；撞号时顺延一秒。
// excludeID 非 0 时忽略该单据自身（编辑报修时间重算单号时使用）。
func nextOrderNo(s *db.Session, base time.Time, excludeID int64) (string, error) {
	for i := 0; i < 10; i++ {
		no := base.Add(time.Duration(i) * time.Second).In(common.Shanghai).Format("20060102150405")
		query := "SELECT COUNT(id) FROM repair_order WHERE order_no = ?"
		args := []any{no}
		if excludeID > 0 {
			query += " AND id != ?"
			args = append(args, excludeID)
		}
		var n int64
		if err := s.Get(&n, query, args...); err != nil {
			return "", err
		}
		if n == 0 {
			return no, nil
		}
	}
	return "", apperr.New("DATA_CONFLICT", "任务单号生成冲突，请稍后重试").WithStatus(409)
}

// createOnce 插入任务单；撞号（并发）时返回 duplicate=true 由上层重试。
func createOnce(s *db.Session, item *model.RepairOrder, reportFiles []model.FileObject) (bool, error) {
	id, err := s.Insert("INSERT INTO repair_order (order_no, sub_item_no, sub_item_name, equipment_no, equipment_name, organization_id, organization_name, reporter_id, reporter_name, reporter_phone, report_department, reported_at, fault_description, risk_control, status, personnel_evacuated, materials_checked, temporary_facilities_removed, site_cleaned, trial_run, delivered, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		item.OrderNo, item.SubItemNo, item.SubItemName, item.EquipmentNo, item.EquipmentName,
		item.OrganizationID, item.OrganizationName, item.ReporterID, item.ReporterName, item.ReporterPhone,
		item.ReportDepartment, item.ReportedAt, item.FaultDescription, item.RiskControl, item.Status,
		item.PersonnelEvacuated, item.MaterialsChecked, item.TemporaryFacilitiesRemoved, item.SiteCleaned,
		item.TrialRun, item.Delivered, item.CreatedAt, item.UpdatedAt, item.Version)
	if err != nil {
		if db.IsDuplicate(err) {
			return true, nil
		}
		return false, err
	}
	item.ID = id
	if err := insertImages(s, tableReportImage, "repair_id", id, reportFiles); err != nil {
		return false, err
	}
	return false, nil
}

// Create 报修登记：报修人取当前登录用户，状态从「待接单」开始。
func Create(s *db.Session, data schema.RepairCreate, actor Actor) (schema.RepairRead, error) {
	if !actor.CanCreate {
		return schema.RepairRead{}, forbidden()
	}
	org, err := resolveOrganization(s, data.OrganizationID, actor)
	if err != nil {
		return schema.RepairRead{}, err
	}
	files, err := files(s, data.ReportImageIDs)
	if err != nil {
		return schema.RepairRead{}, err
	}
	reportedAt := common.UTCNow()
	if data.ReportedAt != nil {
		reportedAt = data.ReportedAt.Time.UTC().Truncate(time.Microsecond)
	}
	reportDepartment := trim(data.ReportDepartment)
	if reportDepartment == nil {
		reportDepartment = orgOwner(org)
	}
	now := common.UTCNow()
	item := &model.RepairOrder{
		SubItemNo: trim(data.SubItemNo), SubItemName: trim(data.SubItemName),
		EquipmentNo: trim(data.EquipmentNo), EquipmentName: trimValue(data.EquipmentName),
		OrganizationID: org.ID, OrganizationName: org.Name,
		ReporterID: &actor.ID, ReporterName: actor.Name,
		ReporterPhone: trim(data.ReporterPhone), ReportDepartment: reportDepartment,
		ReportedAt: reportedAt, FaultDescription: trimValue(data.FaultDescription),
		RiskControl: trim(data.RiskControl),
		Status:      domain.RepairStatus.ToDB(domain.RepairStatusPending),
		CreatedAt:   now, UpdatedAt: now, Version: 1,
	}
	for attempt := 0; ; attempt++ {
		no, err := nextOrderNo(s, reportedAt.Add(time.Duration(attempt)*time.Second), 0)
		if err != nil {
			return schema.RepairRead{}, err
		}
		item.OrderNo = no
		// 撞唯一键会让 PostgreSQL 事务进入 aborted 状态，必须用保存点回滚后再顺延重试。
		if _, err := s.Exec("SAVEPOINT repair_order_no"); err != nil {
			return schema.RepairRead{}, err
		}
		duplicate, err := createOnce(s, item, files)
		if err != nil {
			return schema.RepairRead{}, err
		}
		if duplicate {
			if _, err := s.Exec("ROLLBACK TO SAVEPOINT repair_order_no"); err != nil {
				return schema.RepairRead{}, err
			}
			if _, err := s.Exec("RELEASE SAVEPOINT repair_order_no"); err != nil {
				return schema.RepairRead{}, err
			}
			if attempt >= 9 {
				return schema.RepairRead{}, apperr.New("DATA_CONFLICT", "任务单号生成冲突，请稍后重试").WithStatus(409)
			}
			continue
		}
		if _, err := s.Exec("RELEASE SAVEPOINT repair_order_no"); err != nil {
			return schema.RepairRead{}, err
		}
		break
	}
	return GetRead(s, item.ID, actor)
}

func hasMaintenanceFields(data schema.RepairUpdate) bool {
	return data.MaintenanceDepartment != nil || data.MaintenanceWorkshop != nil ||
		data.MaintenanceLeaderPhone != nil || data.MaintenanceParticipants != nil ||
		data.WorkshopSupport != nil || data.FaultPhenomenon != nil || data.FaultCause != nil ||
		data.HandlingMethod != nil || data.MaintenanceResult != nil || data.FaultCategory != nil ||
		data.PersonnelEvacuated != nil || data.MaterialsChecked != nil ||
		data.TemporaryFacilitiesRemoved != nil || data.SiteCleaned != nil ||
		data.TrialRun != nil || data.Delivered != nil || data.LeaderSignature != nil ||
		data.CompletionImageIDs != nil
}

func activeStatus(status string) bool {
	return status != domain.RepairStatus.ToDB(domain.RepairStatusClosed) &&
		status != domain.RepairStatus.ToDB(domain.RepairStatusCancelled)
}

// Update 编辑任务单：报修人只能改「待接单」的报修字段，检修字段只有 write_all 可改。
func Update(s *db.Session, id int64, data schema.RepairUpdate, actor Actor) (schema.RepairRead, error) {
	item, err := Get(s, id)
	if err != nil {
		return schema.RepairRead{}, err
	}
	if item == nil {
		return schema.RepairRead{}, apperr.NotFound("报修单")
	}
	if err := apperr.ValidateVersion(&data.Version, item.Version); err != nil {
		return schema.RepairRead{}, err
	}
	isOwner := item.ReporterID != nil && *item.ReporterID == actor.ID
	// repair:write_all 可编辑任意单据；否则必须是本人 + repair:write。
	if !actor.CanHandle && !(isOwner && actor.CanEdit) {
		return schema.RepairRead{}, forbidden()
	}
	if !activeStatus(item.Status) {
		return schema.RepairRead{}, apperr.InvalidTransition(domain.RepairStatus.FromDB(item.Status), "edit")
	}
	if !actor.CanHandle {
		// 报修人只能在待接单时改报修字段。
		if item.Status != domain.RepairStatus.ToDB(domain.RepairStatusPending) {
			return schema.RepairRead{}, apperr.InvalidTransition(domain.RepairStatus.FromDB(item.Status), "edit")
		}
		if hasMaintenanceFields(data) {
			return schema.RepairRead{}, forbidden()
		}
	}
	// 报修字段
	orderNoChanged := false
	if data.SubItemNo != nil {
		item.SubItemNo = trim(data.SubItemNo)
	}
	if data.SubItemName != nil {
		item.SubItemName = trim(data.SubItemName)
	}
	if data.EquipmentNo != nil {
		item.EquipmentNo = trim(data.EquipmentNo)
	}
	if data.EquipmentName != nil {
		item.EquipmentName = trimValue(*data.EquipmentName)
	}
	if data.OrganizationID != nil {
		org, err := organization.Resolve(s, *data.OrganizationID)
		if err != nil {
			return schema.RepairRead{}, err
		}
		item.OrganizationID = org.ID
		item.OrganizationName = org.Name
	}
	if data.ReporterPhone != nil {
		item.ReporterPhone = trim(data.ReporterPhone)
	}
	if data.ReportDepartment != nil {
		item.ReportDepartment = trim(data.ReportDepartment)
	}
	if data.ReportedAt != nil {
		newReported := data.ReportedAt.Time.UTC().Truncate(time.Microsecond)
		if !newReported.Equal(item.ReportedAt) {
			item.ReportedAt = newReported
			orderNoChanged = true
		}
	}
	if data.FaultDescription != nil {
		item.FaultDescription = trimValue(*data.FaultDescription)
	}
	if data.RiskControl != nil {
		item.RiskControl = trim(data.RiskControl)
	}
	// 检修字段（仅 write_all 能走到这里）
	if data.MaintenanceDepartment != nil {
		item.MaintenanceDepartment = trim(data.MaintenanceDepartment)
	}
	if data.MaintenanceWorkshop != nil {
		item.MaintenanceWorkshop = trim(data.MaintenanceWorkshop)
	}
	if data.MaintenanceLeaderPhone != nil {
		item.MaintenanceLeaderPhone = trim(data.MaintenanceLeaderPhone)
	}
	if data.MaintenanceParticipants != nil {
		item.MaintenanceParticipants = trim(data.MaintenanceParticipants)
	}
	if data.WorkshopSupport != nil {
		item.WorkshopSupport = trim(data.WorkshopSupport)
	}
	if data.FaultPhenomenon != nil {
		item.FaultPhenomenon = trim(data.FaultPhenomenon)
	}
	if data.FaultCause != nil {
		item.FaultCause = trim(data.FaultCause)
	}
	if data.HandlingMethod != nil {
		item.HandlingMethod = trim(data.HandlingMethod)
	}
	if data.MaintenanceResult != nil {
		item.MaintenanceResult = trim(data.MaintenanceResult)
	}
	if data.FaultCategory != nil {
		item.FaultCategory = trim(data.FaultCategory)
	}
	if data.PersonnelEvacuated != nil {
		item.PersonnelEvacuated = *data.PersonnelEvacuated
	}
	if data.MaterialsChecked != nil {
		item.MaterialsChecked = *data.MaterialsChecked
	}
	if data.TemporaryFacilitiesRemoved != nil {
		item.TemporaryFacilitiesRemoved = *data.TemporaryFacilitiesRemoved
	}
	if data.SiteCleaned != nil {
		item.SiteCleaned = *data.SiteCleaned
	}
	if data.TrialRun != nil {
		item.TrialRun = *data.TrialRun
	}
	if data.Delivered != nil {
		item.Delivered = *data.Delivered
	}
	if data.LeaderSignature != nil {
		item.LeaderSignature = trim(data.LeaderSignature)
	}
	// 图片：报修图片两侧都可改（报修人待接单 / write_all），完工图片只有 write_all 可改。
	if data.ReportImageIDs != nil {
		fs, err := files(s, *data.ReportImageIDs)
		if err != nil {
			return schema.RepairRead{}, err
		}
		if err := replaceImages(s, tableReportImage, "repair_id", item.ID, fs); err != nil {
			return schema.RepairRead{}, err
		}
	}
	if data.CompletionImageIDs != nil {
		fs, err := files(s, *data.CompletionImageIDs)
		if err != nil {
			return schema.RepairRead{}, err
		}
		if err := replaceImages(s, tableCompletionImage, "repair_id", item.ID, fs); err != nil {
			return schema.RepairRead{}, err
		}
	}
	item.Version++
	item.UpdatedAt = common.UTCNow()
	if orderNoChanged {
		if err := updateOrderWithNewNo(s, item, item.ReportedAt); err != nil {
			return schema.RepairRead{}, err
		}
	} else if err := updateOrder(s, item); err != nil {
		return schema.RepairRead{}, err
	}
	return GetRead(s, item.ID, actor)
}

// updateOrderWithNewNo 在报修时间变更后重算任务单号并写回；并发撞号时用保存点回滚重试。
func updateOrderWithNewNo(s *db.Session, item *model.RepairOrder, base time.Time) error {
	for attempt := 0; ; attempt++ {
		no, err := nextOrderNo(s, base, item.ID)
		if err != nil {
			return err
		}
		item.OrderNo = no
		if _, err := s.Exec("SAVEPOINT repair_order_no_update"); err != nil {
			return err
		}
		err = updateOrder(s, item)
		if err == nil {
			_, relErr := s.Exec("RELEASE SAVEPOINT repair_order_no_update")
			return relErr
		}
		if db.IsDuplicate(err) {
			if _, rbErr := s.Exec("ROLLBACK TO SAVEPOINT repair_order_no_update"); rbErr != nil {
				return rbErr
			}
			if _, relErr := s.Exec("RELEASE SAVEPOINT repair_order_no_update"); relErr != nil {
				return relErr
			}
			if attempt >= 9 {
				return apperr.New("DATA_CONFLICT", "任务单号生成冲突，请稍后重试").WithStatus(409)
			}
			continue
		}
		return err
	}
}

func updateOrder(s *db.Session, item *model.RepairOrder) error {
	prevVersion := item.Version - 1
	res, err := s.Exec("UPDATE repair_order SET order_no = ?, sub_item_no = ?, sub_item_name = ?, equipment_no = ?, equipment_name = ?, organization_id = ?, organization_name = ?, reporter_phone = ?, report_department = ?, reported_at = ?, fault_description = ?, risk_control = ?, status = ?, maintenance_department = ?, maintenance_workshop = ?, maintenance_leader_name = ?, maintenance_leader_phone = ?, accepted_at = ?, maintenance_participants = ?, workshop_support = ?, fault_phenomenon = ?, fault_cause = ?, handling_method = ?, maintenance_result = ?, fault_category = ?, personnel_evacuated = ?, materials_checked = ?, temporary_facilities_removed = ?, site_cleaned = ?, trial_run = ?, delivered = ?, leader_signature = ?, finished_at = ?, acceptance_result = ?, service_quality = ?, acceptor_signature = ?, verified_at = ?, cancel_reason = ?, cancelled_at = ?, version = ?, updated_at = ? WHERE id = ? AND version = ?",
		item.OrderNo, item.SubItemNo, item.SubItemName, item.EquipmentNo, item.EquipmentName,
		item.OrganizationID, item.OrganizationName, item.ReporterPhone, item.ReportDepartment,
		item.ReportedAt, item.FaultDescription, item.RiskControl, item.Status,
		item.MaintenanceDepartment, item.MaintenanceWorkshop, item.MaintenanceLeaderName,
		item.MaintenanceLeaderPhone, item.AcceptedAt,
		item.MaintenanceParticipants, item.WorkshopSupport, item.FaultPhenomenon, item.FaultCause,
		item.HandlingMethod, item.MaintenanceResult, item.FaultCategory,
		item.PersonnelEvacuated, item.MaterialsChecked, item.TemporaryFacilitiesRemoved,
		item.SiteCleaned, item.TrialRun, item.Delivered, item.LeaderSignature, item.FinishedAt,
		item.AcceptanceResult, item.ServiceQuality, item.AcceptorSignature,
		item.VerifiedAt, item.CancelReason, item.CancelledAt, item.Version, item.UpdatedAt, item.ID, prevVersion)
	if err != nil {
		return err
	}
	return common.RequireVersionWrite(s, res, prevVersion, "SELECT version FROM repair_order WHERE id = ?", item.ID)
}

// Accept 接单：待接单 → 维修中，检修负责人 = 当前用户，接修时间 = 当前时间。
func Accept(s *db.Session, id int64, data schema.RepairAcceptRequest, actor Actor) (schema.RepairRead, error) {
	if !actor.CanHandle {
		return schema.RepairRead{}, forbidden()
	}
	item, err := Get(s, id)
	if err != nil {
		return schema.RepairRead{}, err
	}
	if item == nil {
		return schema.RepairRead{}, apperr.NotFound("报修单")
	}
	if err := apperr.ValidateVersion(&data.Version, item.Version); err != nil {
		return schema.RepairRead{}, err
	}
	if item.Status != domain.RepairStatus.ToDB(domain.RepairStatusPending) {
		return schema.RepairRead{}, apperr.InvalidTransition(domain.RepairStatus.FromDB(item.Status), "accept")
	}
	now := common.UTCNow()
	item.Status = domain.RepairStatus.ToDB(domain.RepairStatusProcessing)
	name := actor.Name
	item.MaintenanceLeaderName = &name
	item.AcceptedAt = &now
	if data.MaintenanceDepartment != nil {
		item.MaintenanceDepartment = trim(data.MaintenanceDepartment)
	}
	if item.MaintenanceDepartment == nil && actor.OrgName != "" {
		dept := actor.OrgName
		item.MaintenanceDepartment = &dept
	}
	if data.MaintenanceWorkshop != nil {
		item.MaintenanceWorkshop = trim(data.MaintenanceWorkshop)
	}
	if data.MaintenanceLeaderPhone != nil {
		item.MaintenanceLeaderPhone = trim(data.MaintenanceLeaderPhone)
	}
	item.Version++
	item.UpdatedAt = now
	if err := updateOrder(s, item); err != nil {
		return schema.RepairRead{}, err
	}
	return GetRead(s, item.ID, actor)
}

// Complete 完成检修：维修中 → 待验收，处理办法必填，完成时间默认当前。
func Complete(s *db.Session, id int64, data schema.RepairCompleteRequest, actor Actor) (schema.RepairRead, error) {
	if !actor.CanHandle {
		return schema.RepairRead{}, forbidden()
	}
	item, err := Get(s, id)
	if err != nil {
		return schema.RepairRead{}, err
	}
	if item == nil {
		return schema.RepairRead{}, apperr.NotFound("报修单")
	}
	if err := apperr.ValidateVersion(&data.Version, item.Version); err != nil {
		return schema.RepairRead{}, err
	}
	if item.Status != domain.RepairStatus.ToDB(domain.RepairStatusProcessing) {
		return schema.RepairRead{}, apperr.InvalidTransition(domain.RepairStatus.FromDB(item.Status), "complete")
	}
	finishedAt := common.UTCNow()
	if data.FinishedAt != nil {
		finishedAt = data.FinishedAt.Time.UTC().Truncate(time.Microsecond)
	}
	var completionFiles []model.FileObject
	var replaceCompletionImages bool
	if data.CompletionImageIDs != nil {
		replaceCompletionImages = true
		fs, err := files(s, *data.CompletionImageIDs)
		if err != nil {
			return schema.RepairRead{}, err
		}
		completionFiles = fs
	}
	if data.MaintenanceDepartment != nil {
		item.MaintenanceDepartment = trim(data.MaintenanceDepartment)
	}
	if data.MaintenanceWorkshop != nil {
		item.MaintenanceWorkshop = trim(data.MaintenanceWorkshop)
	}
	if data.MaintenanceLeaderPhone != nil {
		item.MaintenanceLeaderPhone = trim(data.MaintenanceLeaderPhone)
	}
	if data.MaintenanceParticipants != nil {
		item.MaintenanceParticipants = trim(data.MaintenanceParticipants)
	}
	if data.WorkshopSupport != nil {
		item.WorkshopSupport = trim(data.WorkshopSupport)
	}
	if data.FaultPhenomenon != nil {
		item.FaultPhenomenon = trim(data.FaultPhenomenon)
	}
	if data.FaultCause != nil {
		item.FaultCause = trim(data.FaultCause)
	}
	if data.MaintenanceResult != nil {
		item.MaintenanceResult = trim(data.MaintenanceResult)
	}
	if data.FaultCategory != nil {
		item.FaultCategory = trim(data.FaultCategory)
	}
	method := trimValue(data.HandlingMethod)
	item.HandlingMethod = &method
	if data.PersonnelEvacuated != nil {
		item.PersonnelEvacuated = *data.PersonnelEvacuated
	}
	if data.MaterialsChecked != nil {
		item.MaterialsChecked = *data.MaterialsChecked
	}
	if data.TemporaryFacilitiesRemoved != nil {
		item.TemporaryFacilitiesRemoved = *data.TemporaryFacilitiesRemoved
	}
	if data.SiteCleaned != nil {
		item.SiteCleaned = *data.SiteCleaned
	}
	if data.TrialRun != nil {
		item.TrialRun = *data.TrialRun
	}
	if data.Delivered != nil {
		item.Delivered = *data.Delivered
	}
	if data.LeaderSignature != nil {
		item.LeaderSignature = trim(data.LeaderSignature)
	}
	item.FinishedAt = &finishedAt
	item.Status = domain.RepairStatus.ToDB(domain.RepairStatusPendingAcceptance)
	if item.LeaderSignature == nil {
		if sig := trim(item.MaintenanceLeaderName); sig != nil {
			item.LeaderSignature = sig
		}
	}
	item.Version++
	item.UpdatedAt = common.UTCNow()
	if replaceCompletionImages {
		if err := replaceImages(s, tableCompletionImage, "repair_id", item.ID, completionFiles); err != nil {
			return schema.RepairRead{}, err
		}
	}
	if err := updateOrder(s, item); err != nil {
		return schema.RepairRead{}, err
	}
	return GetRead(s, item.ID, actor)
}

// Verify 报修人验收：待验收 → 已关闭，验收结果必填，验收时间默认当前。
func Verify(s *db.Session, id int64, data schema.RepairVerifyRequest, actor Actor) (schema.RepairRead, error) {
	item, err := Get(s, id)
	if err != nil {
		return schema.RepairRead{}, err
	}
	if item == nil {
		return schema.RepairRead{}, apperr.NotFound("报修单")
	}
	isOwner := item.ReporterID != nil && *item.ReporterID == actor.ID
	if !actor.CanHandle && !(isOwner && actor.CanEdit) {
		return schema.RepairRead{}, forbidden()
	}
	if err := apperr.ValidateVersion(&data.Version, item.Version); err != nil {
		return schema.RepairRead{}, err
	}
	if item.Status != domain.RepairStatus.ToDB(domain.RepairStatusPendingAcceptance) {
		return schema.RepairRead{}, apperr.InvalidTransition(domain.RepairStatus.FromDB(item.Status), "verify")
	}
	verifiedAt := common.UTCNow()
	if data.VerifiedAt != nil {
		verifiedAt = data.VerifiedAt.Time.UTC().Truncate(time.Microsecond)
	}
	result := trimValue(data.AcceptanceResult)
	item.AcceptanceResult = &result
	item.ServiceQuality = trim(data.ServiceQuality)
	signature := trim(data.AcceptorSignature)
	if signature == nil {
		name := actor.Name
		signature = &name
	}
	item.AcceptorSignature = signature
	item.VerifiedAt = &verifiedAt
	item.Status = domain.RepairStatus.ToDB(domain.RepairStatusClosed)
	item.Version++
	item.UpdatedAt = common.UTCNow()
	if err := updateOrder(s, item); err != nil {
		return schema.RepairRead{}, err
	}
	return GetRead(s, item.ID, actor)
}

// Cancel 撤销报修：仅待接单可撤销，报修人本人或 write_all。
func Cancel(s *db.Session, id int64, data schema.RepairCancelRequest, actor Actor) (schema.RepairRead, error) {
	item, err := Get(s, id)
	if err != nil {
		return schema.RepairRead{}, err
	}
	if item == nil {
		return schema.RepairRead{}, apperr.NotFound("报修单")
	}
	isOwner := item.ReporterID != nil && *item.ReporterID == actor.ID
	if !actor.CanHandle && !(isOwner && actor.CanEdit) {
		return schema.RepairRead{}, forbidden()
	}
	if err := apperr.ValidateVersion(&data.Version, item.Version); err != nil {
		return schema.RepairRead{}, err
	}
	if item.Status != domain.RepairStatus.ToDB(domain.RepairStatusPending) {
		return schema.RepairRead{}, apperr.InvalidTransition(domain.RepairStatus.FromDB(item.Status), "cancel")
	}
	now := common.UTCNow()
	reason := trimValue(data.CancelReason)
	item.CancelReason = &reason
	item.CancelledAt = &now
	item.Status = domain.RepairStatus.ToDB(domain.RepairStatusCancelled)
	item.Version++
	item.UpdatedAt = now
	if err := updateOrder(s, item); err != nil {
		return schema.RepairRead{}, err
	}
	return GetRead(s, item.ID, actor)
}
