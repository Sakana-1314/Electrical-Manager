package schema

import "github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"

// ===== 检修作业（日常检修记录台账） =====

// RepairStatusQuery 是 status 查询参数的校验标签（与 domain.RepairStatus 的取值一致）。
const RepairStatusQuery = "oneof=待接单|维修中|待验收|已关闭|已取消"

// RepairRead 检修任务单：字段与车间《日常检修记录台账》模板逐列对应；
// status 是中文状态值（DB 存枚举名），报修 / 完工图片单独返回。
type RepairRead struct {
	ID                         int64            `json:"id"`
	OrderNo                    string           `json:"order_no"`
	SubItemNo                  *string          `json:"sub_item_no"`
	SubItemName                *string          `json:"sub_item_name"`
	EquipmentNo                *string          `json:"equipment_no"`
	EquipmentName              string           `json:"equipment_name"`
	OrganizationID             int64            `json:"organization_id"`
	OrganizationName           string           `json:"organization_name"`
	ReporterID                 *int64           `json:"reporter_id"`
	ReporterName               string           `json:"reporter_name"`
	ReporterPhone              *string          `json:"reporter_phone"`
	ReportDepartment           *string          `json:"report_department"`
	ReportedAt                 jtype.UTCTime    `json:"reported_at"`
	FaultDescription           string           `json:"fault_description"`
	RiskControl                *string          `json:"risk_control"`
	Status                     string           `json:"status"`
	MaintenanceDepartment      *string          `json:"maintenance_department"`
	MaintenanceWorkshop        *string          `json:"maintenance_workshop"`
	MaintenanceLeaderID        *int64           `json:"maintenance_leader_id"`
	MaintenanceLeaderName      *string          `json:"maintenance_leader_name"`
	MaintenanceLeaderPhone     *string          `json:"maintenance_leader_phone"`
	AcceptedAt                 *jtype.UTCTime   `json:"accepted_at"`
	MaintenanceParticipants    *string          `json:"maintenance_participants"`
	WorkshopSupport            *string          `json:"workshop_support"`
	FaultPhenomenon            *string          `json:"fault_phenomenon"`
	FaultCause                 *string          `json:"fault_cause"`
	HandlingMethod             *string          `json:"handling_method"`
	MaintenanceResult          *string          `json:"maintenance_result"`
	FaultCategory              *string          `json:"fault_category"`
	PersonnelEvacuated         bool             `json:"personnel_evacuated"`
	MaterialsChecked           bool             `json:"materials_checked"`
	TemporaryFacilitiesRemoved bool             `json:"temporary_facilities_removed"`
	SiteCleaned                bool             `json:"site_cleaned"`
	TrialRun                   bool             `json:"trial_run"`
	Delivered                  bool             `json:"delivered"`
	LeaderSignature            *string          `json:"leader_signature"`
	FinishedAt                 *jtype.UTCTime   `json:"finished_at"`
	AcceptanceResult           *string          `json:"acceptance_result"`
	ServiceQuality             *string          `json:"service_quality"`
	AcceptorID                 *int64           `json:"acceptor_id"`
	AcceptorSignature          *string          `json:"acceptor_signature"`
	VerifiedAt                 *jtype.UTCTime   `json:"verified_at"`
	CancelReason               *string          `json:"cancel_reason"`
	CancelledAt                *jtype.UTCTime   `json:"cancelled_at"`
	ReportImages               []FileObjectRead `json:"report_images"`
	CompletionImages           []FileObjectRead `json:"completion_images"`
	CreatedAt                  jtype.UTCTime    `json:"created_at"`
	UpdatedAt                  jtype.UTCTime    `json:"updated_at"`
	Version                    int64            `json:"version"`
}

// RepairCreate 报修登记：报修人取当前登录用户，报修时间默认当前，报修组织默认用户所属组织。
type RepairCreate struct {
	SubItemNo        *string        `json:"sub_item_no" v:"max=64"`
	SubItemName      *string        `json:"sub_item_name" v:"max=128"`
	EquipmentNo      *string        `json:"equipment_no" v:"max=64"`
	EquipmentName    string         `json:"equipment_name" v:"required,min=1,max=128"`
	OrganizationID   *int64         `json:"organization_id"`
	ReporterPhone    *string        `json:"reporter_phone" v:"max=32"`
	ReportDepartment *string        `json:"report_department" v:"max=128"`
	ReportedAt       *jtype.UTCTime `json:"reported_at"`
	FaultDescription string         `json:"fault_description" v:"required,min=1"`
	RiskControl      *string        `json:"risk_control" v:"max=2000"`
	ReportImageIDs   []string       `json:"report_image_ids" v:"max=9,unique=image_ids,itempattern=uuid7"`
}

// NewRepairCreate 解码前预填默认值（图片为空列表）。
func NewRepairCreate() RepairCreate { return RepairCreate{ReportImageIDs: []string{}} }

