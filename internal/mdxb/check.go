package mdxb

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Check validates one book or every .mdxb under a folder, returning the exit code.
func Check(paths []string) (int, error) {
	files := paths
	if len(paths) == 1 {
		if info, err := os.Stat(paths[0]); err == nil && info.IsDir() {
			files = nil
			err := filepath.WalkDir(paths[0], func(path string, entry os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return nil
				}
				if !entry.IsDir() && strings.EqualFold(filepath.Ext(path), ".mdxb") {
					files = append(files, path)
				}
				return nil
			})
			if err != nil {
				return 2, err
			}
			sort.Strings(files)
		}
	}
	if len(files) == 0 {
		return 2, fatalf("no .mdxb files found")
	}
	failed := 0
	for _, path := range files {
		book, err := readJSON(path)
		if err != nil {
			return 2, fatalf("%v", err)
		}
		problems := validateBook(book, path)
		if len(problems) > 0 {
			failed++
			for _, problem := range problems {
				fmt.Fprintln(os.Stderr, "error: "+problem)
			}
			continue
		}
		chapters, _ := book["chapters"].([]any)
		assets, _ := book["assets"].(map[string]any)
		fmt.Printf("ok %s · %d chapter(s) · %d asset(s)\n", path, len(chapters), len(assets))
	}
	if failed > 0 {
		return 1, nil
	}
	return 0, nil
}
