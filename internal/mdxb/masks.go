package mdxb

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var rawTagStartRE = regexp.MustCompile(`^<(script|style|textarea|title)([\s>])`)

// rawTagAt matches a raw-text tag and returns its name and the end of the name.
func rawTagAt(text string, at int) (name string, nameEnd int, ok bool) {
	m := rawTagStartRE.FindStringSubmatchIndex(text[at:])
	if m == nil {
		return "", 0, false
	}
	return text[at+m[2] : at+m[3]], at + m[3], true
}

// markdownMathSpans lists math spans outside code, comments, raw text and
// image destinations.
func markdownMathSpans(line string, inComment bool) [][2]int {
	var destinations [][2]int
	for at := 0; at < len(line); at++ {
		ch := line[at]
		if ch == '!' {
			if begin, end, _, ok := markdownImageAt(line, at); ok {
				destinations = append(destinations, [2]int{begin, end})
			}
		} else if ch == '[' && (at == 0 || line[at-1] != '!') {
			if begin, end, _, ok := markdownImageAt("!"+line[at:], 0); ok {
				destinations = append(destinations, [2]int{at + begin - 1, at + end - 1})
			}
		}
	}
	var spans [][2]int
	at := 0
	for at < len(line) {
		if inComment {
			end := strings.Index(line[at:], "-->")
			if end < 0 {
				break
			}
			at += end + 3
			inComment = false
			continue
		}
		if strings.HasPrefix(line[at:], "<!--") {
			inComment = true
			at += 4
			continue
		}
		if line[at] == '\\' && at+1 < len(line) {
			at = escapeEnd(line, at)
			continue
		}
		if line[at] == '`' {
			run := backtickRun(line[at:])
			end := strings.Index(line[at+len(run):], run)
			if end < 0 {
				at += len(run)
			} else {
				at += len(run) + end + len(run)
			}
			continue
		}
		if line[at] == '<' && tagStart(line[at:]) {
			if name, nameEnd, ok := rawTagAt(line, at); ok {
				close := closingTagRE(name).FindStringIndex(line[at+nameEnd:])
				if close == nil {
					at = len(line)
				} else {
					at += nameEnd + close[1]
				}
				continue
			}
			quoteChar, end := byte(0), at+1
			for end < len(line) {
				if quoteChar != 0 && line[end] == quoteChar {
					quoteChar = 0
				} else if quoteChar == 0 && (line[end] == '"' || line[end] == '\'') {
					quoteChar = line[end]
				} else if quoteChar == 0 && line[end] == '>' {
					end++
					break
				}
				end++
			}
			at = end
			continue
		}
		if line[at] == '$' && !inRanges(destinations, at) {
			if end := mathSpanAt(line, at); end >= 0 {
				spans = append(spans, [2]int{at, end})
				at = end
				continue
			}
		}
		at++
	}
	return spans
}

func inRanges(ranges [][2]int, at int) bool {
	for _, r := range ranges {
		if r[0] <= at && at < r[1] {
			return true
		}
	}
	return false
}

func backtickRun(s string) string {
	n := 0
	for n < len(s) && s[n] == '`' {
		n++
	}
	return s[:n]
}

// tagStart is the lookahead of re.match(r'</?[A-Za-z]', ...).
func tagStart(s string) bool {
	i := 0
	if strings.HasPrefix(s, "</") {
		i = 2
	} else if strings.HasPrefix(s, "<") {
		i = 1
	} else {
		return false
	}
	return i < len(s) && isAlpha(s[i])
}

