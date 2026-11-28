package main

// Helpers shared by several commands.

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/rz1-labs/reprise/internal/config"
	"github.com/rz1-labs/reprise/internal/manifest"
	"github.com/rz1-labs/reprise/internal/prompt"
	"github.com/rz1-labs/reprise/internal/restic"
	"github.com/rz1-labs/reprise/internal/run"
)

// system runs other programs. Tests replace it with a run.Fake.
var system run.Runner = run.System{}

// manifestPath is where the manifest sits, relative to home, and inside
// each snapshot.
var manifestPath = filepath.Join(".reprise", "reprise.yaml")

// parseFlags parses a command's flags. It returns errHelp when the person
// asked for help, which the caller treats as success.
func parseFlags(flags *flag.FlagSet, args []string) error {
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return errHelp
	}
	if err == nil && flags.NArg() > 0 {
		return fmt.Errorf("unexpected %q; run \"reprise %s -h\" for help", flags.Arg(0), flags.Name())
	}
	return err
}

var errHelp = errors.New("help shown")

// absFolder checks a folder given on the command line and returns its full
// path. It refuses drive-relative Windows paths like "C:Temp": those mean
// "Temp inside whatever folder you're in on drive C", which usually happens
// when a shell like Git Bash strips the backslashes.
func absFolder(folder string) (string, error) {
	if filepath.VolumeName(folder) != "" && !filepath.IsAbs(folder) {
		return "", fmt.Errorf("%q isn't a full path. If you're using Git Bash, put the path in quotes or use forward slashes, like \"C:/Temp/reprise\"", folder)
	}
	return filepath.Abs(folder)
}

// loadConfig reads reprise.config.yaml (see the config package for where
// it's looked for) and returns it with your home folder.
func loadConfig() (config.Config, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return config.Config{}, "", err
	}
	cfg, err := config.Load(home)
	return cfg, home, err
}

// findRestic finds restic. It prefers a restic sitting next to the reprise
// program, and puts one there if it can, so a USB drive with reprise on it
// also carries restic, for a restore without internet.
func findRestic() (string, error) {
	return restic.Find(besideReprise())
}

// besideReprise returns where restic would sit next to the reprise program,
// or "" when reprise is running from a temporary folder, as it does with
// "go run" and "go test", where a copy would just be thrown away.
func besideReprise() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	if strings.Contains(dir, "go-build") {
		return ""
	}
	if tmp, err := filepath.EvalSymlinks(os.TempDir()); err == nil && strings.HasPrefix(strings.ToLower(dir), strings.ToLower(tmp)) {
		return ""
	}
	name := "restic"
	if runtime.GOOS == "windows" {
		name = "restic.exe"
	}
	return filepath.Join(dir, name)
}

// fromFolder works out which folder to read snapshots from. A --from
// folder wins. Otherwise it's the first of the config file's
// snapshot_folders that has snapshots in it, so if your USB drive isn't
// plugged in, reprise falls back to the next folder, like a OneDrive copy.
func fromFolder(command, given string) (string, error) {
	if given != "" {
		return absFolder(given)
	}
	cfg, _, err := loadConfig()
	if err != nil {
		return "", err
	}
	if len(cfg.SnapshotFolders) == 0 {
		return "", fmt.Errorf(`%s needs to know where the snapshots are. Set snapshot_folders in ~/.reprise/reprise.config.yaml (or in reprise.config.yaml next to reprise), or add --from <folder>`, command)
	}
	for _, folder := range cfg.SnapshotFolders {
		abs, err := absFolder(folder)
		if err != nil {
			return "", fmt.Errorf("snapshot_folders in %s: %w", cfg.Path, err)
		}
		if names, err := machines(abs); err == nil && len(names) > 0 {
			fmt.Printf("Using snapshots in %s\n", abs)
			return abs, nil
		}
	}
	return "", fmt.Errorf("none of the snapshot_folders in %s has snapshots in it: %s. Is the drive plugged in?", cfg.Path, strings.Join(cfg.SnapshotFolders, ", "))
}

func machineDir(folder, machine string) string { return filepath.Join(folder, "machines", machine) }

func repoPath(folder, machine string) string {
	return filepath.Join(machineDir(folder, machine), "repo")
}

