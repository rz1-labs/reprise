// reprise-copy is the simple version of reprise: it copies a list of files
// and folders into a backup folder as plain, unencrypted files, and copies
// them back. It doesn't use restic at all.
//
// Build it with:  go build ./cmd/reprise-copy
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rz1-labs/reprise/internal/prompt"
	"github.com/rz1-labs/reprise/internal/simplecopy"
)

const usage = `reprise-copy copies your files into a backup folder as plain files, and back.

Usage:
  reprise-copy backup  [--list <file>] [--to <folder>] [--dry-run]
        Copy every path in the list into the backup folder.
  reprise-copy restore [--list <file>] [--from <folder>] [--dry-run] [--yes]
        Copy every path back from the backup folder to where it came from.

The list is a .txt file with one full path per line (lines starting with #
are comments), or a .yaml file with "paths:" and, if you like, "destination:"
and "exclude:" (names to leave out wherever they appear, like node_modules).
Without --list, reprise-copy looks for reprise-copy.yaml, reprise-copy.yml
or reprise-copy.txt in the current folder, then next to reprise-copy.

Files that haven't changed since the last backup are skipped. Files you
deleted are not deleted from the backup.
`

// listNames are the list files looked for when --list is left out.
var listNames = []string{"reprise-copy.yaml", "reprise-copy.yml", "reprise-copy.txt"}

func main() {
	os.Exit(runMain(os.Args[1:]))
}

// runMain is separate from main so tests can call it without exiting.
func runMain(args []string) int {
	if len(args) == 0 {
		fmt.Print(usage)
		return 1
	}
	var err error
	switch args[0] {
	case "backup", "restore":
		err = run(args[0], args[1:])
	case "help", "-h", "--help":
		fmt.Print(usage)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q\n\n%s", args[0], usage)
		return 1
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}
	return 0
}

// run handles both commands, which only differ in which way files go.
func run(command string, args []string) error {
	// A FlagSet reads options like --list from the command line. Each
	// flags.String call returns a pointer: a variable that will hold the
	// value once Parse has run. We read it later with *listFile.
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	listFile := flags.String("list", "", "the list of paths, a .txt or .yaml file")
	dryRun := flags.Bool("dry-run", false, "show what would be copied, without copying")
	var folder *string
	var yes *bool
	if command == "backup" {
		folder = flags.String("to", "", "the backup folder (overrides destination in the list)")
	} else {
		folder = flags.String("from", "", "the backup folder (overrides destination in the list)")
		yes = flags.Bool("yes", false, "don't ask before overwriting files")
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected %q; run \"reprise-copy %s -h\" for help", flags.Arg(0), command)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if *listFile == "" {
		if *listFile, err = findList(); err != nil {
			return err
		}
	}
	list, err := simplecopy.ReadList(*listFile, home)
	if err != nil {
		return err
	}
	if len(list.Paths) == 0 {
		return fmt.Errorf("%s has no paths in it", *listFile)
	}

	// --to/--from wins over the destination written in the list.
	backup := list.Destination
	if *folder != "" {
		backup = *folder
	}
	if backup == "" {
		return fmt.Errorf("no backup folder: add --to/--from, or \"destination:\" to a YAML list")
	}
	if backup, err = filepath.Abs(backup); err != nil {
		return err
	}

	opt := simplecopy.Options{DryRun: *dryRun, Log: os.Stdout, Exclude: list.Exclude}
	var result simplecopy.Result
	if command == "backup" {
		fmt.Printf("Copying %d paths from %s into %s\n", len(list.Paths), *listFile, backup)
		result = simplecopy.Backup(list.Paths, backup, opt)
	} else {
		if !*dryRun && !*yes {
			ok, err := prompt.Confirm(fmt.Sprintf("Copy %d paths back from %s, overwriting the files there now?", len(list.Paths), backup))
			if errors.Is(err, prompt.ErrNotInteractive) {
				return fmt.Errorf("add --yes to restore without being asked")
			}
			if err != nil {
				return err
			}
			if !ok {
				fmt.Println("Nothing restored.")
				return nil
			}
		}
		fmt.Printf("Copying %d paths back from %s\n", len(list.Paths), backup)
		result = simplecopy.Restore(list.Paths, backup, opt)
	}
	return report(result, *dryRun)
}

// findList looks for a list file in the current folder, then next to the
// reprise-copy program.
func findList() (string, error) {
	dirs := []string{"."}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	for _, dir := range dirs {
		for _, name := range listNames {
			path := filepath.Join(dir, name)
			if _, err := os.Stat(path); err == nil {
				return path, nil
			}
		}
	}
	return "", fmt.Errorf("no list file found: pass --list <file>, or create reprise-copy.txt or reprise-copy.yaml here")
}

// report prints a summary and returns an error if anything failed, so the
// program exits with a non-zero code that scripts can notice.
func report(r simplecopy.Result, dryRun bool) error {
	verb := "Copied"
	if dryRun {
		verb = "Would copy"
	}
	fmt.Printf("%s %d files, %d already up to date.\n", verb, r.Copied, r.Unchanged)
	if r.Excluded > 0 {
		fmt.Printf("Left out %d files and folders matching exclude.\n", r.Excluded)
	}
	for _, m := range r.Missing {
		fmt.Println("Not found, skipped:", m)
	}
	for _, f := range r.Failed {
		fmt.Fprintln(os.Stderr, "Failed:", f)
	}
	if len(r.Failed) > 0 {
		return fmt.Errorf("%d files couldn't be copied", len(r.Failed))
	}
	return nil
}
