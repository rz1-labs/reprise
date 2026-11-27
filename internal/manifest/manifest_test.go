package manifest

// Test files end in _test.go. "go test ./..." finds every function whose
// name starts with Test and runs it. t.Fatalf stops the test and fails it.

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndParseRoundTrip(t *testing.T) {
	dark := "0x0"
	m := New("test-laptop")
	m.Apps = []App{{Source: "winget", ID: "Git.Git"}}
	m.ManualInstalls = []string{"Some App"}
	m.Settings = []Setting{{Name: "dark_mode", Value: &dark}, {Name: "unset_one", Value: nil}}
	m.Dotfiles = []string{".gitconfig"}
	m.PersonalFiles = []string{"Documents"}

	path := filepath.Join(t.TempDir(), "machines", "test-laptop", "reprise.yaml")
	if err := m.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading back: %v", err)
	}
	got, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if got.Machine != "test-laptop" || got.Reprise != FormatVersion {
		t.Errorf("machine/version = %q/%d", got.Machine, got.Reprise)
	}
	if len(got.Apps) != 1 || got.Apps[0].ID != "Git.Git" {
		t.Errorf("apps = %+v", got.Apps)
	}
	if got.Settings[0].Value == nil || *got.Settings[0].Value != "0x0" {
		t.Errorf("dark_mode lost its value: %+v", got.Settings[0])
	}
	if got.Settings[1].Value != nil {
		t.Errorf("unset setting should stay nil, got %q", *got.Settings[1].Value)
	}
	if !got.CapturedAt.Equal(m.CapturedAt) {
		t.Errorf("captured_at = %v, want %v", got.CapturedAt, m.CapturedAt)
	}
}

func TestParseRejectsNewerFormat(t *testing.T) {
	_, err := Parse([]byte("reprise: 99\nmachine: x\n"))
	if err == nil {
		t.Fatal("expected an error for a newer format")
	}
}

func TestOSName(t *testing.T) {
	cases := map[string]string{"darwin": "macos", "windows": "windows", "linux": "linux"}
	for goos, want := range cases {
		if got := OSName(goos); got != want {
			t.Errorf("OSName(%q) = %q, want %q", goos, got, want)
		}
	}
}
