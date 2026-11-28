package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/rz1-labs/reprise/internal/apps"
	"github.com/rz1-labs/reprise/internal/config"
	"github.com/rz1-labs/reprise/internal/diskfree"
	"github.com/rz1-labs/reprise/internal/files"
	"github.com/rz1-labs/reprise/internal/manifest"
	"github.com/rz1-labs/reprise/internal/restic"
	"github.com/rz1-labs/reprise/settings"
)

// lowSpace is when capture warns that a target folder is getting full.
const lowSpace = 5 << 30 // 5 GB

// folderList collects every --to value, so --to can be given more than once.
// The flag package accepts any type with String and Set methods.
type folderList []string

func (f *folderList) String() string { return strings.Join(*f, ", ") }

func (f *folderList) Set(value string) error {
	*f = append(*f, value)
	return nil
}

// skips holds the --skip-... flags shared by capture and restore.
type skips struct{ apps, settings, dotfiles, personal bool }

func (s *skips) register(flags *flag.FlagSet) {
	flags.BoolVar(&s.apps, "skip-apps", false, "leave out apps")
	flags.BoolVar(&s.settings, "skip-settings", false, "leave out system settings")
	flags.BoolVar(&s.dotfiles, "skip-dotfiles", false, "leave out dotfiles and app configs")
	flags.BoolVar(&s.personal, "skip-personal", false, "leave out personal files (Documents, Pictures and so on)")
}

// runCapture handles "reprise capture ...". args is everything after "capture".
func runCapture(args []string) error {
	flags := flag.NewFlagSet("capture", flag.ContinueOnError)
	var to folderList
	var skip skips
	flags.Var(&to, "to", "folder to save the snapshot in; can be given more than once (default: snapshot_folders in your config)")
	machine := flags.String("machine", "", "name for this machine (default: the computer's name)")
	skip.register(flags)
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	cfg, home, err := loadConfig()
	if err != nil {
		return err
	}
	if len(to) == 0 {
		// No --to: use the config file's snapshot_folders, skipping any
		// that aren't there right now, like an unplugged USB drive.
		for _, folder := range cfg.SnapshotFolders {
			if driveMissing(folder) {
				fmt.Printf("Skipping %s: its drive isn't connected.\n", folder)
				continue
			}
			to = append(to, folder)
		}
	}
	if len(to) == 0 {
		return errors.New(`capture needs a folder to save to. Add --to, for example: reprise capture --to E:\reprise, or set snapshot_folders in your config file`)
	}
	for i, folder := range to {
		abs, err := absFolder(folder)
		if err != nil {
			return err
		}
		to[i] = abs
	}

	name := *machine
	if name == "" {
		var err error
		if name, err = thisMachine(); err != nil {
			return err
		}
	}

	// Ask for the passphrase first, so the rest can run unattended.
	isNew := false
	for _, folder := range to {
		if _, err := os.Stat(filepath.Join(repoPath(folder, name), "config")); err != nil {
			isNew = true
		}
	}
	pass, err := passphrase(isNew)
	if err != nil {
		return err
	}
	bin, err := restic.Find(cfg.Restic)
	if err != nil {
		return err
	}

	fmt.Printf("Capturing %s\n", name)
	m, paths, warnings := collect(name, home, cfg, skip)

	if err := m.Save(filepath.Join(home, manifestPath)); err != nil {
		return fmt.Errorf("saving the manifest: %w", err)
	}

	excludes := append([]string{filepath.Join(home, ".reprise", "restore-*")}, files.DefaultExcludes...)
	for _, s := range cfg.SkipPaths {
		if rel, err := config.HomeRelative(home, s); err == nil {
			excludes = append(excludes, filepath.Join(home, rel))
		}
	}

	saved := 0
	for _, folder := range to {
		repo := restic.Repo{Bin: bin, Path: repoPath(folder, name), Password: pass}
		if !repo.Exists() {
			if err := repo.Init(); err != nil {
				warnings = append(warnings, fmt.Sprintf("couldn't create a snapshot folder in %s: %v", folder, err))
				continue
			}
		} else if err := repo.CheckPassword(); err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", folder, err))
			continue
		}
		p := newProgress("Saving to " + folder)
		id, err := repo.Backup(home, paths, excludes, name, p.update)
		if err != nil && !errors.Is(err, restic.ErrPartial) {
			fmt.Println()
			warnings = append(warnings, fmt.Sprintf("saving to %s failed: %v", folder, err))
			continue
		}
		p.done()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", folder, err))
		}
		saved++
		fmt.Printf("  Snapshot %s saved in %s\n", id[:8], machineDir(folder, name))
		if free, err := diskfree.Free(folder); err == nil && free < lowSpace {
			warnings = append(warnings, fmt.Sprintf("%s has only %s free. Run \"reprise prune\" to remove old snapshots", folder, humanBytes(free)))
		}
	}

	fmt.Println()
	fmt.Printf("Captured %s, %s, %s and %s.\n",
		plural(len(m.Apps), "app"), plural(len(m.Settings), "setting"),
		plural(len(m.Dotfiles), "dotfile"), plural(len(m.PersonalFiles), "personal folder"))
	if len(m.ManualInstalls) > 0 {
		fmt.Printf("%s can't be reinstalled automatically, and will be listed after a restore.\n", plural(len(m.ManualInstalls), "app"))
	}
	for _, w := range warnings {
		fmt.Println("Warning:", w)
	}
	if saved == 0 {
		return errors.New("the snapshot wasn't saved anywhere")
	}
	return nil
}

