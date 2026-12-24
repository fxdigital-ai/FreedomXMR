// FreedomXMR: a small tray app that runs a Monero full
// node (monerod) with safe defaults so ordinary users can help the network.
//
// Principles: nothing starts before explicit consent, the tray icon is always
// visible while the node runs, resource use is capped, and there is no mining.
package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"

	"fyne.io/systray"
)

//go:embed assets/running.ico
var iconRunning []byte

//go:embed assets/paused.ico
var iconPaused []byte

var version = "dev"

func main() {
	background := flag.Bool("background", false, "start without opening the dashboard (used by Start when I log in)")
	flag.Parse()

	if !singleInstance() {
		// Already running: the tray icon is there. Nothing else to do.
		return
	}

	base := appBaseDir()
	if err := os.MkdirAll(base, 0o700); err != nil {
		showError("Cannot create data folder: " + err.Error())
		return
	}
	lf, err := os.OpenFile(filepath.Join(base, "supporter.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		log.SetOutput(lf)
	}
	log.Printf("FreedomXMR %s starting", version)

	store, err := loadStore(base)
	if err != nil {
		showError("Cannot read settings: " + err.Error())
		return
	}
	// Existing installs already have a blockchain folder; mark it so Delete
	// can remove only Monero's files after an upgrade.
	if c := store.Get(); hasExistingDB(c.DataDir) {
		_ = claimDataDir(c.DataDir)
	}
	if login, err := loadOrCreateRPCLogin(base); err != nil {
		showError("Cannot prepare node login: " + err.Error())
		return
	} else {
		setRPCLogin(login.user, login.pass)
	}

	exe, _ := os.Executable()
	monerod := filepath.Join(filepath.Dir(exe), monerodName)
	node := newNode(store, monerod, filepath.Join(base, "monerod.log"))

	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	quit := func() { systray.Quit() }

	ui, err := newUI(node, store, quit)
	if err != nil {
		showError("Cannot start dashboard: " + err.Error())
		return
	}
	tor := newTor(torBinary(), base)
	ui.tor = tor

	onReady := func() {
		systray.SetIcon(iconPaused)
		if runtime.GOOS != "darwin" {
			// On macOS the title would sit as text in the menu bar; the icon is enough.
			systray.SetTitle("FreedomXMR")
		}
		systray.SetTooltip("FreedomXMR")
		mStatus := systray.AddMenuItem("Starting…", "")
		mStatus.Disable()
		systray.AddSeparator()
		mOpen := systray.AddMenuItem("Open dashboard", "Status and settings")
		mToggle := systray.AddMenuItem("Pause node", "")
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quit (stops the node)", "")

		systray.SetOnTapped(func() { openBrowser(ui.URL()) })

		update := func(s Status) {
			c := store.Get()
			label := s.Message
			if s.Info != nil {
				label = fmt.Sprintf("%s · %d peers", s.Message, s.Info.IncomingConnection+s.Info.OutgoingConnection)
			}
			mStatus.SetTitle(label)
			systray.SetTooltip("FreedomXMR: " + label)
			switch s.State {
			case StateSyncing, StateSynced, StateStarting:
				systray.SetIcon(iconRunning)
			default:
				systray.SetIcon(iconPaused)
			}
			switch {
			case !c.Consented:
				mToggle.SetTitle("Review and start…")
			case c.Running:
				mToggle.SetTitle("Pause node")
			default:
				mToggle.SetTitle("Start node")
			}
		}
		node.SetOnChange(update)
		update(node.Status())

		wg.Add(1)
		go func() { defer wg.Done(); node.Run(ctx) }()
		wg.Add(1)
		go func() { defer wg.Done(); tor.Run(ctx, store, node) }()

		if !*background || !store.Get().Consented {
			openBrowser(ui.URL())
		}

		go func() {
			for {
				select {
				case <-mOpen.ClickedCh:
					openBrowser(ui.URL())
				case <-mToggle.ClickedCh:
					c := store.Get()
					if !c.Consented {
						openBrowser(ui.URL())
						continue
					}
					store.Update(func(c *Config) { c.Running = !c.Running })
					node.Kick()
					update(node.Status())
				case <-mQuit.ClickedCh:
					systray.Quit()
					return
				}
			}
		}()
	}

	onExit := func() {
		log.Printf("quitting; stopping monerod")
		cancel()
		wg.Wait()
	}

	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
		sig := <-ch
		log.Printf("received %s; stopping monerod and tor", sig)
		systray.Quit()
	}()

	systray.Run(onReady, onExit)
}
