package main

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestPairPhonesIsRestrictedAndNotAdvertised(t *testing.T) {
	c := defaultConfig(t.TempDir())
	c.PairPhones = true
	args := strings.Join(monerodArgs(c, "x.log"), " ")
	if !strings.Contains(args, "--rpc-restricted-bind-port 18089") {
		t.Errorf("pairing needs restricted RPC: %s", args)
	}
	if strings.Contains(args, "--public-node") {
		t.Errorf("pairing must not advertise the node: %s", args)
	}
	if !strings.Contains(args, "--rpc-bind-ip 127.0.0.1") || strings.Contains(args, "--rpc-bind-ip 0.0.0.0") {
		t.Errorf("unrestricted RPC must stay on localhost: %s", args)
	}
}

func TestLANAddressesArePrivate(t *testing.T) {
	for _, a := range lanAddresses() {
		if ip := net.ParseIP(a); ip == nil || !ip.IsPrivate() {
			t.Errorf("non-private address offered for pairing: %s", a)
		}
	}
}

func TestQR(t *testing.T) {
	login := rpcLogin{user: "freedomx", pass: "abc123"}
	uri := pairingURI(login, nodeAddress("192.168.1.20"))
	if uri != "freedomx:abc123@192.168.1.20:18089" {
		t.Fatalf("pairing uri: %s", uri)
	}
	q, err := qrDataURL(uri)
	if err != nil || !strings.HasPrefix(q, "data:image/png;base64,") {
		t.Fatalf("qr: %v", err)
	}
	a, err := pairAddrFor(login, "192.168.1.20")
	if err != nil {
		t.Fatal(err)
	}
	if a.Address != uri || a.Host != "192.168.1.20" || a.Port != 18089 || a.Username != "freedomx" || a.Password != "abc123" {
		t.Errorf("pair addr: %+v", a)
	}
}

func TestOnionPairingURIIncludesLogin(t *testing.T) {
	login := rpcLogin{user: "freedomx", pass: "deadbeef"}
	host := "abcdefghijklmnopqrstuvwxyz234567abcdefghijklmnopqrstuvwx.onion"
	a, err := pairAddrFor(login, host)
	if err != nil {
		t.Fatal(err)
	}
	want := "freedomx:deadbeef@" + host + ":18089"
	if a.Address != want {
		t.Errorf("onion pairing uri %q want %q", a.Address, want)
	}
}

func TestPairEndpoint(t *testing.T) {
	d := t.TempDir()
	s, _ := loadStore(d)
	s.Update(func(c *Config) { c.PairPhones = true })
	if _, err := loadOrCreateRPCLogin(d); err != nil {
		t.Fatal(err)
	}
	u, err := newUI(newNode(s, "/nonexistent/monerod", d+"/m.log"), s, func() {})
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("GET", "http://"+u.addr+"/api/pair", nil)
	req.Header.Set("X-Token", u.token)
	r, err := http.DefaultClient.Do(req)
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("pair: %v %v", err, r)
	}
	var p pairInfo
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil || !p.Enabled {
		t.Errorf("pair info: %+v %v", p, err)
	}
	if p.Username != "freedomx" || p.Password == "" || p.Port != 18089 {
		t.Errorf("pair credentials missing: %+v", p)
	}
	for _, a := range p.Addresses {
		if !strings.Contains(a.Address, "@") || !strings.HasSuffix(a.Address, ":18089") {
			t.Errorf("LAN pairing address missing login: %s", a.Address)
		}
	}
}
