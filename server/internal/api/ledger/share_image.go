package ledger

import (
	"fmt"
	"strconv"
	"strings"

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
	topLine := ""
	if read.Parent != nil {
		parent := strings.TrimSpace(read.Parent.Name)
		if spec := strings.TrimSpace(read.Parent.ModelSpec); spec != "" {
			if parent != "" {
				parent += " "
			}
			parent += spec
		}
		if parent != "" {
			topLine = lang.Pick("所属台账：", "Buku besar induk: ") + parent
		}
	}
	noteParts := []string{}
	if maker := sharecard.PresentPtr(read.Maker); maker != "" {
		noteParts = append(noteParts, lang.Pick("制作人：", "Pembuat: ")+maker)
	}
	if reviewer := sharecard.PresentPtr(read.Reviewer); reviewer != "" {
		noteParts = append(noteParts, lang.Pick("审核人：", "Peninjau: ")+reviewer)
	}
	card := sharecard.Card{
		TopLine:  topLine,
		Title:    read.Name,
		Subtitle: read.ModelSpec,
		Note:     strings.Join(noteParts, "    "),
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
