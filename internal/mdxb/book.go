package mdxb

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	bookFormat  = "markdownx.book"
	bookVersion = 2
)

// PackOptions is one `mdxb pack` invocation.
type PackOptions struct {
	Folder     string
	Output     string
	Title      string
	TitleEN    string
	Subtitle   *string
	SubtitleEN *string
	Authors    []string
	ID         string
	Lang       string
	Accent     string
	Cover      string
	Glob       string
	SkipReadme bool
}

// readJSON reads a UTF-8 (optionally BOM-prefixed) JSON object.
func readJSON(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var value map[string]any
	if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte("\ufeff")), &value); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return value, nil
}

// slug makes a stable chapter id from a name.
func slug(text string) string {
	text = strings.ToLower(strings.TrimSpace(text))
	var b strings.Builder
	for _, r := range text {
		if isLetterOrDigit(r) || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := dashRE.ReplaceAllString(b.String(), "-")
	out = strings.Trim(out, "-")
	if out == "" {
		return "book"
	}
	return out
}

// validateBook checks one book the way the reader will read it.
func validateBook(book map[string]any, source string) []string {
	var errors []string
	if book["format"] != bookFormat {
		errors = append(errors, fmt.Sprintf("%s: format is %v, expected %q", source, book["format"], bookFormat))
	}
	version, _ := asNumber(book["version"])
	if version != 1 && version != bookVersion {
		errors = append(errors, fmt.Sprintf("%s: unsupported version %v", source, book["version"]))
	}
	chapters, _ := book["chapters"].([]any)
	if len(chapters) == 0 {
		errors = append(errors, fmt.Sprintf("%s: needs a non-empty chapters array", source))
		chapters = nil
	}
	seen := map[string]bool{}
	paths := map[string]int{}
	for i, raw := range chapters {
		chapter, ok := raw.(map[string]any)
		if !ok {
			errors = append(errors, fmt.Sprintf("%s: chapter %d is not an object", source, i+1))
			continue
		}
		cid, _ := chapter["id"].(string)
		if strings.TrimSpace(cid) == "" {
			errors = append(errors, fmt.Sprintf("%s: chapter %d has no id", source, i+1))
		} else if seen[cid] {
			errors = append(errors, fmt.Sprintf("%s: duplicate chapter id %q", source, cid))
		} else {
			seen[cid] = true
		}
		for _, key := range []string{"source_path", "source_en_path"} {
			rawPath, exists := chapter[key]
			if !exists || rawPath == nil {
				continue
			}
			value, ok := rawPath.(string)
			unsafe := !ok || value == "" || len(value) > 8192 || strings.HasPrefix(value, "/") ||
				strings.ContainsAny(value, "\\\\:") || hasControl(value) ||
				containsPathPart(value)
			if unsafe {
				errors = append(errors, fmt.Sprintf("%s: unsafe chapter source path %q", source, rawPath))
			} else if previous, dup := paths[value]; dup && previous != i+1 {
				errors = append(errors, fmt.Sprintf("%s: duplicate chapter source path %q", source, value))
			} else {
				paths[value] = i + 1
			}
		}
		content, _ := chapter["content"].(string)
		if strings.TrimSpace(content) == "" {
			errors = append(errors, fmt.Sprintf("%s: chapter %v is empty", source, chapterName(cid, i+1)))
		}
		format, _ := chapter["format"].(string)
		if format == "docxxml" {
			if err := xmlWellFormed(content); err != nil {
				errors = append(errors, fmt.Sprintf("%s: chapter %v is not valid DocxXML: %v", source, chapterName(cid, i+1), err))
			}
		} else if format != "markdown" && format != "md" {
			errors = append(errors, fmt.Sprintf("%s: chapter %v has unknown format %q", source, chapterName(cid, i+1), chapter["format"]))
		}
		formatEN, hasEN := chapter["format_en"].(string)
		if !hasEN {
			formatEN = format
		} else if version != 2 {
			errors = append(errors, fmt.Sprintf("%s: chapter %v needs version 2 for format_en", source, chapterName(cid, i+1)))
		}
		if formatEN != "docxxml" && formatEN != "markdown" && formatEN != "md" {
			errors = append(errors, fmt.Sprintf("%s: chapter %v has unknown translation format %q", source, chapterName(cid, i+1), chapter["format_en"]))
		} else if formatEN == "docxxml" {
			if contentEN, ok := chapter["content_en"].(string); ok && contentEN != "" {
				if err := xmlWellFormed(contentEN); err != nil {
					errors = append(errors, fmt.Sprintf("%s: chapter %v has invalid translated DocxXML: %v", source, chapterName(cid, i+1), err))
				}
			}
		}
		if title, exists := chapter["title"]; exists && title != nil {
			if _, ok := title.(map[string]any); !ok {
				errors = append(errors, fmt.Sprintf("%s: chapter %v title must be an object", source, chapterName(cid, i+1)))
			}
		}
	}
	assets, _ := book["assets"].(map[string]any)
	if assets == nil {
		assets = map[string]any{}
	}
	assetKeyRE := regexpAssetKey()
	total := 0
	for key, raw := range assets {
		if !assetKeyRE.MatchString(key) || strings.Contains(key, "..") || strings.Contains(key, "\\\\") || strings.Contains(key, ":") {
			errors = append(errors, fmt.Sprintf("%s: unsafe asset key %q", source, key))
			continue
		}
		asset, ok := raw.(map[string]any)
		if !ok {
			errors = append(errors, fmt.Sprintf("%s: asset %q has no data", source, key))
			continue
		}
		data, ok := asset["data"].(string)
		if !ok {
			errors = append(errors, fmt.Sprintf("%s: asset %q has no data", source, key))
			continue
		}
		decoded, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			errors = append(errors, fmt.Sprintf("%s: asset %q is not valid base64", source, key))
			continue
		}
		if len(decoded) > maxAsset {
			errors = append(errors, fmt.Sprintf("%s: asset %q is over 16 MiB", source, key))
		}
		total += len(decoded)
	}
	if total > maxTotal {
		errors = append(errors, fmt.Sprintf("%s: assets total %d bytes, over 64 MiB", source, total))
	}
	cover, _ := book["cover"].(string)
	if cover != "" && !strings.HasPrefix(cover, "http://") && !strings.HasPrefix(cover, "https://") {
		if _, ok := assets[cover]; !ok {
			errors = append(errors, fmt.Sprintf("%s: cover %q is not an embedded asset", source, cover))
		}
	}
	return errors
}

