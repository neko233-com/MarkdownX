package app

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

// globalSearchDialog is the Ctrl+K command sheet. It searches commands, file
// names and file contents in one place and reuses the native UI primitives so
// it stays consistent with the rest of the application.
func (a *App) globalSearchDialog(c *ui.Context) {
	s := &a.global
	if !s.open {
		return
	}
	var run func(*App)
	ui.Modal(c, &s.open, func() {
		t := c.Theme()
		ui.Column(c).Width(660).Padding(16).Gap(8).Background(t.Surface).Radius(10).Children(func() {
			input := ui.TextInput(c.Key("global-search-query"), &s.query).
				Label("全局搜索").Placeholder("搜索命令、文件或正文内容")
			if s.focus {
				input.Focus()
				s.focus = false
			}
			if input.Changed() {
				s.selected = 0
			}
			if scope, scoped := a.globalScope(); scoped {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					rel, _ := workspaceRel(a.root, scope)
					ui.Text(c, "范围："+filepath.ToSlash(firstNonEmpty(rel, scope))).FontSize(11).TextColor(t.TextMuted).Grow(1)
					if ui.Button(c.Key("global-search-clear-scope"), "整个工作区").FontSize(11).Clicked() {
						s.scopeDir = ""
					}
				})
			}
			ui.Row(c).Gap(4).Children(func() {
				for i, name := range globalSearchModeLabels {
					mode := globalSearchMode(i)
					button := ui.Button(c.Key(mode), name).FontSize(12).AccessSelected(mode == s.mode)
					if mode == s.mode {
						button.Background(t.Selection)
					}
					if button.Clicked() {
						s.mode, s.selected = mode, 0
					}
				}
			})
			a.refreshGlobalSearch(c)
			if status := a.globalSearchStatus(); status != "" {
				ui.Text(c, status).FontSize(11).TextColor(t.TextMuted)
			}
			input.OnTextKey(func(key ui.TextKey) bool {
				switch key.Key {
				case ui.KeyDown:
					s.selected = max(0, min(s.selected+1, len(s.hits)-1))
				case ui.KeyUp:
					s.selected = max(0, s.selected-1)
				case ui.KeyEnter:
					if len(s.hits) > 0 {
						hit := s.hits[s.selected]
						s.open = false
						run = func(a *App) { a.chooseGlobalHit(hit) }
					}
				case ui.KeyTab:
					step := 1
					if key.Mods&ui.Shift != 0 {
						step = -1
					}
					n := len(globalSearchModeLabels)
					s.mode = globalSearchMode((int(s.mode) + n + step) % n)
					s.selected = 0
				default:
					return false
				}
				return true
			})
			ui.Scroll(c.Key("global-search-results")).Height(320).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					if len(s.hits) == 0 {
						ui.Text(c, "没有匹配结果").TextColor(t.TextMuted)
					}
					for i, hit := range s.hits {
						row := ui.ButtonBase(c.Key(hit)).Height(34).Padding(0, 8).FillWidth().
							Justify(ui.Start).Label(hit.label).AccessSelected(i == s.selected)
						if i == s.selected {
							row.Background(t.Selection).ScrollIntoView()
						}
						words := strings.Fields(strings.ToLower(s.query))
						matchColor := t.Warning.Mix(t.Background, 0.7)
						row.Children(func() {
							kind := a.globalHitPrefix(hit)
							ui.Text(c, kind).FontSize(11).TextColor(t.TextMuted).Shrink(0)
							if len(words) > 0 && hit.kind != globalHitContent {
								ui.RichText(c, highlightSpans(hit.label, words, matchColor)...).
									FontSize(13).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
							} else {
								ui.Text(c, hit.label).FontSize(13).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
							}
							if hit.kind == globalHitCommand {
								ui.Text(c, hit.detail).FontSize(11).TextColor(t.TextMuted).Shrink(0)
							}
						})
						if hit.kind == globalHitContent {
							excerpt := itoa(hit.line) + "  " + hit.excerpt
							if strings.TrimSpace(s.query) != "" {
								ui.RichText(c, highlightSpans(excerpt, []string{s.query}, matchColor)...).
									FontSize(11).TextColor(t.TextMuted).SingleLine().TruncateMiddle()
							} else {
								ui.Text(c, excerpt).FontSize(11).TextColor(t.TextMuted).SingleLine().TruncateMiddle()
							}
						} else if hit.kind == globalHitFile {
							ui.Text(c, hit.detail).FontSize(11).TextColor(t.TextMuted).SingleLine().TruncateMiddle()
						}
						if row.Clicked() {
							s.open = false
							chosen := hit
							run = func(a *App) { a.chooseGlobalHit(chosen) }
						}
					}
				})
			})
		})
	})
	if run != nil {
		run(a)
		c.Invalidate()
	}
}

func (a *App) globalHitPrefix(hit globalHit) string {
	switch hit.kind {
	case globalHitCommand:
		return "命"
	case globalHitFile:
		return "文"
	case globalHitContent:
		return "段"
	}
	return "·"
}

func (a *App) globalSearchStatus() string {
	s := &a.global
	if s.result.err != nil {
		return s.result.err.Error()
	}
	if s.cancel != nil || !s.due.IsZero() {
		return "正在搜索…"
	}
	if strings.TrimSpace(s.query) == "" {
		return "输入关键词开始搜索，↑↓ 选择，Enter 打开，Tab 切换分类"
	}
	text := itoa(len(s.hits)) + " 个结果"
	if s.result.capped {
		text += "（正文仅显示前 500 条）"
	}
	return text
}

func (a *App) chooseGlobalHit(hit globalHit) {
	a.global.stop()
	switch hit.kind {
	case globalHitCommand:
		if hit.cmd != nil {
			hit.cmd.run(a)
			a.services.Invalidate()
		}
	case globalHitFile:
		a.openQuickResult(hit.path)
	case globalHitContent:
		a.openWorkspaceHit(workspaceHit{relative: globalRelative(a.root, hit.path), line: hit.line, excerpt: hit.excerpt})
	}
}

// globalRelative returns a workspace-relative slash path for an absolute path.
func globalRelative(root, path string) string {
	rel, ok := workspaceRel(root, path)
	if !ok {
		return path
	}
	return filepath.ToSlash(rel)
}
