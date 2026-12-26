package huaxing

import (
	"fmt"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/huaxing"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/sharecard"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// shareImage GET /warehouse/huaxing-inventory/{id}/share-image
func shareImage(c *web.Ctx) error {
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
	lang := sharecard.ParseLang(c.GetHeader("Accept-Language"))
	title := sharecard.PresentPtr(it.Name)
	if title == "" {
		title = sharecard.PresentPtr(it.MaterialCode)
	}
	firstInbound := ""
	if it.FirstInboundDate != nil {
		firstInbound = sharecard.DateLabel(it.FirstInboundDate.String())
	}
	quantity := ""
	unit := ""
	if it.Quantity != nil {
		quantity = it.Quantity.Normalized()
		unit = sharecard.PresentPtr(it.UnitName)
	}
	card := sharecard.Card{
		Title:    title,
		Subtitle: sharecard.PresentPtr(it.ModelSpec),
		Footer: []sharecard.FooterBlock{
			{Label: lang.Pick("首次入库日期", "Tanggal Masuk"), Value: firstInbound},
			{Label: lang.Pick("数量", "Jumlah"), Value: quantity, Unit: unit, Emphasis: true},
		},
	}
	data, err := sharecard.Render(card)
	if err != nil {
		return err
	}
	return c.Bytes(200, "image/png", data, sharecard.ResponseHeaders(fmt.Sprintf("huaxing-inventory-%d-share.png", id)))
}
