package mdxb

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// moduleIdentity serializes a URL query/fragment as a browser does, then
// encodes its identity.
func moduleIdentity(suffix string) string {
	if suffix == "" {
		return ""
	}
	suffix = strings.TrimRightFunc(suffix, func(r rune) bool { return r < 33 })
	suffix = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(suffix)
	query, fragment, hasFragment := strings.Cut(suffix, "#")
	const querySafe = "!$%&()*+,-./:;=?@[]\\^_`{|}~"
	const fragmentSafe = "!'#$%&()*+,-./:;=?@[]\\^_{|}~"
	normalized := query
	if strings.HasPrefix(query, "?") {
		normalized = "?" + quote(query[1:], querySafe)
	}
	if hasFragment {
		normalized += "#" + quote(fragment, fragmentSafe)
	}
	if normalized == "" {
		return ""
	}
	var b strings.Builder
	b.WriteByte('#')
	for i := 0; i < len(normalized); i++ {
		b.WriteString(strings.ToUpper(strconv.FormatInt(int64(normalized[i]), 16)))
	}
	return "#" + percentAll(normalized)
}

// percentAll writes every byte as %XX, upper case.
func percentAll(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		const hex = "0123456789ABCDEF"
		b.WriteByte('%')
		b.WriteByte(hex[s[i]>>4])
		b.WriteByte(hex[s[i]&15])
	}
	return b.String()
}

// markdownImageAt returns destination bounds and the end of an inline image,
// matching the desktop parser.
func markdownImageAt(text string, start int) (begin, end, after int, ok bool) {
	if !strings.HasPrefix(text[start:], "![") {
		return
	}
	i, depth := start+2, 1
	for i < len(text) {
		ch := text[i]
		if ch == '\\' && i+1 < len(text) {
			i = escapeEnd(text, i)
			continue
		}
		if ch == '[' {
			depth++
		} else if ch == ']' {
			depth--
			if depth == 0 {
				break
			}
		}
		i++
	}
	if i+2 > len(text) || text[i:i+2] != "](" {
		return
	}
	i += 2
	i = skipSpace(text, i)
	angle := i < len(text) && text[i] == '<'
	if angle {
		i++
	}
	begin, depth = i, 0
	for i < len(text) {
		ch := text[i]
		if ch == '\\' && i+1 < len(text) {
			i = escapeEnd(text, i)
			continue
		}
		if angle {
			if ch == '>' {
				break
			}
		} else {
			if ch == '(' {
				depth++
			} else if ch == ')' {
				if depth == 0 {
					break
				}
				depth--
			} else if space(text, i) && depth == 0 {
				break
			}
		}
		i++
	}
	end = i
	if begin == end || depth != 0 || (angle && (i >= len(text) || text[i] != '>')) {
		return 0, 0, 0, false
	}
	if angle {
		i++
	}
	i = skipSpace(text, i)
	if i < len(text) && (text[i] == '"' || text[i] == '\'') {
		quoteChar := text[i]
		i++
		for i < len(text) && text[i] != quoteChar {
			if text[i] == '\\' && i+1 < len(text) {
				i = escapeEnd(text, i)
			} else {
				i++
			}
		}
		if i == len(text) {
			return 0, 0, 0, false
		}
		i++
		i = skipSpace(text, i)
	}
	if i < len(text) && text[i] == ')' {
		return begin, end, i + 1, true
	}
	return 0, 0, 0, false
}

// referenceImageAt reads a reference-style image: ![alt][label].
func referenceImageAt(text string, start int) (alt, label string, end int, ok bool) {
	if !strings.HasPrefix(text[start:], "![") {
		return
	}
	at, depth := start+2, 1
	for at < len(text) {
		ch := text[at]
		if ch == '\\' && at+1 < len(text) {
			at = escapeEnd(text, at)
			continue
		}
		if ch == '[' {
			depth++
		} else if ch == ']' {
			depth--
			if depth == 0 {
				break
			}
		}
		at++
	}
	if at == len(text) {
		return
	}
	alt = text[start+2 : at]
	at++
	if strings.HasPrefix(text[at:], "(") {
		return
	}
	if !strings.HasPrefix(text[at:], "[") {
		return alt, alt, at, true
	}
	begin := at + 1
	at = begin
	for at < len(text) && text[at] != ']' {
		if text[at] == '\\' && at+1 < len(text) {
			at = escapeEnd(text, at)
		} else {
			at++
		}
	}
	if at < len(text) {
		label = text[begin:at]
		if label == "" {
			label = alt
		}
		return alt, label, at + 1, true
	}
	return
}

