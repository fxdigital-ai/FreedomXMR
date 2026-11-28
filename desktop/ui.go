package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

//go:embed web
var webFS embed.FS

// UI is a dashboard served on 127.0.0.1 only, on a random port, guarded by a
// per-launch token so other local pages/processes can't drive it (and DNS
// rebinding is blocked by the Host check).
type UI struct {
	node  *Node
	store *Store
	token string
	addr  string
	quit  func()
	srv   *http.Server
	tor   *Tor // set by main; nil in tests
}

func newUI(node *Node, store *Store, quit func()) (*UI, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	u := &UI{node: node, store: store, token: hex.EncodeToString(b), addr: ln.Addr().String(), quit: quit}
	mux := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServer(http.FS(static)))
	mux.HandleFunc("GET /api/status", u.auth(u.getStatus))
	mux.HandleFunc("GET /api/config", u.auth(u.getConfig))
	mux.HandleFunc("POST /api/config", u.auth(u.postConfig))
	mux.HandleFunc("POST /api/consent", u.auth(u.postConsent))
	mux.HandleFunc("GET /api/pair", u.auth(u.getPair))
	mux.HandleFunc("POST /api/pair/new-address", u.auth(u.postNewOnion))
	mux.HandleFunc("POST /api/start", u.auth(u.setRunning(true)))
	mux.HandleFunc("POST /api/pause", u.auth(u.setRunning(false)))
	mux.HandleFunc("POST /api/delete-data", u.auth(u.deleteData))
	mux.HandleFunc("POST /api/quit", u.auth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]bool{"ok": true})
		go u.quit()
	}))
	u.srv = &http.Server{Handler: u.hostCheck(mux), ReadHeaderTimeout: 5 * time.Second}
	go u.srv.Serve(ln)
	return u, nil
}

// URL carries the token in the fragment so it never hits logs or Referer; the
// page reads it and sends it as a header.
func (u *UI) URL() string { return fmt.Sprintf("http://%s/#%s", u.addr, u.token) }

func (u *UI) hostCheck(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != u.addr {
			http.Error(w, "bad host", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		h.ServeHTTP(w, r)
	})
}

func (u *UI) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Token")), []byte(u.token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (u *UI) getStatus(w http.ResponseWriter, r *http.Request) {
	c := u.store.Get()
	writeJSON(w, map[string]any{
		"status":    u.node.Status(),
		"running":   c.Running,
		"consented": c.Consented,
		"args":      monerodArgs(c, u.node.logPath),
		"log_path":  u.node.logPath,
	})
}

func (u *UI) getConfig(w http.ResponseWriter, r *http.Request) { writeJSON(w, u.store.Get()) }

func (u *UI) postConfig(w http.ResponseWriter, r *http.Request) {
	var in Config
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	before := u.store.Get()
	c, err := u.store.Update(func(c *Config) {
		// Consent and running state are changed only via their own endpoints.
		in.Consented, in.Running = c.Consented, c.Running
		if in.DataDir == "" {
			in.DataDir = c.DataDir
		}
		*c = in
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if before.StartWithOS != c.StartWithOS {
		_ = setStartWithOS(c.StartWithOS)
	}
	// Restart so new flags take effect.
	if c.Running && u.node.running() && fmt.Sprint(monerodArgs(before, "")) != fmt.Sprint(monerodArgs(c, "")) {
		go func() { u.node.stop(); u.node.Kick() }()
	}
	writeJSON(w, c)
}

func (u *UI) postConsent(w http.ResponseWriter, r *http.Request) {
	// The consent screen shows two choices next to the Start button. A missing
	// field keeps the current setting.
	var in struct {
		StartWithOS   *bool `json:"start_with_os"`
		AllowIncoming *bool `json:"allow_incoming"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil && err != io.EOF {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	c, err := u.store.Update(func(c *Config) {
		c.Consented, c.Running = true, true
		if in.StartWithOS != nil {
			c.StartWithOS = *in.StartWithOS
		}
		if in.AllowIncoming != nil {
			c.AllowIncoming = *in.AllowIncoming
		}
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = setStartWithOS(c.StartWithOS)
	u.node.Kick()
	writeJSON(w, c)
}

func (u *UI) setRunning(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := u.store.Update(func(c *Config) { c.Running = on })
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		u.node.Kick()
		writeJSON(w, c)
	}
}

func (u *UI) deleteData(w http.ResponseWriter, r *http.Request) {
	if u.node.running() {
		http.Error(w, "pause the node first", http.StatusConflict)
		return
	}
	c := u.store.Get()
	if err := os.RemoveAll(c.DataDir); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func portInUse(port int) bool {
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return true
	}
	ln.Close()
	return false
}