// collect looks around this computer and fills in the manifest. It also
// returns the paths (relative to home) to save, and any warnings.
func collect(name, home string, cfg config.Config, skip skips) (manifest.Manifest, []string, []string) {
	m := manifest.New(name)
	m.OSVersion = osVersion()
	var warnings []string

	if !skip.apps {
		for _, inst := range apps.ForOS(runtime.GOOS, system) {
			if !inst.Available() {
				continue
			}
			list, manual, err := inst.List()
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("couldn't read apps from %s: %v", inst.Name(), err))
				continue
			}
			kept := 0
			for _, a := range list {
				if !cfg.SkipsApp(a.Source, a.ID) {
					m.Apps = append(m.Apps, a)
					kept++
				}
			}
			m.ManualInstalls = append(m.ManualInstalls, manual...)
			fmt.Printf("  Apps from %s: %d\n", inst.Name(), kept)
		}
	}

	if !skip.settings {
		if ok, why := settings.Supported(runtime.GOOS, system); !ok {
			warnings = append(warnings, "settings weren't saved: "+why)
		} else {
			known, err := settings.Known(runtime.GOOS)
			if err != nil {
				warnings = append(warnings, err.Error())
			}
			store := &settings.Store{R: system}
			for _, st := range known {
				v, err := store.Read(st)
				if err != nil {
					continue // not available on this computer, like a touchpad setting on a desktop
				}
				m.Settings = append(m.Settings, manifest.Setting{Name: st.Name, Value: v})
			}
			fmt.Printf("  Settings: %d\n", len(m.Settings))
		}
	}

	var skipRel []string
	for _, s := range cfg.SkipPaths {
		rel, err := config.HomeRelative(home, s)
		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		skipRel = append(skipRel, rel)
	}
	if !skip.dotfiles {
		m.Dotfiles = files.Dotfiles(runtime.GOOS, home, skipRel)
		fmt.Printf("  Dotfiles and app configs: %d\n", len(m.Dotfiles))
	}
	if !skip.personal {
		m.PersonalFiles = files.Personal(runtime.GOOS, home, skipRel)
		var extra []string
		for _, e := range cfg.ExtraPaths {
			rel, err := config.HomeRelative(home, e)
			if err != nil {
				warnings = append(warnings, err.Error())
				continue
			}
			extra = append(extra, rel)
		}
		m.PersonalFiles = append(m.PersonalFiles, files.Extra(home, extra, skipRel)...)
		fmt.Printf("  Personal folders: %d\n", len(m.PersonalFiles))
	}

	paths := []string{manifestPath}
	if _, err := os.Stat(filepath.Join(home, config.File)); err == nil {
		paths = append(paths, config.File)
	}
	paths = append(paths, m.Dotfiles...)
	paths = append(paths, m.PersonalFiles...)
	return m, paths, warnings
}

// driveMissing reports whether folder is on a drive, like E:, that isn't
// connected. Folders without a drive letter are never "missing" here.
func driveMissing(folder string) bool {
	vol := filepath.VolumeName(folder)
	if vol == "" {
		return false
	}
	_, err := os.Stat(vol + string(filepath.Separator))
	return err != nil
}
