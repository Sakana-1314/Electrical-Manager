// 表结构体：与 docs/references/database/init.sql 一一对应（列名、可空性由 model_test.go 对照 init.sql 校验）。
// 改表结构时同步修改 init.sql 与本文件。

package model

import (
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
)

var _ = time.Time{}

// DomainEvent ↔ 表 `domain_event`（全局）：领域事件 outbox。
type DomainEvent struct {
	ID          int64      `db:"id" json:"id"`
	EventID     string     `db:"event_id" json:"event_id"`
	EventType   string     `db:"event_type" json:"event_type"`
	Payload     jtype.JSON `db:"payload" json:"payload"`
	Status      string     `db:"status" json:"status"` // enum: PENDING, PROCESSING, DONE, FAILED
	Attempts    int64      `db:"attempts" json:"attempts"`
	NextRetryAt time.Time  `db:"next_retry_at" json:"next_retry_at"`
	LastError   *string    `db:"last_error" json:"last_error"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
}

const TableDomainEvent = "domain_event"
const ColsDomainEvent = `"id", "event_id", "event_type", "payload", "status", "attempts", "next_retry_at", "last_error", "created_at", "updated_at"`

// ExcelExportJob ↔ 表 `excel_export_job`。
type ExcelExportJob struct {
	ID               int64      `db:"id" json:"id"`
	ExportType       string     `db:"export_type" json:"export_type"`
	Status           string     `db:"status" json:"status"` // enum: PENDING, RUNNING, SUCCEEDED, FAILED
	DownloadFilename *string    `db:"download_filename" json:"download_filename"`
	FilePath         *string    `db:"file_path" json:"file_path"`
	Params           jtype.JSON `db:"params" json:"params"`
	Result           jtype.JSON `db:"result" json:"result"`
	ErrorCode        *string    `db:"error_code" json:"error_code"`
	ErrorMessage     *string    `db:"error_message" json:"error_message"`
	CreatedBy        *int64     `db:"created_by" json:"created_by"`
	CreatedAt        time.Time  `db:"created_at" json:"created_at"`
	StartedAt        *time.Time `db:"started_at" json:"started_at"`
	FinishedAt       *time.Time `db:"finished_at" json:"finished_at"`
	UpdatedAt        time.Time  `db:"updated_at" json:"updated_at"`
}

const TableExcelExportJob = "excel_export_job"
const ColsExcelExportJob = `"id", "export_type", "status", "download_filename", "file_path", "params", "result", "error_code", "error_message", "created_by", "created_at", "started_at", "finished_at", "updated_at"`

// ExcelImportJob ↔ 表 `excel_import_job`。
type ExcelImportJob struct {
	ID               int64      `db:"id" json:"id"`
	ImportType       string     `db:"import_type" json:"import_type"`
	Status           string     `db:"status" json:"status"` // enum: PENDING, RUNNING, SUCCEEDED, FAILED
	OriginalFilename string     `db:"original_filename" json:"original_filename"`
	FilePath         string     `db:"file_path" json:"file_path"`
	Result           jtype.JSON `db:"result" json:"result"`
	ErrorCode        *string    `db:"error_code" json:"error_code"`
	ErrorMessage     *string    `db:"error_message" json:"error_message"`
	CreatedAt        time.Time  `db:"created_at" json:"created_at"`
	StartedAt        *time.Time `db:"started_at" json:"started_at"`
	FinishedAt       *time.Time `db:"finished_at" json:"finished_at"`
	UpdatedAt        time.Time  `db:"updated_at" json:"updated_at"`
}

const TableExcelImportJob = "excel_import_job"
const ColsExcelImportJob = `"id", "import_type", "status", "original_filename", "file_path", "result", "error_code", "error_message", "created_at", "started_at", "finished_at", "updated_at"`

// FileObject ↔ 表 `file_object`。
type FileObject struct {
	ID           string     `db:"id" json:"id"`
	OriginalName string     `db:"original_name" json:"original_name"`
	MimeType     string     `db:"mime_type" json:"mime_type"`
	SizeBytes    int64      `db:"size_bytes" json:"size_bytes"`
	Width        int64      `db:"width" json:"width"`
	Height       int64      `db:"height" json:"height"`
	SHA256       string     `db:"sha256" json:"sha256"`
	SourceSHA256 *string    `db:"source_sha256" json:"source_sha256"`
	SourceProbes jtype.JSON `db:"source_probes" json:"source_probes"`
	DeletedAt    *time.Time `db:"deleted_at" json:"deleted_at"`
	CreatedAt    time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time  `db:"updated_at" json:"updated_at"`
}

const TableFileObject = "file_object"
const ColsFileObject = `"id", "original_name", "mime_type", "size_bytes", "width", "height", "sha256", "source_sha256", "source_probes", "deleted_at", "created_at", "updated_at"`

// Hazard ↔ 表 `hazard`（全局）。
type Hazard struct {
	ID              int64      `db:"id" json:"id"`
	InspectionArea  string     `db:"inspection_area" json:"inspection_area"`
	InspectionDate  jtype.Date `db:"inspection_date" json:"inspection_date"`
	Inspector       string     `db:"inspector" json:"inspector"`
	Description     string     `db:"description" json:"description"`
	Suggestion      *string    `db:"suggestion" json:"suggestion"`
	HazardUnitID    int64      `db:"hazard_unit_id" json:"hazard_unit_id"`
	Person          string     `db:"person" json:"person"`
	DueDate         jtype.Date `db:"due_date" json:"due_date"`
	RecheckPerson   *string    `db:"recheck_person" json:"recheck_person"`
	RectifyPerson   *string    `db:"rectify_person" json:"rectify_person"`
	Status          string     `db:"status" json:"status"` // enum: PENDING, BLOCKED, DONE
	HazardTypeID    int64      `db:"hazard_type_id" json:"hazard_type_id"`
	Level           string     `db:"level" json:"level"` // enum: GENERAL, MAJOR
	Remark          *string    `db:"remark" json:"remark"`
	ClientRequestID *string    `db:"client_request_id" json:"client_request_id"`
	CreatedAt       time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time  `db:"updated_at" json:"updated_at"`
	Version         int64      `db:"version" json:"version"`
}

const TableHazard = "hazard"
const ColsHazard = `"id", "inspection_area", "inspection_date", "inspector", "description", "suggestion", "hazard_unit_id", "person", "due_date", "recheck_person", "rectify_person", "status", "hazard_type_id", "level", "remark", "client_request_id", "created_at", "updated_at", "version"`

// HazardAfterImage ↔ 表 `hazard_after_image`（全局）。
type HazardAfterImage struct {
	HazardID  int64  `db:"hazard_id" json:"hazard_id"`
	FileID    string `db:"file_id" json:"file_id"`
	SortOrder int64  `db:"sort_order" json:"sort_order"`
}

const TableHazardAfterImage = "hazard_after_image"
const ColsHazardAfterImage = `"hazard_id", "file_id", "sort_order"`

// HazardBeforeImage ↔ 表 `hazard_before_image`（全局）。
type HazardBeforeImage struct {
	HazardID  int64  `db:"hazard_id" json:"hazard_id"`
	FileID    string `db:"file_id" json:"file_id"`
	SortOrder int64  `db:"sort_order" json:"sort_order"`
}

const TableHazardBeforeImage = "hazard_before_image"
const ColsHazardBeforeImage = `"hazard_id", "file_id", "sort_order"`

// HazardType ↔ 表 `hazard_type`（全局）。
type HazardType struct {
	ID        int64     `db:"id" json:"id"`
	Major     string    `db:"major" json:"major"`
	Minor     string    `db:"minor" json:"minor"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	Version   int64     `db:"version" json:"version"`
}

