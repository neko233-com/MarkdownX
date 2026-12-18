package mdxb

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func refPairs(t *testing.T, source string) []string {
	t.Helper()
	references, err := moduleReferences(source)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ref := range references {
		out = append(out, ref.Value+":"+ref.Kind)
	}
	return out
}

func equalList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestModuleReferencesSkipShadowedAndUnrelatedMedia(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"unrelated", "const img=new Image(); img.src='frame.svg'; [1].map((img, i)=>img.src='unrelated.svg');", nil},
		{"shadowed fetch and Image", "const fetch=x=>x; fetch('missing.json'); window.fetch('data.json'); class Image {} const img=new Image(); img.src='missing.svg';", []string{"data.json:fetch"}},
		{"semicolon free", "import {value} from './helper.mjs'\nfetch('./data.json')", []string{"./helper.mjs:module", "./data.json:fetch"}},
		{"parameters", "function f({fetch}) { fetch('missing.json'); } window.fetch('data.json'); const run=({Image})=>{const img=new Image();img.src='missing.svg';};", []string{"data.json:fetch"}},
		{"imported Image", "import Image from './image.mjs'; const img=new Image(); img.src='missing.svg';", []string{"./image.mjs:module"}},
		{"setAttribute", "const img=document.createElement('IMG');img.setAttribute('SRC','frame.svg');", []string{"frame.svg:dom"}},
		{"chained constructor", "const img=new Image().other; img.src='missing.svg';", nil},
		{"newline initializer", "const img=new Image()\nimg.src='frame.svg'", []string{"frame.svg:dom"}},
	}
	for _, tc := range cases {
		if got := refPairs(t, tc.source); !equalList(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestModuleImportsSkipCommentsStringsRegexAndProperties(t *testing.T) {
	source := "// import './fake.js'\n" +
		"const text = \"import './fake.js'\"; const regex = /import\\\\s+['\\\\\"]fake/;\n" +
		"if (true) /import\\\\s+['\\\\\"]fake/.test(text);\n" +
		"obj.import('./ignored.js'); const object = {import: 1, from: './ignored.js'}; import './a.js';\n" +
		"import { n } from '../b.js'; export * from './c.js';\n" +
		"async function f() { return import('./d.js'); }\n" +
		"const t = `literal import './fake.js' ${import('./e.js')}`;\n"
	references, err := moduleReferences(source)
	if err != nil {
		t.Fatal(err)
	}
	var modules []string
	for _, ref := range references {
		if ref.Kind == "module" {
			modules = append(modules, ref.Value)
		}
	}
	want := []string{"./a.js", "../b.js", "./c.js", "./d.js", "./e.js"}
	if !equalList(modules, want) {
		t.Fatalf("modules = %v, want %v", modules, want)
	}
}

func TestModuleResourceURLs(t *testing.T) {
	source := "const text=\"new URL('missing.svg', import.meta.url)\";\n" +
		"const a=new URL('frame.svg',import.meta.url); const b=new URL('./other.svg', import.meta.url);\n" +
		"const ignored=new URL('./no.svg', document.baseURI);"
	if got, want := refPairs(t, source), []string{"frame.svg:resource", "./other.svg:resource"}; !equalList(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// packFixture packs a folder and returns the parsed book.
func packFixture(t *testing.T, root string) map[string]any {
	t.Helper()
	output := filepath.Join(t.TempDir(), "book.mdxb")
	if err := Pack(PackOptions{Folder: root, Output: output, Title: "Test"}); err != nil {
		t.Fatal(err)
	}
	book, err := readJSON(output)
	if err != nil {
		t.Fatal(err)
	}
	return book
}

func javascriptAssets(t *testing.T, book map[string]any) []string {
	t.Helper()
	assets, _ := book["assets"].(map[string]any)
	var out []string
	for _, raw := range assets {
		asset := raw.(map[string]any)
		mime, _ := asset["mime"].(string)
		if mime != "text/javascript" && mime != "application/javascript" {
			continue
		}
		data, _ := base64.StdEncoding.DecodeString(asset["data"].(string))
		out = append(out, string(data))
	}
	return out
}

func TestScriptDOMMediaEmbedsFromDocumentDirectory(t *testing.T) {
	root := t.TempDir()
	chapter := filepath.Join(root, "chapter")
	scripts := filepath.Join(chapter, "scripts")
	if err := os.MkdirAll(scripts, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(chapter, "frame.svg"), []byte("<svg/>"), 0o644)
	os.WriteFile(filepath.Join(scripts, "frame.svg"), []byte("wrong"), 0o644)
	os.WriteFile(filepath.Join(chapter, "sound.mp3"), []byte("sound"), 0o644)
	code := "const img=new Image(); img.src='./frame.svg'; " +
		"const other=document.createElement('img'); other.setAttribute('src','frame.svg'); " +
		"const sound=new Audio('sound.mp3'); const ignored={}; ignored.src='missing.svg'; " +
		"const text=\"img.src='missing.svg'\"; function shadow(img){img.src='unrelated.svg';} img.src='./'+name;"
	script := filepath.Join(scripts, "game.js")
	os.WriteFile(script, []byte(code), 0o644)
	document := filepath.Join(chapter, "game.md")
	source := "# Game\n\n<canvas></canvas>\n<script src='./scripts/game.js'></script>\n"
	os.WriteFile(document, []byte(source), 0o644)
	book := packFixture(t, root)
	bundled := javascriptAssets(t, book)[0]
	if got := strings.Count(bundled, "data:image/svg+xml;base64,PHN2Zy8+"); got != 2 {
		t.Errorf("embedded svg count = %d, want 2 (%s)", got, bundled)
	}
	for _, want := range []string{"data:audio/mpeg;base64,c291bmQ=", "ignored.src='missing.svg'", "img.src='./'+name", "img.src='unrelated.svg'"} {
		if !strings.Contains(bundled, want) {
			t.Errorf("bundled script misses %q", want)
		}
	}
	if data, _ := os.ReadFile(document); string(data) != source {
		t.Errorf("the chapter changed: %q", data)
	}
	if data, _ := os.ReadFile(script); string(data) != code {
		t.Errorf("the script changed: %q", data)
	}
}

func TestClassicScriptDynamicImportUsesScriptDirectory(t *testing.T) {
	root := t.TempDir()
	scripts := filepath.Join(root, "scripts")
	os.MkdirAll(scripts, 0o755)
	os.WriteFile(filepath.Join(scripts, "helper.mjs"), []byte("export const n=42;"), 0o644)
	os.WriteFile(filepath.Join(scripts, "game.js"), []byte("import('./helper.mjs').then(m=>console.log(m.n));"), 0o644)
	os.WriteFile(filepath.Join(root, "game.md"), []byte("# Game\n\n<canvas></canvas>\n<script src='./scripts/game.js'></script>\n"), 0o644)
	book := packFixture(t, root)
	found := false
	for _, content := range javascriptAssets(t, book) {
		if strings.Contains(content, "data:text/javascript;base64,") {
			found = true
		}
	}
	if !found {
		t.Fatal("the dynamic import was not bundled")
	}
}

func TestLocalFetchUsesDocumentDirectory(t *testing.T) {
	root := t.TempDir()
	chapter := filepath.Join(root, "chapter")
	scripts := filepath.Join(chapter, "scripts")
	os.MkdirAll(scripts, 0o755)
	os.WriteFile(filepath.Join(chapter, "data.json"), []byte(`{"place":"chapter"}`), 0o644)
	os.WriteFile(filepath.Join(scripts, "data.json"), []byte("wrong"), 0o644)
	os.WriteFile(filepath.Join(scripts, "game.js"), []byte("fetch('data.json').then(r=>r.json()); obj.fetch('missing.json'); fetch('https://example.invalid/x');"), 0o644)
	source := "# Game\n\n<canvas></canvas>\n<script src='./scripts/game.js'></script>\n" +
		"<script>window.fetch('./data.json');</script>\n" +
		"<script type='application/json'>{\"fetch\":\"missing.json\"}</script>\n"
	document := filepath.Join(chapter, "game.md")
	os.WriteFile(document, []byte(source), 0o644)
	book := packFixture(t, root)
	script := javascriptAssets(t, book)[0]
	encoded := base64.StdEncoding.EncodeToString([]byte(`{"place":"chapter"}`))
	for _, want := range []string{encoded, "obj.fetch('missing.json')", "fetch('https://example.invalid/x')"} {
		if !strings.Contains(script, want) {
			t.Errorf("the script misses %q: %s", want, script)
		}
	}
	content := book["chapters"].([]any)[0].(map[string]any)["content"].(string)
	if !strings.Contains(content, encoded) || !strings.Contains(content, `{"fetch":"missing.json"}`) {
		t.Errorf("the chapter content is wrong: %s", content)
	}
	if data, _ := os.ReadFile(document); string(data) != source {
		t.Errorf("the chapter changed: %q", data)
	}
}

func TestModuleResourcesResolveBesideTheImportingFile(t *testing.T) {
	root := t.TempDir()
	chapter := filepath.Join(root, "chapter")
	os.MkdirAll(chapter, 0o755)
	os.WriteFile(filepath.Join(root, "frame.svg"), []byte("wrong"), 0o644)
	os.WriteFile(filepath.Join(chapter, "frame.svg"), []byte("<svg/>"), 0o644)
	module := filepath.Join(chapter, "game.mjs")
	os.WriteFile(module, []byte("const a=new URL('frame.svg',import.meta.url); const b=new URL('./frame.svg?v=1#icon',import.meta.url);"), 0o644)
	source := "# Game\n\n<canvas></canvas>\n<script type='module' src='game.mjs'></script>\n"
	markdown := filepath.Join(chapter, "game.md")
	os.WriteFile(markdown, []byte(source), 0o644)
	book := packFixture(t, root)
	script := javascriptAssets(t, book)[0]
	if got := strings.Count(script, "data:image/svg+xml;base64,PHN2Zy8+"); got != 2 {
		t.Errorf("embedded svg count = %d, want 2: %s", got, script)
	}
	if !strings.Contains(script, "#icon") || strings.Contains(script, "?v=1") {
		t.Errorf("module identity is wrong: %s", script)
	}
	if data, _ := os.ReadFile(markdown); string(data) != source {
		t.Errorf("the chapter changed: %q", data)
	}
}

func TestPackModuleGraphAndRejectUnsafe(t *testing.T) {
	root := t.TempDir()
	chapter := filepath.Join(root, "chapter")
	os.MkdirAll(chapter, 0o755)
	helper := filepath.Join(chapter, "helper.mjs")
	os.WriteFile(helper, []byte("export const score = 42;"), 0o644)
	os.WriteFile(filepath.Join(chapter, "one.mjs"), []byte("globalThis.count=(globalThis.count||0)+1;"), 0o644)
	os.WriteFile(filepath.Join(chapter, "two.mjs"), []byte("globalThis.count=(globalThis.count||0)+1;"), 0o644)
	os.WriteFile(filepath.Join(chapter, "game.mjs"), []byte("import {score} from './helper.mjs?v=1'; import './one.mjs'; import './two.mjs'; document.body.dataset.score = score;"), 0o644)
	source := "# Game\n\n<canvas></canvas>\n<script type='module' src='game.mjs'></script>\n\n" +
		"<canvas></canvas>\n<script type='module'>import './helper.mjs';</script>\n\n" +
		"<canvas></canvas>\n<script>const example=\"import './missing.js'\";</script>\n"
	markdown := filepath.Join(chapter, "game.md")
	os.WriteFile(markdown, []byte(source), 0o644)
	book := packFixture(t, root)
	contents := javascriptAssets(t, book)
	bundled := ""
	for _, content := range contents {
		if strings.Contains(content, "dataset.score") {
			bundled = content
		}
	}
	if !strings.Contains(bundled, "data:text/javascript;base64,") || !strings.Contains(bundled, "#%3F%76%3D%31") {
		t.Errorf("the module graph was not bundled: %s", bundled)
	}
	var identical []string
	for _, content := range contents {
		if strings.Contains(content, "globalThis.count") {
			identical = append(identical, content)
		}
	}
	if len(identical) != 2 || identical[0] == identical[1] {
		t.Errorf("identical modules = %d, want 2 distinct", len(identical))
	}
	content := book["chapters"].([]any)[0].(map[string]any)["content"].(string)
	if !strings.Contains(content, "data:text/javascript;base64,") || !strings.Contains(content, "import './missing.js'") {
		t.Errorf("the chapter content is wrong: %s", content)
	}
	output := filepath.Join(t.TempDir(), "keep.mdxb")
	os.WriteFile(helper, []byte("import './game.mjs';"), 0o644)
	os.WriteFile(output, []byte("keep"), 0o644)
	if err := Pack(PackOptions{Folder: chapter, Output: output}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "circular") {
		t.Errorf("circular import error = %v", err)
	}
	if data, _ := os.ReadFile(output); string(data) != "keep" {
		t.Errorf("the failed pack replaced the output: %q", data)
	}
	os.WriteFile(helper, []byte("import '../private.mjs';"), 0o644)
	os.WriteFile(filepath.Join(root, "private.mjs"), []byte("export const secret=1;"), 0o644)
	if err := Pack(PackOptions{Folder: chapter, Output: output}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "outside") {
		t.Errorf("outside import error = %v", err)
	}
	if data, _ := os.ReadFile(output); string(data) != "keep" {
		t.Errorf("the failed pack replaced the output: %q", data)
	}
}
