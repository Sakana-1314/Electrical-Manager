package events

import (
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
)

func TestEventCatalogMatchesWebhookEnum(t *testing.T) {
	seen := map[string]bool{}
	for _, def := range domain.EventCatalog {
		if def.Key == "" || def.Label == "" || def.Module == "" || def.Description == "" {
			t.Errorf("事件目录项字段不完整：%+v", def)
		}
		if seen[def.Key] {
			t.Errorf("事件目录重复登记 %s", def.Key)
		}
		seen[def.Key] = true
		if name := domain.WebhookEventType.ToDB(def.Key); name == "" {
			t.Errorf("事件 %s 没有对应的 webhook 枚举名，dispatcher 无法写 webhook_delivery", def.Key)
		}
	}
	if !IsCatalogEvent(domain.EventPurchasePlanCreated) || IsCatalogEvent("not.an.event") {
		t.Fatal("IsCatalogEvent 判定不正确")
	}
}
