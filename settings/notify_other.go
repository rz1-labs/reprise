//go:build !windows

package settings

// broadcastSettingChange does nothing outside Windows: the registry, and
// this way of announcing changes to it, only exist there.
func broadcastSettingChange(area string) {}