func closingTagRE(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)</` + regexp.QuoteMeta(name) + `\s*>`)
}

// referenceMasks blanks code, comments, raw text and math so reference
// scanning only sees real Markdown.
func referenceMasks(lines []string) []string {
	masks := make([]string, 0, len(lines))
	var fence []byte
	comment := false
	var raw string
	mathUntil := 0
	codeLines := markdownCodeLines(lines)
	for index, line := range lines {
		if index < mathUntil || codeLines[index] {
			masks = append(masks, strings.Repeat(" ", len(line)))
			continue
		}
		mask := []byte(line)
		erase := func(start, end int) {
			for i := start; i < end && i < len(mask); i++ {
				mask[i] = ' '
			}
		}
		match := maskFenceRE.FindStringSubmatch(line)
		if fence != nil {
			if match != nil && match[1][0] == fence[0] && len(match[1]) >= len(fence) && strings.TrimSpace(match[2]) == "" {
				fence = nil
			}
			masks = append(masks, strings.Repeat(" ", len(line)))
			continue
		}
		if !comment && raw == "" && match != nil {
			fence = []byte(match[1])
			masks = append(masks, strings.Repeat(" ", len(line)))
			continue
		}
		if !comment && raw == "" {
			if end := displayMathEnd(lines, index); end >= 0 {
				mathUntil = end
				masks = append(masks, strings.Repeat(" ", len(line)))
				continue
			}
		}
		at := 0
		for at < len(line) {
			if comment {
				close := strings.Index(line[at:], "-->")
				end := len(line)
				if close >= 0 {
					end = at + close + 3
				}
				erase(at, end)
				at = end
				if close >= 0 {
					comment = false
				}
				continue
			}
			if raw != "" {
				close := closingTagRE(raw).FindStringIndex(line[at:])
				end := len(line)
				if close != nil {
					end = at + close[1]
				}
				erase(at, end)
				at = end
				if close != nil {
					raw = ""
				}
				continue
			}
			if strings.HasPrefix(line[at:], "<!--") {
				comment = true
				continue
			}
			if line[at] == '\\' && at+1 < len(line) {
				end := escapeEnd(line, at)
				erase(at, end)
				at = end
				continue
			}
			if line[at] == '`' {
				run := backtickRun(line[at:])
				close := strings.Index(line[at+len(run):], run)
				end := at + len(run)
				if close >= 0 {
					end = at + len(run) + close + len(run)
				}
				erase(at, end)
				at = end
				continue
			}
			if end := mathSpanAt(line, at); end >= 0 {
				erase(at, end)
				at = end
				continue
			}
			if line[at] == '<' {
				if name, _, ok := rawTagAt(line, at); ok {
					raw = name
					continue
				}
				if tagStart(line[at:]) {
					quoteChar, end := byte(0), at+1
					for end < len(line) {
						ch := line[end]
						if quoteChar != 0 && ch == quoteChar {
							quoteChar = 0
						} else if quoteChar == 0 && (ch == '"' || ch == '\'') {
							quoteChar = ch
						} else if quoteChar == 0 && ch == '>' {
							end++
							break
						}
						end++
					}
					erase(at, end)
					at = end
					continue
				}
			}
			at++
		}
		masks = append(masks, string(mask))
	}
	return masks
}

var (
	divTagRE    = regexp.MustCompile(`^[a-z0-9:-]+`)
	fenceLineRE = regexp.MustCompile("^\\s*(`{3,}|~{3,})")
	maskFenceRE = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})([^\\n]*)\\n?$")
)

// mediaDivEnd finds the end of a balanced div holding media, ignoring
// comments, raw script text and fenced code.
func mediaDivEnd(lines []string, start int, acceptLine func(int) bool) int {
	var parts []string
	size := 0
	for at := start; at < len(lines) && at < start+1024; at++ {
		if acceptLine != nil && !acceptLine(at) {
			break
		}
		size += len(lines[at]) + 1
		if size > 256*1024 {
			break
		}
		parts = append(parts, strings.TrimRight(lines[at], "\r\n"))
	}
	source := strings.ToLower(strings.Join(parts, "\n"))
	at, depth := 0, 0
	media := false
	raw := ""
	for at < len(source) {
		if raw == "" && at > 0 && source[at-1] == '\n' {
			firstLine := source[at:]
			if i := strings.IndexByte(firstLine, '\n'); i >= 0 {
				firstLine = firstLine[:i]
			}
			if fenceLineRE.MatchString(firstLine) {
				return -1
			}
		}
		if raw != "" {
			close := "</" + raw
			for {
				offset := strings.Index(source[at:], close)
				if offset < 0 {
					return -1
				}
				at += offset
				end := at + len(close)
				if end < len(source) && (source[end] == '>' || space(source, end)) {
					break
				}
				at = end
			}
			raw = ""
		}
		if source[at] != '<' {
			at++
			continue
		}
		if strings.HasPrefix(source[at:], "<!--") {
			end := strings.Index(source[at+4:], "-->")
			if end < 0 {
				return -1
			}
			at += 4 + end + 3
			continue
		}
		p := at + 1
		closing := p < len(source) && source[p] == '/'
		if closing {
			p++
		}
		name := divTagRE.FindString(source[p:])
		if name == "" {
			at++
			continue
		}
		tag := name
		p += len(tag)
		var quoteChar byte
		for p < len(source) {
			ch := source[p]
			if quoteChar != 0 && ch == quoteChar {
				quoteChar = 0
			} else if quoteChar == 0 && (ch == '"' || ch == '\'') {
				quoteChar = ch
			} else if quoteChar == 0 && ch == '>' {
				break
			}
			p++
		}
		if p == len(source) {
			return -1
		}
		selfClosing := strings.HasSuffix(strings.TrimRight(source[at:p], " \t\r\n"), "/")
		if tag == "div" {
			if closing {
				depth--
				if depth < 0 {
					return -1
				}
				if depth == 0 {
					tail := source[p+1:]
					if i := strings.IndexByte(tail, '\n'); i >= 0 {
						tail = tail[:i]
					}
					tail = strings.TrimSpace(tail)
					if !media || tail != "" && !strings.HasPrefix(tail, "<script") && !strings.HasPrefix(tail, "<style") {
						return -1
					}
					return start + strings.Count(source[:p+1], "\n") + 1
				}
			} else if !selfClosing {
				depth++
			}
		} else if !closing && depth > 0 {
			if tag == "video" || tag == "audio" || tag == "canvas" || tag == "model-viewer" {
				media = true
			}
			if (tag == "script" || tag == "style" || tag == "textarea" || tag == "title") && !selfClosing {
				raw = tag
			}
		}
		at = p + 1
	}
	return -1
}

