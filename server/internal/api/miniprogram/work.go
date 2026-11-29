// 工作管理的小程序薄适配：列表 / 详情 / 标签候选 / 图片上传，全部复用 internal/service/work，
// 不复制任何 SQL；与网页端同名接口的差异只有鉴权（小程序令牌）与图片上传路径。
package miniprogram

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/file"
	svc "github.com/Sakana-1314/Electrical-Manager/server/internal/service/work"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// workTasks 小程序任务列表：筛选参数与网页端 /work-tasks 完全一致。
func workTasks(c *web.Ctx) error {
	p := c.Params()
	page, size := p.Page()
	keyword := p.QueryStr("keyword", "max=255")
	tags := p.QueryStr("tags", "max=500")
	status := p.QueryStr("status", "max=64")
	if err := p.Err(); err != nil {
		return err
	}
	items, total, err := svc.ListTasks(c.DB, svc.TaskFilter{
		Keyword: keyword, Tags: svc.ParseTags(tags), Done: svc.ParseDoneFilter(status),
	}, page, size)
	if err != nil {
		return err
	}
	return c.OK(schema.NewPage(items, page, size, total))
}

// workTaskTags 项目内出现过的标签（去重升序）。
func workTaskTags(c *web.Ctx) error {
	p := c.Params()
	if err := p.Err(); err != nil {
		return err
	}
	tags, err := svc.ListTags(c.DB)
	if err != nil {
		return err
	}
	return c.OK(tags)
}

func workTaskDetail(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("task_id")
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.GetTaskRead(c.DB, id)
	if err != nil {
		return err
	}
	return c.OK(out)
}

func createWorkTask(c *web.Ctx) error {
	p := c.Params()
	data := schema.NewWorkTaskCreate()
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.CreateTask(c.DB, data)
	if err != nil {
		return err
	}
	return c.Created(out)
}

func updateWorkTask(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("task_id")
	var data schema.WorkTaskUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.UpdateTask(c.DB, id, data)
	if err != nil {
		return err
	}
	return c.OK(out)
}

func deleteWorkTask(c *web.Ctx) error {
	p := c.Params()
	ifMatch := p.IfMatch()
	id := p.PathInt("task_id")
	if err := p.Err(); err != nil {
		return err
	}
	if err := svc.DeleteTask(c.DB, id, ifMatch); err != nil {
		return err
	}
	return c.NoContent()
}

// uploadWorkImage 任务图片上传：与网页端（/files/images）、隐患共用同一套存储与去重规则。
func uploadWorkImage(c *web.Ctx) error {
	p := c.Params()
	fh := file.FormFile(c, p)
	if err := p.Err(); err != nil {
		return err
	}
	item, err := file.SaveUpload(c.DB, fh)
	if err != nil {
		return err
	}
	return c.Created(item)
}
