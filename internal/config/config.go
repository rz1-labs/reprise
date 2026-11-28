// Package config reads the optional reprise.config.yaml file, where you
// tell reprise where your snapshots live, where restic is, and about
// extra things to save or things to skip.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// File is where the config lives, relative to your home folder.
// It's saved inside every snapshot too, so it comes back on restore.
var File = filepath.Join(".reprise", "reprise.config.yaml")

// Config is the content of reprise.config.yaml.
type Config struct {
	// SnapshotFolders is where snapshots go when you leave out --to, and
	// where reprise looks for them when you leave out --from.
	SnapshotFolders []string `yaml:"snapshot_folders"`
	// Restic is the restic program to use, for example one on a USB drive.
	Restic string `yaml:"restic"`

	ExtraPaths []string            `yaml:"extra_paths"`
	SkipPaths  []string            `yaml:"skip_paths"`
	SkipApps   []map[string]string `yaml:"skip_apps"` // like "- winget: Some.App"

	// Path is the file this config was read from, or "" if there was none.
	Path string `yaml:"-"`
}

// executable returns where the running reprise program is. It is a
// variable so tests can pretend reprise lives somewhere else.
var executable = os.Executable

// Load reads the config. It looks in two places and uses the first it finds:
//
//  1. ~/.reprise/reprise.config.yaml, the usual place.
//  2. reprise.config.yaml in the same folder as reprise.exe. This is handy
//     on a fresh install, where your home folder has no config yet but the
//     USB drive with reprise on it does.
//
// No config at all is fine: everything in it is optional.
func Load(home string) (Config, error) {
	var c Config
	candidates := []string{filepath.Join(home, File)}
	if exe, err := executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), filepath.Base(File)))
	}
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return c, err
		}
		if err := yaml.Unmarshal(data, &c); err != nil {
			return c, fmt.Errorf("reading %s: %w", path, err)
		}
		c.Path = path
		break
	}
	for i, f := range c.SnapshotFolders {
		c.SnapshotFolders[i] = Expand(home, f)
	}
	if c.Restic != "" {
		c.Restic = Expand(home, c.Restic)
	}
	return c, nil
}

// winVar matches a Windows-style variable like %USERPROFILE%.
var winVar = regexp.MustCompile(`%([A-Za-z_][A-Za-z0-9_]*)%`)

// Expand turns "~" into your home folder and fills in variables written
// as $NAME, ${NAME} or %NAME%, like %USERPROFILE% or $HOME.
func Expand(home, p string) string {
	p = strings.TrimSpace(p)
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		p = filepath.Join(home, filepath.FromSlash(p[2:]))
	}
	p = winVar.ReplaceAllStringFunc(p, func(m string) string {
		if v, ok := os.LookupEnv(m[1 : len(m)-1]); ok {
			return v
		}
		return m
	})
	return os.ExpandEnv(p)
}

// SkipsApp reports whether an app is listed under skip_apps.
func (c Config) SkipsApp(source, id string) bool {
	for _, entry := range c.SkipApps {
		if entry[source] == id {
			return true
		}
	}
	return false
}

// HomeRelative turns a path from the config ("~/Projects/notes", or a full
// path inside your home folder) into one relative to home. reprise only
// saves things inside your home folder for now.
func HomeRelative(home, p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "~" {
		return ".", nil
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Clean(filepath.FromSlash(p[2:])), nil
	}
	if !filepath.IsAbs(p) {
		return filepath.Clean(filepath.FromSlash(p)), nil
	}
	rel, err := filepath.Rel(home, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is outside your home folder, which reprise doesn't support yet", p)
	}
	return rel, nil
}
