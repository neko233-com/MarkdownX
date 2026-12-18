package mdxb

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
)

var (
	dashRE     = regexp.MustCompile(`-+`)
	assetKeyRE = regexp.MustCompile(`^assets/[^\\:\x00-\x1f\x7f-\x9f]+$`)
)

func isLetterOrDigit(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

func regexpAssetKey() *regexp.Regexp { return assetKeyRE }

// catchFatal turns the embedder's user-facing panic into an error at an
// exported boundary, so library callers never see a panic.
func catchFatal(err *error) {
	if recovered := recover(); recovered != nil {
		if f, ok := recovered.(Fatal); ok {
			*err = f
			return
		}
		panic(recovered)
	}
}

// asNumber reads a JSON number or a Go integer from a value map.
func asNumber(value any) (float64, bool) {
	switch n := value.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		v, err := n.Float64()
		return v, err == nil
	}
	return 0, false
}

// marshalIndent writes pretty JSON: raw UTF-8, two spaces.
func marshalIndent(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// splitLines drops line endings like str.splitlines.
func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
