package apps

import (
	"strings"

	"github.com/rz1-labs/reprise/internal/manifest"
	"github.com/rz1-labs/reprise/internal/run"
)

// Apt is the installer on Debian, Ubuntu and similar Linux systems.
type Apt struct {
	R       run.Runner
	updated bool // whether "apt-get update" already ran this time
}

func (a *Apt) Name() string      { return "apt" }
func (a *Apt) Sources() []string { return []string{"apt"} }
func (a *Apt) Available() bool   { return a.R.Has("apt-mark") && a.R.Has("dpkg-query") }

func (a *Apt) List() ([]manifest.App, []string, error) {
	out, stderr, err := a.R.Output("apt-mark", "showmanual")
	if err != nil {
		return nil, nil, runErr("apt-mark showmanual", err, stderr)
	}
	return appsFrom("apt", lines(string(out))), nil, nil
}

func (a *Apt) Installed() (map[string]map[string]bool, error) {
	out, stderr, err := a.R.Output("dpkg-query", "-W", "-f=${Package} ${db:Status-Status}\n")
	if err != nil {
		return nil, runErr("dpkg-query", err, stderr)
	}
	ids := map[string]bool{}
	for _, l := range lines(string(out)) {
		if f := strings.Fields(l); len(f) == 2 && f[1] == "installed" {
			ids[f[0]] = true
		}
	}
	return map[string]map[string]bool{"apt": ids}, nil
}

func (a *Apt) Install(app manifest.App) error {
	if !a.updated {
		name, args := run.AsAdmin("apt-get", "update")
		if err := a.R.Interactive(name, args...); err != nil {
			return err
		}
		a.updated = true
	}
	name, args := run.AsAdmin("apt-get", "install", "-y", app.ID)
	return a.R.Interactive(name, args...)
}

// DNF is the installer on Fedora and similar Linux systems.
type DNF struct{ R run.Runner }

func (d *DNF) Name() string      { return "dnf" }
func (d *DNF) Sources() []string { return []string{"dnf"} }
func (d *DNF) Available() bool   { return d.R.Has("dnf") && d.R.Has("rpm") }

func (d *DNF) List() ([]manifest.App, []string, error) {
	out, stderr, err := d.R.Output("dnf", "repoquery", "--userinstalled", "--queryformat", "%{name}\n")
	if err != nil {
		return nil, nil, runErr("dnf repoquery", err, stderr)
	}
	return appsFrom("dnf", lines(string(out))), nil, nil
}

func (d *DNF) Installed() (map[string]map[string]bool, error) {
	out, stderr, err := d.R.Output("rpm", "-qa", "--queryformat", "%{NAME}\n")
	if err != nil {
		return nil, runErr("rpm -qa", err, stderr)
	}
	return map[string]map[string]bool{"dnf": set(lines(string(out)))}, nil
}

func (d *DNF) Install(app manifest.App) error {
	name, args := run.AsAdmin("dnf", "install", "-y", app.ID)
	return d.R.Interactive(name, args...)
}

// Pacman is the installer on Arch Linux and similar systems.
type Pacman struct{ R run.Runner }

func (p *Pacman) Name() string      { return "pacman" }
func (p *Pacman) Sources() []string { return []string{"pacman"} }
func (p *Pacman) Available() bool   { return p.R.Has("pacman") }

func (p *Pacman) List() ([]manifest.App, []string, error) {
	// -Qqen: explicitly installed packages from the official repositories.
	out, stderr, err := p.R.Output("pacman", "-Qqen")
	if err != nil {
		return nil, nil, runErr("pacman -Qqen", err, stderr)
	}
	// -Qqem: explicitly installed "foreign" packages, usually from the AUR.
	// pacman can't reinstall those, so they become manual installs.
	foreign, _, _ := p.R.Output("pacman", "-Qqem")
	return appsFrom("pacman", lines(string(out))), lines(string(foreign)), nil
}

func (p *Pacman) Installed() (map[string]map[string]bool, error) {
	out, stderr, err := p.R.Output("pacman", "-Qq")
	if err != nil {
		return nil, runErr("pacman -Qq", err, stderr)
	}
	return map[string]map[string]bool{"pacman": set(lines(string(out)))}, nil
}

func (p *Pacman) Install(app manifest.App) error {
	name, args := run.AsAdmin("pacman", "-S", "--needed", "--noconfirm", app.ID)
	return p.R.Interactive(name, args...)
}

// Flatpak installs sandboxed desktop apps on most Linux systems.
type Flatpak struct{ R run.Runner }

func (f *Flatpak) Name() string      { return "Flatpak" }
func (f *Flatpak) Sources() []string { return []string{"flatpak"} }
func (f *Flatpak) Available() bool   { return f.R.Has("flatpak") }

func (f *Flatpak) List() ([]manifest.App, []string, error) {
	out, stderr, err := f.R.Output("flatpak", "list", "--app", "--columns=application,origin")
	if err != nil {
		return nil, nil, runErr("flatpak list", err, stderr)
	}
	return parseFlatpakList(string(out)), nil, nil
}

// parseFlatpakList reads lines like "org.mozilla.firefox<TAB>flathub".
func parseFlatpakList(out string) []manifest.App {
	var apps []manifest.App
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) == 0 || f[0] == "Application" { // skip a header row if there is one
			continue
		}
		app := manifest.App{Source: "flatpak", ID: f[0]}
		if len(f) > 1 {
			app.From = f[1]
		}
		apps = append(apps, app)
	}
	return apps
}

func (f *Flatpak) Installed() (map[string]map[string]bool, error) {
	apps, _, err := f.List()
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, a := range apps {
		ids[a.ID] = true
	}
	return map[string]map[string]bool{"flatpak": ids}, nil
}

func (f *Flatpak) Install(app manifest.App) error {
	from := app.From
	if from == "" {
		from = "flathub"
	}
	_, stderr, err := f.R.Output("flatpak", "install", "-y", "--noninteractive", from, app.ID)
	if err != nil {
		return runErr("flatpak install", err, stderr)
	}
	return nil
}

func appsFrom(source string, ids []string) []manifest.App {
	apps := make([]manifest.App, 0, len(ids))
	for _, id := range ids {
		apps = append(apps, manifest.App{Source: source, ID: id})
	}
	return apps
}
