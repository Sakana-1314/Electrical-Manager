package schema

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// HuaXingInventoryRead 是华星库存行。
type HuaXingInventoryRead struct {
	ID                 int64          `json:"id"`
	FirstInboundDate   *jtype.Date    `json:"first_inbound_date"`
	Warehouse          *string        `json:"warehouse"`
	MaterialCode       *string        `json:"material_code"`
	Name               *string        `json:"name"`
	ModelSpec          *string        `json:"model_spec"`
	Quantity           *jtype.Decimal `json:"quantity"`
	UnitName           *string        `json:"unit_name"`
	Purchaser          *string        `json:"purchaser"`
	PurchaseDepartment *string        `json:"purchase_department"`
	SubitemNoName      *string        `json:"subitem_no_name"`
}

// HuaXingFilterOptions 是华星库存筛选下拉选项。
type HuaXingFilterOptions struct {
	PurchaseDepartments []string `json:"purchase_departments"`
	Purchasers          []string `json:"purchasers"`
}

// HuaXingPeriodicToken 是微信小程序数据周期性更新令牌（wx.setBackgroundFetchToken）。
type HuaXingPeriodicToken struct {
	Token     string        `json:"token"`
	ExpiresAt jtype.UTCTime `json:"expires_at"`
}

// HuaXingInventoryExportRequest 是导出华星库存批量查询表的请求：勾选行的库存 id。
type HuaXingInventoryExportRequest struct {
	IDs []int64 `json:"ids" v:"required,min=1,max=200"`
}

func (r *HuaXingInventoryExportRequest) Validate(loc []any) []web.FieldError {
	if !uniqueInts(r.IDs) {
		return []web.FieldError{web.ValueError(fieldLoc(loc, "ids"), "ids must be unique", r.IDs)}
	}
	return nil
}

// LiteInventoryRead 是管理端二级库 Lite 行（Excel 一次性导入 + 只读查询）。
type LiteInventoryRead struct {
	ID        int64          `json:"id"`
	Name      string         `json:"name"`
	ModelSpec *string        `json:"model_spec"`
	UnitName  *string        `json:"unit_name"`
	Quantity  *jtype.Decimal `json:"quantity"`
	Remark    *string        `json:"remark"`
}

// MaterialCodeLibraryRead 是物料编码库行；unit_price 来自价格库（价格表导入或物料表参考美元单价折算），无匹配时为 null。
type MaterialCodeLibraryRead struct {
	ID           int64          `json:"id"`
	MaterialCode string         `json:"material_code"`
	Name         *string        `json:"name"`
	ModelSpec    *string        `json:"model_spec"`
	UnitName     string         `json:"unit_name"`
	UnitPrice    *jtype.Decimal `json:"unit_price"`
}

// MaterialCodeExistsRead 是编码存在性软校验结果。
type MaterialCodeExistsRead struct {
	MaterialCode string `json:"material_code"`
	Exists       bool   `json:"exists"`
}

// MaterialCodeLibraryImportRead 是物料编码导入结果摘要。
type MaterialCodeLibraryImportRead struct {
	ImportedCount       int64 `json:"imported_count"`
	BlankNameCount      int64 `json:"blank_name_count"`
	BlankModelSpecCount int64 `json:"blank_model_spec_count"`
}
