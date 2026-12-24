package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// markerName is written into a blockchain folder when FreedomXMR owns it.
// "Delete blockchain data" refuses to touch a directory without this file.
const markerName = ".freedomxmr-data"

// blockchainFiles are the only paths deleted from a marked data directory.
var blockchainFiles = []string{
	filepath.Join("lmdb", "data.mdb"),
	filepath.Join("lmdb", "lock.mdb"),
	"p2pstate.bin",
	"bitmonero.log",
	markerName,
}

func markerPath(dir string) string { return filepath.Join(dir, markerName) }

func hasDataMarker(dir string) bool {
	st, err := os.Lstat(markerPath(dir))
	return err == nil && st.Mode().IsRegular()
}

func refuseSymlink(path string) error {
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to follow symlink %s", path)
	}
	return nil
}

// claimDataDir creates the directory if needed and writes the ownership marker.
func claimDataDir(dir string) error {
	if err := refuseUnsafeDataDir(dir); err != nil {
		return err
	}
	if err := refuseSymlink(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := refuseSymlink(markerPath(dir)); err != nil {
		return err
	}
	return os.WriteFile(markerPath(dir), []byte("FreedomXMR blockchain data\n"), 0o600)
}

func refuseUnsafeDataDir(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return fmt.Errorf("refusing to use an empty blockchain folder")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	abs = filepath.Clean(abs)
	if isUnsafeDataDir(abs) {
		return fmt.Errorf("refusing to use %s as a blockchain folder", abs)
	}
	return nil
}

func isUnsafeDataDir(abs string) bool {
	if abs == "" || abs == string(filepath.Separator) {
		return true
	}
	// Volume roots such as C:\.
	if vol := filepath.VolumeName(abs); vol != "" && (abs == vol || abs == vol+string(filepath.Separator)) {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		home = filepath.Clean(home)
		if abs == home {
			return true
		}
		// A parent of the home directory (for example /home or /Users).
		if rel, err := filepath.Rel(abs, home); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	if base := appBaseDir(); base != "" {
		if b, err := filepath.Abs(base); err == nil && filepath.Clean(b) == abs {
			return true
		}
	}
	unsafe := []string{
		"/", "/home", "/Users", "/usr", "/etc", "/var", "/opt", "/bin", "/sbin",
		"/lib", "/boot", "/dev", "/proc", "/sys", "/root", "/private", "/System",
		"/Library", "/Applications", "/Volumes", "/Network",
	}
	if runtime.GOOS == "windows" {
		for _, letter := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
			root := string(letter) + `:\`
			unsafe = append(unsafe,
				root,
				root+`Users`,
				root+`Windows`,
				root+`Program Files`,
				root+`Program Files (x86)`,
				root+`ProgramData`,
			)
		}
	}
	for _, u := range unsafe {
		if strings.EqualFold(abs, filepath.Clean(u)) {
			return true
		}
	}
	return false
}

// deleteBlockchainData removes only Monero's known files from a folder that
// FreedomXMR has marked as its own. It never calls RemoveAll on the path.
func deleteBlockchainData(dir string) error {
	if err := refuseUnsafeDataDir(dir); err != nil {
		return err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	abs = filepath.Clean(abs)
	if err := refuseSymlink(abs); err != nil {
		return err
	}
	if !hasDataMarker(abs) {
		return fmt.Errorf("refusing to delete %s: FreedomXMR marker is missing", abs)
	}
	lmdb := filepath.Join(abs, "lmdb")
	if err := refuseSymlink(lmdb); err != nil {
		return err
	}
	for _, rel := range blockchainFiles {
		p := filepath.Join(abs, rel)
		if err := refuseSymlink(p); err != nil {
			return err
		}
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.Remove(lmdb); err != nil && !os.IsNotExist(err) {
		// Directory not empty or otherwise busy: leave it. Known files are gone.
		if !isDirNotEmpty(err) {
			return err
		}
	}
	return nil
}

func isDirNotEmpty(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "not empty") || strings.Contains(s, "directory not empty")
}