// RepairUpdate 编辑任务单：报修人只能在待接单时改报修字段；
// 有 repair:write_all 的检修人员可改检修字段与确认项（报修字段同样可改）。
type RepairUpdate struct {
	// 报修字段
	SubItemNo        *string        `json:"sub_item_no" v:"max=64"`
	SubItemName      *string        `json:"sub_item_name" v:"max=128"`
	EquipmentNo      *string        `json:"equipment_no" v:"max=64"`
	EquipmentName    *string        `json:"equipment_name" v:"min=1,max=128"`
	OrganizationID   *int64         `json:"organization_id"`
	ReporterPhone    *string        `json:"reporter_phone" v:"max=32"`
	ReportDepartment *string        `json:"report_department" v:"max=128"`
	ReportedAt       *jtype.UTCTime `json:"reported_at"`
	FaultDescription *string        `json:"fault_description" v:"min=1"`
	RiskControl      *string        `json:"risk_control" v:"max=2000"`
	ReportImageIDs   *[]string      `json:"report_image_ids" v:"max=9,unique=image_ids,itempattern=uuid7"`
	// 检修字段（repair:write_all）
	MaintenanceDepartment      *string   `json:"maintenance_department" v:"max=128"`
	MaintenanceWorkshop        *string   `json:"maintenance_workshop" v:"max=128"`
	MaintenanceLeaderPhone     *string   `json:"maintenance_leader_phone" v:"max=32"`
	MaintenanceParticipants    *string   `json:"maintenance_participants" v:"max=500"`
	WorkshopSupport            *string   `json:"workshop_support" v:"max=500"`
	FaultPhenomenon            *string   `json:"fault_phenomenon" v:"max=2000"`
	FaultCause                 *string   `json:"fault_cause" v:"max=2000"`
	HandlingMethod             *string   `json:"handling_method" v:"max=2000"`
	MaintenanceResult          *string   `json:"maintenance_result" v:"max=500"`
	FaultCategory              *string   `json:"fault_category" v:"max=64"`
	PersonnelEvacuated         *bool     `json:"personnel_evacuated"`
	MaterialsChecked           *bool     `json:"materials_checked"`
	TemporaryFacilitiesRemoved *bool     `json:"temporary_facilities_removed"`
	SiteCleaned                *bool     `json:"site_cleaned"`
	TrialRun                   *bool     `json:"trial_run"`
	Delivered                  *bool     `json:"delivered"`
	LeaderSignature            *string   `json:"leader_signature" v:"max=128"`
	CompletionImageIDs         *[]string `json:"completion_image_ids" v:"max=9,unique=image_ids,itempattern=uuid7"`
	Version                    int64     `json:"version" v:"required"`
}

// RepairAcceptRequest 接单：检修负责人 = 当前用户，接修时间 = 当前时间；可顺手填检修部门 / 电话。
type RepairAcceptRequest struct {
	MaintenanceDepartment  *string `json:"maintenance_department" v:"max=128"`
	MaintenanceWorkshop    *string `json:"maintenance_workshop" v:"max=128"`
	MaintenanceLeaderPhone *string `json:"maintenance_leader_phone" v:"max=32"`
	Version                int64   `json:"version" v:"required"`
}

// RepairCompleteRequest 完成检修：处理办法必填，完成时间默认当前。
type RepairCompleteRequest struct {
	MaintenanceDepartment      *string        `json:"maintenance_department" v:"max=128"`
	MaintenanceWorkshop        *string        `json:"maintenance_workshop" v:"max=128"`
	MaintenanceLeaderPhone     *string        `json:"maintenance_leader_phone" v:"max=32"`
	MaintenanceParticipants    *string        `json:"maintenance_participants" v:"max=500"`
	WorkshopSupport            *string        `json:"workshop_support" v:"max=500"`
	FaultPhenomenon            *string        `json:"fault_phenomenon" v:"max=2000"`
	FaultCause                 *string        `json:"fault_cause" v:"max=2000"`
	HandlingMethod             string         `json:"handling_method" v:"required,min=1,max=2000"`
	MaintenanceResult          *string        `json:"maintenance_result" v:"max=500"`
	FaultCategory              *string        `json:"fault_category" v:"max=64"`
	PersonnelEvacuated         bool           `json:"personnel_evacuated"`
	MaterialsChecked           bool           `json:"materials_checked"`
	TemporaryFacilitiesRemoved bool           `json:"temporary_facilities_removed"`
	SiteCleaned                bool           `json:"site_cleaned"`
	TrialRun                   bool           `json:"trial_run"`
	Delivered                  bool           `json:"delivered"`
	LeaderSignature            *string        `json:"leader_signature" v:"max=128"`
	FinishedAt                 *jtype.UTCTime `json:"finished_at"`
	CompletionImageIDs         []string       `json:"completion_image_ids" v:"max=9,unique=image_ids,itempattern=uuid7"`
	Version                    int64          `json:"version" v:"required"`
}

// NewRepairCompleteRequest 解码前预填默认值（完工图片为空列表）。
func NewRepairCompleteRequest() RepairCompleteRequest {
	return RepairCompleteRequest{CompletionImageIDs: []string{}}
}

// RepairVerifyRequest 报修人验收：验收结果必填，验收时间默认当前。
type RepairVerifyRequest struct {
	AcceptanceResult  string         `json:"acceptance_result" v:"required,min=1,max=128"`
	ServiceQuality    *string        `json:"service_quality" v:"max=64"`
	AcceptorSignature *string        `json:"acceptor_signature" v:"max=128"`
	VerifiedAt        *jtype.UTCTime `json:"verified_at"`
	Version           int64          `json:"version" v:"required"`
}

// RepairCancelRequest 撤销报修：仅待接单可撤销，原因必填。
type RepairCancelRequest struct {
	CancelReason string `json:"cancel_reason" v:"required,min=1,max=255"`
	Version      int64  `json:"version" v:"required"`
}

// RepairStatsRead 统计页概览：待接单 / 维修中 / 待验收 / 本月关闭 / 本月报修。
type RepairStatsRead struct {
	Pending           int64 `json:"pending"`
	Processing        int64 `json:"processing"`
	PendingAcceptance int64 `json:"pending_acceptance"`
	MonthClosed       int64 `json:"month_closed"`
	MonthReported     int64 `json:"month_reported"`
}
