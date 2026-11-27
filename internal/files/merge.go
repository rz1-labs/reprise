package files

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// BackupSuffix is added to a file's name when restore has to replace it.
const BackupSuffix = ".reprise-backup"

// Result counts what Merge did.
type Result struct {
	Added     int      // files that didn't exist and were put in place
	Replaced  int      // files that differed; the old one was kept as a backup
	Unchanged int      // files that were already identical
	Backups   []string // the backup copies that were made
	Failed    []string // files that couldn't be put in place, with why
}

// Merge moves every file from staging into home.
//
//   - A file that doesn't exist yet is moved into place.
//   - A file that exists and is identical is left alone.
//   - A file that exists but differs is renamed to <name>.reprise-backup
//     first, then the restored one is moved into place.
//
// This makes restore safe to run twice: the second time, everything is
// already identical and nothing changes. skip lists staging paths
// (relative) to leave out.
func Merge(staging, home string, skip map[string]bool) (Result, error) {
	var res Result
	err := filepath.WalkDir(staging, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(staging, path)
		if err != nil || rel == "." {
			return err
		}
		if skip[rel] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil // folders are created as needed for the files inside them
		}
		dest := filepath.Join(home, rel)
		if err := place(path, dest, &res); err != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("%s: %v", rel, err))
		}
		return nil
	})
	return res, err
}

func place(src, dest string, res *Result) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if _, err := os.Lstat(dest); os.IsNotExist(err) {
		res.Added++
		return os.Rename(src, dest)
	}
	same, err := sameContent(src, dest)
	if err != nil {
		return err
	}
	if same {
		res.Unchanged++
		return nil
	}
	backup := freeName(dest + BackupSuffix)
	if err := os.Rename(dest, backup); err != nil {
		return err
	}
	if err := os.Rename(src, dest); err != nil {
		_ = os.Rename(backup, dest) // put the original back if we couldn't replace it
		return err
	}
	res.Replaced++
	res.Backups = append(res.Backups, backup)
	return nil
}

// freeName returns name, or name.1, name.2 and so on if it's taken,
// so an older backup is never overwritten.
func freeName(name string) string {
	candidate := name
	for i := 1; ; i++ {
		if _, err := os.Lstat(candidate); os.IsNotExist(err) {
			return candidate
		}
		candidate = fmt.Sprintf("%s.%d", name, i)
	}
}

// sameContent compares two files by size first, then by a SHA-256 hash.
func sameContent(a, b string) (bool, error) {
	ia, err := os.Lstat(a)
	if err != nil {
		return false, err
	}
	ib, err := os.Lstat(b)
	if err != nil {
		return false, err
	}
	if ia.Mode().Type() != ib.Mode().Type() {
		return false, nil
	}
	if ia.Mode()&fs.ModeSymlink != 0 {
		ta, _ := os.Readlink(a)
		tb, _ := os.Readlink(b)
		return ta == tb, nil
	}
	if !ia.Mode().IsRegular() || ia.Size() != ib.Size() {
		return false, nil
	}
	ha, err := hashFile(a)
	if err != nil {
		return false, err
	}
	hb, err := hashFile(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(ha, hb), nil
}

func hashFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}