const TableHazardType = "hazard_type"
const ColsHazardType = `"id", "major", "minor", "created_at", "updated_at", "version"`

// HazardUnit ↔ 表 `hazard_unit`（全局）。
type HazardUnit struct {
	ID        int64     `db:"id" json:"id"`
	Name      string    `db:"name" json:"name"`
	Person    string    `db:"person" json:"person"`
	Remark    *string   `db:"remark" json:"remark"`
	Enabled   bool      `db:"enabled" json:"enabled"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	Version   int64     `db:"version" json:"version"`
}

const TableHazardUnit = "hazard_unit"
const ColsHazardUnit = `"id", "name", "person", "remark", "enabled", "created_at", "updated_at", "version"`

// HuaxingInventory ↔ 表 `huaxing_inventory`（全局）。
type HuaxingInventory struct {
	ID                 int64          `db:"id" json:"id"`
	FirstInboundDate   *jtype.Date    `db:"first_inbound_date" json:"first_inbound_date"`
	Warehouse          *string        `db:"warehouse" json:"warehouse"`
	MaterialCode       *string        `db:"material_code" json:"material_code"`
	Name               *string        `db:"name" json:"name"`
	ModelSpec          *string        `db:"model_spec" json:"model_spec"`
	Quantity           *jtype.Decimal `db:"quantity" json:"quantity"`
	UnitName           *string        `db:"unit_name" json:"unit_name"`
	Purchaser          *string        `db:"purchaser" json:"purchaser"`
	PurchaseDepartment *string        `db:"purchase_department" json:"purchase_department"`
	SubitemNoName      *string        `db:"subitem_no_name" json:"subitem_no_name"`
	CreatedAt          time.Time      `db:"created_at" json:"created_at"`
}

const TableHuaxingInventory = "huaxing_inventory"
const ColsHuaxingInventory = `"id", "first_inbound_date", "warehouse", "material_code", "name", "model_spec", "quantity", "unit_name", "purchaser", "purchase_department", "subitem_no_name", "created_at"`

// Ledger ↔ 表 `ledger`（全局）。
type Ledger struct {
	ID        int64     `db:"id" json:"id"`
	Name      string    `db:"name" json:"name"`
	ModelSpec string    `db:"model_spec" json:"model_spec"`
	SubitemNo *string   `db:"subitem_no" json:"subitem_no"`
	Quantity  int64     `db:"quantity" json:"quantity"`
	UnitName  string    `db:"unit_name" json:"unit_name"`
	Usage     string    `db:"usage" json:"usage"`
	Remark    *string   `db:"remark" json:"remark"`
	TagIds    string    `db:"tag_ids" json:"tag_ids"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	Version   int64     `db:"version" json:"version"`
}

const TableLedger = "ledger"
const ColsLedger = `"id", "name", "model_spec", "subitem_no", "quantity", "unit_name", "usage", "remark", "tag_ids", "created_at", "updated_at", "version"`

// LedgerImage ↔ 表 `ledger_image`（全局）。
type LedgerImage struct {
	LedgerID  int64  `db:"ledger_id" json:"ledger_id"`
	FileID    string `db:"file_id" json:"file_id"`
	SortOrder int64  `db:"sort_order" json:"sort_order"`
}

const TableLedgerImage = "ledger_image"
const ColsLedgerImage = `"ledger_id", "file_id", "sort_order"`

// LedgerTag ↔ 表 `ledger_tag`（全局）。
type LedgerTag struct {
	ID        int64     `db:"id" json:"id"`
	ParentID  *int64    `db:"parent_id" json:"parent_id"`
	Name      string    `db:"name" json:"name"`
	Remark    *string   `db:"remark" json:"remark"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	Version   int64     `db:"version" json:"version"`
}

const TableLedgerTag = "ledger_tag"
const ColsLedgerTag = `"id", "parent_id", "name", "remark", "created_at", "updated_at", "version"`

// LedgerTagImage ↔ 表 `ledger_tag_image`（全局）。
type LedgerTagImage struct {
	TagID     int64  `db:"tag_id" json:"tag_id"`
	FileID    string `db:"file_id" json:"file_id"`
	SortOrder int64  `db:"sort_order" json:"sort_order"`
}

const TableLedgerTagImage = "ledger_tag_image"
const ColsLedgerTagImage = `"tag_id", "file_id", "sort_order"`

// LiteInventory ↔ 表 `lite_inventory`（全局）。
type LiteInventory struct {
	ID        int64          `db:"id" json:"id"`
	Name      string         `db:"name" json:"name"`
	ModelSpec *string        `db:"model_spec" json:"model_spec"`
	UnitName  *string        `db:"unit_name" json:"unit_name"`
	Quantity  *jtype.Decimal `db:"quantity" json:"quantity"`
	Remark    *string        `db:"remark" json:"remark"`
	CreatedAt time.Time      `db:"created_at" json:"created_at"`
}

const TableLiteInventory = "lite_inventory"
const ColsLiteInventory = `"id", "name", "model_spec", "unit_name", "quantity", "remark", "created_at"`

// MaterialCodeLibrary ↔ 表 `material_code_library`。
type MaterialCodeLibrary struct {
	ID           int64     `db:"id" json:"id"`
	MaterialCode string    `db:"material_code" json:"material_code"`
	Name         *string   `db:"name" json:"name"`
	ModelSpec    *string   `db:"model_spec" json:"model_spec"`
	UnitName     string    `db:"unit_name" json:"unit_name"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
}

