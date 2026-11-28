package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoadAndSkips(t *testing.T) {
	home := t.TempDir()
	if c, err := Load(home); err != nil || len(c.SkipPaths) != 0 {
		t.Fatalf("missing config should be empty: %+v, %v", c, err)
	}
	os.MkdirAll(filepath.Join(home, ".reprise"), 0o755)
	os.WriteFile(filepath.Join(home, File), []byte("extra_paths:\n  - ~/Projects/notes\nskip_paths:\n  - ~/Downloads\nskip_apps:\n  - winget: Some.App\n"), 0o644)
	c, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if !c.SkipsApp("winget", "Some.App") || c.SkipsApp("winget", "Git.Git") {
		t.Errorf("SkipsApp wrong: %+v", c.SkipApps)
	}
	if len(c.ExtraPaths) != 1 || len(c.SkipPaths) != 1 {
		t.Errorf("config = %+v", c)
	}
}

func TestHomeRelative(t *testing.T) {
	home := filepath.Join(t.TempDir(), "me")
	cases := map[string]string{
		"~/Projects/notes":                    filepath.Join("Projects", "notes"),
		filepath.Join(home, "Documents", "a"): filepath.Join("Documents", "a"),
		"Music":                               "Music",
	}
	for in, want := range cases {
		got, err := HomeRelative(home, in)
		if err != nil || got != want {
			t.Errorf("HomeRelative(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := HomeRelative(home, filepath.Join(filepath.Dir(home), "other")); err == nil {
		t.Error("a path outside home should be refused")
	}
}

func TestExpand(t *testing.T) {
	home := filepath.Join(t.TempDir(), "me")
	t.Setenv("REPRISE_TEST_DRIVE", "/mnt/usb")
	cases := map[string]string{
		"~":                           home,
		"~/OneDrive/reprise":          filepath.Join(home, "OneDrive", "reprise"),
		"%REPRISE_TEST_DRIVE%/backup": "/mnt/usb/backup",
		"$REPRISE_TEST_DRIVE/backup":  "/mnt/usb/backup",
		"%NOT_A_SET_VARIABLE_X%/a":    "%NOT_A_SET_VARIABLE_X%/a",
	}
	if runtime.GOOS == "windows" {
		cases[`~\OneDrive`] = filepath.Join(home, "OneDrive")
	}
	for in, want := range cases {
		if got := Expand(home, in); got != want {
			t.Errorf("Expand(%q) = %q, want %q", in, got, want)
		}
	}
}

// A config next to reprise.exe is used when the home folder has none,
// like on a fresh install with reprise on a USB drive.
func TestLoadBesideExecutable(t *testing.T) {
	home, usb := t.TempDir(), t.TempDir()
	old := executable
	executable = func() (string, error) { return filepath.Join(usb, "reprise.exe"), nil }
	defer func() { executable = old }()

	os.WriteFile(filepath.Join(usb, "reprise.config.yaml"), []byte("snapshot_folders:\n  - ~/snaps\nrestic: ~/tools/restic.exe\n"), 0o644)
	c, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if c.Path != filepath.Join(usb, "reprise.config.yaml") {
		t.Errorf("Path = %q", c.Path)
	}
	if len(c.SnapshotFolders) != 1 || c.SnapshotFolders[0] != filepath.Join(home, "snaps") {
		t.Errorf("SnapshotFolders = %q", c.SnapshotFolders)
	}
	if c.Restic != filepath.Join(home, "tools", "restic.exe") {
		t.Errorf("Restic = %q", c.Restic)
	}

	// The home folder's config wins when both exist.
	os.MkdirAll(filepath.Join(home, ".reprise"), 0o755)
	os.WriteFile(filepath.Join(home, File), []byte("restic: /from/home\n"), 0o644)
	if c, _ := Load(home); c.Restic != "/from/home" {
		t.Errorf("home config should win, got Restic = %q", c.Restic)
	}
}
