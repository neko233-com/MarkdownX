package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAutoSaveDefaultsOn(t *testing.T) {
	isolateConfig(t)
	if s := loadSettings(); !s.autoSave() {
		t.Fatal("a fresh profile should have auto-save on")
	}
	if a := New(""); !a.autoSaveOn {
		t.Fatal("the app did not pick up the default auto-save")
	}
}

func TestAutoSaveOffSurvivesReload(t *testing.T) {
	isolateConfig(t)
	s := loadSettings()
	off := false
	s.AutoSave = &off
	saveSettings(s)
	if loadSettings().autoSave() {
		t.Fatal("an explicit auto-save off was lost")
	}
	if a := New(""); a.autoSaveOn {
		t.Fatal("the app ignored the saved auto-save off")
	}
}

// TestPreferencesShortcutAndEveryTab drives Ctrl+, in a headless tester and
// checks that each tab of the dialog renders its controls.
func TestPreferencesShortcutAndEveryTab(t *testing.T) {
	isolateConfig(t)
	a := New("")
	tr := ui.NewTester(a.View, 1100, 760)
	tr.Frame()
	tr.Key(ui.Cmd, ui.KeyComma)
	tr.Frame()
	if !a.prefsOpen {
		t.Fatal("Ctrl+, did not open preferences")
	}
	for tab, want := range []string{"自动保存", "界面模式", "目录树默认文件类型", "纸张"} {
		a.prefsTab = tab
		tr.Frame()
		if !tr.HasText(want) {
			t.Fatalf("tab %d does not render %q: %v", tab, want, tr.Texts())
		}
	}
}