func chapterName(id string, index int) any {
	if id != "" {
		return id
	}
	return index
}

func hasControl(value string) bool {
	for _, r := range value {
		if r < 32 || r >= 127 && r < 160 {
			return true
		}
	}
	return false
}

func containsPathPart(value string) bool {
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return true
		}
	}
	return false
}

// xmlWellFormed parses a DocxXML fragment wrapped in a root.
func xmlWellFormed(content string) error {
	decoder := xml.NewDecoder(strings.NewReader("<root>" + content + "</root>"))
	for {
		if _, err := decoder.Token(); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}

// collectAssets embeds every file under root/assets.
func collectAssets(root string, assets map[string]bookAsset) error {
	folder := filepath.Join(root, "assets")
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return nil
	}
	var files []string
	err := filepath.WalkDir(folder, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type().IsRegular() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, path := range files {
		resolved := resolvePath(path)
		if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("asset escapes the book folder: %s", path)
		}
		if _, ok := inside(resolvePath(root), resolved); !ok {
			return fmt.Errorf("asset escapes the book folder: %s", path)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if len(raw) > maxAsset {
			continue
		}
		relative, _ := filepath.Rel(folder, path)
		key := "assets/" + filepath.ToSlash(relative)
		assets[key] = bookAsset{MIME: mimeOf(path), Data: base64.StdEncoding.EncodeToString(raw)}
	}
	return nil
}

// chapterFromMarkdown reads one Markdown chapter and embeds its assets.
func chapterFromMarkdown(path, root string, assets map[string]bookAsset) (map[string]any, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	lines := splitLines(string(text))
	first := -1
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			first = i
			break
		}
	}
	if first >= 0 && strings.HasPrefix(lines[first], "# ") {
		if heading := strings.TrimSpace(lines[first][2:]); heading != "" {
			title = heading
		}
		lines = append(lines[:first], lines[first+1:]...)
		if first < len(lines) && strings.TrimSpace(lines[first]) == "" {
			lines = append(lines[:first], lines[first+1:]...)
		}
	}
	start := len(lines)
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			start = i
			break
		}
	}
	end := start
	for i := len(lines) - 1; i >= start; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			end = i + 1
			break
		}
	}
	body := strings.Join(lines[start:end], "\n") + "\n"
	embed := &embedder{root: root, assets: assets, base: filepath.Dir(path), loading: map[string]bool{}, moduleCache: map[moduleKey]string{}}
	content := embed.embedAssets(body, true)
	return map[string]any{
		"id":      slug(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))),
		"title":   map[string]any{"zh": title, "en": title},
		"format":  "markdown",
		"content": content,
	}, nil
}

