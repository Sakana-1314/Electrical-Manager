package wechatbot

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type captured struct {
	Method string
	Path   string
	Query  map[string]string
	Header http.Header
	Body   map[string]any
}

func stubServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string)) (*httptest.Server, *captured) {
	t.Helper()
	got := &captured{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.Method = r.Method
		got.Path = r.URL.Path
		got.Query = map[string]string{}
		for key := range r.URL.Query() {
			got.Query[key] = r.URL.Query().Get(key)
		}
		got.Header = r.Header.Clone()
		got.Body = nil
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			_ = json.Unmarshal(raw, &got.Body)
		}
		status, body := handler(w, r, got.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server, got
}

// 扫码相关请求形状与参考 SDK 一致：get_bot_qrcode 不带 base_info 与令牌。
func TestQRCodeRequestShape(t *testing.T) {
	server, got := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0,"qrcode":"qr-token","qrcode_img_content":"https://liteapp.weixin.qq.com/q/x"}`
	})
	client := New("", server.URL, "3.0.0")
	code, err := client.GetBotQRCode(context.Background(), []string{"old-token", " "})
	if err != nil {
		t.Fatal(err)
	}
	if code.Code != "qr-token" || code.ContentURL != "https://liteapp.weixin.qq.com/q/x" {
		t.Fatalf("unexpected qrcode: %+v", code)
	}
	if got.Method != http.MethodPost || got.Path != "/ilink/bot/get_bot_qrcode" || got.Query["bot_type"] != "3" {
		t.Fatalf("unexpected request: %s %s %v", got.Method, got.Path, got.Query)
	}
	if auth := got.Header.Get("Authorization"); auth != "" {
		t.Fatalf("get_bot_qrcode 不应带 Authorization，实际 %q", auth)
	}
	tokens, _ := got.Body["local_token_list"].([]any)
	if len(tokens) != 1 || tokens[0] != "old-token" {
		t.Fatalf("local_token_list = %v", got.Body["local_token_list"])
	}
	if _, ok := got.Body["base_info"]; ok {
		t.Fatalf("get_bot_qrcode 不应带 base_info：%v", got.Body)
	}
	if got.Header.Get("AuthorizationType") != "ilink_bot_token" || got.Header.Get("X-WECHAT-UIN") == "" {
		t.Fatalf("POST 应带 AuthorizationType / X-WECHAT-UIN：%v", got.Header)
	}
}

// confirmed 时凭证在响应顶层（与参考 SDK / 腾讯客户端一致），不再依赖嵌套的 credentials。
func TestQRCodeStatusTopLevelCredentials(t *testing.T) {
	server, got := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0,"status":"confirmed","baseurl":"https://ilinkai.weixin.qq.com","bot_token":"t","ilink_bot_id":"b@im.bot","ilink_user_id":"u@im.wechat"}`
	})
	client := New("", server.URL, "3.0.0")
	status, err := client.GetQRCodeStatus(context.Background(), "qr-token", "1234")
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != QRStatusConfirmed || status.Credentials == nil {
		t.Fatalf("unexpected status: %+v", status)
	}
	if status.Credentials.BotToken != "t" || status.Credentials.BotID != "b@im.bot" || status.Credentials.UserID != "u@im.wechat" {
		t.Fatalf("credentials = %+v", status.Credentials)
	}
	if status.BaseURL != "https://ilinkai.weixin.qq.com" || status.RedirectHost != "" {
		t.Fatalf("unexpected status fields: %+v", status)
	}
	if got.Method != http.MethodGet || got.Query["qrcode"] != "qr-token" || got.Query["verify_code"] != "1234" {
		t.Fatalf("unexpected request: %s %v", got.Method, got.Query)
	}
	// GET 只带公共应用头
	if got.Header.Get("AuthorizationType") != "" || got.Header.Get("X-WECHAT-UIN") != "" || got.Header.Get("Authorization") != "" {
		t.Fatalf("GET 不应带 POST 头：%v", got.Header)
	}
	if got.Header.Get("iLink-App-Id") != "bot" || got.Header.Get("iLink-App-ClientVersion") == "" {
		t.Fatalf("GET 应带 iLink-App-* 头：%v", got.Header)
	}
}

