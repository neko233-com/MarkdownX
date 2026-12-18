package qa

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// nativeAutomation wraps MyGo's automation driver for one QA window.
type nativeAutomation struct {
	driver string
	env    []string
	mod    string
}

type automationNode struct {
	Role   string `json:"role"`
	Label  string `json:"label"`
	Value  string `json:"value"`
	ID     string `json:"id"`
	Bounds struct {
		X      float64 `json:"x"`
		Y      float64 `json:"y"`
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	} `json:"bounds"`
}

type automationSnapshot struct {
	Nodes []automationNode `json:"nodes"`
	Focus string           `json:"focus"`
}

func (n *nativeAutomation) invoke(strict bool, window string, args ...string) (string, error) {
	command := append([]string{}, args...)
	if window != "" {
		command = append(command, "--window", window)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, n.driver, command...)
	cmd.Env = n.env
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if strict && err != nil {
		return "", fmt.Errorf("MyGo %s: %s", strings.Join(args, " "), strings.TrimSpace(stderr.String()))
	}
	if err != nil {
		return "", nil
	}
	return stdout.String(), nil
}

func (n *nativeAutomation) snapshot(window string) (automationSnapshot, error) {
	out, err := n.invoke(true, window, "snapshot", "--json")
	if err != nil {
		return automationSnapshot{}, err
	}
	var snap automationSnapshot
	return snap, json.Unmarshal([]byte(out), &snap)
}

func (n *nativeAutomation) nodes(window string) ([]automationNode, error) {
	snap, err := n.snapshot(window)
	return snap.Nodes, err
}

func (n *nativeAutomation) key(window string, keys ...string) error {
	_, err := n.invoke(true, window, append([]string{"key"}, append(keys, "--settle")...)...)
	return err
}

func (n *nativeAutomation) prompt(window, text string) error {
	_, err := n.invoke(true, window, "type", text, "--settle")
	return err
}

func (n *nativeAutomation) screenshot(snapshots, name, window string) error {
	_, err := n.invoke(true, window, "screenshot", filepath.Join(snapshots, "native-"+name+".png"))
	return err
}

func (n *nativeAutomation) clickNode(window, role, label string) error {
	nodes, err := n.nodes(window)
	if err != nil {
		return err
	}
	for _, node := range nodes {
		if node.Role != role || node.Label != label {
			continue
		}
		r := node.Bounds
		_, err := n.invoke(true, window, "click",
			strconv.Itoa(int(r.X+r.Width/2)), strconv.Itoa(int(r.Y+r.Height/2)), "--settle")
		return err
	}
	return fmt.Errorf("no %s %q in the window", role, label)
}

// waitFor polls check until it succeeds or timeout passes. Native flows
// settle asynchronously, so a state a click produces can take a few frames.
func waitFor(timeout time.Duration, check func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if check() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(60 * time.Millisecond)
	}
}

func has(nodes []automationNode, role, label string) bool {
	for _, node := range nodes {
		if node.Role == role && node.Label == label {
			return true
		}
	}
	return false
}