// machines lists the machine names that have snapshots in folder.
func machines(folder string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(folder, "machines"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if _, err := os.Stat(filepath.Join(repoPath(folder, e.Name()), "config")); err == nil {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// thisMachine is this computer's name, lowercased, used when --machine isn't given.
func thisMachine() (string, error) {
	h, err := os.Hostname()
	if err != nil {
		return "", fmt.Errorf("reading the computer's name: %w", err)
	}
	return strings.ToLower(h), nil
}

// pickMachine decides whose snapshots to use, as the spec describes:
// the --machine name if given; this computer's name if it has snapshots;
// otherwise the one machine in the folder (after confirming), or a list.
func pickMachine(folder, given string, yes bool) (string, error) {
	names, err := machines(folder)
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", fmt.Errorf("no snapshots found in %s", folder)
	}
	if given != "" {
		for _, n := range names {
			if n == given {
				return n, nil
			}
		}
		return "", fmt.Errorf("no snapshots for %q in %s. Machines there: %s", given, folder, strings.Join(names, ", "))
	}
	if me, err := thisMachine(); err == nil {
		for _, n := range names {
			if n == me {
				return n, nil
			}
		}
	}
	if len(names) == 1 {
		if yes {
			return names[0], nil
		}
		ok, err := prompt.Confirm(fmt.Sprintf("There are no snapshots for this computer's name. Use %s's snapshots?", names[0]))
		if errors.Is(err, prompt.ErrNotInteractive) {
			return "", fmt.Errorf("found snapshots for %s; pass --machine %s to use them", names[0], names[0])
		}
		if err != nil || !ok {
			return "", errors.New("stopped: no machine chosen")
		}
		return names[0], nil
	}
	i, err := prompt.Choose("Which machine's snapshots should be used?", names)
	if errors.Is(err, prompt.ErrNotInteractive) {
		return "", fmt.Errorf("several machines have snapshots (%s); pass --machine to pick one", strings.Join(names, ", "))
	}
	if err != nil {
		return "", err
	}
	return names[i], nil
}

// pickSnapshot finds the snapshot to use: the newest, or the one --snapshot
// names, either by ID (or the start of one) or by date (the newest one
// taken on or before that day).
func pickSnapshot(snaps []restic.Snapshot, want string) (restic.Snapshot, error) {
	if len(snaps) == 0 {
		return restic.Snapshot{}, errors.New("there are no snapshots yet")
	}
	sort.Slice(snaps, func(i, j int) bool { return snaps[i].Time.Before(snaps[j].Time) })
	if want == "" || want == "latest" {
		return snaps[len(snaps)-1], nil
	}
	if day, err := time.ParseInLocation("2006-01-02", want, time.Local); err == nil {
		end := day.AddDate(0, 0, 1)
		for i := len(snaps) - 1; i >= 0; i-- {
			if snaps[i].Time.Before(end) {
				return snaps[i], nil
			}
		}
		return restic.Snapshot{}, fmt.Errorf("no snapshot from %s or earlier", want)
	}
	for _, s := range snaps {
		if strings.HasPrefix(s.ID, want) {
			return s, nil
		}
	}
	return restic.Snapshot{}, fmt.Errorf("no snapshot matches %q; run \"reprise list\" to see them", want)
}

// passphrase gets the passphrase from REPRISE_PASSWORD, or asks for it.
// For a brand new snapshot folder it asks twice and explains the stakes.
func passphrase(isNew bool) (string, error) {
	if p := os.Getenv("REPRISE_PASSWORD"); p != "" {
		return p, nil
	}
	if !prompt.Interactive() {
		return "", errors.New("set REPRISE_PASSWORD, or run reprise in a terminal so it can ask for the passphrase")
	}
	if !isNew {
		return prompt.Password("Passphrase: ")
	}
	fmt.Println("Choose a passphrase. It encrypts everything reprise saves.")
	fmt.Println("If you lose it, your snapshots can't be opened by anyone, including you.")
	for {
		p, err := prompt.Password("New passphrase: ")
		if err != nil {
			return "", err
		}
		if len(p) < 8 {
			fmt.Println("Please use at least 8 characters.")
			continue
		}
		again, err := prompt.Password("Type it again: ")
		if err != nil {
			return "", err
		}
		if p == again {
			return p, nil
		}
		fmt.Println("Those didn't match. Let's try again.")
	}
}

// openRepo finds restic, gets the passphrase and checks that it works.
func openRepo(folder, machine string) (restic.Repo, error) {
	pass, err := passphrase(false)
	if err != nil {
		return restic.Repo{}, err
	}
	bin, err := findRestic()
	if err != nil {
		return restic.Repo{}, err
	}
	repo := restic.Repo{Bin: bin, Path: repoPath(folder, machine), Password: pass}
	return repo, repo.CheckPassword()
}

// loadManifest reads reprise.yaml out of a snapshot.
func loadManifest(repo restic.Repo, snap restic.Snapshot) (manifest.Manifest, error) {
	data, err := repo.Dump(snap.ID, "/"+filepath.ToSlash(manifestPath))
	if err != nil {
		return manifest.Manifest{}, fmt.Errorf("reading the snapshot's manifest: %w", err)
	}
	return manifest.Parse(data)
}

// progress prints a percentage on one line, updating it in place. When the
// output isn't a terminal (say, it's saved to a log file), it only prints
// the start and the end.
type progress struct {
	label string
	last  int
	live  bool
}

func newProgress(label string) *progress {
	fmt.Printf("  %s...", label)
	return &progress{label: label, last: -1, live: prompt.ShowsProgress()}
}

func (p *progress) update(fraction float64) {
	pct := int(fraction * 100)
	if p.live && (pct >= p.last+5 || pct == 100) {
		p.last = pct
		fmt.Printf("\r  %s... %d%%", p.label, pct)
	}
}

func (p *progress) done() {
	if p.live {
		fmt.Printf("\r  %s... done   \n", p.label)
	} else {
		fmt.Println(" done")
	}
}

// osVersion describes this OS version, like "11" or "14.5", for the manifest.
func osVersion() string {
	switch runtime.GOOS {
	case "windows":
		out, _, err := system.Output("cmd", "/c", "ver")
		if err == nil {
			return strings.TrimSpace(string(out))
		}
	case "darwin":
		out, _, err := system.Output("sw_vers", "-productVersion")
		if err == nil {
			return strings.TrimSpace(string(out))
		}
	case "linux":
		data, err := os.ReadFile("/etc/os-release")
		if err == nil {
			for _, l := range strings.Split(string(data), "\n") {
				if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
					return strings.Trim(v, `"`)
				}
			}
		}
	}
	return ""
}

// humanBytes turns 1536 into "1.5 KB".
func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// plural returns "1 app" or "3 apps".
func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
