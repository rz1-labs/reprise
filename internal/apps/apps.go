// Package apps reads which apps are installed, using each OS's own
// installer, and installs them again on a fresh machine.
package apps

import (
	"fmt"
	"runtime"

	"github.com/rz1-labs/reprise/internal/manifest"
	"github.com/rz1-labs/reprise/internal/run"
)

// Installer is one app installer, like winget or Homebrew. Each one
// knows how to list what's installed and how to install one more app.
type Installer interface {
	// Name is how the installer appears in messages, like "winget".
	Name() string
	// Sources lists the manifest Source values this installer handles.
	Sources() []string
	// Available reports whether the installer is on this computer.
	Available() bool
	// List returns the installed apps, plus the names of apps the
	// installer can see but can't reinstall (they become manual installs).
	List() (apps []manifest.App, manual []string, err error)
	// Installed returns the set of installed app IDs, keyed by Source then ID.
	Installed() (map[string]map[string]bool, error)
	// Install installs one app.
	Install(app manifest.App) error
}

// ForOS returns the installers reprise uses on the given OS.
func ForOS(goos string, r run.Runner) []Installer {
	switch goos {
	case "windows":
		return []Installer{&Winget{R: r}}
	case "darwin":
		return []Installer{&Brew{R: r}, &MAS{R: r}}
	default:
		// Use the first Linux installer that's present, plus Flatpak.
		var list []Installer
		for _, i := range []Installer{&Apt{R: r}, &DNF{R: r}, &Pacman{R: r}} {
			if i.Available() {
				list = append(list, i)
				break
			}
		}
		return append(list, &Flatpak{R: r})
	}
}

// Default returns the installers for the OS reprise is running on.
func Default() []Installer { return ForOS(runtime.GOOS, run.System{}) }

// ForSource finds the installer that handles an app's Source.
func ForSource(installers []Installer, source string) Installer {
	for _, i := range installers {
		for _, s := range i.Sources() {
			if s == source {
				return i
			}
		}
	}
	return nil
}

// runErr turns a failed command into an error that includes what it printed.
func runErr(name string, err error, stderr []byte) error {
	if len(stderr) > 0 {
		return fmt.Errorf("%s: %w: %s", name, err, firstLine(string(stderr)))
	}
	return fmt.Errorf("%s: %w", name, err)
}
