package mdxb

import (
	"fmt"
	"html"
	"strings"
	"unicode/utf8"
)

// quote percent-encodes like urllib.parse.quote: unreserved bytes and the
// caller's safe set stay, everything else becomes %XX over UTF-8 bytes.
func quote(s, safe string) string {
	const unreserved = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_.-~"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if strings.IndexByte(unreserved, c) >= 0 || strings.IndexByte(safe, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// unquoteBytes decodes %XX escapes, leaving invalid escapes literal.
func unquoteBytes(s string) []byte {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s)+0 && i+2 <= len(s)-1 {
			if hi, ok := unhex(s[i+1]); ok {
				if lo, ok := unhex(s[i+2]); ok {
					out = append(out, hi<<4|lo)
					i += 2
					continue
				}
			}
		}
		out = append(out, s[i])
	}
	return out
}

// unquote decodes %XX escapes as UTF-8, replacing invalid sequences.
func unquote(s string) string {
	return strings.ToValidUTF8(string(unquoteBytes(s)), "\uFFFD")
}

// urlParts is a lenient URL split.
type urlParts struct {
	scheme, netloc, path, query, fragment string
}

// splitURL splits without validating escapes, as urllib.parse.urlsplit does.
func splitURL(raw string) urlParts {
	var p urlParts
	// Strip tab/newline/CR and leading/trailing C0 controls and spaces.
	raw = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, raw)
	raw = strings.TrimFunc(raw, func(r rune) bool { return r <= ' ' })
	if i := strings.IndexByte(raw, '#'); i >= 0 {
		p.fragment, raw = raw[i+1:], raw[:i]
	}
	if i := strings.IndexByte(raw, '?'); i >= 0 {
		p.query, raw = raw[i+1:], raw[:i]
	}
	if i := schemeEnd(raw); i > 0 {
		p.scheme, raw = raw[:i], raw[i+1:]
	}
	if strings.HasPrefix(raw, "//") {
		rest := raw[2:]
		end := len(rest)
		if i := strings.IndexAny(rest, "/?#"); i >= 0 {
			end = i
		}
		p.netloc, raw = rest[:end], rest[end:]
	}
	p.path = raw
	return p
}

// schemeEnd finds the colon ending a URL scheme, 0 when there is none.
func schemeEnd(raw string) int {
	if raw == "" || !isAlpha(raw[0]) {
		return 0
	}
	for i := 1; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c == ':':
			return i
		case isAlpha(c) || c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.':
		default:
			return 0
		}
	}
	return 0
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// htmlUnescape decodes entities, as html.unescape.
func htmlUnescape(s string) string { return html.UnescapeString(s) }

// escapeEnd skips a backslash escape: the slash and one rune.
func escapeEnd(text string, i int) int {
	_, size := utf8.DecodeRuneInString(text[i+1:])
	return i + 1 + size
}

// space reports whether a rune starting at i is Unicode whitespace.
func space(text string, i int) bool {
	if i >= len(text) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(text[i:])
	return isSpaceRune(r)
}

// skipSpace advances past Unicode whitespace starting at i.
func skipSpace(text string, i int) int {
	for i < len(text) {
		r, size := utf8.DecodeRuneInString(text[i:])
		if !isSpaceRune(r) {
			break
		}
		i += size
	}
	return i
}

// badPercent reports a '%' not followed by two hex digits.
func badPercent(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] != '%' {
			continue
		}
		if i+2 >= len(value) {
			return true
		}
		if _, ok := unhex(value[i+1]); !ok {
			return true
		}
		if _, ok := unhex(value[i+2]); !ok {
			return true
		}
	}
	return false
}
