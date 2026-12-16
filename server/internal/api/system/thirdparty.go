package system

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/miniprogram"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/thirdparty"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// registerThirdPartyAccounts 管理端三方账号路由（静态 /apps 先于 /{account_id}）。
func registerThirdPartyAccounts(r *web.Router) {
	g := r.Group("/system/third-party-accounts", auth.SystemAdmin)
	g.GET("", listThirdPartyAccounts)
	g.GET("/apps", listThirdPartyApps)
	g.POST("", createThirdPartyAccount)
	g.PATCH("/{account_id}", updateThirdPartyAccount)
	g.DELETE("/{account_id}", deleteThirdPartyAccount)
}

func listThirdPartyAccounts(c *web.Ctx) error {
	p := c.Params()
	page, size := p.Page()
	userID := p.QueryIntPtr("user_id", "")
	provider := p.QueryStr("provider", "")
	appID := p.QueryStr("app_id", "")
	keyword := p.QueryStr("keyword", "")
	if err := p.Err(); err != nil {
		return err
	}
	f := thirdparty.Filter{UserID: userID, Page: page, PageSize: size}
	if provider != nil {
		f.Provider = *provider
	}
	if appID != nil {
		f.AppID = *appID
	}
	if keyword != nil {
		f.Keyword = *keyword
	}
	items, total, err := thirdparty.List(c.DB, f)
	if err != nil {
		return err
	}
	out := make([]schema.ThirdPartyAccountRead, len(items))
	for i := range items {
		out[i] = thirdparty.Read(&items[i])
	}
	return c.OK(schema.NewPage(out, page, size, total))
}

func listThirdPartyApps(c *web.Ctx) error {
	appIDs := miniprogram.ConfiguredWechatAppIDs()
	apps := make([]schema.ThirdPartyAppRead, len(appIDs))
	for i, id := range appIDs {
		apps[i] = schema.ThirdPartyAppRead{AppID: id, Label: "微信小程序 " + id}
	}
	return c.OK(schema.ThirdPartyAppsRead{Apps: apps})
}

func createThirdPartyAccount(c *web.Ctx) error {
	p := c.Params()
	var data schema.ThirdPartyAccountCreate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	account, err := thirdparty.Create(c.DB, data)
	if err != nil {
		return err
	}
	return c.Created(thirdparty.Read(account))
}

func updateThirdPartyAccount(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("account_id")
	var data schema.ThirdPartyAccountUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	account, err := thirdparty.Update(c.DB, id, data)
	if err != nil {
		return err
	}
	return c.OK(thirdparty.Read(account))
}

func deleteThirdPartyAccount(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("account_id")
	if err := p.Err(); err != nil {
		return err
	}
	if err := thirdparty.Delete(c.DB, id); err != nil {
		return err
	}
	return c.NoContent()
}
