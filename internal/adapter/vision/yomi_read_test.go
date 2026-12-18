//go:build darwin || linux || windows

package vision

import (
	"image"
	"slices"
	"testing"

	"github.com/y3owk1n/yomi"
)

func TestReadingOrder(t *testing.T) {
	tests := []struct {
		name   string
		screen []string
		want   []string
	}{
		{
			"a left-to-right line keeps its order",
			[]string{labelSave, "your", "changes"},
			[]string{labelSave, "your", "changes"},
		},
		{
			"an Arabic line reads right to left",
			[]string{"التغييرات", "واحفظ", "الإعدادات", "افتح", "العربية:"},
			[]string{"العربية:", "افتح", "الإعدادات", "واحفظ", "التغييرات"},
		},
		{
			"a run of Latin words in an Arabic line keeps its order",
			[]string{"اليوم", "Neru", "Go", "يستخدم"},
			[]string{"يستخدم", "Neru", "Go", "اليوم"},
		},
		{
			"a Hebrew line with a number reads right to left",
			[]string{"2026", "בשנת", "פתח"},
			[]string{"פתח", "בשנת", "2026"},
		},
		{
			"an English line with one Arabic word stays left to right",
			[]string{"Open", "العربية", "settings", "now"},
			[]string{"Open", "العربية", "settings", "now"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := readingOrder(tt.screen); !slices.Equal(got, tt.want) {
				t.Errorf("readingOrder(%q) = %q, want %q", tt.screen, got, tt.want)
			}
		})
	}
}

func TestYomiSymbols(t *testing.T) {
	box := func(left int) image.Rectangle { return image.Rect(left, 0, left+10, 20) }

	tests := []struct {
		name  string
		word  string
		chars []image.Rectangle
		want  []lineSymbol
	}{
		{
			"one symbol per Latin letter",
			"ab",
			[]image.Rectangle{box(0), box(10)},
			[]lineSymbol{{text: "a", ink: box(0)}, {text: "b", ink: box(10)}},
		},
		{
			"a Thai mark joins its letter",
			"สวัสดี",
			[]image.Rectangle{box(0), box(10), box(12), box(20), box(30), box(32)},
			[]lineSymbol{
				{text: "ส", ink: box(0)},
				{text: "วั", ink: box(10).Union(box(12))},
				{text: "ส", ink: box(20)},
				{text: "ดี", ink: box(30).Union(box(32))},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := []yomi.Line{{Words: []yomi.Word{{Text: tt.word, Chars: tt.chars}}}}
			if got := yomiSymbols(lines); !slices.Equal(got, tt.want) {
				t.Errorf("yomiSymbols(%q) = %v, want %v", tt.word, got, tt.want)
			}
		})
	}
}
