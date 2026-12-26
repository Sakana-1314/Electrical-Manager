package sharecard

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func testInt(v int) *int { return &v }

func TestRenderDimensionsAndContent(t *testing.T) {
	data, err := Render(Card{
		TopLine:       "2026/12/26 10:00",
		Tags:          []Tag{{Text: "正常", Theme: TagSuccess}},
		Title:         "交流接触器 CJX2-2510 及配套辅助触头组件",
		TitleTags:     []Tag{{Text: "紧急", Theme: TagWarning}},
		Subtitle:      "CJX2-2510 AC220V 50Hz",
		Note:          "最低库存 2 个",
		Footer:        []FooterBlock{{Label: "需求日期", Value: "2026/12/30"}, {Label: "计划数量", Value: "12.5", Unit: "个", Emphasis: true}},
		TitleMaxLines: 2,
	})
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if img.Bounds().Dx() != imageW || img.Bounds().Dy() != imageH {
		t.Fatalf("unexpected size: %v", img.Bounds())
	}
	if len(data) < 1000 {
		t.Fatalf("render output too small: %d", len(data))
	}
}

func TestParseLangAndHelpers(t *testing.T) {
	if ParseLang("id-ID") != LangID || ParseLang("in_ID") != LangID || ParseLang("zh-CN") != LangZH || ParseLang("") != LangZH {
		t.Fatal("unexpected locale parsing")
	}
	if Present(" - ") != "" || Present("\\") != "" || Present(" E011 ") != "E011" {
		t.Fatal("unexpected placeholder cleanup")
	}
	if DateLabel("2026-12-26") != "2026/12/26" {
		t.Fatal("unexpected date label")
	}
}

func TestRenderPreviewWhenRequested(t *testing.T) {
	dir := os.Getenv("SHARECARD_PREVIEW_DIR")
	if dir == "" {
		t.Skip("SHARECARD_PREVIEW_DIR not set")
	}
	cards := map[string]Card{
		"plan.png": {
			TopLine:       "",
			Title:         "交流接触器",
			TitleTags:     []Tag{{Text: "紧急", Theme: TagWarning}},
			Subtitle:      "CJX2-2510 AC220V 50Hz",
			Footer:        []FooterBlock{{Label: "需求日期", Value: "2026/12/30"}, {Label: "计划数量", Value: "12.5", Unit: "个", Emphasis: true}},
			TitleMaxLines: 2,
		},
		"material.png": {
			Title:     "交流接触器",
			TitleTags: []Tag{{Text: "低库存", Theme: TagWarning}},
			Subtitle:  "CJX2-2510 AC220V 50Hz",
			Note:      "最低库存 5 个",
			Footer:    []FooterBlock{{Label: "当前库存", Value: "12", Unit: "个", Emphasis: true}},
		},
		"hazard.png": {
			TopLine:       "2026/12/20",
			Tags:          []Tag{{Text: "逾期", Theme: TagDanger}, {Text: "待整改", Theme: TagWarning}},
			Title:         "1#回转窑主电机控制柜内接线端子松动，存在发热打火隐患，需要尽快安排停电检查并紧固",
			MetaTags:      []Tag{{Text: "重大隐患", Theme: TagDanger}},
			MetaNote:      "电气 / 接线松动",
			TitleMaxLines: 4,
		},
		"work.png": {
			TopLine:  "2026/12/22",
			Tags:     []Tag{{Text: "未完成", Theme: TagWarning}},
			Title:    "完成 1#窑尾收尘风机电机检查与紧固",
			Footer:   []FooterBlock{{Label: "完成度"}},
			Progress: testInt(66),
		},
		"operation.png": {
			TopLine:  "2026/12/26 10:00",
			Tags:     []Tag{{Text: "冲销流水", Theme: TagPrimary}, {Text: "入库", Theme: TagSuccess}},
			Title:    "IN20261226000001",
			Subtitle: "1#回转窑控制柜检修",
			Footer:   []FooterBlock{{Label: "操作人", Value: "李建军"}, {Label: "物资明细", Value: "3 项物资"}},
		},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, card := range cards {
		data, err := Render(card)
		if err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
