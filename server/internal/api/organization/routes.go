// Package organization 是组织架构接口：全局组织树（一级组织 + 二级单位）。
//
// 权限：读取对所有登录用户开放（报修表单要选组织）；写操作需要 SystemAdmin。
package organization

import (
	"context"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/cache"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	svc "github.com/Sakana-1314/Electrical-Manager/server/internal/service/organization"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

func Register(r *web.Router) {
	g := r.Group("")

	g.GET("/organizations", listOrganizations, auth.CurrentUserOrRegistration)
	g.POST("/organizations", createOrganization, auth.SystemAdmin)
	g.PATCH("/organizations/{organization_id}", updateOrganization, auth.SystemAdmin)
	g.DELETE("/organizations/{organization_id}", deleteOrganization, auth.SystemAdmin)
}

func listOrganizations(c *web.Ctx) error {
	out, err := cache.GetOrLoad(c.Std(), svc.CacheScope, 5*time.Minute,
		func(context.Context) ([]schema.OrganizationRead, error) {
			return svc.ListRead(c.DB)
		})
	if err != nil {
		return err
	}
	return c.OK(out)
}

func createOrganization(c *web.Ctx) error {
	p := c.Params()
	var data schema.OrganizationCreate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.Create(c.DB, data)
	if err != nil {
		return err
	}
	return c.Created(out)
}

func updateOrganization(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("organization_id")
	var data schema.OrganizationUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.Update(c.DB, id, data)
	if err != nil {
		return err
	}
	return c.OK(out)
}

func deleteOrganization(c *web.Ctx) error {
	p := c.Params()
	ifMatch := p.IfMatch()
	id := p.PathInt("organization_id")
	if err := p.Err(); err != nil {
		return err
	}
	if err := svc.Delete(c.DB, id, ifMatch); err != nil {
		return err
	}
	return c.NoContent()
}
