package main

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strconv"

	"rsc.io/qr"
)

// Phone wallet pairing (home network).
//
// When PairPhones is on, monerod also serves its *restricted* RPC on port
// 18089 on the local network. Restricted RPC is the wallet-facing mode public
// nodes use: wallets can sync, query height and fees, and broadcast
// transactions, but it can't stop the node, change settings, start mining or
// see other users' data. It is not advertised (--public-node is only added by
// the separate PublicRPC setting), and the port is never mapped on the
// router, so it is reachable from devices on the same network only.
const walletRPCPort = 18089

// lanAddresses lists this computer's private IPv4 addresses (home network),
// best first. Public, loopback and link-local addresses are skipped so a
// QR code never points a phone at the internet.
func lanAddresses() []string {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if ip4 := ipn.IP.To4(); ip4 != nil && ip4.IsPrivate() {
				out = append(out, ip4.String())
			}
		}
	}
	// 192.168.x.x is the usual home router range; prefer it over VPN/Docker ranges.
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	return out
}

func rank(ip string) int {
	switch {
	case len(ip) > 8 && ip[:8] == "192.168.":
		return 0
	case len(ip) > 3 && ip[:3] == "10.":
		return 1
	default:
		return 2
	}
}

// nodeAddress is what a wallet needs: host:port. Every Monero wallet with a
// custom-node setting (Cake, Monerujo, Stack, Feather, FreedomX, GUI, CLI)
// accepts this form.
func nodeAddress(ip string) string { return net.JoinHostPort(ip, strconv.Itoa(walletRPCPort)) }

func qrDataURL(text string) (string, error) {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", err
	}
	c.Scale = 6
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(c.PNG()), nil
}

type pairInfo struct {
	Enabled   bool       `json:"enabled"`
	Running   bool       `json:"running"`
	Addresses []pairAddr `json:"addresses"`

	AwayEnabled bool      `json:"away_enabled"`
	AwayStatus  string    `json:"away_status"`
	Onion       *pairAddr `json:"onion,omitempty"`
}

type pairAddr struct {
	Address string `json:"address"`
	QR      string `json:"qr"`
}

func (u *UI) getPair(w http.ResponseWriter, r *http.Request) {
	c := u.store.Get()
	info := pairInfo{Enabled: c.PairPhones, Running: u.node.running()}
	if c.PairPhones {
		for _, ip := range lanAddresses() {
			a := nodeAddress(ip)
			q, err := qrDataURL(a)
			if err != nil {
				http.Error(w, fmt.Sprint("qr: ", err), http.StatusInternalServerError)
				return
			}
			info.Addresses = append(info.Addresses, pairAddr{Address: a, QR: q})
		}
	}
	info.AwayEnabled = c.PairAway
	if c.PairAway && u.tor != nil {
		info.AwayStatus = u.tor.Message()
		if !info.Running {
			info.AwayStatus = "Starts when the node is running"
		}
		if a := u.tor.Onion(); a != "" && u.tor.running() {
			q, err := qrDataURL(a)
			if err != nil {
				http.Error(w, fmt.Sprint("qr: ", err), http.StatusInternalServerError)
				return
			}
			info.Onion = &pairAddr{Address: a, QR: q}
		}
	}
	writeJSON(w, info)
}

func (u *UI) postNewOnion(w http.ResponseWriter, r *http.Request) {
	if u.tor == nil {
		http.Error(w, "tor not available", http.StatusServiceUnavailable)
		return
	}
	if err := u.tor.ForgetAddress(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}
