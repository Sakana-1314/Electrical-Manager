// Package schema：三方账号（微信小程序等）的请求 / 响应结构。
package schema

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
)

// ThirdPartyAccountRead 管理端读取的三方账号（带所属用户信息）。
type ThirdPartyAccountRead struct {
	ID              int64          `json:"id"`
	UserID          int64          `json:"user_id"`
	Username        string         `json:"username"`
	UserDisplayName string         `json:"user_display_name"`
	Provider        string         `json:"provider"`
	AppID           string         `json:"app_id"`
	OpenID          string         `json:"openid"`
	UnionID         *string        `json:"unionid"`
	DisplayName     string         `json:"display_name"`
	LastUsedAt      *jtype.UTCTime `json:"last_used_at"`
	CreatedAt       jtype.UTCTime  `json:"created_at"`
	UpdatedAt       jtype.UTCTime  `json:"updated_at"`
	Version         int64          `json:"version"`
}

// ThirdPartyAccountCreate 管理端绑定一个已存在的三方账号到用户。
type ThirdPartyAccountCreate struct {
	UserID      int64   `json:"user_id" v:"required"`
	Provider    string  `json:"provider" v:"required,min=1,max=32"`
	AppID       *string `json:"app_id" v:"max=64"`
	OpenID      string  `json:"openid" v:"required,min=1,max=128"`
	UnionID     *string `json:"unionid" v:"max=128"`
	DisplayName *string `json:"display_name" v:"max=128"`
}

// ThirdPartyAccountUpdate 修改账号显示名 / 修正 AppID / 转移给另一个用户。
// 不允许修改 provider 与 openid；换绑请删除后重建。
type ThirdPartyAccountUpdate struct {
	UserID      *int64  `json:"user_id"`
	AppID       *string `json:"app_id" v:"max=64"`
	UnionID     *string `json:"unionid" v:"max=128"`
	DisplayName *string `json:"display_name" v:"max=128"`
	Version     int64   `json:"version" v:"required"`
}

// ThirdPartyAppRead 已配置的三方应用（只暴露 AppID，不返回 AppSecret）。
type ThirdPartyAppRead struct {
	AppID string `json:"app_id"`
	Label string `json:"label"`
}

// ThirdPartyAppsRead 已配置的三方应用列表。
type ThirdPartyAppsRead struct {
	Apps []ThirdPartyAppRead `json:"apps"`
}
