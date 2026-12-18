//go:build !windows

package qa

// nativeFrame is only meaningful on Windows.
func nativeFrame(pid int) (uintptr, error) { return 0, nil }

// resizeNativeWindow is only meaningful on Windows.
func resizeNativeWindow(hwnd uintptr, width, height int) error { return nil }
