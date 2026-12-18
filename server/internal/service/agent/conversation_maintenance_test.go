package agent

import (
	"testing"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

func TestSecondsUntilConversationMaintenance(t *testing.T) {
	now := time.Date(2026, 9, 16, 0, 30, 0, 0, common.Shanghai)
	if got, want := SecondsUntilConversationMaintenance(now), 30*time.Minute; got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
	atOne := time.Date(2026, 9, 16, 1, 0, 0, 0, common.Shanghai)
	if got, want := SecondsUntilConversationMaintenance(atOne), 24*time.Hour; got != want {
		t.Fatalf("at 1am got %v, want %v", got, want)
	}
}
