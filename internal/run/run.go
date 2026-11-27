// Package run starts other programs, like winget, brew or reg.
//
// Everything that runs a program goes through the Runner interface. An
// interface in Go is a list of methods: any type that has those methods
// "satisfies" it. That lets tests swap in a Fake runner that returns
// canned output, so we can test winget parsing on a Linux machine.
package run

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Runner runs programs.
type Runner interface {
	// Output runs a program and returns what it printed.
	Output(name string, args ...string) (stdout, stderr []byte, err error)
	// Interactive runs a program connected to the terminal, so it can show
	// progress or ask for a password (like sudo does).
	Interactive(name string, args ...string) error
	// Has reports whether a program is installed and can be found.
	Has(name string) bool
}

// System is the real Runner, which starts real programs.
type System struct{}

func (System) Output(name string, args ...string) ([]byte, []byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

func (System) Interactive(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func (System) Has(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// AsAdmin returns the command with "sudo" in front on Linux and macOS,
// unless we're already running as the administrator (root).
func AsAdmin(name string, args ...string) (string, []string) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return name, args
	}
	return "sudo", append([]string{name}, args...)
}

// Result is a canned answer for the Fake runner.
type Result struct {
	Stdout, Stderr string
	Err            error
}

// Fake is a Runner for tests. Results maps a full command line, like
// "brew leaves --installed-on-request", to what that command should return.
type Fake struct {
	Results  map[string]Result
	Programs map[string]bool // programs that Has reports as installed
	Calls    []string        // every command that was run, in order
}

func (f *Fake) record(name string, args []string) Result {
	line := strings.TrimSpace(name + " " + strings.Join(args, " "))
	f.Calls = append(f.Calls, line)
	if r, ok := f.Results[line]; ok {
		return r
	}
	return Result{Err: fmt.Errorf("fake: no result for %q", line)}
}

func (f *Fake) Output(name string, args ...string) ([]byte, []byte, error) {
	r := f.record(name, args)
	return []byte(r.Stdout), []byte(r.Stderr), r.Err
}

func (f *Fake) Interactive(name string, args ...string) error {
	return f.record(name, args).Err
}

func (f *Fake) Has(name string) bool { return f.Programs[name] }
