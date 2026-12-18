package codelib

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
)

func TestNormalizeHeader(t *testing.T) {
	for in, want := range map[string]string{
		"编码":     CodeHeader,
		" 物料编码 ": CodeHeader,
		"物料名称":   NameHeader,
		"型号":     ModelHeader,
		"型号\t":   ModelHeader,
		"规格型号":   ModelHeader,
		"单位":     UnitHeader,
		"计量单位":   UnitHeader,
		"记账单位名称": UnitHeader,
		"旧物料编码":  "旧物料编码",
		"设备厂商":   "设备厂商",
	} {
		if got := normalizeHeader(in); got != want {
			t.Errorf("normalizeHeader(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseRowsOldTemplate(t *testing.T) {
	rows := [][]any{
		{"备注", "编码", "名称", "型号", "记账单位名称"},
		{"", "C011-00001", "吨袋", "Φ115×120cm", "个"},
		{"", "", "", "", ""},
		{"", "N004-00006", "", "", "kg"},
	}
	parsed, excluded, err := ParseRows(rows)
	if err != nil {
		t.Fatalf("ParseRows: %v", err)
	}
	if excluded != 0 {
		t.Errorf("excluded = %d, want 0", excluded)
	}
	if len(parsed) != 2 {
		t.Fatalf("len = %d, want 2", len(parsed))
	}
	first := parsed[0]
	if first.MaterialCode != "C011-00001" || first.Name == nil || *first.Name != "吨袋" ||
		first.ModelSpec == nil || *first.ModelSpec != "Φ115×120cm" || first.UnitName != "个" {
		t.Errorf("first row = %+v", first)
	}
	if first.ConvertedUnitPrice != nil || first.ReferenceUSDPriceColumn {
		t.Errorf("old template should not carry USD price column: %+v", first)
	}
	if parsed[1].Name != nil || parsed[1].ModelSpec != nil || parsed[1].UnitName != "kg" {
		t.Errorf("second row = %+v", parsed[1])
	}
}

// TestParseRowsWarehouseExport 覆盖仓储管理导出的物料编码表：表头叫法与旧模板不同，
// 「型号」列头还带尾部 Tab，其余多余列全部忽略；名称以 (停) 结尾的停用编码自动排除。
func TestParseRowsWarehouseExport(t *testing.T) {
	rows := [][]any{
		{"序号", "物料编码", "物料名称", "旧物料编码", "物料大类", "物料小类", "型号\t", "单位", "启用状态", "资产类型", "是否一次性申购", "参考美元单价", "原厂件号", "适配设备型号", "设备厂商"},
		{"1", "C011-00001", "吨袋(停)", "L110501-00001", "包装储运物资", "生产用包装", "Φ115×120cm", "个", "停用", "非资产", "否", "11.428571428571429", "", "", ""},
		{"2", "C011-00002", "吨袋", "L110501-00002", "包装储运物资", "生产用包装", "Φ115×120cm", "个", "启用", "非资产", "否", "11.428571428571429", "", "", ""},
		{"3", "N004-00012", "葡萄糖酸钠（停）", "L110301-00015", "生产原料及产品", "小宗辅料", "98.5%\\25kg/袋", "kg", "停用", "非资产", "否", "", "", "", ""},
		{"4", "N004-00013", "葡萄糖酸钠", "L110301-00016", "生产原料及产品", "小宗辅料", "98.5%\\25kg/袋", "kg", "启用", "非资产", "否", "", "", "", ""},
	}
	parsed, excluded, err := ParseRows(rows)
	if err != nil {
		t.Fatalf("ParseRows: %v", err)
	}
	if excluded != 2 {
		t.Errorf("excluded = %d, want 2", excluded)
	}
	if len(parsed) != 2 {
		t.Fatalf("len = %d, want 2", len(parsed))
	}
	if parsed[0].MaterialCode != "C011-00002" || parsed[0].Name == nil || *parsed[0].Name != "吨袋" ||
		parsed[0].ModelSpec == nil || *parsed[0].ModelSpec != "Φ115×120cm" || parsed[0].UnitName != "个" {
		t.Errorf("first row = %+v", parsed[0])
	}
	if parsed[0].ConvertedUnitPrice == nil || parsed[0].ConvertedUnitPrice.String() != "80" ||
		!parsed[0].ReferenceUSDPriceColumn {
		t.Errorf("first row converted price = %+v", parsed[0])
	}
	if parsed[1].MaterialCode != "N004-00013" || parsed[1].UnitName != "kg" {
		t.Errorf("second row = %+v", parsed[1])
	}
	if parsed[1].ConvertedUnitPrice != nil || !parsed[1].ReferenceUSDPriceColumn {
		t.Errorf("second row converted price should be empty: %+v", parsed[1])
	}
}

func TestParseRowsReferenceUSDPriceZeroAndBlank(t *testing.T) {
	rows := [][]any{
		{"物料编码", "物料名称", "型号", "单位", "参考美元单价"},
		{"A001", "物资一", "M1", "个", "0.00"},
		{"A002", "物资二", "M2", "个", "12.5"},
		{"A003", "物资三", "M3", "个", ""},
	}
	parsed, _, err := ParseRows(rows)
	if err != nil {
		t.Fatalf("ParseRows: %v", err)
	}
	if len(parsed) != 3 || !parsed[0].ReferenceUSDPriceColumn {
		t.Fatalf("parsed = %+v", parsed)
	}
	if parsed[0].ConvertedUnitPrice == nil || !parsed[0].ConvertedUnitPrice.IsZero() {
		t.Errorf("zero price should be parsed as zero: %+v", parsed[0])
	}
	if parsed[1].ConvertedUnitPrice == nil || parsed[1].ConvertedUnitPrice.String() != "87.5" {
		t.Errorf("converted price = %+v", parsed[1])
	}
	if parsed[2].ConvertedUnitPrice != nil {
		t.Errorf("blank price should be nil: %+v", parsed[2])
	}
}

func TestParseRowsSkipsStoppedBeforeValidation(t *testing.T) {
	rows := [][]any{
		{"物料编码", "物料名称", "型号\t", "单位"},
		// 停用行缺单位也不报错；停用行重复编码也不参与去重
		{"C011-00001", "吨袋(停)", "Φ115×120cm", ""},
		{"C011-00001", " 吨袋 (停) ", "Φ115×120cm", "个"},
		{"C011-00001", "吨袋", "Φ115×120cm", "个"},
	}
	parsed, excluded, err := ParseRows(rows)
	if err != nil {
		t.Fatalf("ParseRows: %v", err)
	}
	if excluded != 2 || len(parsed) != 1 || parsed[0].Name == nil || *parsed[0].Name != "吨袋" {
		t.Fatalf("parsed = %+v, excluded = %d", parsed, excluded)
	}
}

func TestParseRowsTruncatesLongModelSpec(t *testing.T) {
	long := strings.Repeat("型", 300)
	rows := [][]any{
		{"物料编码", "物料名称", "型号\t", "单位"},
		{"A001", "长型号", long, "个"},
		{"A002", "短型号", "10×20mm", "个"},
	}
	parsed, _, err := ParseRows(rows)
	if err != nil {
		t.Fatalf("ParseRows: %v", err)
	}
	if !parsed[0].ModelSpecTruncated || parsed[0].ModelSpec == nil {
		t.Fatalf("first row should be truncated: %+v", parsed[0])
	}
	if n := utf8.RuneCountInString(*parsed[0].ModelSpec); n != maxModelSpec {
		t.Errorf("model spec length = %d, want %d", n, maxModelSpec)
	}
	if parsed[1].ModelSpecTruncated {
		t.Errorf("second row should not be truncated: %+v", parsed[1])
	}
}

func TestParseRowsErrors(t *testing.T) {
	cases := []struct {
		name string
		rows [][]any
		code string
	}{
		{
			name: "缺少表头",
			rows: [][]any{{"物料编码", "物料名称", "型号"}},
			code: "MATERIAL_CODE_IMPORT_HEADERS_MISSING",
		},
		{
			name: "缺少编码",
			rows: [][]any{
				{"物料编码", "物料名称", "型号\t", "单位"},
				{"", "吨袋", "Φ115×120cm", "个"},
			},
			code: "MATERIAL_CODE_IMPORT_CODE_REQUIRED",
		},
		{
			name: "缺少单位",
			rows: [][]any{
				{"物料编码", "物料名称", "型号\t", "单位"},
				{"C011-00001", "吨袋", "Φ115×120cm", ""},
			},
			code: "MATERIAL_CODE_IMPORT_UNIT_REQUIRED",
		},
		{
			name: "编码重复",
			rows: [][]any{
				{"物料编码", "物料名称", "型号\t", "单位"},
				{"C011-00001", "吨袋", "Φ115×120cm", "个"},
				{"C011-00001", "吨袋", "Φ115×120cm", "个"},
			},
			code: "MATERIAL_CODE_IMPORT_DUPLICATE",
		},
		{
			name: "没有数据",
			rows: [][]any{{"物料编码", "物料名称", "型号\t", "单位"}},
			code: "MATERIAL_CODE_IMPORT_EMPTY",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := ParseRows(c.rows)
			var ae *apperr.Error
			if !errors.As(err, &ae) || ae.Code != c.code {
				t.Fatalf("err = %v, want %s", err, c.code)
			}
		})
	}
}
