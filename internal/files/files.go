// Package files decides which dotfiles and personal folders to save, and
// puts restored files back into your home folder safely.
package files

import (
	"os"
	"path/filepath"
	"strings"
)

// commonDotfiles are saved on every OS, if they exist. Paths are relative
// to your home folder and always use forward slashes here.
var commonDotfiles = []string{
	".gitconfig", ".gitignore_global", ".config/git",
	".ssh",
	".bashrc", ".bash_profile", ".bash_aliases", ".profile",
	".zshrc", ".zprofile", ".zshenv", ".config/fish",
	".vimrc", ".config/nvim", ".tmux.conf",
	".config/starship.toml", ".wezterm.lua", ".config/wezterm",
	".npmrc", ".config/gh/config.yml",
}

var osDotfiles = map[string][]string{
	"windows": {
		"AppData/Roaming/Code/User/settings.json",
		"AppData/Roaming/Code/User/keybindings.json",
		"AppData/Roaming/Code/User/snippets",
		"AppData/Local/Packages/Microsoft.WindowsTerminal_8wekyb3d8bbwe/LocalState/settings.json",
	},
	"darwin": {
		"Library/Application Support/Code/User/settings.json",
		"Library/Application Support/Code/User/keybindings.json",
		"Library/Application Support/Code/User/snippets",
		".config/alacritty", ".config/kitty",
	},
	"linux": {
		".config/Code/User/settings.json",
		".config/Code/User/keybindings.json",
		".config/Code/User/snippets",
		".config/alacritty", ".config/kitty",
	},
}

// Personal folders saved by default. Downloads can be skipped in the config.
var personalFolders = map[string][]string{
	"windows": {"Desktop", "Documents", "Pictures", "Music", "Videos", "Downloads"},
	"darwin":  {"Desktop", "Documents", "Pictures", "Music", "Movies", "Downloads"},
	"linux":   {"Desktop", "Documents", "Pictures", "Music", "Videos", "Downloads"},
}

// DefaultExcludes are never saved: build folders and system clutter.
var DefaultExcludes = []string{"node_modules", ".DS_Store", "Thumbs.db", "desktop.ini"}

// Dotfiles returns the known dotfiles for an OS that exist in home.
func Dotfiles(goos, home string, skip []string) []string {
	return existing(home, append(append([]string{}, commonDotfiles...), osDotfiles[goos]...), skip)
}

// Personal returns the personal folders for an OS that exist in home.
func Personal(goos, home string, skip []string) []string {
	return existing(home, personalFolders[goos], skip)
}

// Extra returns the extra paths from the config that exist in home.
func Extra(home string, extra, skip []string) []string {
	return existing(home, extra, skip)
}

// existing keeps the paths that exist and aren't skipped, in the OS's own
// path style (backslashes on Windows).
func existing(home string, paths, skip []string) []string {
	var out []string
	for _, p := range paths {
		rel := filepath.FromSlash(p)
		if Skipped(rel, skip) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(home, rel)); err == nil {
			out = append(out, rel)
		}
	}
	return out
}

// Skipped reports whether rel is one of the skip paths or inside one.
func Skipped(rel string, skip []string) bool {
	for _, s := range skip {
		s = filepath.Clean(s)
		if rel == s || strings.HasPrefix(rel, s+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
