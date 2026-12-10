package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMenuSectionsCoverEveryRegisteredCommand(t *testing.T) {
	for _, label := range nativeMenuLabels {
		listed := make(map[string]bool)
		for _, section := range menuSections[label] {
			for _, name := range section.labels {
				if _, ok := commandByLabel(label, name); !ok {
					t.Errorf("menu %q section %q lists unknown command %q", label, section.title, name)
				}
				if listed[name] {
					t.Errorf("menu %q lists %q more than once", label, name)
				}
				listed[name] = true
			}
		}
		for _, cmd := range commands {
			if cmd.menu == label && !listed[cmd.label] {
				t.Errorf("menu %q command %q is not in any section", label, cmd.label)
			}
		}
	}
}

func TestMenuCommandsPreserveSectionOrder(t *testing.T) {
	list := menuCommands("文件")
	if len(list) < 2 {
		t.Fatalf("file menu has %d commands", len(list))
	}
	first := sectionCommands("文件", menuSections["文件"][0])
	if list[0].label != first[0].label {
		t.Fatalf("first file command = %q, want %q", list[0].label, first[0].label)
	}
	positions := make(map[string]int)
	for i, cmd := range list {
		positions[cmd.label] = i
	}
	if positions["新建"] >= positions["保存"] || positions["保存"] >= positions["导出 HTML…"] {
		t.Fatalf("sections are out of order: %v", positions)
	}
}

func TestGlobalSearchFindsFilesAndCommands(t *testing.T) {
	dir := isolateConfig(t)
	root := filepath.Join(dir, "工作区")
	if err := os.MkdirAll(filepath.Join(root, "章节"), 0o700); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(root, "章节", "杭州旅行.md")
	if err := os.WriteFile(note, []byte("# 杭州\n\n西湖很美。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newTestApp("正文")
	a.root = root
	a.refreshFiles()
	a.openGlobalSearch()
	if !a.global.open || !a.global.focus {
		t.Fatal("openGlobalSearch did not open and focus the sheet")
	}
	a.global.query = "杭州"
	a.global.mode = globalSearchFiles
	tr := ui.NewTester(a.View, 960, 680)
	tr.Frame()
	var found bool
	for _, hit := range a.global.hits {
		if hit.kind == globalHitFile && strings.Contains(hit.path, "杭州旅行.md") {
			found = true
		}
	}
	if !found {
		t.Fatalf("file search missed 杭州旅行.md: %+v", a.global.hits)
	}
	a.global.query = "全局搜索"
	a.global.mode = globalSearchCommands
	tr.Frame()
	var commandFound bool
	for _, hit := range a.global.hits {
		if hit.kind == globalHitCommand && hit.label == "全局搜索…" {
			commandFound = true
		}
	}
	if !commandFound {
		t.Fatalf("command search missed 全局搜索: %+v", a.global.hits)
	}
}

func TestGlobalSearchShortcutOpensSheet(t *testing.T) {
	isolateConfig(t)
	a := newTestApp("内容")
	tr := ui.NewTester(a.View, 900, 680)
	tr.Frame()
	tr.Key(ui.Cmd, ui.KeyK)
	tr.Frame()
	if !a.global.open {
		t.Fatal("Ctrl/Cmd+K did not open global search")
	}
	if !tr.HasText("全局搜索") {
		t.Fatal("global search sheet is not visible")
	}
}
