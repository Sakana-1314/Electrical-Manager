package agent

import (
	"encoding/json"
	"net"
	"strings"
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
)

func TestLedgerImageRefRoundTripAndValidation(t *testing.T) {
	token := encodeLedgerImageRef(42, "file-uuid")
	got, te := decodeLedgerImageRef(token, 42)
	if te != nil || got != "file-uuid" {
		t.Fatalf("decode image ref = %q, %v", got, te)
	}
	if _, te := decodeLedgerImageRef(token, 43); te == nil || te.Code != "REF_INVALID" {
		t.Fatalf("cross-item image ref should be invalid, got %v", te)
	}
	if _, te := decodeLedgerImageRef(token+"x", 42); te == nil || te.Code != "REF_INVALID" {
		t.Fatalf("tampered image ref should be invalid, got %v", te)
	}
}

func TestResolveLedgerTagNormalizesPathAndReportsAmbiguity(t *testing.T) {
	entries := []ledgerTagEntry{
		{ID: 1, Name: "配电柜", Path: "配电柜", Level: 1},
		{ID: 2, ParentID: ptrInt(1), Name: "低压柜", Path: "配电柜 / 低压柜", Level: 2},
		{ID: 3, ParentID: ptrInt(1), Name: "低压柜", Path: "配电柜 / 高压柜 / 低压柜", Level: 3},
	}
	got, te := resolveLedgerTag(entries, "配电柜/低压柜")
	if te != nil || got.ID != 2 {
		t.Fatalf("normalized path resolve = %+v, %v", got, te)
	}
	if _, te := resolveLedgerTag(entries, "低压柜"); te == nil || te.Code != "TAG_AMBIGUOUS" {
		t.Fatalf("duplicate leaf name should be ambiguous, got %v", te)
	}
	if _, te := resolveLedgerTag(entries, "不存在"); te == nil || te.Code != "TAG_NOT_FOUND" {
		t.Fatalf("missing tag should be TAG_NOT_FOUND, got %v", te)
	}
}

func ptrInt(v int64) *int64 { return &v }

func TestLedgerUpdateArgsDecodeAndValidation(t *testing.T) {
	var args ledgerUpdateItemArgs
	raw := `{"ref":"r","version":2,"fields":{"quantity":3,"usage":"备用"},"clear_fields":["remark"],"add_tags":["配电柜"]}`
	if err := decodeToolArgs(json.RawMessage(raw), &args); err != nil {
		t.Fatalf("valid ledger update args rejected: %v", err)
	}
	if args.Fields == nil || args.Fields.Quantity == nil || *args.Fields.Quantity != 3 ||
		args.Fields.Usage == nil || *args.Fields.Usage != "备用" || len(args.ClearFields) != 1 {
		t.Fatalf("unexpected decoded args: %+v", args)
	}
	if err := decodeToolArgs(json.RawMessage(`{"ref":"r","version":2,"fields":{"name":"   "}}`), &ledgerUpdateItemArgs{}); err == nil {
		t.Fatal("blank name should fail validation")
	}
	if err := decodeToolArgs(json.RawMessage(`{"ref":"r","version":2,"fields":{"unknown":1}}`), &ledgerUpdateItemArgs{}); err == nil {
		t.Fatal("unknown fields should be rejected")
	}
	if err := decodeToolArgs(json.RawMessage(`{"ref":"r","version":0}`), &ledgerUpdateItemArgs{}); err == nil {
		t.Fatal("version must be >= 1")
	}
}

func TestDisallowedImageIP(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.2", "169.254.169.254", "100.64.0.1", "::1"} {
		if !disallowedImageIP(net.ParseIP(raw)) {
			t.Errorf("%s should be blocked", raw)
		}
	}
	if disallowedImageIP(net.ParseIP("8.8.8.8")) {
		t.Fatal("public IP should be allowed")
	}
}

func TestLedgerViewsDoNotExposeInternalIDs(t *testing.T) {
	r := schema.LedgerItemRead{
		ID: 9, Name: "电机", ModelSpec: "YKK", Quantity: 1, UnitName: "台", Usage: "备用",
		TagIDs: []int64{7}, Tags: []schema.LedgerTagRefRead{{ID: 7, Name: "电动机", Path: "电动机"}},
		Images:  []schema.FileObjectRead{{ID: "file-uuid", OriginalName: "a.png", MimeType: "image/png"}},
		Version: 3,
	}
	caller := Caller{Permissions: domain.PermLedgerRead | domain.PermLedgerWrite}
	out := ledgerItemDetail(r, caller)
	b, _ := json.Marshal(out)
	text := string(b)
	for _, forbidden := range []string{`"id"`, `"tag_ids"`, `"file_id"`, `"image_ids"`} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("ledger detail leaked %s: %s", forbidden, text)
		}
	}
	if !strings.Contains(text, `"image_ref"`) || !strings.Contains(text, `"tags":["电动机"]`) {
		t.Fatalf("ledger detail missing ref/path: %s", text)
	}
	if !strings.Contains(text, `"/api/v1/files/images/file-uuid"`) {
		t.Fatalf("ledger detail missing display url: %s", text)
	}
}
