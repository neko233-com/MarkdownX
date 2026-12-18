package mdxb

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	mediaTagRE      = regexp.MustCompile(`(?i)^([ \t]*(?:(?:[-+*]|[0-9]{1,9}[.)。])[ \t]+)?)<(video|audio|canvas|model-viewer|div)([\s/>]|$)`)
	rawBlockRE      = regexp.MustCompile(`(?i)^\s*<(script|style|textarea|title)([\s>])`)
	standaloneImgRE = regexp.MustCompile(`(?i)^\s*<img([\s/>]|$)`)
	interactiveRE   = regexp.MustCompile(`(?is)</?interactive\b(?:"[^"]*"|'[^']*'|[^'">])*?>`)
	xmlSplitRE      = regexp.MustCompile(`(?is)(<!\[CDATA\[.*?\]\]>|<!--.*?-->|<latex\b(?:"[^"]*"|'[^']*'|[^'">])*?>.*?</latex\s*>)`)
	htmlTypePrefix  = regexp.MustCompile(`(?i)\btype\s*=\s*`)
	encodedBlockRE  = regexp.MustCompile(`^<markdownx-interactive data-base64="([A-Za-z0-9+/=]+)"></markdownx-interactive>$`)
)

// splitKeepMatches splits keeping the matched delimiters, like a
// capturing split.
func splitKeepMatches(re *regexp.Regexp, s string) []string {
	matches := re.FindAllStringIndex(s, -1)
	parts := make([]string, 0, len(matches)*2+1)
	last := 0
	for _, match := range matches {
		parts = append(parts, s[last:match[0]], s[match[0]:match[1]])
		last = match[1]
	}
	return append(parts, s[last:])
}

// hasHTMLType reports type="html" or type='html'.
func hasHTMLType(value string) bool {
	loc := htmlTypePrefix.FindStringIndex(value)
	if loc == nil {
		return false
	}
	rest := value[loc[1]:]
	if len(rest) < 6 {
		return false
	}
	quoteChar := rest[0]
	if (quoteChar != '"' && quoteChar != '\'') || !strings.EqualFold(rest[1:5], "html") || rest[5] != quoteChar {
		return false
	}
	return true
}

