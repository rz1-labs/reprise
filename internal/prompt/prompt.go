// Package prompt asks the person running reprise questions in the terminal.
package prompt

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/term"
)

// in reads what the person types. It's shared, so answers typed ahead
// (or piped in by a script) are read in order.
var in = bufio.NewReader(os.Stdin)

// ErrNotInteractive means a question had to be asked, but nobody is at the
// terminal to answer it (for example, reprise is running in a script).
var ErrNotInteractive = errors.New("reprise needs an answer, but isn't running in an interactive terminal")

// Interactive reports whether someone can answer questions.
func Interactive() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

// ShowsProgress reports whether the output is a terminal, where a
// percentage can be updated in place.
func ShowsProgress() bool { return term.IsTerminal(int(os.Stdout.Fd())) }

func readLine() (string, error) {
	line, err := in.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// Password asks for a passphrase without showing what's typed.
func Password(question string) (string, error) {
	fmt.Print(question)
	if Interactive() {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		return string(b), err
	}
	return readLine()
}

// Confirm asks a yes/no question. Anything but "y" or "yes" means no.
func Confirm(question string) (bool, error) {
	if !Interactive() {
		return false, ErrNotInteractive
	}
	fmt.Print(question + " [y/N] ")
	answer, err := readLine()
	if err != nil {
		return false, err
	}
	answer = strings.ToLower(answer)
	return answer == "y" || answer == "yes", nil
}

// Choose shows a numbered list and returns the index of the chosen option.
func Choose(question string, options []string) (int, error) {
	if !Interactive() {
		return 0, ErrNotInteractive
	}
	fmt.Println(question)
	for i, o := range options {
		fmt.Printf("  %d) %s\n", i+1, o)
	}
	for {
		fmt.Printf("Pick 1-%d: ", len(options))
		answer, err := readLine()
		if err != nil {
			return 0, err
		}
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(options) {
			return n - 1, nil
		}
	}
}
