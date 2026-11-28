package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/rz1-labs/reprise/internal/apps"
	"github.com/rz1-labs/reprise/internal/files"
	"github.com/rz1-labs/reprise/internal/manifest"
	"github.com/rz1-labs/reprise/internal/restic"
	"github.com/rz1-labs/reprise/settings"
)

// summary collects what restore did, to print at the end.
type summary struct {
	installed, alreadyInstalled int
	failedApps                  []string
	files                       files.Result
	settingsChanged             int
	failedSettings              []string
}

// runRestore handles "reprise restore ...".
func runRestore(args []string) error {
	flags := flag.NewFlagSet("restore", flag.ContinueOnError)
	var skip skips
	from := flags.String("from", "", "folder the snapshots are in")
	machine := flags.String("machine", "", "whose snapshots to use (default: asks if it isn't clear)")
	snapshot := flags.String("snapshot", "", "an older snapshot to use, by ID or date like 2026-11-01 (default: the newest)")
	dryRun := flags.Bool("dry-run", false, "show what would change, and change nothing")
	yes := flags.Bool("yes", false, "don't ask for confirmation")
	skip.register(flags)
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if *from == "" {
		return errors.New(`restore needs to know where the snapshots are, for example: reprise restore --from E:\reprise`)
	}
	var err error
	if *from, err = absFolder(*from); err != nil {
		return err
	}

	// 1. Pick the machine and snapshot, and check it's for this OS.
	name, err := pickMachine(*from, *machine, *yes)
	if err != nil {
		return err
	}
	repo, err := openRepo(*from, name)
	if err != nil {
		return err
	}
	snaps, err := repo.Snapshots()
	if err != nil {
		return err
	}
	snap, err := pickSnapshot(snaps, *snapshot)
	if err != nil {
		return err
	}
	m, err := loadManifest(repo, snap)
	if err != nil {
		return err
	}
	here := manifest.OSName(runtime.GOOS)
	if m.OS != here {
		return fmt.Errorf("this snapshot was taken on %s, so it can't be restored on %s", m.OS, here)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	fmt.Printf("Restoring %s from %s (snapshot %s)\n", name, snap.Time.Local().Format("2 Jan 2006 15:04"), snap.ShortID)

	if *dryRun {
		return planRestore(repo, snap, m, home, skip)
	}

	var sum summary
	if !skip.apps {
		installApps(m, &sum)
	}
	if !skip.dotfiles || !skip.personal {
		if err := restoreFiles(repo, snap, m, home, skip, &sum); err != nil {
			return err
		}
	}
	if !skip.settings {
		applySettings(m, &sum)
	}
	printSummary(m, sum, skip)
	if len(sum.failedApps)+len(sum.files.Failed)+len(sum.failedSettings) > 0 {
		return errors.New("restore finished, but some steps failed (listed above). Running it again is safe")
	}
	return nil
}

// installApps installs each app that isn't installed yet, one at a time.
func installApps(m manifest.Manifest, sum *summary) {
	if len(m.Apps) == 0 {
		return
	}
	fmt.Println("\nApps")
	installers := apps.ForOS(runtime.GOOS, system)

	// On a fresh Mac, install Homebrew first if the snapshot needs it.
	if runtime.GOOS == "darwin" {
		for _, inst := range installers {
			if b, ok := inst.(*apps.Brew); ok && !b.Available() && needs(m, "brew", "brew-cask") {
				fmt.Println("  Installing Homebrew first. It may ask for your password.")
				if err := b.Bootstrap(); err != nil {
					sum.failedApps = append(sum.failedApps, "Homebrew: "+err.Error())
				}
			}
		}
	}

	// Ask each installer once what's already there.
	installed := map[string]map[string]bool{}
	for _, inst := range installers {
		if !inst.Available() {
			continue
		}
		have, err := inst.Installed()
		if err != nil {
			fmt.Printf("  Couldn't check what %s has installed: %v\n", inst.Name(), err)
			continue
		}
		for source, ids := range have {
			installed[source] = ids
		}
	}

	total := len(m.Apps)
	for i, app := range m.Apps {
		step := fmt.Sprintf("  [%d/%d]", i+1, total)
		if installed[app.Source][app.ID] {
			sum.alreadyInstalled++
			fmt.Printf("%s %s is already installed\n", step, app.ID)
			continue
		}
		inst := apps.ForSource(installers, app.Source)
		if inst == nil || !inst.Available() {
			sum.failedApps = append(sum.failedApps, fmt.Sprintf("%s: %s isn't available on this computer", app.ID, app.Source))
			fmt.Printf("%s %s skipped: %s isn't available\n", step, app.ID, app.Source)
			continue
		}
		fmt.Printf("%s Installing %s...\n", step, app.ID)
		if err := inst.Install(app); err != nil {
			sum.failedApps = append(sum.failedApps, fmt.Sprintf("%s: %v", app.ID, err))
			fmt.Printf("%s %s failed: %v\n", step, app.ID, err)
			continue
		}
		sum.installed++
	}
}

func needs(m manifest.Manifest, sources ...string) bool {
	for _, a := range m.Apps {
		for _, s := range sources {
			if a.Source == s {
				return true
			}
		}
	}
	return false
}

// restoreFiles unpacks the snapshot into a temporary folder inside your
// home folder, then moves each file into place (see files.Merge).
func restoreFiles(repo restic.Repo, snap restic.Snapshot, m manifest.Manifest, home string, skip skips, sum *summary) error {
	fmt.Println("\nFiles")
	staging := filepath.Join(home, ".reprise", "restore-"+time.Now().Format("20060102-150405"))
	defer os.RemoveAll(staging) // tidy up the temporary folder, whatever happens

	p := newProgress("Unpacking the snapshot")
	if err := repo.Restore(snap.ID, staging, p.update); err != nil {
		fmt.Println()
		return err
	}
	p.done()

	leaveOut := map[string]bool{manifestPath: true}
	if skip.dotfiles {
		for _, d := range m.Dotfiles {
			leaveOut[d] = true
		}
	}
	if skip.personal {
		for _, d := range m.PersonalFiles {
			leaveOut[d] = true
		}
	}
	res, err := files.Merge(staging, home, leaveOut)
	sum.files = res
	if err != nil {
		return fmt.Errorf("putting files back: %w", err)
	}
	fmt.Printf("  %d added, %d replaced (old copies kept), %d already up to date\n", res.Added, res.Replaced, res.Unchanged)
	return nil
}

// applySettings writes each saved setting that differs from now.
func applySettings(m manifest.Manifest, sum *summary) {
	if len(m.Settings) == 0 {
		return
	}
	fmt.Println("\nSettings")
	if ok, why := settings.Supported(runtime.GOOS, system); !ok {
		fmt.Println("  Skipped:", why)
		return
	}
	known, err := settings.Known(runtime.GOOS)
	if err != nil {
		sum.failedSettings = append(sum.failedSettings, err.Error())
		return
	}
	byName := map[string]settings.Setting{}
	for _, st := range known {
		byName[st.Name] = st
	}
	store := &settings.Store{R: system}
	for _, saved := range m.Settings {
		st, ok := byName[saved.Name]
		if !ok {
			continue // no longer on the known list
		}
		current, err := store.Read(st)
		if err == nil && settings.Same(st, current, saved.Value) {
			continue
		}
		if err := store.Write(st, saved.Value); err != nil {
			sum.failedSettings = append(sum.failedSettings, fmt.Sprintf("%s: %v", st.Description, err))
			continue
		}
		sum.settingsChanged++
		fmt.Printf("  %s: %s -> %s\n", st.Description, settings.Show(st, current), settings.Show(st, saved.Value))
	}
	store.Finish()
	if sum.settingsChanged == 0 {
		fmt.Println("  Already up to date")
	}
}

// planRestore prints what a restore would do, without changing anything.
func planRestore(repo restic.Repo, snap restic.Snapshot, m manifest.Manifest, home string, skip skips) error {
	fmt.Println("\nDry run: nothing will be changed.")

	if !skip.apps && len(m.Apps) > 0 {
		installers := apps.ForOS(runtime.GOOS, system)
		installed := map[string]map[string]bool{}
		for _, inst := range installers {
			if inst.Available() {
				if have, err := inst.Installed(); err == nil {
					for s, ids := range have {
						installed[s] = ids
					}
				}
			}
		}
		var toInstall []string
		for _, a := range m.Apps {
			if !installed[a.Source][a.ID] {
				toInstall = append(toInstall, a.ID)
			}
		}
		fmt.Printf("\nApps: %d to install, %d already installed\n", len(toInstall), len(m.Apps)-len(toInstall))
		for _, id := range toInstall {
			fmt.Println("  install", id)
		}
	}

	if !skip.dotfiles || !skip.personal {
		nodes, err := repo.Ls(snap.ID)
		if err != nil {
			return err
		}
		var fresh, exists int
		for _, n := range nodes {
			rel := filepath.FromSlash(n.Path[1:])
			if n.Type == "dir" || rel == manifestPath {
				continue
			}
			if skip.dotfiles && files.Skipped(rel, m.Dotfiles) || skip.personal && files.Skipped(rel, m.PersonalFiles) {
				continue
			}
			if _, err := os.Lstat(filepath.Join(home, rel)); err == nil {
				exists++
			} else {
				fresh++
			}
		}
		fmt.Printf("\nFiles: %d new, %d that already exist (replaced only if different, keeping the old copy)\n", fresh, exists)
	}

	if !skip.settings && len(m.Settings) > 0 {
		fmt.Println("\nSettings that would change:")
		changes := 0
		if ok, why := settings.Supported(runtime.GOOS, system); !ok {
			fmt.Println("  Skipped:", why)
		} else if known, err := settings.Known(runtime.GOOS); err == nil {
			store := &settings.Store{R: system}
			for _, st := range known {
				for _, saved := range m.Settings {
					if saved.Name != st.Name {
						continue
					}
					current, err := store.Read(st)
					if err == nil && settings.Same(st, current, saved.Value) {
						continue
					}
					changes++
					fmt.Printf("  %s: %s -> %s\n", st.Description, settings.Show(st, current), settings.Show(st, saved.Value))
				}
			}
		}
		if changes == 0 {
			fmt.Println("  none")
		}
	}

	if len(m.ManualInstalls) > 0 {
		fmt.Println("\nTo install yourself afterwards:")
		for _, a := range m.ManualInstalls {
			fmt.Println("  -", a)
		}
	}
	return nil
}

func printSummary(m manifest.Manifest, sum summary, skip skips) {
	fmt.Println("\nSummary")
	if !skip.apps && len(m.Apps) > 0 {
		fmt.Printf("  Apps: %d installed, %d were already there, %d failed\n", sum.installed, sum.alreadyInstalled, len(sum.failedApps))
	}
	if !skip.dotfiles || !skip.personal {
		fmt.Printf("  Files: %d added, %d replaced, %d already up to date\n", sum.files.Added, sum.files.Replaced, sum.files.Unchanged)
	}
	if !skip.settings && len(m.Settings) > 0 {
		fmt.Printf("  Settings: %d changed\n", sum.settingsChanged)
	}

	problems := append(append(append([]string{}, sum.failedApps...), sum.files.Failed...), sum.failedSettings...)
	if len(problems) > 0 {
		fmt.Println("\nThese didn't work:")
		for _, p := range problems {
			fmt.Println("  -", p)
		}
	}
	if len(sum.files.Backups) > 0 {
		fmt.Printf("\n%s replaced; the old versions were kept with %q added to their names.\n", plural(len(sum.files.Backups), "file was"), files.BackupSuffix)
	}
	if len(m.ManualInstalls) > 0 {
		fmt.Println("\nTo install yourself (reprise can't install these):")
		for _, a := range m.ManualInstalls {
			fmt.Println("  -", a)
		}
	}
	fmt.Println("\nreprise can't bring back sign-ins, licences or passwords saved by the OS.")
	fmt.Println("Sign in to your apps again, and sign out and back in to see every setting change.")
}
