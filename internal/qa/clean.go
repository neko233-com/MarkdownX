// Package qa is MarkdownX's repository verification and cleanup: the headless
// check batch, native desktop acceptance and local artifact pruning.
package qa

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// KeepReleases is how many verified local packages stay on disk.
const KeepReleases = 3

// Cleaner prunes generated residue inside one checkout.
type Cleaner struct {
	Root string
	// Installed overrides installedVersions in tests; nil reads Windows.
	Installed func() (map[Version]bool, bool)
}

// Version is a release number.
type Version [3]int

func (v Version) Less(o Version) bool {
	for i := range v {
		if v[i] != o[i] {
			return v[i] < o[i]
		}
	}
	return false
}

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }

var versionName = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)

func parseVersion(name string) (Version, bool) {
	match := versionName.FindStringSubmatch(name)
	if match == nil {
		return Version{}, false
	}
	var v Version
	for i := range v {
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return Version{}, false
		}
		v[i] = n
	}
	return v, true
}

// Targets lists generated test residue: caches, reports and stray dist logs.
func (c Cleaner) Targets() []string {
	root := c.Root
	var found []string
	if matches, _ := filepath.Glob(filepath.Join(root, ".dsh-*")); matches != nil {
		found = append(found, matches...)
	}
	for _, name := range []string{"test-results", "playwright-report"} {
		found = append(found, filepath.Join(root, name))
	}

	dist := filepath.Join(root, "dist")
	if info, err := os.Stat(dist); err == nil && info.IsDir() {
		for _, pattern := range []string{"*.log", "*.wixpdb", "*.wixobj"} {
			if matches, _ := filepath.Glob(filepath.Join(dist, pattern)); matches != nil {
				found = append(found, matches...)
			}
		}
	}
	return existingUnique(root, found)
}

func existingUnique(root string, paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		p = filepath.Clean(p)
		if seen[p] || p == filepath.Clean(root) {
			continue
		}
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// verifiedLocalRelease reports whether dir holds only the verified outputs of
// one MyGo build: the windows-amd64 folder, its marker, its checksums and the
// files those checksums name.
func verifiedLocalRelease(dir string) bool {
	platform := filepath.Join(dir, "windows-amd64")
	marker := filepath.Join(platform, ".mygo-files")
	checksums := filepath.Join(platform, "SHA256SUMS")
	installer := "markdownx-setup-" + filepath.Base(dir) + "-amd64.exe"
	required := map[string]bool{"MarkdownX.exe": true, installer: true}

	if resolved, err := filepath.EvalSymlinks(dir); err != nil || resolved != dir {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "windows-amd64" {
		return false
	}
	if !plainEntry(dir) || !plainEntry(platform) {
		return false
	}
	if info, err := os.Stat(platform); err != nil || !info.IsDir() {
		return false
	}
	if !plainEntry(marker) || !plainEntry(checksums) || !plainFile(marker) || !plainFile(checksums) {
		return false
	}
	if raw, err := os.ReadFile(marker); err != nil {
		return false
	} else {
		set := map[string]bool{}
		for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			if line != "" {
				set[line] = true
			}
		}
		if len(set) != 2 || !set["MarkdownX.exe"] || !set["licenses"] {
			return false
		}
	}
	files := map[string]string{}
	platformEntries, err := os.ReadDir(platform)
	if err != nil {
		return false
	}
	for _, entry := range platformEntries {
		path := filepath.Join(platform, entry.Name())
		if !plainEntry(path) {
			return false
		}
		if entry.Name() == "licenses" && entry.IsDir() {
			licenses, err := os.ReadDir(path)
			if err != nil {
				return false
			}
			for _, license := range licenses {
				lp := filepath.Join(path, license.Name())
				if !plainEntry(lp) || !plainFile(lp) || filepath.Ext(license.Name()) != ".txt" {
					return false
				}
				files["licenses/"+license.Name()] = lp
			}
		} else if required[entry.Name()] && plainFile(path) {
			files[entry.Name()] = path
		} else if entry.Name() != ".mygo-files" && entry.Name() != "SHA256SUMS" {
			return false
		}
	}
	for name := range required {
		if _, ok := files[name]; !ok {
			return false
		}
	}
	manifest := map[string]string{}
	raw, err := os.ReadFile(checksums)
	if err != nil {
		return false
	}
	line := regexp.MustCompile(`^([0-9a-fA-F]{64})  (.+)$`)
	for _, text := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		if text == "" {
			continue
		}
		match := line.FindStringSubmatch(text)
		if match == nil {
			return false
		}
		name := strings.ReplaceAll(match[2], "\\", "/")
		if _, dup := manifest[name]; dup {
			return false
		}
		manifest[name] = strings.ToLower(match[1])
	}
	if len(manifest) != len(files) {
		return false
	}
	for name, path := range files {
		digest, ok := manifest[name]
		if !ok || fileSHA256(path) != digest {
			return false
		}
	}
	return true
}