func TestQRCodeStatusNestedCredentialsCompat(t *testing.T) {
	server, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0,"status":"confirmed","credentials":{"bot_token":"t","ilink_bot_id":"b","ilink_user_id":"u"}}`
	})
	status, err := New("", server.URL, "3.0.0").GetQRCodeStatus(context.Background(), "qr", "")
	if err != nil {
		t.Fatal(err)
	}
	if status.Credentials == nil || status.Credentials.BotToken != "t" {
		t.Fatalf("credentials = %+v", status.Credentials)
	}
}

func TestQRCodeStatusRedirectAndVerify(t *testing.T) {
	server, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0,"status":"scaned_but_redirect","redirect_host":"idc.example-weixin.com"}`
	})
	status, err := New("", server.URL, "3.0.0").GetQRCodeStatus(context.Background(), "qr", "")
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != QRStatusRedirect || status.RedirectHost != "idc.example-weixin.com" || status.Credentials != nil {
		t.Fatalf("unexpected status: %+v", status)
	}

	server2, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0,"status":"confirmed_but_need_verifycode"}`
	})
	status, err = New("", server2.URL, "3.0.0").GetQRCodeStatus(context.Background(), "qr", "")
	if err != nil {
		t.Fatal(err)
	}
	if !status.NeedVerifyCode() {
		t.Fatalf("need_verifycode 应被识别：%+v", status)
	}

	server3, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0,"status":"verify_code_blocked"}`
	})
	status, err = New("", server3.URL, "3.0.0").GetQRCodeStatus(context.Background(), "qr", "")
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != QRStatusVerifyCodeBlocked {
		t.Fatalf("verify_code_blocked 应被识别：%+v", status)
	}
}

