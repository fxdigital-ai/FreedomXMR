package main

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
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

func TestRestartBackoff(t *testing.T) {
	want := []time.Duration{3 * time.Second, 3 * time.Second, 6 * time.Second, 12 * time.Second, 30 * time.Second, 30 * time.Second}
	for i, d := range want {
		if got := restartBackoff(i); got != d {
			t.Errorf("failures=%d: got %s want %s", i, got, d)
		}
	}
}

func TestUnexpectedExitAppliesBackoff(t *testing.T) {
	d := t.TempDir()
	s, err := loadStore(d)
	if err != nil {
		t.Fatal(err)
	}
	n := newNode(s, "/nonexistent/monerod", d+"/m.log")
	exited := make(chan struct{})
	close(exited)
	n.cmd = &exec.Cmd{}
	n.exited = exited
	n.noteUnexpectedExit()
	if n.failures != 1 {
		t.Fatalf("failures=%d", n.failures)
	}
	if n.nextTry.Before(time.Now().Add(2 * time.Second)) {
		t.Fatalf("nextTry too soon: %s", n.nextTry)
	}
	if n.Status().State != StateError || !strings.Contains(n.Status().Message, "stopped unexpectedly") {
		t.Fatalf("status: %+v", n.Status())
	}
	n.noteUnexpectedExit() // cmd already cleared; must not count again
	if n.failures != 1 {
		t.Fatalf("double-counted exit: %d", n.failures)
	}
}

func TestHealthyUptimeResetsFailures(t *testing.T) {
	d := t.TempDir()
	s, _ := loadStore(d)
	n := newNode(s, "/nonexistent/monerod", d+"/m.log")
	n.failures = 4
	n.healthySince = time.Now().Add(-healthyResetAfter - time.Second)
	n.noteHealthy()
	if n.failures != 0 {
		t.Fatalf("failures not reset: %d", n.failures)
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