// embedAssets rewrites every local reference in a chapter body.
func (e *embedder) embedAssets(content string, markdown bool) string {
	if markdown {
		content = expandReferencePDFLinks(expandReferenceImages(content))
	}
	e.root = resolvePath(e.root)
	if !markdown {
		parts := splitKeepMatches(xmlSplitRE, content)
		var out strings.Builder
		inHTML := false
		for i, part := range parts {
			if i%2 == 1 {
				if inHTML && strings.HasPrefix(part, "<![CDATA[") && strings.HasSuffix(part, "]]>") {
					out.WriteString("<![CDATA[" + e.rewriteHTML(part[9:len(part)-3], false) + "]]>")
				} else {
					out.WriteString(part)
				}
				continue
			}
			out.WriteString(e.rewrite(part))
			for _, tag := range interactiveRE.FindAllString(part, -1) {
				if strings.HasPrefix(tag, "</") {
					inHTML = false
				} else {
					inHTML = hasHTMLType(tag) && !strings.HasSuffix(strings.TrimSpace(tag), "/>")
				}
			}
		}
		return out.String()
	}
	lines := splitLinesKeepEnds(content)
	codeLines := markdownCodeLines(lines)
	inComment := false
	var out strings.Builder
	rewriteMarkdownLine := func(line string) string {
		spans := markdownMathSpans(line, inComment)
		prefix := "MDXPROTECTEDMATH"
		for strings.Contains(line, prefix) {
			prefix += "X"
		}
		type protected struct{ token, original string }
		var saved []protected
		for index := len(spans) - 1; index >= 0; index-- {
			span := spans[index]
			token := prefix + strconv.Itoa(index) + "END"
			saved = append(saved, protected{token, line[span[0]:span[1]]})
			line = line[:span[0]] + token + line[span[1]:]
		}
		parts := splitInlineCode(line)
		var rendered strings.Builder
		for partIndex, part := range parts {
			if partIndex%2 == 1 && !inComment {
				rendered.WriteString(part)
				continue
			}
			at := 0
			for at < len(part) {
				if inComment {
					end := strings.Index(part[at:], "-->")
					if end < 0 {
						rendered.WriteString(part[at:])
						break
					}
					rendered.WriteString(part[at : at+end+3])
					at += end + 3
					inComment = false
				} else {
					start := strings.Index(part[at:], "<!--")
					if start < 0 {
						rendered.WriteString(e.rewrite(part[at:]))
						break
					}
					rendered.WriteString(e.rewrite(part[at : at+start]))
					at += start
					inComment = true
				}
			}
		}
		result := rendered.String()
		for _, item := range saved {
			result = strings.Replace(result, item.token, item.original, 1)
		}
		return result
	}
	tableCells := func(line string) [][2]int {
		leading := len(line) - len(strings.TrimLeft(line, " \t"))
		start := 0
		if leading < len(line) && line[leading] == '|' {
			start = leading + 1
		}
		var cells [][2]int
		at := start
		for at < len(line) {
			if strings.HasPrefix(line[at:], `\|`) {
				at += 2
				continue
			}
			if line[at] == '|' {
				cells = append(cells, [2]int{start, at})
				start = at + 1
			}
			at++
		}
		if strings.TrimSpace(line[start:]) != "" {
			cells = append(cells, [2]int{start, len(line)})
		}
		return cells
	}
	rewriteTablePiece := func(raw string) string {
		value := strings.ReplaceAll(strings.TrimSpace(raw), `\|`, "|")
		var replacement *string
		if encoded := encodedBlockRE.FindStringSubmatch(value); encoded != nil {
			if payload, err := base64.StdEncoding.DecodeString(encoded[1]); err == nil {
				var object map[string]any
				if json.Unmarshal(payload, &object) == nil {
					kind, _ := object["kind"].(string)
					source, _ := object["source"].(string)
					if kind == "html" && source != "" {
						updated := e.rewriteHTML(source, false)
						if updated != source {
							object["source"] = updated
							var buffer strings.Builder
							encoder := json.NewEncoder(&buffer)
							encoder.SetEscapeHTML(false)
							_ = encoder.Encode(object)
							serialized := strings.TrimSuffix(buffer.String(), "\n")
							data := base64.StdEncoding.EncodeToString([]byte(serialized))
							text := `<markdownx-interactive data-base64="` + data + `"></markdownx-interactive>`
							replacement = &text
						}
					}
				}
			}
		} else {
			tag := mediaTagRE.FindStringSubmatch(value)
			if tag != nil {
				name := strings.ToLower(tag[2])
				closed := false
				if name == "div" {
					closed = mediaDivEnd([]string{value}, 0, nil) == 1
				} else {
					closed = strings.Contains(strings.ToLower(value), "</"+name+">")
				}
				if closed {
					text := strings.ReplaceAll(e.rewriteHTML(value, false), "|", `\|`)
					replacement = &text
				}
			}
		}
		if replacement != nil {
			left := len(raw) - len(strings.TrimLeft(raw, " \t\r\n"))
			right := len(strings.TrimRight(raw, " \t\r\n"))
			return raw[:left] + *replacement + raw[right:]
		}
		return rewriteMarkdownLine(raw)
	}
	rewriteTableLine := func(line string) string {
		var rendered strings.Builder
		at := 0
		for _, cell := range tableCells(line) {
			rendered.WriteString(line[at:cell[0]])
			raw := line[cell[0]:cell[1]]
			pieces := []string{raw}
			if strings.Contains(raw, `<markdownx-interactive data-base64="`) {
				pieces = strings.Split(raw, "<br>")
			}
			for i, piece := range pieces {
				if i > 0 {
					rendered.WriteString("<br>")
				}
				rendered.WriteString(rewriteTablePiece(piece))
			}
			at = cell[1]
		}
		rendered.WriteString(line[at:])
		return rendered.String()
	}
	isTableHeader := func(index int) bool {
		if index+1 >= len(lines) || !strings.Contains(lines[index], "|") {
			return false
		}
		head := tableCells(lines[index])
		markers := tableCells(lines[index+1])
		if len(head) == 0 || len(head) != len(markers) {
			return false
		}
		for _, cell := range markers {
			if !regexp.MustCompile(`^:?-+:?$`).MatchString(strings.TrimSpace(lines[index+1][cell[0]:cell[1]])) {
				return false
			}
		}
		return true
	}
	standaloneImgEnd := func(start int) int {
		var quoteChar byte
		size := 0
		for at := start; at < len(lines) && at < start+64; at++ {
			size += len(lines[at])
			if size > 65536 {
				return -1
			}
			for column := 0; column < len(lines[at]); column++ {
				ch := lines[at][column]
				if quoteChar != 0 && ch == quoteChar {
					quoteChar = 0
				} else if quoteChar == 0 && (ch == '"' || ch == '\'') {
					quoteChar = ch
				} else if quoteChar == 0 && ch == '>' {
					if strings.TrimSpace(lines[at][column+1:]) == "" {
						return at + 1
					}
					return -1
				}
			}
		}
		return -1
	}
	var fence []byte
	i := 0
	for i < len(lines) {
		line := lines[i]
		if codeLines[i] {
			out.WriteString(line)
			i++
			continue
		}
		var match []string
		if !inComment {
			match = maskFenceRE.FindStringSubmatch(line)
		}
		if fence == nil && !inComment {
			if end := displayMathEnd(lines, i); end >= 0 {
				out.WriteString(strings.Join(lines[i:end], ""))
				i = end
				continue
			}
		}
		if fence == nil && !inComment && isTableHeader(i) {
			out.WriteString(rewriteTableLine(lines[i]))
			out.WriteString(lines[i+1])
			i += 2
			for i < len(lines) && strings.TrimSpace(lines[i]) != "" && strings.Contains(lines[i], "|") {
				out.WriteString(rewriteTableLine(lines[i]))
				i++
			}
			continue
		}
		var media []string
		if fence == nil && !inComment {
			media = mediaTagRE.FindStringSubmatch(line)
		}
		if media != nil {
			prefix, tag := media[1], strings.ToLower(media[2])
			listIndent := -1
			if regexp.MustCompile(`(?:[-+*]|[0-9]{1,9}[.)。])[ \t]+$`).MatchString(prefix) {
				listIndent = utf8.RuneCountInString(expandTabs(prefix))
			}
			inList := func(at int) bool {
				if listIndent < 0 || at == i || strings.TrimSpace(lines[at]) == "" {
					return true
				}
				indentBytes := 0
				for indentBytes < len(lines[at]) && (lines[at][indentBytes] == ' ' || lines[at][indentBytes] == '\t') {
					indentBytes++
				}
				return utf8.RuneCountInString(expandTabs(lines[at][:indentBytes])) >= listIndent
			}
			closeAfter := func(start int, name string) int {
				for at := start; at < len(lines); at++ {
					if !inList(at) {
						return -1
					}
					if name != "script" && name != "style" && at > start && maskFenceRE.MatchString(lines[at]) {
						return -1
					}
					if strings.Contains(strings.ToLower(lines[at]), "</"+name+">") {
						return at + 1
					}
				}
				return -1
			}
			tagAfter := func(start int) int {
				var quoteChar byte
				for at := start; at < len(lines); at++ {
					if !inList(at) {
						return -1
					}
					for column := 0; column < len(lines[at]); column++ {
						ch := lines[at][column]
						if quoteChar != 0 && ch == quoteChar {
							quoteChar = 0
						} else if quoteChar == 0 && (ch == '"' || ch == '\'') {
							quoteChar = ch
						} else if quoteChar == 0 && ch == '>' {
							return at + 1
						}
					}
				}
				return -1
			}
			end := -1
			if tag == "div" {
				end = mediaDivEnd(lines, i, inList)
			} else {
				end = closeAfter(i, tag)
			}
			if end >= 0 {
				tail := ""
				if parts := strings.SplitN(strings.ToLower(lines[end-1]), "</"+tag+">", 2); len(parts) == 2 {
					tail = parts[1]
				}
				if strings.Contains(tail, "<script") && !strings.Contains(tail, "</script>") {
					end = closeAfter(end, "script")
				} else if strings.Contains(tail, "<style") && !strings.Contains(tail, "</style>") {
					end = closeAfter(end, "style")
				}
				for end >= 0 {
					nextLine := end
					for nextLine < len(lines) && strings.TrimSpace(lines[nextLine]) == "" {
						nextLine++
					}
					if nextLine == len(lines) || !inList(nextLine) {
						break
					}
					if regexp.MustCompile(`(?i)^\s*<script([\s/>]|$)`).MatchString(lines[nextLine]) {
						end = closeAfter(nextLine, "script")
					} else if regexp.MustCompile(`(?i)^\s*<style([\s/>]|$)`).MatchString(lines[nextLine]) {
						end = closeAfter(nextLine, "style")
					} else if regexp.MustCompile(`(?i)^\s*<link([\s/>]|$)`).MatchString(lines[nextLine]) {
						end = tagAfter(nextLine)
					} else {
						break
					}
				}
				if end >= 0 {
					out.WriteString(e.rewriteHTML(strings.Join(lines[i:end], ""), false))
					i = end
					continue
				}
			}
		}
		var rawBlock []string
		if fence == nil && !inComment {
			rawBlock = rawBlockRE.FindStringSubmatch(line)
		}
		if rawBlock != nil {
			close := closingTagRE(rawBlock[1])
			end := i
			for end < len(lines) {
				end++
				if close.MatchString(lines[end-1]) {
					break
				}
			}
			out.WriteString(strings.Join(lines[i:end], ""))
			i = end
			continue
		}
		if fence == nil && !inComment && standaloneImgRE.MatchString(line) {
			if end := standaloneImgEnd(i); end >= 0 {
				out.WriteString(e.rewriteHTML(strings.Join(lines[i:end], ""), true))
				i = end
				continue
			}
		}
		if fence == nil && !inComment && match != nil && strings.ToLower(strings.TrimSpace(match[2])) == "mdxb-html" {
			marker := match[1]
			j := i + 1
			for j < len(lines) {
				close := maskFenceRE.FindStringSubmatch(lines[j])
				if close != nil && close[1][0] == marker[0] && len(close[1]) >= len(marker) && strings.TrimSpace(close[2]) == "" {
					break
				}
				j++
			}
			raw := strings.Join(lines[i+1:j], "")
			var payload map[string]any
			if json.Unmarshal([]byte(raw), &payload) == nil {
				if source, ok := payload["source"].(string); ok {
					updated := e.rewriteHTML(source, false)
					if updated != source {
						payload["source"] = updated
						var buffer strings.Builder
						encoder := json.NewEncoder(&buffer)
						encoder.SetEscapeHTML(false)
						_ = encoder.Encode(payload)
						raw = strings.TrimSuffix(buffer.String(), "\n")
						if strings.HasSuffix(line, "\r\n") {
							raw += "\r\n"
						} else {
							raw += "\n"
						}
					}
				}
			}
			out.WriteString(line)
			out.WriteString(raw)
			if j < len(lines) {
				out.WriteString(lines[j])
			}
			i = j + 1
			continue
		}
		if fence != nil {
			out.WriteString(line)
			if match != nil && match[1][0] == fence[0] && len(match[1]) >= len(fence) && strings.TrimSpace(match[2]) == "" {
				fence = nil
			}
		} else if match != nil {
			fence = []byte(match[1])
			out.WriteString(line)
		} else if !inComment && referenceDefinitionMatch(line) {
			out.WriteString(line)
		} else {
			out.WriteString(rewriteMarkdownLine(line))
		}
		i++
	}
	return out.String()
}

