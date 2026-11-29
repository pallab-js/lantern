// Package settings persists Lantern's local preferences as a small JSON file.
// It belongs to the Wails-free core so a future headless adapter can share it.
// No secrets are stored here; the file is still private (0600) by default.
package settings

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Settings is the complete set of user-editable preferences. Retention values
// of zero disable pruning; PassThrough contains host globs that bypass MITM.
type Settings struct {
	ListenAddr       string   `json:"listenAddr"`
	Upstream         string   `json:"upstream"`
	PassThrough      []string `json:"passThrough"`
	MaxBodySize      int64    `json:"maxBodySize"`
	AutoStartProxy   bool     `json:"autoStartProxy"`
	RetentionDays    int      `json:"retentionDays"`
	RetentionMaxRows int64    `json:"retentionMaxRows"`
	PruneOnStart     bool     `json:"pruneOnStart"`
	Theme            string   `json:"theme"`
}

const (
	// DefaultListenAddr keeps the proxy bound to loopback unless changed.
	DefaultListenAddr = "127.0.0.1:8080"
	// DefaultTheme is the first-class theme; light is a token swap.
	DefaultTheme = "dark"
)

// Default returns the safe out-of-the-box settings. Retention is opt-in so the
// app never deletes captured traffic without the user asking for it.
func Default() Settings {
	return Settings{
		ListenAddr:     DefaultListenAddr,
		AutoStartProxy: true,
		Theme:          DefaultTheme,
	}
}

// Normalize fills blanks, clamps negative numbers, deduplicates host globs and
// canonicalizes the theme. It never rejects input; call Validate afterward.
func Normalize(s Settings) Settings {
	s.ListenAddr = strings.TrimSpace(s.ListenAddr)
	if s.ListenAddr == "" {
		s.ListenAddr = DefaultListenAddr
	}
	s.Upstream = strings.TrimSpace(s.Upstream)
	s.Theme = strings.ToLower(strings.TrimSpace(s.Theme))
	if s.Theme != "dark" && s.Theme != "light" {
		s.Theme = DefaultTheme
	}
	if s.MaxBodySize < 0 {
		s.MaxBodySize = 0
	}
	if s.RetentionDays < 0 {
		s.RetentionDays = 0
	}
	if s.RetentionMaxRows < 0 {
		s.RetentionMaxRows = 0
	}
	seen := make(map[string]bool, len(s.PassThrough))
	globs := make([]string, 0, len(s.PassThrough))
	for _, p := range s.PassThrough {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		globs = append(globs, p)
	}
	if s.PassThrough != nil && len(globs) == 0 {
		s.PassThrough = []string{}
	} else {
		s.PassThrough = globs
	}
	return s
}

// Validate checks fields that cannot be repaired automatically.
func Validate(s Settings) error {
	if err := validateAddr("listen address", s.ListenAddr); err != nil {
		return err
	}
	if s.Upstream != "" {
		if err := validateAddr("upstream proxy", s.Upstream); err != nil {
			return err
		}
	}
	if s.MaxBodySize < 0 {
		return fmt.Errorf("max body size must not be negative")
	}
	if s.RetentionDays < 0 {
		return fmt.Errorf("retention days must not be negative")
	}
	if s.RetentionMaxRows < 0 {
		return fmt.Errorf("retention row limit must not be negative")
	}
	if s.Theme != "dark" && s.Theme != "light" {
		return fmt.Errorf("unknown theme %q", s.Theme)
	}
	return nil
}

func validateAddr(name, addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid %s %q: %w", name, addr, err)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("invalid %s %q: port must be 1-65535", name, addr)
	}
	return nil
}

// Store reads and writes the settings file. Writes are atomic: a temp file in
// the same directory is renamed over the target only after a successful write.
type Store struct {
	path string
}

// New creates a store for path without touching the filesystem.
func New(path string) *Store { return &Store{path: path} }

// Path returns the settings file path.
func (s *Store) Path() string { return s.path }

// Load returns saved settings, or defaults when the file does not exist yet.
func (s *Store) Load() (Settings, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return Default(), nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("read settings: %w", err)
	}
	var stored Settings
	if err := json.Unmarshal(data, &stored); err != nil {
		return Settings{}, fmt.Errorf("parse settings: %w", err)
	}
	out := Normalize(stored)
	if err := Validate(out); err != nil {
		return Settings{}, err
	}
	return out, nil
}

// Save validates and atomically persists settings with 0600 permissions.
func (s *Store) Save(in Settings) error {
	out := Normalize(in)
	if err := Validate(out); err != nil {
		return err
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp settings: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod settings: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write settings: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync settings: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close settings: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return fmt.Errorf("replace settings: %w", err)
	}
	return nil
}
