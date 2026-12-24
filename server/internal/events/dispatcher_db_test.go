package events

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

// TestDispatcherLeaseAndCleanupDB 需要一个按 init.sql 建好的 PostgreSQL 库：
// EM_TEST_DATABASE_URL=postgresql://postgres@127.0.0.1:5432/em_go_test go test ./internal/events/
func TestDispatcherLeaseAndCleanupDB(t *testing.T) {
	url := os.Getenv("EM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("EM_TEST_DATABASE_URL 未设置")
	}
	config.S.DatabaseURL = url
	dsn, err := config.S.PostgresDSN()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Open(dsn); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cleanup := func() {
		s := db.SystemSession(ctx)
		defer s.Close()
		if _, err := s.Exec("TRUNCATE TABLE domain_event RESTART IDENTITY"); err != nil {
			t.Fatal(err)
		}
		if err := s.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	cleanup()
	defer cleanup()

	now := common.UTCNow()
	insert := func(eventID, status string, attempts int, updatedAt time.Time) {
		s := db.SystemSession(ctx)
		defer s.Close()
		if _, err := s.Insert(
			"INSERT INTO domain_event (event_id, event_type, payload, status, attempts, next_retry_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			eventID, domain.EventStockInboundCreated, "{}", status, attempts, now, updatedAt, updatedAt,
		); err != nil {
			t.Fatal(err)
		}
		if err := s.Commit(); err != nil {
			t.Fatal(err)
		}
	}

	// 超过租约的 PROCESSING 行：应能被重新认领，attempts 再加一。
	insert("evt-stale-processing", StatusProcessing, 1, now.Add(-processingLease-time.Minute))
	claimed, err := claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if claimed == nil || claimed.EventID != "evt-stale-processing" || claimed.Attempts != 2 {
		t.Fatalf("claim stale processing = %+v", claimed)
	}
	// 刚认领的行仍在租约内，不应被再次认领。
	if again, err := claim(ctx); err != nil || again != nil {
		t.Fatalf("claim leased row = %+v, %v", again, err)
	}

	// 终态事件按保留期清理：30 天前的删除，近期的保留。
	insert("evt-old-done", StatusDone, 1, now.AddDate(0, 0, -(RetentionDays+1)))
	insert("evt-old-failed", StatusFailed, 1, now.AddDate(0, 0, -(RetentionDays+1)))
	insert("evt-recent-done", StatusDone, 1, now.AddDate(0, 0, -1))
	purged, err := CleanupFinishedEvents(ctx, RetentionDays)
	if err != nil {
		t.Fatal(err)
	}
	if purged != 2 {
		t.Fatalf("purged = %d, want 2", purged)
	}
	s := db.SystemSession(ctx)
	defer s.Close()
	var remaining []string
	if err := s.Select(&remaining, "SELECT event_id FROM domain_event ORDER BY event_id"); err != nil {
		t.Fatal(err)
	}
	want := []string{"evt-recent-done", "evt-stale-processing"}
	if len(remaining) != len(want) || remaining[0] != want[0] || remaining[1] != want[1] {
		t.Fatalf("remaining = %v, want %v", remaining, want)
	}
}
