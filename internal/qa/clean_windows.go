//go:build windows

package qa

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// plainEntry rejects symlinks and Windows reparse points (junctions).
func plainEntry(path string) bool {
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	attributes, err := windows.GetFileAttributes(windows.StringToUTF16Ptr(path))
	return err == nil && attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0
}

// forceRemove makes read-only files writable first, as Git objects can be.
func forceRemove(path string) error {
	if info, err := os.Lstat(path); err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()) {
		_ = os.Chmod(path, 0o666)
		return os.Remove(path)
	}
	_ = filepath.WalkDir(path, func(p string, _ os.DirEntry, err error) error {
		if err == nil {
			_ = os.Chmod(p, 0o666)
		}
		return nil
	})
	return os.RemoveAll(path)
}

// installedVersions reads the MarkdownX entries Windows still has installed.
func installedVersions() (map[Version]bool, bool) {
	found := map[Version]bool{}
	const keyPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, view := range []uint32{registry.WOW64_32KEY, registry.WOW64_64KEY} {
			parent, err := registry.OpenKey(hive, keyPath, registry.READ|view)
			if err != nil {
				continue
			}
			names, _ := parent.ReadSubKeyNames(-1)
			for _, name := range names {
				item, err := registry.OpenKey(parent, name, registry.READ|view)
				if err != nil {
					continue
				}
				display, _, _ := item.GetStringValue("DisplayName")
				version, _, _ := item.GetStringValue("DisplayVersion")
				item.Close()
				number, ok := parseVersion(version)
				if ok && display == "MarkdownX" {
					found[number] = true
				}
			}
			parent.Close()
		}
	}
	return found, true
}
