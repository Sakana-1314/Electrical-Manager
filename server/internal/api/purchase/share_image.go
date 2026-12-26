package purchase

import (
	"fmt"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/material"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/purchaserequest"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/sharecard"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// materialShareImage GET /procurement/plans/{material_id}/share-image
func materialShareImage(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("material_id")
	if err := p.Err(); err != nil {
		return err
	}
	item, err := material.GetPurchase(c.DB, id)
	if err != nil {
		return err
	}
	if item.StatusValue() == domain.PlanStatusArchived && !isSystemAdmin(c) {
		return archivedForbidden()
	}
	read := material.PurchaseRead(item)
	lang := sharecard.ParseLang(c.GetHeader("Accept-Language"))
	var titleTags []sharecard.Tag
	if urgency := sharecard.Present(read.Urgency); urgency != "" {
		theme := sharecard.TagDefault
		if read.Urgency == "紧急" {
			theme = sharecard.TagWarning
		}
		titleTags = append(titleTags, sharecard.Tag{Text: urgency, Theme: theme})
	}
	card := sharecard.Card{
		Title:     read.Name,
		TitleTags: titleTags,
		Subtitle:  read.ModelSpec,
		Footer: []sharecard.FooterBlock{
			{Label: lang.Pick("需求日期", "Tanggal Permintaan"), Value: sharecard.DateLabel(read.PlanDate.String())},
			{Label: lang.Pick("计划数量", "Jumlah Rencana"), Value: read.PlannedQty.Normalized(), Unit: read.UnitName, Emphasis: true},
		},
	}
	data, err := sharecard.Render(card)
	if err != nil {
		return err
	}
	return c.Bytes(200, "image/png", data, sharecard.ResponseHeaders(fmt.Sprintf("purchase-plan-%d-share.png", id)))
}

// purchaseRecordShareImage GET /procurement/records/{line_id}/share-image
func purchaseRecordShareImage(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("line_id")
	if err := p.Err(); err != nil {
		return err
	}
	line, err := purchaserequest.GetPurchaseRecord(c.DB, id, false)
	if err != nil {
		return err
	}
	read := purchaserequest.PurchaseRecordRead(line)
	lang := sharecard.ParseLang(c.GetHeader("Accept-Language"))
	var titleTags []sharecard.Tag
	if status := sharecard.Present(read.Status); status != "" {
		theme := sharecard.TagDefault
		switch read.Status {
		case "已入库":
			theme = sharecard.TagSuccess
		case "部分入库":
			theme = sharecard.TagWarning
		case "已采购":
			theme = sharecard.TagPrimary
		}
		titleTags = append(titleTags, sharecard.Tag{Text: status, Theme: theme})
	}
	card := sharecard.Card{
		Title:     read.MaterialName,
		TitleTags: titleTags,
		Subtitle:  read.ModelSpec,
		Footer: []sharecard.FooterBlock{
			{Label: lang.Pick("需求日期", "Tanggal Permintaan"), Value: sharecard.DateLabel(read.PlanDate.String())},
			{Label: lang.Pick("申购数量", "Jumlah Pengadaan"), Value: read.PurchaseQty.Normalized(), Unit: read.UnitName, Emphasis: true},
		},
	}
	data, err := sharecard.Render(card)
	if err != nil {
		return err
	}
	return c.Bytes(200, "image/png", data, sharecard.ResponseHeaders(fmt.Sprintf("purchase-record-%d-share.png", id)))
}
