package agent

import "testing"

// 用例与网页端 web/src/utils/think.spec.ts 的非流式部分保持一致。
func TestSplitThinkContent(t *testing.T) {
	cases := []struct {
		name         string
		content      string
		wantThinking string
		wantVisible  string
	}{
		{"普通回答不产生思考过程", "最近有 4 条申购计划", "", "最近有 4 条申购计划"},
		{
			"折叠 <think> 到 </think> 之间的思考过程",
			"<think>先查一下工作台\n再调用 search</think>\n\n最近有 4 条申购计划",
			"先查一下工作台\n再调用 search",
			"\n\n最近有 4 条申购计划",
		},
		{"多个 <think> 直到 </think> 为止都折叠", "<think>第一段<think>第二段</think>回答正文", "第一段第二段", "回答正文"},
		{
			"多个思考块分别折叠且保留正文顺序",
			"<think>思考一</think>正文一<think>思考二</think>正文二",
			"思考一\n\n思考二",
			"正文一正文二",
		},
		{"未闭合时把后续内容归入思考过程", "<think>正在分析", "正在分析", ""},
		{"正文中的孤立 </think> 被忽略", "正文</think>继续", "", "正文继续"},
		{"大小写与标签内空白", "<THINK >分析</THINK>\n正文", "分析", "\n正文"},
		{"工具调用之间的思考与正文按顺序保留", "<think>先查</think>查到了<think>再查</think>\n结论", "先查\n\n再查", "查到了\n结论"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			thinking, visible := SplitThinkContent(tc.content)
			if thinking != tc.wantThinking || visible != tc.wantVisible {
				t.Fatalf("SplitThinkContent(%q) = (%q, %q), want (%q, %q)", tc.content, thinking, visible, tc.wantThinking, tc.wantVisible)
			}
		})
	}
}

func TestVisibleAnswerTrimsWhitespace(t *testing.T) {
	if got := VisibleAnswer("<think>分析</think>\n\n**结论**：可以\n"); got != "**结论**：可以" {
		t.Fatalf("VisibleAnswer = %q", got)
	}
	if got := VisibleAnswer("<think>只有思考"); got != "" {
		t.Fatalf("只有思考时正文应为空，实际 %q", got)
	}
	if got := VisibleAnswer(""); got != "" {
		t.Fatalf("空内容应为空，实际 %q", got)
	}
}
