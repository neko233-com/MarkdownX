package mdxb

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModuleIdentityMatchesBrowserSerialization(t *testing.T) {
	cases := map[string]string{
		"?v=1":   "#%3F%76%3D%31",
		"?v=中":   "#%3F%76%3D%25%45%34%25%42%38%25%41%44",
		"":       "",
		"?":      "#%3F",
		"#":      "#%23",
		"?q=a b": "#%3F%71%3D%61%25%32%30%62",
	}
	for input, want := range cases {
		if got := moduleIdentity(input); got != want {
			t.Errorf("moduleIdentity(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestModuleReferencesKinds(t *testing.T) {
	source := "import x from './a.js';\nconst img = new Image();\nimg.src = './b.png';\nfetch('./c.json');\n"
	references, err := moduleReferences(source)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"./a.js": "module", "./b.png": "dom", "./c.json": "fetch"}
	found := map[string]string{}
	for _, ref := range references {
		found[ref.Value] = ref.Kind
		if span := source[ref.Start:ref.End]; !strings.Contains(span, ref.Value) {
			t.Errorf("span %d:%d is %q, want it to hold %q", ref.Start, ref.End, span, ref.Value)
		}
	}
	for value, kind := range want {
		if found[value] != kind {
			t.Errorf("%s is %q, want %q (all: %v)", value, found[value], kind, found)
		}
	}
}

func TestPackEmbedsAssetsAndUnpacks(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "01-story.md"), []byte("# 标题\n\n![图](./media/pic.svg)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "media", "pic.svg"), []byte("<svg/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	bookPath := filepath.Join(t.TempDir(), "out.mdxb")
	if err := Pack(PackOptions{Folder: root, Output: bookPath, Title: "测试"}); err != nil {
		t.Fatal(err)
	}
	book, err := readJSON(bookPath)
	if err != nil {
		t.Fatal(err)
	}
	if problems := validateBook(book, bookPath); len(problems) != 0 {
		t.Fatalf("validate: %v", problems)
	}
	chapters := book["chapters"].([]any)
	content := chapters[0].(map[string]any)["content"].(string)
	if !strings.Contains(content, "./assets/") {
		t.Fatalf("the image was not rewritten: %q", content)
	}
	assets, _ := book["assets"].(map[string]any)
	if len(assets) != 1 {
		t.Fatalf("assets = %d, want 1", len(assets))
	}
	folder := t.TempDir()
	if err := Unpack(bookPath, folder); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(folder, "book.json")); err != nil {
		t.Fatalf("unpack did not write book.json: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(folder, "assets"))
	if len(entries) != 1 {
		t.Fatalf("unpacked assets = %d, want 1", len(entries))
	}
}
