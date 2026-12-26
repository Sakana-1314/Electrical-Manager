package hazard

import (
	"fmt"
	"strings"

	svc "github.com/Sakana-1314/Electrical-Manager/server/internal/service/hazard"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/sharecard"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// hazardShareImage GET /hazards/{hazard_id}/share-image
func hazardShareImage(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("hazard_id")
	if err := p.Err(); err != nil {
		return err
	}
	read, err := svc.GetHazardRead(c.DB, id)
	if err != nil {
		return err
	}
	lang := sharecard.ParseLang(c.GetHeader("Accept-Language"))
	today := svc.BusinessToday()
	overdue := read.Status != "已整改" && read.DueDate.String() < today.String()
	tags := make([]sharecard.Tag, 0, 2)
	if overdue {
		tags = append(tags, sharecard.Tag{Text: lang.Pick("逾期", "Terlambat"), Theme: sharecard.TagDanger})
	}
	statusTheme := sharecard.TagDefault
	switch read.Status {
	case "待整改":
		statusTheme = sharecard.TagWarning
	case "整改受阻":
		statusTheme = sharecard.TagDanger
	case "已整改":
		statusTheme = sharecard.TagSuccess
	}
	if status := sharecard.Present(read.Status); status != "" {
		tags = append(tags, sharecard.Tag{Text: status, Theme: statusTheme})
	}
	levelTheme := sharecard.TagPrimary
	if read.Level == "重大隐患" {
		levelTheme = sharecard.TagDanger
	}
	var metaTags []sharecard.Tag
	if level := sharecard.Present(read.Level); level != "" {
		metaTags = append(metaTags, sharecard.Tag{Text: level, Theme: levelTheme})
	}
	parts := make([]string, 0, 2)
	if major := sharecard.Present(read.Major); major != "" {
		parts = append(parts, major)
	}
	if minor := sharecard.Present(read.Minor); minor != "" {
		parts = append(parts, minor)
	}
	card := sharecard.Card{
		TopLine:       sharecard.DateLabel(read.InspectionDate.String()),
		Tags:          tags,
		Title:         read.Description,
		TitleMaxLines: 4,
		MetaTags:      metaTags,
		MetaNote:      strings.Join(parts, " / "),
	}
	data, err := sharecard.Render(card)
	if err != nil {
		return err
	}
	return c.Bytes(200, "image/png", data, sharecard.ResponseHeaders(fmt.Sprintf("hazard-%d-share.png", id)))
}