func fileSHA256(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func plainFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// ReleaseTargets lists verified local packages to prune: only when the current
// version is installed, and keeping the newest KeepReleases packages.
func (c Cleaner) ReleaseTargets(installed map[Version]bool) []string {
	if installed == nil {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(c.Root, "mygo.json"))
	if err != nil {
		return nil
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), &manifest) != nil {
		return nil
	}
	newest, ok := parseVersion(manifest.Version)
	if !ok || !installed[newest] {
		return nil
	}
	releaseDir := filepath.Join(c.Root, "dist", "release")
	if resolved, err := filepath.EvalSymlinks(releaseDir); err != nil || resolved != releaseDir || !plainEntry(releaseDir) {
		return nil
	}
	if !verifiedLocalRelease(filepath.Join(releaseDir, manifest.Version)) {
		return nil
	}
	entries, err := os.ReadDir(releaseDir)
	if err != nil {
		return nil
	}
	type aged struct {
		version Version
		path    string
	}
	var older []aged
	for _, entry := range entries {
		number, ok := parseVersion(entry.Name())
		path := filepath.Join(releaseDir, entry.Name())
		if !ok || !number.Less(newest) || !verifiedLocalRelease(path) {
			continue
		}
		older = append(older, aged{number, path})
	}
	sort.Slice(older, func(i, j int) bool { return older[j].version.Less(older[i].version) })
	var targets []string
	for _, item := range older[KeepReleases-1:] {
		if !installed[item.version] {
			targets = append(targets, item.path)
		}
	}
	return targets
}

// Clean removes the targets, or only reports them with dryRun. It returns the
// removed and kept counts instead of failing: a held file is retried next run.
func (c Cleaner) Clean(dryRun, releases bool) (removed, kept int) {
	var paths []string
	if releases {
		lookup := c.Installed
		if lookup == nil {
			lookup = installedVersions
		}
		installed, ok := lookup()
		if !ok {
			return 0, 0
		}
		paths = c.ReleaseTargets(installed)
	} else {
		paths = c.Targets()
	}
	for _, path := range paths {
		rel, _ := filepath.Rel(c.Root, path)
		rel = filepath.ToSlash(rel)
		if dryRun {
			kind := "file"
			if info, err := os.Stat(path); err == nil && info.IsDir() {
				kind = "dir"
			}
			fmt.Printf("%s %s\n", kind, rel)
			continue
		}
		if releases && !verifiedLocalRelease(path) {
			fmt.Printf("kept %s: package changed after verification\n", rel)
			kept++
			continue
		}
		if err := forceRemove(path); err != nil {
			fmt.Printf("kept %s: %v\n", rel, err)
			kept++
			continue
		}
		removed++
		fmt.Printf("removed %s\n", rel)
	}
	fmt.Printf("removed %d item(s)", removed)
	if kept > 0 {
		fmt.Printf(", kept %d", kept)
	}
	fmt.Println()
	return removed, kept
}
