package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteBlockchainDataSafe(t *testing.T) {
	dir := t.TempDir()
	if err := claimDataDir(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "lmdb"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		filepath.Join("lmdb", "data.mdb"),
		filepath.Join("lmdb", "lock.mdb"),
		"p2pstate.bin",
		"bitmonero.log",
	} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	keep := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(keep, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := deleteBlockchainData(dir); err != nil {
		t.Fatal(err)
	}
	for _, rel := range blockchainFiles {
		if _, err := os.Stat(filepath.Join(dir, rel)); !os.IsNotExist(err) {
			t.Errorf("%s still present", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "lmdb")); !os.IsNotExist(err) {
		t.Error("empty lmdb dir should be removed")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("unrelated file must be left in place")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Error("data directory itself must not be removed")
	}
}

func TestDeleteBlockchainDataRefusesUnmarked(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(dir, "Documents.txt")
	if err := os.WriteFile(secret, []byte("family photos"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "lmdb"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lmdb", "data.mdb"), []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := deleteBlockchainData(dir); err == nil {
		t.Fatal("expected refusal when marker is missing")
	}
	if _, err := os.Stat(secret); err != nil {
		t.Fatal("unmarked directory was modified")
	}
	if _, err := os.Stat(filepath.Join(dir, "lmdb", "data.mdb")); err != nil {
		t.Fatal("unmarked blockchain file was deleted")
	}
}

func TestDeleteBlockchainDataRefusesUnsafe(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"", string(filepath.Separator), home, filepath.Dir(home)} {
		if err := deleteBlockchainData(dir); err == nil {
			t.Errorf("expected refusal for unsafe path %q", dir)
		}
	}
}

func TestDeleteBlockchainDataRefusesSymlinkedLMDB(t *testing.T) {
	dir := t.TempDir()
	if err := claimDataDir(dir); err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	secret := filepath.Join(target, "data.mdb")
	if err := os.WriteFile(secret, []byte("do not delete"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "lmdb")); err != nil {
		t.Fatal(err)
	}
	if err := deleteBlockchainData(dir); err == nil {
		t.Fatal("expected refusal for a symlinked lmdb directory")
	}
	if _, err := os.Stat(secret); err != nil {
		t.Fatal("symlink target was modified")
	}
	if _, err := os.Lstat(filepath.Join(dir, "lmdb")); err != nil {
		t.Fatal("symlink itself should be left in place")
	}
}

func TestClaimDataDirRefusesHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := claimDataDir(home); err == nil {
		t.Fatal("must not claim the home directory")
	}
	if hasDataMarker(home) {
		t.Fatal("must not write a marker into the home directory")
	}
}
