package config

import (
	"os"
	"path/filepath"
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