const TableMaterialCodeLibrary = "material_code_library"
const ColsMaterialCodeLibrary = `"id", "material_code", "name", "model_spec", "unit_name", "created_at"`

// MaterialPrice ↔ 表 `material_price`。
type MaterialPrice struct {
	ID           int64         `db:"id" json:"id"`
	MaterialCode string        `db:"material_code" json:"material_code"`
	UnitPrice    jtype.Decimal `db:"unit_price" json:"unit_price"`
	CreatedAt    time.Time     `db:"created_at" json:"created_at"`
}

const TableMaterialPrice = "material_price"
const ColsMaterialPrice = `"id", "material_code", "unit_price", "created_at"`

// Memo ↔ 表 `memo`。
type Memo struct {
	ID        int64     `db:"id" json:"id"`
	Title     string    `db:"title" json:"title"`
	Content   string    `db:"content" json:"content"`
	CreatedBy int64     `db:"created_by" json:"created_by"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	Version   int64     `db:"version" json:"version"`
}

const TableMemo = "memo"
const ColsMemo = `"id", "title", "content", "created_by", "created_at", "updated_at", "version"`

// Organization ↔ 表 `organization`（全局）：组织架构树（一级组织 + 二级单位，至多 3 层）。
type Organization struct {
	ID        int64     `db:"id" json:"id"`
	ParentID  *int64    `db:"parent_id" json:"parent_id"`
	Name      string    `db:"name" json:"name"`
	SortOrder int64     `db:"sort_order" json:"sort_order"`
	IsDefault bool      `db:"is_default" json:"is_default"`
	Remark    *string   `db:"remark" json:"remark"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	Version   int64     `db:"version" json:"version"`
}

const TableOrganization = "organization"
const ColsOrganization = `"id", "parent_id", "name", "sort_order", "is_default", "remark", "created_at", "updated_at", "version"`