// expandReferenceImages turns ![alt][label] into inline images.
func expandReferenceImages(content string) string {
	if !strings.Contains(content, "![") || !strings.Contains(content, "]:") {
		return content
	}
	lines := strings.Split(content, "\n")
	masks := referenceMasks(lines)
	definitions := map[string]string{}
	defLines := map[int]bool{}
	for i, line := range lines {
		key, destination, ok := referenceDefinition(line)
		if !ok {
			continue
		}
		bracket := strings.IndexByte(line, '[')
		if bracket < 0 || masks[i][bracket] != '[' {
			continue
		}
		if referenceKey(key) == "" {
			continue
		}
		if _, exists := definitions[referenceKey(key)]; !exists {
			definitions[referenceKey(key)] = destination
		}
		defLines[i] = true
	}
	if len(definitions) == 0 {
		return content
	}
	for i, line := range lines {
		if defLines[i] {
			continue
		}
		type change struct {
			start, end int
			value      string
		}
		var edits []change
		at := 0
		for at < len(line) {
			if masks[i][at] != '!' {
				at++
				continue
			}
			if _, _, after, ok := markdownImageAt(line, at); ok {
				at = after
				continue
			}
			alt, label, after, ok := referenceImageAt(line, at)
			if !ok {
				at++
				continue
			}
			destination, found := definitions[referenceKey(label)]
			if !found {
				at++
				continue
			}
			edits = append(edits, change{at, after, "![" + alt + "](" + referenceTableSafe(destination) + ")"})
			at = after
		}
		for i := len(edits) - 1; i >= 0; i-- {
			line = line[:edits[i].start] + edits[i].value + line[edits[i].end:]
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

// isLocalPDF reports a relative .pdf link with an optional page fragment.
func isLocalPDF(value string) bool {
	value = htmlUnescape(value)
	if strings.HasPrefix(value, "<") && strings.HasSuffix(value, ">") {
		value = value[1 : len(value)-1]
	}
	if badPercent(value) {
		return false
	}
	parsed := splitURL(value)
	pathBytes := unquoteBytes(parsed.path)
	if !utf8.Valid(pathBytes) {
		return false
	}
	path := string(pathBytes)
	if parsed.scheme != "" || parsed.netloc != "" || parsed.query != "" || path == "" || path[0] == '/' {
		return false
	}
	for _, ch := range path {
		if ch < 32 || ch == '\\' || ch == ':' {
			return false
		}
	}
	if !strings.HasSuffix(strings.ToLower(path), ".pdf") {
		return false
	}
	if parsed.fragment != "" {
		m := regexp.MustCompile(`^page=([0-9]+)$`).FindStringSubmatch(parsed.fragment)
		if m == nil {
			return false
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= 0 || n > 2147483647 {
			return false
		}
	}
	return true
}

// expandReferencePDFLinks turns [label][ref] into an inline link when the
// definition points at a local PDF.
func expandReferencePDFLinks(content string) string {
	if !strings.Contains(content, "]:") {
		return content
	}
	lines := strings.Split(content, "\n")
	masks := referenceMasks(lines)
	definitions := map[string]string{}
	defLines := map[int]bool{}
	for i, line := range lines {
		if _, destination, ok := referenceDefinition(line); ok {
			bracket := strings.IndexByte(line, '[')
			if bracket < 0 || masks[i][bracket] != '[' {
				continue
			}
			probe := "![](" + destination + ")"
			begin, end, _, parsed := markdownImageAt(probe, 0)
			if parsed && isLocalPDF(probe[begin:end]) {
				key := referenceKey(referenceDefinitionKey(line))
				if _, exists := definitions[key]; !exists {
					definitions[key] = destination
				}
				defLines[i] = true
			}
		}
	}
	for i, line := range lines {
		if defLines[i] {
			continue
		}
		type change struct {
			start, end int
			value      string
		}
		var edits []change
		at := 0
		for at < len(line) {
			if masks[i][at] != '[' || (at > 0 && line[at-1] == '!') {
				at++
				continue
			}
			probe := "!" + line[at:]
			if _, _, after, ok := markdownImageAt(probe, 0); ok {
				at += after - 1
				continue
			}
			alt, label, after, ok := referenceImageAt(probe, 0)
			if !ok {
				at++
				continue
			}
			destination, found := definitions[referenceKey(label)]
			if !found {
				at++
				continue
			}
			end := at + after - 1
			edits = append(edits, change{at, end, "[" + alt + "](" + referenceTableSafe(destination) + ")"})
			at = end
		}
		for i := len(edits) - 1; i >= 0; i-- {
			line = line[:edits[i].start] + edits[i].value + line[edits[i].end:]
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

// referenceDefinitionKey returns the label of a definition line, with the
// brackets removed.
func referenceDefinitionKey(line string) string {
	m := referenceDefinitionRE.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	return m[1]
}
