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

// afterStart lowers monerod's priority and records its PID. macOS has no job
// objects, so if this app crashes the next launch uses the PID file to stop
// the orphaned monerod before doing anything else (see reapOrphan).
func afterStart(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 10)
	_ = os.WriteFile(pidFile(), []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
}

func pidFile() string { return filepath.Join(appBaseDir(), "monerod.pid") }

// reapOrphan stops a monerod left behind by a crashed copy of this app. It
// only signals the PID if that process is still a monerod.
func reapOrphan() {
	b, err := os.ReadFile(pidFile())
	if err != nil {
		return
	}
	_ = os.Remove(pidFile())
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 1 {
		return
	}
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "comm=").Output()
	if err != nil || filepath.Base(strings.TrimSpace(string(out))) != "monerod" {
		return
	}
	_ = syscall.Kill(pid, syscall.SIGTERM) // monerod saves and exits on SIGTERM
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
	reapOrphan()
	return true
}

func appBaseDir() string {
	d, err := os.UserConfigDir() // macOS: ~/Library/Application Support
	if err != nil {
		return "./data"
	}
	return filepath.Join(d, "FreedomXMR")
}
