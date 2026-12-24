package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuthenticatedLocalRPC(t *testing.T) {
	login := rpcLogin{user: "fxuser", pass: "fxpass"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !digestOK(r, login) {
			w.Header().Set("WWW-Authenticate", `Digest realm="monero-rpc", nonce="abc123", qop="auth"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"result":{"status":"OK","height":7}}`)
	}))
	defer srv.Close()

	old := localRPCClientURL
	localRPCClientURL = srv.URL
	defer func() { localRPCClientURL = old }()

	setRPCLogin(login.user, login.pass)
	defer setRPCLogin("", "")

	info, err := getInfo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Height != 7 {
		t.Errorf("height %d", info.Height)
	}
}

func TestUnauthenticatedLocalRPCRejected(t *testing.T) {
	login := rpcLogin{user: "fxuser", pass: "fxpass"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !digestOK(r, login) {
			w.Header().Set("WWW-Authenticate", `Digest realm="monero-rpc", nonce="abc123", qop="auth"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		io.WriteString(w, `{"result":{"status":"OK","height":7}}`)
	}))
	defer srv.Close()

	old := localRPCClientURL
	localRPCClientURL = srv.URL
	defer func() { localRPCClientURL = old }()

	setRPCLogin("", "")
	if _, err := getInfo(context.Background()); err == nil {
		t.Fatal("unauthenticated call must fail")
	}

	setRPCLogin("wrong", "creds")
	defer setRPCLogin("", "")
	if _, err := getInfo(context.Background()); err == nil {
		t.Fatal("wrong credentials must fail")
	}
}

func TestMonerodArgsRequireRPCLoginAtStart(t *testing.T) {
	c := defaultConfig(t.TempDir())
	args := strings.Join(monerodArgs(c, "x.log"), " ")
	for _, bad := range []string{"--disable-rpc-ban", "--rpc-access-control-origins"} {
		if strings.Contains(args, bad) {
			t.Errorf("must not pass %s: %s", bad, args)
		}
	}
	started := strings.Join(monerodStartArgs(c, "x.log", rpcLogin{user: "u", pass: "p"}), " ")
	if !strings.Contains(started, "--rpc-login u:p") {
		t.Errorf("start args missing --rpc-login: %s", started)
	}
	if strings.Contains(started, "--rpc-access-control-origins") || strings.Contains(started, "--disable-rpc-ban") {
		t.Errorf("start args weakened RPC auth: %s", started)
	}
}

func digestOK(r *http.Request, login rpcLogin) bool {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Digest ") {
		return false
	}
	p := parseAuthParams(h[7:])
	if p["username"] != login.user {
		return false
	}
	ha1 := md5hex(login.user + ":" + p["realm"] + ":" + login.pass)
	ha2 := md5hex(r.Method + ":" + p["uri"])
	var want string
	if p["qop"] == "auth" {
		want = md5hex(ha1 + ":" + p["nonce"] + ":" + p["nc"] + ":" + p["cnonce"] + ":" + p["qop"] + ":" + ha2)
	} else {
		want = md5hex(ha1 + ":" + p["nonce"] + ":" + ha2)
	}
	return p["response"] == want
}

func TestDigestHelperRoundTrip(t *testing.T) {
	login := rpcLogin{user: "a", pass: "b"}
	chal := `Digest realm="monero-rpc", nonce="n1", qop="auth"`
	auth, err := digestAuthorization(chal, "POST", "/json_rpc", login)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/json_rpc", nil)
	req.Header.Set("Authorization", auth)
	if !digestOK(req, login) {
		t.Fatalf("digest did not verify: %s", auth)
	}
}
