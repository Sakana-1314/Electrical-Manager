package agent

import (
	"regexp"
	"strings"
)

var thinkTagRe = regexp.MustCompile(`(?i)<think\s*>|</think\s*>`)

// SplitThinkContent 把助手内容拆成思考过程与可见正文，规则与网页端（web/src/utils/think.ts）、
// 小程序（miniprogram/utils/agentThink.js）一致：`<think>` 开始折叠，`</think>` 才结束；
// 开始后重复出现的 `<think>` 忽略；尚未出现 `</think>` 时后续全部内容归入思考过程；
// 正文里孤立的 `</think>` 忽略。微信等不渲染折叠的渠道只发送 visible。
func SplitThinkContent(content string) (thinking, visible string) {
	var visibleParts, thinkingParts []string
	var current strings.Builder
	inside := false
	flushThinking := func() {
		if value := strings.TrimSpace(current.String()); value != "" {
			thinkingParts = append(thinkingParts, value)
		}
		current.Reset()
	}
	lastIndex := 0
	for _, loc := range thinkTagRe.FindAllStringIndex(content, -1) {
		text := content[lastIndex:loc[0]]
		if inside {
			current.WriteString(text)
		} else {
			visibleParts = append(visibleParts, text)
		}
		if strings.HasPrefix(content[loc[0]:loc[1]], "</") {
			if inside {
				flushThinking()
				inside = false
			}
		} else {
			inside = true
		}
		lastIndex = loc[1]
	}
	tail := content[lastIndex:]
	if inside {
		current.WriteString(tail)
		flushThinking()
	} else {
		visibleParts = append(visibleParts, tail)
	}
	return strings.Join(thinkingParts, "\n\n"), strings.Join(visibleParts, "")
}

// VisibleAnswer 返回去掉思考过程后的正文（两端的空白一并去掉），供微信等只显示正文的渠道使用。
func VisibleAnswer(content string) string {
	_, visible := SplitThinkContent(content)
	return strings.TrimSpace(visible)
}
