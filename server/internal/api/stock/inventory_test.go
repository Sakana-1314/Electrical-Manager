package stock

import (
	"testing"
	"time"
)

func TestQueryTime(t *testing.T) {
	ptr := func(s string) *string { return &s }
	cases := []struct {
		name  string
		input *string
		want  time.Time
	}{
		{name: "空值", input: nil},
		{name: "8 位日期", input: ptr("20260717"), want: time.Date(2026, 7, 17, 0, 0, 0, 0, time.UTC)},
		{name: "毫秒时间戳", input: ptr("1784246400000"), want: time.Date(2026, 7, 17, 0, 0, 0, 0, time.UTC)},
		{
			name:  "带偏移 ISO",
			input: ptr("2026-07-17T08:00:00+08:00"),
			want:  time.Date(2026, 7, 17, 0, 0, 0, 0, time.UTC),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := queryTime(tc.input)
			if err != nil {
				t.Fatalf("queryTime error: %v", err)
			}
			if tc.input == nil || *tc.input == "" {
				if got != nil {
					t.Fatalf("got %v, want nil", got)
				}
				return
			}
			if got == nil || !got.Equal(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}

	if _, err := queryTime(ptr("20261301")); err == nil {
		t.Fatal("非法 8 位日期应返回校验错误")
	}
}
