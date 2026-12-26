package codelib

import (
	"fmt"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/codelib"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/sharecard"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// shareImage GET /procurement/material-codes/{id}/share-image
func shareImage(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("id")
	if err := p.Err(); err != nil {
		return err
	}
	it, err := codelib.GetByID(c.DB, id)
	if err != nil {
		return err
	}
	if it == nil {
		return apperr.NotFound("物料编码")
	}
	lang := sharecard.ParseLang(c.GetHeader("Accept-Language"))
	title := sharecard.PresentPtr(it.Name)
	if title == "" {
		title = it.MaterialCode
	}
	card := sharecard.Card{
		Title:    title,
		Subtitle: sharecard.PresentPtr(it.ModelSpec),
		Footer: []sharecard.FooterBlock{{
			Label: lang.Pick("物料编码", "Kode Material"), Value: it.MaterialCode,
		}},
	}
	data, err := sharecard.Render(card)
	if err != nil {
		return err
	}
	return c.Bytes(200, "image/png", data, sharecard.ResponseHeaders(fmt.Sprintf("material-code-%d-share.png", id)))
}
