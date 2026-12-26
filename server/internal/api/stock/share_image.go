package stock

import (
	"fmt"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/inventory"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/material"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/sharecard"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// materialShareImage GET /warehouse/materials/{material_id}/share-image
func materialShareImage(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("material_id")
	if err := p.Err(); err != nil {
		return err
	}
	item, err := material.GetStock(c.DB, id)
	if err != nil {
		return err
	}
	used, err := material.StockIDsWithOperations(c.DB, []int64{id})
	if err != nil {
		return err
	}
	read := material.StockRead(item, used[id])
	lang := sharecard.ParseLang(c.GetHeader("Accept-Language"))
	name := read.Name
	if lang == sharecard.LangID {
		if read.NameID != nil && strings.TrimSpace(*read.NameID) != "" {
			name = strings.TrimSpace(*read.NameID)
		}
	} else if read.Alias != nil && strings.TrimSpace(*read.Alias) != "" {
		name = read.Name + "（" + strings.TrimSpace(*read.Alias) + "）"
	}
	statusLabel := lang.Pick("库存正常", "Stok Normal")
	statusTheme := sharecard.TagSuccess
	switch read.StockStatus {
	case domain.MiniProgramStockOutOfStock:
		statusLabel = lang.Pick("无库存", "Stok Habis")
		statusTheme = sharecard.TagDanger
	case domain.MiniProgramStockLow:
		statusLabel = lang.Pick("低库存", "Stok Rendah")
		statusTheme = sharecard.TagWarning
	}
	note := ""
	if read.ReplenishmentPolicy != nil && read.ReplenishmentPolicy.Enabled {
		note = strings.TrimSpace(fmt.Sprintf(
			lang.Pick("最低库存 %s %s", "Stok minimum %s %s"),
			read.ReplenishmentPolicy.MinimumQty.Normalized(), read.UnitName,
		))
	}
	card := sharecard.Card{
		Title:     name,
		TitleTags: []sharecard.Tag{{Text: statusLabel, Theme: statusTheme}},
		Subtitle:  read.ModelSpec,
		Note:      note,
		Footer: []sharecard.FooterBlock{{
			Label: lang.Pick("当前库存", "Stok Saat Ini"), Value: read.CurrentQty.Normalized(),
			Unit: read.UnitName, Emphasis: true,
		}},
	}
	return writeShareImage(c, card, fmt.Sprintf("material-%d-share.png", id))
}

// operationShareImage GET /warehouse/inventory/operations/{operation_id}/share-image
func operationShareImage(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("operation_id")
	if err := p.Err(); err != nil {
		return err
	}
	op, err := inventory.GetOperation(c.DB, id, false)
	if err != nil {
		return err
	}
	read := inventory.OperationRead(op)
	lang := sharecard.ParseLang(c.GetHeader("Accept-Language"))
	tags := make([]sharecard.Tag, 0, 3)
	if read.ReversalOfID != nil {
		tags = append(tags, sharecard.Tag{Text: lang.Pick("冲销流水", "Operasi Pembatalan"), Theme: sharecard.TagPrimary})
	}
	if read.IsReversed {
		tags = append(tags, sharecard.Tag{Text: lang.Pick("已冲销", "Dibatalkan"), Theme: sharecard.TagDefault})
	}
	if read.OperationType == domain.OperationInbound {
		tags = append(tags, sharecard.Tag{Text: lang.Pick("入库", "Masuk"), Theme: sharecard.TagSuccess})
	} else {
		tags = append(tags, sharecard.Tag{Text: lang.Pick("出库", "Keluar"), Theme: sharecard.TagWarning})
	}
	operator := sharecard.PresentPtr(read.MiniProgramUserName)
	if operator == "" {
		operator = sharecard.PresentPtr(read.ReceiverName)
	}
	card := sharecard.Card{
		TopLine:  sharecard.FormatDateTime(read.OccurredAt.Time),
		Tags:     tags,
		Title:    read.OperationNo,
		Subtitle: sharecard.Present(read.BusinessReason),
		Footer: []sharecard.FooterBlock{
			{Label: lang.Pick("操作人", "Operator"), Value: operator},
			{Label: lang.Pick("物资明细", "Rincian Material"), Value: sharecard.CountLabel(lang, len(read.Lines))},
		},
	}
	return writeShareImage(c, card, fmt.Sprintf("operation-%d-share.png", id))
}

func writeShareImage(c *web.Ctx, card sharecard.Card, filename string) error {
	data, err := sharecard.Render(card)
	if err != nil {
		return err
	}
	return c.Bytes(200, "image/png", data, sharecard.ResponseHeaders(filename))
}
