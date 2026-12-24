package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Local, unrestricted RPC. Bound to 127.0.0.1 only; used for status and a
// graceful stop. Each launch gets a random Digest login that is never logged.
const localRPC = "http://127.0.0.1:18081"

// localRPCClientURL is overridden in tests.
var localRPCClientURL = localRPC

var rpcClient = &http.Client{Timeout: 4 * time.Second}

type rpcLogin struct {
	user string
	pass string
}

var (
	rpcAuthMu sync.RWMutex
	rpcAuth   rpcLogin
)

func setRPCLogin(user, pass string) {
	rpcAuthMu.Lock()
	rpcAuth = rpcLogin{user: user, pass: pass}
	rpcAuthMu.Unlock()
}

func currentRPCLogin() rpcLogin {
	rpcAuthMu.RLock()
	defer rpcAuthMu.RUnlock()
	return rpcAuth
}

func newRPCLogin() (rpcLogin, error) {
	ub := make([]byte, 12)
	pb := make([]byte, 24)
	if _, err := rand.Read(ub); err != nil {
		return rpcLogin{}, err
	}
	if _, err := rand.Read(pb); err != nil {
		return rpcLogin{}, err
	}
	return rpcLogin{user: "fx" + hex.EncodeToString(ub), pass: hex.EncodeToString(pb)}, nil
}

type NodeInfo struct {
	Height             uint64 `json:"height"`
	TargetHeight       uint64 `json:"target_height"`
	Synchronized       bool   `json:"synchronized"`
	IncomingConnection uint64 `json:"incoming_connections_count"`
	OutgoingConnection uint64 `json:"outgoing_connections_count"`
	DatabaseSize       uint64 `json:"database_size"`
	Version            string `json:"version"`
	Nettype            string `json:"nettype"`
	Status             string `json:"status"`
}

func getInfo(ctx context.Context) (*NodeInfo, error) {
	body := []byte(`{"jsonrpc":"2.0","id":"0","method":"get_info"}`)
	resp, err := rpcDo(ctx, http.MethodPost, localRPCClientURL+"/json_rpc", body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("monerod RPC unauthorized")
	}
	var out struct {
		Result NodeInfo `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Result.Status != "OK" {
		return nil, fmt.Errorf("monerod status %q", out.Result.Status)
	}
	return &out.Result, nil
}

// stopDaemon asks monerod to flush and exit cleanly.
func stopDaemon(ctx context.Context) error {
	resp, err := rpcDo(ctx, http.MethodPost, localRPCClientURL+"/stop_daemon", []byte("{}"))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("monerod RPC unauthorized")
	}
	return nil
}

func rpcDo(ctx context.Context, method, url string, body []byte) (*http.Response, error) {
	return rpcDoWithLogin(ctx, method, url, body, currentRPCLogin())
}

func rpcDoWithLogin(ctx context.Context, method, url string, body []byte, login rpcLogin) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := rpcClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusUnauthorized || login.user == "" {
		return resp, nil
	}
	challenge := resp.Header.Get("WWW-Authenticate")
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	auth, err := digestAuthorization(challenge, method, req.URL.RequestURI(), login)
	if err != nil {
		return nil, err
	}
	req2, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", auth)
	return rpcClient.Do(req2)
}

func digestAuthorization(challenge, method, uri string, login rpcLogin) (string, error) {
	if !strings.HasPrefix(strings.ToLower(challenge), "digest ") {
		return "", fmt.Errorf("unsupported RPC auth challenge")
	}
	params := parseAuthParams(challenge[7:])
	realm, nonce := params["realm"], params["nonce"]
	if realm == "" || nonce == "" {
		return "", fmt.Errorf("incomplete Digest challenge")
	}
	qop := params["qop"]
	if i := strings.IndexByte(qop, ','); i >= 0 {
		qop = strings.TrimSpace(qop[:i])
	}
	ha1 := md5hex(login.user + ":" + realm + ":" + login.pass)
	ha2 := md5hex(method + ":" + uri)
	var response, extra string
	if qop == "auth" || qop == "auth-int" {
		cnonceBytes := make([]byte, 8)
		if _, err := rand.Read(cnonceBytes); err != nil {
			return "", err
		}
		cnonce := hex.EncodeToString(cnonceBytes)
		nc := "00000001"
		response = md5hex(ha1 + ":" + nonce + ":" + nc + ":" + cnonce + ":" + qop + ":" + ha2)
		extra = fmt.Sprintf(`, qop=%s, nc=%s, cnonce="%s"`, qop, nc, cnonce)
	} else {
		response = md5hex(ha1 + ":" + nonce + ":" + ha2)
	}
	opaque := ""
	if params["opaque"] != "" {
		opaque = fmt.Sprintf(`, opaque="%s"`, params["opaque"])
	}
	return fmt.Sprintf(`Digest username="%s", realm="%s", nonce="%s", uri="%s", response="%s", algorithm=MD5%s%s`,
		login.user, realm, nonce, uri, response, extra, opaque), nil
}

func parseAuthParams(s string) map[string]string {
	out := map[string]string{}
	for _, part := range splitAuth(s) {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		out[strings.ToLower(k)] = strings.Trim(v, `"`)
	}
	return out
}

func splitAuth(s string) []string {
	var parts []string
	var b strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
			b.WriteRune(r)
		case r == ',' && !inQuote:
			parts = append(parts, b.String())
			b.Reset()
		default:
			b.WriteRune(r)
		}
	}
	if b.Len() > 0 {
		parts = append(parts, b.String())
	}
	return parts
}

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}
