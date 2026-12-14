package files

import (
	"testing"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

func TestImageDownloadName(t *testing.T) {
	// UTC 00:55 = 北京时间 08:55，文件名按北京时间生成。
	now := time.Date(2026, 12, 14, 0, 55, 0, 0, time.UTC)
	cases := []struct {
		name     string
		original string
		want     string
	}{
		{"保留原后缀", "source.jpg", "electrical_202612140855.jpg"},
		{"后缀统一小写", "IMG_20261214.PNG", "electrical_202612140855.png"},
		{"无后缀回落 PNG", "image", "electrical_202612140855.png"},
		{"路径分隔符不影响后缀", `C:\temp\shot.jpeg`, "electrical_202612140855.jpeg"},
		{"特殊字符后缀回落 PNG", "shot.a b", "electrical_202612140855.png"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			item := &model.FileObject{OriginalName: tc.original}
			if got := imageDownloadName(item, now); got != tc.want {
				t.Errorf("imageDownloadName(%q) = %q, want %q", tc.original, got, tc.want)
			}
		})
	}
}

func TestImageInlineContentDisposition(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 55, 0, 0, time.UTC)
	item := &model.FileObject{OriginalName: "source.jpg"}
	want := `inline; filename="electrical_202612140855.jpg"`
	if got := web.ContentDisposition("inline", imageDownloadName(item, now)); got != want {
		t.Fatalf("Content-Disposition = %q, want %q", got, want)
	}
}