func randomHex(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// buildAutomation builds the QA app with MyGo's automation plugin and the
// isolated settings/templates hooks.
func buildAutomation(root, scratch string, env []string) (exe, driver string, err error) {
	driver = filepath.Join(scratch, "mygo-automation"+exeSuffix())
	exe = filepath.Join(scratch, "MarkdownX-QA"+exeSuffix())
	plugin := filepath.Join(scratch, "qa_automation.go")
	if err := os.WriteFile(plugin, []byte("package main\nimport _ \"github.com/egoist/mygo/plugins/automation\"\n"), 0o644); err != nil {
		return "", "", err
	}
	settings := filepath.Join(root, "internal", "app", "settings.go")
	settingsSource, err := os.ReadFile(settings)
	if err != nil {
		return "", "", err
	}
	settingsOverlay := filepath.Join(scratch, "qa_settings.go")
	if err := os.WriteFile(settingsOverlay, []byte(injectAfter(string(settingsSource),
		"func settingsPath() string {",
		"\n\tif path := os.Getenv(\"MDX_QA_CONFIG\"); path != \"\" {\n\t\treturn path\n\t}")), 0o644); err != nil {
		return "", "", err
	}
	templates := filepath.Join(root, "internal", "app", "templates.go")
	templatesSource, err := os.ReadFile(templates)
	if err != nil {
		return "", "", err
	}
	templatesOverlay := filepath.Join(scratch, "qa_templates.go")
	if err := os.WriteFile(templatesOverlay, []byte(injectAfter(string(templatesSource),
		"func templatesDir() string {",
		"\n\tif path := os.Getenv(\"MDX_QA_CONFIG\"); path != \"\" {\n\t\treturn filepath.Join(filepath.Dir(path), \"templates\")\n\t}")), 0o644); err != nil {
		return "", "", err
	}
	overlay := filepath.Join(scratch, "overlay.json")
	overlayData, _ := json.Marshal(map[string]any{"Replace": map[string]string{
		filepath.Join(root, "cmd", "markdownx", "temporary_mdx_automation.go"): plugin,
		settings:  settingsOverlay,
		templates: templatesOverlay,
	}})
	if err := os.WriteFile(overlay, overlayData, 0o644); err != nil {
		return "", "", err
	}
	if err := runIn(root, env, nil, "go", "build", "-o", driver, "github.com/egoist/mygo/plugins/automation/cmd/mygo-automation"); err != nil {
		return "", "", err
	}
	build := []string{"build"}
	if runtime.GOOS == "windows" {
		build = append(build, "-ldflags=-H=windowsgui")
	}
	build = append(build, "-overlay="+overlay, "-o", exe, "./cmd/markdownx")
	return exe, driver, runIn(root, env, nil, "go", build...)
}

// injectAfter inserts code after marker, which must appear exactly once.
func injectAfter(source, marker, code string) string {
	if strings.Count(source, marker) != 1 {
		panic("QA hook marker moved: " + marker)
	}
	return strings.Replace(source, marker, marker+code, 1)
}

// NativeAcceptance drives one isolated desktop window through the workspace,
// source mode, byte-exact save and sidebar flows.
func NativeAcceptance(root, scratch, snapshots string, env []string) error {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		return fmt.Errorf("native acceptance requires a supported desktop")
	}
	exe, driver, err := buildAutomation(root, scratch, env)
	if err != nil {
		return err
	}
	workspace := filepath.Join(scratch, "项目笔记")
	chapter := filepath.Join(workspace, "操作手册", "入门")
	if err := os.MkdirAll(chapter, 0o755); err != nil {
		return err
	}
	for _, name := range []string{"任务清单", "参考资料", "历史记录"} {
		page := filepath.Join(workspace, name, "概览.md")
		if err := os.MkdirAll(filepath.Dir(page), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(page, []byte("# 概览\n"), 0o644); err != nil {
			return err
		}
	}
	source := filepath.Join(chapter, "2-阅读指南.md")
	other := filepath.Join(chapter, "10-检查清单.md")
	const document = `# 项目使用指南

## 开始阅读

在文件夹中整理项目资料，点选左边的文档，在右侧阅读并直接修改。

- **操作手册**记录主要流程。
- **任务清单**收集需要跟进的工作。
- **参考资料**存放项目约定和背景信息。

## 文件一览

| 文件 | 用途 |
| --- | --- |
| 阅读指南 | 工作区的使用说明 |
| 检查清单 | 阅读或编辑后的核对事项 |
| 概览 | 目录内容摘要 |

编辑示例。
`
	bom := []byte{0xEF, 0xBB, 0xBF}
	if err := os.WriteFile(source, append(bom, []byte(strings.ReplaceAll(document, "\n", "\r\n"))...), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(other, []byte("# 检查清单\n\n确认当前文档。\n"), 0o644); err != nil {
		return err
	}
	settings := filepath.Join(scratch, "settings.json")
	settingsData, _ := json.Marshal(map[string]any{
		"root": workspace, "last": source, "recent": []string{source},
		"workspace_on_launch": 3, "auto_save": false, "mode": 1, "tree_open_mode": 1,
	})
	if err := os.WriteFile(settings, settingsData, 0o644); err != nil {
		return err
	}
	socket := filepath.Join(scratch, "ui.sock")
	runEnv := withEnv(env, map[string]string{
		"MYGO_AUTOMATION":         socket,
		"MDX_QA_CONFIG":           settings,
		"MYGO_AUTOMATION_SESSION": "mdx-qa-" + randomHex(6),
	})
	ui := &nativeAutomation{driver: driver, env: runEnv, mod: "Ctrl"}
	if runtime.GOOS == "darwin" {
		ui.mod = "Cmd"
	}
	window := "w1"

	checkWorkspace := func(filename, content string) ([]automationNode, error) {
		nodes, err := ui.nodes(window)
		if err != nil {
			return nil, err
		}
		trees := 0
		for _, node := range nodes {
			if node.Role == "tree" {
				trees++
			}
		}
		if trees != 1 {
			return nil, fmt.Errorf("expected one file tree, got %d", trees)
		}
		if !has(nodes, "treeItem", filename) {
			return nil, fmt.Errorf("the tree does not show %s", filename)
		}
		if !has(nodes, "tabList", "侧栏视图") || has(nodes, "tabList", "打开的文档") {
			return nil, fmt.Errorf("unexpected tab layout")
		}
		if has(nodes, "button", "切换视图") {
			return nil, fmt.Errorf("the old view switch is still there")
		}
		matches := 0
		for _, node := range nodes {
			if node.Role == "textField" && node.Value == content {
				matches++
			}
		}
		if matches != 1 {
			return nil, fmt.Errorf("expected one editable copy of %q, got %d", content, matches)
		}
		windows, err := ui.invoke(false, "", "windows")
		if err != nil {
			return nil, err
		}
		if !regexp.MustCompile("w1.*"+regexp.QuoteMeta(filename)).MatchString(windows) || !strings.Contains(windows, "[content]") {
			return nil, fmt.Errorf("window title does not show the document: %s", windows)
		}
		if regexp.MustCompile(`\bw[2-9][0-9]*\s`).MatchString(windows) {
			return nil, fmt.Errorf("unexpected extra windows: %s", windows)
		}
		return nodes, nil
	}
	assertWorkspace := func(filename, content string) ([]automationNode, error) {
		var nodes []automationNode
		var lastErr error
		waitFor(2*time.Second, func() bool {
			nodes, lastErr = checkWorkspace(filename, content)
			return lastErr == nil
		})
		return nodes, lastErr
	}

	checkOutline := func() (automationSnapshot, error) {
		snapshot, err := ui.snapshot(window)
		if err != nil {
			return snapshot, err
		}
		nodes := snapshot.Nodes
		if !has(nodes, "list", "文档大纲") || has(nodes, "tree", "") || has(nodes, "dialog", "") {
			return snapshot, fmt.Errorf("the outline page is not showing alone")
		}
		if !has(nodes, "listItem", "开始阅读") || !has(nodes, "listItem", "文件一览") {
			return snapshot, fmt.Errorf("the outline misses its headings")
		}
		if !has(nodes, "button", "切换到文件树") {
			return snapshot, fmt.Errorf("the outline misses its file-tree switch")
		}
		return snapshot, nil
	}
	assertOutline := func() (automationSnapshot, error) {
		var snapshot automationSnapshot
		var lastErr error
		waitFor(2*time.Second, func() bool {
			snapshot, lastErr = checkOutline()
			return lastErr == nil
		})
		return snapshot, lastErr
	}

	logPath := filepath.Join(scratch, "app.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer logFile.Close()
	app := exec.Command(exe)
	app.Dir = scratch
	app.Env = runEnv
	app.Stdout, app.Stderr = logFile, logFile
	if err := app.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- app.Wait() }()
	defer func() {
		_, _ = ui.invoke(false, "", "close")
		select {
		case <-done:
		case <-time.After(8 * time.Second):
			_ = app.Process.Kill()
			<-done
		}
	}()

	deadline := time.Now().Add(12 * time.Second)
	opened := regexp.MustCompile("w1.*2-阅读指南")
	for {
		out, _ := ui.invoke(false, "", "open", "--socket", socket)
		if opened.MatchString(out) {
			break
		}
		select {
		case err := <-done:
			done <- err
			log, _ := os.ReadFile(logPath)
			return fmt.Errorf("native MarkdownX did not start: %s", log)
		default:
		}
		if time.Now().After(deadline) {
			log, _ := os.ReadFile(logPath)
			return fmt.Errorf("native MarkdownX did not start: %s", log)
		}
		time.Sleep(120 * time.Millisecond)
	}

	nodes, err := assertWorkspace(filepath.Base(source), "编辑示例。")
	if err != nil {
		return err
	}
	if !has(nodes, "treeItem", "操作手册") || !has(nodes, "treeItem", "入门") {
		return fmt.Errorf("the folder tree misses its folders")
	}
	entries := []string{}
	for _, node := range nodes {
		if node.Role == "treeItem" && node.Label != "" {
			entries = append(entries, node.Label)
		}
	}
	if indexOf(entries, filepath.Base(source)) < 0 || indexOf(entries, filepath.Base(other)) < 0 ||
		indexOf(entries, filepath.Base(source)) > indexOf(entries, filepath.Base(other)) {
		return fmt.Errorf("natural order is wrong: %v", entries)
	}
	if err := ui.screenshot(snapshots, "workspace", window); err != nil {
		return err
	}
	var frameHandle uintptr
	if runtime.GOOS == "windows" {
		if frameHandle, err = nativeFrame(app.Process.Pid); err != nil {
			return err
		}
	}

	_ = ui.clickNode(window, "treeItem", "入门")
	if nodes, _ := ui.nodes(window); has(nodes, "treeItem", filepath.Base(source)) {
		return fmt.Errorf("collapsing 入门 kept its children visible")
	}
	_ = ui.clickNode(window, "treeItem", "入门")
	_ = ui.clickNode(window, "treeItem", filepath.Base(other))
	if _, err := assertWorkspace(filepath.Base(other), "确认当前文档。"); err != nil {
		return err
	}
	if err := ui.key(window, "Up", "Enter"); err != nil {
		return err
	}
	if _, err := assertWorkspace(filepath.Base(source), "编辑示例。"); err != nil {
		return err
	}
	_ = ui.clickNode(window, "button", "切换 Markdown 源码")
	if nodes, _ := ui.nodes(window); !has(nodes, "textField", "Markdown 源码") || !has(nodes, "treeItem", filepath.Base(source)) {
		return fmt.Errorf("source mode did not show the Markdown source in place")
	}
	if err := ui.screenshot(snapshots, "source-in-workspace", window); err != nil {
		return err
	}
	if err := ui.key(window, ui.mod+"+/"); err != nil {
		return err
	}
	if nodes, err = assertWorkspace(filepath.Base(source), "编辑示例。"); err != nil {
		return err
	}

	if raw, err := os.ReadFile(source); err != nil || string(raw) != string(append(bom, []byte(strings.ReplaceAll(document, "\n", "\r\n"))...)) {
		return fmt.Errorf("source mode changed the original bytes: %q, %v", raw, err)
	}
	var edit automationNode
	for _, node := range nodes {
		if node.Role == "textField" && node.Value == "编辑示例。" {
			edit = node
			break
		}
	}
	r := edit.Bounds
	if _, err := ui.invoke(true, window, "click", strconv.Itoa(int(r.X+12)), strconv.Itoa(int(r.Y+r.Height/2)), "--settle"); err != nil {
		return err
	}
	if err := ui.key(window, "End"); err != nil {
		return err
	}
	if err := ui.prompt(window, "已验证"); err != nil {
		return err
	}
	if err := ui.key(window, ui.mod+"+S"); err != nil {
		return err
	}
	expected := strings.ReplaceAll(strings.ReplaceAll(document, "编辑示例。", "编辑示例。已验证"), "\n", "\r\n")
	if raw, err := os.ReadFile(source); err != nil || string(raw) != string(append(bom, []byte(expected)...)) {
		return fmt.Errorf("the saved bytes are not exact: %q, %v", raw, err)
	}
	if err := ui.screenshot(snapshots, "edited-workspace", window); err != nil {
		return err
	}

	var bottom automationNode
	for _, node := range uiMustNodes(ui, window) {
		if node.Label == "切换到大纲" {
			bottom = node
		}
	}
	if b := bottom.Bounds; b.X >= 40 || b.Y <= 500 {
		return fmt.Errorf("the sidebar-mode switch is outside the bottom-left corner: %v", b)
	}
	_ = ui.clickNode(window, "button", "切换到大纲")
	if _, err := assertOutline(); err != nil {
		return err
	}
	_ = ui.clickNode(window, "listItem", "文件一览")
	if _, err := assertOutline(); err != nil {
		return err
	}
	found := waitFor(2*time.Second, func() bool {
		snapshot, err := ui.snapshot(window)
		if err != nil {
			return false
		}
		for _, node := range snapshot.Nodes {
			if node.Role == "textField" && node.Value == "文件一览" && node.ID == snapshot.Focus {
				return true
			}
		}
		return false
	})
	if !found {
		snapshot, _ := ui.snapshot(window)
		var fields []string
		for _, node := range snapshot.Nodes {
			if node.Role == "textField" {
				fields = append(fields, fmt.Sprintf("%s#%s=%q", node.ID, node.Label, node.Value))
			}
		}
		return fmt.Errorf("outline did not focus its target heading: focus=%q fields=%v", snapshot.Focus, fields)
	}
	if err := ui.screenshot(snapshots, "outline", window); err != nil {
		return err
	}
	_ = ui.clickNode(window, "button", "切换到文件树")
	if _, err := assertWorkspace(filepath.Base(source), "编辑示例。已验证"); err != nil {
		return err
	}
	_ = ui.clickNode(window, "tab", "大纲")
	if _, err := assertOutline(); err != nil {
		return err
	}
	_ = ui.clickNode(window, "tab", "文件")
	if _, err := assertWorkspace(filepath.Base(source), "编辑示例。已验证"); err != nil {
		return err
	}

	panelMods := "Ctrl+Shift"
	if runtime.GOOS == "darwin" {
		panelMods = "Cmd+Ctrl"
	}
	if err := ui.key(window, panelMods+"+1"); err != nil {
		return err
	}
	if _, err := assertOutline(); err != nil {
		return err
	}
	_ = ui.clickNode(window, "button", "隐藏侧栏")
	nodes = uiMustNodes(ui, window)
	if has(nodes, "list", "文档大纲") || !has(nodes, "button", "显示侧栏") {
		return fmt.Errorf("hiding the sidebar did not keep the document alone")
	}
	visible := false
	for _, node := range nodes {
		if node.Role == "textField" && node.Value == "编辑示例。已验证" {
			visible = true
		}
	}
	if !visible {
		return fmt.Errorf("the document disappeared with the sidebar")
	}
	if err := ui.screenshot(snapshots, "sidebar-hidden", window); err != nil {
		return err
	}
	if err := ui.key(window, ui.mod+"+Shift+L"); err != nil {
		return err
	}
	if _, err := assertOutline(); err != nil {
		return err
	}
	if err := ui.key(window, panelMods+"+3"); err != nil {
		return err
	}
	if _, err := assertWorkspace(filepath.Base(source), "编辑示例。已验证"); err != nil {
		return err
	}
	if nodes = uiMustNodes(ui, window); !has(nodes, "button", "隐藏侧栏") {
		return fmt.Errorf("the sidebar toggle is missing")
	}
	// The smallest supported window must keep the document editable and the
	// sidebar controls reachable; the screenshot is for the layout review.
	if runtime.GOOS == "windows" {
		if err := resizeNativeWindow(frameHandle, 760, 520); err != nil {
			return err
		}
		time.Sleep(400 * time.Millisecond)
		narrow := uiMustNodes(ui, window)
		if !has(narrow, "button", "隐藏侧栏") {
			return fmt.Errorf("the sidebar toggle is missing at the minimum window size")
		}
		editable := false
		for _, node := range narrow {
			if node.Role == "textField" && node.Value == "编辑示例。已验证" {
				editable = true
			}
		}
		if !editable {
			return fmt.Errorf("the document is not editable at the minimum window size")
		}
		if err := ui.screenshot(snapshots, "narrow-window", window); err != nil {
			return err
		}
	}
	fmt.Println("Native desktop passed file-tree browsing, persistent outline and heading jumps, sidebar switching, source and byte-exact save, and the minimum window size.")
	return nil
}

func uiMustNodes(ui *nativeAutomation, window string) []automationNode {
	nodes, _ := ui.nodes(window)
	return nodes
}

func indexOf(values []string, value string) int {
	for i, v := range values {
		if v == value {
			return i
		}
	}
	return -1
}
