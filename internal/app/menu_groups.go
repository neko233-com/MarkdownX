package app

// menuSection is one labelled group inside a native menu. Labels are the
// command labels registered in commands.go. Keeping the grouping in one place
// makes both the native menu and the searchable command sheet share an order.
type menuSection struct {
	title  string
	labels []string
}

// menuSections is the single source of truth for menu grouping. The order of
// sections and labels is the order shown in the native menu and in the
// searchable command sheet.
var menuSections = map[string][]menuSection{
	"文件": {
		{title: "新建与打开", labels: []string{"新建", "新建标签页", "新建窗口", "打开…", "快速打开…", "最近文档…", "打开文件夹…", "最近文件夹…", "重新打开已关闭的文件"}},
		{title: "保存", labels: []string{"保存", "制作文档副本", "另存为 Markdown…", "全部保存", "密码保存…"}},
		{title: "导出", labels: []string{"沿用上次的导出格式…", "导出 HTML…", "导出 PDF…", "打印预览…", "导出书籍 (.mdxb)…"}},
		{title: "模板与偏好", labels: []string{"存为模板…", "模板…", "偏好设置…"}},
		{title: "关闭", labels: []string{"关闭标签页", "关闭窗口"}},
	},
	"编辑": {
		{title: "历史", labels: []string{"撤销", "重做"}},
		{title: "剪贴板", labels: []string{"复制为 Markdown", "粘贴纯文本"}},
		{title: "选择", labels: []string{"选择词语", "删除词语", "选择段落或块", "选择行或句子", "选择行内格式范围", "删除段落或块", "删除行或句子", "删除行内格式范围"}},
		{title: "移动", labels: []string{"上移段落或表格行", "下移段落或表格行"}},
		{title: "跳转", labels: []string{"跳到文档开头", "跳到当前位置", "跳到文档末尾"}},
		{title: "查找", labels: []string{"查找…", "查找下一个", "查找上一个", "替换…"}},
		{title: "块", labels: []string{"复制当前块"}},
	},
	"段落": {
		{title: "标题", labels: []string{"标题 1", "标题 2", "标题 3", "标题 4", "标题 5", "标题 6", "正文", "增加标题级别", "降低标题级别"}},
		{title: "列表", labels: []string{"编号列表", "项目符号", "待办列表", "切换待办状态", "增加缩进", "减少缩进"}},
		{title: "插入", labels: []string{"表格…", "代码块", "公式块…", "引用", "分割线", "目录", "下方插入段落"}},
		{title: "表格", labels: []string{"选择表格行", "选择单元格", "左移表格列", "右移表格列", "在下方插入表格行", "删除表格行"}},
	},
	"格式": {
		{title: "字符", labels: []string{"加粗", "斜体", "下划线", "行内代码", "删除线", "清除行内格式"}},
		{title: "链接与图片", labels: []string{"链接…", "图片…"}},
	},
	"视图": {
		{title: "编辑布局", labels: []string{"仅编辑", "分栏", "仅预览"}},
		{title: "分栏", labels: []string{"向右分栏", "聚焦左侧分栏", "聚焦右侧分栏", "关闭分栏"}},
		{title: "侧栏", labels: []string{"切换侧栏", "大纲", "文件树"}},
		{title: "搜索与命令", labels: []string{"搜索工作区…", "全局搜索…", "命令面板…"}},
		{title: "专注与显示", labels: []string{"切换 Markdown 源码", "专注模式", "打字机模式", "沉浸模式", "全屏"}},
		{title: "缩放", labels: []string{"实际大小", "放大", "缩小"}},
		{title: "标签与窗口", labels: []string{"下一个标签页", "上一个标签页", "切换到下一个窗口"}},
	},
}

// nativeMenuLabels are the top-level menus in display order.
var nativeMenuLabels = []string{"文件", "编辑", "段落", "格式", "视图"}

// nativeFileSections is the short File menu in the menu bar: opening a file
// or folder, recent history, saving and settings, and Quit. Every other file
// command keeps its shortcut and stays in the command palette and search.
var nativeFileSections = []menuSection{
	{title: "打开", labels: []string{"新建", "打开…", "打开文件夹…", "最近文件夹…", "最近文档…"}},
	{title: "保存", labels: []string{"保存", "全部保存", "另存为 Markdown…"}},
	{title: "设置", labels: []string{"偏好设置…"}},
}

func commandByLabel(menu, label string) (command, bool) {
	for _, cmd := range commands {
		if cmd.menu == menu && cmd.label == label {
			return cmd, true
		}
	}
	return command{}, false
}

// sectionCommands returns the commands of a section in declaration order,
// skipping labels that are not registered.
func sectionCommands(menu string, section menuSection) []command {
	var list []command
	for _, label := range section.labels {
		if cmd, ok := commandByLabel(menu, label); ok {
			list = append(list, cmd)
		}
	}
	return list
}

// menuCommands returns every command of a menu in section order. Unlisted
// commands are appended at the end so adding a binding never hides it.
func menuCommands(menu string) []command {
	var list []command
	seen := make(map[string]bool)
	for _, section := range menuSections[menu] {
		for _, cmd := range sectionCommands(menu, section) {
			if !seen[cmd.label] {
				seen[cmd.label] = true
				list = append(list, cmd)
			}
		}
	}
	for _, cmd := range commands {
		if cmd.menu == menu && !seen[cmd.label] {
			seen[cmd.label] = true
			list = append(list, cmd)
		}
	}
	return list
}

// paletteEntry pairs a command with the section it belongs to.
type paletteEntry struct {
	cmd     command
	section string
}

// groupedCommands returns commands with their section title for the command
// sheet. A command that appears in two menus uses the first menu that lists it.
func groupedCommands() []paletteEntry {
	var list []paletteEntry
	seen := make(map[string]bool)
	for _, menu := range nativeMenuLabels {
		for _, section := range menuSections[menu] {
			for _, cmd := range sectionCommands(menu, section) {
				if seen[cmd.label] {
					continue
				}
				seen[cmd.label] = true
				list = append(list, paletteEntry{cmd: cmd, section: menu + " · " + section.title})
			}
		}
	}
	for _, cmd := range commands {
		if cmd.menu == "" || seen[cmd.label] {
			continue
		}
		seen[cmd.label] = true
		list = append(list, paletteEntry{cmd: cmd, section: cmd.menu})
	}
	return list
}
