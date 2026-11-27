// Every Go file starts by saying which package it belongs to.
// "main" is special: it's the package that becomes a program you can run.
package main

// import lists the other packages this file uses.
// Both of these come with Go itself:
//   fmt prints text, os gives us the command-line arguments and exit codes.
import (
	"fmt"
	"os"
)

// usage is a constant: a value that never changes while the program runs.
// The backticks let a string span several lines.
const usage = `reprise saves your setup and brings it back on a fresh install.

Usage:
  reprise capture --to <folder> [--machine <name>]    Save this machine's setup
  reprise restore                                     Rebuild a saved setup on this machine
`

// main is where every Go program starts running.
func main() {
	// os.Args holds the words typed on the command line.
	// os.Args[0] is the program itself, so the command is os.Args[1].
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(1) // a non-zero exit code tells the terminal something went wrong
	}

	// switch picks one branch based on the command that was typed.
	switch os.Args[1] {
	case "capture":
		// os.Args[2:] means "everything after the command", like --to E:\reprise.
		if err := runCapture(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err) // errors go to stderr, normal output to stdout
			os.Exit(1)
		}
	case "restore":
		fmt.Println("restore: not built yet")
	default:
		// %q prints the value in quotes, so typos are easy to spot.
		fmt.Printf("Unknown command %q\n\n", os.Args[1])
		fmt.Print(usage)
		os.Exit(1)
	}
}
