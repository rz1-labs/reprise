//go:build windows

package settings

import (
	"syscall"
	"unsafe"
)

var sendMessageTimeout = syscall.NewLazyDLL("user32.dll").NewProc("SendMessageTimeoutW")

// broadcastSettingChange sends WM_SETTINGCHANGE to every top-level window,
// the same message the Settings app sends. Explorer, the taskbar and most
// apps listen for it and reload their settings. area names what changed;
// "" means "something changed, re-read everything".
func broadcastSettingChange(area string) {
	const (
		hwndBroadcast    = 0xffff
		wmSettingChange  = 0x001a
		smtoAbortIfHung  = 0x0002
		timeoutMillisecs = 3000
	)
	var lparam uintptr
	if area != "" {
		p, err := syscall.UTF16PtrFromString(area)
		if err != nil {
			return
		}
		lparam = uintptr(unsafe.Pointer(p))
	}
	var result uintptr
	// A window that doesn't answer in time is skipped, so this never hangs.
	_, _, _ = sendMessageTimeout.Call(hwndBroadcast, wmSettingChange, 0, lparam,
		smtoAbortIfHung, timeoutMillisecs, uintptr(unsafe.Pointer(&result)))
}
