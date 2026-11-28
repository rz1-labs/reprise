// reprise saves your computer's setup and brings it back on a fresh install.
//
// Every Go file starts by saying which package it belongs to.
// "main" is special: it's the package that becomes a program you can run.
package main

import (
	"errors"
	"fmt"
	"os"
)

// version is the reprise version. Release builds can set it with
// go build -ldflags "-X main.version=1.0.0".
var version = "dev"

// usage is a constant: a value that never changes while the program runs.
// The backticks let a string span several lines.
const usage = `reprise saves your setup and brings it back on a fresh install.

Usage:
  reprise capture [--machine <name>]
        Save this machine's apps, settings, dotfiles and personal files.
  reprise restore [--machine <name>] [--snapshot <id or date>] [--dry-run]
        Rebuild a saved setup on this machine.
  reprise list                       Show the machines and snapshots stored.
  reprise show                       Show what one snapshot contains.
  reprise prune --keep-last <n>      Delete all but the newest n snapshots.
  reprise version                    Show the reprise version.

Snapshot folders come from snapshot_folders in your config file,
~/.reprise/reprise.config.yaml or reprise.config.yaml next to reprise.
To use another folder just this once, add --to <folder> to capture,
or --from <folder> to the other commands.

Run "reprise <command> -h" for all of a command's options.
Set REPRISE_PASSWORD to give the passphrase without being asked.
`

// commands maps each command name to the function that handles it.
// A map is Go's dictionary type: keys (here, strings) to values (functions).
var commands = map[string]func([]string) error{
	"capture": runCapture,
	"restore": runRestore,
	"list":    runList,
	"show":    runShow,
	"prune":   runPrune,
}

// main is where every Go program starts running.
func main() {
	os.Exit(runMain(os.Args[1:]))
}

// runMain runs one command and returns the exit code. It's separate from
// main so tests can call it without the program exiting.
func runMain(args []string) int {
	if len(args) == 0 {
		fmt.Print(usage)
		return 1
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return 0
	case "version", "--version":
		fmt.Println("reprise", version)
		return 0
	}
	cmd, ok := commands[args[0]]
	if !ok {
		// %q prints the value in quotes, so typos are easy to spot.
		fmt.Fprintf(os.Stderr, "Unknown command %q\n\n%s", args[0], usage)
		return 1
	}
	if err := cmd(args[1:]); err != nil && !errors.Is(err, errHelp) {
		fmt.Fprintln(os.Stderr, "Error:", err) // errors go to stderr, normal output to stdout
		return 1
	}
	return 0
}
