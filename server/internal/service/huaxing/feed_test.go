package huaxing

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
)

func strPtr(s string) *string { return &s }

func TestPrefixAlphabetSize(t *testing.T) {
	if len(prefixAlphabet) != 92 {
		t.Fatalf("prefixAlphabet length = %d, want 92", len(prefixAlphabet))
	}
	if len(feedAlphabet) != 64 {
		t.Fatalf("feedAlphabet length = %d, want 64", len(feedAlphabet))
	}
}

func TestPeriodicToken(t *testing.T) {
	prev := config.S.JWTSecret
	config.S.JWTSecret = "test-secret-that-is-long-enough-123456"
	defer func() { config.S.JWTSecret = prev }()

	now := time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)
	token, expires := CreatePeriodicToken(42, now)
	if !expires.After(now) {
		t.Fatalf("expires = %v, want after now", expires)
	}
	if !ValidatePeriodicToken(token, now) {
		t.Fatal("fresh token must be valid")
	}
	if ValidatePeriodicToken(token+"x", now) {
		t.Fatal("tampered token must be invalid")
	}
	if ValidatePeriodicToken(token, expires.Add(time.Second)) {
		t.Fatal("expired token must be invalid")
	}
	if ValidatePeriodicToken("", now) {
		t.Fatal("empty token must be invalid")
	}
	config.S.JWTSecret = "another-secret-that-is-long-enough-987654"
	if ValidatePeriodicToken(token, now) {
		t.Fatal("token signed with another secret must be invalid")
	}
}

type decodedFeedRow struct {
	ID     int64
	Values [10]*string
}

type decodedFeed struct {
	LastImportAt string
	Rows         []decodedFeedRow
}

// decodePeriodicFeedForTest 按小程序端同一规则解码，用于校验编码结果。
func decodePeriodicFeedForTest(t *testing.T, raw []byte) decodedFeed {
	t.Helper()
	var payload feedPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload.V != feedVersion {
		t.Fatalf("version = %d", payload.V)
	}
	if len(payload.F) != len(feedFields) {
		t.Fatalf("fields = %v", payload.F)
	}
	dicts := make([][]*string, len(payload.D))
	widths := make([]int, len(payload.D))
	for fi, entries := range payload.D {
		dict := []*string{nil}
		prev := []uint16{}
		for _, entry := range entries {
			if entry == "" {
				t.Fatalf("empty dict entry at field %d", fi)
			}
			first := strings.IndexByte(prefixAlphabet, entry[0])
			if first < 0 {
				t.Fatalf("bad prefix marker %q", entry[0])
			}
			pos := 1
			prefixLen := first
			if first == prefixEscape {
				if len(entry) < 3 {
					t.Fatalf("short escaped entry %q", entry)
				}
				q := strings.IndexByte(prefixAlphabet, entry[1])
				r := strings.IndexByte(prefixAlphabet, entry[2])
				if q < 0 || r < 0 {
					t.Fatalf("bad escaped prefix %q", entry)
				}
				prefixLen = prefixEscape + q*len(prefixAlphabet) + r
				pos = 3
			}
			if prefixLen > len(prev) {
				t.Fatalf("prefix %d exceeds previous length %d", prefixLen, len(prev))
			}
			suffixUnits := utf16.Encode([]rune(entry[pos:]))
			units := append(append([]uint16{}, prev[:prefixLen]...), suffixUnits...)
			value := string(utf16.Decode(units))
			dict = append(dict, &value)
			prev = units
		}
		dicts[fi] = dict
		width := 1
		for (1 << width) < len(dict) {
			width++
		}
		widths[fi] = width
	}

	// 读取位流
	rawChars := payload.R
	pos := 0
	var acc uint64
	var bitCount uint
	readBits := func(n uint, field int) int {
		for bitCount < n {
			if pos >= len(rawChars) {
				t.Fatalf("packed rows truncated at field %d", field)
			}
			idx := strings.IndexByte(feedAlphabet, rawChars[pos])
			if idx < 0 {
				t.Fatalf("bad packed char %q", rawChars[pos])
			}
			pos++
			acc = (acc << 6) | uint64(idx)
			bitCount += 6
		}
		bitCount -= n
		value := int((acc >> bitCount) & ((1 << n) - 1))
		acc &= (1 << bitCount) - 1
		return value
	}

	rows := make([]decodedFeedRow, payload.N)
	for ri := range rows {
		for fi := range feedFields {
			idx := readBits(uint(widths[fi]), fi)
			if idx < 0 || idx >= len(dicts[fi]) {
				t.Fatalf("row %d field %d index %d out of range %d", ri, fi, idx, len(dicts[fi]))
			}
			v := dicts[fi][idx]
			if v != nil {
				copied := *v
				v = &copied
			}
			rows[ri].Values[fi] = v
		}
		if payload.I != nil {
			rows[ri].ID = payload.I[ri]
		} else {
			rows[ri].ID = payload.B + int64(ri)
		}
	}
	return decodedFeed{LastImportAt: payload.T, Rows: rows}
}

