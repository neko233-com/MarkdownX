package mdxb

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxAsset = 16 << 20
	maxTotal = 64 << 20
)

// bookAsset is one embedded media file.
type bookAsset struct {
	MIME string `json:"mime"`
	Data string `json:"data"`
}

// fatal is a user-facing error that ends the command with exit code 2.
// Fatal is a user-facing error that ends the command with exit code 2.
type Fatal struct{ Message string }

func (f Fatal) Error() string { return f.Message }

type fatal = Fatal

type moduleKey struct {
	path   string
	module bool
}

// embedder rewrites and embeds assets while walking one book.
type embedder struct {
	root        string
	assets      map[string]bookAsset
	base        string
	loading     map[string]bool
	inlineTotal int
	moduleCache map[moduleKey]string
}

type addOptions struct {
	xml        bool
	sourceBase string
	stylesheet bool
	module     bool
	javascript bool
	mediaTime  bool
}

func (e *embedder) fail(format string, args ...any) {
	panic(fatal{fmt.Sprintf(format, args...)})
}

// resolvePath is Path.resolve(): symlinks where they exist, absolute either way.
func resolvePath(p string) string {
	p = filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	dir, base := filepath.Split(p)
	if resolved, err := filepath.EvalSymlinks(filepath.Clean(dir)); err == nil {
		return filepath.Join(resolved, base)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

// inside reports rel when path sits under root.
func inside(root, path string) (string, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

var timeFragment = regexp.MustCompile(`^t=(?:npt:)?([0-9:.,]+)$`)
var encodedFragment = regexp.MustCompile(`^(?:%[0-9a-fA-F]{2})+$`)

func validMediaTime(fragment string) bool {
	m := timeFragment.FindStringSubmatch(fragment)
	return m != nil && strings.ContainsAny(m[1], "0123456789") && strings.Count(fragment, ",") <= 1
}

// add embeds one referenced asset and returns the replacement reference.
func (e *embedder) add(src string, options addOptions) string {
	javascript := options.javascript || options.module
	currentBase := options.sourceBase
	if currentBase == "" {
		currentBase = e.base
	}
	original := src
	if options.xml {
		src = htmlUnescape(src)
	}
	angled := strings.HasPrefix(src, "<") && strings.HasSuffix(src, ">")
	target := src
	if angled {
		target = src[1 : len(src)-1]
	}
	lower := strings.ToLower(target)
	for _, prefix := range []string{"http://", "https://", "data:", "blob:", "#"} {
		if strings.HasPrefix(lower, prefix) {
			return src
		}
	}
	parsed := splitURL(target)
	fragment := parsed.fragment
	validTime := options.mediaTime && validMediaTime(fragment)
	svgFragment := fragment != "" && !javascript && !options.stylesheet && strings.HasSuffix(strings.ToLower(unquote(parsed.path)), ".svg")
	pdfFragment := fragment != "" && !javascript && !options.stylesheet && isLocalPDF(target)
	queryAt := -1
	if javascript {
		queryAt = strings.IndexByte(target, '?')
	}
	scriptSuffix := ""
	if queryAt >= 0 {
		scriptSuffix = target[queryAt:]
	}
	encodedIdentity := options.module && strings.HasPrefix(strings.ToLower(fragment), "%3f") && encodedFragment.MatchString(fragment)
	identity := ""
	if options.module && scriptSuffix != "" {
		identity = moduleIdentity(scriptSuffix)
	} else if encodedIdentity {
		decoded := unquoteBytes(fragment)
		if utf8.Valid(decoded) {
			identity = moduleIdentity(string(decoded))
		} else {
			identity = "#" + fragment
		}
	}
	if parsed.scheme != "" || parsed.netloc != "" ||
		fragment != "" && !validTime && !svgFragment && !pdfFragment && scriptSuffix == "" && !encodedIdentity {
		e.fail("unsupported local asset reference %q in %s", target, currentBase)
	}
	path := resolvePath(filepath.Join(currentBase, unquote(parsed.path)))
	if _, ok := inside(e.root, path); !ok {
		e.fail("image is outside the book folder: %s", target)
	}
	key := unquote(parsed.path)
	if info, err := os.Stat(path); (err != nil || !info.Mode().IsRegular()) && !strings.HasPrefix(key, "./") &&
		strings.HasPrefix(key, "assets/") {
		if _, exists := e.assets[key]; exists {
			path = resolvePath(filepath.Join(e.root, key))
			if _, ok := inside(e.root, path); !ok {
				e.fail("image is outside the book folder: %s", target)
			}
		}
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		e.fail("asset does not exist: %s (relative to %s)", target, currentBase)
	}
	rootKey, ok := inside(e.root, path)
	if !ok {
		e.fail("image is outside the book folder: %s", target)
	}
	suffixLower := strings.ToLower(filepath.Ext(path))
	_, rootAsset := e.assets[rootKey]
	if strings.TrimPrefix(key, "./") == rootKey && rootAsset &&
		suffixLower != ".gltf" && suffixLower != ".glb" && !options.stylesheet && !javascript {
		if options.xml {
			return src
		}
		return original
	}
	if javascript {
		if cached, ok := e.moduleCache[moduleKey{path, options.module}]; ok {
			if options.xml {
				return cached + identity
			}
			return "./" + quote(cached, "/") + identity
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxAsset {
		e.fail("image is over 16 MiB: %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		e.fail("asset cannot be read: %s", path)
	}
	if len(raw) > maxAsset {
		e.fail("image is over 16 MiB: %s", path)
	}
	if options.stylesheet {
		if e.loading[path] {
			e.fail("circular stylesheet dependency: %s", path)
		}
		if len(e.loading) >= 16 {
			e.fail("stylesheet imports are too deep: %s", path)
		}
		e.loading[path] = true
		raw = e.bundleCSS(path, raw)
		delete(e.loading, path)
		if len(raw) > maxAsset {
			e.fail("stylesheet is over 16 MiB after packaging: %s", path)
		}
	} else if javascript && (options.module || bytes.Contains(raw, []byte("import")) || bytes.Contains(raw, []byte("fetch")) ||
		bytes.Contains(raw, []byte("Image")) || bytes.Contains(raw, []byte("Audio")) || bytes.Contains(raw, []byte("createElement"))) {
		if e.loading[path] {
			e.fail("circular JavaScript imports are not supported: %s", path)
		}
		if len(e.loading) >= 16 {
			e.fail("JavaScript imports are too deep: %s", path)
		}
		e.loading[path] = true
		raw = e.bundleJS(raw, filepath.Dir(path))
		if options.module {
			relative, _ := inside(e.root, path)
			modulePathIdentity := percentAll(relative)
			raw = append(raw, []byte("\n/* markdownx-module:"+modulePathIdentity+" */\n")...)
		}
		delete(e.loading, path)
		if len(raw) > maxAsset {
			e.fail("script is over 16 MiB after packaging: %s", path)
		}
	} else if suffixLower == ".gltf" || suffixLower == ".glb" {
		if e.loading[path] {
			e.fail("circular model dependency: %s", path)
		}
		e.loading[path] = true
		raw = e.bundleModel(path, raw)
		delete(e.loading, path)
		if len(raw) > maxAsset {
			e.fail("model is over 16 MiB after packaging: %s", path)
		}
	}
	digest := sha256.Sum256(raw)
	ext := suffixLower
	if !regexp.MustCompile(`^\.[a-z0-9]{1,12}$`).MatchString(ext) {
		ext = ".bin"
	}
	key = "assets/" + hex.EncodeToString(digest[:]) + ext
	mime := mimeOf(path)
	if options.stylesheet {
		mime = "text/css"
	} else if options.module {
		mime = "text/javascript"
	}
	e.assets[key] = bookAsset{MIME: mime, Data: base64.StdEncoding.EncodeToString(raw)}
	if javascript {
		e.moduleCache[moduleKey{path, options.module}] = key
	}
	suffix := identity
	if validTime || svgFragment || pdfFragment {
		suffix = "#" + quote(fragment, "!$&'()*+,-./:;=?@_~%")
	}
	if options.xml {
		return key + suffix
	}
	return "./" + quote(key, "/") + suffix
}

// bundleJS inlines module imports and media literals into one script.
func (e *embedder) bundleJS(raw []byte, sourceBase string) []byte {
	source := string(raw)
	if !utf8.Valid(raw) {
		e.fail("invalid JavaScript module: not UTF-8")
	}
	references, err := moduleReferences(source)
	if err != nil {
		e.fail("invalid JavaScript module: %v", err)
	}
	var changes []sourceChange
	outputBytes := len(raw)
	for _, ref := range references {
		if ref.Kind == "module" && !strings.HasPrefix(ref.Value, "./") && !strings.HasPrefix(ref.Value, "../") {
			continue
		}
		if ref.Kind != "module" && (ref.Value == "" || strings.HasPrefix(ref.Value, "/") ||
			strings.HasPrefix(ref.Value, "#") || strings.HasPrefix(ref.Value, "?") || strings.Contains(ref.Value, ":")) {
			continue
		}
		parts := splitURL(ref.Value)
		base := sourceBase
		if ref.Kind == "fetch" || ref.Kind == "dom" {
			base = e.base
		}
		key := e.add(parts.path, addOptions{xml: true, sourceBase: base, module: ref.Kind == "module"})
		asset := e.assets[key]
		data := "data:" + asset.MIME + ";base64," + asset.Data
		suffix := ref.Value[len(parts.path):]
		if ref.Kind != "module" {
			if parts.fragment != "" {
				data += "#" + parts.fragment
			}
		} else if suffix != "" {
			data += moduleIdentity(suffix)
		}
		replacementBytes, _ := json.Marshal(data)
		replacement := string(replacementBytes)
		outputBytes += len(replacement) - len(source[ref.Start:ref.End])
		if outputBytes > maxAsset {
			e.fail("JavaScript is over 16 MiB after packaging")
		}
		changes = append(changes, sourceChange{ref.Start, ref.End, replacement})
	}
	return []byte(applyChanges(source, changes))
}

// bundleCSS inlines url() and @import dependencies into one stylesheet.
func (e *embedder) bundleCSS(path string, raw []byte) []byte {
	source := string(raw)
	if !utf8.Valid(raw) {
		e.fail("stylesheet is not UTF-8: %s", path)
	}
	var changes []sourceChange
	outputBytes := len(raw)
	for _, ref := range cssReferences(source) {
		target := strings.TrimSpace(ref.Value)
		lower := strings.ToLower(target)
		if target == "" || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "//") ||
			strings.HasPrefix(lower, "http:") || strings.HasPrefix(lower, "https:") ||
			strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "blob:") {
			continue
		}
		parts := splitURL(target)
		if parts.scheme != "" || parts.netloc != "" || parts.path == "" {
			e.fail("unsupported stylesheet dependency: %q", target)
		}
		key := e.add(parts.path, addOptions{xml: true, sourceBase: filepath.Dir(path), stylesheet: ref.Imported})
		key = unquote(strings.TrimPrefix(key, "./"))
		asset, ok := e.assets[key]
		if !ok {
			e.fail("stylesheet dependency could not be embedded: %q", target)
		}
		url := "data:" + asset.MIME + ";base64," + asset.Data
		if parts.fragment != "" {
			url += "#" + quote(parts.fragment, "!$&'()*+,-./:;=?@_~%")
		}
		replacement := "\"" + url + "\""
		if ref.Function {
			replacement = "url(\"" + url + "\")"
		}
		outputBytes += len(replacement) - len(source[ref.Start:ref.End])
		if outputBytes > maxAsset {
			e.fail("stylesheet is over 16 MiB after packaging: %s", path)
		}
		changes = append(changes, sourceChange{ref.Start, ref.End, replacement})
	}
	return []byte(applyChanges(source, changes))
}

// inlineCSS bundles a style attribute or <style> body.
func (e *embedder) inlineCSS(value string) string {
	raw := []byte(value)
	if len(raw) > maxAsset {
		e.fail("inline stylesheet is over 16 MiB")
	}
	updated := e.bundleCSS(filepath.Join(e.base, "__markdownx_inline__.css"), raw)
	e.inlineTotal += max(0, len(updated)-len(raw))
	if e.inlineTotal > maxTotal {
		e.fail("inline stylesheet dependencies are over 64 MiB")
	}
	return string(updated)
}

// bundleModel rewrites glTF/GLB buffer and image URIs to embedded assets.
func (e *embedder) bundleModel(path string, data []byte) []byte {
	rewriteJSON := func(value map[string]any) bool {
		changed := false
		for _, group := range []string{"buffers", "images"} {
			items, ok := value[group]
			if !ok {
				continue
			}
			list, ok := items.([]any)
			if !ok {
				e.fail("invalid glTF %s: %s", group, path)
			}
			for _, entry := range list {
				item, ok := entry.(map[string]any)
				if !ok {
					e.fail("invalid glTF %s entry: %s", group, path)
				}
				uriValue, ok := item["uri"]
				if !ok {
					continue
				}
				uri, ok := uriValue.(string)
				if !ok {
					e.fail("invalid glTF dependency URI: %s", path)
				}
				if strings.HasPrefix(uri, "data:") {
					continue
				}
				if uri == "" || strings.ContainsAny(uri, ":?#\\\\") {
					e.fail("unsupported glTF dependency: %q", uri)
				}
				key := e.add(uri, addOptions{xml: true, sourceBase: filepath.Dir(path)})
				if !strings.HasPrefix(key, "assets/") {
					e.fail("glTF dependency could not be embedded: %q", uri)
				}
				item["uri"] = "./" + strings.TrimPrefix(key, "assets/")
				changed = true
			}
		}
		return changed
	}
	encode := func(value map[string]any) []byte {
		var buffer bytes.Buffer
		encoder := json.NewEncoder(&buffer)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(value); err != nil {
			e.fail("invalid glTF model %s: %v", path, err)
		}
		return bytes.TrimRight(buffer.Bytes(), "\n")
	}
	suffixLower := strings.ToLower(filepath.Ext(path))
	if suffixLower == ".gltf" {
		var value map[string]any
		if err := json.Unmarshal(data, &value); err != nil {
			e.fail("invalid glTF model %s: %v", path, err)
		}
		if rewriteJSON(value) {
			return encode(value)
		}
		return data
	}
	if len(data) < 20 || string(data[:4]) != "glTF" {
		e.fail("invalid GLB: %s", path)
	}
	version := binary.LittleEndian.Uint32(data[4:8])
	declared := binary.LittleEndian.Uint32(data[8:12])
	if version != 2 || int(declared) != len(data) {
		e.fail("invalid GLB header: %s", path)
	}
	type chunk struct {
		kind uint32
		data []byte
	}
	var chunks []chunk
	at := 12
	sawJSON := false
	changed := false
	for at < len(data) {
		if len(data)-at < 8 {
			e.fail("invalid GLB chunk: %s", path)
		}
		size := binary.LittleEndian.Uint32(data[at : at+4])
		kind := binary.LittleEndian.Uint32(data[at+4 : at+8])
		at += 8
		if size%4 != 0 || int(size) > len(data)-at {
			e.fail("invalid GLB chunk length: %s", path)
		}
		body := data[at : at+int(size)]
		isJSON := kind == 0x4e4f534a
		if (!sawJSON && !isJSON) || (sawJSON && isJSON) {
			e.fail("invalid GLB JSON chunk order: %s", path)
		}
		if isJSON && !sawJSON {
			sawJSON = true
			var value map[string]any
			if err := json.Unmarshal(body, &value); err != nil {
				e.fail("invalid glTF model %s: %v", path, err)
			}
			if rewriteJSON(value) {
				changed = true
				body = encode(value)
				for len(body)%4 != 0 {
					body = append(body, ' ')
				}
			}
		}
		chunks = append(chunks, chunk{kind, append([]byte{}, body...)})
		at += int(size)
	}
	if !sawJSON {
		e.fail("GLB has no JSON chunk: %s", path)
	}
	if !changed {
		return data
	}
	total := 12
	for _, item := range chunks {
		total += 8 + len(item.data)
	}
	out := make([]byte, 0, total)
	out = append(out, []byte("glTF")...)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	for _, item := range chunks {
		out = binary.LittleEndian.AppendUint32(out, uint32(len(item.data)))
		out = binary.LittleEndian.AppendUint32(out, item.kind)
		out = append(out, item.data...)
	}
	return out
}

// mimeOf names the media type of a file by its extension.
func mimeOf(path string) string {
	types := map[string]string{
		".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
		".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml", ".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf", ".eot": "application/vnd.ms-fontobject",
		".pdf": "application/pdf", ".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm", ".ogv": "video/ogg", ".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg", ".opus": "audio/ogg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".flac": "audio/flac", ".vtt": "text/vtt", ".js": "text/javascript", ".mjs": "text/javascript", ".css": "text/css", ".obj": "model/obj", ".stl": "model/stl", ".gltf": "model/gltf+json", ".glb": "model/gltf-binary",
	}
	if mime, ok := types[strings.ToLower(filepath.Ext(path))]; ok {
		return mime
	}
	return "application/octet-stream"
}

var _ = strconv.Itoa
