package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/agent"
)

func TestTraceEntries(t *testing.T) {
	raw, _ := json.Marshal([]agent.MessageTraceEntry{{Name: "purchase_search_plans", Title: "按阶段查询申购计划", Status: "done", DurationMS: 12}})
	entries := traceEntries(jtype.JSON(raw))
	if len(entries) != 1 || entries[0].Name != "purchase_search_plans" || entries[0].DurationMS != 12 {
		t.Fatalf("unexpected entries: %+v", entries)
	}
	if got := traceEntries(jtype.JSON("not-json")); len(got) != 0 {
		t.Fatalf("invalid trace should be empty: %+v", got)
	}
}

func TestTraceEntriesStripLegacyToolErrors(t *testing.T) {
	raw, _ := json.Marshal([]map[string]any{{
		"name": "ledger_get_item", "title": "查看台账详情", "status": "error",
		"error": "参数校验失败：ref 无效",
	}})
	entries := traceEntries(jtype.JSON(raw))
	if len(entries) != 1 || entries[0].Status != "error" {
		t.Fatalf("unexpected entries: %+v", entries)
	}
	data, _ := json.Marshal(entries)
	if strings.Contains(string(data), "参数校验失败") {
		t.Fatalf("trace response must not expose raw tool errors: %s", data)
	}
}
