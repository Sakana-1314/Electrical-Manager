package web

// 输入校验兜底：整数严格 int64 范围、数字型 min/max、NUL 与非法 UTF-8。

import (
	"encoding/json"
	"testing"
)

type intValuePayload struct {
	Value int64 `json:"value"`
}

func decodeIntValue(t *testing.T, raw string) (int64, []FieldError) {
	t.Helper()
	var dst intValuePayload
	errs := DecodeJSONBody([]byte(raw), &dst, []any{"body"})
	return dst.Value, errs
}

func hasErrorType(errs []FieldError, typ string) bool {
	for _, e := range errs {
		if e.Type == typ {
			return true
		}
	}
	return false
}

func TestParseIntStringStrictInt64Range(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"9223372036854775807", 9223372036854775807, true},
		{"-9223372036854775808", -9223372036854775808, true},
		{"9223372036854775808", 0, false},
		{"-9223372036854775809", 0, false},
		{"12345678901234567890", 0, false},
		{"-12345678901234567890", 0, false},
		{"1.0", 1, true},
		{" 1_000 ", 1000, true},
		{"1e3", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseIntString(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("ParseIntString(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestDecodeJSONIntRejectsOutOfInt64Range(t *testing.T) {
	long := "12345678901234567890"
	if _, errs := decodeIntValue(t, `{"value": `+long+`}`); !hasErrorType(errs, "int_parsing") {
		t.Fatalf("20 位整数应报 int_parsing，got %+v", errs)
	}
	if _, errs := decodeIntValue(t, `{"value": 9223372036854775808}`); !hasErrorType(errs, "int_parsing") {
		t.Fatalf("超过 int64 上限应报 int_parsing，got %+v", errs)
	}
	if _, errs := decodeIntValue(t, `{"value": -9223372036854775809}`); !hasErrorType(errs, "int_parsing") {
		t.Fatalf("低于 int64 下限应报 int_parsing，got %+v", errs)
	}
	if _, errs := decodeIntValue(t, `{"value": "`+long+`"}`); !hasErrorType(errs, "int_parsing") {
		t.Fatalf("超范围数字字符串应报 int_parsing，got %+v", errs)
	}
	if _, errs := decodeIntValue(t, `{"value": "-9223372036854775809"}`); !hasErrorType(errs, "int_parsing") {
		t.Fatalf("低于 int64 下限的数字字符串应报 int_parsing，got %+v", errs)
	}
}

func TestDecodeJSONIntKeepsValidLaxForms(t *testing.T) {
	cases := []struct {
		raw  string
		want int64
	}{
		{`{"value": 9223372036854775807}`, 9223372036854775807},
		{`{"value": -9223372036854775808}`, -9223372036854775808},
		{`{"value": 1.0}`, 1},
		{`{"value": "1_000"}`, 1000},
		{`{"value": "1.0"}`, 1},
	}
	for _, tc := range cases {
		got, errs := decodeIntValue(t, tc.raw)
		if len(errs) != 0 || got != tc.want {
			t.Errorf("decode %s = (%d, %+v), want %d", tc.raw, got, errs, tc.want)
		}
	}
}

func TestCheckNumberAppliesNumericMinMax(t *testing.T) {
	type payload struct {
		Progress int64 `json:"progress" v:"min=0,max=100"`
	}
	decode := func(raw string) (int64, []FieldError) {
		var dst payload
		return dst.Progress, DecodeJSONBody([]byte(raw), &dst, []any{"body"})
	}

	_, errs := decode(`{"progress": 101}`)
	if !hasErrorType(errs, "less_than_equal") {
		t.Fatalf("progress=101 应报 less_than_equal，got %+v", errs)
	}
	if len(errs) == 0 {
		t.Fatal("progress=101 应报错")
	}
	if le, ok := errs[0].Ctx["le"].(int64); !ok || le != 100 {
		t.Fatalf("progress=101 的 ctx.le 应为 100，got %+v", errs)
	}

	_, errs = decode(`{"progress": 20}`)
	if len(errs) != 0 {
		t.Fatalf("progress=20 应通过，got %+v", errs)
	}
}

func TestStringRejectsNULAndInvalidUTF8(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	var dst payload
	errs := DecodeJSONBody([]byte(`{"name": "a\u0000b"}`), &dst, []any{"body"})
	if !hasErrorType(errs, "string_contains_nul") {
		t.Fatalf("含 NUL 的请求体应报 string_contains_nul，got %+v", errs)
	}

	d := &decoder{}
	d.checkString("\xff", []any{"query", "keyword"}, &rules{})
	if !hasErrorType(d.errs, "string_invalid_encoding") {
		t.Fatalf("非法 UTF-8 应报 string_invalid_encoding，got %+v", d.errs)
	}
}

func TestParamsCheckStrAlwaysChecksNULAndUTF8(t *testing.T) {
	p := &Params{}
	p.checkStr([]any{"query", "keyword"}, "a\x00b", "")
	if err := p.Err(); err == nil {
		t.Fatal("空 tag 的查询参数也应拒绝 NUL")
	}

	p = &Params{}
	p.checkStr([]any{"query", "keyword"}, "\xff", "")
	if err := p.Err(); err == nil {
		t.Fatal("空 tag 的查询参数也应拒绝非法 UTF-8")
	}

	p = &Params{}
	p.checkStr([]any{"query", "keyword"}, "接触器", "")
	if err := p.Err(); err != nil {
		t.Fatalf("合法字符串不应报错：%v", err)
	}
}

func TestFloatToInt64RangeGuard(t *testing.T) {
	const maxInt64PlusOne = 9223372036854775808.0
	cases := []struct {
		in   float64
		want int64
		ok   bool
	}{
		{maxInt64PlusOne - 1024, 9223372036854774784, true},
		{maxInt64PlusOne, 0, false},
		{-maxInt64PlusOne, -9223372036854775808, true},
		{-maxInt64PlusOne - 2048, 0, false},
	}
	for _, tc := range cases {
		got, ok := floatToInt64(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("floatToInt64(%v) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

// 保证 json.Number 路径与字符串路径结果一致。
func TestParseIntAnyFromJSONNumber(t *testing.T) {
	if n, ok := parseIntAny(json.Number("1.0")); !ok || n != 1 {
		t.Fatalf("json.Number(1.0) = (%d, %v)", n, ok)
	}
	if _, ok := parseIntAny(json.Number("12345678901234567890")); ok {
		t.Fatal("20 位整数不应解析成功")
	}
	if _, ok := parseIntAny(json.Number("-9223372036854775809")); ok {
		t.Fatal("低于 int64 下限的 JSON 数字不应解析成功")
	}
}
