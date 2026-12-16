package purchaserequest

import (
	"regexp"
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
)

func TestQuantityText(t *testing.T) {
	cases := map[string]string{"10.0": "10", "2.5": "2.5", "0.0": "0", "100": "1", "3.50": "3.5"}
	for in, want := range cases {
		if got := QuantityText(jtype.MustDecimal(in)); got != want {
			t.Errorf("QuantityText(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultPurchaseOrderNoFormat(t *testing.T) {
	if got := DefaultPurchaseOrderNo(); !regexp.MustCompile(`^申购 \d{4}/[1-9]\d?/[1-9]\d?$`).MatchString(got) {
		t.Fatalf("unexpected default order no %q", got)
	}
}

func TestLineTextFallsBackToHeader(t *testing.T) {
	line := "P148船 德盛惠达"
	head := "IP209"
	if got := lineText(&line, &head); got == nil || *got != line {
		t.Fatalf("line value = %v", got)
	}
	blank := "   "
	if got := lineText(&blank, &head); got == nil || *got != head {
		t.Fatalf("blank line should fall back to header, got %v", got)
	}
	if got := lineText(nil, &head); got == nil || *got != head {
		t.Fatalf("nil line should fall back to header, got %v", got)
	}
	if got := lineText(nil, nil); got != nil {
		t.Fatalf("no value should stay nil, got %v", got)
	}
}
