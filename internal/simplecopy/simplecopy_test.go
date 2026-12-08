package simplecopy

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// write makes a file with some text in it, creating folders as needed.
// t.Helper() makes a failure point at the test that called write.
func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// read returns a file's text, or fails the test.
func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestReadListText(t *testing.T) {
	home := t.TempDir() // a fresh empty folder, deleted after the test
	list := filepath.Join(home, "paths.txt")
	write(t, list, "\uFEFF# my list\n\n~/Documents\n  ~/notes.txt  \n")

	l, err := ReadList(list, home)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(home, "Documents"), filepath.Join(home, "notes.txt")}
	if len(l.Paths) != 2 || l.Paths[0] != want[0] || l.Paths[1] != want[1] {
		t.Errorf("got %q, want %q", l.Paths, want)
	}
}

func TestReadListYAML(t *testing.T) {
	home := t.TempDir()
	list := filepath.Join(home, "paths.yaml")
	write(t, list, "destination: ~/backup\npaths:\n  - ~/Documents\n")

	l, err := ReadList(list, home)
	if err != nil {
		t.Fatal(err)
	}
	if l.Destination != filepath.Join(home, "backup") {
		t.Errorf("destination is %q", l.Destination)
	}
	if len(l.Paths) != 1 || l.Paths[0] != filepath.Join(home, "Documents") {
		t.Errorf("paths are %q", l.Paths)
	}
}

func TestReadListRefusesRelativePaths(t *testing.T) {
	home := t.TempDir()
	list := filepath.Join(home, "paths.txt")
	write(t, list, "Documents\n")
	if _, err := ReadList(list, home); err == nil {
		t.Error("expected an error for a path that isn't a full path")
	}
}

func TestStoredPath(t *testing.T) {
	// A "table-driven" test: a list of cases checked by one loop.
	cases := []struct{ src, want string }{
		{`C:\Users\me\Documents`, `D:\backup\C\Users\me\Documents`},
		{`\\server\share\files`, `D:\backup\server\share\files`},
	}
	if runtime.GOOS != "windows" {
		cases = []struct{ src, want string }{
			{"/home/me/Documents", "/backup/home/me/Documents"},
		}
	}
	backup := `D:\backup`
	if runtime.GOOS != "windows" {
		backup = "/backup"
	}
	for _, c := range cases {
		if got := StoredPath(backup, c.src); got != c.want {
			t.Errorf("StoredPath(%q) = %q, want %q", c.src, got, c.want)
		}
	}
}

func TestBackupAndRestore(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "home", "Documents")
	notes := filepath.Join(root, "home", "notes.txt")
	write(t, filepath.Join(docs, "a.txt"), "a")
	write(t, filepath.Join(docs, "sub", "b.txt"), "b")
	write(t, notes, "notes")
	missing := filepath.Join(root, "home", "gone")
	backup := filepath.Join(root, "backup")
	paths := []string{docs, notes, missing}

	// First backup copies everything.
	r := Backup(paths, backup, Options{})
	if r.Copied != 3 || len(r.Failed) != 0 || len(r.Missing) != 1 {
		t.Fatalf("first backup: %+v", r)
	}
	if got := read(t, filepath.Join(StoredPath(backup, docs), "sub", "b.txt")); got != "b" {
		t.Errorf("backup of b.txt holds %q", got)
	}

	// A second backup skips files that haven't changed.
	r = Backup(paths, backup, Options{})
	if r.Copied != 0 || r.Unchanged != 3 {
		t.Errorf("second backup: %+v", r)
	}

	// Lose the originals, then restore them.
	if err := os.RemoveAll(filepath.Join(root, "home")); err != nil {
		t.Fatal(err)
	}
	r = Restore(paths, backup, Options{})
	if r.Copied != 3 || len(r.Failed) != 0 {
		t.Fatalf("restore: %+v", r)
	}
	if got := read(t, filepath.Join(docs, "sub", "b.txt")); got != "b" {
		t.Errorf("restored b.txt holds %q", got)
	}
	if got := read(t, notes); got != "notes" {
		t.Errorf("restored notes.txt holds %q", got)
	}
}

func TestDryRunCopiesNothing(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	write(t, filepath.Join(src, "a.txt"), "a")
	backup := filepath.Join(root, "backup")

	r := Backup([]string{src}, backup, Options{DryRun: true})
	if r.Copied != 1 {
		t.Errorf("dry run counted %d files, want 1", r.Copied)
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Error("dry run created the backup folder")
	}
}

func TestBackupInsideSourceIsSkipped(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a.txt"), "a")
	backup := filepath.Join(root, "backup") // the backup is inside what we copy

	r := Backup([]string{root}, backup, Options{})
	if r.Copied != 1 || len(r.Failed) != 0 {
		t.Errorf("got %+v, want just a.txt copied", r)
	}
}

func TestReadListExclude(t *testing.T) {
	home := t.TempDir()
	list := filepath.Join(home, "paths.yaml")
	write(t, list, "paths:\n  - ~/Documents\nexclude:\n  - node_modules\n  - \"*.tmp\"\n  - \"\"\n")

	l, err := ReadList(list, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Exclude) != 2 || l.Exclude[0] != "node_modules" || l.Exclude[1] != "*.tmp" {
		t.Errorf("exclude is %q", l.Exclude)
	}
}

func TestReadListRefusesBadExclude(t *testing.T) {
	for _, bad := range []string{"src/node_modules", "\"[abc\""} {
		home := t.TempDir()
		list := filepath.Join(home, "paths.yaml")
		write(t, list, "paths:\n  - ~/Documents\nexclude:\n  - "+bad+"\n")
		if _, err := ReadList(list, home); err == nil {
			t.Errorf("expected an error for exclude %s", bad)
		}
	}
}

func TestBackupSkipsExcluded(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "Projects")
	write(t, filepath.Join(src, "app", "main.go"), "code")
	write(t, filepath.Join(src, "app", "node_modules", "dep", "index.js"), "dep")
	write(t, filepath.Join(src, "app", "notes.tmp"), "scratch")
	backup := filepath.Join(root, "backup")

	r := Backup([]string{src}, backup, Options{Exclude: []string{"node_modules", "*.tmp"}})
	if r.Copied != 1 || r.Excluded != 2 || len(r.Failed) != 0 {
		t.Errorf("got %+v, want main.go copied and 2 left out", r)
	}
	stored := StoredPath(backup, src)
	if read(t, filepath.Join(stored, "app", "main.go")) != "code" {
		t.Error("main.go wasn't copied")
	}
	for _, gone := range []string{"node_modules", "notes.tmp"} {
		if _, err := os.Stat(filepath.Join(stored, "app", gone)); !os.IsNotExist(err) {
			t.Errorf("%s was copied", gone)
		}
	}
}

func TestBackupCopiesListedPathEvenIfExcluded(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "node_modules")
	write(t, filepath.Join(src, "a.js"), "a")

	r := Backup([]string{src}, filepath.Join(root, "backup"), Options{Exclude: []string{"node_modules"}})
	if r.Copied != 1 || r.Excluded != 0 {
		t.Errorf("got %+v, want the listed folder copied", r)
	}
}
