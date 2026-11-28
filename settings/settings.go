// Package settings holds reprise's known settings lists and reads and
// writes those settings on each OS.
//
// The lists are the .yaml files in this folder. The "//go:embed" line
// below builds them into the reprise program itself, so users still
// download a single file, but anyone can add a setting without Go.
package settings

import (
	"embed"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rz1-labs/reprise/internal/run"
)

//go:embed *.yaml
var lists embed.FS

// Setting is one entry from a known settings list. Exactly one of
// Registry, Defaults or GSettings is filled in, depending on the OS.
type Setting struct {
	Name        string     `yaml:"name"`
	Description string     `yaml:"description"`
	Registry    *Registry  `yaml:"registry,omitempty"`
	Defaults    *Defaults  `yaml:"defaults,omitempty"`
	GSettings   *GSettings `yaml:"gsettings,omitempty"`
	// Values gives a readable name to each raw value, like "0" -> "dark",
	// so people see "dark" instead of a registry number. Optional.
	Values map[string]string `yaml:"values,omitempty"`
}

// Registry is where Windows keeps a setting.
type Registry struct {
	Key   string `yaml:"key"`
	Value string `yaml:"value"`
	Type  string `yaml:"type"` // REG_DWORD or REG_SZ
}

// Defaults is where macOS keeps a setting.
type Defaults struct {
	Domain  string `yaml:"domain"`
	Key     string `yaml:"key"`
	Type    string `yaml:"type"`              // bool, int, float or string
	Restart string `yaml:"restart,omitempty"` // app to restart after a change
}

// GSettings is where GNOME keeps a setting.
type GSettings struct {
	Schema string `yaml:"schema"`
	Key    string `yaml:"key"`
}

// ListFile returns which list file applies to an OS, or "" if none does.
func ListFile(goos string) string {
	switch goos {
	case "windows":
		return "windows.yaml"
	case "darwin":
		return "macos.yaml"
	case "linux":
		return "linux-gnome.yaml"
	}
	return ""
}

// Known returns the known settings list for an OS.
func Known(goos string) ([]Setting, error) {
	file := ListFile(goos)
	if file == "" {
		return nil, nil
	}
	data, err := lists.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var list []Setting
	if err := yaml.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("reading %s: %w", file, err)
	}
	return list, nil
}

// Supported reports whether settings can be read on this computer, and
// if not, why. On Linux only GNOME is supported for now.
func Supported(goos string, r run.Runner) (bool, string) {
	switch goos {
	case "windows":
		return r.Has("reg"), "the reg command wasn't found"
	case "darwin":
		return r.Has("defaults"), "the defaults command wasn't found"
	case "linux":
		desktop := os.Getenv("XDG_CURRENT_DESKTOP")
		if !strings.Contains(strings.ToUpper(desktop), "GNOME") {
			return false, "only the GNOME desktop is supported for now"
		}
		return r.Has("gsettings"), "the gsettings command wasn't found"
	}
	return false, "this OS isn't supported"
}

// Store reads and writes settings using the right tool for each one.
type Store struct {
	R run.Runner
	// restarts collects apps to restart once all settings are written.
	restarts []string
	// registryChanged is set once a Windows registry setting is written,
	// so Finish knows to tell Windows to reload its settings.
	registryChanged bool
}

// Read returns a setting's current value. nil means it isn't set.
func (s *Store) Read(st Setting) (*string, error) {
	switch {
	case st.Registry != nil:
		return s.readRegistry(*st.Registry)
	case st.Defaults != nil:
		return s.readDefaults(*st.Defaults)
	case st.GSettings != nil:
		out, stderr, err := s.R.Output("gsettings", "get", st.GSettings.Schema, st.GSettings.Key)
		if err != nil {
			return nil, fmt.Errorf("gsettings get: %w: %s", err, strings.TrimSpace(string(stderr)))
		}
		v := strings.TrimSpace(string(out))
		return &v, nil
	}
	return nil, fmt.Errorf("setting %s doesn't say where it's stored", st.Name)
}

// Write sets a setting. A nil value removes it, so the OS default applies.
func (s *Store) Write(st Setting, value *string) error {
	switch {
	case st.Registry != nil:
		return s.writeRegistry(*st.Registry, value)
	case st.Defaults != nil:
		return s.writeDefaults(*st.Defaults, value)
	case st.GSettings != nil:
		g := *st.GSettings
		args := []string{"reset", g.Schema, g.Key}
		if value != nil {
			args = []string{"set", g.Schema, g.Key, *value}
		}
		if _, stderr, err := s.R.Output("gsettings", args...); err != nil {
			return fmt.Errorf("gsettings %s: %w: %s", args[0], err, strings.TrimSpace(string(stderr)))
		}
		return nil
	}
	return fmt.Errorf("setting %s doesn't say where it's stored", st.Name)
}

// Same reports whether two values mean the same thing for this setting.
// For example, a registry number may be written as 0x1 or as 1.
func Same(st Setting, a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if st.Registry != nil && st.Registry.Type == "REG_DWORD" {
		x, errX := parseNumber(*a)
		y, errY := parseNumber(*b)
		return errX == nil && errY == nil && x == y
	}
	return strings.TrimSpace(*a) == strings.TrimSpace(*b)
}

// Finish makes written settings take effect: it restarts apps that need
// it, like the Dock on macOS, and on Windows tells Explorer and open apps
// that settings changed, so they redraw without a sign-out.
func (s *Store) Finish() {
	if s.registryChanged {
		s.registryChanged = false
		// Windows only reads most registry settings when it starts, unless
		// a program announces a change. "ImmersiveColorSet" is the message
		// the Settings app sends after a light/dark mode switch.
		for _, area := range []string{"ImmersiveColorSet", "WindowsThemeElement", "TraySettings", ""} {
			broadcast(area)
		}
	}
	seen := map[string]bool{}
	for _, app := range s.restarts {
		if !seen[app] {
			seen[app] = true
			_, _, _ = s.R.Output("killall", app) // if it isn't running, there's nothing to do
		}
	}
	s.restarts = nil
}

// broadcast announces a settings change to every window. It is a variable
// so tests can check it was called; see notify_windows.go.
var broadcast = broadcastSettingChange

// Show returns a readable form of a value: its name from Values if it
// has one, the raw value otherwise, or "(not set)" for nil.
func Show(st Setting, v *string) string {
	if v == nil {
		return "(not set)"
	}
	for raw, name := range st.Values {
		raw := raw
		if Same(st, &raw, v) {
			return name
		}
	}
	return strings.TrimSpace(*v)
}
