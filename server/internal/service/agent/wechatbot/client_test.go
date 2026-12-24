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
}

func TestQRCodeStatusAndCredentials(t *testing.T) {
	server, got := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0,"status":"confirmed","baseurl":"https://ilinkai.weixin.qq.com","credentials":{"bot_token":"t","ilink_bot_id":"b","ilink_user_id":"u"}}`
	})
	client := New("", server.URL, "3.0.0")
	status, err := client.GetQRCodeStatus(context.Background(), "qr-token", "1234")
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != QRStatusConfirmed || status.Credentials == nil || status.Credentials.BotToken != "t" {
		t.Fatalf("unexpected status: %+v", status)
	}
	if got.Method != http.MethodGet || got.Query["qrcode"] != "qr-token" || got.Query["verify_code"] != "1234" {
		t.Fatalf("unexpected request: %s %v", got.Method, got.Query)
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
}

func TestGetUpdatesKeepsUint64MessageID(t *testing.T) {
	server, got := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":0,"get_updates_buf":"cursor-1","longpolling_timeout_ms":35000,"msgs":[
			{"seq":1,"message_id":18446744073709551615,"from_user_id":"u@im.wechat","message_type":1,"message_state":2,"context_token":"ctx","item_list":[{"type":1,"text_item":{"text":"你好"}},{"type":1,"text_item":{"text":"第二段"}}]},
			{"seq":2,"message_id":"v1:abc","from_user_id":"u@im.wechat","message_type":1,"message_state":2,"item_list":[{"type":2,"image_item":{}}]},
			{"seq":3,"message_id":3,"from_user_id":"u@im.wechat","message_type":1,"message_state":2,"item_list":[{"type":3,"voice_item":{"text":"语音转文字"}}]}
		]}`
	})
	client := New("bot-token", server.URL, "3.0.0")
	updates, err := client.GetUpdates(context.Background(), "old-cursor")
	if err != nil {
		t.Fatal(err)
	}
	if updates.Cursor != "cursor-1" || updates.LongPoll.Seconds() != 35 {
		t.Fatalf("unexpected updates: %+v", updates)
	}
	if len(updates.Messages) != 3 {
		t.Fatalf("messages = %d", len(updates.Messages))
	}
	if updates.Messages[0].ID != "18446744073709551615" {
		t.Fatalf("uint64 message_id 丢失：%q", updates.Messages[0].ID)
	}
	if text, ok := updates.Messages[0].TextContent(); !ok || text != "你好\n第二段" {
		t.Fatalf("text = %q, ok=%v", text, ok)
	}
	if updates.Messages[0].ContextToken != "ctx" {
		t.Fatalf("context_token = %q", updates.Messages[0].ContextToken)
	}
	if !updates.Messages[1].HasUnsupported {
		t.Fatal("图片消息应标记为不支持")
	}
	if text, ok := updates.Messages[2].TextContent(); !ok || text != "语音转文字" {
		t.Fatalf("语音转写 = %q, ok=%v", text, ok)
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
	if msg["to_user_id"] != "u@im.wechat" || msg["context_token"] != "ctx-token" || msg["message_type"] != float64(2) {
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
	if clientID, _ := msg["client_id"].(string); len(clientID) != 36 {
		t.Fatalf("client_id 应为 UUID：%q", clientID)
	}
}

func TestSessionExpiredAndAPIError(t *testing.T) {
	server, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":-14}`
	})
	if _, err := New("t", server.URL, "3.0.0").GetUpdates(context.Background(), ""); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("err = %v, want ErrSessionExpired", err)
	}

	server2, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `{"ret":-2}`
	})
	_, err := New("t", server2.URL, "3.0.0").SendText(context.Background(), "u", "c", "x")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Ret != -2 {
		t.Fatalf("err = %v, want *APIError{-2}", err)
	}

	server3, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 502, `bad gateway`
	})
	if _, err := New("t", server3.URL, "3.0.0").GetUpdates(context.Background(), ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}

	server4, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) (int, string) {
		return 200, `not-json`
	})
	if _, err := New("t", server4.URL, "3.0.0").GetUpdates(context.Background(), ""); !errors.Is(err, ErrInvalidResponse) {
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