func TestGetUpdatesKeepsUint64MessageID(t *testing.T) {
	server, got := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0,"get_updates_buf":"cursor-1","longpolling_timeout_ms":35000,"msgs":[
			{"seq":1,"message_id":18446744073709551615,"from_user_id":"u@im.wechat","message_type":1,"message_state":2,"context_token":"ctx","item_list":[{"type":1,"text_item":{"text":"你好"}}]},
			{"seq":2,"message_id":"v1:abc","from_user_id":"u@im.wechat","message_type":1,"message_state":2,"item_list":[{"type":2,"image_item":{}}]},
			{"seq":3,"message_id":3,"from_user_id":"u@im.wechat","message_type":1,"message_state":2,"item_list":[{"type":3,"voice_item":{"text":"语音转文字"}}]},
			{"seq":4,"message_id":4,"from_user_id":"u@im.wechat","item_list":[{"type":1,"ref_msg":{"title":"张三","message_item":{"type":1,"text_item":{"text":"明天几点？"}}},"text_item":{"text":"九点"}}]},
			{"seq":5,"message_id":5,"from_user_id":"u@im.wechat","item_list":[{"type":4,"file_item":{"file_name":"清单.xlsx"}}]},
			{"seq":6,"message_id":6,"from_user_id":"u@im.wechat","item_list":[{"type":1,"text_item":{"text":"第一段"}},{"type":1,"text_item":{"text":"第二段"}}]},
			{"seq":7,"from_user_id":"u@im.wechat","item_list":[{"type":1,"msg_id":9007199254740993,"text_item":{"text":"没有顶层 id"}}]}
		]}`
	})
	client := New("bot-token", server.URL, "3.0.0")
	updates, err := client.GetUpdates(context.Background(), "old-cursor", 0)
	if err != nil {
		t.Fatal(err)
	}
	if updates.Cursor != "cursor-1" || updates.LongPoll.Seconds() != 35 {
		t.Fatalf("unexpected updates: %+v", updates)
	}
	if len(updates.Messages) != 7 {
		t.Fatalf("messages = %d", len(updates.Messages))
	}
	if updates.Messages[0].ID != "18446744073709551615" {
		t.Fatalf("uint64 message_id 丢失：%q", updates.Messages[0].ID)
	}
	if text, ok := updates.Messages[0].TextContent(); !ok || text != "你好" {
		t.Fatalf("text = %q, ok=%v", text, ok)
	}
	if updates.Messages[0].ContextToken != "ctx" {
		t.Fatalf("context_token = %q", updates.Messages[0].ContextToken)
	}
	if updates.Messages[1].MediaKind != "image" {
		t.Fatalf("图片消息应标记媒体类型：%+v", updates.Messages[1])
	}
	if text, ok := updates.Messages[2].TextContent(); !ok || text != "语音转文字" {
		t.Fatalf("语音转写 = %q, ok=%v", text, ok)
	}
	// 引用消息：正文只取第一个文本项，引用折成一行前缀
	if updates.Messages[3].Text != "九点" || updates.Messages[3].Quoted != "张三 | 明天几点？" {
		t.Fatalf("quote = %+v", updates.Messages[3])
	}
	if got := updates.Messages[3].AgentInput(); got != "[引用: 张三 | 明天几点？]\n九点" {
		t.Fatalf("AgentInput = %q", got)
	}
	if updates.Messages[4].MediaKind != "file" || updates.Messages[4].FileName != "清单.xlsx" {
		t.Fatalf("file = %+v", updates.Messages[4])
	}
	// 多个文本项只取第一个（与腾讯客户端一致）
	if updates.Messages[5].Text != "第一段" {
		t.Fatalf("text = %q", updates.Messages[5].Text)
	}
	// 顶层 message_id 缺省时退回消息项里的 msg_id，且 uint64 不丢精度
	if updates.Messages[6].ID != "9007199254740993" {
		t.Fatalf("item msg_id fallback = %q", updates.Messages[6].ID)
	}
	if got.Body["get_updates_buf"] != "old-cursor" {
		t.Fatalf("cursor = %v", got.Body["get_updates_buf"])
	}
	if got.Header.Get("Authorization") != "Bearer bot-token" {
		t.Fatalf("Authorization = %q", got.Header.Get("Authorization"))
	}
	info, _ := got.Body["base_info"].(map[string]any)
	if info == nil || !strings.HasPrefix(info["channel_version"].(string), "3.0.0/") {
		t.Fatalf("base_info = %v", got.Body["base_info"])
	}
}

// 客户端长轮询超时是正常退出：返回空批次而不是错误；调用方取消则返回错误。
func TestGetUpdatesClientTimeoutIsEmptyBatch(t *testing.T) {
	server, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		time.Sleep(300 * time.Millisecond)
		return 200, `{"ret":0,"msgs":[]}`
	})
	client := New("t", server.URL, "3.0.0")
	updates, err := client.GetUpdates(context.Background(), "cur", 50*time.Millisecond)
	if err != nil {
		t.Fatalf("客户端超时应按空批次处理，实际 err=%v", err)
	}
	if updates == nil || len(updates.Messages) != 0 || updates.Cursor != "" {
		t.Fatalf("unexpected updates: %+v", updates)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = client.GetUpdates(ctx, "cur", 10*time.Second)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("调用方超时应返回错误，实际 %v", err)
	}
}

func TestSendTextShape(t *testing.T) {
	server, got := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0,"message_id":18446744073709551614}`
	})
	client := New("bot-token", server.URL, "3.0.0")
	id, err := client.SendText(context.Background(), "u@im.wechat", "ctx-token", "回复内容")
	if err != nil {
		t.Fatal(err)
	}
	if id != "18446744073709551614" {
		t.Fatalf("message_id = %q", id)
	}
	if got.Path != "/ilink/bot/sendmessage" {
		t.Fatalf("path = %s", got.Path)
	}
	msg, _ := got.Body["msg"].(map[string]any)
	if msg["to_user_id"] != "u@im.wechat" || msg["context_token"] != "ctx-token" || msg["message_type"] != float64(2) || msg["message_state"] != float64(2) {
		t.Fatalf("msg = %v", msg)
	}
	if msg["from_user_id"] != "" {
		t.Fatalf("from_user_id 必须为空：%v", msg["from_user_id"])
	}
	items, _ := msg["item_list"].([]any)
	if len(items) != 1 {
		t.Fatalf("item_list = %v", items)
	}
	item, _ := items[0].(map[string]any)
	textItem, _ := item["text_item"].(map[string]any)
	if item["type"] != float64(1) || textItem["text"] != "回复内容" {
		t.Fatalf("item = %v", item)
	}
	// client_id 与腾讯客户端同格式：<前缀>:<毫秒时间戳>-<8 位十六进制>
	clientID, _ := msg["client_id"].(string)
	parts := strings.Split(clientID, ":")
	if len(parts) != 2 || parts[0] != "electrical-manager" {
		t.Fatalf("client_id = %q", clientID)
	}
	stamp := strings.Split(parts[1], "-")
	if len(stamp) != 2 || len(stamp[1]) != 8 {
		t.Fatalf("client_id = %q", clientID)
	}
	if _, err := strconv.ParseInt(stamp[0], 10, 64); err != nil {
		t.Fatalf("client_id 时间戳无效：%q", clientID)
	}

	// 缺少 context_token 时拒绝发送（上游无法关联会话）
	if _, err := client.SendText(context.Background(), "u", "", "x"); !errors.Is(err, ErrContextTokenRequired) {
		t.Fatalf("err = %v, want ErrContextTokenRequired", err)
	}
}

