package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rz1-labs/reprise/internal/manifest"
)

// folderList collects every --to value, so --to can be given more than once.
// The flag package accepts any type with String and Set methods.
type folderList []string

func (f *folderList) String() string { return strings.Join(*f, ", ") }

func (f *folderList) Set(value string) error {
	*f = append(*f, value)
	return nil
}

// runCapture handles "reprise capture ...". args is everything after "capture".
//
// For now it only saves reprise.yaml with the machine's basic details, as a
// plain file. Apps, settings and files come in the next pieces, and later the
// whole snapshot moves into an encrypted restic repository (spec section 3).
func runCapture(args []string) error {
	flags := flag.NewFlagSet("capture", flag.ContinueOnError)
	var to folderList
	flags.Var(&to, "to", "folder to save the snapshot in (can be given more than once)")
	machine := flags.String("machine", "", "name for this machine (default: the computer's name)")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil // the user asked for help, and the flag package already printed it
		}
		return err
	}
	if len(to) == 0 {
		return errors.New(`capture needs a folder to save to, for example: reprise capture --to E:\reprise`)
	}

	name := *machine
	if name == "" {
		hostname, err := os.Hostname()
		if err != nil {
			return fmt.Errorf("reading the computer's name: %w", err)
		}
		name = strings.ToLower(hostname)
	}

	for _, folder := range to {
		// "C:Temp" (no slash after the colon) means "Temp inside whatever folder
		// you're in on drive C", which is almost never what anyone wants. This
		// usually happens when a shell like Git Bash strips the backslashes.
		if filepath.VolumeName(folder) != "" && !filepath.IsAbs(folder) {
			return fmt.Errorf("%q isn't a full path. If you're using Git Bash, put the path in quotes or use forward slashes, like \"C:/Temp/reprise\"", folder)
		}
	}

	m := manifest.New(name)
	for _, folder := range to {
		path := filepath.Join(folder, "machines", name, "reprise.yaml")
		if err := m.Save(path); err != nil {
			return fmt.Errorf("saving to %s: %w", folder, err)
		}
		fmt.Println("Saved", path)
	}
	return nil
}
