package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func testHighlightColor() ui.Color { return ui.RGBA(255, 200, 0, 1) }

func TestHighlightSpansMarksSubstringAndSubsequence(t *testing.T) {
	spans := highlightSpans("发布计划", []string{"发计"}, testHighlightColor())
	highlighted := ""
	for _, s := range spans {
		if s.Background.A > 0 {
			highlighted += s.Text
		}
	}
	if highlighted != "发计" {
		t.Fatalf("highlighted = %q, want 发计", highlighted)
	}
	spans = highlightSpans("JIGUANG5 notes JIGUANG10", []string{"jiguang"}, testHighlightColor())
	highlighted = ""
	for _, s := range spans {
		if s.Background.A > 0 {
			highlighted += s.Text
		}
	}
	if highlighted != "JIGUANGJIGUANG" {
		t.Fatalf("highlighted = %q, want both occurrences", highlighted)
	}
}