// Project ↔ 表 `project`。
type Project struct {
	ID        int64     `db:"id" json:"id"`
	Name      string    `db:"name" json:"name"`
	Enabled   bool      `db:"enabled" json:"enabled"`
	IsDefault bool      `db:"is_default" json:"is_default"`
	Remark    *string   `db:"remark" json:"remark"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	Version   int64     `db:"version" json:"version"`
}

const TableProject = "project"
const ColsProject = `"id", "name", "enabled", "is_default", "remark", "created_at", "updated_at", "version"`

// PurchaseMaterial ↔ 表 `purchase_material`（项目域）。
type PurchaseMaterial struct {
	ID                  int64         `db:"id" json:"id"`
	PlanDate            jtype.Date    `db:"plan_date" json:"plan_date"`
	MaterialCode        *string       `db:"material_code" json:"material_code"`
	Category            *string       `db:"category" json:"category"`
	Urgency             string        `db:"urgency" json:"urgency"`
	DemandDepartment    string        `db:"demand_department" json:"demand_department"`
	Name                string        `db:"name" json:"name"`
	ModelSpec           string        `db:"model_spec" json:"model_spec"`
	UnitName            string        `db:"unit_name" json:"unit_name"`
	ActualDemandPerson  string        `db:"actual_demand_person" json:"actual_demand_person"`
	PurchaseResponsible string        `db:"purchase_responsible" json:"purchase_responsible"`
	PlannedQty          jtype.Decimal `db:"planned_qty" json:"planned_qty"`
	Usage               string        `db:"usage" json:"usage"`
	SubitemNo           *string       `db:"subitem_no" json:"subitem_no"`
	Remark              *string       `db:"remark" json:"remark"`
	Status              string        `db:"status" json:"status"` // enum: NORMAL, DEFERRED, ARCHIVED
	SortOrder           int64         `db:"sort_order" json:"sort_order"`
	ProjectID           int64         `db:"project_id" json:"project_id"`
	CreatedAt           time.Time     `db:"created_at" json:"created_at"`
	UpdatedAt           time.Time     `db:"updated_at" json:"updated_at"`
	Version             int64         `db:"version" json:"version"`
}

const TablePurchaseMaterial = "purchase_material"
const ColsPurchaseMaterial = `"id", "plan_date", "material_code", "category", "urgency", "demand_department", "name", "model_spec", "unit_name", "actual_demand_person", "purchase_responsible", "planned_qty", "usage", "subitem_no", "remark", "status", "sort_order", "project_id", "created_at", "updated_at", "version"`

// PurchaseMaterialImage ↔ 表 `purchase_material_image`。
type PurchaseMaterialImage struct {
	MaterialID int64  `db:"material_id" json:"material_id"`
	FileID     string `db:"file_id" json:"file_id"`
	SortOrder  int64  `db:"sort_order" json:"sort_order"`
}

const TablePurchaseMaterialImage = "purchase_material_image"
const ColsPurchaseMaterialImage = `"material_id", "file_id", "sort_order"`

// PurchasePlanTemplate ↔ 表 `purchase_plan_template`。
type PurchasePlanTemplate struct {
	ID                  int64         `db:"id" json:"id"`
	MaterialCode        *string       `db:"material_code" json:"material_code"`
	Category            *string       `db:"category" json:"category"`
	Urgency             string        `db:"urgency" json:"urgency"`
	DemandDepartment    string        `db:"demand_department" json:"demand_department"`
	Name                string        `db:"name" json:"name"`
	ModelSpec           string        `db:"model_spec" json:"model_spec"`
	UnitName            string        `db:"unit_name" json:"unit_name"`
	ActualDemandPerson  string        `db:"actual_demand_person" json:"actual_demand_person"`
	PurchaseResponsible string        `db:"purchase_responsible" json:"purchase_responsible"`
	PlannedQty          jtype.Decimal `db:"planned_qty" json:"planned_qty"`
	Usage               string        `db:"usage" json:"usage"`
	SubitemNo           *string       `db:"subitem_no" json:"subitem_no"`
	Remark              *string       `db:"remark" json:"remark"`
	CreatedAt           time.Time     `db:"created_at" json:"created_at"`
	UpdatedAt           time.Time     `db:"updated_at" json:"updated_at"`
	Version             int64         `db:"version" json:"version"`
}

const TablePurchasePlanTemplate = "purchase_plan_template"
const ColsPurchasePlanTemplate = `"id", "material_code", "category", "urgency", "demand_department", "name", "model_spec", "unit_name", "actual_demand_person", "purchase_responsible", "planned_qty", "usage", "subitem_no", "remark", "created_at", "updated_at", "version"`

// PurchasePlanTemplateImage ↔ 表 `purchase_plan_template_image`。
type PurchasePlanTemplateImage struct {
	PlanID    int64  `db:"plan_id" json:"plan_id"`
	FileID    string `db:"file_id" json:"file_id"`
	SortOrder int64  `db:"sort_order" json:"sort_order"`
}

const TablePurchasePlanTemplateImage = "purchase_plan_template_image"
const ColsPurchasePlanTemplateImage = `"plan_id", "file_id", "sort_order"`

// PurchaseRequest ↔ 表 `purchase_request`（项目域）。
type PurchaseRequest struct {
	ID                int64       `db:"id" json:"id"`
	PurchaseOrderNo   *string     `db:"purchase_order_no" json:"purchase_order_no"`
	ContractNo        *string     `db:"contract_no" json:"contract_no"`
	ConsolidationDate *jtype.Date `db:"consolidation_date" json:"consolidation_date"`
	ConsolidationPort *string     `db:"consolidation_port" json:"consolidation_port"`
	SailingDate       *jtype.Date `db:"sailing_date" json:"sailing_date"`
	Remark            *string     `db:"remark" json:"remark"`
	PurchaseDate      *jtype.Date `db:"purchase_date" json:"purchase_date"`
	ProjectID         int64       `db:"project_id" json:"project_id"`
	CreatedAt         time.Time   `db:"created_at" json:"created_at"`
	UpdatedAt         time.Time   `db:"updated_at" json:"updated_at"`
	Version           int64       `db:"version" json:"version"`
}

const TablePurchaseRequest = "purchase_request"
const ColsPurchaseRequest = `"id", "purchase_order_no", "contract_no", "consolidation_date", "consolidation_port", "sailing_date", "remark", "purchase_date", "project_id", "created_at", "updated_at", "version"`

// PurchaseRequestLine ↔ 表 `purchase_request_line`（项目域）。
type PurchaseRequestLine struct {
	ID                          int64          `db:"id" json:"id"`
	PurchaseRequestID           int64          `db:"purchase_request_id" json:"purchase_request_id"`
	SourcePlanID                *int64         `db:"source_plan_id" json:"source_plan_id"`
	PlanDateSnapshot            jtype.Date     `db:"plan_date_snapshot" json:"plan_date_snapshot"`
	MaterialCodeSnapshot        *string        `db:"material_code_snapshot" json:"material_code_snapshot"`
	CategorySnapshot            *string        `db:"category_snapshot" json:"category_snapshot"`
	UrgencySnapshot             string         `db:"urgency_snapshot" json:"urgency_snapshot"`
	DemandDepartmentSnapshot    string         `db:"demand_department_snapshot" json:"demand_department_snapshot"`
	MaterialNameSnapshot        string         `db:"material_name_snapshot" json:"material_name_snapshot"`
	ModelSpecSnapshot           string         `db:"model_spec_snapshot" json:"model_spec_snapshot"`
	UnitNameSnapshot            string         `db:"unit_name_snapshot" json:"unit_name_snapshot"`
	ActualDemandPersonSnapshot  string         `db:"actual_demand_person_snapshot" json:"actual_demand_person_snapshot"`
	PurchaseResponsibleSnapshot string         `db:"purchase_responsible_snapshot" json:"purchase_responsible_snapshot"`
	PlanRemarkSnapshot          *string        `db:"plan_remark_snapshot" json:"plan_remark_snapshot"`
	PurchaseQty                 jtype.Decimal  `db:"purchase_qty" json:"purchase_qty"`
	Status                      string         `db:"status" json:"status"`
	Usage                       string         `db:"usage" json:"usage"`
	SubitemNo                   *string        `db:"subitem_no" json:"subitem_no"`
	TraceNo                     *string        `db:"trace_no" json:"trace_no"`
	VesselNo                    *string        `db:"vessel_no" json:"vessel_no"`
	Salesperson                 *string        `db:"salesperson" json:"salesperson"`
	ContractSignDate            *jtype.Date    `db:"contract_sign_date" json:"contract_sign_date"`
	UnitPrice                   *jtype.Decimal `db:"unit_price" json:"unit_price"`
	SortOrder                   int64          `db:"sort_order" json:"sort_order"`
	ProjectID                   int64          `db:"project_id" json:"project_id"`
	CreatedAt                   time.Time      `db:"created_at" json:"created_at"`
	UpdatedAt                   time.Time      `db:"updated_at" json:"updated_at"`
	Version                     int64          `db:"version" json:"version"`
}

const TablePurchaseRequestLine = "purchase_request_line"
const ColsPurchaseRequestLine = `"id", "purchase_request_id", "source_plan_id", "plan_date_snapshot", "material_code_snapshot", "category_snapshot", "urgency_snapshot", "demand_department_snapshot", "material_name_snapshot", "model_spec_snapshot", "unit_name_snapshot", "actual_demand_person_snapshot", "purchase_responsible_snapshot", "plan_remark_snapshot", "purchase_qty", "status", "usage", "subitem_no", "trace_no", "vessel_no", "salesperson", "contract_sign_date", "unit_price", "sort_order", "project_id", "created_at", "updated_at", "version"`

// PurchaseRequestLineImage ↔ 表 `purchase_request_line_image`。
type PurchaseRequestLineImage struct {
	LineID    int64  `db:"line_id" json:"line_id"`
	FileID    string `db:"file_id" json:"file_id"`
	SortOrder int64  `db:"sort_order" json:"sort_order"`
}

const TablePurchaseRequestLineImage = "purchase_request_line_image"
const ColsPurchaseRequestLineImage = `"line_id", "file_id", "sort_order"`

// ShareLink ↔ 表 `share_link`。
type ShareLink struct {
	ID        int64      `db:"id" json:"id"`
	Token     string     `db:"token" json:"token"`
	ShareType string     `db:"share_type" json:"share_type"` // enum: PURCHASE_PLAN, PURCHASE_RECORD
	ItemIds   jtype.JSON `db:"item_ids" json:"item_ids"`
	Columns   jtype.JSON `db:"columns" json:"columns"`
	ExpiresAt *time.Time `db:"expires_at" json:"expires_at"`
	CreatedBy *int64     `db:"created_by" json:"created_by"`
	CreatedAt time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt time.Time  `db:"updated_at" json:"updated_at"`
}

const TableShareLink = "share_link"
const ColsShareLink = `"id", "token", "share_type", "item_ids", "columns", "expires_at", "created_by", "created_at", "updated_at"`

// StockBalance ↔ 表 `stock_balance`（全局）。
type StockBalance struct {
	StockMaterialID int64         `db:"stock_material_id" json:"stock_material_id"`
	Quantity        jtype.Decimal `db:"quantity" json:"quantity"`
	Version         int64         `db:"version" json:"version"`
	UpdatedAt       time.Time     `db:"updated_at" json:"updated_at"`
}

const TableStockBalance = "stock_balance"
const ColsStockBalance = `"stock_material_id", "quantity", "version", "updated_at"`

// StockMaterial ↔ 表 `stock_material`（全局）。
type StockMaterial struct {
	ID           int64     `db:"id" json:"id"`
	UUID         string    `db:"uuid" json:"uuid"`
	Name         string    `db:"name" json:"name"`
	NameID       *string   `db:"name_id" json:"name_id"`
	Alias        *string   `db:"alias" json:"alias"`
	ModelSpec    string    `db:"model_spec" json:"model_spec"`
	UnitName     string    `db:"unit_name" json:"unit_name"`
	Remark       *string   `db:"remark" json:"remark"`
	IdentityHash string    `db:"identity_hash" json:"identity_hash"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time `db:"updated_at" json:"updated_at"`
	Version      int64     `db:"version" json:"version"`
}