// chapterFromXML reads one DocxXML chapter and embeds its assets.
func chapterFromXML(path, root string, assets map[string]bookAsset) (map[string]any, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	decoder := xml.NewDecoder(strings.NewReader("<root>" + string(text) + "</root>"))
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "title" {
			var value string
			if err := decoder.DecodeElement(&value, &start); err == nil {
				if trimmed := strings.TrimSpace(value); trimmed != "" {
					title = trimmed
				}
			}
			break
		}
	}
	embed := &embedder{root: root, assets: assets, base: filepath.Dir(path), loading: map[string]bool{}, moduleCache: map[moduleKey]string{}}
	content := embed.embedAssets(string(text), false)
	return map[string]any{
		"id":      slug(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))),
		"title":   map[string]any{"zh": title, "en": title},
		"format":  "docxxml",
		"content": content,
	}, nil
}

// chapterSources lists Markdown and DocxXML chapters, a same-stem XML winning
// when it is at least as new.
func chapterSources(root string) ([]string, error) {
	byStem := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(path), "/")
		for _, part := range parts {
			if part == ".git" || part == "node_modules" {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		lower := strings.ToLower(entry.Name())
		if strings.HasSuffix(lower, ".en.md") || strings.HasSuffix(lower, ".en.xml") || strings.HasSuffix(lower, ".en.docxxml") {
			return nil
		}
		suffix := strings.ToLower(filepath.Ext(path))
		if suffix != ".md" && suffix != ".xml" && suffix != ".docxxml" {
			return nil
		}
		stem := strings.TrimSuffix(path, filepath.Ext(path))
		current, exists := byStem[stem]
		if !exists {
			byStem[stem] = path
			return nil
		}
		if suffix == ".xml" || suffix == ".docxxml" {
			old, _ := os.Stat(current)
			newInfo, _ := os.Stat(path)
			if old == nil || newInfo == nil || !newInfo.ModTime().Before(old.ModTime()) {
				byStem[stem] = path
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	files := make([]string, 0, len(byStem))
	for _, path := range byStem {
		files = append(files, path)
	}
	sort.Strings(files)
	return files, nil
}

// Pack builds one .mdxb from a folder of chapters.
func Pack(options PackOptions) (err error) {
	defer catchFatal(&err)
	root, err := filepath.Abs(options.Folder)
	if err != nil {
		return err
	}
	root = resolvePath(root)
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return fatalf("not a folder: %s", root)
	}
	files, err := chapterSources(root)
	if err != nil {
		return err
	}
	if options.Glob != "" {
		matches, err := filepath.Glob(filepath.Join(root, options.Glob))
		if err != nil {
			return err
		}
		sort.Strings(matches)
		files = matches
	}
	if len(files) == 0 {
		return fatalf("no Markdown or DocxXML chapters under %s", root)
	}
	assets := map[string]bookAsset{}
	if err := collectAssets(root, assets); err != nil {
		return err
	}
	meta := map[string]any{}
	if info, err := os.Stat(filepath.Join(root, "book.json")); err == nil && info.Mode().IsRegular() {
		if meta, err = readJSON(filepath.Join(root, "book.json")); err != nil {
			return err
		}
	}
	metaChapters, _ := meta["chapters"].([]any)
	if mimes, ok := meta["asset_mimes"].(map[string]any); ok {
		for key, raw := range mimes {
			if mime, ok := raw.(string); ok {
				if asset, exists := assets[key]; exists {
					asset.MIME = mime
					assets[key] = asset
				}
			}
		}
	}
	var chapters []any
	for _, path := range files {
		if options.SkipReadme && strings.EqualFold(filepath.Base(path), "README.md") {
			continue
		}
		var chapter map[string]any
		suffix := strings.ToLower(filepath.Ext(path))
		if suffix == ".xml" || suffix == ".docxxml" {
			chapter, err = chapterFromXML(path, root, assets)
		} else {
			chapter, err = chapterFromMarkdown(path, root, assets)
		}
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path)
		relative = filepath.ToSlash(relative)
		var kept map[string]any
		for _, raw := range metaChapters {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if item["file"] == relative || item["source"] == relative {
				kept = item
				break
			}
		}
		if kept == nil && len(chapters) < len(metaChapters) {
			if item, ok := metaChapters[len(chapters)].(map[string]any); ok {
				kept = item
			}
		}
		sourcePath := relative
		if kept != nil {
			if value, ok := kept["id"].(string); ok && value != "" {
				chapter["id"] = value
			}
			if value, ok := kept["title"]; ok {
				chapter["title"] = value
			}
			if value, ok := kept["content_en"]; ok {
				chapter["content_en"] = value
			}
			if value, ok := kept["source_path"]; ok {
				sourcePath = value.(string)
			} else if value, ok := kept["file"]; ok {
				sourcePath = value.(string)
			}
		}
		chapter["source_path"] = sourcePath
		englishName := ""
		if kept != nil {
			englishName, _ = kept["content_en_file"].(string)
		}
		english := strings.TrimSuffix(path, filepath.Ext(path)) + ".en.md"
		if englishName != "" {
			english = resolvePath(filepath.Join(root, englishName))
		}
		if _, ok := inside(root, english); !ok {
			return fatalf("translation is outside the book folder: %s", englishName)
		}
		if info, err := os.Stat(english); err == nil && info.Mode().IsRegular() {
			formatEN := "markdown"
			if strings.ToLower(filepath.Ext(english)) == ".xml" || strings.ToLower(filepath.Ext(english)) == ".docxxml" {
				formatEN = "docxxml"
			}
			if kept != nil {
				if value, ok := kept["format_en"].(string); ok && value != "" {
					formatEN = value
				}
			}
			englishText, err := os.ReadFile(english)
			if err != nil {
				return err
			}
			embed := &embedder{root: root, assets: assets, base: filepath.Dir(english), loading: map[string]bool{}, moduleCache: map[moduleKey]string{}}
			chapter["content_en"] = embed.embedAssets(string(englishText), formatEN == "markdown" || formatEN == "md")
			relativeEN, _ := filepath.Rel(root, english)
			chapter["source_en_path"] = filepath.ToSlash(relativeEN)
			if kept != nil {
				if value, ok := kept["source_en_path"].(string); ok {
					chapter["source_en_path"] = value
				}
			}
			if formatEN != chapter["format"] {
				chapter["format_en"] = formatEN
			}
		}
		chapters = append(chapters, chapter)
	}
	if len(chapters) == 0 {
		return fatalf("no chapters after skipping README")
	}
	originalTitle, _ := meta["title"].(map[string]any)
	title := options.Title
	if title == "" {
		title, _ = originalTitle["zh"].(string)
	}
	if title == "" {
		title, _ = originalTitle["en"].(string)
	}
	if title == "" {
		title = filepath.Base(root)
	}
	originalSubtitle, _ := meta["subtitle"].(map[string]any)
	theme, _ := meta["theme"].(map[string]any)
	if theme == nil {
		theme = map[string]any{"accent": "#b05226", "background": "", "text": "", "font": "serif"}
	}
	if options.Accent != "" {
		theme["accent"] = options.Accent
	}
	version := 1
	for _, chapter := range chapters {
		if _, ok := chapter.(map[string]any)["format_en"]; ok {
			version = 2
		}
	}
	titleEN := options.TitleEN
	if titleEN == "" {
		titleEN, _ = originalTitle["en"].(string)
	}
	if titleEN == "" {
		titleEN = title
	}
	subtitleZH := ""
	if value, ok := originalSubtitle["zh"].(string); ok {
		subtitleZH = value
	}
	if options.Subtitle != nil {
		subtitleZH = *options.Subtitle
	}
	subtitleEN := ""
	if value, ok := originalSubtitle["en"].(string); ok {
		subtitleEN = value
	}
	if options.SubtitleEN != nil {
		subtitleEN = *options.SubtitleEN
	} else if options.Subtitle != nil {
		subtitleEN = *options.Subtitle
	}
	bookID := options.ID
	if bookID == "" {
		bookID, _ = meta["id"].(string)
	}
	if bookID == "" {
		bookID = slug(title)
	}
	authors := options.Authors
	if authors == nil {
		if raw, ok := meta["authors"].([]any); ok {
			for _, item := range raw {
				if author, ok := item.(string); ok {
					authors = append(authors, author)
				}
			}
		}
	}
	languages := meta["languages"]
	if languages == nil {
		languages = []string{"zh", "en"}
	}
	defaultLanguage := options.Lang
	if defaultLanguage == "" {
		defaultLanguage, _ = meta["default_language"].(string)
	}
	if defaultLanguage == "" {
		defaultLanguage = "zh"
	}
	cover := options.Cover
	if cover == "" {
		cover, _ = meta["cover"].(string)
	}
	reading := meta["reading"]
	if reading == nil {
		reading = map[string]any{"layout": "scroll", "max_width": 760, "show_toc": true}
	}
	if authors == nil {
		authors = []string{}
	}
	book := map[string]any{
		"format": bookFormat, "version": version, "id": bookID,
		"title":    map[string]string{"zh": title, "en": titleEN},
		"subtitle": map[string]string{"zh": subtitleZH, "en": subtitleEN},
		"authors":  authors, "languages": languages, "default_language": defaultLanguage,
		"cover": cover, "theme": theme, "reading": reading,
		"chapters": chapters, "assets": assets,
		"created": 0, "modified": 0, "generator": "cmd/mdxb (Go)",
	}
	if problems := validateBook(book, "new book"); len(problems) > 0 {
		for _, problem := range problems {
			fmt.Fprintln(os.Stderr, "error: "+problem)
		}
		return fmt.Errorf("the packed book is invalid")
	}
	out, err := filepath.Abs(options.Output)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	data, err := marshalIndent(book)
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return err
	}
	fmt.Printf("packed %s · %d chapter(s) · %d asset(s)\n", out, len(chapters), len(assets))
	return nil
}

