package book

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCommittedExamplesParse keeps every shipped sample book readable after
// the legacy generators are gone.
func TestCommittedExamplesParse(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "examples", "*.mdxb"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Skip("no example books in this checkout")
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := Parse(data)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(path), err)
			continue
		}
		if len(parsed.Chapters) == 0 {
			t.Errorf("%s: no chapters", filepath.Base(path))
		}
	}
}
