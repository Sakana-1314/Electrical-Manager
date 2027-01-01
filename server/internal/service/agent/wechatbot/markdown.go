package wechatbot

import (
	"regexp"
	"strconv"
	"strings"
)

// 微信气泡不渲染 Markdown，模型回复直接发出去会满屏 `**`、`|---|` 与 `[标题](地址)`。
// 下面把 wong2/weixin-agent-sdk（markdown.ts）的 plain 模式移植成 Go：
// 代码块只留正文、链接拆成「标题 + 换行 + 地址」（标题为空或与地址相同时只留地址）、
// 表格去掉分隔行、单元格用两个空格分开、去掉加粗 / 斜体 / 删除线 / 行内代码标记；
// URL 与行内代码先用占位符保护，其中的下划线、星号等原样保留。
var (
	mdCodeFenceRe = regexp.MustCompile("```[^\\n]*\\n?([\\s\\S]*?)```")
	mdTokenRe     = regexp.MustCompile("(?i)```[\\s\\S]*?(?:```|$)|`[^`\n]*`|!?\\[|(?:[a-z][a-z\\d+.-]*://|mailto:)[^\\s<>`]+")
	mdLinkTailRe  = regexp.MustCompile(`^(?:\s+(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\((?:\\.|[^)\\])*\)))?\s*\)`)
	mdMarkerRe    = regexp.MustCompile(`\*{1,3}|_{1,3}|~~`)
	mdTableSepRe  = regexp.MustCompile(`(?m)^\|[\s:|-]+\|$`)
	mdTableRowRe  = regexp.MustCompile(`(?m)^\|(.+)\|$`)
	mdBoldRe      = regexp.MustCompile(`\*\*(.+?)\*\*`)
	mdItalicRe    = regexp.MustCompile(`\*(.+?)\*`)
	mdBoldUnderRe = regexp.MustCompile(`__(.+?)__`)
	mdItalicUnder = regexp.MustCompile(`_(.+?)_`)
	mdStrikeRe    = regexp.MustCompile(`~~(.+?)~~`)
	mdCodeSpanRe  = regexp.MustCompile("`(.+?)`")
	mdUnescapeRe  = regexp.MustCompile(`\\([\\()\[\]])`)
)

// MarkdownToPlainText 把 Markdown 折成适合微信气泡的纯文本；空串原样返回。
func MarkdownToPlainText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	// 闭合的代码块先折成正文（去掉围栏与语言标注）。
	result := mdCodeFenceRe.ReplaceAllStringFunc(text, func(match string) string {
		parts := mdCodeFenceRe.FindStringSubmatch(match)
		return strings.TrimSpace(parts[1])
	})

	// 选一个正文里没有的占位前缀，避免用户文本撞上占位符。
	prefix := "\uE000"
	for strings.Contains(text, prefix) {
		prefix += "\uE000"
	}
	var values []string
	protect := func(value string) string {
		values = append(values, value)
		return prefix + strconv.Itoa(len(values)-1) + "\uE001"
	}

	var output strings.Builder
	previousEnd := 0
	cursor := 0
	for cursor <= len(result) {
		loc := mdTokenRe.FindStringIndex(result[cursor:])
		if loc == nil {
			break
		}
		start, end := cursor+loc[0], cursor+loc[1]
		token := result[start:end]
		next := end
		switch {
		case strings.HasPrefix(token, "```"):
			// 未闭合的代码块（回复被截断时出现）：去掉开头围栏与语言标注，其余按原文保留。
			output.WriteString(result[previousEnd:start])
			output.WriteString(protect(trimOpenFence(token)))
		case strings.HasPrefix(token, "`"):
			output.WriteString(result[previousEnd:start])
			output.WriteString(protect(token[1 : len(token)-1]))
		case strings.HasSuffix(token, "["):
			link, ok := readMarkdownLink(result, start)
			if !ok {
				// 不是完整链接：跳过「[」，让后面的地址按裸 URL 处理。
				cursor = end
				continue
			}
			label := MarkdownToPlainText(link.label)
			value := link.url
			if label != "" && label != link.url {
				value = label + "\n" + link.url
			}
			output.WriteString(result[previousEnd:start])
			if !link.image {
				output.WriteString(protect(value))
			}
			next = link.end
		default:
			// 裸 URL：可能把紧随其后的强调闭合符（如 **地址**）一起吞进来，
			// 按本行仍未闭合的标记把结尾的多余符号还给正文。
			url := token
			line := output.String() + result[previousEnd:start]
			if idx := strings.LastIndex(line, "\n"); idx >= 0 {
				line = line[idx+1:]
			}
			var open []string
			for _, marker := range mdMarkerRe.FindAllString(line, -1) {
				if i := indexOfString(open, marker); i >= 0 {
					open = append(open[:i], open[i+1:]...)
				} else {
					open = append(open, marker)
				}
			}
			for _, marker := range open {
				if strings.HasSuffix(url, marker) {
					url = url[:len(url)-len(marker)]
					next -= len(marker)
				}
			}
			output.WriteString(result[previousEnd:start])
			output.WriteString(protect(url))
		}
		previousEnd = next
		cursor = next
	}
	result = output.String() + result[previousEnd:]

	result = mdTableSepRe.ReplaceAllString(result, "")
	result = mdTableRowRe.ReplaceAllStringFunc(result, func(row string) string {
		inner := mdTableRowRe.FindStringSubmatch(row)[1]
		cells := strings.Split(inner, "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		return strings.Join(cells, "  ")
	})
	result = mdBoldRe.ReplaceAllString(result, "$1")
	result = mdItalicRe.ReplaceAllString(result, "$1")
	result = mdBoldUnderRe.ReplaceAllString(result, "$1")
	result = mdItalicUnder.ReplaceAllString(result, "$1")
	result = mdStrikeRe.ReplaceAllString(result, "$1")
	result = mdCodeSpanRe.ReplaceAllString(result, "$1")

	return restorePlaceholders(result, prefix, values)
}

