package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	rpcLoginFile = "rpc-login"
	rpcLoginUser = "freedomx"
)

func rpcLoginPath(base string) string { return filepath.Join(base, rpcLoginFile) }

// loadOrCreateRPCLogin returns a stable Digest login for monerod. The secret
// lives in the app config directory (0600), never in the blockchain folder, so
// deleting chain data does not unpair phones.
func loadOrCreateRPCLogin(base string) (rpcLogin, error) {
	if err := os.MkdirAll(base, 0o700); err != nil {
		return rpcLogin{}, err
	}
	path := rpcLoginPath(base)
	if login, err := readRPCLoginFile(path); err == nil {
		return login, nil
	} else if !os.IsNotExist(err) {
		return rpcLogin{}, err
	}
	login, err := newRPCLogin()
	if err != nil {
		return rpcLogin{}, err
	}
	if err := writeRPCLoginFile(path, login); err != nil {
		return rpcLogin{}, err
	}
	return login, nil
}

func readRPCLoginFile(path string) (rpcLogin, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return rpcLogin{}, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return rpcLogin{}, fmt.Errorf("refusing to read RPC login from symlink %s", path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return rpcLogin{}, err
	}
	user, pass, ok := strings.Cut(strings.TrimSpace(string(b)), ":")
	if !ok || user == "" || pass == "" {
		return rpcLogin{}, fmt.Errorf("invalid RPC login file")
	}
	return rpcLogin{user: user, pass: pass}, nil
}

func writeRPCLoginFile(path string, login rpcLogin) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(login.user+":"+login.pass+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Chmod(path, 0o600)
}

func newRPCLogin() (rpcLogin, error) {
	pb := make([]byte, 24)
	if _, err := rand.Read(pb); err != nil {
		return rpcLogin{}, err
	}
	return rpcLogin{user: rpcLoginUser, pass: hex.EncodeToString(pb)}, nil
}

// rpcLoginEnv returns the process environment with RPC_LOGIN set and any
// inherited RPC_LOGIN removed. The secret must not appear on argv.
func rpcLoginEnv(login rpcLogin) []string {
	env := os.Environ()
	out := make([]string, 0, len(env)+1)
	for _, e := range env {
		if strings.HasPrefix(e, "RPC_LOGIN=") {
			continue
		}
		out = append(out, e)
	}
	if login.user != "" {
		out = append(out, "RPC_LOGIN="+login.user+":"+login.pass)
	}
	return out
}

func pairingURI(login rpcLogin, hostport string) string {
	if login.user == "" {
		return hostport
	}
	return login.user + ":" + login.pass + "@" + hostport
}
