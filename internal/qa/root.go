package qa

import (
	"errors"
	"os"
	"path/filepath"
)

// Root finds the checkout: the nearest parent holding mygo.json.
func Root() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "mygo.json")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("mdx-qa: run inside the MarkdownX checkout")
		}
		dir = parent
	}
}
