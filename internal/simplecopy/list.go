// Package simplecopy is the simple, no-encryption way to back up: it copies
// a list of files and folders into a backup folder as plain files, and
// copies them back again. Nothing is compressed, encrypted or packed, so
// you can open the backup folder and see your files as they are.
package simplecopy

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rz1-labs/reprise/internal/config"
)

// List is what a list file says: which paths to copy, and optionally
// where the backup folder is.
type List struct {
	// Destination is the backup folder. It can only be set in a YAML list;
	// a .txt list holds paths only, so you give the folder with --to/--from.
	Destination string `yaml:"destination"`

	// Paths are the files and folders to copy, as full paths.
	Paths []string `yaml:"paths"`

	// Exclude names files and folders to leave out wherever they appear
	// inside the paths, like node_modules or *.tmp. It can only be set in a
	// YAML list. See Excluded for how names are matched.
	Exclude []string `yaml:"exclude"`
}

// ReadList reads a list file. A file ending in .yaml or .yml is read as
// YAML, anything else as plain text with one path per line.
//
// Paths can start with ~ (your home folder) and use variables like
// %USERPROFILE% or $HOME. After that they must be full paths, like
// C:\Users\you\Documents, so there's never any doubt what gets copied.
func ReadList(path, home string) (List, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return List{}, err
	}

	var l List
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml":
		if err := yaml.Unmarshal(data, &l); err != nil {
			return List{}, fmt.Errorf("reading %s: %w", path, err)
		}
	default:
		l.Paths = readTextLines(data)
	}

	// Expand ~ and variables, and check every path is a full path.
	if l.Destination != "" {
		l.Destination = config.Expand(home, l.Destination)
	}
	var paths []string
	for _, p := range l.Paths {
		p = config.Expand(home, p)
		if p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			return List{}, fmt.Errorf("%s: %q isn't a full path. Write it like C:\\Users\\you\\Documents or ~/Documents", path, p)
		}
		paths = append(paths, filepath.Clean(p))
	}
	l.Paths = paths

	// Check the exclude patterns now, so a typo like "[abc" is reported
	// before anything is copied instead of quietly matching nothing.
	var exclude []string
	for _, e := range l.Exclude {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if strings.ContainsAny(e, `/\`) {
			return List{}, fmt.Errorf("%s: exclude %q should be just a name, like node_modules or *.tmp, not a path", path, e)
		}
		if _, err := filepath.Match(e, ""); err != nil {
			return List{}, fmt.Errorf("%s: exclude %q isn't a valid pattern: %w", path, e, err)
		}
		exclude = append(exclude, e)
	}
	l.Exclude = exclude
	return l, nil
}

// Excluded reports whether a file or folder called name matches one of the
// patterns. A pattern is a plain name (node_modules) or uses * and ? as
// wildcards (*.tmp). On Windows, where file names ignore case, so does
// the match.
func Excluded(name string, patterns []string) bool {
	if runtime.GOOS == "windows" {
		name = strings.ToLower(name)
	}
	for _, p := range patterns {
		if runtime.GOOS == "windows" {
			p = strings.ToLower(p)
		}
		if ok, _ := filepath.Match(p, name); ok {
			return true
		}
	}
	return false
}

// readTextLines returns the non-empty lines of a text file, leaving out
// lines that start with # so you can write comments.
func readTextLines(data []byte) []string {
	var lines []string
	// A Scanner reads input piece by piece; by default one line at a time.
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// Notepad can put an invisible "byte order mark" at the very start
		// of a file. Trim it so the first path isn't mangled.
		line = strings.TrimPrefix(line, "\uFEFF")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

// StoredPath returns where src is kept inside the backup folder. The
// backup mirrors the full path, with the drive letter as a folder:
//
//	C:\Users\you\Documents  ->  <backup>\C\Users\you\Documents
//	/home/you/Documents     ->  <backup>/home/you/Documents
//
// That way two folders with the same name in different places never clash,
// and restore knows exactly where each one came from.
func StoredPath(backup, src string) string {
	vol := filepath.VolumeName(src)         // "C:" on Windows, "" elsewhere
	rest := src[len(vol):]                  // the part after the drive
	vol = strings.TrimSuffix(vol, ":")      // "C:" becomes "C"
	vol = strings.TrimLeft(vol, `\/`)       // network paths: "\\server\share" becomes "server\share"
	return filepath.Join(backup, vol, rest) // Join adds the right slashes
}