// Unpack writes book.json, chapters and assets back into a folder.
func Unpack(bookPath, folder string) (err error) {
	defer catchFatal(&err)
	book, err := readJSON(bookPath)
	if err != nil {
		return err
	}
	problems := validateBook(book, bookPath)
	if len(problems) > 0 {
		for _, problem := range problems {
			fmt.Fprintln(os.Stderr, "error: "+problem)
		}
		return fmt.Errorf("the book is invalid")
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	meta := map[string]any{}
	for key, value := range book {
		if key != "chapters" && key != "assets" {
			meta[key] = value
		}
	}
	assetMimes := map[string]string{}
	if assets, ok := book["assets"].(map[string]any); ok {
		for key, raw := range assets {
			if asset, ok := raw.(map[string]any); ok {
				mime, _ := asset["mime"].(string)
				assetMimes[key] = mime
			}
		}
	}
	meta["asset_mimes"] = assetMimes
	chapters, _ := book["chapters"].([]any)
	var metaChapters []any
	for i, raw := range chapters {
		chapter, _ := raw.(map[string]any)
		format, _ := chapter["format"].(string)
		ext := "md"
		if format == "docxxml" {
			ext = "xml"
		}
		id, _ := chapter["id"].(string)
		if id == "" {
			id = strconvItoa(i + 1)
		}
		name := fmt.Sprintf("%02d-%s.%s", i+1, slug(id), ext)
		content, _ := chapter["content"].(string)
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644); err != nil {
			return err
		}
		item := map[string]any{}
		for key, value := range chapter {
			if key != "content" && key != "content_en" {
				item[key] = value
			}
		}
		item["file"] = name
		if contentEN, _ := chapter["content_en"].(string); contentEN != "" {
			formatEN, _ := chapter["format_en"].(string)
			if formatEN == "" {
				formatEN = format
			}
			enExt := "md"
			if formatEN == "docxxml" {
				enExt = "xml"
			}
			enName := fmt.Sprintf("%02d-%s.en.%s", i+1, slug(id), enExt)
			if err := os.WriteFile(filepath.Join(folder, enName), []byte(contentEN), 0o644); err != nil {
				return err
			}
			item["content_en_file"] = enName
			item["format_en"] = formatEN
		}
		metaChapters = append(metaChapters, item)
	}
	meta["chapters"] = metaChapters
	data, err := marshalIndent(meta)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(folder, "book.json"), data, 0o644); err != nil {
		return err
	}
	if assets, ok := book["assets"].(map[string]any); ok {
		for key, raw := range assets {
			asset, _ := raw.(map[string]any)
			encoded, _ := asset["data"].(string)
			decoded, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				return err
			}
			path := filepath.Join(folder, filepath.FromSlash(key))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(path, decoded, 0o644); err != nil {
				return err
			}
		}
	}
	fmt.Printf("unpacked %d chapter(s) into %s\n", len(chapters), folder)
	return nil
}

