package app

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// globalSearchMode selects which sources a global search consults.
type globalSearchMode uint8

const (
	globalSearchAll globalSearchMode = iota
	globalSearchFiles
	globalSearchContent
	globalSearchCommands
)

var globalSearchModeLabels = [...]string{"全部", "文件", "正文", "命令"}

type globalHitKind uint8

const (
	globalHitCommand globalHitKind = iota
	globalHitFile
	globalHitContent
)

type globalHit struct {
	kind    globalHitKind
	label   string
	detail  string
	path    string
	line    int
	excerpt string
	cmd     *command
}

type globalSearchState struct {
	open, focus bool
	query       string
	mode        globalSearchMode
	selected    int
	// scopeDir narrows the search to one workspace folder. Empty means the
	// whole workspace.
	scopeDir string

	// Content matching runs off the UI thread on a debounce.
	key    workspaceSearchKey
	due    time.Time
	cancel context.CancelFunc
	ready  <-chan workspaceSearchResult
	result workspaceSearchResult

	hits []globalHit
}

func (s *globalSearchState) stop() {
	if s.cancel != nil {
		s.cancel()
	}
	s.cancel, s.ready = nil, nil
	s.due = time.Time{}
	s.key = workspaceSearchKey{}
	s.result = workspaceSearchResult{}
}

// globalScope returns the absolute directory the global search is limited to,
// and whether a limit is active.
func (a *App) globalScope() (string, bool) {
	scope := a.global.scopeDir
	if scope == "" {
		return "", false
	}
	if abs, err := filepath.Abs(scope); err == nil {
		scope = abs
	}
	return scope, true
}

// globalInScope reports whether a workspace-relative path belongs to the
// current search scope.
func (a *App) globalInScope(rel string) bool {
	scope, scoped := a.globalScope()
	if !scoped {
		return true
	}
	abs := filepath.Join(a.root, rel)
	inside, ok := workspaceRel(scope, abs)
	return ok && inside != ".." && !strings.HasPrefix(inside, ".."+string(filepath.Separator))
}

func (a *App) openGlobalSearchIn(scopeDir string) {
	if a.root != "" {
		a.refreshFiles()
	}
	a.global = globalSearchState{open: true, focus: true, scopeDir: scopeDir}
	a.services.Invalidate()
}

func (a *App) openGlobalSearch() {
	a.openGlobalSearchIn("")
}

func (a *App) closeGlobalSearch() {
	a.global.open = false
	a.global.stop()
	a.services.Invalidate()
}

// globalCommandHits searches labels, menu names and shortcut text.
func (a *App) globalCommandHits(words []string) []globalHit {
	var hits []globalHit
	for _, cmd := range commands {
		if cmd.menu == "" || cmd.label == "命令面板…" || !a.commandAvailable(cmd) {
			continue
		}
		search := strings.ToLower(cmd.menu + " " + cmd.label + " " + cmd.shortcutLabel())
		if match, _ := matchQuickText(search, words); match {
			hits = append(hits, globalHit{kind: globalHitCommand, label: cmd.label, detail: cmd.menu + " · " + cmd.shortcutLabel(), cmd: &cmd})
		}
	}
	return hits
}

// globalFileHits searches workspace-relative file paths.
func (a *App) globalFileHits(words []string) []globalHit {
	var hits []globalHit
	for _, rel := range a.files {
		if !a.globalInScope(rel) {
			continue
		}
		name := filepath.ToSlash(rel)
		if match, _ := matchQuickText(strings.ToLower(name), words); match {
			path := filepath.Join(a.root, rel)
			hits = append(hits, globalHit{kind: globalHitFile, label: filepath.Base(rel), detail: name, path: path})
		}
	}
	return hits
}

func (a *App) globalContentHits() []globalHit {
	var hits []globalHit
	for _, hit := range a.global.result.hits {
		if !a.globalInScope(hit.relative) {
			continue
		}
		hits = append(hits, globalHit{
			kind: globalHitContent, label: filepath.Base(hit.relative),
			detail: filepath.ToSlash(hit.relative), path: filepath.Join(a.root, hit.relative),
			line: hit.line, excerpt: hit.excerpt,
		})
	}
	return hits
}

// refreshGlobalSearch debounces content matching and assembles the ordered
// result list: commands, files, then content matches.
func (a *App) refreshGlobalSearch(c *ui.Context) {
	s := &a.global
	words := strings.Fields(strings.ToLower(s.query))
	searchContent := s.mode == globalSearchAll || s.mode == globalSearchContent

	if searchContent && strings.TrimSpace(s.query) != "" {
		key := workspaceSearchKey{root: a.root, revision: a.treeRevision, query: workspaceQuery{text: s.query}}
		if active := a.activeWorkspacePath(); active != "" && a.dirty {
			key.liveFile, _ = workspaceRel(a.root, active)
			key.model, key.source = a.core, a.source
			key.version = a.core.Generation
			if a.source != nil {
				key.version = a.source.edit.Buffer.Version()
			}
		}
		if key != s.key {
			s.stop()
			s.key = key
			s.due = c.Now().Add(160 * time.Millisecond)
		}
		select {
		case result := <-s.ready:
			if s.cancel != nil {
				s.cancel()
			}
			s.cancel, s.ready = nil, nil
			s.result = result
		default:
		}
		if !s.due.IsZero() {
			if wait := s.due.Sub(c.Now()); wait > 0 {
				c.After(wait)
			} else {
				s.due = time.Time{}
				ctx, cancel := context.WithCancel(context.Background())
				ready := make(chan workspaceSearchResult, 1)
				s.ready, s.cancel = ready, cancel
				files, services := a.files, c.Services()
				live := workspaceLiveText{relative: key.liveFile}
				if live.relative != "" {
					live.content = a.markdownSource()
				}
				go func() {
					result := scanWorkspace(ctx, key.root, files, key.query, live)
					if ctx.Err() == nil {
						ready <- result
						services.Invalidate()
					}
				}()
			}
		}
	} else {
		s.stop()
	}

	var hits []globalHit
	if s.mode == globalSearchAll || s.mode == globalSearchCommands {
		hits = append(hits, a.globalCommandHits(words)...)
	}
	if s.mode == globalSearchAll || s.mode == globalSearchFiles {
		hits = append(hits, a.globalFileHits(words)...)
	}
	if searchContent {
		hits = append(hits, a.globalContentHits()...)
	}
	s.hits = hits
	s.selected = max(0, min(s.selected, len(hits)-1))
}
