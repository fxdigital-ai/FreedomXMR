package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// Disk needed before we agree to start (bytes). Pruned is ~1/3 of a full node
// plus headroom for growth.
const (
	minFreePruned = 150 << 30
	minFreeFull   = 350 << 30
)

type State string

const (
	StateNeedsConsent State = "needs_consent"
	StatePaused       State = "paused"
	StateBattery      State = "paused_on_battery"
	StateStarting     State = "starting"
	StateSyncing      State = "syncing"
	StateSynced       State = "synced"
	StateError        State = "error"
)

type Status struct {
	State     State     `json:"state"`
	Message   string    `json:"message"`
	Info      *NodeInfo `json:"info,omitempty"`
	FreeBytes uint64    `json:"free_bytes"`
	DataDir   string    `json:"data_dir"`
	PID       int       `json:"pid,omitempty"`
}

type Node struct {
	store   *Store
	monerod string // path to bundled monerod.exe
	logPath string

	mu       sync.Mutex
	cmd      *exec.Cmd
	exited   chan struct{}
	status   Status
	failures int
	nextTry  time.Time
	onChange func(Status)
}

func newNode(store *Store, monerod, logPath string) *Node {
	return &Node{store: store, monerod: monerod, logPath: logPath}
}

func (n *Node) Status() Status {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.status
}

func (n *Node) setStatus(s Status) {
	n.mu.Lock()
	changed := n.status.State != s.State || n.status.Message != s.Message
	n.status = s
	cb := n.onChange
	n.mu.Unlock()
	if changed && cb != nil {
		cb(s)
	}
}

func (n *Node) SetOnChange(fn func(Status)) {
	n.mu.Lock()
	n.onChange = fn
	n.mu.Unlock()
}

func (n *Node) running() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.cmd == nil {
		return false
	}
	select {
	case <-n.exited:
		return false
	default:
		return true
	}
}

// args builds the monerod command line from the config. Every flag here is a
// documented monerod option; nothing is hidden.
func monerodArgs(c Config, logPath string) []string {
	a := []string{
		"--non-interactive",
		"--data-dir", c.DataDir,
		"--log-file", logPath,
		"--log-level", "0",
		"--max-log-file-size", strconv.Itoa(10 << 20),
		"--max-log-files", "2",
		// Local unrestricted RPC for this app's status page only.
		"--rpc-bind-ip", "127.0.0.1",
		"--rpc-bind-port", "18081",
		"--no-zmq",
		"--enable-dns-blocklist",
		"--max-concurrency", strconv.Itoa(c.MaxThreads),
		"--prep-blocks-threads", strconv.Itoa(c.MaxThreads),
		"--limit-rate-up", strconv.Itoa(c.UpLimitKBs),
		"--limit-rate-down", strconv.Itoa(c.DownLimitKBs),
		"--in-peers", strconv.Itoa(c.InPeers),
		"--out-peers", strconv.Itoa(c.OutPeers),
	}
	if c.Prune {
		a = append(a, "--prune-blockchain", "--sync-pruned-blocks")
	}
	if !c.AllowIncoming {
		a = append(a, "--no-igd")
	} else {
		a = append(a, "--igd", "enabled")
	}
	// Restricted (wallet-only) RPC. Never the unrestricted one above.
	switch {
	case c.PublicRPC || c.PairPhones:
		a = append(a,
			"--rpc-restricted-bind-ip", "0.0.0.0",
			"--rpc-restricted-bind-port", strconv.Itoa(walletRPCPort),
			"--confirm-external-bind",
		)
	case c.PairAway: // only tor on this computer connects to it
		a = append(a,
			"--rpc-restricted-bind-ip", "127.0.0.1",
			"--rpc-restricted-bind-port", strconv.Itoa(walletRPCPort),
		)
	}
	if c.PublicRPC {
		a = append(a, "--public-node") // advertise to other nodes' wallets
	}
	return a
}

