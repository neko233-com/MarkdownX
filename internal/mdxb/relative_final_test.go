package mdxb

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanvasScriptsAndStylesUseChapterFiles(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, "part")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(root, "game.js"), []byte("wrong"), 0o644)
	os.WriteFile(filepath.Join(part, "game.js"), []byte("local game"), 0o644)
	os.WriteFile(filepath.Join(part, "game.css"), []byte("canvas { color: red; }"), 0o644)
	source := "<canvas id=\"game\"></canvas>\n<link href=\"./game.css\"\n rel=\"stylesheet\">\n<script src=\"game.js\"></script>\n"
	os.WriteFile(filepath.Join(part, "chapter.md"), []byte("# Game\n\n"+source), 0o644)
	out := filepath.Join(root, "result.mdxb")
	book := packBook(t, root, out)
	data := assetMIMEs(t, book)
	mustEqual(t, data["local game"], "text/javascript", "script mime")
	mustEqual(t, data["canvas { color: red; }"], "text/css", "style mime")
	if _, ok := data["wrong"]; ok {
		t.Error("the root script was used")
	}
	content := chapterContent(t, book, 0, false)
	containsAll(t, content, "<script src=\"./assets/", "<link href=\"./assets/")
	os.Remove(filepath.Join(part, "game.js"))
	writeKeep(t, out)
	packBookError(t, root, out)
	assertKeep(t, out)
}

func TestStylesheetDependenciesAreEmbeddedAndConfined(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "part", "styles"), 0o755)
	os.MkdirAll(filepath.Join(root, "part", "images"), 0o755)
	os.WriteFile(filepath.Join(root, "part", "images", "a b.svg"), []byte("<svg/>"), 0o644)
	os.WriteFile(filepath.Join(root, "part", "styles", "font.woff2"), []byte("font data"), 0o644)
	os.WriteFile(filepath.Join(root, "part", "styles", "theme.css"), []byte("@font-face { src: url(font.woff2) }"), 0o644)
	css := `/* url(fake.png) */ @import url("./theme.css"); canvas { background: url('../images/a\20 b.svg#icon'); content: 'url(no.png)' }`
	stylesheet := filepath.Join(root, "part", "styles", "game.css")
	os.WriteFile(stylesheet, []byte(css), 0o644)
	os.WriteFile(filepath.Join(root, "part", "chapter.md"), []byte("# Game\n\n<canvas></canvas>\n<link rel=\"stylesheet\" href=\"./styles/game.css\">\n"), 0o644)
	out := filepath.Join(root, "result.mdxb")
	book := packBook(t, root, out)
	var styles []string
	for data, mime := range assetMIMEs(t, book) {
		if mime == "text/css" {
			styles = append(styles, data)
		}
	}
	main := ""
	for _, style := range styles {
		if strings.Contains(style, "canvas") {
			main = style
		}
	}
	containsAll(t, main, "url(fake.png)", "content: 'url(no.png)'", "data:image/svg+xml;base64,PHN2Zy8+#icon")
	imported := strings.SplitN(strings.SplitN(main, "data:text/css;base64,", 2)[1], "\"", 2)[0]
	decoded, err := base64.StdEncoding.DecodeString(imported)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(decoded), "data:font/woff2;base64,") {
		t.Errorf("the imported stylesheet is %q", decoded)
	}
	if raw, _ := os.ReadFile(stylesheet); string(raw) != css {
		t.Fatalf("the stylesheet changed: %q", raw)
	}
	os.WriteFile(filepath.Join(root, "part", "styles", "theme.css"), []byte("@import './game.css';"), 0o644)
	writeKeep(t, out)
	packBookError(t, root, out)
	assertKeep(t, out)
}

func TestHTMLImagesUseChapterDirectory(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, "part")
	os.MkdirAll(filepath.Join(part, "shots"), 0o755)
	os.MkdirAll(filepath.Join(root, "shots"), 0o755)
	os.WriteFile(filepath.Join(part, "shots", "a&b.svg"), []byte("chapter-image"), 0o644)
	os.WriteFile(filepath.Join(root, "shots", "a&b.svg"), []byte("wrong-image"), 0o644)
	source := "# Story\n\n<img data-src=\"missing.png\"\n src=\"./shots/a&amp;b.svg\" alt=\"cover\" width=\"120\">\n\n" +
		"| Shot | Frame |\n| --- | --- |\n| 1 | Left <img src=shots/a&amp;b.svg alt=\"detail\"> right |\n\n" +
		"`<img src=\"missing1.png\">`\n\n<!--\n<img src=\"missing2.png\">\n![fake](missing3.png)\n-->\n\n" +
		"<a title=\"![fake](missing4.png)\">text</a>\n\n\\<img src=\"missing5.png\">\n\n" +
		"```html\n<img src=\"missing6.png\">\n```\n\n" +
		"text <script>let a=\"![fake](missing7.png)\"</script>\n\n" +
		"<script>\nlet a=\"![fake](missing8.png)\";\n</script>\n"
	chapter := filepath.Join(part, "story.md")
	os.WriteFile(chapter, []byte(source), 0o644)
	out := filepath.Join(root, "book.mdxb")
	book := packBook(t, root, out)
	content := chapterContent(t, book, 0, false)
	mustEqual(t, strings.Count(content, "./assets/"), 2, "embedded image count")
	containsAll(t, content, "data-src=\"missing.png\"", "<img src=\"missing2.png\">",
		"![fake](missing3.png)", "![fake](missing4.png)", "\\<img src=\"missing5.png\">",
		"![fake](missing7.png)", "![fake](missing8.png)")
	if data := assetData(t, book); len(data) != 1 || string(data[0]) != "chapter-image" {
		t.Fatalf("assets = %q", data)
	}
	if raw, _ := os.ReadFile(chapter); string(raw) != source {
		t.Fatalf("the chapter changed: %q", raw)
	}
	os.Remove(filepath.Join(part, "shots", "a&b.svg"))
	writeKeep(t, out)
	packBookError(t, root, out)
	assertKeep(t, out)
}