func TestPeriodicFeedEncodingRoundTrip(t *testing.T) {
	longPrefix := strings.Repeat("长型号前缀", 20) // 120 字符，公共前缀超过 90 触发转义
	date1 := jtype.NewDate(2026, 1, 5)
	date2 := jtype.NewDate(2026, 2, 10)
	qty1 := jtype.MustDecimal("10")
	qty2 := jtype.MustDecimal("2.5")
	rows := []model.HuaxingInventory{
		{
			ID: 100, FirstInboundDate: &date1, Warehouse: strPtr("P03电气仓"), MaterialCode: strPtr("E011-001"),
			Name: strPtr("交流接触器"), ModelSpec: strPtr("含\"引号\"与\\反斜杠\n换行 <&>"),
			Quantity: &qty1, UnitName: strPtr("个"), Purchaser: strPtr("吴冰"),
			PurchaseDepartment: strPtr("设备管理部"), SubitemNoName: strPtr("305-硫酸厂"),
		},
		{
			ID: 102, FirstInboundDate: nil, Warehouse: strPtr(""), MaterialCode: strPtr("L012-002"),
			Name: strPtr("内丝三通"), ModelSpec: strPtr(longPrefix + "A"),
			Quantity: &qty2, UnitName: nil, Purchaser: nil,
			PurchaseDepartment: strPtr("生产调度中心"), SubitemNoName: nil,
		},
		{
			ID: 105, FirstInboundDate: &date2, Warehouse: strPtr("P05综合仓"), MaterialCode: strPtr("E011-001"),
			Name: strPtr("内丝三通"), ModelSpec: strPtr(longPrefix + "B"),
			Quantity: nil, UnitName: strPtr("个"), Purchaser: strPtr("夏军"),
			PurchaseDepartment: strPtr("设备管理部"), SubitemNoName: strPtr("含😀表情"),
		},
	}
	raw, err := encodePeriodicFeed(rows, "2026-12-25T02:33:18+00:00")
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if len(raw) > FeedMaxBytes {
		t.Fatalf("payload too large: %d", len(raw))
	}
	decoded := decodePeriodicFeedForTest(t, raw)
	if decoded.LastImportAt != "2026-12-25T02:33:18+00:00" {
		t.Fatalf("last import = %q", decoded.LastImportAt)
	}
	if len(decoded.Rows) != len(rows) {
		t.Fatalf("rows = %d", len(decoded.Rows))
	}
	for ri, want := range rows {
		got := decoded.Rows[ri]
		if got.ID != want.ID {
			t.Fatalf("row %d id = %d, want %d", ri, got.ID, want.ID)
		}
		for fi := range feedFields {
			wantValue := feedValue(&want, fi)
			gotValue := got.Values[fi]
			if (wantValue == nil) != (gotValue == nil) {
				t.Fatalf("row %d field %s null mismatch: want %v got %v", ri, feedFields[fi], wantValue, gotValue)
			}
			if wantValue != nil && *wantValue != *gotValue {
				t.Fatalf("row %d field %s = %q, want %q", ri, feedFields[fi], *gotValue, *wantValue)
			}
		}
	}

	// 连续 id 时不应携带完整 id 列表。
	contiguous := []model.HuaxingInventory{{ID: 7, MaterialCode: strPtr("A")}, {ID: 8, MaterialCode: strPtr("B")}}
	rawContiguous, err := encodePeriodicFeed(contiguous, "")
	if err != nil {
		t.Fatalf("encode contiguous: %v", err)
	}
	var payload feedPayload
	if err := json.Unmarshal(rawContiguous, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.I != nil || payload.B != 7 || payload.N != 2 {
		t.Fatalf("contiguous payload ids: base=%d n=%d i=%v", payload.B, payload.N, payload.I)
	}
	if !strings.Contains(string(rawContiguous), `"r":"`) {
		t.Fatalf("payload missing packed rows: %s", rawContiguous)
	}
	// 空表也能生成合法载荷。
	empty, err := encodePeriodicFeed(nil, "")
	if err != nil {
		t.Fatalf("encode empty: %v", err)
	}
	var emptyPayload map[string]any
	if err := json.Unmarshal(empty, &emptyPayload); err != nil {
		t.Fatalf("empty payload invalid json: %v", err)
	}
	if emptyPayload["n"].(float64) != 0 {
		t.Fatalf("empty n = %v", emptyPayload["n"])
	}
}
