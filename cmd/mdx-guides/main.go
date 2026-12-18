// Command mdx-guides writes the 开始指南 starter library.
package main

import (
	"fmt"
	"os"

	"github.com/neko233/markdownx/internal/guides"
	"github.com/neko233/markdownx/internal/qa"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: mdx-guides <out_library_dir> [en|zh]")
		os.Exit(2)
	}
	language := "en"
	if len(os.Args) > 2 {
		language = os.Args[2]
	}
	root, err := qa.Root()
	if err == nil {
		err = guides.Build(root, os.Args[1], language)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
