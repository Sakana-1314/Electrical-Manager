package work

import (
	"fmt"

	svc "github.com/Sakana-1314/Electrical-Manager/server/internal/service/work"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/sharecard"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// taskShareImage GET /work/tasks/{task_id}/share-image
func taskShareImage(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("task_id")
	if err := p.Err(); err != nil {
		return err
	}
	read, err := svc.GetTaskRead(c.DB, id)
	if err != nil {
		return err
	}
	lang := sharecard.ParseLang(c.GetHeader("Accept-Language"))
	progress := int(read.Progress)
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	statusLabel := lang.Pick("未完成", "Belum selesai")
	statusTheme := sharecard.TagWarning
	if progress >= 100 {
		statusLabel = lang.Pick("已完成", "Selesai")
		statusTheme = sharecard.TagSuccess
	}
	startLabel := ""
	if read.StartDate != nil {
		startLabel = sharecard.DateLabel(read.StartDate.String())
	}
	card := sharecard.Card{
		TopLine:  startLabel,
		Tags:     []sharecard.Tag{{Text: statusLabel, Theme: statusTheme}},
		Title:    read.Name,
		Footer:   []sharecard.FooterBlock{{Label: lang.Pick("完成度", "Kemajuan")}},
		Progress: &progress,
	}
	data, err := sharecard.Render(card)
	if err != nil {
		return err
	}
	return c.Bytes(200, "image/png", data, sharecard.ResponseHeaders(fmt.Sprintf("work-task-%d-share.png", id)))
}
