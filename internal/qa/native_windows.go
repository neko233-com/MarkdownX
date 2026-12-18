//go:build windows

package qa

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows        = user32.NewProc("EnumWindows")
	procGetWindowThreadPID = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procGetWindowLongW     = user32.NewProc("GetWindowLongW")
	procGetMenu            = user32.NewProc("GetMenu")
	procGetMenuItemCount   = user32.NewProc("GetMenuItemCount")
	procGetMenuStringW     = user32.NewProc("GetMenuStringW")
	procSetWindowPos       = user32.NewProc("SetWindowPos")
)

// nativeFrame asserts one visible top-level frame with a native title bar and
// the 文件/编辑/视图 menu, and returns it.
func nativeFrame(pid int) (uintptr, error) {
	var found []uintptr
	callback := windows.NewCallback(func(hwnd, _ uintptr) uintptr {
		var owner uint32
		_, _, _ = procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&owner)))
		visible, _, _ := procIsWindowVisible.Call(hwnd)
		if int(owner) == pid && visible != 0 {
			found = append(found, hwnd)
		}
		return 1
	})
	_, _, _ = procEnumWindows.Call(callback, 0)
	if len(found) != 1 {
		return 0, fmt.Errorf("unexpected top-level Windows frames: %d", len(found))
	}
	hwnd := found[0]
	style, _, _ := procGetWindowLongW.Call(hwnd, ^uintptr(15))
	if style&0x00C00000 != 0x00C00000 {
		return 0, fmt.Errorf("missing native title bar")
	}
	menu, _, _ := procGetMenu.Call(hwnd)
	count, _, _ := procGetMenuItemCount.Call(menu)
	var labels []string
	for i := uintptr(0); i < count; i++ {
		buf := make([]uint16, 80)
		procGetMenuStringW.Call(menu, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0x400)
		labels = append(labels, windows.UTF16ToString(buf))
	}
	joined := fmt.Sprint(labels)
	for _, want := range []string{"文件", "编辑", "视图"} {
		if !containsString(joined, want) {
			return 0, fmt.Errorf("the native menu misses %s: %v", want, labels)
		}
	}
	return hwnd, nil
}

// resizeNativeWindow moves a window to width×height without activating it.
func resizeNativeWindow(hwnd uintptr, width, height int) error {
	const swpNoMove, swpNoZOrder, swpNoActivate = 0x0002, 0x0004, 0x0010
	ok, _, err := procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(width), uintptr(height), swpNoMove|swpNoZOrder|swpNoActivate)
	if ok == 0 {
		return fmt.Errorf("SetWindowPos: %v", err)
	}
	return nil
}

func containsString(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
