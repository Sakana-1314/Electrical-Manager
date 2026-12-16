package schema

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// ---------------- UUID 解析（Pydantic UUID 口径） ----------------

// ParseUUIDText 按 pydantic-core（Rust uuid crate）口径解析 UUID 文本：接受 32 位、带连字符、`{...}` 与
// `urn:uuid:` 形式（十六进制大小写均可），返回规范化小写带连字符形式；失败时返回 Pydantic 的错误文案
// （"Input should be a valid UUID, ..."）。
func ParseUUIDText(raw string) (string, string) {
	if u, ok := parseUUIDStrict(raw); ok {
		return u, ""
	}
	return "", "Input should be a valid UUID, " + uuidErrorDetail(raw)
}

func isHexByte(ch byte) bool {
	return (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
}

func parseUUIDStrict(raw string) (string, bool) {
	var hex string
	switch {
	case len(raw) == 32:
		hex = raw
	case len(raw) == 36:
		hex = hyphenatedHex(raw)
	case len(raw) == 38 && raw[0] == '{' && raw[37] == '}':
		hex = hyphenatedHex(raw[1:37])
	case len(raw) == 45 && strings.HasPrefix(raw, "urn:uuid:"):
		hex = hyphenatedHex(raw[9:])
	}
	if len(hex) != 32 {
		return "", false
	}
	for i := 0; i < 32; i++ {
		if !isHexByte(hex[i]) {
			return "", false
		}
	}
	hex = strings.ToLower(hex)
	return hex[0:8] + "-" + hex[8:12] + "-" + hex[12:16] + "-" + hex[16:20] + "-" + hex[20:32], true
}

func hyphenatedHex(s string) string {
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return ""
	}
	return s[0:8] + s[9:13] + s[14:18] + s[19:23] + s[24:36]
}

// uuidErrorDetail 复刻 uuid crate 的解析失败原因（与 pydantic-core 2.50 实测文案一致）。
func uuidErrorDetail(raw string) string {
	if len(raw) > 45 {
		return fmt.Sprintf("invalid length: found %d", len(raw))
	}
	body, simple := raw, true
	switch {
	case len(raw) >= 2 && raw[0] == '{' && raw[len(raw)-1] == '}':
		body, simple = raw[1:len(raw)-1], false
	case strings.HasPrefix(raw, "urn:uuid:"):
		body, simple = raw[9:], false
	}
	hyphens := 0
	var bounds [4]int
	for i, ch := range body {
		switch {
		case ch == '-':
			if hyphens < 4 {
				bounds[hyphens] = i
			}
			hyphens++
		case ch >= 0x80 || !isHexByte(byte(ch)):
			return fmt.Sprintf("invalid character: found `%c` at %d", ch, i)
		}
	}
	if hyphens == 0 && simple {
		return fmt.Sprintf("invalid length: found %d", len(raw))
	}
	if hyphens != 4 {
		return fmt.Sprintf("invalid group count: expected 5, found %d", hyphens+1)
	}
	starts := [5]int{0, 9, 14, 19, 24}
	expected := [4]int{8, 4, 4, 4}
	for i := 0; i < 4; i++ {
		if bounds[i] != starts[i+1]-1 {
			return fmt.Sprintf("invalid group length in group %d: expected %d, found %d", i, expected[i], bounds[i]-starts[i])
		}
	}
	return fmt.Sprintf("invalid group length in group 4: expected 12, found %d", len(raw)-starts[4])
}

// PathUUID 解析 UUID 路径参数（失败记 uuid_parsing），返回规范化形式。
func PathUUID(p *web.Params, name, raw string) string {
	u, msg := ParseUUIDText(raw)
	if msg != "" {
		p.Add(uuidParsingError([]any{"path", name}, msg, raw))
	}
	return u
}

func uuidParsingError(loc []any, msg string, input any) web.FieldError {
	return web.FieldError{Type: "uuid_parsing", Loc: loc, Msg: msg, Input: input,
		Ctx: map[string]any{"error": strings.TrimPrefix(msg, "Input should be a valid UUID, ")}}
}

// parseJSONUUID 解析请求体里的 UUID 字段（JSON 字符串）；其它类型报 uuid_type。
func parseJSONUUID(raw json.RawMessage, loc []any) (string, *web.FieldError) {
	var in any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&in); err != nil {
		e := web.FieldError{Type: "uuid_type", Loc: loc, Msg: "UUID input should be a string, bytes or UUID object", Input: nil}
		return "", &e
	}
	s, ok := in.(string)
	if !ok {
		e := web.FieldError{Type: "uuid_type", Loc: loc, Msg: "UUID input should be a string, bytes or UUID object", Input: in}
		return "", &e
	}
	u, msg := ParseUUIDText(s)
	if msg != "" {
		e := uuidParsingError(loc, msg, s)
		return "", &e
	}
	return u, nil
}
