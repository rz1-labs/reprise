// Package manifest describes a reprise snapshot and saves it as reprise.yaml.
//
// A package is a folder of Go files that belong together. Code outside this
// folder uses it by importing "github.com/rz1-labs/reprise/internal/manifest".
// The "internal" folder name is special in Go: only code inside this project
// can import it, so we're free to change it later without breaking anyone.
package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"gopkg.in/yaml.v3" // turns Go data into YAML text and back
)

// FormatVersion is the version of the reprise.yaml format.
// We bump it if the layout of the file ever changes.
const FormatVersion = 1

// Manifest is a struct: a group of named fields, like a form to fill in.
// Names starting with a capital letter are "exported", meaning other
// packages can see them. The text in backticks is a "tag": it tells the
// yaml package what to call each field in the file.
type Manifest struct {
	Reprise        int       `yaml:"reprise"`
	Machine        string    `yaml:"machine"`
	OS             string    `yaml:"os"`
	OSVersion      string    `yaml:"os_version,omitempty"`
	CapturedAt     time.Time `yaml:"captured_at"`
	Apps           []App     `yaml:"apps"`
	ManualInstalls []string  `yaml:"manual_installs"`
	Settings       []Setting `yaml:"settings"`
	Dotfiles       []string  `yaml:"dotfiles"`
	PersonalFiles  []string  `yaml:"personal_files"`
}

// App is one installed app, as known to one installer.
type App struct {
	Source string `yaml:"source"`         // winget, brew, brew-cask, mas, apt, dnf, pacman, flatpak
	ID     string `yaml:"id"`             // the installer's name for it, like Git.Git
	Name   string `yaml:"name,omitempty"` // a friendly name, when the installer gives one
	From   string `yaml:"from,omitempty"` // where to get it, like the msstore or a Flatpak remote
}

// Setting is one value from the known settings list.
// Value is a pointer: nil means "this setting wasn't set at all", which
// is different from being set to an empty value.
type Setting struct {
	Name  string  `yaml:"name"`
	Value *string `yaml:"value"`
}

// New returns an empty Manifest for this computer, stamped with the current time.
func New(machine string) Manifest {
	return Manifest{
		Reprise:    FormatVersion,
		Machine:    machine,
		OS:         OSName(runtime.GOOS),
		CapturedAt: time.Now().Truncate(time.Second),
	}
}

// Save writes the manifest to path as YAML, creating folders as needed.
//
// "(m Manifest)" before the name makes Save a method: you call it as m.Save(...).
// It returns an error, which is nil when everything worked. Go has no
// exceptions, so every caller checks the error it gets back.
func (m Manifest) Save(path string) error {
	data, err := m.Marshal()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating the folder: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing the file: %w", err)
	}
	return nil
}

// Marshal returns the manifest as YAML text.
func (m Manifest) Marshal() ([]byte, error) {
	data, err := yaml.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("turning the manifest into YAML: %w", err)
	}
	return data, nil
}

// Parse reads a manifest from YAML text.
func Parse(data []byte) (Manifest, error) {
	var m Manifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("reading reprise.yaml: %w", err)
	}
	if m.Reprise == 0 {
		return Manifest{}, fmt.Errorf("reading reprise.yaml: this doesn't look like a reprise manifest")
	}
	if m.Reprise > FormatVersion {
		return Manifest{}, fmt.Errorf("this snapshot was made by a newer reprise (format %d). Please update reprise", m.Reprise)
	}
	return m, nil
}

// OSName turns Go's name for an OS into the one the spec uses.
func OSName(goos string) string {
	if goos == "darwin" {
		return "macos"
	}
	return goos // "windows" or "linux"
}
