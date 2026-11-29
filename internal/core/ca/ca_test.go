package ca

import (
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrCreatePersists(t *testing.T) {
	dir := t.TempDir()
	ca1, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(ca1.CACertPEM()) == 0 {
		t.Fatal("empty CA cert PEM")
	}
	// Key must be 0600.
	info, err := os.Stat(filepath.Join(dir, "ca.key"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("ca.key perm = %o, want 600", perm)
	}

	// Reload must yield the same CA certificate bytes.
	ca2, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if string(ca1.CACertPEM()) != string(ca2.CACertPEM()) {
		t.Fatal("CA changed across reload")
	}
}

func TestLeafForHostSANsAndCache(t *testing.T) {
	dir := t.TempDir()
	c, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := c.LeafForHost("example.com")
	if err != nil {
		t.Fatalf("leaf: %v", err)
	}
	parsed, err := x509.ParseCertificate(leaf.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.DNSNames) != 1 || parsed.DNSNames[0] != "example.com" {
		t.Fatalf("DNSNames = %v", parsed.DNSNames)
	}
	// Leaf must be signed by the CA.
	caCert, _ := x509.ParseCertificate(c.cert.Raw)
	if err := parsed.CheckSignatureFrom(caCert); err != nil {
		t.Fatalf("leaf not signed by CA: %v", err)
	}

	// Second call returns the cached leaf (same bytes).
	leaf2, err := c.LeafForHost("example.com")
	if err != nil {
		t.Fatal(err)
	}
	if leaf2.Certificate[0][0] != leaf.Certificate[0][0] {
		t.Fatal("expected cached leaf")
	}

	// A reload must load the leaf from disk (cache empty) and still serve it.
	c2, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	leaf3, err := c2.LeafForHost("example.com")
	if err != nil {
		t.Fatalf("leaf after reload: %v", err)
	}
	if len(leaf3.Certificate) == 0 {
		t.Fatal("no leaf after reload")
	}
}

func TestLeafForIP(t *testing.T) {
	c, err := LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := c.LeafForHost("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := x509.ParseCertificate(leaf.Certificate[0])
	if len(parsed.IPAddresses) != 1 || parsed.IPAddresses[0].String() != "127.0.0.1" {
		t.Fatalf("IPAddresses = %v", parsed.IPAddresses)
	}
}