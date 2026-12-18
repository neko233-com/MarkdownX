package app

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// matchRuneMask marks the runes of text matched by the fuzzy words used by
// quick open and global search: every occurrence of a word as a substring, or
// its greedy subsequence when it is not a substring.
func matchRuneMask(text string, words []string) []bool {
	runes := []rune(text)
	lower := make([]rune, len(runes))
	for i, r := range runes {
		lower[i] = unicode.ToLower(r)
	}
	marked := make([]bool, len(runes))
	for _, word := range words {
		wr := []rune(strings.ToLower(word))
		if len(wr) == 0 {
			continue
		}
		found := false
		for pos := 0; pos+len(wr) <= len(lower); {
			at := -1
			for i := pos; i+len(wr) <= len(lower); i++ {
				match := true
				for j := range wr {
					if lower[i+j] != wr[j] {
						match = false
						break
					}
				}
				if match {
					at = i
					break
				}
			}
			if at < 0 {
				break
			}
			for j := range wr {
				marked[at+j] = true
			}
			found = true
			pos = at + len(wr)
		}
		if found {
			continue
		}
		pos := 0
		for _, want := range wr {
			for pos < len(lower) && lower[pos] != want {
				pos++
			}
			if pos >= len(lower) {
				break
			}
			marked[pos] = true
			pos++
		}
	}
	return marked
}

// highlightSpans splits text into spans whose fuzzy matches carry a highlight.
func highlightSpans(text string, words []string, highlight ui.Color) []ui.Span {
	runes := []rune(text)
	marked := matchRuneMask(text, words)
	var spans []ui.Span
	start := 0
	for i := 1; i <= len(runes); i++ {
		if i < len(runes) && marked[i] == marked[start] {
			continue
		}
		span := ui.Span{Text: string(runes[start:i])}
		if marked[start] {
			span.Background = highlight
		}
		spans = append(spans, span)
		start = i
	}
	return spans
}
