// Package ledger 是台账管理接口：台账记录（台账表 / 台账浏览 / 详情）与分层标签（`/ledger`）。
//
// 权限：读取对所有登录用户开放；写操作需要 LedgerWriter（超级管理员 / 台账管理员）。
package ledger

import (
	"context"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/cache"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	svc "github.com/Sakana-1314/Electrical-Manager/server/internal/service/ledger"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

func Register(r *web.Router) {
	g := r.Group("/ledger")

	g.GET("/tags", listTags, auth.LedgerReader)
	g.POST("/tags", createTag, auth.LedgerWriter)
	g.PATCH("/tags/{tag_id}", updateTag, auth.LedgerWriter)
	g.DELETE("/tags/{tag_id}", deleteTag, auth.LedgerWriter)
	g.GET("/tag-options", tagOptions, auth.LedgerReader)

	g.GET("/tree", treeItems, auth.LedgerReader)
	g.GET("/items", listItems, auth.LedgerReader)
	g.GET("/items/{item_id}", getItem, auth.LedgerReader)
	g.GET("/items/{item_id}/share-image", itemShareImage, auth.LedgerReader)
	g.POST("/items", createItem, auth.LedgerWriter)
	g.PATCH("/items/{item_id}", updateItem, auth.LedgerWriter)
	g.DELETE("/items/{item_id}", deleteItem, auth.LedgerWriter)
}

// tagOptions 标签筛选候选值（平铺 id / 名称 / 完整层级路径），网页端与小程序共用。
func tagOptions(c *web.Ctx) error {
	out, err := svc.TagPathOptions(c.DB)
	if err != nil {
		return err
	}
	return c.OK(out)
}

// ===== 标签 =====

func listTags(c *web.Ctx) error {
	p := c.Params()
	keyword := p.QueryStr("keyword", "max=128")
	scope := p.QueryStr("scope", "oneof=orphan|tree")
	if err := p.Err(); err != nil {
		return err
	}
	keywordKey, scopeKey := "", ""
	if keyword != nil {
		keywordKey = *keyword
	}
	if scope != nil {
		scopeKey = *scope
	}
	out, err := cache.GetOrLoadVersioned(c.Std(),
		cache.Scope("ledger", "tags", "global", keywordKey, scopeKey),
		svc.TagsCacheVersionScope, 5*time.Minute,
		func(context.Context) ([]schema.LedgerTagRead, error) {
			return svc.ListTags(c.DB, keyword, scope)
		})
	if err != nil {
		return err
	}
	return c.OK(out)
}

func createTag(c *web.Ctx) error {
	p := c.Params()
	data := schema.NewLedgerTagCreate()
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.CreateTag(c.DB, data)
	if err != nil {
		return err
	}
	return c.Created(out)
}

func updateTag(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("tag_id")
	var data schema.LedgerTagUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.UpdateTag(c.DB, id, data)
	if err != nil {
		return err
	}
	return c.OK(out)
}

func deleteTag(c *web.Ctx) error {
	p := c.Params()
	ifMatch := p.IfMatch()
	id := p.PathInt("tag_id")
	if err := p.Err(); err != nil {
		return err
	}
	if err := svc.DeleteTag(c.DB, id, ifMatch); err != nil {
		return err
	}
	return c.NoContent()
}

// ===== 台账记录 =====

// treeItems 台账浏览左侧位置 / 设备混合树（位置分组 + 全部台账节点摘要）。
func treeItems(c *web.Ctx) error {
	out, err := svc.Tree(c.DB)
	if err != nil {
		return err
	}
	return c.OK(out)
}

func listItems(c *web.Ctx) error {
	p := c.Params()
	page, size := p.Page()
	keyword := p.QueryStr("keyword", "max=255")
	tagIDs := p.QueryStr("tag_ids", "max=500")
	nodeScope := p.QueryStrDefault("node_scope", "leaf", "oneof=leaf|parent|all")
	parentID := p.QueryStr("parent_id", "max=20,pattern=^(root|[1-9][0-9]*)$")
	location := p.QueryStrNonEmpty("location", "max=64")
	if err := p.Err(); err != nil {
		return err
	}
	items, total, err := svc.ListItemsFiltered(c.DB, keyword, tagIDs, &nodeScope, parentID, location, page, size)
	if err != nil {
		return err
	}
	return c.OK(schema.NewPage(items, page, size, total))
}

func getItem(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("item_id")
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.GetItemRead(c.DB, id)
	if err != nil {
		return err
	}
	return c.OK(out)
}

func createItem(c *web.Ctx) error {
	p := c.Params()
	data := schema.NewLedgerItemCreate()
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.CreateItem(c.DB, data)
	if err != nil {
		return err
	}
	return c.Created(out)
}

func updateItem(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("item_id")
	var data schema.LedgerItemUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	out, err := svc.UpdateItem(c.DB, id, data)
	if err != nil {
		return err
	}
	return c.OK(out)
}

func deleteItem(c *web.Ctx) error {
	p := c.Params()
	ifMatch := p.IfMatch()
	id := p.PathInt("item_id")
	if err := p.Err(); err != nil {
		return err
	}
	if err := svc.DeleteItem(c.DB, id, ifMatch); err != nil {
		return err
	}
	return c.NoContent()
}
