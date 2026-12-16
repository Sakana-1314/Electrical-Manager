package agent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
)

func withTestLLM(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handler)
	old := config.S.AgentLLM
	config.S.AgentLLM = config.AgentLLMConfig{Enabled: true, BaseURL: srv.URL, APIKey: "test-key", Model: "test-model"}
	t.Cleanup(func() {
		config.S.AgentLLM = old
		srv.Close()
	})
	return srv
}

func TestStreamLLMParsesTextAndToolCalls(t *testing.T) {
	withTestLLM(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("missing auth header")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			`{"choices":[{"delta":{"content":"正在查询"},"finish_reason":null}]}`,
			`{"choices":[{"delta":{"content":"。"},"finish_reason":null}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"search_purchase_plans","arguments":"{\"keyword\":"}}]},"finish_reason":null}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"保险丝\"}"}}]},"finish_reason":"tool_calls"}]}`,
		}
		for _, c := range chunks {
			fmt.Fprintf(w, "data: %s\n\n", c)
			if flusher != nil {
				flusher.Flush()
			}
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	var deltas []string
	res, err := streamLLM(context.Background(), []llmMessage{{Role: "user", Content: "查保险丝"}}, ListTools(), func(s string) {
		deltas = append(deltas, s)
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "正在查询。" {
		t.Fatalf("content = %q", res.Content)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].ID != "call_1" || res.ToolCalls[0].Function.Name != "search_purchase_plans" {
		t.Fatalf("tool calls = %+v", res.ToolCalls)
	}
	if res.ToolCalls[0].Function.Arguments != `{"keyword":"保险丝"}` {
		t.Fatalf("arguments = %q", res.ToolCalls[0].Function.Arguments)
	}
	if strings.Join(deltas, "") != "正在查询。" {
		t.Fatalf("deltas = %v", deltas)
	}
}

func TestStreamLLMReportsUpstreamError(t *testing.T) {
	withTestLLM(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"bad key"}}`)
	})
	_, err := streamLLM(context.Background(), []llmMessage{{Role: "user", Content: "x"}}, ListTools(), nil)
	if err == nil || !strings.Contains(err.Error(), "bad key") {
		t.Fatalf("expected upstream error, got %v", err)
	}
}
