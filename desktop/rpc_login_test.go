package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRPCLoginPersistsAcrossRestarts(t *testing.T) {
	base := t.TempDir()
	a, err := loadOrCreateRPCLogin(base)
	if err != nil {
		t.Fatal(err)
	}
	if a.user != "freedomx" || len(a.pass) < 32 {
		t.Fatalf("unexpected login: %+v", a)
	}
	st, err := os.Stat(rpcLoginPath(base))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("rpc-login mode %o, want 0600", st.Mode().Perm())
	}
	b, err := loadOrCreateRPCLogin(base)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("login changed across reload: %+v vs %+v", a, b)
	}
	if strings.Contains(rpcLoginPath(base), "blockchain") {
		t.Fatal("login must not live in the blockchain directory")
	}
}

func TestRPCLoginPassedViaEnvNotArgv(t *testing.T) {
	login := rpcLogin{user: "freedomx", pass: "s3cret-pass"}
	c := defaultConfig(t.TempDir())
	args := monerodArgs(c, "x.log")
	cmd := exec.Command("monerod", args...)
	cmd.Env = rpcLoginEnv(login)
	joined := strings.Join(cmd.Args, " ")
	if strings.Contains(joined, "--rpc-login") || strings.Contains(joined, login.pass) {
		t.Fatalf("secret leaked onto argv: %s", joined)
	}
	found := false
	for _, e := range cmd.Env {
		if e == "RPC_LOGIN=freedomx:s3cret-pass" {
			found = true
		}
	}
	if !found {
		t.Fatal("RPC_LOGIN missing from command environment")
	}
}

func TestRPCLoginEnvDropsInheritedValue(t *testing.T) {
	t.Setenv("RPC_LOGIN", "old:creds")
	env := rpcLoginEnv(rpcLogin{user: "freedomx", pass: "new"})
	n := 0
	for _, e := range env {
		if strings.HasPrefix(e, "RPC_LOGIN=") {
			n++
			if e != "RPC_LOGIN=freedomx:new" {
				t.Errorf("got %s", e)
			}
		}
	}
	if n != 1 {
		t.Fatalf("RPC_LOGIN count %d", n)
	}
}

func TestRPCLoginFileStaysOutOfDataDir(t *testing.T) {
	base := t.TempDir()
	data := filepath.Join(base, "blockchain")
	if _, err := loadOrCreateRPCLogin(base); err != nil {
		t.Fatal(err)
	}
	if err := claimDataDir(data); err != nil {
		t.Fatal(err)
	}
	if err := deleteBlockchainData(data); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(rpcLoginPath(base)); err != nil {
		t.Fatal("deleting blockchain data must not remove the RPC login")
	}
}
