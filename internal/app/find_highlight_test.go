package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFindHighlightsAllMatches(t *testing.T) {
	isolateConfig(t)
	a := newTestApp("JIGUANG1\n\nJIGUANG2\n\nJIGUANG3\n\n其他文字")
	a.finding = true
	a.findQuery = "jiguang"
	a.matchIndex = 1
	a.refreshMatches()
	if len(a.matches) != 3 {
		t.Fatalf("matches = %d, want 3", len(a.matches))
	}
	tr := ui.NewTester(a.View, 900, 680)
	tr.Frame()
	highlighted := 0
	current := ui.Color{}
	all := ui.Color{}
	for _, b := range a.core.Doc.Blocks {
		p := a.bufs[b.ID]
		if p == nil {
			continue
		}
		for _, span := range p.layouts[0].spans {
			if span.Background.A == 0 {
				continue
			}
			if !strings.EqualFold(strings.TrimSpace(span.Text), "JIGUANG") &&
				!strings.EqualFold(span.Text, "jiguang") {
				continue
			}
			highlighted++
			if highlighted == 1 {
				all = span.Background
			} else if span.Background != all {
				current = span.Background
			}
		}
	}
	if highlighted != 3 {
		t.Fatalf("highlighted spans = %d, want 3", highlighted)
	}
	if current == (ui.Color{}) || current == all {
		t.Fatalf("the current match is not distinct: all=%v current=%v", all, current)
	}
}
