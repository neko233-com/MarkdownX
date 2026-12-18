//go:build !windows

package qa

import "os"

func plainEntry(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink == 0
}

func forceRemove(path string) error {
	if info, err := os.Lstat(path); err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()) {
		return os.Remove(path)
	}
	return os.RemoveAll(path)
}

// installedVersions does not apply outside Windows.
func installedVersions() (map[Version]bool, bool) { return nil, false }
