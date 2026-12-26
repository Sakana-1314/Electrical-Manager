// Package repair 是检修作业接口：报修登记、接单 / 完成 / 验收、全部工单列表与统计。
//
// 权限（5 个权限位）：
//   - repair:read：查看自己提交的报修；repair:create：报修登记；
//   - repair:write：编辑 / 撤销 / 验收自己的报修；repair:read_all：查看全部报修与统计；
//   - repair:write_all：接单、处理、验收与编辑全部报修。
//
// 「自己 / 全局」的判定在 service 层统一做（Actor.All），接口层只挂最小依赖。
package repair

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/organization"
	svc "github.com/Sakana-1314/Electrical-Manager/server/internal/service/repair"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

func Register(r *web.Router) {
	g := r.Group("")

	g.GET("/repairs", listRepairs, auth.RepairReader)
	g.GET("/repairs/stats", repairStats, auth.RepairReaderAll)
	g.GET("/repairs/{repair_id}", getRepair, auth.RepairReader)
	g.GET("/repairs/{repair_id}/share-image", repairShareImage, auth.RepairReader)
	g.POST("/repairs", createRepair, auth.RepairCreator)
	g.PATCH("/repairs/{repair_id}", updateRepair, auth.RepairEditor)
	g.POST("/repairs/{repair_id}/accept", acceptRepair, auth.RepairWriterAll)
	g.POST("/repairs/{repair_id}/complete", completeRepair, auth.RepairWriterAll)
	g.POST("/repairs/{repair_id}/verify", verifyRepair, auth.RepairEditor)
	g.POST("/repairs/{repair_id}/cancel", cancelRepair, auth.RepairEditor)
}

// actorOf 组装当前操作者：用户 id / 姓名 / 所属组织 + 是否覆盖全部工单。
func actorOf(c *web.Ctx) svc.Actor {
	u := auth.User(c)
	actor := svc.Actor{
		ID: u.ID, Name: u.DisplayName, OrgID: u.OrganizationID,
		All:       auth.HasPermissionIn(c, domain.PermRepairReadAll, domain.PermRepairWriteAll),
		CanCreate: auth.HasPermission(c, domain.PermRepairCreate),
		CanEdit:   auth.HasPermission(c, domain.PermRepairWrite),
		CanHandle: auth.HasPermission(c, domain.PermRepairWriteAll),
	}
	if org, err := organization.Get(c.DB, u.OrganizationID); err == nil && org != nil {
		actor.OrgName = org.Name
	}
	return actor
}

func listRepairs(c *web.Ctx) error {
	p := c.Params()
	page, size := p.Page()
	f := svc.RepairFilter{
		Status:         p.QueryStrNonEmpty("status", schema.RepairStatusQuery),
		OrganizationID: p.QueryIntPtr("organization_id", "ge=1"),
		Keyword:        p.QueryStr("keyword", "max=255"),
		DateFrom:       p.QueryDate("date_from"),
		DateTo:         p.QueryDate("date_to"),
		Mine:           p.QueryBool("mine", false),
		Ascending:      p.QueryBool("sort_asc", false),
	}
	if err := p.Err(); err != nil {
		return err
	}
	items, total, err := svc.ListRepairs(c.DB, f, actorOf(c), page, size)
	if err != nil {
		return err
	}
	return c.OK(schema.NewPage(items, page, size, total))
}

func repairStats(c *web.Ctx) error {
	out, err := svc.RepairStats(c.DB)
	if err != nil {
		return err
	}
	return c.OK(out)
}

func getRepair(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("repair_id")
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.GetRead(c.DB, id, actorOf(c))
	if err != nil {
		return err
	}
	return c.OK(out)
}

func createRepair(c *web.Ctx) error {
	p := c.Params()
	data := schema.NewRepairCreate()
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.Create(c.DB, data, actorOf(c))
	if err != nil {
		return err
	}
	return c.Created(out)
}

func updateRepair(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("repair_id")
	var data schema.RepairUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.Update(c.DB, id, data, actorOf(c))
	if err != nil {
		return err
	}
	return c.OK(out)
}

func acceptRepair(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("repair_id")
	var data schema.RepairAcceptRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.Accept(c.DB, id, data, actorOf(c))
	if err != nil {
		return err
	}
	return c.OK(out)
}

func completeRepair(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("repair_id")
	var data schema.RepairCompleteRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.Complete(c.DB, id, data, actorOf(c))
	if err != nil {
		return err
	}
	return c.OK(out)
}

func verifyRepair(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("repair_id")
	var data schema.RepairVerifyRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.Verify(c.DB, id, data, actorOf(c))
	if err != nil {
		return err
	}
	return c.OK(out)
}

func cancelRepair(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("repair_id")
	var data schema.RepairCancelRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.Cancel(c.DB, id, data, actorOf(c))
	if err != nil {
		return err
	}
	return c.OK(out)
}
