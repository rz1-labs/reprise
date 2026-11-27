package files

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestDotfilesAndPersonalOnlyExisting(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, ".gitconfig"), "x")
	write(t, filepath.Join(home, ".ssh", "id_ed25519"), "key")
	write(t, filepath.Join(home, "Documents", "a.txt"), "a")
	write(t, filepath.Join(home, "Downloads", "big.iso"), "b")

	if got := Dotfiles("linux", home, nil); !reflect.DeepEqual(got, []string{".gitconfig", ".ssh"}) {
		t.Errorf("Dotfiles = %q", got)
	}
	if got := Personal("linux", home, []string{"Downloads"}); !reflect.DeepEqual(got, []string{"Documents"}) {
		t.Errorf("Personal with Downloads skipped = %q", got)
	}
}

func TestSkipped(t *testing.T) {
	skip := []string{"Downloads", filepath.Join("Documents", "old")}
	for rel, want := range map[string]bool{
		"Downloads":                                true,
		filepath.Join("Downloads", "x"):            true,
		"DownloadsArchive":                         false,
		filepath.Join("Documents", "old", "a.txt"): true,
		"Documents":                                false,
	} {
		if got := Skipped(rel, skip); got != want {
			t.Errorf("Skipped(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestMerge(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, ".gitconfig"), "old")
	write(t, filepath.Join(home, "Documents", "same.txt"), "same")

	staging := t.TempDir()
	write(t, filepath.Join(staging, ".gitconfig"), "new")
	write(t, filepath.Join(staging, "Documents", "same.txt"), "same")
	write(t, filepath.Join(staging, "Documents", "new.txt"), "fresh")
	write(t, filepath.Join(staging, ".reprise", "reprise.yaml"), "manifest")

	res, err := Merge(staging, home, map[string]bool{filepath.Join(".reprise", "reprise.yaml"): true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 1 || res.Replaced != 1 || res.Unchanged != 1 || len(res.Failed) != 0 {
		t.Fatalf("result = %+v", res)
	}
	if read(t, filepath.Join(home, ".gitconfig")) != "new" {
		t.Error(".gitconfig wasn't replaced")
	}
	if read(t, filepath.Join(home, ".gitconfig"+BackupSuffix)) != "old" {
		t.Error("the old .gitconfig wasn't kept as a backup")
	}
	if read(t, filepath.Join(home, "Documents", "new.txt")) != "fresh" {
		t.Error("new.txt wasn't added")
	}
	if _, err := os.Stat(filepath.Join(home, ".reprise", "reprise.yaml")); err == nil {
		t.Error("a skipped file was restored")
	}
}

func TestMergeTwiceChangesNothing(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "a.txt"), "v1")

	for round := 1; round <= 2; round++ {
		staging := t.TempDir()
		write(t, filepath.Join(staging, "a.txt"), "v2")
		res, err := Merge(staging, home, nil)
		if err != nil {
			t.Fatal(err)
		}
		if round == 2 && (res.Replaced != 0 || res.Unchanged != 1) {
			t.Errorf("second run should change nothing: %+v", res)
		}
	}
	backups, _ := filepath.Glob(filepath.Join(home, "a.txt"+BackupSuffix+"*"))
	if len(backups) != 1 {
		t.Errorf("expected exactly one backup, got %q", backups)
	}
}

func TestFreeNameNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "x"+BackupSuffix)
	write(t, base, "1")
	write(t, base+".1", "2")
	if got := freeName(base); !strings.HasSuffix(got, BackupSuffix+".2") {
		t.Errorf("freeName = %q", got)
	}
}
