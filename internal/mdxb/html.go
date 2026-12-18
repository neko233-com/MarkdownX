package mdxb

import (
	stdhtml "html"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var startTagNameRE = regexp.MustCompile(`^<\s*[^\s/>]+`)

// attrRE matches one attribute inside a raw start tag.
var attrRE = regexp.MustCompile(`\s*([^\s=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?`)

// escapeHTMLQuote escapes an HTML attribute value.
func escapeHTMLQuote(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return strings.ReplaceAll(s, "'", "&#x27;")
}

type sourceChange struct {
	start, end int
	value      string
}

func applyChanges(source string, changes []sourceChange) string {
	for i := len(changes) - 1; i >= 0; i-- {
		change := changes[i]
		source = source[:change.start] + change.value + source[change.end:]
	}
	return source
}

// rewriteHTML rewrites media attributes, srcset, inline CSS and inline module
// script inside an HTML fragment, leaving comments and script text literal.
func (e *embedder) rewriteHTML(source string, imagesOnly bool) string {
	offsets := []int{0}
	for i := 0; i < len(source); i++ {
		if source[i] == '\n' {
			offsets = append(offsets, i+1)
		}
	}
	position := func(line, column int) int {
		if line-1 < len(offsets) && line >= 1 {
			return offsets[line-1] + column
		}
		return len(source)
	}
	var changes []sourceChange
	inStyle, inModule, inScript := false, false, false

	z := html.NewTokenizer(strings.NewReader(source))
	offset, line, column := 0, 1, 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		raw := string(z.Raw())
		start := offset
		tokenLine, tokenColumn := line, column
		// Track the line/column after this token.
		for _, ch := range raw {
			if ch == '\n' {
				line++
				column = 0
			} else {
				column++
			}
		}
		offset += len(raw)
		switch kind {
		case html.StartTagToken, html.SelfClosingTagToken:
			tagBytes, _ := z.TagName()
			tag := string(tagBytes)
			attrs := tagAttributes(raw)
			if !imagesOnly || tag == "img" || tag == "a" {
				stylesheet := false
				if tag == "link" {
					for _, attr := range attrs {
						if attr.name == "rel" && strings.Contains(strings.ToLower(attr.value), "stylesheet") {
							stylesheet = true
						}
					}
				}
				module := false
				for _, attr := range attrs {
					if tag == "script" && attr.name == "type" && strings.ToLower(strings.TrimSpace(attr.value)) == "module" {
						module = true
					}
				}
				scriptType := ""
				for _, attr := range attrs {
					if attr.name == "type" && attr.value != "" {
						scriptType = strings.ToLower(strings.TrimSpace(attr.value))
					}
				}
				head, _, _ := strings.Cut(scriptType, ";")
				javascript := tag == "script" && (module || head == "" || head == "text/javascript" || head == "application/javascript" ||
					head == "text/ecmascript" || head == "application/ecmascript" || head == "text/jscript" || head == "text/livescript")
				media := tag == "img" || tag == "video" || tag == "audio" || tag == "source" || tag == "track" ||
					tag == "model-viewer" || tag == "script"
				for _, attr := range attrs {
					name, value := attr.name, attr.value
					if name == "" {
						continue
					}
					valueStart := start + attr.valueStart
					valueEnd := start + attr.valueEnd
					if imagesOnly {
						// An odd run of backslashes before the tag escapes it.
						trailing := len(source[:start]) - len(strings.TrimRight(source[:start], "\\"))
						if trailing%2 == 1 {
							continue
						}
					}
					if value != "" && name == "style" && !imagesOnly {
						decoded := stdhtml.UnescapeString(value)
						updated := e.inlineCSS(decoded)
						if updated != decoded {
							escaped := escapeHTMLQuote(updated)
							if attr.unquoted {
								escaped = "\"" + escaped + "\""
							}
							changes = append(changes, sourceChange{valueStart, valueEnd, escaped})
						}
					} else if value != "" && (media && name == "src" ||
						tag == "video" && name == "poster" ||
						stylesheet && name == "href" ||
						tag == "a" && name == "href" && isLocalPDF(value)) {
						updated := e.add(value, addOptions{
							xml: true, stylesheet: stylesheet && name == "href",
							module: module && name == "src", javascript: javascript && name == "src",
							mediaTime: (tag == "video" || tag == "audio" || tag == "source") && name == "src",
						})
						if updated != stdhtml.UnescapeString(value) {
							if strings.HasPrefix(updated, "assets/") {
								path, fragment, hasFragment := strings.Cut(updated, "#")
								updated = "./" + quote(path, "/")
								if hasFragment {
									updated += "#" + fragment
								}
							}
							escaped := escapeHTMLQuote(updated)
							if attr.unquoted {
								escaped = "\"" + escaped + "\""
							}
							changes = append(changes, sourceChange{valueStart, valueEnd, escaped})
						}
					} else if value != "" && (tag == "img" || tag == "source") && name == "srcset" {
						for _, span := range srcsetURLs(value) {
							candidate := value[span[0]:span[1]]
							updated := e.add(candidate, addOptions{xml: true})
							if updated == stdhtml.UnescapeString(candidate) {
								continue
							}
							if strings.HasPrefix(updated, "assets/") {
								path, fragment, hasFragment := strings.Cut(updated, "#")
								updated = "./" + quote(path, "/")
								if hasFragment {
									updated += "#" + fragment
								}
							}
							escaped := escapeHTMLQuote(updated)
							end := span[1]
							if attr.unquoted {
								tail := end
								for tail < len(value) && value[tail] == ',' {
									tail++
								}
								escaped = "\"" + escaped + value[end:tail] + "\""
								end = tail
							}
							changes = append(changes, sourceChange{valueStart + span[0], valueStart + end, escaped})
						}
					}
				}
				if tag == "style" && !imagesOnly {
					inStyle = true
				}
				if tag == "script" && javascript && !imagesOnly {
					inScript = true
					inModule = module
				}
			}
			if kind == html.SelfClosingTagToken {
				if tag == "style" {
					inStyle = false
				}
				if tag == "script" {
					inModule, inScript = false, false
				}
			}
		case html.EndTagToken:
			tagBytes, _ := z.TagName()
			tag := string(tagBytes)
			if tag == "style" {
				inStyle = false
			}
			if tag == "script" {
				inModule, inScript = false, false
			}
		case html.TextToken:
			data := raw
			if inStyle {
				start := position(tokenLine, tokenColumn)
				updated := e.inlineCSS(data)
				if updated != data {
					changes = append(changes, sourceChange{start, start + len(data), updated})
				}
			} else if inScript && (inModule || mayReferenceLocalAssets(data)) {
				start := position(tokenLine, tokenColumn)
				rawBytes := []byte(data)
				updated := e.bundleJS(rawBytes, e.base)
				e.inlineTotal += max(0, len(updated)-len(rawBytes))
				if e.inlineTotal > maxTotal {
					e.fail("inline module dependencies are over 64 MiB")
				}
				text := string(updated)
				if text != data {
					changes = append(changes, sourceChange{start, start + len(data), text})
				}
			}
		}
	}
	return applyChanges(source, changes)
}

