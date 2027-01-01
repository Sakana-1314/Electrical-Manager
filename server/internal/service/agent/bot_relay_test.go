package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/agent/wechatbot"
)

// 入站过滤只排除生成中的分段帧与机器人自己的消息；message_type 缺省 / 为 1 的消息都处理（与腾讯客户端一致）。
func TestAcceptBotMessage(t *testing.T) {
	binding := &model.AgentBotBinding{BotID: "bot@im.bot", ExternalUserID: "u@im.wechat"}
	cases := []struct {
		name string
		msg  wechatbot.Message
		want bool
	}{
		{"user text", wechatbot.Message{FromUserID: "u@im.wechat", MessageType: 1, MessageState: 2}, true},
		{"message_type omitted", wechatbot.Message{FromUserID: "u@im.wechat", MessageState: 2}, true},
		{"message_state new", wechatbot.Message{FromUserID: "u@im.wechat", MessageType: 1}, true},
		{"generating frame", wechatbot.Message{FromUserID: "u@im.wechat", MessageType: 1, MessageState: 1}, false},
		{"bot echo", wechatbot.Message{FromUserID: "u@im.wechat", MessageType: 2, MessageState: 2}, false},
		{"from bot id", wechatbot.Message{FromUserID: "bot@im.bot", MessageType: 1, MessageState: 2}, false},
		{"empty sender", wechatbot.Message{MessageType: 1, MessageState: 2}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := acceptBotMessage(binding, tc.msg); got != tc.want {
				t.Fatalf("acceptBotMessage = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBotMediaHintFor(t *testing.T) {
	if got := botMediaHintFor(wechatbot.Message{MediaKind: "image"}); got != botMediaHint {
		t.Fatalf("image hint = %q", got)
	}
	if got := botMediaHintFor(wechatbot.Message{MediaKind: "file", FileName: "清单.xlsx"}); got == botMediaHint || !strings.Contains(got, "清单.xlsx") || !strings.Contains(got, "暂时只能处理文字消息") {
		t.Fatalf("file hint = %q", got)
	}
	if got := botMediaHintFor(wechatbot.Message{MediaKind: "video"}); got == botMediaHint || !strings.Contains(got, "暂时只能处理文字消息") {
		t.Fatalf("video hint = %q", got)
	}
	if got := botMediaHintFor(wechatbot.Message{MediaKind: "file"}); got != botMediaHint {
		t.Fatalf("file without name hint = %q", got)
	}
}

// sendBotReply：没有 context_token 不发送；回复先折成纯文本再分片。
func TestSendBotReplyConvertsMarkdownAndRequiresContextToken(t *testing.T) {
	var mu sync.Mutex
	var sent []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			Msg struct {
				ContextToken string `json:"context_token"`
				ItemList     []struct {
					TextItem struct {
						Text string `json:"text"`
					} `json:"text_item"`
				} `json:"item_list"`
			} `json:"msg"`
		}
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		sent = append(sent, body.Msg.ContextToken+"|"+body.Msg.ItemList[0].TextItem.Text)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ret":0,"message_id":"1"}`))
	}))
	t.Cleanup(server.Close)
	wechatbot.SetTestBaseURL(server.URL)
	t.Cleanup(func() { wechatbot.SetTestBaseURL("") })
	client := wechatbot.New("token", "", "3.0.0")

	sendBotReply(context.Background(), client, wechatbot.Message{FromUserID: "u", ID: "1"}, "**无令牌**")
	if len(sent) != 0 {
		t.Fatalf("缺少 context_token 不应发送：%v", sent)
	}

	sendBotReply(context.Background(), client, wechatbot.Message{FromUserID: "u", ID: "2", ContextToken: "ctx"},
		"**加粗** 与 [链接](https://example.com/a_b)\n| 列 |\n| --- |")
	if len(sent) != 1 {
		t.Fatalf("sent = %v", sent)
	}
	if want := "ctx|加粗 与 链接\nhttps://example.com/a_b\n列"; sent[0] != want {
		t.Fatalf("sent = %q, want %q", sent[0], want)
	}
}

// typing ticket：成功后复用缓存，不重复请求 getconfig；被取消的请求不算失败。
func TestTypingTicketsCache(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		_, _ = w.Write([]byte(`{"ret":0,"typing_ticket":"ticket"}`))
	}))
	t.Cleanup(server.Close)
	wechatbot.SetTestBaseURL(server.URL)
	t.Cleanup(func() { wechatbot.SetTestBaseURL("") })
	client := wechatbot.New("token", "", "3.0.0")
	tickets := &typingTickets{entries: map[string]*typingTicketEntry{}}

	// 请求进行中被取消（回合已结束）：服务端收到了请求，但客户端不算失败、也不记退避。
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	if got := tickets.get(ctx, client, "u", "ctx"); got != "" {
		t.Fatalf("cancelled fetch should not yield ticket: %q", got)
	}
	mu.Lock()
	first := calls
	mu.Unlock()
	if first != 1 {
		t.Fatalf("getconfig calls = %d", first)
	}
	if got := tickets.get(context.Background(), client, "u", "ctx"); got != "ticket" {
		t.Fatalf("ticket = %q", got)
	}
	for i := 0; i < 3; i++ {
		if got := tickets.get(context.Background(), client, "u", "ctx"); got != "ticket" {
			t.Fatalf("cached ticket = %q", got)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 2 {
		t.Fatalf("getconfig should be called once per success + once per cancelled attempt, got %d", calls)
	}
}