// restorePlaceholders 把 prefix + 序号 + \uE001 形式的占位符换回被保护的原文。
func restorePlaceholders(result, prefix string, values []string) string {
	var b strings.Builder
	for {
		idx := strings.Index(result, prefix)
		if idx < 0 {
			break
		}
		b.WriteString(result[:idx])
		rest := result[idx+len(prefix):]
		end := strings.Index(rest, "\uE001")
		if end <= 0 || !isDigits(rest[:end]) {
			// 不是占位符（理论上前缀已避开正文，不会走到这里）：原样保留，继续向后找。
			b.WriteString(prefix)
			result = rest
			continue
		}
		index, _ := strconv.Atoi(rest[:end])
		b.WriteString(values[index])
		result = rest[end+len("\uE001"):]
	}
	b.WriteString(result)
	return b.String()
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// mdLink 是 readMarkdownLink 解析出的一个 Markdown 链接。
type mdLink struct {
	image bool
	label string
	url   string
	end   int
}

// readMarkdownLink 从 `![` / `[` 处解析链接，支持嵌套方括号的标题、尖括号地址、地址里的（转义或嵌套的）括号与链接标题。
func readMarkdownLink(text string, start int) (mdLink, bool) {
	image := text[start] == '!'
	labelStart := start + 1
	if image {
		labelStart = start + 2
	}
	labelEnd := mdClosingDelimiter(text, labelStart-1, '[', ']')
	if labelEnd < 0 || labelEnd+1 >= len(text) || text[labelEnd+1] != '(' {
		return mdLink{}, false
	}
	cursor := labelEnd + 2
	for cursor < len(text) && isJSSpace(text[cursor]) {
		cursor++
	}
	var url string
	if cursor < len(text) && text[cursor] == '<' {
		end := strings.IndexByte(text[cursor+1:], '>')
		if end < 0 {
			return mdLink{}, false
		}
		end += cursor + 1
		url = text[cursor+1 : end]
		cursor = end + 1
	} else {
		urlStart := cursor
		for cursor < len(text) && !isJSSpace(text[cursor]) && text[cursor] != ')' {
			switch text[cursor] {
			case '\\':
				cursor += 2
			case '(':
				end := mdClosingDelimiter(text, cursor, '(', ')')
				if end < 0 {
					return mdLink{}, false
				}
				cursor = end + 1
			default:
				cursor++
			}
		}
		if cursor > len(text) {
			cursor = len(text)
		}
		url = text[urlStart:cursor]
	}
	tail := mdLinkTailRe.FindStringIndex(text[cursor:])
	if tail == nil {
		return mdLink{}, false
	}
	return mdLink{
		image: image,
		label: text[labelStart:labelEnd],
		url:   mdUnescapeRe.ReplaceAllString(url, "$1"),
		end:   cursor + tail[1],
	}, true
}

// mdClosingDelimiter 从 open 所在位置起找到配对的 close（允许嵌套与反斜杠转义），找不到返回 -1。
func mdClosingDelimiter(text string, start int, open, close byte) int {
	depth := 1
	for i := start + 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// isJSSpace 对齐 JavaScript 正则里 `\s` 的 ASCII 部分（空格、制表、换行、回车、换页、纵向制表）。
func isJSSpace(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\r', '\f', '\v':
		return true
	}
	return false
}

func indexOfString(items []string, target string) int {
	for i, item := range items {
		if item == target {
			return i
		}
	}
	return -1
}

// trimOpenFence 去掉未闭合代码块开头的 ``` 与语言标注行（标注行不含空格时才视为标注）。
func trimOpenFence(token string) string {
	body := strings.TrimPrefix(token, "```")
	if idx := strings.IndexByte(body, '\n'); idx >= 0 && !strings.ContainsAny(body[:idx], " \t") {
		return body[idx+1:]
	}
	return body
}