const TableStockMaterial = "stock_material"
const ColsStockMaterial = `"id", "uuid", "name", "name_id", "alias", "model_spec", "unit_name", "remark", "identity_hash", "created_at", "updated_at", "version"`

// StockMaterialImage ↔ 表 `stock_material_image`（全局）。
type StockMaterialImage struct {
	MaterialID int64  `db:"material_id" json:"material_id"`
	FileID     string `db:"file_id" json:"file_id"`
	SortOrder  int64  `db:"sort_order" json:"sort_order"`
}

const TableStockMaterialImage = "stock_material_image"
const ColsStockMaterialImage = `"material_id", "file_id", "sort_order"`

// StockOperation ↔ 表 `stock_operation`（全局）。
type StockOperation struct {
	ID                          int64     `db:"id" json:"id"`
	OperationNo                 string    `db:"operation_no" json:"operation_no"`
	OperationType               string    `db:"operation_type" json:"operation_type"` // enum: INBOUND, OUTBOUND
	OccurredAt                  time.Time `db:"occurred_at" json:"occurred_at"`
	BusinessReason              string    `db:"business_reason" json:"business_reason"`
	ReceiverUnit                *string   `db:"receiver_unit" json:"receiver_unit"`
	ReceiverName                *string   `db:"receiver_name" json:"receiver_name"`
	SubitemNo                   *string   `db:"subitem_no" json:"subitem_no"`
	SourceType                  string    `db:"source_type" json:"source_type"` // enum: MANUAL, MINI_PROGRAM, REVERSAL, INITIALIZATION
	ReversalOfID                *int64    `db:"reversal_of_id" json:"reversal_of_id"`
	ClientRequestID             string    `db:"client_request_id" json:"client_request_id"`
	MiniProgramUserNameSnapshot *string   `db:"mini_program_user_name_snapshot" json:"mini_program_user_name_snapshot"`
	CreatedAt                   time.Time `db:"created_at" json:"created_at"`
	UpdatedAt                   time.Time `db:"updated_at" json:"updated_at"`
	Version                     int64     `db:"version" json:"version"`
}

const TableStockOperation = "stock_operation"
const ColsStockOperation = `"id", "operation_no", "operation_type", "occurred_at", "business_reason", "receiver_unit", "receiver_name", "subitem_no", "source_type", "reversal_of_id", "client_request_id", "mini_program_user_name_snapshot", "created_at", "updated_at", "version"`

// StockOperationLine ↔ 表 `stock_operation_line`（全局）。
type StockOperationLine struct {
	ID                   int64         `db:"id" json:"id"`
	OperationID          int64         `db:"operation_id" json:"operation_id"`
	StockMaterialID      int64         `db:"stock_material_id" json:"stock_material_id"`
	Quantity             jtype.Decimal `db:"quantity" json:"quantity"`
	RemainingQty         jtype.Decimal `db:"remaining_qty" json:"remaining_qty"`
	BeforeQty            jtype.Decimal `db:"before_qty" json:"before_qty"`
	AfterQty             jtype.Decimal `db:"after_qty" json:"after_qty"`
	MaterialNameSnapshot string        `db:"material_name_snapshot" json:"material_name_snapshot"`
	ModelSpecSnapshot    string        `db:"model_spec_snapshot" json:"model_spec_snapshot"`
	UnitNameSnapshot     string        `db:"unit_name_snapshot" json:"unit_name_snapshot"`
	CreatedAt            time.Time     `db:"created_at" json:"created_at"`
	UpdatedAt            time.Time     `db:"updated_at" json:"updated_at"`
	Version              int64         `db:"version" json:"version"`
}

const TableStockOperationLine = "stock_operation_line"
const ColsStockOperationLine = `"id", "operation_id", "stock_material_id", "quantity", "remaining_qty", "before_qty", "after_qty", "material_name_snapshot", "model_spec_snapshot", "unit_name_snapshot", "created_at", "updated_at", "version"`

