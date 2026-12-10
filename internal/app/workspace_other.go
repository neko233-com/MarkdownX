//go:build !windows && !darwin

package app

import (
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"time"
)

// This file provides portable fallbacks so CI (which runs on Linux) can vet
// and test the package. The shipped targets are Windows x64 and macOS arm64,
// each covered by its own workspace_fs_* / workspace_external_* file.

func moveWorkspacePath(from, to string) error {
	if err := os.Rename(from, to); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

func workspaceCreationTime(info fs.FileInfo) time.Time {
	return info.ModTime()
}

func workspaceHidden(info fs.FileInfo) bool {
	return strings.HasPrefix(info.Name(), ".")
}

func workspaceNativeAltPressed() bool { return false }

func openWorkspaceTerminal(dir string) error {
	return exec.Command("xdg-open", dir).Run()
}
