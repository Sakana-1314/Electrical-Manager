package events

import (
	"testing"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
)

func TestRetryDelaySchedule(t *testing.T) {
	want := []time.Duration{
		1 * time.Minute,
		5 * time.Minute,
		15 * time.Minute,
		60 * time.Minute,
		180 * time.Minute,
	}
	for attempt := int64(1); attempt <= int64(len(want)); attempt++ {
		delay, ok := retryDelay(attempt)
		if !ok || delay != want[attempt-1] {
			t.Fatalf("attempt %d delay = %v ok=%v, want %v", attempt, delay, ok, want[attempt-1])
		}
	}
	if _, ok := retryDelay(int64(len(want) + 1)); ok {
		t.Fatal("第 6 次尝试失败后不应再安排重试")
	}
}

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