func TestSessionExpiredAndAPIError(t *testing.T) {
	server, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"errcode":-14,"errmsg":"session timeout"}`
	})
	if _, err := New("t", server.URL, "3.0.0").GetUpdates(context.Background(), "", 0); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("err = %v, want ErrSessionExpired", err)
	}

	server2, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":-2,"errmsg":"rate limited"}`
	})
	_, err := New("t", server2.URL, "3.0.0").SendText(context.Background(), "u", "c", "x")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Ret != -2 || apiErr.Errmsg != "rate limited" {
		t.Fatalf("err = %v, want *APIError{-2, rate limited}", err)
	}

	server3, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 502, `bad gateway`
	})
	if _, err := New("t", server3.URL, "3.0.0").GetUpdates(context.Background(), "", time.Second); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}

	server4, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `not-json`
	})
	if _, err := New("t", server4.URL, "3.0.0").GetUpdates(context.Background(), "", time.Second); !errors.Is(err, ErrInvalidResponse) {
		t.Fatalf("err = %v, want ErrInvalidResponse", err)
	}
}

func TestQRCodeStatusEmptyBodyIsWait(t *testing.T) {
	server, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, ""
	})
	status, err := New("", server.URL, "3.0.0").GetQRCodeStatus(context.Background(), "qr", "")
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != QRStatusWait {
		t.Fatalf("空响应应按 wait 处理，实际 %+v", status)
	}

	server2, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0}`
	})
	status, err = New("", server2.URL, "3.0.0").GetQRCodeStatus(context.Background(), "qr", "")
	if err != nil || status.Status != QRStatusWait {
		t.Fatalf("缺 status 应按 wait 处理：%+v %v", status, err)
	}
}

func TestQRCodeStatusContextDeadlineIsPreserved(t *testing.T) {
	server, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		time.Sleep(300 * time.Millisecond)
		return 200, `{"ret":0,"status":"wait"}`
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := New("", server.URL, "3.0.0").GetQRCodeStatus(ctx, "qr", "")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context deadline preserved", err)
	}
}

func TestHeaders(t *testing.T) {
	server, got := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0}`
	})
	client := New("bot-token", server.URL, "3.1.2")
	if err := client.NotifyStart(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got.Header.Get("AuthorizationType") != "ilink_bot_token" {
		t.Fatalf("AuthorizationType = %q", got.Header.Get("AuthorizationType"))
	}
	if got.Header.Get("Authorization") != "Bearer bot-token" {
		t.Fatalf("Authorization = %q", got.Header.Get("Authorization"))
	}
	if got.Header.Get("iLink-App-Id") != "bot" {
		t.Fatalf("iLink-App-Id = %q", got.Header.Get("iLink-App-Id"))
	}
	if got.Header.Get("iLink-App-ClientVersion") != "196866" { // 0x00030102
		t.Fatalf("iLink-App-ClientVersion = %q", got.Header.Get("iLink-App-ClientVersion"))
	}
	uin := got.Header.Get("X-WECHAT-UIN")
	decoded, err := base64.StdEncoding.DecodeString(uin)
	if err != nil {
		t.Fatalf("X-WECHAT-UIN 不是 base64：%q", uin)
	}
	if _, err := strconv.ParseUint(string(decoded), 10, 32); err != nil {
		t.Fatalf("X-WECHAT-UIN 解码后不是十进制 uint32：%q", decoded)
	}
	if got.Body["base_info"] == nil {
		t.Fatalf("notifystart 应带 base_info：%v", got.Body)
	}
}

