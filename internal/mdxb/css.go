package mdxb

import (
	"strings"
	"unicode/utf8"
)

// cssRef is one URL token or @import string in a stylesheet.
type cssRef struct {
	Start, End int
	Value      string
	Imported   bool
	Function   bool
}

// cssEscape decodes one CSS escape starting at the backslash.
func cssEscape(source string, i int) (string, int) {
	i++
	if i >= len(source) {
		return "\uFFFD", i
	}
	if source[i] == '\r' || source[i] == '\n' || source[i] == '\f' {
		if source[i] == '\r' && i+1 < len(source) && source[i+1] == '\n' {
			return "", i + 2
		}
		return "", i + 1
	}
	hex := 0
	for hex < 6 && i+hex < len(source) {
		if _, ok := unhex(source[i+hex]); !ok {
			break
		}
		hex++
	}
	if hex > 0 {
		value := 0
		for j := 0; j < hex; j++ {
			digit, _ := unhex(source[i+j])
			value = value*16 + int(digit)
		}
		i += hex
		if i < len(source) && space(source, i) {
			if source[i] == '\r' && i+1 < len(source) && source[i+1] == '\n' {
				i += 2
			} else {
				_, size := utf8.DecodeRuneInString(source[i:])
				i += size
			}
		}
		if value > 0 && value <= 0x10ffff && !(value >= 0xd800 && value <= 0xdfff) {
			return string(rune(value)), i
		}
		return "\uFFFD", i
	}
	r, size := utf8.DecodeRuneInString(source[i:])
	return string(r), i + size
}

// cssString reads a quoted CSS string.
func cssString(source string, i int) (string, int, bool) {
	delim := source[i]
	i++
	var b strings.Builder
	for i < len(source) {
		if source[i] == delim {
			return b.String(), i + 1, true
		}
		if source[i] == '\r' || source[i] == '\n' || source[i] == '\f' {
			return "", 0, false
		}
		if source[i] == '\\' {
			value, next := cssEscape(source, i)
			b.WriteString(value)
			i = next
		} else {
			r, size := utf8.DecodeRuneInString(source[i:])
			b.WriteRune(r)
			i += size
		}
	}
	return "", 0, false
}

// cssIdent reads a CSS identifier.
func cssIdent(source string, i int) (string, int) {
	var b strings.Builder
	for i < len(source) {
		c := source[i]
		if c == '\\' {
			value, next := cssEscape(source, i)
			b.WriteString(value)
			i = next
		} else if isAlphaNum(c) || c == '-' || c == '_' || c >= 128 {
			b.WriteByte(c)
			i++
		} else {
			break
		}
	}
	return b.String(), i
}

func cssIdentStart(c byte) bool { return isAlpha(c) || c == '-' || c == '_' || c == '\\' || c >= 128 }

// cssReferences finds URL tokens and @import strings, skipping comments and
// other strings.
func cssReferences(source string) []cssRef {
	var result []cssRef
	pendingImport := false
	i := 0
	for i < len(source) {
		if strings.HasPrefix(source[i:], "/*") {
			end := strings.Index(source[i+2:], "*/")
			if end < 0 {
				i = len(source)
			} else {
				i += 2 + end + 2
			}
			continue
		}
		if space(source, i) {
			_, size := utf8.DecodeRuneInString(source[i:])
			i += size
			continue
		}
		start := i
		if source[i] == '@' {
			var name string
			name, i = cssIdent(source, i+1)
			pendingImport = strings.ToLower(name) == "import"
			continue
		}
		if source[i] == '"' || source[i] == '\'' {
			value, next, ok := cssString(source, i)
			if !ok {
				break
			}
			i = next
			if pendingImport {
				result = append(result, cssRef{Start: start, End: i, Value: value, Imported: true})
			}
			pendingImport = false
			continue
		}
		if cssIdentStart(source[i]) {
			var name string
			name, i = cssIdent(source, i)
			if strings.ToLower(name) == "url" && i < len(source) && source[i] == '(' {
				i++
				for i < len(source) && space(source, i) {
					_, size := utf8.DecodeRuneInString(source[i:])
					i += size
				}
				var value string
				if i < len(source) && (source[i] == '"' || source[i] == '\'') {
					parsed, next, ok := cssString(source, i)
					if !ok {
						break
					}
					value, i = parsed, next
					for i < len(source) && space(source, i) {
						_, size := utf8.DecodeRuneInString(source[i:])
						i += size
					}
					if i >= len(source) || source[i] != ')' {
						pendingImport = false
						continue
					}
					i++
				} else {
					var b strings.Builder
					for i < len(source) && source[i] != ')' {
						if source[i] == '\\' {
							escaped, next := cssEscape(source, i)
							b.WriteString(escaped)
							i = next
						} else {
							r, size := utf8.DecodeRuneInString(source[i:])
							b.WriteRune(r)
							i += size
						}
					}
					if i >= len(source) {
						break
					}
					i++
					value = strings.TrimSpace(b.String())
				}
				result = append(result, cssRef{Start: start, End: i, Value: value, Imported: pendingImport, Function: true})
			}
			pendingImport = false
			continue
		}
		pendingImport = false
		i++
	}
	return result
}

// srcsetURLs lists URL spans; commas inside data URLs belong to the URL.
func srcsetURLs(value string) [][2]int {
	var spans [][2]int
	pos := 0
	for pos < len(value) {
		for pos < len(value) && (space(value, pos) || value[pos] == ',') {
			_, size := utf8.DecodeRuneInString(value[pos:])
			pos += size
		}
		start := pos
		for pos < len(value) && !space(value, pos) {
			pos++
		}
		end := pos
		for end > start && value[end-1] == ',' {
			end--
		}
		if start < end {
			spans = append(spans, [2]int{start, end})
		}
		if end != pos {
			continue
		}
		depth := 0
		for pos < len(value) {
			ch := value[pos]
			pos++
			if ch == '(' {
				depth++
			} else if ch == ')' {
				depth = max(0, depth-1)
			} else if ch == ',' && depth == 0 {
				break
			}
		}
	}
	return spans
}