// rewrite handles one Markdown/XML text chunk: protect raw HTML regions, then
// embed images and PDF links.
func (e *embedder) rewrite(line string) string {
	type span struct{ start, end int }
	var protected []span
	at := 0
	for at < len(line) {
		start := strings.IndexByte(line[at:], '<')
		if start < 0 {
			break
		}
		start += at
		var end int
		if strings.HasPrefix(line[start:], "<!--") {
			close := strings.Index(line[start+4:], "-->")
			end = len(line)
			if close >= 0 {
				end = start + 4 + close + 3
			}
		} else if tagStart(line[start:]) {
			name, nameEnd, _ := rawTagAt(line, start)
			_ = name
			quoteChar := byte(0)
			end = start + 1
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
			if name != "" {
				_ = nameEnd
				close := closingTagRE(name).FindStringIndex(line[end:])
				if close == nil {
					end = len(line)
				} else {
					end += close[1]
				}
			}
		} else {
			at = start + 1
			continue
		}
		protected = append(protected, span{start, end})
		at = end
	}
	type change struct {
		start, end int
		value      string
	}
	var changes []change
	at = 0
	for at < len(line) {
		if line[at] == '\\' && at+1 < len(line) {
			at = escapeEnd(line, at)
			continue
		}
		begin, end, after, ok := markdownImageAt(line, at)
		pdfLink := false
		if !ok && line[at] == '[' && (at == 0 || line[at-1] != '!') {
			if probeBegin, probeEnd, probeAfter, probeOK := markdownImageAt("!"+line[at:], 0); probeOK {
				begin, end, after, ok = at+probeBegin-1, at+probeEnd-1, at+probeAfter-1, true
				pdfLink = true
			}
		}
		if !ok {
			at++
			continue
		}
		inProtected := false
		for _, item := range protected {
			if item.start <= at && at < item.end {
				inProtected = true
			}
		}
		if !inProtected {
			raw := line[begin:end]
			decoded := unescapeMarkdown(raw)
			replacement := decoded
			if !pdfLink || isLocalPDF(decoded) {
				replacement = e.add(decoded, addOptions{})
			}
			if replacement != decoded {
				changes = append(changes, change{begin, end, replacement})
			}
		}
		at = after
	}
	for i := len(changes) - 1; i >= 0; i-- {
		line = line[:changes[i].start] + changes[i].value + line[changes[i].end:]
	}
	return e.rewriteHTML(line, true)
}

func referenceDefinitionMatch(line string) bool {
	_, _, ok := referenceDefinition(line)
	return ok
}

// splitLinesKeepEnds splits like str.splitlines(keepends=True).
func splitLinesKeepEnds(content string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(content); i++ {
		switch content[i] {
		case '\n':
			lines = append(lines, content[start:i+1])
			start = i + 1
		case '\r':
			if i+1 < len(content) && content[i+1] == '\n' {
				i++
			}
			lines = append(lines, content[start:i+1])
			start = i + 1
		}
	}
	if start < len(content) {
		lines = append(lines, content[start:])
	}
	return lines
}

var inlineCodeRE = regexp.MustCompile("`+[^`\n]*`+")

// splitInlineCode splits like re.split(r'(`+[^`\n]*`+)', line): the matched
// code spans are kept, empty strings included.
func splitInlineCode(line string) []string {
	matches := inlineCodeRE.FindAllStringIndex(line, -1)
	parts := make([]string, 0, len(matches)*2+1)
	last := 0
	for _, match := range matches {
		parts = append(parts, line[last:match[0]], line[match[0]:match[1]])
		last = match[1]
	}
	return append(parts, line[last:])
}