var markdownEscape = regexp.MustCompile("\\\\[!\"#$%&'()*+,\\-./:;<=>?@\\[\\\\\\]^_`{|}~]")

// referenceKey folds a link label the way Markdown does: unescape, collapse
// whitespace, lower case.
func referenceKey(label string) string {
	return strings.ToLower(strings.Join(strings.Fields(unescapeMarkdown(label)), " "))
}

func unescapeMarkdown(label string) string {
	return markdownEscape.ReplaceAllStringFunc(label, func(m string) string { return m[1:] })
}

// referenceTableSafe escapes pipes so a destination survives a table cell.
func referenceTableSafe(destination string) string {
	var out strings.Builder
	slashes := 0
	for i := 0; i < len(destination); i++ {
		ch := destination[i]
		if ch == '|' && slashes%2 == 0 {
			out.WriteByte('\\')
		}
		out.WriteByte(ch)
		if ch == '\\' {
			slashes++
		} else {
			slashes = 0
		}
	}
	return out.String()
}

var referenceDefinitionRE = regexp.MustCompile(`^ {0,3}\[((?:\\.|[^\[\]\\]){1,999})\]:\s*(.*?)\s*$`)

// referenceDefinition matches a usable link definition line.
func referenceDefinition(line string) (key, destination string, ok bool) {
	m := referenceDefinitionRE.FindStringSubmatch(line)
	if m == nil || strings.HasPrefix(m[1], "^") || referenceKey(m[1]) == "" {
		return
	}
	probe := "![](" + m[2] + ")"
	_, _, after, image := markdownImageAt(probe, 0)
	return m[1], m[2], image && after == len(probe)
}

// quotePrefix matches up to three spaces and a blockquote marker.
func quotePrefix(line string) (int, bool) {
	i := 0
	for i < 3 && i < len(line) && line[i] == ' ' {
		i++
	}
	if i < len(line) && line[i] == '>' {
		i++
		if i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		return i, true
	}
	return 0, false
}

// expandTabs expands tab stops every four columns, as str.expandtabs(4).
func expandTabs(s string) string {
	var b strings.Builder
	column := 0
	for _, r := range s {
		if r == '\t' {
			n := 4 - column%4
			b.WriteString(strings.Repeat(" ", n))
			column += n
			continue
		}
		b.WriteRune(r)
		if r == '\n' || r == '\r' {
			column = 0
		} else {
			column++
		}
	}
	return b.String()
}

func indentWidth(line string) (width, bytes int) {
	for bytes < len(line) && (line[bytes] == ' ' || line[bytes] == '\t') {
		bytes++
	}
	return utf8.RuneCountInString(expandTabs(line[:bytes])), bytes
}

var (
	footnoteBodyRE = regexp.MustCompile(`^\[\^[^\]\\]+\]:`)
	listMarkerRE   = regexp.MustCompile(`^(?:[-+*]|[0-9]{1,9}[.)。])([ \t]+)`)
	openingFenceRE = regexp.MustCompile("^(`{3,}|~{3,})([^\\n]*)\\n?$")
)

