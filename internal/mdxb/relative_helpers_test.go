package mdxb

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// writeBookFiles creates a tree from slash-separated names.
func writeBookFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// packBook packs folder and returns the parsed book.
func packBook(t *testing.T, folder, output string) map[string]any {
	t.Helper()
	if err := Pack(PackOptions{Folder: folder, Output: output}); err != nil {
		t.Fatal(err)
	}
	book, err := readJSON(output)
	if err != nil {
		t.Fatal(err)
	}
	return book
}

// packBookError expects Pack to fail.
func packBookError(t *testing.T, folder, output string) error {
	t.Helper()
	err := Pack(PackOptions{Folder: folder, Output: output})
	if err == nil {
		t.Fatal("pack succeeded, want an error")
	}
	return err
}

// assetData decodes every embedded asset.
func assetData(t *testing.T, book map[string]any) [][]byte {
	t.Helper()
	assets, _ := book["assets"].(map[string]any)
	var out [][]byte
	for _, raw := range assets {
		asset := raw.(map[string]any)
		data, err := base64.StdEncoding.DecodeString(asset["data"].(string))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, data)
	}
	return out
}

func hasAsset(t *testing.T, book map[string]any, want []byte) bool {
	t.Helper()
	for _, data := range assetData(t, book) {
		if string(data) == string(want) {
			return true
		}
	}
	return false
}

func chapterContent(t *testing.T, book map[string]any, index int, english bool) string {
	t.Helper()
	chapter := book["chapters"].([]any)[index].(map[string]any)
	key := "content"
	if english {
		key = "content_en"
	}
	text, _ := chapter[key].(string)
	return text
}

func mustEqual[T comparable](t *testing.T, got, want T, what string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
}

func sortedStrings(values []string) []string {
	out := append([]string{}, values...)
	sort.Strings(out)
	return out
}

// embedForTest calls the embedder directly.
func embedForTest(content, root string, assets map[string]bookAsset, base string, markdown bool) string {
	e := &embedder{root: root, assets: assets, base: base, loading: map[string]bool{}, moduleCache: map[moduleKey]string{}}
	return e.embedAssets(content, markdown)
}

func jsonObject(t *testing.T, text string) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func base64Decode(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(s) }

func containsAll(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %q", want, text)
		}
	}
}