func TestTypingTicketFlow(t *testing.T) {
	server, got := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		if r.URL.Path == "/ilink/bot/getconfig" {
			return 200, `{"ret":0,"typing_ticket":"ticket-1"}`
		}
		return 200, `{"ret":0}`
	})
	client := New("bot-token", server.URL, "3.0.0")
	ticket, err := client.GetTypingTicket(context.Background(), "u@im.wechat", "ctx")
	if err != nil || ticket != "ticket-1" {
		t.Fatalf("ticket = %q, err = %v", ticket, err)
	}
	if got.Body["ilink_user_id"] != "u@im.wechat" || got.Body["context_token"] != "ctx" {
		t.Fatalf("getconfig body = %v", got.Body)
	}
	if err := client.SendTyping(context.Background(), "u@im.wechat", ticket, true); err != nil {
		t.Fatal(err)
	}
	if got.Path != "/ilink/bot/sendtyping" || got.Body["typing_ticket"] != "ticket-1" || got.Body["status"] != float64(1) {
		t.Fatalf("sendtyping = %s %v", got.Path, got.Body)
	}
	if err := client.SendTyping(context.Background(), "u@im.wechat", ticket, false); err != nil {
		t.Fatal(err)
	}
	if got.Body["status"] != float64(2) {
		t.Fatalf("cancel typing status = %v", got.Body["status"])
	}
	// 没有 ticket 时不发请求
	before := got.Path
	if err := client.SendTyping(context.Background(), "u@im.wechat", "", true); err != nil || got.Path != before {
		t.Fatalf("空 ticket 不应请求：err=%v path=%s", err, got.Path)
	}
}

func TestClientVersionHeader(t *testing.T) {
	cases := map[string]string{"3.0.0": "196608", "3.1.2": "196866", "0.0.1": "1"}
	for version, want := range cases {
		if got := clientVersionHeader(version); got != want {
			t.Fatalf("clientVersionHeader(%q) = %q, want %q", version, got, want)
		}
	}
}

func TestResolveBaseURL(t *testing.T) {
	t.Cleanup(func() { SetTestBaseURL("") })
	if got := ResolveBaseURL(""); got != DefaultBaseURL {
		t.Fatalf("default = %q", got)
	}
	SetTestBaseURL("http://127.0.0.1:9000/")
	if got := ResolveBaseURL("https://configured.example.com"); got != "http://127.0.0.1:9000" {
		t.Fatalf("override = %q", got)
	}
	SetTestBaseURL("")
	if got := ResolveBaseURL("https://configured.example.com/"); got != "https://configured.example.com" {
		t.Fatalf("configured = %q", got)
	}
}
