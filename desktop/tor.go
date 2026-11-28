package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Phone wallet pairing away from home, over Tor.
//
// When PairAway is on (and the node is running), the app starts the bundled,
// signature-checked tor with one onion service that forwards to monerod's
// restricted RPC on 127.0.0.1:18089. Nothing is opened on the router and the
// computer's IP address is never shown to the phone or anyone else. The onion
// address is the only way in, and it is shown only on this dashboard.
//
// tor is started with __OwningControllerProcess set to this app's PID, so tor
// exits on its own if the app ever dies.
type Tor struct {
	bin string // bundled tor binary
	dir string // tor's data folder

	mu     sync.Mutex
	cmd    *exec.Cmd
	exited chan struct{}
	msg    string
}

func torBinary() string {
	exe, _ := os.Executable()
	name := "tor"
	if runtime.GOOS == "windows" {
		name = "tor.exe"
	}
	return filepath.Join(filepath.Dir(exe), "tor", name)
}

func newTor(bin, base string) *Tor { return &Tor{bin: bin, dir: filepath.Join(base, "tor")} }

func (t *Tor) hsDir() string { return filepath.Join(t.dir, "wallet-onion") }

// torrc is written fresh on every start. Paths use forward slashes, which
// tor accepts on Windows too.
func (t *Tor) torrc() string {
	p := func(s string) string { return strconv.Quote(filepath.ToSlash(s)) }
	return strings.Join([]string{
		"DataDirectory " + p(filepath.Join(t.dir, "data")),
		"SocksPort 0", // no proxy for other apps; only the onion service
		"HiddenServiceDir " + p(t.hsDir()),
		fmt.Sprintf("HiddenServicePort %d 127.0.0.1:%d", walletRPCPort, walletRPCPort),
		"Log notice file " + p(filepath.Join(t.dir, "tor.log")),
		"__OwningControllerProcess " + strconv.Itoa(os.Getpid()),
		"",
	}, "\n")
}

// Onion returns "<address>.onion:18089" once tor has published the service.
func (t *Tor) Onion() string {
	b, err := os.ReadFile(filepath.Join(t.hsDir(), "hostname"))
	if err != nil {
		return ""
	}
	h := strings.TrimSpace(string(b))
	if !strings.HasSuffix(h, ".onion") {
		return ""
	}
	return fmt.Sprintf("%s:%d", h, walletRPCPort)
}

func (t *Tor) running() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cmd == nil {
		return false
	}
	select {
	case <-t.exited:
		return false
	default:
		return true
	}
}

func (t *Tor) Message() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.msg
}

func (t *Tor) setMsg(m string) {
	t.mu.Lock()
	t.msg = m
	t.mu.Unlock()
}

func (t *Tor) start() error {
	if _, err := os.Stat(t.bin); err != nil {
		return fmt.Errorf("tor not found at %s (reinstall the app)", t.bin)
	}
	if err := os.MkdirAll(t.dir, 0o700); err != nil {
		return err
	}
	rc := filepath.Join(t.dir, "torrc")
	if err := os.WriteFile(rc, []byte(t.torrc()), 0o600); err != nil {
		return err
	}
	cmd := exec.Command(t.bin, "-f", rc)
	cmd.Dir = filepath.Dir(t.bin)
	configureChild(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	afterStart(cmd, "tor")
	exited := make(chan struct{})
	go func() {
		err := cmd.Wait()
		log.Printf("tor exited: %v", err)
		close(exited)
	}()
	t.mu.Lock()
	t.cmd, t.exited = cmd, exited
	t.mu.Unlock()
	log.Printf("tor started pid=%d", cmd.Process.Pid)
	return nil
}

func (t *Tor) stop() {
	t.mu.Lock()
	cmd, exited := t.cmd, t.exited
	t.cmd = nil
	t.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill() // tor keeps no state that needs a clean shutdown
	<-exited
}

// ForgetAddress deletes the onion keys so the next start gets a new address.
// Use it if the address was shared with a device you no longer trust.
func (t *Tor) ForgetAddress() error {
	wasRunning := t.running()
	t.stop()
	err := os.RemoveAll(t.hsDir())
	if wasRunning {
		t.setMsg("Creating a new private address…")
	}
	return err
}

// Run keeps tor running while PairAway is on and the node is running.
func (t *Tor) Run(ctx context.Context, store *Store, node *Node) {
	tk := time.NewTicker(3 * time.Second)
	defer tk.Stop()
	var nextTry time.Time
	failures := 0
	for {
		c := store.Get()
		want := c.Consented && c.PairAway && node.running()
		switch {
		case want && !t.running() && time.Now().After(nextTry):
			if err := t.start(); err != nil {
				failures++
				nextTry = time.Now().Add(time.Duration(1<<min(failures, 6)) * 10 * time.Second)
				t.setMsg("Could not start Tor: " + err.Error())
				log.Printf("tor start failed: %v", err)
			} else {
				t.setMsg("Connecting to Tor…")
			}
		case !want && t.running():
			t.stop()
			t.setMsg("")
		case want && t.running():
			failures = 0
			if t.Onion() != "" {
				t.setMsg("Ready")
			}
		case !want:
			t.setMsg("")
		}
		select {
		case <-ctx.Done():
			t.stop()
			return
		case <-tk.C:
		}
	}
}
