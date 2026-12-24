package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestRealMonerodRPCLoginEnv(t *testing.T) {
	bin := findTestMonerod()
	if bin == "" {
		t.Skip("monerod not present in the environment")
	}
	login := rpcLogin{user: "freedomx", pass: "integration-test-pass"}
	rpcPort := freePort(t)
	walletPort := freePort(t)
	p2pPort := freePort(t)
	dir := t.TempDir()
	args := []string{
		"--non-interactive",
		"--offline",
		"--no-igd",
		"--hide-my-port",
		"--data-dir", dir,
		"--log-file", filepath.Join(dir, "monerod.log"),
		"--rpc-bind-ip", "127.0.0.1",
		"--rpc-bind-port", fmt.Sprintf("%d", rpcPort),
		"--rpc-restricted-bind-ip", "127.0.0.1",
		"--rpc-restricted-bind-port", fmt.Sprintf("%d", walletPort),
		"--p2p-bind-ip", "127.0.0.1",
		"--p2p-bind-port", fmt.Sprintf("%d", p2pPort),
		"--no-zmq",
		"--rpc-ssl", "disabled",
	}
	cmd := exec.Command(bin, args...)
	cmd.Env = rpcLoginEnv(login)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}()

	local := fmt.Sprintf("http://127.0.0.1:%d", rpcPort)
	wallet := fmt.Sprintf("http://127.0.0.1:%d", walletPort)
	waitRPC(t, local+"/get_height", login)

	if code := rpcStatus(t, local+"/get_height", rpcLogin{}); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated control RPC: got %d", code)
	}
	if code := rpcStatus(t, wallet+"/get_height", rpcLogin{}); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated wallet RPC: got %d", code)
	}
	if code := rpcStatus(t, local+"/get_height", login); code != http.StatusOK {
		t.Fatalf("authenticated control RPC: got %d", code)
	}
	if code := rpcStatus(t, wallet+"/get_height", login); code != http.StatusOK {
		t.Fatalf("authenticated wallet RPC: got %d", code)
	}

	old := localRPCClientURL
	localRPCClientURL = local
	defer func() { localRPCClientURL = old }()
	setRPCLogin(login.user, login.pass)
	defer setRPCLogin("", "")
	if _, err := getInfo(context.Background()); err != nil {
		t.Fatalf("digest get_info: %v", err)
	}
}

func findTestMonerod() string {
	if p := os.Getenv("MONEROD_BIN"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, p := range []string{"/tmp/fx-monerod-test/monerod", "monerod"} {
		if filepath.IsAbs(p) {
			if _, err := os.Stat(p); err == nil {
				return p
			}
			continue
		}
		if found, err := exec.LookPath(p); err == nil {
			return found
		}
	}
	return ""
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func waitRPC(t *testing.T, url string, login rpcLogin) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if rpcStatus(t, url, login) == http.StatusOK {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("monerod RPC did not become ready")
}

func rpcStatus(t *testing.T, url string, login rpcLogin) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	resp, err := rpcDoWithLogin(ctx, http.MethodGet, url, nil, login)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	return resp.StatusCode
}
