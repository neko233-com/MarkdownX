package mdxb

import (
	"fmt"
	"strings"
)

// moduleRef is one JavaScript reference found by the tokenizer: the byte span
// of the literal, its value, and how it is used.
type moduleRef struct {
	Start, End int
	Value      string
	Kind       string // module, fetch, dom or resource
}

type jsToken struct {
	kind       string
	value      string
	start, end int
}

// mayReferenceLocalAssets quickly rejects JavaScript with no asset work.
func mayReferenceLocalAssets(source string) bool {
	return strings.Contains(source, "import") || strings.Contains(source, "fetch") ||
		strings.Contains(source, "Audio") ||
		(strings.Contains(source, "src") || strings.Contains(source, "setAttribute")) &&
			(strings.Contains(source, "Image") || strings.Contains(source, "createElement"))
}

// moduleReferences locates literal JavaScript module imports and media paths
// without treating strings as code.
func moduleReferences(source string) ([]moduleRef, error) {
	if !strings.Contains(source, "import") && !strings.Contains(source, "export") && !mayReferenceLocalAssets(source) {
		return nil, nil
	}
	var tokens []jsToken
	n := len(source)
	emit := func(kind, value string, start, end int) error {
		if len(tokens) >= 1_000_000 {
			return fmt.Errorf("JavaScript has too many tokens")
		}
		tokens = append(tokens, jsToken{kind, value, start, end})
		return nil
	}
	identChar := func(c byte) bool { return isAlpha(c) || c == '_' || c == '$' || c >= 0x80 }
	digit := func(c byte) bool { return c >= '0' && c <= '9' }

	var template func(at int) (int, error)
	var code func(at int, stopBrace bool) (int, error)

	template = func(at int) (int, error) {
		start := at
		at++
		if err := emit("template", "`", start, at); err != nil {
			return 0, err
		}
		for at < n {
			if source[at] == '\\' {
				at = escapeEnd(source, at)
				continue
			}
			if source[at] == '`' {
				if err := emit("template", "`", at, at+1); err != nil {
					return 0, err
				}
				return at + 1, nil
			}
			if strings.HasPrefix(source[at:], "${") {
				var err error
				at, err = code(at+2, true)
				if err != nil {
					return 0, err
				}
				continue
			}
			at++
		}
		return 0, fmt.Errorf("unterminated JavaScript template")
	}

	code = func(at int, stopBrace bool) (int, error) {
		depth := 0
		var parens []bool
		for at < n {
			ch := source[at]
			if space(source, at) {
				_, size := utf8Decode(source[at:])
				at += size
				continue
			}
			if strings.HasPrefix(source[at:], "//") {
				end := strings.IndexByte(source[at+2:], '\n')
				if end < 0 {
					at = n
				} else {
					at += 2 + end + 1
				}
				continue
			}
			if strings.HasPrefix(source[at:], "/*") {
				end := strings.Index(source[at+2:], "*/")
				if end < 0 {
					return 0, fmt.Errorf("unterminated JavaScript comment")
				}
				at += 2 + end + 2
				continue
			}
			if ch == '"' || ch == '\'' {
				start, quoteChar := at, ch
				at++
				for at < n {
					if source[at] == '\\' {
						at = escapeEnd(source, at)
						continue
					}
					if source[at] == quoteChar {
						break
					}
					if source[at] == '\r' || source[at] == '\n' {
						return 0, fmt.Errorf("unterminated JavaScript string")
					}
					at++
				}
				if at >= n {
					return 0, fmt.Errorf("unterminated JavaScript string")
				}
				if err := emit("string", source[start+1:at], start, at+1); err != nil {
					return 0, err
				}
				at++
				continue
			}
			if ch == '`' {
				var err error
				at, err = template(at)
				if err != nil {
					return 0, err
				}
				continue
			}
			if ch == '}' && stopBrace && depth == 0 {
				return at + 1, nil
			}
			if ch == '{' {
				depth++
			} else if ch == '}' && depth > 0 {
				depth--
			}
			if ch == '/' {
				var previous *jsToken
				if len(tokens) > 0 {
					previous = &tokens[len(tokens)-1]
				}
				regexStart := previous == nil || previous.kind == "control_close" ||
					previous.kind == "punct" && !strings.Contains(")]}", previous.value) && previous.value != "++" && previous.value != "--" ||
					previous.kind == "word" && containsWord([]string{"return", "throw", "case", "delete", "void", "typeof", "new", "yield", "await", "in", "of"}, previous.value)
				if regexStart {
					start, inClass := at, false
					at++
					for at < n {
						if source[at] == '\\' {
							at = escapeEnd(source, at)
							continue
						}
						if source[at] == '[' {
							inClass = true
						} else if source[at] == ']' {
							inClass = false
						} else if source[at] == '/' && !inClass {
							break
						}
						if source[at] == '\r' || source[at] == '\n' {
							return 0, fmt.Errorf("unterminated JavaScript regular expression")
						}
						at++
					}
					if at >= n {
						return 0, fmt.Errorf("unterminated JavaScript regular expression")
					}
					at++
					for at < n && (isAlphaNum(source[at]) || source[at] == '_' || source[at] == '$') {
						at++
					}
					if err := emit("regex", source[start:at], start, at); err != nil {
						return 0, err
					}
					continue
				}
			}
			if identChar(ch) && !digit(ch) {
				start := at
				at++
				for at < n && identChar(source[at]) {
					at++
				}
				if err := emit("word", source[start:at], start, at); err != nil {
					return 0, err
				}
				continue
			}
			if digit(ch) {
				start := at
				at++
				for at < n && (isAlphaNum(source[at]) || source[at] == '.' || source[at] == '_') {
					at++
				}
				if err := emit("number", source[start:at], start, at); err != nil {
					return 0, err
				}
				continue
			}
			punct := string(ch)
			for _, candidate := range []string{"?.", "++", "--", "=>"} {
				if strings.HasPrefix(source[at:], candidate) {
					punct = candidate
					break
				}
			}
			var previous *jsToken
			if len(tokens) > 0 {
				previous = &tokens[len(tokens)-1]
			}
			if punct == "(" {
				control := previous != nil && previous.kind == "word" && containsWord([]string{"if", "while", "for", "with", "switch", "catch"}, previous.value)
				parens = append(parens, control)
			}
			controlClose := false
			if punct == ")" && len(parens) > 0 {
				controlClose = parens[len(parens)-1]
				parens = parens[:len(parens)-1]
			}
			kind := "punct"
			if controlClose {
				kind = "control_close"
			}
			if err := emit(kind, punct, at, at+len(punct)); err != nil {
				return 0, err
			}
			at += len(punct)
		}
		if stopBrace {
			return 0, fmt.Errorf("unterminated JavaScript template expression")
		}
		return at, nil
	}

	if _, err := code(0, false); err != nil {
		return nil, err
	}

	// Scope of every token, from brace nesting.
	scopes := make([]int, len(tokens))
	stack := []int{0}
	nextScope := 0
	for i, token := range tokens {
		if token.value == "}" && len(stack) > 1 {
			stack = stack[:len(stack)-1]
		}
		scopes[i] = stack[len(stack)-1]
		if token.value == "{" {
			nextScope++
			stack = append(stack, nextScope)
		}
	}
	builtins := map[string]bool{"fetch": true, "Image": true, "Audio": true, "document": true, "window": true, "self": true, "globalThis": true}
	shadowed := map[string]bool{}
	bindingSteps := 0
	for i, token := range tokens {
		word := token.value
		if word != "const" && word != "let" && word != "var" && word != "import" {
			continue
		}
		start := i + 1
		if word == "import" && start+2 < len(tokens) && tokens[start].value == "*" &&
			tokens[start+1].value == "as" && tokens[start+2].kind == "word" && builtins[tokens[start+2].value] {
			shadowed[tokens[start+2].value] = true
		}
		if word == "import" && start+1 < len(tokens) && tokens[start].kind == "word" && tokens[start+1].value == "," {
			start += 2
		}
		if start >= len(tokens) || (tokens[start].value != "{" && tokens[start].value != "[") {
			continue
		}
		opening := tokens[start].value
		closing := "}"
		if opening == "[" {
			closing = "]"
		}
		nesting, closed := 0, false
		for _, inner := range tokens[start:min(start+4096, len(tokens))] {
			bindingSteps++
			if bindingSteps > 2_000_000 {
				break
			}
			if inner.value == opening {
				nesting++
			}
			if inner.value == closing {
				nesting--
				if nesting == 0 {
					closed = true
					break
				}
			}
			if inner.kind == "word" && builtins[inner.value] {
				shadowed[inner.value] = true
			}
		}
		if !closed {
			for name := range builtins {
				shadowed[name] = true
			}
		}
		if bindingSteps > 2_000_000 {
			break
		}
	}
	for i, token := range tokens {
		name := token.value
		if token.kind != "word" || !builtins[name] {
			continue
		}
		declaration := i > 0 && (containsWord([]string{"const", "let", "var", "function", "class", "import"}, tokens[i-1].value) ||
			tokens[i-1].value == "," && i+1 < len(tokens) && tokens[i+1].value == "=")
		parameter := i+1 < len(tokens) && (tokens[i+1].value == "=>" ||
			i > 0 && (tokens[i-1].value == "(" || tokens[i-1].value == ",") && (tokens[i+1].value == ")" || tokens[i+1].value == "," || tokens[i+1].value == "="))
		if declaration || parameter {
			shadowed[name] = true
		}
	}
	parameterSteps := 0
	for i, token := range tokens {
		word := token.value
		if token.kind != "word" || (word != "function" && word != "catch") {
			continue
		}
		start := -1
		for j := i + 1; j < min(len(tokens), i+32); j++ {
			if tokens[j].value == "(" {
				start = j
				break
			}
		}
		if start < 0 {
			continue
		}
		nesting, closed := 0, false
		for _, inner := range tokens[start:min(start+4096, len(tokens))] {
			parameterSteps++
			if parameterSteps > 2_000_000 {
				break
			}
			if inner.value == "(" {
				nesting++
			}
			if inner.value == ")" {
				nesting--
				if nesting == 0 {
					closed = true
					break
				}
			}
			if inner.kind == "word" && builtins[inner.value] {
				shadowed[inner.value] = true
			}
		}
		if !closed {
			for name := range builtins {
				shadowed[name] = true
			}
		}
		if parameterSteps > 2_000_000 {
			break
		}
	}

	type element struct{ index, scope int }
	elements := map[string]element{}
	declarations := map[string]int{}
	initializerSteps := 0
	endsInitializer := func(end int) bool {
		if end+1 >= len(tokens) {
			return true
		}
		following := tokens[end+1]
		return containsWord([]string{";", ",", ")", "}"}, following.value) ||
			following.kind == "word" && strings.ContainsAny(source[tokens[end].end:following.start], "\r\n")
	}
	for i, token := range tokens {
		if token.kind != "word" || (token.value != "const" && token.value != "let" && token.value != "var") ||
			i+1 >= len(tokens) || tokens[i+1].kind != "word" {
			continue
		}
		name := tokens[i+1].value
		declarations[name]++
		restEnd := min(i+9, len(tokens))
		var rest []string
		for _, item := range tokens[i+2 : restEnd] {
			rest = append(rest, item.value)
		}
		constructor := len(rest) >= 3 && rest[0] == "=" && rest[1] == "new" && (rest[2] == "Image" || rest[2] == "Audio") && !shadowed[rest[2]]
		if constructor && i+5 < len(tokens) && tokens[i+5].value == "(" {
			nesting, end := 0, -1
			for j := i + 5; j < min(len(tokens), i+261); j++ {
				initializerSteps++
				if initializerSteps > 2_000_000 {
					break
				}
				if tokens[j].value == "(" {
					nesting++
				}
				if tokens[j].value == ")" {
					nesting--
					if nesting == 0 {
						end = j
						break
					}
				}
			}
			constructor = end >= 0 && endsInitializer(end)
		} else if constructor {
			constructor = endsInitializer(i + 4)
		}
		created := !shadowed["document"] && len(rest) >= 7 && rest[0] == "=" && rest[1] == "document" &&
			rest[2] == "." && rest[3] == "createElement" && rest[4] == "(" && tokens[i+7].kind == "string" &&
			containsWord([]string{"img", "audio", "video", "source"}, strings.ToLower(rest[5])) && rest[6] == ")" &&
			endsInitializer(i+8)
		if (constructor || created) && token.value == "const" {
			elements[name] = element{i, scopes[i]}
		}
	}
	for name := range elements {
		if declarations[name] != 1 {
			delete(elements, name)
		}
	}
	arrowSteps := 0
	for i, token := range tokens {
		if token.value != "=>" || i == 0 {
			continue
		}
		if tokens[i-1].kind == "word" {
			name := tokens[i-1].value
			delete(elements, name)
			if builtins[name] {
				shadowed[name] = true
			}
		} else if tokens[i-1].value == ")" {
			nesting, start := 0, -1
			for j := i - 1; j >= 0; j-- {
				arrowSteps++
				if arrowSteps > 2_000_000 {
					elements = map[string]element{}
					break
				}
				if tokens[j].value == ")" {
					nesting++
				} else if tokens[j].value == "(" {
					nesting--
					if nesting == 0 {
						start = j
						break
					}
				}
			}
			if start < 0 {
				elements = map[string]element{}
				break
			}
			for _, inner := range tokens[start+1 : i-1] {
				if inner.kind == "word" {
					delete(elements, inner.value)
					if builtins[inner.value] {
						shadowed[inner.value] = true
					}
				}
			}
		}
	}
	if shadowed["Image"] || shadowed["Audio"] || shadowed["document"] {
		elements = map[string]element{}
	}
	var result []moduleRef
	for i, token := range tokens {
		kind, word := token.kind, token.value
		if el, ok := elements[word]; kind == "word" && ok && el.index < i && el.scope == scopes[i] &&
			(i == 0 || (tokens[i-1].value != "." && tokens[i-1].value != "?.")) && i+4 < len(tokens) && tokens[i+1].value == "." {
			assignment := tokens[i+2].value == "src" && tokens[i+3].value == "=" &&
				(i+5 == len(tokens) || containsWord([]string{";", ")", ",", "}"}, tokens[i+5].value))
			attribute := i+7 < len(tokens) && tokens[i+2].value == "setAttribute" && tokens[i+3].value == "(" &&
				tokens[i+4].kind == "string" && strings.ToLower(tokens[i+4].value) == "src" &&
				tokens[i+5].value == "," && tokens[i+7].value == ")"
			position := -1
			if assignment {
				position = i + 4
			} else if attribute {
				position = i + 6
			}
			if position >= 0 && tokens[position].kind == "string" {
				item := tokens[position]
				if strings.Contains(item.value, "\\\\") {
					return nil, fmt.Errorf("escaped JavaScript media paths are not supported")
				}
				result = append(result, moduleRef{item.start, item.end, item.value, "dom"})
			}
		}
		if kind == "word" && word == "new" && !shadowed["Audio"] && i+4 < len(tokens) &&
			tokens[i+1].value == "Audio" && tokens[i+2].value == "(" && tokens[i+3].kind == "string" && tokens[i+4].value == ")" {
			item := tokens[i+3]
			if strings.Contains(item.value, "\\\\") {
				return nil, fmt.Errorf("escaped JavaScript media paths are not supported")
			}
			result = append(result, moduleRef{item.start, item.end, item.value, "dom"})
		}
		globalFetch := false
		if i == 0 || (tokens[i-1].value != "." && tokens[i-1].value != "?.") {
			globalFetch = !shadowed["fetch"]
		} else {
			globalFetch = i >= 2 && (tokens[i-2].value == "window" || tokens[i-2].value == "globalThis" || tokens[i-2].value == "self") &&
				!shadowed[tokens[i-2].value] && (i == 2 || (tokens[i-3].value != "." && tokens[i-3].value != "?."))
		}
		if kind == "word" && word == "fetch" && globalFetch && i+3 < len(tokens) &&
			tokens[i+1].value == "(" && tokens[i+2].kind == "string" && (tokens[i+3].value == ")" || tokens[i+3].value == ",") {
			item := tokens[i+2]
			if strings.Contains(item.value, "\\\\") {
				return nil, fmt.Errorf("escaped JavaScript fetch paths are not supported")
			}
			result = append(result, moduleRef{item.start, item.end, item.value, "fetch"})
		}
		if kind == "word" && word == "new" && i+10 < len(tokens) &&
			tokens[i+1].value == "URL" && tokens[i+2].value == "(" && tokens[i+3].kind == "string" {
			urlRest := []string{}
			for _, item := range tokens[i+4 : i+11] {
				urlRest = append(urlRest, item.value)
			}
			if strings.Join(urlRest, " ") == ", import . meta . url )" {
				item := tokens[i+3]
				if strings.Contains(item.value, "\\\\") {
					return nil, fmt.Errorf("escaped JavaScript resource paths are not supported")
				}
				result = append(result, moduleRef{item.start, item.end, item.value, "resource"})
			}
		}
		if kind != "word" || (word != "import" && word != "export") || (i > 0 && (tokens[i-1].value == "." || tokens[i-1].value == "?.")) {
			continue
		}
		start := i + 1
		if start >= len(tokens) {
			continue
		}
		token := tokens[start]
		position := -1
		if word == "import" && token.kind == "string" {
			position = start
		} else if word == "import" && token.value == "(" {
			if start+2 < len(tokens) && tokens[start+1].kind == "string" && (tokens[start+2].value == ")" || tokens[start+2].value == ",") {
				position = start + 1
			}
		} else if word == "export" && token.value != "{" && token.value != "*" {
			continue
		} else if word == "import" && token.kind != "word" && token.value != "{" && token.value != "*" {
			continue
		} else {
			for j := start; j < min(len(tokens), start+4096); j++ {
				if tokens[j].value == ";" || tokens[j].value == "import" || tokens[j].value == "export" {
					break
				}
				if tokens[j].value == "from" && j+1 < len(tokens) && tokens[j+1].kind == "string" {
					position = j + 1
					break
				}
			}
		}
		if position >= 0 {
			item := tokens[position]
			if strings.Contains(item.value, "\\\\") {
				return nil, fmt.Errorf("escaped JavaScript module paths are not supported")
			}
			result = append(result, moduleRef{item.start, item.end, item.value, "module"})
		}
	}
	return result, nil
}

func containsWord(words []string, value string) bool {
	for _, word := range words {
		if word == value {
			return true
		}
	}
	return false
}

func isAlphaNum(c byte) bool { return isAlpha(c) || c >= '0' && c <= '9' }