type tagAttr struct {
	name, value          string
	valueStart, valueEnd int
	unquoted             bool
}

// tagAttributes lists attributes of a raw start tag with value positions.
func tagAttributes(raw string) []tagAttr {
	head := startTagNameRE.FindString(raw)
	if head == "" {
		return nil
	}
	var attrs []tagAttr
	at := len(head)
	for at < len(raw) {
		m := attrRE.FindStringSubmatchIndex(raw[at:])
		if m == nil || m[1] == m[0] {
			break
		}
		name := raw[at+m[2] : at+m[3]]
		attr := tagAttr{name: strings.ToLower(name)}
		for _, group := range []struct {
			index    int
			unquoted bool
		}{{2, false}, {3, false}, {4, true}} {
			index := group.index * 2
			if index+1 < len(m) && m[index] >= 0 {
				attr.valueStart = at + m[index]
				attr.valueEnd = at + m[index+1]
				attr.value = raw[attr.valueStart:attr.valueEnd]
				attr.unquoted = group.unquoted
				break
			}
		}
		if attr.valueStart == 0 && attr.valueEnd == 0 {
			attr.valueStart, attr.valueEnd = at+m[3], at+m[3]
		}
		attrs = append(attrs, attr)
		at += m[1]
	}
	return attrs
}