func (n *Node) start(c Config) error {
	if _, err := os.Stat(n.monerod); err != nil {
		return fmt.Errorf("monerod not found at %s (reinstall the app)", n.monerod)
	}
	if err := os.MkdirAll(c.DataDir, 0o700); err != nil {
		return err
	}
	need := uint64(minFreePruned)
	if !c.Prune {
		need = minFreeFull
	}
	if free, err := freeDiskBytes(c.DataDir); err == nil && free < need && !hasExistingDB(c.DataDir) {
		return fmt.Errorf("not enough free disk: %s free, %s needed", human(free), human(need))
	}
	if portInUse(18080) || portInUse(18081) {
		return fmt.Errorf("ports 18080/18081 are in use: another Monero node is probably already running on this computer")
	}

	cmd := exec.Command(n.monerod, monerodArgs(c, n.logPath)...)
	cmd.Dir = filepath.Dir(n.monerod)
	configureChild(cmd) // no console window, below-normal priority
	if err := cmd.Start(); err != nil {
		return err
	}
	afterStart(cmd, "monerod") // tie to a job object so it dies with us
	exited := make(chan struct{})
	go func() {
		err := cmd.Wait()
		log.Printf("monerod exited: %v", err)
		close(exited)
	}()
	n.mu.Lock()
	n.cmd, n.exited = cmd, exited
	n.mu.Unlock()
	log.Printf("monerod started pid=%d", cmd.Process.Pid)
	return nil
}

// stop asks monerod to exit cleanly, then kills it if it doesn't within 90s.
func (n *Node) stop() {
	n.mu.Lock()
	cmd, exited := n.cmd, n.exited
	n.mu.Unlock()
	if cmd == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = stopDaemon(ctx)
	cancel()
	select {
	case <-exited:
	case <-time.After(90 * time.Second):
		log.Printf("monerod did not stop in time, killing")
		_ = cmd.Process.Kill()
		<-exited
	}
	n.mu.Lock()
	n.cmd = nil
	n.mu.Unlock()
}

// Run is the supervisor loop. It reconciles the desired state (config +
// battery) with the actual process every few seconds.
func (n *Node) Run(ctx context.Context) {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		n.tick(ctx)
		select {
		case <-ctx.Done():
			n.stop()
			return
		case <-t.C:
		}
	}
}

func (n *Node) Kick() { go n.tick(context.Background()) }

var tickMu sync.Mutex

func (n *Node) tick(ctx context.Context) {
	tickMu.Lock()
	defer tickMu.Unlock()

	c := n.store.Get()
	free, _ := freeDiskBytes(existingParent(c.DataDir))
	base := Status{DataDir: c.DataDir, FreeBytes: free}

	onBattery := c.PauseOnBattery && onBatteryPower()
	want := c.Consented && c.Running && !onBattery
	isRunning := n.running()

	switch {
	case !c.Consented:
		base.State, base.Message = StateNeedsConsent, "Waiting for you to review and start"
	case want && !isRunning:
		if time.Now().Before(n.nextTry) {
			base.State = StateError
			base.Message = n.Status().Message
			break
		}
		if err := n.start(c); err != nil {
			n.failures++
			backoff := time.Duration(1<<min(n.failures, 6)) * 10 * time.Second
			n.nextTry = time.Now().Add(backoff)
			base.State, base.Message = StateError, err.Error()
			log.Printf("start failed: %v (retry in %s)", err, backoff)
		} else {
			base.State, base.Message = StateStarting, "Starting the Monero node"
		}
	case !want && isRunning:
		base.State, base.Message = StatePaused, "Stopping"
		n.setStatus(base)
		n.stop()
		fallthrough
	case !want:
		if onBattery && c.Running {
			base.State, base.Message = StateBattery, "Paused while on battery"
		} else {
			base.State, base.Message = StatePaused, "Paused"
		}
	default: // want && running
		ictx, cancel := context.WithTimeout(ctx, 3*time.Second)
		info, err := getInfo(ictx)
		cancel()
		if err != nil {
			base.State, base.Message = StateStarting, "Node is starting up"
		} else {
			n.failures = 0
			base.Info = info
			if info.Synchronized || (info.TargetHeight > 0 && info.Height >= info.TargetHeight) {
				base.State, base.Message = StateSynced, "Synced and helping the network"
			} else {
				base.State = StateSyncing
				base.Message = fmt.Sprintf("Syncing %s", syncPct(info))
			}
		}
	}
	n.mu.Lock()
	if n.cmd != nil && n.cmd.Process != nil {
		base.PID = n.cmd.Process.Pid
	}
	n.mu.Unlock()
	n.setStatus(base)
}

func syncPct(i *NodeInfo) string {
	if i.TargetHeight == 0 {
		return "(finding peers)"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(i.Height)/float64(i.TargetHeight))
}

func hasExistingDB(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "lmdb", "data.mdb"))
	return err == nil
}

func existingParent(p string) string {
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}

func human(b uint64) string {
	const g = 1 << 30
	return fmt.Sprintf("%.0f GB", float64(b)/g)
}
