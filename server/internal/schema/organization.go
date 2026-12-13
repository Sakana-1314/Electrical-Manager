package schema

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// ===== 组织架构（全局树） =====

// OrganizationRead 组织节点：平铺返回（靠 parent_id 表达层级），level 从 1 起。
type OrganizationRead struct {
	ID        int64         `json:"id"`
	ParentID  *int64        `json:"parent_id"`
	Name      string        `json:"name"`
	SortOrder int64         `json:"sort_order"`
	IsDefault bool          `json:"is_default"`
	Remark    *string       `json:"remark"`
	Level     int64         `json:"level"`
	CreatedAt jtype.UTCTime `json:"created_at"`
	UpdatedAt jtype.UTCTime `json:"updated_at"`
	Version   int64         `json:"version"`
}

// OrganizationCreate 新建组织节点：parent_id 为空表示一级组织。
type OrganizationCreate struct {
	ParentID  *int64  `json:"parent_id"`
	Name      string  `json:"name" v:"required,min=1,max=128"`
	SortOrder int64   `json:"sort_order"`
	IsDefault bool    `json:"is_default"`
	Remark    *string `json:"remark" v:"max=500"`
}

// OrganizationUpdate 编辑组织：parent_id 走「字段是否出现」区分（传 null = 移为一级，不传 = 不改上级）。
type OrganizationUpdate struct {
	ParentID  web.Opt[int64] `json:"parent_id"`
	Name      *string        `json:"name" v:"min=1,max=128"`
	SortOrder *int64         `json:"sort_order"`
	IsDefault *bool          `json:"is_default"`
	Remark    *string        `json:"remark" v:"max=500"`
	Version   int64          `json:"version" v:"required"`
}
