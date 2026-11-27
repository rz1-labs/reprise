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

	"gopkg.in/yaml.v3" // the one outside package we use: it turns Go data into YAML text
)

// FormatVersion is the version of the reprise.yaml format.
// We bump it if the layout of the file ever changes.
const FormatVersion = 1

// Manifest is a struct: a group of named fields, like a form to fill in.
// Names starting with a capital letter are "exported", meaning other
// packages can see them. The text in backticks is a "tag": it tells the
// yaml package what to call each field in the file.
type Manifest struct {
	Reprise    int       `yaml:"reprise"`
	Machine    string    `yaml:"machine"`
	OS         string    `yaml:"os"`
	CapturedAt time.Time `yaml:"captured_at"`
}

// New returns a Manifest for this computer, stamped with the current time.
func New(machine string) Manifest {
	return Manifest{
		Reprise:    FormatVersion,
		Machine:    machine,
		OS:         osName(),
		CapturedAt: time.Now().Truncate(time.Second),
	}
}

// Save writes the manifest to path as YAML, creating folders as needed.
//
// "(m Manifest)" before the name makes Save a method: you call it as m.Save(...).
// It returns an error, which is nil when everything worked. Go has no
// exceptions, so every caller checks the error it gets back.
func (m Manifest) Save(path string) error {
	data, err := yaml.Marshal(m)
	if err != nil {
		return fmt.Errorf("turning the manifest into YAML: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating the folder: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing the file: %w", err)
	}
	return nil
}

// osName turns Go's name for the OS into the one the spec uses.
// It starts with a lowercase letter, so only this package can use it.
func osName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macos"
	default:
		return runtime.GOOS // "windows" or "linux"
	}
}
