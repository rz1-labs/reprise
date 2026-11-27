package apps

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/rz1-labs/reprise/internal/manifest"
	"github.com/rz1-labs/reprise/internal/run"
)

// Winget is the Windows Package Manager, built into Windows 10 and 11.
type Winget struct {
	R run.Runner
	// ExportPath is where "winget export" writes its list. Tests set it;
	// otherwise a temporary file is used.
	ExportPath string
}

func (w *Winget) Name() string      { return "winget" }
func (w *Winget) Sources() []string { return []string{"winget"} }
func (w *Winget) Available() bool   { return w.R.Has("winget") }

// wingetExport matches the JSON file that "winget export" writes.
type wingetExport struct {
	Sources []struct {
		SourceDetails struct {
			Name string `json:"Name"`
		} `json:"SourceDetails"`
		Packages []struct {
			PackageIdentifier string `json:"PackageIdentifier"`
		} `json:"Packages"`
	} `json:"Sources"`
}

const wingetNotAvailable = "Installed package is not available from any source:"

func (w *Winget) List() ([]manifest.App, []string, error) {
	path := w.ExportPath
	if path == "" {
		dir, err := os.MkdirTemp("", "reprise-winget")
		if err != nil {
			return nil, nil, err
		}
		defer os.RemoveAll(dir)
		path = filepath.Join(dir, "export.json")
	}
	stdout, stderr, err := w.R.Output("winget", "export", "--output", path, "--accept-source-agreements", "--disable-interactivity")
	// winget export returns an error code when some apps can't be exported,
	// but still writes the file, so read the file before giving up.
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		if err != nil {
			return nil, nil, runErr("winget export", err, stderr)
		}
		return nil, nil, readErr
	}
	apps, err := parseWingetExport(data)
	if err != nil {
		return nil, nil, err
	}
	return apps, parseWingetManual(string(stdout) + "\n" + string(stderr)), nil
}

func parseWingetExport(data []byte) ([]manifest.App, error) {
	// Some winget versions start the file with a byte-order mark; JSON can't read it.
	data = []byte(strings.TrimPrefix(string(data), "\ufeff"))
	var exp wingetExport
	if err := json.Unmarshal(data, &exp); err != nil {
		return nil, err
	}
	var apps []manifest.App
	for _, src := range exp.Sources {
		from := ""
		if src.SourceDetails.Name != "" && src.SourceDetails.Name != "winget" {
			from = src.SourceDetails.Name // usually "msstore", the Microsoft Store
		}
		for _, p := range src.Packages {
			apps = append(apps, manifest.App{Source: "winget", ID: p.PackageIdentifier, From: from})
		}
	}
	return apps, nil
}

// parseWingetManual finds apps that winget sees but can't reinstall.
// winget export prints a line for each of them.
func parseWingetManual(output string) []string {
	var manual []string
	for _, l := range lines(output) {
		if i := strings.Index(l, wingetNotAvailable); i >= 0 {
			if name := strings.TrimSpace(l[i+len(wingetNotAvailable):]); name != "" {
				manual = append(manual, name)
			}
		}
	}
	return manual
}

func (w *Winget) Installed() (map[string]map[string]bool, error) {
	apps, _, err := w.List()
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, a := range apps {
		ids[a.ID] = true
	}
	return map[string]map[string]bool{"winget": ids}, nil
}

func (w *Winget) Install(app manifest.App) error {
	args := []string{"install", "--id", app.ID, "--exact", "--silent",
		"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}
	if app.From != "" {
		args = append(args, "--source", app.From)
	}
	_, stderr, err := w.R.Output("winget", args...)
	if err != nil {
		return runErr("winget install", err, stderr)
	}
	return nil
}
