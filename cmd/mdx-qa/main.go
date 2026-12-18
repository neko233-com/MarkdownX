// Command mdx-qa runs MarkdownX's repository checks and cleanup.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/neko233/markdownx/internal/qa"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	root, err := qa.Root()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	switch os.Args[1] {
	case "clean":
		flags := flag.NewFlagSet("clean", flag.ExitOnError)
		dryRun := flags.Bool("dry-run", false, "list the targets without removing them")
		releases := flags.Bool("prune-releases", false, "prune verified local MyGo packages after installing the current version")
		_ = flags.Parse(os.Args[2:])
		qa.Cleaner{Root: root}.Clean(*dryRun, *releases)
	case "check":
		flags := flag.NewFlagSet("check", flag.ExitOnError)
		native := flags.Bool("native", false, "verify the native desktop on this machine")
		_ = flags.Parse(os.Args[2:])
		if err := qa.Check(root, *native); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: mdx-qa <check [--native] | clean [--dry-run] [--prune-releases]>")
	os.Exit(2)
}
