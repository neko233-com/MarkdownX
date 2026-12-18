package guides

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func readDocs(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	docs := map[string][]byte{}
	for _, name := range names {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		docs[filepath.Base(name)] = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	}
	return docs
}

func TestGeneratedGuidesMatchBundledDocuments(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var documents []map[string][]byte
	for _, pair := range [][2]string{{"en", "library"}, {"zh", "library-zh"}} {
		out := t.TempDir()
		if err := Build(root, out, pair[0]); err != nil {
			t.Fatal(err)
		}
		generated := readDocs(t, filepath.Join(out, "docs"))
		embedded := readDocs(t, filepath.Join(root, "shared-mock", pair[1], "docs"))
		if len(generated) != 3 || len(embedded) != 3 {
			t.Fatalf("%s: generated %d, embedded %d", pair[0], len(generated), len(embedded))
		}
		for name, want := range embedded {
			if !bytes.Equal(generated[name], want) {
				t.Errorf("%s: %s differs\n--- generated ---\n%s\n--- embedded ---\n%s", pair[0], name, generated[name], want)
			}
		}
		documents = append(documents, generated)
	}
	for name := range documents[0] {
		if _, ok := documents[1][name]; !ok {
			t.Errorf("%s is missing from the Chinese library", name)
		}
	}
	welcome := "4ea72c5a-82e0-54a4-88aa-3a9914755634.xml"
	if !bytes.Contains(documents[0][welcome], []byte("Welcome to MarkdownX")) {
		t.Error("the English welcome document is missing its title")
	}
	if !bytes.Contains(documents[1][welcome], []byte("欢迎使用 MarkdownX")) {
		t.Error("the Chinese welcome document is missing its title")
	}
	if bytes.Contains(documents[1][welcome], []byte("Welcome to MarkdownX")) {
		t.Error("the Chinese welcome document kept the English title")
	}
}
