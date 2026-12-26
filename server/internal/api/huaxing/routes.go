// Package huaxing 是华星库存接口（`/warehouse/huaxing-inventory`）。
package huaxing

import (
	"net/http"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/excelexport"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/huaxing"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/importjob"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// Register 注册本模块路由。
func Register(r *web.Router) {
	g := r.Group("/warehouse/huaxing-inventory")
	g.GET("", list, auth.HuaxingReader)
	g.GET("/filter-options", filterOptions, auth.HuaxingReader)
	// 导入由 huaxing:write 发起；导入任务状态对导入者与查看者都可见。
	g.GET("/last-import", lastImport, auth.RequireAnyPermission(domain.PermHuaxingRead, domain.PermHuaxingWrite))
	// 微信小程序数据周期性更新：token 需登录且有 huaxing:read；数据下载地址凭 token 匿名读取。
	g.GET("/periodic-token", periodicToken, auth.HuaxingReader)
	g.GET("/periodic-feed", periodicFeed)
	g.POST("/import", importInventory, auth.HuaxingWriter)
	g.POST("/export-batch-query", exportBatchQuery, auth.HuaxingReader)
	// 任务轮询需同时放行查看者与导入者。
	g.GET("/import-jobs/{job_id}", getImportJob, auth.RequireAnyPermission(domain.PermHuaxingRead, domain.PermHuaxingWrite))
	g.GET("/{id}", detail, auth.HuaxingReader)
}

// periodicToken 签发微信小程序周期性更新令牌（小程序登录后调用 wx.setBackgroundFetchToken 保存）。
func periodicToken(c *web.Ctx) error {
	token, expiresAt := huaxing.CreatePeriodicToken(c.UserID, time.Now())
	return c.OK(schema.HuaXingPeriodicToken{Token: token, ExpiresAt: jtype.NewUTC(expiresAt)})
}

// periodicFeed 微信客户端周期性拉取的数据下载地址：无登录态，凭 token 查询参数校验合法性。
func periodicFeed(c *web.Ctx) error {
	p := c.Params()
	token := p.QueryStr("token", "max=1024")
	if err := p.Err(); err != nil {
		return err
	}
	if token == nil || !huaxing.ValidatePeriodicToken(*token, time.Now()) {
		return apperr.New("INVALID_TOKEN", "周期性更新令牌无效或已过期").WithStatus(401)
	}
	body, err := huaxing.BuildPeriodicFeed(c.DB)
	if err != nil {
		return err
	}
	// 响应体是自定义紧凑 JSON（版本 1），小程序端按 utils/huaxing.js 解码。
	return c.Bytes(http.StatusOK, "application/json", body, map[string]string{"Cache-Control": "no-store"})
}

// detail 华星库存详情（网页端与小程序详情共用）。
func detail(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("id")
	if err := p.Err(); err != nil {
		return err
	}
	it, err := huaxing.GetByID(c.DB, id)
	if err != nil {
		return err
	}
	if it == nil {
		return apperr.NotFound("华星库存")
	}
	return c.OK(schema.HuaXingInventoryRead{
		ID: it.ID, FirstInboundDate: it.FirstInboundDate, Warehouse: it.Warehouse, MaterialCode: it.MaterialCode,
		Name: it.Name, ModelSpec: it.ModelSpec, Quantity: it.Quantity, UnitName: it.UnitName,
		Purchaser: it.Purchaser, PurchaseDepartment: it.PurchaseDepartment, SubitemNoName: it.SubitemNoName,
	})
}

func list(c *web.Ctx) error {
	p := c.Params()
	page, size := p.Page()
	params := huaxing.SearchParams{
		Keyword:            p.QueryStr("keyword", "max=255"),
		MaterialCode:       p.QueryStr("material_code", "max=64"),
		Name:               p.QueryStr("name", "max=255"),
		ModelSpec:          p.QueryStr("model_spec", "max=255"),
		PurchaseDepartment: p.QueryStr("purchase_department", "max=128"),
		Purchaser:          p.QueryStr("purchaser", "max=128"),
		DateFrom:           p.QueryDate("date_from"),
		DateTo:             p.QueryDate("date_to"),
		Page:               page,
		PageSize:           size,
	}
	if err := p.Err(); err != nil {
		return err
	}
	items, total, err := huaxing.Search(c.DB, params)
	if err != nil {
		return err
	}
	return c.OK(schema.NewPage(items, page, size, total))
}

// exportBatchQuery 导出勾选行的批量查询表：单列 xlsx，首行「物料编码」，其后每行一个编码。
func exportBatchQuery(c *web.Ctx) error {
	p := c.Params()
	var data schema.HuaXingInventoryExportRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	codes, err := huaxing.MaterialCodesByIDs(c.DB, data.IDs)
	if err != nil {
		return err
	}
	content, filename, err := excelexport.RenderSingleColumnExcel("批量查询表", "物料编码", codes, "批量查询表")
	if err != nil {
		return err
	}
	return excelexport.ExcelResponse(c, content, filename)
}

func filterOptions(c *web.Ctx) error {
	departments, purchasers, err := huaxing.ListFilterOptions(c.DB)
	if err != nil {
		return err
	}
	return c.OK(schema.HuaXingFilterOptions{PurchaseDepartments: departments, Purchasers: purchasers})
}

func lastImport(c *web.Ctx) error {
	out, err := importjob.LastImportRead(c.DB, huaxing.JobType)
	if err != nil {
		return err
	}
	return c.OK(out)
}

func importInventory(c *web.Ctx) error {
	p := c.Params()
	fh := importjob.UploadFile(c, p)
	if err := p.Err(); err != nil {
		return err
	}
	job, err := importjob.Submit(c.DB, fh, huaxing.JobType, huaxing.MaxImportBytes, huaxing.ProcessImportFile)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusAccepted, job)
}

func getImportJob(c *web.Ctx) error {
	p := c.Params()
	id := importjob.PathJobID(p, c)
	if err := p.Err(); err != nil {
		return err
	}
	job, err := importjob.GetImportJob(c.DB, huaxing.JobType, id)
	if err != nil {
		return err
	}
	return c.OK(job)
}
