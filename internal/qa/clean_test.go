package qa

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func releaseFixture(t *testing.T) (root, release string) {
	t.Helper()
	root = t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	manifest, _ := json.Marshal(map[string]string{"version": "0.1.7"})
	if err := os.WriteFile(filepath.Join(root, "mygo.json"), manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	release = filepath.Join(root, "dist", "release")
	for number := 1; number <= 7; number++ {
		version := "0.1." + itoa(number)
		platform := filepath.Join(release, version, "windows-amd64")
		if err := os.MkdirAll(platform, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(platform, ".mygo-files"), []byte("MarkdownX.exe\nlicenses\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		contents := ""
		for _, asset := range []string{"MarkdownX.exe", "markdownx-setup-" + version + "-amd64.exe"} {
			data := []byte("fixture " + version + " " + asset)
			if err := os.WriteFile(filepath.Join(platform, asset), data, 0o644); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(data)
			contents += hex.EncodeToString(sum[:]) + "  " + asset + "\n"
		}
		if err := os.WriteFile(filepath.Join(platform, "SHA256SUMS"), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, release
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func names(paths []string) []string {
	out := make([]string, len(paths))
	for i, path := range paths {
		out[i] = filepath.Base(path)
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func installedOnly(versions ...int) func() (map[Version]bool, bool) {
	return func() (map[Version]bool, bool) {
		set := map[Version]bool{}
		for _, minor := range versions {
			set[Version{0, 1, minor}] = true
		}
		return set, true
	}
}

func TestWaitsForInstallationAndKeepsLastThree(t *testing.T) {
	root, release := releaseFixture(t)
	cleaner := Cleaner{Root: root, Installed: installedOnly(6)}
	if targets := cleaner.ReleaseTargets(mustInstalled(t, cleaner)); len(targets) != 0 {
		t.Fatalf("targets = %v, want none before the current version is installed", targets)
	}
	cleaner.Installed = installedOnly(7, 2)
	if got := names(cleaner.ReleaseTargets(mustInstalled(t, cleaner))); !equalStrings(got, []string{"0.1.4", "0.1.3", "0.1.1"}) {
		t.Fatalf("targets = %v", got)
	}
	cleaner.Clean(false, true)
	entries, _ := os.ReadDir(release)
	var remaining []string
	for _, entry := range entries {
		remaining = append(remaining, entry.Name())
	}
	sort.Strings(remaining)
	if !equalStrings(remaining, []string{"0.1.2", "0.1.5", "0.1.6", "0.1.7"}) {
		t.Fatalf("remaining = %v", remaining)
	}
}

func mustInstalled(t *testing.T, c Cleaner) map[Version]bool {
	t.Helper()
	set, _ := c.Installed()
	return set
}

func TestKeepsUnknownFilesBrokenChecksumsAndLinkedPackages(t *testing.T) {
	root, release := releaseFixture(t)
	if err := os.WriteFile(filepath.Join(release, "0.1.2", "notes.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(release, "0.1.3", "windows-amd64", "MarkdownX.exe"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backup")
	if err := os.Rename(filepath.Join(release, "0.1.1"), backup); err != nil {
		t.Fatal(err)
	}
	linked := os.Symlink(backup, filepath.Join(release, "0.1.1")) == nil
	cleaner := Cleaner{Root: root, Installed: installedOnly(7)}
	if got := names(cleaner.ReleaseTargets(mustInstalled(t, cleaner))); !equalStrings(got, []string{"0.1.4"}) {
		t.Fatalf("targets = %v", got)
	}
	cleaner.Clean(false, true)
	if _, err := os.Stat(filepath.Join(backup, "windows-amd64", "MarkdownX.exe")); err != nil {
		t.Fatalf("the linked package was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(release, "0.1.2", "notes.txt")); err != nil {
		t.Fatalf("an unknown file was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(release, "0.1.3", "windows-amd64", "MarkdownX.exe")); err != nil {
		t.Fatalf("a package with a broken checksum was removed: %v", err)
	}
	if !linked {
		t.Log("symlinks are unavailable here; the link case was not exercised")
	}
}
