//go:build darwin || linux

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// configureChild puts monerod in its own process group so a Ctrl-C in a
// terminal doesn't kill it uncleanly; we stop it ourselves via RPC.
func configureChild(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// afterStart lowers a child's priority and records its PID. macOS has no job
// objects, so if this app crashes the next launch uses the PID file to stop
// the orphaned process before doing anything else (see reapOrphans).
func afterStart(cmd *exec.Cmd, name string) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 10)
	_ = os.WriteFile(pidFile(name), []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
}

func pidFile(name string) string { return filepath.Join(appBaseDir(), name+".pid") }

// reapOrphans stops a monerod or tor left behind by a crashed copy of this
// app. It only signals a PID if that process still has the expected name.
func reapOrphans() {
	for _, name := range []string{"monerod", "tor"} {
		b, err := os.ReadFile(pidFile(name))
		if err != nil {
			continue
		}
		_ = os.Remove(pidFile(name))
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || pid <= 1 {
			continue
		}
		out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "comm=").Output()
		if err != nil || filepath.Base(strings.TrimSpace(string(out))) != name {
			continue
		}
		_ = syscall.Kill(pid, syscall.SIGTERM) // both save state and exit on SIGTERM
	}
}

func freeDiskBytes(path string) (uint64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return 0, err
	}
	return uint64(s.Bavail) * uint64(s.Bsize), nil
}

var lockFile *os.File

// singleInstance takes an exclusive lock on a file in the data folder. The
// lock is released by the OS when the process exits, even on a crash.
func singleInstance() bool {
	_ = os.MkdirAll(appBaseDir(), 0o700)
	f, err := os.OpenFile(filepath.Join(appBaseDir(), "app.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return false
	}
	lockFile = f
	reapOrphans()
	return true
}

func appBaseDir() string {
	d, err := os.UserConfigDir() // macOS: ~/Library/Application Support
	if err != nil {
		return "./data"
	}
	return filepath.Join(d, "FreedomXMR")
}
