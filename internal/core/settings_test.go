package core

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pallab-js/lantern/internal/core/settings"
)

func TestCoreSettingsAndInfo(t *testing.T) {
	c := NewWithDataDir(t.TempDir())

	got, err := c.Settings()
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	if got.ListenAddr != settings.DefaultListenAddr {
		t.Fatalf("default addr = %q", got.ListenAddr)
	}

	want := settings.Default()
	want.ListenAddr = "127.0.0.1:9091"
	want.Theme = "light"
	want.RetentionDays = 3
	if err := c.SaveSettings(want); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	got, err = c.Settings()
	if err != nil || got.ListenAddr != want.ListenAddr || got.Theme != "light" {
		t.Fatalf("reload settings: got %+v, err %v", got, err)
	}
	cfg, err := c.ProxyConfig()
	if err != nil || cfg.ListenAddr != want.ListenAddr {
		t.Fatalf("proxy config: got %+v, err %v", cfg, err)
	}

	bad := want
	bad.ListenAddr = "nope"
	if err := c.SaveSettings(bad); err == nil {
		t.Fatal("expected invalid settings to be rejected")
	}

	pem, err := c.CACertPEM()
	if err != nil || !strings.HasPrefix(pem, "-----BEGIN CERTIFICATE-----") {
		t.Fatalf("CA PEM: %q, err %v", pem, err)
	}
	info, err := c.StorageInfo()
	if err != nil {
		t.Fatalf("storage info: %v", err)
	}
	if info.Path != filepath.Join(c.DataDir(), "project.lantern") {
		t.Fatalf("storage path = %q", info.Path)
	}
	if err := c.Vacuum(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("vacuum without a project = %v", err)
	}
	if _, err := c.PruneHistory(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("prune without a project = %v", err)
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestSaveSettingsRestartsRunningProxy(t *testing.T) {
	dir := t.TempDir()
	c := NewWithDataDir(dir)
	s := settings.Default()
	s.ListenAddr = freeAddr(t)
	if err := c.SaveSettings(s); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	cfg, err := c.ProxyConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.ProjectPath = filepath.Join(dir, "project.lantern")
	if err := c.StartProxy(cfg); err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	t.Cleanup(func() { _ = c.StopProxy() })

	if !c.ProxyStatus().Running {
		t.Fatal("proxy should be running")
	}

	next := s
	next.ListenAddr = freeAddr(t)
	next.PassThrough = []string{"*.example.com"}
	if err := c.SaveSettings(next); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	after := c.ProxyStatus()
	if !after.Running {
		t.Fatal("proxy should be running after settings change")
	}
	if _, port, err := net.SplitHostPort(after.Addr); err != nil || port == "" || port == "0" {
		t.Fatalf("unexpected restarted address %q: %v", after.Addr, err)
	}
}