func TestInlineCSSUsesChapterDirectory(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, "part")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(root, "frame.svg"), []byte("wrong"), 0o644)
	os.WriteFile(filepath.Join(part, "frame.svg"), []byte("<svg/>"), 0o644)
	os.WriteFile(filepath.Join(part, "theme.css"), []byte("canvas { background-image: url(frame.svg) }"), 0o644)
	source := "# Game\n\n<canvas style=\"background:url('./frame.svg')\"></canvas>\n" +
		"<style>@import \"theme.css\"; canvas { border-image: url(frame.svg) }</style>\n" +
		"<!-- url(missing.png) --><script>let s=\"url(missing.png)\"</script>\n"
	chapter := filepath.Join(part, "chapter.md")
	os.WriteFile(chapter, []byte(source), 0o644)
	out := filepath.Join(root, "result.mdxb")
	book := packBook(t, root, out)
	content := chapterContent(t, book, 0, false)
	mustEqual(t, strings.Count(content, "data:image/svg+xml;base64,PHN2Zy8+"), 2, "svg data count")
	imported := strings.SplitN(strings.SplitN(content, "data:text/css;base64,", 2)[1], "\"", 2)[0]
	decoded, _ := base64.StdEncoding.DecodeString(imported)
	if !strings.Contains(string(decoded), "data:image/svg+xml;base64,PHN2Zy8+") {
		t.Errorf("the imported stylesheet is %q", decoded)
	}
	if !strings.Contains(content, "url(missing.png)") {
		t.Errorf("the literal url was rewritten: %s", content)
	}
	if raw, _ := os.ReadFile(chapter); string(raw) != source {
		t.Fatalf("the chapter changed: %q", raw)
	}
	os.Remove(filepath.Join(part, "frame.svg"))
	writeKeep(t, out)
	packBookError(t, root, out)
	assertKeep(t, out)
}

func TestNestedChaptersAndTranslationUseTheirDirectory(t *testing.T) {
	root := t.TempDir()
	chapter := filepath.Join(root, "part")
	os.MkdirAll(filepath.Join(chapter, "assets"), 0o755)
	os.MkdirAll(filepath.Join(root, "assets"), 0o755)
	os.WriteFile(filepath.Join(chapter, "assets", "图 1.svg"), []byte("local-image"), 0o644)
	os.WriteFile(filepath.Join(root, "assets", "图 1.svg"), []byte("root-image"), 0o644)
	os.WriteFile(filepath.Join(chapter, "english.png"), []byte("english-image"), 0o644)
	text := "# Storyboard\n\n| Shot | Frame |\n| --- | --- |\n" +
		"| 01 | ![Frame](./assets/%E5%9B%BE%201.svg \"title\") |\n" +
		"| 02 | ![Frame](assets/%E5%9B%BE%201.svg) |\n\n" +
		"`![literal](missing.png)`\n\n```md\n![example](missing.png)\n```\n"
	os.WriteFile(filepath.Join(chapter, "01.md"), []byte(text), 0o644)
	os.WriteFile(filepath.Join(chapter, "01.en.md"), []byte("# English\n\n![English](./english.png)\n"), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	if raw, _ := os.ReadFile(filepath.Join(chapter, "01.md")); string(raw) != text {
		t.Fatalf("the chapter changed: %q", raw)
	}
	content := chapterContent(t, book, 0, false)
	containsAll(t, content, "![literal](missing.png)", "![example](missing.png)", "\"title\"")
	local := assetKeyFor(t, book, []byte("local-image"))
	english := assetKeyFor(t, book, []byte("english-image"))
	mustEqual(t, strings.Count(content, "./"+local), 2, "local asset references")
	if !strings.Contains(chapterContent(t, book, 0, true), "./"+english) {
		t.Error("the translation asset is missing")
	}
}

func TestStylesheetReusesRootAssets(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "assets"), 0o755)
	os.WriteFile(filepath.Join(root, "assets", "a b.svg"), []byte("<svg/>"), 0o644)
	os.WriteFile(filepath.Join(root, "game.css"), []byte("canvas { background: url('./assets/a%20b.svg') }"), 0o644)
	os.WriteFile(filepath.Join(root, "game.md"), []byte("# Game\n\n<canvas></canvas>\n<link rel=\"stylesheet\" href=\"./game.css\">\n"), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	found := false
	for data, mime := range assetMIMEs(t, book) {
		if mime == "text/css" && strings.Contains(data, "data:image/svg+xml;base64,PHN2Zy8+") {
			found = true
		}
	}
	if !found {
		t.Error("the root asset was not reused")
	}
}

