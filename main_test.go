package main

// These tests run whole commands, the way you would from a terminal, with
// a pretend home folder. They use the real restic, so they check that
// saving and restoring really works, end to end.

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rz1-labs/reprise/internal/restic"
	"github.com/rz1-labs/reprise/internal/run"
)

// TestMain runs once before all the tests in this package.
func TestMain(m *testing.M) {
	// Find (or download) restic once, before tests change the home folder,
	// so it isn't downloaded again into every pretend home.
	if os.Getenv("REPRISE_RESTIC") == "" {
		bin, err := restic.Find("")
		if err != nil {
			fmt.Println("skipping end-to-end tests: restic isn't available:", err)
			os.Exit(0)
		}
		os.Setenv("REPRISE_RESTIC", bin)
	}
	os.Exit(m.Run())
}

// setHome points the home folder at a new temporary folder.
func setHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows uses this instead of HOME
	return home
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(data)
}

func mustRun(t *testing.T, args ...string) {
	t.Helper()
	if code := runMain(args); code != 0 {
		t.Fatalf("reprise %s exited with %d", strings.Join(args, " "), code)
	}
}

// TestCaptureRestoreRoundTrip is the MVP promise in miniature: capture one
// home folder, restore it into a fresh one, and get the same files back.
func TestCaptureRestoreRoundTrip(t *testing.T) {
	t.Setenv("REPRISE_PASSWORD", "round-trip-pass")
	usb, cloud := t.TempDir(), t.TempDir()

	old := setHome(t)
	writeFile(t, filepath.Join(old, ".gitconfig"), "[user]\n\tname = Test\n")
	writeFile(t, filepath.Join(old, ".ssh", "id_ed25519"), "secret key")
	writeFile(t, filepath.Join(old, "Documents", "notes", "todo.txt"), "buy milk")
	writeFile(t, filepath.Join(old, "Documents", "app", "node_modules", "x.js"), "skip me")
	writeFile(t, filepath.Join(old, "Downloads", "big.iso"), "skip me too")
	writeFile(t, filepath.Join(old, "Projects", "notes", "idea.md"), "extra path")
	writeFile(t, filepath.Join(old, ".reprise", "reprise.config.yaml"),
		"extra_paths:\n  - ~/Projects/notes\nskip_paths:\n  - ~/Downloads\n")

	mustRun(t, "capture", "--to", usb, "--to", cloud, "--machine", "old-laptop", "--skip-apps", "--skip-settings")
	for _, folder := range []string{usb, cloud} {
		if _, err := os.Stat(filepath.Join(repoPath(folder, "old-laptop"), "config")); err != nil {
			t.Fatalf("no snapshot folder in %s: %v", folder, err)
		}
	}

	fresh := setHome(t)
	writeFile(t, filepath.Join(fresh, ".gitconfig"), "fresh install's own config")
	mustRun(t, "restore", "--from", cloud, "--machine", "old-laptop", "--skip-apps", "--skip-settings")

	for rel, want := range map[string]string{
		".gitconfig":                   "[user]\n\tname = Test\n",
		".gitconfig.reprise-backup":    "fresh install's own config",
		".ssh/id_ed25519":              "secret key",
		"Documents/notes/todo.txt":     "buy milk",
		"Projects/notes/idea.md":       "extra path",
		".reprise/reprise.config.yaml": "extra_paths:\n  - ~/Projects/notes\nskip_paths:\n  - ~/Downloads\n",
	} {
		if got := readFile(t, filepath.Join(fresh, filepath.FromSlash(rel))); got != want {
			t.Errorf("%s = %q, want %q", rel, got, want)
		}
	}
	for _, rel := range []string{"Documents/app/node_modules/x.js", "Downloads/big.iso"} {
		if _, err := os.Stat(filepath.Join(fresh, filepath.FromSlash(rel))); err == nil {
			t.Errorf("%s should have been skipped", rel)
		}
	}
	leftovers, _ := filepath.Glob(filepath.Join(fresh, ".reprise", "restore-*"))
	if len(leftovers) > 0 {
		t.Errorf("temporary restore folder left behind: %q", leftovers)
	}

	// Running restore again is safe: nothing new gets backed up or replaced.
	mustRun(t, "restore", "--from", cloud, "--machine", "old-laptop", "--skip-apps", "--skip-settings")
	backups, _ := filepath.Glob(filepath.Join(fresh, ".gitconfig.reprise-backup*"))
	if len(backups) != 1 {
		t.Errorf("second restore made more backups: %q", backups)
	}

	// The other commands work on the same folder.
	mustRun(t, "list", "--from", usb)
	mustRun(t, "show", "--from", usb, "--machine", "old-laptop")
	mustRun(t, "restore", "--from", usb, "--machine", "old-laptop", "--dry-run")
}