// StockReplenishmentPolicy ↔ 表 `stock_replenishment_policy`（全局）。
type StockReplenishmentPolicy struct {
	StockMaterialID int64         `db:"stock_material_id" json:"stock_material_id"`
	MinimumQty      jtype.Decimal `db:"minimum_qty" json:"minimum_qty"`
	Enabled         bool          `db:"enabled" json:"enabled"`
	CreatedAt       time.Time     `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time     `db:"updated_at" json:"updated_at"`
	Version         int64         `db:"version" json:"version"`
}

const TableStockReplenishmentPolicy = "stock_replenishment_policy"
const ColsStockReplenishmentPolicy = `"stock_material_id", "minimum_qty", "enabled", "created_at", "updated_at", "version"`

// SystemSetting ↔ 表 `system_setting`。
type SystemSetting struct {
	SettingKey   string     `db:"setting_key" json:"setting_key"`
	SettingValue jtype.JSON `db:"setting_value" json:"setting_value"`
	Version      int64      `db:"version" json:"version"`
	UpdatedAt    time.Time  `db:"updated_at" json:"updated_at"`
}

const TableSystemSetting = "system_setting"
const ColsSystemSetting = `"setting_key", "setting_value", "version", "updated_at"`

// User ↔ 表 `app_user`。网页端与小程序端共用统一账号（不再区分来源）：有密码可密码登录，
// 三方账号（微信小程序）见 third_party_account。
// 权限位图直接落 permissions（BIGINT），每一位见 domain.PermissionCatalog。
type User struct {
	ID             int64      `db:"id" json:"id"`
	Username       string     `db:"username" json:"username"`
	PasswordHash   string     `db:"password_hash" json:"password_hash"`
	APITokenHash   string     `db:"api_token_hash" json:"api_token_hash"`
	APITokenEnc    string     `db:"api_token_enc" json:"api_token_enc"`
	DisplayName    string     `db:"display_name" json:"display_name"`
	OrganizationID int64      `db:"organization_id" json:"organization_id"`
	Permissions    int64      `db:"permissions" json:"permissions"`
	LastUsedAt     *time.Time `db:"last_used_at" json:"last_used_at"`
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at" json:"updated_at"`
	Version        int64      `db:"version" json:"version"`
}

const TableUser = "app_user"
const ColsUser = `"id", "username", "password_hash", "api_token_hash", "api_token_enc", "display_name", "organization_id", "permissions", "last_used_at", "created_at", "updated_at", "version"`

// ThirdPartyAccount ↔ 表 `third_party_account`。一个用户可绑定多个三方账号；
// provider + app_id + openid 唯一，登录按账号反查 user_id。
type ThirdPartyAccount struct {
	ID          int64      `db:"id" json:"id"`
	UserID      int64      `db:"user_id" json:"user_id"`
	Provider    string     `db:"provider" json:"provider"`
	AppID       string     `db:"app_id" json:"app_id"`
	OpenID      string     `db:"openid" json:"openid"`
	DisplayName string     `db:"display_name" json:"display_name"`
	LastUsedAt  *time.Time `db:"last_used_at" json:"last_used_at"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
	Version     int64      `db:"version" json:"version"`
}

const TableThirdPartyAccount = "third_party_account"
const ColsThirdPartyAccount = `"id", "user_id", "provider", "app_id", "openid", "display_name", "last_used_at", "created_at", "updated_at", "version"`

// PushChannel ↔ 表 `push_channel`（全局）：管理端自定义推送渠道。
type PushChannel struct {
	ID            int64      `db:"id" json:"id"`
	Name          string     `db:"name" json:"name"`
	Platform      string     `db:"platform" json:"platform"` // enum: FEISHU, DINGTALK
	WebhookURLEnc string     `db:"webhook_url_enc" json:"webhook_url_enc"`
	SecretEnc     string     `db:"secret_enc" json:"secret_enc"`
	Enabled       bool       `db:"enabled" json:"enabled"`
	Events        jtype.JSON `db:"events" json:"events"`
	CreatedAt     time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time  `db:"updated_at" json:"updated_at"`
	Version       int64      `db:"version" json:"version"`
}

const TablePushChannel = "push_channel"
const ColsPushChannel = `"id", "name", "platform", "webhook_url_enc", "secret_enc", "enabled", "events", "created_at", "updated_at", "version"`

// WebhookDelivery ↔ 表 `webhook_delivery`。渠道地址 / 密钥 / 订阅事件由服务端环境变量提供，
// 本表只记录投递队列与重试状态。
type WebhookDelivery struct {
	ID          int64      `db:"id" json:"id"`
	EventID     string     `db:"event_id" json:"event_id"`
	EventType   string     `db:"event_type" json:"event_type"` // enum: STOCK_OUTBOUND_CREATED, STOCK_INBOUND_CREATED, MINI_PROGRAM_USER_BOUND, USER_CREATED, USER_MERGED, PURCHASE_PLAN_CREATED, PURCHASE_PLAN_UPDATED, PURCHASE_RECORD_CREATED, HAZARD_CREATED, HAZARD_UPDATED, LEDGER_ITEM_CREATED, LEDGER_ITEM_UPDATED, WORK_TASK_CREATED, WORK_TASK_UPDATED
	Platform    string     `db:"platform" json:"platform"`     // enum: FEISHU, DINGTALK
	ChannelID   *int64     `db:"channel_id" json:"channel_id"`
	Payload     jtype.JSON `db:"payload" json:"payload"`
	Status      string     `db:"status" json:"status"` // enum: PENDING, SENDING, SUCCEEDED, FAILED
	Attempts    int64      `db:"attempts" json:"attempts"`
	NextRetryAt time.Time  `db:"next_retry_at" json:"next_retry_at"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
}

const TableWebhookDelivery = "webhook_delivery"
const ColsWebhookDelivery = `"id", "event_id", "event_type", "platform", "channel_id", "payload", "status", "attempts", "next_retry_at", "created_at", "updated_at"`

// WorkTask ↔ 表 `work_task`（全局）：一行一个任务。
type WorkTask struct {
	ID        int64       `db:"id" json:"id"`
	Name      string      `db:"name" json:"name"`
	Steps     *string     `db:"steps" json:"steps"`
	StartDate *jtype.Date `db:"start_date" json:"start_date"`
	EndDate   *jtype.Date `db:"end_date" json:"end_date"`
	Owner     *string     `db:"owner" json:"owner"`
	Progress  int64       `db:"progress" json:"progress"`
	Remark    *string     `db:"remark" json:"remark"`
	Tags      string      `db:"tags" json:"tags"`
	CreatedAt time.Time   `db:"created_at" json:"created_at"`
	UpdatedAt time.Time   `db:"updated_at" json:"updated_at"`
	Version   int64       `db:"version" json:"version"`
}

