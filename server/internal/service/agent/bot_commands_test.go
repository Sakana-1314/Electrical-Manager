package agent

import (
	"strings"
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
)

func TestParseBotCommand(t *testing.T) {
	cases := []struct {
		text     string
		wantOK   bool
		wantName string
		wantArg  string
	}{
		{"/help", true, "help", ""},
		{"  /HELP  ", true, "help", ""},
		{"/clear", true, "clear", ""},
		{"/new", true, "new", ""},
		{"/status", true, "status", ""},
		{"/agent", true, "agent", ""},
		{"/agent  申购助手 ", true, "agent", "申购助手"},
		{"普通消息", false, "", ""},
		{"/", false, "", ""},
		{"", false, "", ""},
	}
	for _, tc := range cases {
		cmd, ok := parseBotCommand(tc.text)
		if ok != tc.wantOK {
			t.Fatalf("parseBotCommand(%q) ok = %v, want %v", tc.text, ok, tc.wantOK)
		}
		if !tc.wantOK {
			continue
		}
		if cmd.Name != tc.wantName || cmd.Argument != tc.wantArg {
			t.Fatalf("parseBotCommand(%q) = %+v", tc.text, cmd)
		}
	}
}

func TestMatchBotAgent(t *testing.T) {
	profiles := []model.AgentProfile{{ID: 10, Name: "申购助手"}, {ID: 20, Name: "设备助手"}}
	if got, ok := matchBotAgent(profiles, "2"); !ok || got.ID != 20 {
		t.Fatalf("按序号匹配失败：%+v %v", got, ok)
	}
	if got, ok := matchBotAgent(profiles, "申购助手"); !ok || got.ID != 10 {
		t.Fatalf("按名称匹配失败：%+v %v", got, ok)
	}
	if _, ok := matchBotAgent(profiles, "3"); ok {
		t.Fatal("越界序号不应匹配")
	}
	if _, ok := matchBotAgent(profiles, "不存在"); ok {
		t.Fatal("不存在的名称不应匹配")
	}
}

func TestSplitBotReply(t *testing.T) {
	if got := splitBotReply("  "); len(got) != 0 {
		t.Fatalf("空回复应返回空切片：%v", got)
	}
	if got := splitBotReply("简短回复"); len(got) != 1 || got[0] != "简短回复" {
		t.Fatalf("短回复 = %v", got)
	}
	long := strings.Repeat("字", 2500)
	chunks := splitBotReply(long)
	if len(chunks) != 3 {
		t.Fatalf("2500 字应切 3 片，实际 %d", len(chunks))
	}
	joined := strings.Join(chunks, "")
	if !strings.HasPrefix(joined, "字") || len([]rune(chunks[0])) != 1200 {
		t.Fatalf("分片长度异常：%d", len([]rune(chunks[0])))
	}
	tooLong := strings.Repeat("字", 1200*8)
	chunks = splitBotReply(tooLong)
	if len(chunks) != 6 {
		t.Fatalf("超长回复应截断到 6 片，实际 %d", len(chunks))
	}
	if !strings.Contains(chunks[5], "已截断") {
		t.Fatalf("最后一片应有截断提示：%q", chunks[5])
	}
}

func TestBotTurnID(t *testing.T) {
	id := botTurnID(123, "18446744073709551615", 1)
	if !strings.HasPrefix(id, "wechat-123-") || len(id) > 64 {
		t.Fatalf("turn id = %q", id)
	}
	if strings.ContainsAny(id, " \t") {
		t.Fatalf("turn id 不应包含空白：%q", id)
	}
	weird := botTurnID(1, "v1:abc\x00def", 2)
	if strings.Contains(weird, "\x00") {
		t.Fatalf("非法字符应被清理：%q", weird)
	}
	fallback := botTurnID(9, "", 7)
	if !strings.HasPrefix(fallback, "wechat-9-seq7-") {
		t.Fatalf("空 message id 的兜底 = %q", fallback)
	}
}

func TestMaskBotExternalUserID(t *testing.T) {
	if got := maskBotExternalUserID(""); got != "" {
		t.Fatalf("空标识 = %q", got)
	}
	if got := maskBotExternalUserID("short"); got != "***" {
		t.Fatalf("短标识 = %q", got)
	}
	got := maskBotExternalUserID("o9cq800kum_abcdefghijklmn@im.wechat")
	if !strings.Contains(got, "***") || strings.Contains(got, "abcdefghijklmn") {
		t.Fatalf("脱敏结果 = %q", got)
	}
}

func TestBotHelpTextListsCommands(t *testing.T) {
	help := botHelpText()
	for _, name := range []string{"/help", "/status", "/clear", "/new", "/agent"} {
		if !strings.Contains(help, name) {
			t.Fatalf("帮助缺少 %s：%s", name, help)
		}
	}
	if len(WeChatBotCommands()) != len(wechatBotCommands) {
		t.Fatal("命令清单长度不一致")
	}
}
