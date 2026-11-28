package restic

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// findForTest returns a restic program, or skips the test if none is
// available and it can't be downloaded (for example, with no internet).
func findForTest(t *testing.T) string {
	t.Helper()
	bin, err := Find("")
	if err != nil {
		t.Skipf("restic not available: %v", err)
	}
	return bin
}

func TestBackupDumpRestore(t *testing.T) {
	bin := findForTest(t)
	home := t.TempDir()
	write(t, filepath.Join(home, "Documents", "notes.txt"), "hello")
	write(t, filepath.Join(home, ".gitconfig"), "[user]\n")

	repo := Repo{Bin: bin, Path: filepath.Join(t.TempDir(), "repo"), Password: "test-pass"}
	if repo.Exists() {
		t.Fatal("repo shouldn't exist yet")
	}
	if err := repo.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	id, err := repo.Backup(home, []string{"Documents", ".gitconfig"}, nil, "test-machine", nil)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	snaps, err := repo.Snapshots()
	if err != nil || len(snaps) != 1 || snaps[0].ID != id || snaps[0].Hostname != "test-machine" {
		t.Fatalf("Snapshots = %+v, %v", snaps, err)
	}

	got, err := repo.Dump(id, "/.gitconfig")
	if err != nil || string(got) != "[user]\n" {
		t.Fatalf("Dump = %q, %v", got, err)
	}

	nodes, err := repo.Ls(id)
	if err != nil || len(nodes) < 3 {
		t.Fatalf("Ls = %+v, %v", nodes, err)
	}

	out := t.TempDir()
	if err := repo.Restore(id, out, nil); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(out, "Documents", "notes.txt"))
	if err != nil || string(data) != "hello" {
		t.Fatalf("restored file = %q, %v", data, err)
	}

	wrong := repo
	wrong.Password = "nope"
	if err := wrong.CheckPassword(); err == nil {
		t.Fatal("wrong password should fail")
	}
	if err := repo.CheckPassword(); err != nil {
		t.Fatalf("right password failed: %v", err)
	}

	if _, err := repo.Backup(home, []string{"Documents"}, nil, "test-machine", nil); err != nil && !errors.Is(err, ErrPartial) {
		t.Fatalf("second Backup: %v", err)
	}
	if err := repo.Forget(1); err != nil {
		t.Fatalf("Forget: %v", err)
	}
	snaps, _ = repo.Snapshots()
	if len(snaps) != 1 {
		t.Fatalf("after Forget(1) there are %d snapshots", len(snaps))
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// With a preferred path that has no restic yet, Find copies restic there,
// like onto a USB drive, and uses that copy from then on.
func TestFindCopiesToPreferredPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("PATH lookup needs a .exe on Windows")
	}
	src := filepath.Join(t.TempDir(), "restic")
	if err := os.WriteFile(src, []byte("pretend restic"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REPRISE_RESTIC", "")
	t.Setenv("PATH", filepath.Dir(src))
	t.Setenv("XDG_CACHE_HOME", t.TempDir()) // so no cached copy is found
	t.Setenv("LocalAppData", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	usb := filepath.Join(t.TempDir(), "tools", "restic")
	got, err := Find(usb)
	if err != nil || got != usb {
		t.Fatalf("Find = %q, %v; want %q", got, err, usb)
	}
	data, err := os.ReadFile(usb)
	if err != nil || string(data) != "pretend restic" {
		t.Errorf("copy = %q, %v", data, err)
	}
	if _, err := os.Stat(usb + ".part"); err == nil {
		t.Error("temporary .part file left behind")
	}
}
