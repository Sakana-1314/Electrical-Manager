package agent

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/agent"
)

func TestWriteSSE(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if err := writeSSE(c.Writer, "delta", map[string]any{"text": "你好"}); err != nil {
		t.Fatal(err)
	}
	body := w.Body.String()
	if !strings.HasPrefix(body, "event: delta\ndata: ") || !strings.HasSuffix(body, "\n\n") {
		t.Fatalf("unexpected SSE body: %q", body)
	}
	var payload map[string]string
	data := strings.TrimSuffix(strings.TrimPrefix(body, "event: delta\ndata: "), "\n\n")
	if err := json.Unmarshal([]byte(data), &payload); err != nil || payload["text"] != "你好" {
		t.Fatalf("unexpected SSE data: %v %v", payload, err)
	}
}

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
