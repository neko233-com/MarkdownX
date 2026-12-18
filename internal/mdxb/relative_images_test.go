package mdxb

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestMathDoesNotResolveLiteralResources(t *testing.T) {
	root := t.TempDir()
	writeBookFiles(t, root, map[string]string{"real.svg": "real image", "$take$.svg": "dollar image"})
	source := `# Story

$\text{![fake](missing.png)}$

$\text{![ref][shot]}$

$\text{<img src="missing.png">}$

$\text{[pdf](missing.pdf#page=2)}$

$\text{<!-- unfinished}$

$$
\text{![block][shot]}
$$

> $$
> \text{![quote][shot]}
> $$

![real](./real.svg) ![dollar](./$take$.svg)

[shot]: missing.png
`
	chapter := filepath.Join(root, "story.md")
	translation := filepath.Join(root, "story.en.md")
	os.WriteFile(chapter, []byte(source), 0o644)
	os.WriteFile(translation, []byte(strings.Replace(source, "# Story", "# English", 1)), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	literals := []string{`$\text{![fake](missing.png)}$`, `$\text{![ref][shot]}$`, `$\text{<img src="missing.png">}$`,
		`$\text{[pdf](missing.pdf#page=2)}$`, `$\text{<!-- unfinished}$`, `\text{![block][shot]}`, `\text{![quote][shot]}`}
	for _, english := range []bool{false, true} {
		body := chapterContent(t, book, 0, english)
		containsAll(t, body, literals...)
		mustEqual(t, strings.Count(body, "./assets/"), 2, "embedded image count")
	}
	var data []string
	for _, raw := range assetData(t, book) {
		data = append(data, string(raw))
	}
	if got := sortedStrings(data); strings.Join(got, ",") != "dollar image,real image" {
		t.Fatalf("assets = %v", got)
	}
	if raw, _ := os.ReadFile(chapter); string(raw) != source {
		t.Fatalf("the chapter changed: %q", raw)
	}
	xml := `<p><latex display="block">\text{![fake](missing.png)} &amp; \text{&lt;img src="missing.png"&gt;}</latex></p>`
	if got := embedForTest(xml, root, map[string]bookAsset{}, root, false); got != xml {
		t.Fatalf("latex content changed: %q", got)
	}
}

func TestPDFLinksKeepPageAndLocalPrecedence(t *testing.T) {
	root := t.TempDir()
	chapter := filepath.Join(root, "chapter")
	os.MkdirAll(chapter, 0o755)
	local := "%PDF-1.4 local"
	os.WriteFile(filepath.Join(root, "paper.pdf"), []byte("%PDF-1.4 root"), 0o644)
	os.WriteFile(filepath.Join(chapter, "paper.pdf"), []byte(local), 0o644)
	source := "# Story\n\n[read](./paper.pdf#page=2) [reference][paper]\n\n" +
		"[paper]: paper.pdf#page=3 \"Title\"\n\n" +
		"`[example](./paper.pdf#page=4)`\n\n" +
		"```markdown\n[example](./paper.pdf#page=5)\n```\n"
	file := filepath.Join(chapter, "story.md")
	os.WriteFile(file, []byte(source), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	content := chapterContent(t, book, 0, false)
	for _, pattern := range []string{`\./assets/[a-f0-9]+\.pdf#page=2`, `\./assets/[a-f0-9]+\.pdf#page=3`} {
		if !regexp.MustCompile(pattern).MatchString(content) {
			t.Errorf("content misses %s: %s", pattern, content)
		}
	}
	containsAll(t, content, "`[example](./paper.pdf#page=4)`", "[example](./paper.pdf#page=5)")
	found := false
	for _, raw := range assetData(t, book) {
		if string(raw) == local {
			found = true
		}
	}
	if !found {
		t.Error("the chapter-local PDF was not embedded")
	}
	if raw, _ := os.ReadFile(file); string(raw) != source {
		t.Fatalf("the chapter changed: %q", raw)
	}
	assets := map[string]bookAsset{}
	xml := embedForTest(`<p><a href="./paper.pdf#page=2">read</a></p>`, root, assets, chapter, false)
	if !regexp.MustCompile(`assets/[a-f0-9]+\.pdf#page=2`).MatchString(xml) {
		t.Errorf("xml = %q", xml)
	}
	found = false
	for _, asset := range assets {
		data, _ := base64Decode(asset.Data)
		if string(data) == local {
			found = true
		}
	}
	if !found {
		t.Error("the chapter-local PDF was not embedded for xml")
	}
	if isLocalPDF("paper.pdf#page=0") || isLocalPDF("https://example.com/paper.pdf#page=2") {
		t.Error("isLocalPDF accepted a bad link")
	}
	outside := filepath.Join(filepath.Dir(root), filepath.Base(root)+"-outside.pdf")
	os.WriteFile(outside, []byte(local), 0o644)
	defer os.Remove(outside)
	os.WriteFile(file, []byte("# Story\n\n[unsafe](../../"+filepath.Base(outside)+"#page=2)\n"), 0o644)
	packBookError(t, root, filepath.Join(root, "unsafe.mdxb"))
	if _, err := os.Stat(filepath.Join(root, "unsafe.mdxb")); err == nil {
		t.Fatal("the failed pack left an output")
	}
}

func TestSVGFragmentsPackWithoutEscapingRoot(t *testing.T) {
	root := t.TempDir()
	chapter := filepath.Join(root, "chapter")
	os.MkdirAll(chapter, 0o755)
	svg := `<svg xmlns="http://www.w3.org/2000/svg"><view id="right" viewBox="50 0 50 50"/></svg>`
	os.WriteFile(filepath.Join(chapter, "frame#take.svg"), []byte(svg), 0o644)
	source := "# Story\n\n![view](./frame%23take.svg?v=1#right)\n\n" +
		"| Shot | Frame |\n| --- | --- |\n| 1 | ![view](<frame%23take.svg#svgView(viewBox(50,0,50,50))>) |\n\n" +
		"<picture><source srcset='./frame%23take.svg#right 1x'><img src='./frame%23take.svg#right'></picture>\n"
	primary := filepath.Join(chapter, "story.md")
	os.WriteFile(primary, []byte(source), 0o644)
	book := packBook(t, root, filepath.Join(root, "book.mdxb"))
	content := chapterContent(t, book, 0, false)
	mustEqual(t, strings.Count(content, "#right"), 3, "#right count")
	containsAll(t, content, "#svgView(viewBox(50,0,50,50))")
	if strings.Contains(content, "%23right") {
		t.Errorf("the fragment stayed encoded: %s", content)
	}
	if !hasAsset(t, book, []byte(svg)) {
		t.Error("the svg was not embedded")
	}
	if raw, _ := os.ReadFile(primary); string(raw) != source {
		t.Fatalf("the chapter changed: %q", raw)
	}
	os.WriteFile(filepath.Join(root, "private.svg"), []byte(svg), 0o644)
	os.WriteFile(primary, []byte("# Story\n\n![private](../private.svg#right)\n"), 0o644)
	packBookError(t, chapter, filepath.Join(root, "unsafe.mdxb"))
	if _, err := os.Stat(filepath.Join(root, "unsafe.mdxb")); err == nil {
		t.Fatal("the failed pack left an output")
	}
}

func TestModuleIdentityMatchesBrowserURLSerialization(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required for URL normalization checks")
	}
	values := []string{"?v=中", "?v=%E4%B8%AD", "?q=a b#图", "?q=a%20b#%E5%9B%BE",
		"?q='quote'", "?q=%3f", "?q=%3F", "?x=a\tb", "?", "#", "?q=trailing ",
		"?q=!$%&()*+,-./:;=?@[]\\^_`{|}~", "?q=\"<>' #`~[]", "#?q=中", "?q=a\x01b"}
	for code := 0; code < 128; code++ {
		values = append(values, "?q=a"+string(rune(code))+"b")
	}
	for code := 0; code < 128; code++ {
		values = append(values, "#a"+string(rune(code))+"b")
	}
	for code := 0; code < 33; code++ {
		values = append(values, "?q=a"+string(rune(code)))
	}
	for code := 0; code < 33; code++ {
		values = append(values, "#a"+string(rune(code)))
	}
	values = append(values, "?q=é😀\u00a0", "#图😀\u200b")
	script := "const fs=require('fs'), values=JSON.parse(fs.readFileSync(0,'utf8')); const base='https://markdownx.invalid/module.js'; console.log(JSON.stringify(values.map(s=>{const raw=new URL(base+s).href.slice(base.length);return raw?'#'+[...new TextEncoder().encode(raw)].map(b=>'%'+b.toString(16).toUpperCase().padStart(2,'0')).join(''):''})));"
	input, _ := json.Marshal(values)
	cmd := exec.Command(node, "-e", script)
	cmd.Stdin = strings.NewReader(string(input))
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var want []string
	if err := json.Unmarshal(output, &want); err != nil {
		t.Fatal(err)
	}
	for i, value := range values {
		if got := moduleIdentity(value); got != want[i] {
			t.Errorf("moduleIdentity(%q) = %q, want %q", value, got, want[i])
		}
	}
}
