//go:build linux

package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// onBatteryPower is true when a battery exists and no AC adapter is online.
func onBatteryPower() bool {
	supplies, _ := filepath.Glob("/sys/class/power_supply/*")
	hasBattery, acOnline := false, false
	for _, s := range supplies {
		t, _ := os.ReadFile(filepath.Join(s, "type"))
		switch strings.TrimSpace(string(t)) {
		case "Battery":
			hasBattery = true
		case "Mains", "USB":
			if o, _ := os.ReadFile(filepath.Join(s, "online")); strings.TrimSpace(string(o)) == "1" {
				acOnline = true
			}
		}
	}
	return hasBattery && !acOnline
}

// setStartWithOS writes or removes an XDG autostart entry.
func setStartWithOS(on bool) error {
	d, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	p := filepath.Join(d, "autostart", "freedomxmr.desktop")
	if !on {
		err := os.Remove(p)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	entry := "[Desktop Entry]\nType=Application\nName=FreedomXMR\nExec=\"" + exe + "\" --background\nX-GNOME-Autostart-enabled=true\n"
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(entry), 0o644)
}

func openBrowser(url string) { _ = exec.Command("xdg-open", url).Start() }

func showError(msg string) {
	log.Print(msg)
	_ = exec.Command("zenity", "--error", "--title=FreedomXMR", "--text="+msg).Run()
}
