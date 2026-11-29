package core

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/pallab-js/lantern/internal/core/ca"
	"github.com/pallab-js/lantern/internal/core/settings"
	"github.com/pallab-js/lantern/internal/core/store"
)

// DataDir returns the directory holding settings.json, the CA and the project.
func (c *Core) DataDir() string { return c.dataDir }

// Settings loads the persisted preferences, returning defaults on a fresh install.
func (c *Core) Settings() (settings.Settings, error) { return c.settings.Load() }

// ProxyConfig returns the listener configuration derived from saved settings.
func (c *Core) ProxyConfig() (ProxyConfig, error) {
	s, err := c.settings.Load()
	if err != nil {
		return ProxyConfig{}, err
	}
	return proxyConfigFrom(s), nil
}

func proxyConfigFrom(s settings.Settings) ProxyConfig {
	return ProxyConfig{
		ListenAddr:  s.ListenAddr,
		Upstream:    s.Upstream,
		PassThrough: append([]string(nil), s.PassThrough...),
		MaxBodySize: s.MaxBodySize,
	}
}

// SaveSettings persists preferences and restarts a running proxy when a
// listener-related field changed, so edits take effect immediately.
func (c *Core) SaveSettings(in settings.Settings) error {
	old, err := c.settings.Load()
	if err != nil {
		old = settings.Default()
	}
	if err := c.settings.Save(in); err != nil {
		return err
	}
	next, err := c.settings.Load()
	if err != nil {
		return err
	}
	changed := old.ListenAddr != next.ListenAddr || old.Upstream != next.Upstream ||
		old.MaxBodySize != next.MaxBodySize || !slices.Equal(old.PassThrough, next.PassThrough)
	if changed && c.ProxyStatus().Running {
		if err := c.StopProxy(); err != nil {
			return err
		}
		return c.StartProxy(proxyConfigFrom(next))
	}
	return nil
}

// applyRetention runs configured pruning once when a project is opened. Errors
// are non-fatal: a full disk must not prevent the proxy from starting.
func (c *Core) applyRetention(st *store.Store) {
	s, err := c.settings.Load()
	if err != nil || !s.PruneOnStart {
		return
	}
	var age time.Duration
	if s.RetentionDays > 0 {
		age = time.Duration(s.RetentionDays) * 24 * time.Hour
	}
	_, _ = st.PruneHistory(age, s.RetentionMaxRows)
}

// CACertPEM returns the root CA certificate in PEM form for export. It loads
// (or creates) the CA even when the proxy is not running.
func (c *Core) CACertPEM() (string, error) {
	c.mu.Lock()
	authority := c.ca
	c.mu.Unlock()
	if authority == nil {
		var err error
		authority, err = ca.LoadOrCreate(filepath.Join(c.dataDir, "ca"))
		if err != nil {
			return "", err
		}
	}
	return string(authority.CACertPEM()), nil
}

// StorageInfo reports the project database size and request count. When the
// proxy is stopped it reports the file size without creating a database.
func (c *Core) StorageInfo() (store.StorageInfo, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st != nil {
		return st.StorageInfo()
	}
	path := c.projectPath()
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return store.StorageInfo{Path: path}, nil
	}
	if err != nil {
		return store.StorageInfo{}, fmt.Errorf("stat project: %w", err)
	}
	return store.StorageInfo{Path: path, SizeBytes: info.Size()}, nil
}

// PruneHistory applies the saved retention rules to the open project.
func (c *Core) PruneHistory() (int64, error) {
	s, err := c.settings.Load()
	if err != nil {
		return 0, err
	}
	var age time.Duration
	if s.RetentionDays > 0 {
		age = time.Duration(s.RetentionDays) * 24 * time.Hour
	}
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return 0, os.ErrNotExist
	}
	return st.PruneHistory(age, s.RetentionMaxRows)
}

// Vacuum compacts the open project database.
func (c *Core) Vacuum() error {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return os.ErrNotExist
	}
	return st.Vacuum()
}
