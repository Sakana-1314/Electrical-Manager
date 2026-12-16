package system

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/pushchannel"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/webhook"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// registerPushChannels 管理端自定义推送渠道（钉钉 / 飞书 WebHook）。
func registerPushChannels(r *web.Router) {
	g := r.Group("/system/push-channels", auth.SystemAdmin)
	g.GET("", listPushChannels)
	g.POST("", createPushChannel)
	g.PATCH("/{channel_id}", updatePushChannel)
	g.DELETE("/{channel_id}", deletePushChannel)
	g.POST("/{channel_id}/test", testPushChannel)
	r.GET("/system/push-events", pushEvents, auth.SystemAdmin)
}

func listPushChannels(c *web.Ctx) error {
	items, err := pushchannel.List(c.DB)
	if err != nil {
		return err
	}
	return c.OK(items)
}

func createPushChannel(c *web.Ctx) error {
	p := c.Params()
	var data schema.PushChannelCreate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	item, err := pushchannel.Create(c.DB, data)
	if err != nil {
		return err
	}
	return c.Created(item)
}

func updatePushChannel(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("channel_id")
	var data schema.PushChannelUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	item, err := pushchannel.Update(c.DB, id, data)
	if err != nil {
		return err
	}
	return c.OK(item)
}

func deletePushChannel(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("channel_id")
	if err := p.Err(); err != nil {
		return err
	}
	if err := pushchannel.Delete(c.DB, id); err != nil {
		return err
	}
	return c.NoContent()
}

func testPushChannel(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("channel_id")
	if err := p.Err(); err != nil {
		return err
	}
	read, err := pushchannel.Get(c.DB, id)
	if err != nil {
		return err
	}
	status, excerpt, err := webhook.SendTest(read.Platform, read.WebhookURL, read.Secret)
	if err != nil {
		return apperr.New("PUSH_TEST_FAILED", "测试推送失败："+err.Error()).WithStatus(502)
	}
	return c.OK(schema.PushChannelTestRead{StatusCode: status, ResponseExcerpt: excerpt})
}

func pushEvents(c *web.Ctx) error {
	return c.OK(pushchannel.EventOptions())
}
