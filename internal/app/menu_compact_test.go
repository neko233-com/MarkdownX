package app

import "testing"

func TestNativeFileMenuIsCompact(t *testing.T) {
	seen := map[string]bool{}
	count := 0
	for _, section := range nativeFileSections {
		for _, label := range section.labels {
			if _, ok := commandByLabel("文件", label); !ok {
				t.Errorf("native File menu lists unknown command %q", label)
			}
			if seen[label] {
				t.Errorf("native File menu repeats %q", label)
			}
			seen[label] = true
			count++
		}
	}
	for _, want := range []string{"打开文件夹…", "最近文件夹…", "最近文档…", "偏好设置…", "保存"} {
		if !seen[want] {
			t.Errorf("native File menu misses %q", want)
		}
	}
	if count > 9 {
		t.Fatalf("native File menu has %d entries; keep it short", count)
	}
	// The full set stays available in the command palette.
	palette := map[string]bool{}
	for _, cmd := range menuCommands("文件") {
		palette[cmd.label] = true
	}
	for _, want := range []string{"导出 HTML…", "导出 PDF…", "密码保存…", "存为模板…", "关闭窗口"} {
		if !palette[want] {
			t.Errorf("the command palette lost %q", want)
		}
	}
}
