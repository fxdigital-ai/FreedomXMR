package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// Config is everything the user can change. It is stored as plain JSON next to
// the blockchain data so it is easy to inspect.
type Config struct {
	// Consented is set only when the user clicks "I understand, start" on the
	// first-run screen. Nothing is downloaded, synced or opened before that.
	Consented bool `json:"consented"`
	// Running is the user's desired state (Start / Pause button).
	Running bool `json:"running"`

	Prune          bool `json:"prune"`
	MaxThreads     int  `json:"max_threads"`
	UpLimitKBs     int  `json:"up_limit_kbs"`
	DownLimitKBs   int  `json:"down_limit_kbs"`
	InPeers        int  `json:"in_peers"`
	OutPeers       int  `json:"out_peers"`
	AllowIncoming  bool `json:"allow_incoming"`   // UPnP port mapping for 18080
	PublicRPC      bool `json:"public_rpc"`       // restricted RPC on 18089, advertised
	PairPhones     bool `json:"pair_phones"`      // restricted RPC on 18089, home network only, not advertised
	PairAway       bool `json:"pair_away"`        // same restricted RPC through a private Tor onion address
	PauseOnBattery bool `json:"pause_on_battery"` // laptops
	StartWithOS    bool `json:"start_with_windows"`

	DataDir string `json:"data_dir"`
}

func defaultConfig(base string) Config {
	threads := runtime.NumCPU() / 4
	if threads < 1 {
		threads = 1
	}
	return Config{
		Prune:          true,
		MaxThreads:     threads,
		UpLimitKBs:     1024,
		DownLimitKBs:   8192,
		InPeers:        32,
		OutPeers:       12,
		AllowIncoming:  true,
		PublicRPC:      false,
		PauseOnBattery: true,
		StartWithOS:    false,
		DataDir:        filepath.Join(base, "blockchain"),
	}
}

// validate clamps values to safe ranges so a bad edit cannot make the node
// eat the whole machine.
func (c *Config) validate() {
	clamp := func(v *int, lo, hi int) {
		if *v < lo {
			*v = lo
		}
		if *v > hi {
			*v = hi
		}
	}
	clamp(&c.MaxThreads, 1, runtime.NumCPU())
	clamp(&c.UpLimitKBs, 64, 1<<20)
	clamp(&c.DownLimitKBs, 256, 1<<20)
	clamp(&c.InPeers, 0, 256)
	clamp(&c.OutPeers, 4, 64)
}

type Store struct {
	mu   sync.Mutex
	path string
	cfg  Config
}

func loadStore(base string) (*Store, error) {
	s := &Store{path: filepath.Join(base, "config.json"), cfg: defaultConfig(base)}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, s.save()
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.cfg); err != nil {
		// Keep defaults but don't silently drop a broken file.
		_ = os.Rename(s.path, s.path+".broken")
		s.cfg = defaultConfig(base)
		return s, s.save()
	}
	if s.cfg.DataDir == "" {
		s.cfg.DataDir = filepath.Join(base, "blockchain")
	}
	s.cfg.validate()
	return s, nil
}

func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *Store) Update(fn func(*Config)) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.cfg)
	s.cfg.validate()
	return s.cfg, s.save()
}

func (s *Store) save() error {
	b, _ := json.MarshalIndent(s.cfg, "", "  ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
