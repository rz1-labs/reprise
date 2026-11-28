// Package diskfree reports how much free space a drive has.
//
// Each OS asks for this differently, so the real work is in two files:
// diskfree_unix.go and diskfree_windows.go. The "//go:build" line at the
// top of each tells Go which OS it's for, and Go only builds the right one.
package diskfree

// Free returns the number of free bytes on the drive that holds path.
func Free(path string) (uint64, error) { return free(path) }