func TestPruneKeepsNewest(t *testing.T) {
	t.Setenv("REPRISE_PASSWORD", "prune-pass")
	folder := t.TempDir()
	home := setHome(t)
	for i := 1; i <= 3; i++ {
		writeFile(t, filepath.Join(home, "Documents", "v.txt"), fmt.Sprint(i))
		mustRun(t, "capture", "--to", folder, "--machine", "pc", "--skip-apps", "--skip-settings")
	}
	mustRun(t, "prune", "--from", folder, "--machine", "pc", "--keep-last", "1", "--yes")

	repo, err := openRepo(folder, "pc")
	if err != nil {
		t.Fatal(err)
	}
	snaps, err := repo.Snapshots()
	if err != nil || len(snaps) != 1 {
		t.Fatalf("after prune: %d snapshots, %v", len(snaps), err)
	}

	// The one left is the newest, so restoring it brings back version 3.
	fresh := setHome(t)
	mustRun(t, "restore", "--from", folder, "--machine", "pc", "--skip-apps", "--skip-settings")
	if got := readFile(t, filepath.Join(fresh, "Documents", "v.txt")); got != "3" {
		t.Errorf("restored v.txt = %q, want 3", got)
	}
}

func TestWrongMachineAndNoSnapshots(t *testing.T) {
	t.Setenv("REPRISE_PASSWORD", "x-pass-123")
	setHome(t)
	empty := t.TempDir()
	if code := runMain([]string{"restore", "--from", empty}); code == 0 {
		t.Error("restoring from an empty folder should fail")
	}
	if code := runMain([]string{"capture"}); code == 0 {
		t.Error("capture without --to should fail")
	}
	if code := runMain([]string{"nope"}); code == 0 {
		t.Error("an unknown command should fail")
	}
}

// TestAppsAndSettingsOnLinux runs capture and restore with pretend apt and
// GNOME commands, to check apps get installed and settings get applied.
func TestAppsAndSettingsOnLinux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses Linux installers")
	}
	t.Setenv("REPRISE_PASSWORD", "apps-pass")
	t.Setenv("XDG_CURRENT_DESKTOP", "ubuntu:GNOME")
	folder := t.TempDir()

	getScheme := "gsettings get org.gnome.desktop.interface color-scheme"
	fake := &run.Fake{
		Programs: map[string]bool{"apt-mark": true, "dpkg-query": true, "gsettings": true},
		Results: map[string]run.Result{
			"apt-mark showmanual":                             {Stdout: "git\nripgrep\n"},
			"dpkg-query -W -f=${Package} ${db:Status-Status}": {Stdout: "git installed\n"},
			getScheme: {Stdout: "'prefer-dark'\n"},
		},
	}
	saved := system
	system = fake
	t.Cleanup(func() { system = saved })

	setHome(t)
	mustRun(t, "capture", "--to", folder, "--machine", "linux-box", "--skip-personal")

	// Now pretend we're on a fresh install: light mode, ripgrep missing.
	fake.Results[getScheme] = run.Result{Stdout: "'default'\n"}
	setScheme := "gsettings set org.gnome.desktop.interface color-scheme 'prefer-dark'"
	fake.Results[setScheme] = run.Result{}
	update, updateArgs := run.AsAdmin("apt-get", "update")
	install, installArgs := run.AsAdmin("apt-get", "install", "-y", "ripgrep")
	fake.Results[strings.Join(append([]string{update}, updateArgs...), " ")] = run.Result{}
	installLine := strings.Join(append([]string{install}, installArgs...), " ")
	fake.Results[installLine] = run.Result{}
	fake.Calls = nil

	setHome(t)
	mustRun(t, "restore", "--from", folder, "--machine", "linux-box")

	calls := strings.Join(fake.Calls, "\n")
	if !strings.Contains(calls, installLine) {
		t.Errorf("ripgrep wasn't installed. Calls:\n%s", calls)
	}
	if strings.Contains(calls, "install -y git") {
		t.Errorf("git was already installed but was installed again")
	}
	if !strings.Contains(calls, setScheme) {
		t.Errorf("dark mode wasn't restored. Calls:\n%s", calls)
	}
}

