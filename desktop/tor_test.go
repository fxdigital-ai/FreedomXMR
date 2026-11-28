package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPairAwayStaysOnLocalhost(t *testing.T) {
	c := defaultConfig(t.TempDir())
	c.PairAway = true
	args := strings.Join(monerodArgs(c, "x.log"), " ")
	if !strings.Contains(args, "--rpc-restricted-bind-ip 127.0.0.1 --rpc-restricted-bind-port 18089") {
		t.Errorf("tor pairing needs restricted RPC on localhost: %s", args)
	}
	for _, bad := range []string{"0.0.0.0", "--confirm-external-bind", "--public-node"} {
		if strings.Contains(args, bad) {
			t.Errorf("tor-only pairing must not contain %q: %s", bad, args)
		}
	}
}

func TestTorrcOnlyExposesWalletRPC(t *testing.T) {
	tr := newTor("/x/tor", t.TempDir())
	rc := tr.torrc()
	for _, want := range []string{"SocksPort 0", "HiddenServicePort 18089 127.0.0.1:18089", "__OwningControllerProcess "} {
		if !strings.Contains(rc, want) {
			t.Errorf("torrc missing %q:\n%s", want, rc)
		}
	}
	if strings.Count(rc, "HiddenServicePort") != 1 || strings.Contains(rc, "ControlPort") {
		t.Errorf("torrc exposes more than the wallet RPC:\n%s", rc)
	}
}

func TestOnionAddress(t *testing.T) {
	tr := newTor("/x/tor", t.TempDir())
	if tr.Onion() != "" {
		t.Error("no address before tor publishes one")
	}
	os.MkdirAll(tr.hsDir(), 0o700)
	os.WriteFile(filepath.Join(tr.hsDir(), "hostname"), []byte("abcdefghijklmnopqrstuvwxyz234567abcdefghijklmnopqrstuvwx.onion\n"), 0o600)
	if a := tr.Onion(); !strings.HasSuffix(a, ".onion:18089") {
		t.Errorf("onion: %q", a)
	}
	if err := tr.ForgetAddress(); err != nil || tr.Onion() != "" {
		t.Errorf("forget: %v", err)
	}
}
