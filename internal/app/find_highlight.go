package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/neko233/markdownx/internal/doc"
)

// findHighlight is one match in the visible text of a block, current marked.
type findHighlight struct {
	start, end int
	current    bool
}

// blockFindHighlights lists the find matches of one block in the byte
// coordinates of its visible text. The block being edited as inline source has
// its markup shown, so its model offsets are projected into that view.
func (a *App) blockFindHighlights(b *doc.Block, visible string) []findHighlight {
	if !a.finding || len(a.matchHits) == 0 {
		return nil
	}
	hits := a.matchHits[b.ID]
	if len(hits) == 0 {
		return nil
	}
	var current findHit
	hasCurrent := a.matchIndex >= 0 && a.matchIndex < len(a.matches)
	if hasCurrent {
		current = a.matches[a.matchIndex]
	}
	inline := a.inlineFor(b)
	out := make([]findHighlight, 0, len(hits))
	for _, hit := range hits {
		start, end := hit.start, hit.end
		if inline != nil {
			start, end = inline.viewOffset(start), inline.viewOffset(end)
		}
		start, end = max(0, start), min(len(visible), end)
		if start >= end {
			continue
		}
		out = append(out, findHighlight{start: start, end: end, current: hasCurrent && hit == current})
	}
	return out
}

// lineOffsets lists the byte offset where each paragraph of text starts.
func lineOffsets(text string) []int {
	starts := make([]int, 1, strings.Count(text, "\n")+1)
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// applyFindHighlights splits spans so each matched range gets its background.
// The spans' text stays the same, so selection and pointer mapping still hold.
func applyFindHighlights(spans []ui.Span, paragraph int, starts []int, textLen int, highlights []findHighlight, matchColor, currentColor ui.Color) []ui.Span {
	if paragraph >= len(starts) {
		return spans
	}
	lineStart := starts[paragraph]
	lineEnd := textLen
	if paragraph+1 < len(starts) {
		lineEnd = starts[paragraph+1] - 1
	}
	type localRange struct {
		start, end int
		current    bool
	}
	var ranges []localRange
	for _, h := range highlights {
		start, end := max(h.start, lineStart), min(h.end, lineEnd)
		if start < end {
			ranges = append(ranges, localRange{start - lineStart, end - lineStart, h.current})
		}
	}
	if len(ranges) == 0 {
		return spans
	}
	total := 0
	for _, s := range spans {
		total += len(s.Text)
	}
	if total != lineEnd-lineStart {
		return spans
	}
	out := make([]ui.Span, 0, len(spans)+2*len(ranges))
	pos, ri := 0, 0
	for _, span := range spans {
		spanStart, spanEnd := pos, pos+len(span.Text)
		pos = spanEnd
		if len(span.Text) == 0 {
			out = append(out, span)
			continue
		}
		cursor := spanStart
		for cursor < spanEnd {
			for ri < len(ranges) && ranges[ri].end <= cursor {
				ri++
			}
			if ri >= len(ranges) || ranges[ri].start >= spanEnd {
				piece := span
				piece.Text = span.Text[cursor-spanStart:]
				out = append(out, piece)
				break
			}
			r := ranges[ri]
			if r.start > cursor {
				piece := span
				piece.Text = span.Text[cursor-spanStart : r.start-spanStart]
				out = append(out, piece)
				cursor = r.start
				continue
			}
			hiEnd := min(r.end, spanEnd)
			piece := span
			piece.Text = span.Text[cursor-spanStart : hiEnd-spanStart]
			piece.Background = matchColor
			if r.current {
				piece.Background = currentColor
			}
			out = append(out, piece)
			cursor = hiEnd
			if cursor >= r.end {
				ri++
			}
		}
	}
	return out
}
