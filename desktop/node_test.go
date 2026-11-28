package main

import (
	"runtime"
	"strings"
	"testing"
)

func TestDefaultArgsAreSafe(t *testing.T) {
	c := defaultConfig(t.TempDir())
	args := strings.Join(monerodArgs(c, "x.log"), " ")
	for _, want := range []string{"--prune-blockchain", "--rpc-bind-ip 127.0.0.1", "--non-interactive", "--limit-rate-up 1024"} {
		if !strings.Contains(args, want) {
			t.Errorf("missing %q in %s", want, args)
		}
	}
	for _, bad := range []string{"--public-node", "0.0.0.0", "--start-mining", "--confirm-external-bind"} {
		if strings.Contains(args, bad) {
			t.Errorf("default args must not contain %q", bad)
		}
	}
	if c.Consented || c.Running {
		t.Error("must not be consented or running by default")
	}
}

func TestPublicRPCIsRestricted(t *testing.T) {
	c := defaultConfig(t.TempDir())
	c.PublicRPC = true
	args := strings.Join(monerodArgs(c, "x.log"), " ")
	if !strings.Contains(args, "--rpc-restricted-bind-ip 0.0.0.0") || strings.Contains(args, "--rpc-bind-ip 0.0.0.0") {
		t.Errorf("unrestricted RPC must stay on localhost: %s", args)
	}
}

func TestValidateClamps(t *testing.T) {
	c := Config{MaxThreads: 9999, UpLimitKBs: 1, OutPeers: 0, InPeers: -5}
	c.validate()
	if c.MaxThreads != runtime.NumCPU() || c.UpLimitKBs != 64 || c.OutPeers != 4 || c.InPeers != 0 {
		t.Errorf("bad clamp: %+v", c)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	d := t.TempDir()
	s, err := loadStore(d)
	if err != nil {
		t.Fatal(err)
	}
	s.Update(func(c *Config) { c.Consented = true; c.UpLimitKBs = 500 })
	s2, err := loadStore(d)
	if err != nil {
		t.Fatal(err)
	}
	if c := s2.Get(); !c.Consented || c.UpLimitKBs != 500 {
		t.Errorf("not persisted: %+v", c)
	}
}
