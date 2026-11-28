package main

// The helper commands: list, show and prune.

import (
	"errors"
	"flag"
	"fmt"

	"github.com/rz1-labs/reprise/internal/prompt"
)

// runList handles "reprise list": every machine and its snapshots.
func runList(args []string) error {
	flags := flag.NewFlagSet("list", flag.ContinueOnError)
	from := flags.String("from", "", "folder the snapshots are in")
	machine := flags.String("machine", "", "only show this machine")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if *from == "" {
		return errors.New("list needs --from <folder>")
	}
	var err error
	if *from, err = absFolder(*from); err != nil {
		return err
	}
	names, err := machines(*from)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		fmt.Println("No snapshots in", *from)
		return nil
	}
	for _, name := range names {
		if *machine != "" && name != *machine {
			continue
		}
		repo, err := openRepo(*from, name)
		if err != nil {
			fmt.Printf("%s: %v\n", name, err)
			continue
		}
		snaps, err := repo.Snapshots()
		if err != nil {
			return err
		}
		fmt.Printf("%s (%s)\n", name, plural(len(snaps), "snapshot"))
		for i := len(snaps) - 1; i >= 0; i-- { // newest first
			fmt.Printf("  %s  %s\n", snaps[i].ShortID, snaps[i].Time.Local().Format("2006-01-02 15:04"))
		}
	}
	return nil
}

// runShow handles "reprise show": what one snapshot contains.
func runShow(args []string) error {
	flags := flag.NewFlagSet("show", flag.ContinueOnError)
	from := flags.String("from", "", "folder the snapshots are in")
	machine := flags.String("machine", "", "whose snapshot to show")
	snapshot := flags.String("snapshot", "", "which snapshot, by ID or date (default: the newest)")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if *from == "" {
		return errors.New("show needs --from <folder>")
	}
	var err error
	if *from, err = absFolder(*from); err != nil {
		return err
	}
	name, err := pickMachine(*from, *machine, true) // showing changes nothing, so no need to confirm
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
	data, err := m.Marshal()
	if err != nil {
		return err
	}
	fmt.Printf("Snapshot %s of %s, taken %s\n\n", snap.ShortID, name, snap.Time.Local().Format("2 Jan 2006 15:04"))
	fmt.Print(string(data))
	return nil
}

// runPrune handles "reprise prune": delete all but the newest snapshots.
func runPrune(args []string) error {
	flags := flag.NewFlagSet("prune", flag.ContinueOnError)
	from := flags.String("from", "", "folder the snapshots are in")
	machine := flags.String("machine", "", "whose snapshots to prune")
	keep := flags.Int("keep-last", 0, "how many of the newest snapshots to keep")
	yes := flags.Bool("yes", false, "don't ask for confirmation")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if *from == "" || *keep < 1 {
		return errors.New("prune needs --from <folder> and --keep-last <number of snapshots to keep, 1 or more>")
	}
	var err error
	if *from, err = absFolder(*from); err != nil {
		return err
	}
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
	remove := len(snaps) - *keep
	if remove <= 0 {
		fmt.Printf("%s has %s, so there's nothing to remove.\n", name, plural(len(snaps), "snapshot"))
		return nil
	}
	if !*yes {
		ok, err := prompt.Confirm(fmt.Sprintf("This permanently deletes the oldest %s of %s's %d. Continue?", plural(remove, "snapshot"), name, len(snaps)))
		if errors.Is(err, prompt.ErrNotInteractive) {
			return errors.New("pass --yes to confirm deleting snapshots")
		}
		if err != nil || !ok {
			return errors.New("stopped: nothing was deleted")
		}
	}
	p := newProgress("Removing old snapshots")
	if err := repo.Forget(*keep); err != nil {
		fmt.Println()
		return err
	}
	p.done()
	fmt.Printf("Removed %s. %d kept.\n", plural(remove, "snapshot"), *keep)
	return nil
}
