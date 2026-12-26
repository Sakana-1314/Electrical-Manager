package ledger

import (
	"fmt"
	"strconv"

	svc "github.com/Sakana-1314/Electrical-Manager/server/internal/service/ledger"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/sharecard"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// itemShareImage GET /ledger/items/{item_id}/share-image
func itemShareImage(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("item_id")
	if err := p.Err(); err != nil {
		return err
	}
	read, err := svc.GetItemRead(c.DB, id)
	if err != nil {
		return err
	}
	lang := sharecard.ParseLang(c.GetHeader("Accept-Language"))
	card := sharecard.Card{
		Title:    read.Name,
		Subtitle: read.ModelSpec,
		Footer: []sharecard.FooterBlock{
			{Label: lang.Pick("子项号", "Nomor Subitem"), Value: sharecard.PresentPtr(read.SubitemNo)},
			{
				Label: lang.Pick("数量", "Jumlah"), Value: strconv.FormatInt(read.Quantity, 10),
				Unit: read.UnitName, Emphasis: true,
			},
		},
	}
	data, err := sharecard.Render(card)
	if err != nil {
		return err
	}
	return c.Bytes(200, "image/png", data, sharecard.ResponseHeaders(fmt.Sprintf("ledger-item-%d-share.png", id)))
}
