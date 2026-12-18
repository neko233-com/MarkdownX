//go:build !windows

package qa

// InstallerAcceptance only applies to the Windows NSIS package.
func InstallerAcceptance(root, scratch string, env []string) error { return nil }
