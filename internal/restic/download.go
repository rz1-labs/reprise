package restic

import (
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Version is the restic release reprise downloads when restic isn't installed.
const Version = "0.20.0"

// checksums are the SHA-256 fingerprints restic publishes for each download.
// We check every download against these, so a tampered file is refused.
var checksums = map[string]string{
	"darwin_amd64":  "21f0070ef2bc6f3da2e33c070628e3e026e5237ba5fcddb1f9e0e8cabdd809d5",
	"darwin_arm64":  "0962c515acd9fb6937a658e9d8505200f72a6a0c6a2d334c0290b8002377dfb7",
	"linux_amd64":   "0ccd9fa7885074a24603b051e01bf9bd8b5e45d6a1791e9d9887e9e9372107f7",
	"linux_arm64":   "1188daded239bccb5952a01d2ad33e77a0d3dc34f9d9fc1e7fdda618d44938ef",
	"windows_amd64": "bba9061c3dce081701ab353ec8cb73a78be73b71a538aad560f2d1067602b7fe",
}

// Find returns the path of a restic program to use, downloading one if needed.
// It looks, in order, at: the REPRISE_RESTIC environment variable, the
// preferred path (from the config file; "" for none), a copy reprise
// downloaded before, a restic already installed on this computer, and
// finally downloads the pinned Version from GitHub.
//
// If there's a preferred path but no restic there yet, Find copies the one
// it found to that path. So with "restic: E:\tools\restic.exe" in the
// config, the first capture puts restic on the USB drive by itself.
func Find(preferred string) (string, error) {
	if p := os.Getenv("REPRISE_RESTIC"); p != "" {
		return p, nil
	}
	if preferred == "" {
		return findOrDownload()
	}
	if _, err := os.Stat(preferred); err == nil {
		return preferred, nil
	}
	found, err := findOrDownload()
	if err != nil {
		return "", err
	}
	if err := copyFile(found, preferred); err != nil {
		fmt.Printf("Couldn't copy restic to %s, the path in your config file: %v\n", preferred, err)
		return found, nil
	}
	fmt.Printf("Copied restic to %s, the path in your config file.\n", preferred)
	return preferred, nil
}

// findOrDownload finds restic without a preferred path: see Find.
func findOrDownload() (string, error) {
	cached, err := cachedPath()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(cached); err == nil {
		return cached, nil
	}
	if p, err := exec.LookPath("restic"); err == nil {
		return p, nil
	}
	fmt.Printf("Downloading restic %s, the encrypted storage engine reprise uses...\n", Version)
	if err := download(cached); err != nil {
		return "", fmt.Errorf("downloading restic: %w", err)
	}
	return cached, nil
}

// copyFile copies a program to dst, creating dst's folder if needed. It
// writes to a temporary name first, so a half-copied file is never left
// at dst if the drive is pulled out midway.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".part"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func cachedPath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("finding a cache folder: %w", err)
	}
	name := "restic"
	if runtime.GOOS == "windows" {
		name = "restic.exe"
	}
	return filepath.Join(dir, "reprise", "restic-"+Version, name), nil
}

func download(dest string) error {
	platform := runtime.GOOS + "_" + runtime.GOARCH
	want, ok := checksums[platform]
	if !ok {
		return fmt.Errorf("no restic download for %s; install restic yourself and try again", platform)
	}
	ext := "bz2"
	if runtime.GOOS == "windows" {
		ext = "zip"
	}
	url := fmt.Sprintf("https://github.com/restic/restic/releases/download/v%s/restic_%s_%s.%s", Version, Version, platform, ext)

	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close() // defer runs this line when the function returns, whatever path it takes
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", url, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != want {
		return fmt.Errorf("the download's checksum doesn't match (got %s), so it was not used", got)
	}

	binary, err := extract(data, ext)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	// Write to a temporary name first, then rename, so a half-written file
	// is never mistaken for a working restic.
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, binary, 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

func extract(data []byte, ext string) ([]byte, error) {
	if ext == "bz2" {
		return io.ReadAll(bzip2.NewReader(bytes.NewReader(data)))
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".exe") {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("restic.exe wasn't in the download")
}
