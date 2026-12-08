package simplecopy

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Options change how a copy runs.
type Options struct {
	// DryRun only reports what would be copied, without copying anything.
	DryRun bool

	// Log receives one line per copied file. nil means print nothing.
	Log io.Writer

	// Exclude lists names of files and folders to leave out wherever they
	// appear, like node_modules. See Excluded.
	Exclude []string
}

// Result counts what a backup or restore did.
type Result struct {
	Copied    int      // files copied
	Unchanged int      // files skipped because the copy was already up to date
	Excluded  int      // files and folders left out because they match Exclude
	Missing   []string // paths in the list that weren't there to copy
	Failed    []string // files that couldn't be copied, with the reason
}

// Backup copies every path in paths into the backup folder.
func Backup(paths []string, backup string, opt Options) Result {
	var r Result
	for _, p := range paths {
		if _, err := os.Lstat(p); err != nil {
			r.Missing = append(r.Missing, p)
			continue
		}
		// skip=backup: if the backup folder is inside a folder we're
		// copying, don't copy the backup into itself forever.
		copyTree(p, StoredPath(backup, p), backup, opt, &r)
	}
	return r
}

// Restore copies every path in paths back from the backup folder to where
// it came from. Files already there are overwritten with the backup copy.
func Restore(paths []string, backup string, opt Options) Result {
	var r Result
	for _, p := range paths {
		stored := StoredPath(backup, p)
		if _, err := os.Lstat(stored); err != nil {
			r.Missing = append(r.Missing, stored)
			continue
		}
		copyTree(stored, p, "", opt, &r)
	}
	return r
}

// copyTree copies src, a file or a whole folder, to dst. It keeps going
// when one file fails, and notes the failure in r, so one locked file
// doesn't stop the whole backup.
func copyTree(src, dst, skip string, opt Options, r *Result) {
	// WalkDir visits src and, if it's a folder, everything inside it. For
	// each one it calls the function we give it (a "closure": a function
	// written inline that can use the variables around it, like dst and r).
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			r.Failed = append(r.Failed, fmt.Sprintf("%s: %v", path, err))
			return nil // keep going with the rest
		}
		if skip != "" && path == skip {
			return filepath.SkipDir // don't walk into the backup folder
		}
		// Leave out anything matching Exclude. A path named in the list
		// itself is always copied: if you listed it, you meant it.
		if path != src && Excluded(d.Name(), opt.Exclude) {
			r.Excluded++
			if d.IsDir() {
				return filepath.SkipDir // skip the whole folder
			}
			return nil
		}

		// Work out where this file goes: the same relative spot under dst.
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)

		switch {
		case d.IsDir():
			if !opt.DryRun {
				if err := os.MkdirAll(target, 0o755); err != nil {
					r.Failed = append(r.Failed, fmt.Sprintf("%s: %v", target, err))
					return filepath.SkipDir
				}
			}
		case d.Type().IsRegular():
			copyOne(path, target, opt, r)
		default:
			// Shortcuts (symlinks) and other special files are left out:
			// copying where they point could copy far more than you meant.
			r.Failed = append(r.Failed, fmt.Sprintf("%s: skipped, not a regular file or folder", path))
		}
		return nil
	})
	if err != nil {
		r.Failed = append(r.Failed, fmt.Sprintf("%s: %v", src, err))
	}
}

// copyOne copies one file, unless the target already matches it.
func copyOne(src, dst string, opt Options, r *Result) {
	info, err := os.Stat(src)
	if err != nil {
		r.Failed = append(r.Failed, fmt.Sprintf("%s: %v", src, err))
		return
	}
	if sameFile(info, dst) {
		r.Unchanged++
		return
	}
	if opt.Log != nil {
		fmt.Fprintln(opt.Log, "  ", dst)
	}
	if !opt.DryRun {
		if err := copyFile(src, dst, info); err != nil {
			r.Failed = append(r.Failed, fmt.Sprintf("%s: %v", src, err))
			return
		}
	}
	r.Copied++
}

// sameFile reports whether dst already looks like a copy of the file
// described by info: same size, and changed at (almost) the same time.
// Copying only what changed makes running a backup again much faster.
func sameFile(info fs.FileInfo, dst string) bool {
	other, err := os.Stat(dst)
	if err != nil || !other.Mode().IsRegular() {
		return false
	}
	if other.Size() != info.Size() {
		return false
	}
	// USB drives formatted as FAT32 or exFAT only store times to the
	// nearest 2 seconds, so allow that much difference.
	diff := other.ModTime().Sub(info.ModTime())
	return diff.Abs() <= 2*time.Second
}

// copyFile copies the bytes of src into dst and gives dst the same
// "last changed" time, so sameFile can recognise it next time.
func copyFile(src, dst string, info fs.FileInfo) (err error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	// defer runs this when the function returns, however it returns, so
	// the file is always closed.
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm()|0o200)
	if err != nil {
		return err
	}
	// Closing a file we wrote can fail too (the disk might be full), so
	// we check that error instead of ignoring it.
	defer func() {
		err = errors.Join(err, out.Close())
		if err == nil {
			err = os.Chtimes(dst, info.ModTime(), info.ModTime())
		}
	}()
	_, err = io.Copy(out, in)
	return err
}
