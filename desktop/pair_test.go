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
	q, err := qrDataURL(nodeAddress("192.168.1.20"))
	if err != nil || !strings.HasPrefix(q, "data:image/png;base64,") {
		t.Fatalf("qr: %v", err)
	}
	if nodeAddress("192.168.1.20") != "192.168.1.20:18089" {
		t.Error("bad node address")
	}
}

func TestPairEndpoint(t *testing.T) {
	d := t.TempDir()
	s, _ := loadStore(d)
	s.Update(func(c *Config) { c.PairPhones = true })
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
}