// markdownCodeLines is conservative indented-code detection, including list
// and footnote bodies.
func markdownCodeLines(lines []string) map[int]bool {
	protected := map[int]bool{}
	var containers []int
	type fenceState struct {
		char    byte
		n       int
		special bool
	}
	var fence *fenceState
	code := false
	blank := true
	quoteDepth := 0
	for index, original := range lines {
		line := strings.TrimRight(original, "\r\n")
		depth := 0
		for {
			size, ok := quotePrefix(line)
			if !ok {
				break
			}
			line = line[size:]
			depth++
		}
		if fence != nil {
			if !fence.special {
				protected[index] = true
			}
			_, indentBytes := indentWidth(line)
			indent := utf8.RuneCountInString(expandTabs(line[:indentBytes]))
			base := 0
			if len(containers) > 0 {
				base = containers[len(containers)-1]
			}
			logical := line[indentBytes:]
			closeRE := regexp.MustCompile("^" + regexp.QuoteMeta(string(fence.char)) + "{" + strconv.Itoa(fence.n) + ",}\\s*$")
			if depth == quoteDepth && indent <= base+3 && closeRE.MatchString(logical) {
				fence = nil
			}
			blank = strings.TrimSpace(line) == ""
			continue
		}
		if depth != quoteDepth {
			containers, code, blank, quoteDepth = nil, false, true, depth
		}
		if strings.TrimSpace(line) == "" {
			blank = true
			continue
		}
		_, indentBytes := indentWidth(line)
		indent := utf8.RuneCountInString(expandTabs(line[:indentBytes]))
		for len(containers) > 0 && indent < containers[len(containers)-1] {
			containers = containers[:len(containers)-1]
		}
		base := 0
		if len(containers) > 0 {
			base = containers[len(containers)-1]
		}
		logical := line[indentBytes:]
		if indent <= base+3 && footnoteBodyRE.MatchString(logical) {
			containers = append(containers, indent+4)
			code, blank = false, false
			continue
		}
		if marker := listMarkerRE.FindStringSubmatchIndex(logical); marker != nil && indent <= base+3 {
			whitespace := logical[marker[2]:marker[3]]
			before := line[:indentBytes+marker[2]]
			width := utf8.RuneCountInString(expandTabs(before+whitespace)) - utf8.RuneCountInString(expandTabs(before))
			padding := whitespace
			if !(width <= 4 && logical[marker[3]:] != "") {
				padding = whitespace[:1]
			}
			containers = append(containers, utf8.RuneCountInString(expandTabs(before+padding)))
			remaining := logical[marker[2]+len(padding):]
			_, restBytes := indentWidth(remaining)
			code = utf8.RuneCountInString(expandTabs(remaining[:restBytes])) >= 4
			if code {
				protected[index] = true
			}
			blank = false
			continue
		}
		var opening []string
		if indent <= base+3 {
			opening = openingFenceRE.FindStringSubmatch(logical)
		}
		if opening != nil {
			info := strings.ToLower(strings.TrimSpace(opening[2]))
			special := len(containers) == 0 && depth == 0 && (info == "mdxb-html" || info == "mdxb-canvas")
			fence = &fenceState{char: opening[1][0], n: len(opening[1]), special: special}
			if !special {
				protected[index] = true
			}
			code, blank = false, false
			continue
		}
		if indent >= base+4 && (blank || code) {
			protected[index] = true
			code = true
		} else {
			code = false
		}
		blank = false
	}
	return protected
}

// mathSpanAt returns the end of a math span starting at start, or -1.
func mathSpanAt(text string, start int) int {
	if start >= len(text) || text[start] != '$' || start > 0 && text[start-1] == '$' {
		return -1
	}
	slash := start
	for slash > 0 && text[slash-1] == '\\' {
		slash--
	}
	if (start-slash)%2 != 0 {
		return -1
	}
	for _, delim := range []string{"$$", "$"} {
		if !strings.HasPrefix(text[start:], delim) {
			continue
		}
		begin := start + len(delim)
		if begin < len(text) && text[begin] == '$' {
			continue
		}
		if begin >= len(text) || space(text, begin) {
			continue
		}
		end := begin
		for end < len(text) && text[end] != '\r' && text[end] != '\n' {
			if text[end] == '\\' && end+1 < len(text) {
				end = escapeEnd(text, end)
				continue
			}
			if strings.HasPrefix(text[end:], delim) {
				break
			}
			end++
		}
		if end >= len(text) || text[end] == '\r' || text[end] == '\n' || end == begin || spaceBefore(text, end) {
			continue
		}
		afterAt := end + len(delim)
		after := byte(0)
		if afterAt < len(text) {
			after = text[afterAt]
		}
		if after == '$' || delim == "$" && after >= '0' && after <= '9' {
			continue
		}
		return end + len(delim)
	}
	return -1
}

// spaceBefore reports whether the rune ending at end is whitespace.
func spaceBefore(text string, end int) bool {
	r, _ := utf8.DecodeLastRuneInString(text[:end])
	return isSpaceRune(r)
}

var displayMathRE = regexp.MustCompile(`^\s*((?:>\s*)*)\$\$\s*$`)

// displayMathEnd finds the line after a closed $$ block, or -1.
func displayMathEnd(lines []string, start int) int {
	opening := displayMathRE.FindStringSubmatch(lines[start])
	if opening == nil {
		return -1
	}
	depth := strings.Count(opening[1], ">")
	for end := start + 1; end < len(lines); end++ {
		match := displayMathRE.FindStringSubmatch(lines[end])
		if match != nil && strings.Count(match[1], ">") == depth {
			body := strings.Join(lines[start+1:end], "")
			if strings.TrimSpace(body) == "" {
				return -1
			}
			return end + 1
		}
		if depth > 0 && strings.TrimSpace(lines[end]) != "" {
			prefixRE := regexp.MustCompile(`^\s*(?:>\s*){` + strconv.Itoa(depth) + `}`)
			if !prefixRE.MatchString(lines[end]) {
				return -1
			}
		}
	}
	return -1
}