const TableWorkTask = "work_task"
const ColsWorkTask = `"id", "name", "steps", "start_date", "end_date", "owner", "progress", "remark", "tags", "created_at", "updated_at", "version"`

// WorkTaskImage ↔ 表 `work_task_image`（全局）。
type WorkTaskImage struct {
	TaskID    int64  `db:"task_id" json:"task_id"`
	FileID    string `db:"file_id" json:"file_id"`
	SortOrder int64  `db:"sort_order" json:"sort_order"`
}

const TableWorkTaskImage = "work_task_image"
const ColsWorkTaskImage = `"task_id", "file_id", "sort_order"`

// RepairOrder ↔ 表 `repair_order`（全局）：日常检修记录台账，字段与车间模板逐列对应。
// 状态 / 时间与人员姓名均为快照；用户外键可空（删除用户后历史台账保留）。
type RepairOrder struct {
	ID                         int64      `db:"id" json:"id"`
	OrderNo                    string     `db:"order_no" json:"order_no"`
	SubItemNo                  *string    `db:"sub_item_no" json:"sub_item_no"`
	SubItemName                *string    `db:"sub_item_name" json:"sub_item_name"`
	EquipmentNo                *string    `db:"equipment_no" json:"equipment_no"`
	EquipmentName              string     `db:"equipment_name" json:"equipment_name"`
	OrganizationID             int64      `db:"organization_id" json:"organization_id"`
	OrganizationName           string     `db:"organization_name" json:"organization_name"`
	ReporterID                 *int64     `db:"reporter_id" json:"reporter_id"`
	ReporterName               string     `db:"reporter_name" json:"reporter_name"`
	ReporterPhone              *string    `db:"reporter_phone" json:"reporter_phone"`
	ReportDepartment           *string    `db:"report_department" json:"report_department"`
	ReportedAt                 time.Time  `db:"reported_at" json:"reported_at"`
	FaultDescription           string     `db:"fault_description" json:"fault_description"`
	RiskControl                *string    `db:"risk_control" json:"risk_control"`
	Status                     string     `db:"status" json:"status"` // enum: PENDING, PROCESSING, PENDING_ACCEPTANCE, CLOSED, CANCELLED
	MaintenanceDepartment      *string    `db:"maintenance_department" json:"maintenance_department"`
	MaintenanceWorkshop        *string    `db:"maintenance_workshop" json:"maintenance_workshop"`
	MaintenanceLeaderName      *string    `db:"maintenance_leader_name" json:"maintenance_leader_name"`
	MaintenanceLeaderPhone     *string    `db:"maintenance_leader_phone" json:"maintenance_leader_phone"`
	AcceptedAt                 *time.Time `db:"accepted_at" json:"accepted_at"`
	MaintenanceParticipants    *string    `db:"maintenance_participants" json:"maintenance_participants"`
	WorkshopSupport            *string    `db:"workshop_support" json:"workshop_support"`
	FaultPhenomenon            *string    `db:"fault_phenomenon" json:"fault_phenomenon"`
	FaultCause                 *string    `db:"fault_cause" json:"fault_cause"`
	HandlingMethod             *string    `db:"handling_method" json:"handling_method"`
	MaintenanceResult          *string    `db:"maintenance_result" json:"maintenance_result"`
	FaultCategory              *string    `db:"fault_category" json:"fault_category"`
	PersonnelEvacuated         bool       `db:"personnel_evacuated" json:"personnel_evacuated"`
	MaterialsChecked           bool       `db:"materials_checked" json:"materials_checked"`
	TemporaryFacilitiesRemoved bool       `db:"temporary_facilities_removed" json:"temporary_facilities_removed"`
	SiteCleaned                bool       `db:"site_cleaned" json:"site_cleaned"`
	TrialRun                   bool       `db:"trial_run" json:"trial_run"`
	Delivered                  bool       `db:"delivered" json:"delivered"`
	LeaderSignature            *string    `db:"leader_signature" json:"leader_signature"`
	FinishedAt                 *time.Time `db:"finished_at" json:"finished_at"`
	AcceptanceResult           *string    `db:"acceptance_result" json:"acceptance_result"`
	ServiceQuality             *string    `db:"service_quality" json:"service_quality"`
	AcceptorSignature          *string    `db:"acceptor_signature" json:"acceptor_signature"`
	VerifiedAt                 *time.Time `db:"verified_at" json:"verified_at"`
	CancelReason               *string    `db:"cancel_reason" json:"cancel_reason"`
	CancelledAt                *time.Time `db:"cancelled_at" json:"cancelled_at"`
	CreatedAt                  time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt                  time.Time  `db:"updated_at" json:"updated_at"`
	Version                    int64      `db:"version" json:"version"`
}

const TableRepairOrder = "repair_order"
const ColsRepairOrder = `"id", "order_no", "sub_item_no", "sub_item_name", "equipment_no", "equipment_name", "organization_id", "organization_name", "reporter_id", "reporter_name", "reporter_phone", "report_department", "reported_at", "fault_description", "risk_control", "status", "maintenance_department", "maintenance_workshop", "maintenance_leader_name", "maintenance_leader_phone", "accepted_at", "maintenance_participants", "workshop_support", "fault_phenomenon", "fault_cause", "handling_method", "maintenance_result", "fault_category", "personnel_evacuated", "materials_checked", "temporary_facilities_removed", "site_cleaned", "trial_run", "delivered", "leader_signature", "finished_at", "acceptance_result", "service_quality", "acceptor_signature", "verified_at", "cancel_reason", "cancelled_at", "created_at", "updated_at", "version"`

// RepairReportImage ↔ 表 `repair_report_image`（全局）：报修图片。
type RepairReportImage struct {
	RepairID  int64  `db:"repair_id" json:"repair_id"`
	FileID    string `db:"file_id" json:"file_id"`
	SortOrder int64  `db:"sort_order" json:"sort_order"`
}

const TableRepairReportImage = "repair_report_image"
const ColsRepairReportImage = `"repair_id", "file_id", "sort_order"`

// RepairCompletionImage ↔ 表 `repair_completion_image`（全局）：完工图片。
type RepairCompletionImage struct {
	RepairID  int64  `db:"repair_id" json:"repair_id"`
	FileID    string `db:"file_id" json:"file_id"`
	SortOrder int64  `db:"sort_order" json:"sort_order"`
}