func TestMissingOrExternalImagesKeepOutput(t *testing.T) {
	root := t.TempDir()
	bookFolder := filepath.Join(root, "book")
	os.MkdirAll(bookFolder, 0o755)
	os.WriteFile(filepath.Join(root, "outside.png"), []byte("outside"), 0o644)
	out := filepath.Join(root, "result.mdxb")
	for _, reference := range []string{"./missing.png", "../outside.png"} {
		os.WriteFile(filepath.Join(bookFolder, "chapter.md"), []byte("# T\n\n![image]("+reference+")\n"), 0o644)
		writeKeep(t, out)
		packBookError(t, bookFolder, out)
		assertKeep(t, out)
	}
}

func TestXMLCodeAndRemoteImagesAreNotRewritten(t *testing.T) {
	root := t.TempDir()
	content := "<title>Test</title><interactive type=\"canvas\"><![CDATA[" +
		"<img src=\"missing.png\"><script>1+1</script>]]></interactive>" +
		"<!-- <img src=\"missing.png\"> -->" +
		"<img src=\"https://example.test/image.png?x=1&amp;y=2\"/>"
	os.WriteFile(filepath.Join(root, "chapter.xml"), []byte(content), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	mustEqual(t, chapterContent(t, book, 0, false), content, "xml content")
}

func TestDocxXMLHTMLWidgetAssets(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "clip.mp4"), []byte("local video"), 0o644)
	content := "<title>Test</title><interactive type=\"html\"><![CDATA[" +
		"<video src=\"./clip.mp4\"></video><script>let s=\"<img src='missing.png'>\"</script>]]></interactive>"
	os.WriteFile(filepath.Join(root, "chapter.xml"), []byte(content), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	chapter := chapterContent(t, book, 0, false)
	containsAll(t, chapter, "assets/", "missing.png")
	if data := assetData(t, book); len(data) != 1 || string(data[0]) != "local video" {
		t.Fatalf("assets = %q", data)
	}
}

func TestIndentedCodeDoesNotLoadAssets(t *testing.T) {
	root := t.TempDir()
	source := "# Demo\n\n    ![literal](missing.png)\n    ![reference][shot]\n\n" +
		"[^a]: note\n\n    ![real](./note.svg)\n\n        ![nested](nested-missing.png)\n\n- List\n\n" +
		"  ![list](note.svg)\n\n      ![code](list-missing.png)\n\n" +
		"> Quote\n>\n>     ![quoted](quoted-missing.png)\n\n" +
		"  ```md\n> ![fenced](fenced-missing.png)\n  ```\n\n" +
		"-     ![marker](marker-missing.png)\n      next line\n\n[shot]: note.svg\n"
	chapter := filepath.Join(root, "chapter.md")
	os.WriteFile(chapter, []byte(source), 0o644)
	os.WriteFile(filepath.Join(root, "note.svg"), []byte("<svg/>"), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	content := chapterContent(t, book, 0, false)
	if !strings.HasPrefix(content, "    ![literal](missing.png)\n    ![reference][shot]") {
		t.Fatalf("the leading code changed: %q", content[:60])
	}
	containsAll(t, content, "        ![nested](nested-missing.png)", "      ![code](list-missing.png)",
		">     ![quoted](quoted-missing.png)", "> ![fenced](fenced-missing.png)",
		"-     ![marker](marker-missing.png)")
	assets, _ := book["assets"].(map[string]any)
	mustEqual(t, len(assets), 1, "asset count")
	mustEqual(t, strings.Count(content, "./assets/"), 2, "embedded image count")
	if raw, _ := os.ReadFile(chapter); string(raw) != source {
		t.Fatalf("the chapter changed: %q", raw)
	}
}

func TestLaterHeadingIsNotRemovedAsTitle(t *testing.T) {
	root := t.TempDir()
	source := "```markdown\n# example heading\n```\n\nIntroduction\n\n# Later heading\n"
	os.WriteFile(filepath.Join(root, "chapter.md"), []byte(source), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	chapter := book["chapters"].([]any)[0].(map[string]any)
	title := chapter["title"].(map[string]any)
	mustEqual(t, title["en"], "chapter", "chapter title")
	if chapter["content"] != source {
		t.Fatalf("chapter content = %q", chapter["content"])
	}
}
