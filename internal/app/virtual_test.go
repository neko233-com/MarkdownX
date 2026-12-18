package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestLargeDocumentOnlyRendersTheVisibleWindow proves the viewport window
// follows the scroll and that the focused block is forced in.
func TestLargeDocumentOnlyRendersTheVisibleWindow(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	path := filepath.Join(root, "large.md")
	var source strings.Builder
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&source, "段落 %03d\n\n", i)
	}
	if err := os.WriteFile(path, []byte(source.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	a := New(path)
	tr := ui.NewTester(a.View, 1280, 800)
	for i := 0; i < 3; i++ {
		tr.Frame()
	}
	if len(a.blockMetrics) < 400 {
		t.Fatalf("measured %d blocks, want 400", len(a.blockMetrics))
	}
	hasValue := func(value string) bool {
		for _, info := range tr.AccessAll() {
			if info.Role == ui.RoleTextField && info.Value == value {
				return true
			}
		}
		return false
	}
	if !hasValue("段落 000") {
		t.Fatal("the first block did not render")
	}
	if hasValue("段落 399") {
		t.Fatal("a far block rendered while the view is at the top")
	}
	a.editScroll.Y = a.editScroll.MaxY
	tr.Frame()
	if !hasValue("段落 399") {
		t.Fatal("the last block did not render after scrolling to the end")
	}
	a.editScroll.Y = 0
	a.focus = a.core.Doc.Blocks[len(a.core.Doc.Blocks)-1].ID
	tr.Frame()
	if !hasValue("段落 399") {
		t.Fatal("the focused block was not forced into the window")
	}
}
