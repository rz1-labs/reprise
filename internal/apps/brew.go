package apps

import (
	"os"
	"strings"

	"github.com/rz1-labs/reprise/internal/manifest"
	"github.com/rz1-labs/reprise/internal/run"
)

// Brew is Homebrew, the usual app installer on macOS.
// "Formulae" are command-line tools, "casks" are regular Mac apps.
type Brew struct{ R run.Runner }

func (b *Brew) Name() string      { return "Homebrew" }
func (b *Brew) Sources() []string { return []string{"brew", "brew-cask"} }
func (b *Brew) Available() bool   { return b.bin() != "" }

// bin finds brew. Right after Homebrew is installed it isn't on the PATH
// yet, so we also look in the two places it installs itself.
func (b *Brew) bin() string {
	if b.R.Has("brew") {
		return "brew"
	}
	for _, p := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func (b *Brew) List() ([]manifest.App, []string, error) {
	formulae, casks, err := b.lists("leaves", "--installed-on-request")
	if err != nil {
		return nil, nil, err
	}
	var apps []manifest.App
	for _, f := range formulae {
		apps = append(apps, manifest.App{Source: "brew", ID: f})
	}
	for _, c := range casks {
		apps = append(apps, manifest.App{Source: "brew-cask", ID: c})
	}
	return apps, nil, nil
}

// lists returns formulae (from the given brew command) and casks.
func (b *Brew) lists(formulaArgs ...string) ([]string, []string, error) {
	out, stderr, err := b.R.Output(b.bin(), formulaArgs...)
	if err != nil {
		return nil, nil, runErr("brew "+formulaArgs[0], err, stderr)
	}
	casksOut, stderr, err := b.R.Output(b.bin(), "list", "--cask", "--full-name")
	if err != nil {
		return nil, nil, runErr("brew list --cask", err, stderr)
	}
	return lines(string(out)), lines(string(casksOut)), nil
}

func (b *Brew) Installed() (map[string]map[string]bool, error) {
	formulae, casks, err := b.lists("list", "--formula", "--full-name")
	if err != nil {
		return nil, err
	}
	// Short names count too: "git" is installed whether we saw "git" or "homebrew/core/git".
	fs := set(formulae)
	for _, f := range formulae {
		fs[f[strings.LastIndex(f, "/")+1:]] = true
	}
	return map[string]map[string]bool{"brew": fs, "brew-cask": set(casks)}, nil
}

func (b *Brew) Install(app manifest.App) error {
	args := []string{"install", app.ID}
	if app.Source == "brew-cask" {
		args = []string{"install", "--cask", app.ID}
	}
	_, stderr, err := b.R.Output(b.bin(), args...)
	if err != nil {
		return runErr("brew install", err, stderr)
	}
	return nil
}

// installScript downloads Homebrew's official installer (see https://brew.sh)
// to a file and runs it, so it can still ask questions in the terminal.
const installScript = `f="$(mktemp)" && curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh -o "$f" && /bin/bash "$f"`

// Bootstrap installs Homebrew itself if it's missing.
func (b *Brew) Bootstrap() error {
	if b.Available() {
		return nil
	}
	return b.R.Interactive("/bin/bash", "-c", installScript)
}

// MAS is the Mac App Store, through the "mas" command-line tool.
// It's optional: without mas, App Store apps are listed as manual installs.
type MAS struct{ R run.Runner }

func (m *MAS) Name() string      { return "Mac App Store (mas)" }
func (m *MAS) Sources() []string { return []string{"mas"} }
func (m *MAS) Available() bool   { return m.R.Has("mas") }

func (m *MAS) List() ([]manifest.App, []string, error) {
	out, stderr, err := m.R.Output("mas", "list")
	if err != nil {
		return nil, nil, runErr("mas list", err, stderr)
	}
	return parseMASList(string(out)), nil, nil
}

// parseMASList reads lines like "497799835  Xcode  (15.0)".
func parseMASList(out string) []manifest.App {
	var apps []manifest.App
	for _, l := range lines(out) {
		fields := strings.Fields(l)
		if len(fields) < 2 {
			continue
		}
		name := strings.Join(fields[1:], " ")
		if i := strings.LastIndex(name, " ("); i > 0 {
			name = name[:i]
		}
		apps = append(apps, manifest.App{Source: "mas", ID: fields[0], Name: name})
	}
	return apps
}

func (m *MAS) Installed() (map[string]map[string]bool, error) {
	apps, _, err := m.List()
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, a := range apps {
		ids[a.ID] = true
	}
	return map[string]map[string]bool{"mas": ids}, nil
}

func (m *MAS) Install(app manifest.App) error {
	_, stderr, err := m.R.Output("mas", "install", app.ID)
	if err != nil {
		return runErr("mas install", err, stderr)
	}
	return nil
}
