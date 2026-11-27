// Package restic talks to restic, the program that stores reprise's
// snapshots encrypted and without duplicate data.
//
// reprise runs restic as a separate program and reads its JSON output.
// See https://restic.readthedocs.io for what each restic command does.
package restic

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Tag marks every snapshot reprise makes, so we ignore any others.
const Tag = "reprise"

// Repo is one encrypted restic repository, which is a folder on disk.
type Repo struct {
	Bin      string // path to the restic program
	Path     string // the repository folder
	Password string
}

// Snapshot is one saved snapshot, as restic describes it.
type Snapshot struct {
	ID       string    `json:"id"`
	ShortID  string    `json:"short_id"`
	Time     time.Time `json:"time"`
	Hostname string    `json:"hostname"`
	Paths    []string  `json:"paths"`
}

// Node is one file or folder inside a snapshot.
type Node struct {
	Type string `json:"type"` // "file", "dir" or "symlink"
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Exists reports whether the repository has been created.
func (r Repo) Exists() bool {
	_, err := os.Stat(filepath.Join(r.Path, "config"))
	return err == nil
}

// Init creates a new, empty repository.
func (r Repo) Init() error {
	if err := os.MkdirAll(r.Path, 0o755); err != nil {
		return err
	}
	_, err := r.output("", "init")
	return err
}

// CheckPassword returns an error if the password doesn't open the repository.
func (r Repo) CheckPassword() error {
	_, err := r.output("", "cat", "config")
	if err != nil && strings.Contains(err.Error(), "wrong password") {
		return errors.New("that passphrase doesn't open this snapshot folder")
	}
	return err
}

// Backup saves paths (relative to dir) as a new snapshot and returns its ID.
// progress is called with a number from 0 to 1 as restic works.
func (r Repo) Backup(dir string, paths, excludes []string, host string, progress func(float64)) (string, error) {
	args := []string{"backup", "--json", "--tag", Tag, "--host", host, "--exclude-caches"}
	for _, e := range excludes {
		args = append(args, "--exclude", e)
	}
	args = append(args, "--")
	args = append(args, paths...)

	var id string
	err := r.stream(dir, args, func(msg map[string]any) {
		switch msg["message_type"] {
		case "status":
			if p, ok := msg["percent_done"].(float64); ok && progress != nil {
				progress(p)
			}
		case "summary":
			id, _ = msg["snapshot_id"].(string)
		}
	})
	// Exit code 3 means some files couldn't be read (for example, a file
	// another program has locked). The snapshot is still made.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 3 && id != "" {
		return id, fmt.Errorf("%w: some files couldn't be read and were skipped", ErrPartial)
	}
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", errors.New("restic didn't report a snapshot ID")
	}
	return id, nil
}

// ErrPartial means a backup finished but skipped some unreadable files.
var ErrPartial = errors.New("snapshot saved")

// Snapshots lists reprise's snapshots, oldest first.
func (r Repo) Snapshots() ([]Snapshot, error) {
	out, err := r.output("", "snapshots", "--json", "--tag", Tag)
	if err != nil {
		return nil, err
	}
	var snaps []Snapshot
	if err := json.Unmarshal(out, &snaps); err != nil {
		return nil, fmt.Errorf("reading restic's snapshot list: %w", err)
	}
	return snaps, nil
}

// Dump returns the contents of one file inside a snapshot.
func (r Repo) Dump(id, file string) ([]byte, error) {
	return r.output("", "dump", id, file)
}

// Ls lists everything inside a snapshot.
func (r Repo) Ls(id string) ([]Node, error) {
	out, err := r.output("", "ls", "--json", id)
	if err != nil {
		return nil, err
	}
	var nodes []Node
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		var n struct {
			Node
			StructType string `json:"struct_type"`
		}
		if json.Unmarshal(sc.Bytes(), &n) == nil && n.StructType == "node" {
			nodes = append(nodes, n.Node)
		}
	}
	return nodes, sc.Err()
}

// Restore writes a whole snapshot into the target folder.
func (r Repo) Restore(id, target string, progress func(float64)) error {
	return r.stream("", []string{"restore", "--json", id, "--target", target}, func(msg map[string]any) {
		if msg["message_type"] == "status" && progress != nil {
			if p, ok := msg["percent_done"].(float64); ok {
				progress(p)
			}
		}
	})
}

// Forget deletes all but the newest keep snapshots and frees their space.
func (r Repo) Forget(keep int) error {
	_, err := r.output("", "forget", "--tag", Tag, "--group-by", "", "--keep-last", fmt.Sprint(keep), "--prune")
	return err
}

func (r Repo) command(dir string, args []string) *exec.Cmd {
	cmd := exec.Command(r.Bin, append([]string{"--repo", r.Path, "--no-cache"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "RESTIC_PASSWORD="+r.Password)
	return cmd
}

// output runs restic and returns what it printed, turning failures into
// errors that include restic's own message.
func (r Repo) output(dir string, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := r.command(dir, args)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.Bytes(), fmt.Errorf("restic %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// stream runs restic with --json and calls handle for each message it prints.
func (r Repo) stream(dir string, args []string, handle func(map[string]any)) error {
	var stderr bytes.Buffer
	cmd := r.command(dir, args)
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		var msg map[string]any
		if json.Unmarshal(sc.Bytes(), &msg) == nil {
			handle(msg)
		}
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("restic %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
