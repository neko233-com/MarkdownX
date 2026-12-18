package app

import (
	"fmt"
	"math"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// preferences draws the Ctrl+, dialog: every preference the app persists,
// grouped into tabs and sections.
func (a *App) preferences(c *ui.Context) {
	if !a.prefsOpen {
		return
	}
	t := c.Theme()
	ui.Modal(c, &a.prefsOpen, func() {
		_, height := c.Size()
		ui.Column(c).Width(620).Height(min(560, height-80)).Padding(16).Gap(12).
			Background(t.Surface).Radius(10).Children(func() {
			ui.Text(c, "偏好设置").FontSize(18).Bold()
			ui.Tabs(c.Key("preferences-tabs"), &a.prefsTab, "编辑", "外观", "工作区", "PDF 导出")
			ui.Scroll(c.Key("preferences-scroll")).Grow(1).FillWidth().MinHeight(0).Children(func() {
				ui.Column(c).Gap(16).Children(func() {
					switch a.prefsTab {
					case 1:
						a.appearancePreferences(c)
					case 2:
						a.workspaceFilePreferences(c)
					case 3:
						a.pdfPreferences(c)
					default:
						a.editingPreferences(c)
					}
				})
			})
			if ui.Button(c.Key("preferences-close"), "完成").AlignSelf(ui.End).Clicked() {
				a.prefsOpen = false
			}
		})
	})
	if !a.prefsOpen {
		a.prefsPDFLoaded = false
	}
}

// preferenceSection is a titled group of controls inside the dialog.
func preferenceSection(c *ui.Context, title string, fn func()) {
	ui.Column(c).Gap(8).Children(func() {
		ui.Text(c, title).FontSize(13).Bold().TextColor(c.Theme().TextMuted)
		fn()
	})
}

func (a *App) editingPreferences(c *ui.Context) {
	preferenceSection(c, "编辑", func() {
		if ui.Checkbox(c.Key("auto-save"), &a.autoSaveOn, "自动保存").Changed() {
			a.remember()
		}
		ui.Text(c, "停止输入片刻后自动写回文件；关闭后只在保存或切换文档时写入。").
			FontSize(12).TextColor(c.Theme().TextMuted)
		if ui.Checkbox(c.Key("focus-mode"), &a.focusMode, "专注模式").Changed() {
			a.remember()
		}
		if ui.Checkbox(c.Key("typewriter"), &a.typeMode, "打字机模式").Changed() {
			a.reveal = a.focus
			a.remember()
		}
	})
	preferenceSection(c, "Markdown 渲染", func() {
		if ui.Checkbox(c.Key("diagrams"), &a.diagrams, "渲染 Markdown 图表").Changed() {
			if a.diagrams {
				a.diagramClosed = 0
			}
			a.remember()
		}
	})
}

func (a *App) appearancePreferences(c *ui.Context) {
	preferenceSection(c, "界面模式", func() {
		mode := int(a.mode)
		if ui.Segmented(c.Key("preferences-mode"), &mode, "仅编辑", "分栏", "仅预览").
			Label("界面模式").Changed() {
			a.setMode(Mode(mode))
		}
	})
	preferenceSection(c, "缩放", func() {
		zoom := float64(a.zoom)
		ui.Text(c, fmt.Sprintf("当前 %d%%", int(math.Round(zoom*100)))).
			FontSize(12).TextColor(c.Theme().TextMuted)
		if ui.StepSlider(c.Key("preferences-zoom"), &zoom, 0.75, 1.75, 0.125).
			Label("界面缩放").Changed() {
			a.zoom = float32(math.Round(zoom*8) / 8)
		}
	})
}

func (a *App) workspaceFilePreferences(c *ui.Context) {
	s := loadSettings()
	preferenceSection(c, "目录与文档", func() {
		ui.Field(c, "目录树默认文件类型", func() {
			if ui.Select(c.Key("workspace-document-extension"), &s.TreeDocumentExt, workspaceDocumentExtensions[:]).
				Label("目录树默认文件类型").FillWidth().Changed() {
				saveSettings(s)
			}
		})
		ui.Field(c, "打开文件时", func() {
			options := [...]string{"当前文档", "新标签页", "新窗口"}
			choice := options[s.TreeOpenMode]
			if ui.Select(c.Key("workspace-open-mode"), &choice, options[:]).
				Label("打开文件时").FillWidth().Changed() {
				s.TreeOpenMode = workspaceOpenMode(slices.Index(options[:], choice))
				saveSettings(s)
			}
		})
	})
	preferenceSection(c, "启动", func() {
		options := [...]string{"新建文档", "恢复上次的文件夹", "恢复上次的文档和文件夹"}
		choice := options[s.OnLaunch-workspaceLaunchNew]
		ui.Field(c, "启动时", func() {
			if ui.Select(c.Key("workspace-launch"), &choice, options[:]).
				Label("启动时").FillWidth().Changed() {
				s.OnLaunch = workspaceLaunch(slices.Index(options[:], choice)) + workspaceLaunchNew
				saveSettings(s)
			}
		})
		if s.OnLaunch != workspaceLaunchNew {
			return
		}
		ui.Field(c, "默认启动文件夹", func() {
			if s.DefaultWorkspace != "" {
				ui.Text(c, s.DefaultWorkspace).SingleLine().TruncateMiddle().Tooltip(s.DefaultWorkspace).
					FontSize(12).TextColor(c.Theme().TextMuted)
			}
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, "选择文件夹…").Clicked() {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
						Parent: a.win, Title: "选择默认启动文件夹", Directory: true,
						DefaultPath: firstNonEmpty(s.DefaultWorkspace, a.root),
					})
					if err == nil && len(paths) > 0 {
						if path, ok := workspaceFolderPath(paths[0]); ok {
							s.DefaultWorkspace = path
							saveSettings(s)
						}
					}
				}
				if s.DefaultWorkspace != "" && ui.Button(c, "清除").Label("清除默认启动文件夹").Clicked() {
					s.DefaultWorkspace = ""
					saveSettings(s)
				}
			})
		})
	})
}

func (a *App) pdfPreferences(c *ui.Context) {
	if !a.prefsPDFLoaded {
		if s := loadSettings(); s.PDF != nil {
			a.prefsPDF = *s.PDF
		} else {
			a.prefsPDF = defaultPDFPreferences()
		}
		a.prefsPDFLoaded = true
	}
	p := &a.prefsPDF
	changed := false
	preferenceSection(c, "纸张与页面", func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "纸张").Width(86)
			if ui.Select(c.Key("prefs-pdf-paper"), &p.Paper, []string{"A4", "A5", "Letter", "Legal"}).
				Label("纸张").Changed() {
				changed = true
			}
			if ui.Checkbox(c.Key("prefs-pdf-landscape"), &p.Landscape, "横向").Changed() {
				changed = true
			}
		})
		pdfPreferenceField(c, "页边距 (mm)", &p.Margin, &changed)
		pdfPreferenceField(c, "页眉", &p.Header, &changed)
		pdfPreferenceField(c, "页脚", &p.Footer, &changed)
		if ui.Checkbox(c.Key("prefs-pdf-break"), &p.BreakAtH1, "一级标题之间分页").Changed() {
			changed = true
		}
	})
	if changed {
		s := loadSettings()
		saved := *p
		s.PDF = &saved
		saveSettings(s)
	}
}

func pdfPreferenceField(c *ui.Context, label string, text *string, changed *bool) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Width(86)
		if ui.TextInput(c.Key("prefs-pdf-"+label), text).Label(label).Grow(1).Changed() {
			*changed = true
		}
	})
}
