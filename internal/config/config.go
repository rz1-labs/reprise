// Package config reads the optional reprise.config.yaml file, where you
// tell reprise about extra things to save or things to skip.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// File is where the config lives, relative to your home folder.
// It's saved inside every snapshot too, so it comes back on restore.
var File = filepath.Join(".reprise", "reprise.config.yaml")

// Config is the content of reprise.config.yaml.
type Config struct {
	ExtraPaths []string            `yaml:"extra_paths"`
	SkipPaths  []string            `yaml:"skip_paths"`
	SkipApps   []map[string]string `yaml:"skip_apps"` // like "- winget: Some.App"
}

// Load reads the config from the home folder. A missing file is fine.
func Load(home string) (Config, error) {
	var c Config
	data, err := os.ReadFile(filepath.Join(home, File))
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("reading %s: %w", File, err)
	}
	return c, nil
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