// Search scores chapter paths and optionally their content.
func Search(folder, query string, content bool) (int, error) {
	query = strings.ToLower(query)
	type hit struct {
		score   int
		rel     string
		snippet string
	}
	var hits []hit
	err := filepath.WalkDir(folder, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		suffix := strings.ToLower(filepath.Ext(path))
		if suffix != ".md" && suffix != ".xml" {
			return nil
		}
		relative, _ := filepath.Rel(folder, path)
		rel := filepath.ToSlash(relative)
		if strings.HasSuffix(rel, ".en.md") {
			return nil
		}
		score := 0
		if strings.Contains(strings.ToLower(rel), query) {
			score += 3
		}
		snippet := ""
		if content {
			text, _ := os.ReadFile(path)
			lower := strings.ToLower(string(text))
			if at := strings.Index(lower, query); at >= 0 {
				score++
				start := max(0, at-36)
				end := min(len(text), at+len(query)+48)
				snippet = strings.Join(strings.Fields(string(text[start:end])), " ")
			}
		}
		if score > 0 {
			hits = append(hits, hit{score, rel, snippet})
		}
		return nil
	})
	if err != nil {
		return 1, err
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		if hits[i].rel != hits[j].rel {
			return hits[i].rel > hits[j].rel
		}
		return hits[i].snippet > hits[j].snippet
	})
	for i, hit := range hits {
		if i >= 50 {
			break
		}
		if hit.snippet != "" {
			fmt.Printf("%d\t%s\t%s\n", hit.score, hit.rel, hit.snippet)
		} else {
			fmt.Printf("%d\t%s\n", hit.score, hit.rel)
		}
	}
	if len(hits) == 0 {
		return 1, nil
	}
	return 0, nil
}

