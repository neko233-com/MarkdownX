package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// isolateConfigBench points the per-user config dir at a temp folder.
func isolateConfigBench(b *testing.B) {
	b.Helper()
	dir := b.TempDir()
	b.Setenv("AppData", dir)
	b.Setenv("XDG_CONFIG_HOME", dir)
	b.Setenv("HOME", dir)
}

// largeMarkdown builds a document with n block lines, mixing the block kinds a
// real book uses so layout cost is representative.
func largeMarkdown(n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		switch i % 6 {
		case 0:
			fmt.Fprintf(&sb, "## 小节 %d\n\n", i)
		case 1:
			fmt.Fprintf(&sb, "这是第 %d 段普通文字，包含 **粗体**、*斜体*、`代码` 和一个[链接](https://example.com)。\n\n", i)
		case 2:
			sb.WriteString("- 第一项\n- 第二项\n- 第三项\n\n")
		case 3:
			sb.WriteString("| 列 A | 列 B |\n| --- | --- |\n| 1 | 2 |\n\n")
		case 4:
			sb.WriteString("```go\nfunc main() { println(\"hi\") }\n```\n\n")
		default:
			sb.WriteString("> 引用一段话。\n\n")
		}
	}
	return sb.String()
}

// BenchmarkWorkspaceScan measures the synchronous directory walk the tree
// does on every refresh.
func BenchmarkWorkspaceScan(b *testing.B) {
	root := b.TempDir()
	for dir := 0; dir < 200; dir++ {
		sub := filepath.Join(root, fmt.Sprintf("章节-%03d", dir))
		if err := os.MkdirAll(sub, 0o700); err != nil {
			b.Fatal(err)
		}
		for file := 0; file < 100; file++ {
			name := filepath.Join(sub, fmt.Sprintf("文档-%03d.md", file))
			if err := os.WriteFile(name, []byte("# 标题\n\n正文\n"), 0o600); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		readWorkspace(root, workspaceFilter{})
	}
}

// BenchmarkDocumentFrame measures one full view build for a large document.
func BenchmarkDocumentFrame(b *testing.B) {
	for _, n := range []int{200, 1000, 3000} {
		b.Run(fmt.Sprintf("blocks-%d", n), func(b *testing.B) {
			isolateConfigBench(b)
			root := b.TempDir()
			path := filepath.Join(root, "large.md")
			if err := os.WriteFile(path, []byte(largeMarkdown(n)), 0o600); err != nil {
				b.Fatal(err)
			}
			a := New(path)
			tr := ui.NewTester(a.View, 1280, 800)
			tr.Frame()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				tr.Frame()
			}
		})
	}
}