func TestPickSnapshot(t *testing.T) {
	day := func(d, h int) time.Time { return time.Date(2026, 11, d, h, 0, 0, 0, time.Local) }
	snaps := []restic.Snapshot{
		{ID: "bbbb2222", Time: day(10, 9)},
		{ID: "aaaa1111", Time: day(1, 9)},
		{ID: "cccc3333", Time: day(20, 9)},
	}
	for want, expect := range map[string]string{
		"":           "cccc3333", // the newest
		"latest":     "cccc3333",
		"aaaa":       "aaaa1111", // the start of an ID
		"2026-11-10": "bbbb2222", // taken that day
		"2026-11-15": "bbbb2222", // the newest one on or before that day
	} {
		got, err := pickSnapshot(append([]restic.Snapshot{}, snaps...), want)
		if err != nil || got.ID != expect {
			t.Errorf("pickSnapshot(%q) = %s, %v; want %s", want, got.ID, err, expect)
		}
	}
	for _, bad := range []string{"2026-10-01", "zzzz"} {
		if _, err := pickSnapshot(snaps, bad); err == nil {
			t.Errorf("pickSnapshot(%q) should fail", bad)
		}
	}
	if _, err := pickSnapshot(nil, ""); err == nil {
		t.Error("expected an error with no snapshots")
	}
}

// TestSnapshotFoldersFromConfig checks that with snapshot_folders in the
// config file, capture, list and restore work without --to and --from,
// and that restore skips a listed folder that has no snapshots in it.
func TestSnapshotFoldersFromConfig(t *testing.T) {
	t.Setenv("REPRISE_PASSWORD", "config-folders-pass")
	usb := t.TempDir()
	missing := filepath.Join(t.TempDir(), "not-plugged-in")
	cfg := fmt.Sprintf("snapshot_folders:\n  - %q\n  - %q\n", missing, usb)

	old := setHome(t)
	writeFile(t, filepath.Join(old, "Documents", "a.txt"), "from config")
	writeFile(t, filepath.Join(old, ".reprise", "reprise.config.yaml"), cfg)
	mustRun(t, "capture", "--machine", "pc", "--skip-apps", "--skip-settings")

	fresh := setHome(t)
	writeFile(t, filepath.Join(fresh, ".reprise", "reprise.config.yaml"), fmt.Sprintf("snapshot_folders:\n  - %q\n", usb))
	mustRun(t, "list")
	mustRun(t, "restore", "--machine", "pc", "--skip-apps", "--skip-settings")
	if got := readFile(t, filepath.Join(fresh, "Documents", "a.txt")); got != "from config" {
		t.Errorf("a.txt = %q", got)
	}

	// With no config and no --from, restore says what to do instead.
	setHome(t)
	if code := runMain([]string{"restore"}); code == 0 {
		t.Error("restore with nowhere to look should fail")
	}
}
