// Command mdxb is the agent CLI for MarkdownX books: check, pack, unpack,
// search and merge annotation sidecars.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/neko233/markdownx/internal/mdxb"
)

func main() {
	os.Exit(run())
}

func run() (code int) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if f, ok := recovered.(mdxb.Fatal); ok {
				fmt.Fprintln(os.Stderr, f.Message)
				code = 2
				return
			}
			panic(recovered)
		}
	}()
	if len(os.Args) < 2 {
		usage()
		return 2
	}
	command, args := os.Args[1], os.Args[2:]
	var err error
	switch command {
	case "check":
		code, err = mdxb.Check(args)
	case "pack":
		code, err = pack(args)
	case "unpack":
		code, err = unpack(args)
	case "search":
		code, err = search(args)
	case "merge-annotations":
		code, err = mergeAnnotations(args)
	default:
		usage()
		return 2
	}
	if err != nil {
		var f mdxb.Fatal
		if errors.As(err, &f) {
			fmt.Fprintln(os.Stderr, f.Message)
			return 2
		}
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return code
}

// flagValue splits --name=value, reporting whether the form was used.
func flagValue(arg string) (name, value string, inline bool) {
	if name, value, ok := strings.Cut(arg, "="); ok && strings.HasPrefix(name, "-") {
		return name, value, true
	}
	return arg, "", false
}

func pack(args []string) (int, error) {
	options := mdxb.PackOptions{}
	var output string
	var subtitle, subtitleEN *string
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, inline := flagValue(arg)
		take := func() (string, bool) {
			if inline {
				return value, true
			}
			if i+1 >= len(args) {
				return "", false
			}
			i++
			return args[i], true
		}
		switch name {
		case "-o", "--output":
			output, _ = take()
		case "--title":
			options.Title, _ = take()
		case "--title-en":
			options.TitleEN, _ = take()
		case "--subtitle":
			v, _ := take()
			subtitle = &v
		case "--subtitle-en":
			v, _ := take()
			subtitleEN = &v
		case "--author":
			v, _ := take()
			options.Authors = append(options.Authors, v)
		case "--id":
			options.ID, _ = take()
		case "--lang":
			options.Lang, _ = take()
		case "--accent":
			options.Accent, _ = take()
		case "--cover":
			options.Cover, _ = take()
		case "--glob":
			options.Glob, _ = take()
		case "--skip-readme":
			options.SkipReadme = true
		default:
			if strings.HasPrefix(arg, "-") {
				return 2, fmt.Errorf("unknown option: %s", arg)
			}
			positional = append(positional, arg)
		}
	}
	if len(positional) != 1 || output == "" {
		return 2, fmt.Errorf("usage: mdxb pack <folder> -o book.mdxb")
	}
	options.Subtitle, options.SubtitleEN = subtitle, subtitleEN
	options.Folder, options.Output = positional[0], output
	return 0, mdxb.Pack(options)
}

func unpack(args []string) (int, error) {
	var positional []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			return 2, fmt.Errorf("unknown option: %s", arg)
		}
		positional = append(positional, arg)
	}
	if len(positional) != 2 {
		return 2, fmt.Errorf("usage: mdxb unpack <book.mdxb> <folder>")
	}
	return 0, mdxb.Unpack(positional[0], positional[1])
}

func search(args []string) (int, error) {
	content := false
	var positional []string
	for _, arg := range args {
		name, _, _ := flagValue(arg)
		switch name {
		case "--content":
			content = true
		default:
			if strings.HasPrefix(arg, "-") {
				return 2, fmt.Errorf("unknown option: %s", arg)
			}
			positional = append(positional, arg)
		}
	}
	if len(positional) != 2 {
		return 2, fmt.Errorf("usage: mdxb search <folder> <query> [--content]")
	}
	return mdxb.Search(positional[0], positional[1], content)
}

func mergeAnnotations(args []string) (int, error) {
	if len(args) < 2 {
		return 2, fmt.Errorf("usage: mdxb merge-annotations <output> <inputs...>")
	}
	return 0, mdxb.MergeAnnotations(args[0], args[1:])
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: mdxb <check|pack|unpack|search|merge-annotations> ...")
}