const TableRepairCompletionImage = "repair_completion_image"
const ColsRepairCompletionImage = `"repair_id", "file_id", "sort_order"`

// ProjectScopedTables 是带 project_id 的项目域业务表（对应 PROJECT_SCOPED_MODELS）。
var ProjectScopedTables = []string{
	"purchase_material",
	"purchase_request",
	"purchase_request_line",
}

// AgentProfile ↔ 表 `agent_profile`（全局）。
type AgentProfile struct {
	ID           int64     `db:"id" json:"id"`
	Name         string    `db:"name" json:"name"`
	Description  string    `db:"description" json:"description"`
	SystemPrompt string    `db:"system_prompt" json:"system_prompt"`
	ToolsEnabled bool      `db:"tools_enabled" json:"tools_enabled"`
	Enabled      bool      `db:"enabled" json:"enabled"`
	Version      int64     `db:"version" json:"version"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time `db:"updated_at" json:"updated_at"`
}

const TableAgentProfile = "agent_profile"
const ColsAgentProfile = `"id", "name", "description", "system_prompt", "tools_enabled", "enabled", "version", "created_at", "updated_at"`

// AgentResource ↔ 表 `agent_resource`（全局）。
type AgentResource struct {
	ID          int64     `db:"id" json:"id"`
	Name        string    `db:"name" json:"name"`
	Title       string    `db:"title" json:"title"`
	Description string    `db:"description" json:"description"`
	Content     string    `db:"content" json:"content"`
	MimeType    string    `db:"mime_type" json:"mime_type"`
	Permission  string    `db:"permission" json:"permission"`
	Enabled     bool      `db:"enabled" json:"enabled"`
	Version     int64     `db:"version" json:"version"`
	CreatedAt   time.Time `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time `db:"updated_at" json:"updated_at"`
}

const TableAgentResource = "agent_resource"
const ColsAgentResource = `"id", "name", "title", "description", "content", "mime_type", "permission", "enabled", "version", "created_at", "updated_at"`

// AgentPromptTemplate ↔ 表 `agent_prompt_template`（全局）。
type AgentPromptTemplate struct {
	ID          int64      `db:"id" json:"id"`
	Name        string     `db:"name" json:"name"`
	Title       string     `db:"title" json:"title"`
	Description string     `db:"description" json:"description"`
	Content     string     `db:"content" json:"content"`
	Arguments   jtype.JSON `db:"arguments" json:"arguments"`
	Permission  string     `db:"permission" json:"permission"`
	Enabled     bool       `db:"enabled" json:"enabled"`
	Version     int64      `db:"version" json:"version"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
}

const TableAgentPromptTemplate = "agent_prompt_template"
const ColsAgentPromptTemplate = `"id", "name", "title", "description", "content", "arguments", "permission", "enabled", "version", "created_at", "updated_at"`

// AgentConversation ↔ 表 `agent_conversation`（全局）。
type AgentConversation struct {
	ID             int64      `db:"id" json:"id"`
	UserID         int64      `db:"user_id" json:"user_id"`
	AgentID        string     `db:"agent_id" json:"agent_id"`
	AgentProfileID *int64     `db:"agent_profile_id" json:"agent_profile_id"`
	Title          string     `db:"title" json:"title"`
	ArchivedAt     *time.Time `db:"archived_at" json:"archived_at"`
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at" json:"updated_at"`
}

const TableAgentConversation = "agent_conversation"
const ColsAgentConversation = `"id", "user_id", "agent_id", "agent_profile_id", "title", "archived_at", "created_at", "updated_at"`

// AgentMessage ↔ 表 `agent_message`（全局）。
type AgentMessage struct {
	ID             int64      `db:"id" json:"id"`
	ConversationID int64      `db:"conversation_id" json:"conversation_id"`
	TurnID         string     `db:"turn_id" json:"turn_id"`
	Seq            int64      `db:"seq" json:"seq"`
	Role           string     `db:"role" json:"role"`
	Content        string     `db:"content" json:"content"`
	Status         string     `db:"status" json:"status"`
	ErrorMessage   *string    `db:"error_message" json:"error_message"`
	ToolTrace      jtype.JSON `db:"tool_trace" json:"tool_trace"`
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
}

const TableAgentMessage = "agent_message"
const ColsAgentMessage = `"id", "conversation_id", "turn_id", "seq", "role", "content", "status", "error_message", "tool_trace", "created_at"`

// AgentBotBinding ↔ 表 `agent_bot_binding`（全局）。一个用户每个渠道一条绑定；
// TokenEnc 是 Fernet 密文，读取接口不得回显。
type AgentBotBinding struct {
	ID             int64      `db:"id" json:"id"`
	UserID         int64      `db:"user_id" json:"user_id"`
	Provider       string     `db:"provider" json:"provider"`
	Status         string     `db:"status" json:"status"`
	BotID          string     `db:"bot_id" json:"bot_id"`
	ExternalUserID string     `db:"external_user_id" json:"external_user_id"`
	BaseURL        string     `db:"base_url" json:"base_url"`
	TokenEnc       string     `db:"token_enc" json:"token_enc"`
	Cursor         string     `db:"cursor" json:"cursor"`
	LastError      *string    `db:"last_error" json:"last_error"`
	LastActiveAt   *time.Time `db:"last_active_at" json:"last_active_at"`
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at" json:"updated_at"`
	Version        int64      `db:"version" json:"version"`
}

const TableAgentBotBinding = "agent_bot_binding"
const ColsAgentBotBinding = `"id", "user_id", "provider", "status", "bot_id", "external_user_id", "base_url", "token_enc", "cursor", "last_error", "last_active_at", "created_at", "updated_at", "version"`

// AgentBotChat ↔ 表 `agent_bot_chat`（全局）。绑定 + 渠道会话 → 智能体会话的映射。
type AgentBotChat struct {
	ID             int64     `db:"id" json:"id"`
	BindingID      int64     `db:"binding_id" json:"binding_id"`
	ChatKey        string    `db:"chat_key" json:"chat_key"`
	ConversationID int64     `db:"conversation_id" json:"conversation_id"`
	CreatedAt      time.Time `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time `db:"updated_at" json:"updated_at"`
}

const TableAgentBotChat = "agent_bot_chat"
const ColsAgentBotChat = `"id", "binding_id", "chat_key", "conversation_id", "created_at", "updated_at"`