// MergeAnnotations merges annotation sidecars, newest update wins.
func MergeAnnotations(output string, inputs []string) error {
	var merged map[string]any
	for _, path := range inputs {
		data, err := readJSON(path)
		if err != nil {
			return err
		}
		format, _ := data["format"].(string)
		if format != "markdownx.annotations" {
			return fatalf("%s: not an annotations file", path)
		}
		if merged == nil {
			merged = data
			continue
		}
		byID := map[string]map[string]any{}
		order := []string{}
		if annotations, ok := merged["annotations"].([]any); ok {
			for _, raw := range annotations {
				if item, ok := raw.(map[string]any); ok {
					id, _ := item["id"].(string)
					if _, exists := byID[id]; !exists {
						order = append(order, id)
					}
					byID[id] = item
				}
			}
		}
		if annotations, ok := data["annotations"].([]any); ok {
			for _, raw := range annotations {
				item, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				id, _ := item["id"].(string)
				old, exists := byID[id]
				if !exists {
					order = append(order, id)
				}
				if !exists || number(item["updated"]) > number(old["updated"]) {
					byID[id] = item
				}
			}
		}
		items := make([]any, 0, len(order))
		for _, id := range order {
			items = append(items, byID[id])
		}
		merged["annotations"] = items
	}
	if merged == nil {
		return fatalf("no inputs")
	}
	data, err := marshalIndent(merged)
	if err != nil {
		return err
	}
	if err := os.WriteFile(output, data, 0o644); err != nil {
		return err
	}
	count := 0
	if annotations, ok := merged["annotations"].([]any); ok {
		count = len(annotations)
	}
	fmt.Printf("merged %d annotation(s) into %s\n", count, output)
	return nil
}

// number reads a JSON number, 0 when absent.
func number(value any) float64 {
	if n, ok := value.(float64); ok {
		return n
	}
	return 0
}

func strconvItoa(n int) string { return fmt.Sprintf("%d", n) }

func fatalf(format string, args ...any) error { return fatal{fmt.Sprintf(format, args...)} }
