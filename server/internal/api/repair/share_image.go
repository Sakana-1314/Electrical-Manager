package repair

import (
	"fmt"
	"strings"

	svc "github.com/Sakana-1314/Electrical-Manager/server/internal/service/repair"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/sharecard"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// repairShareImage GET /repairs/{repair_id}/share-image
func repairShareImage(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("repair_id")
	if err := p.Err(); err != nil {
		return err
	}
	read, err := svc.GetRead(c.DB, id, actorOf(c))
	if err != nil {
		return err
	}
	lang := sharecard.ParseLang(c.GetHeader("Accept-Language"))
	statusLabel := read.Status
	statusTheme := sharecard.TagDefault
	switch read.Status {
	case "待接单":
		statusLabel = lang.Pick("待接单", "Menunggu diterima")
		statusTheme = sharecard.TagWarning
	case "维修中":
		statusLabel = lang.Pick("维修中", "Dalam perbaikan")
		statusTheme = sharecard.TagPrimary
	case "待验收":
		statusLabel = lang.Pick("待验收", "Menunggu penerimaan")
		statusTheme = sharecard.TagWarning
	case "已关闭":
		statusLabel = lang.Pick("已关闭", "Ditutup")
		statusTheme = sharecard.TagSuccess
	case "已取消":
		statusLabel = lang.Pick("已取消", "Dibatalkan")
		statusTheme = sharecard.TagDefault
	}
	noteParts := make([]string, 0, 2)
	if org := sharecard.Present(read.OrganizationName); org != "" {
		noteParts = append(noteParts, org)
	}
	if reported := sharecard.FormatDateTime(read.ReportedAt.Time); reported != "" {
		noteParts = append(noteParts, reported)
	}
	card := sharecard.Card{
		TopLine: read.OrderNo,
		Tags:    []sharecard.Tag{{Text: statusLabel, Theme: statusTheme}},
		Title:   read.EquipmentName,
		Note:    strings.Join(noteParts, " · "),
	}
	data, err := sharecard.Render(card)
	if err != nil {
		return err
	}
	return c.Bytes(200, "image/png", data, sharecard.ResponseHeaders(fmt.Sprintf("repair-%d-share.png", id)))
}
