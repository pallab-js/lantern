// Package ca generates Lantern's local root CA, mints per-host leaf
// certificates with SANs, and caches them in memory and on disk.
//
// The root CA key is written with 0600 permissions and the CA directory with
// 0700. Treat the CA key as a secret: possession allows minting trusted certs
// on this machine.
package ca

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// CA holds the root authority and a leaf-certificate cache.
type CA struct {
	mu        sync.Mutex
	cert      *x509.Certificate
	key       *ecdsa.PrivateKey
	certPEM   []byte
	dir       string
	leafCache map[string]*tls.Certificate
}

// LoadOrCreate loads an existing CA from dir (ca.crt + ca.key) or generates a
// new one and persists it with restrictive permissions.
func LoadOrCreate(dir string) (*CA, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create ca dir: %w", err)
	}
	certPath := filepath.Join(dir, "ca.crt")
	keyPath := filepath.Join(dir, "ca.key")

	certPEM, err := os.ReadFile(certPath)
	if err == nil {
		keyPEM, kerr := os.ReadFile(keyPath)
		if kerr != nil {
			return nil, fmt.Errorf("read ca key: %w", kerr)
		}
		return parseCA(dir, certPEM, keyPEM)
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read ca cert: %w", err)
	}

	// Generate a fresh CA.
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ca key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, fmt.Errorf("ca serial: %w", err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Lantern Local CA", Organization: []string{"Lantern"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("create ca cert: %w", err)
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("marshal ca key: %w", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return nil, fmt.Errorf("write ca cert: %w", err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return nil, fmt.Errorf("write ca key: %w", err)
	}
	return parseCA(dir, certPEM, keyPEM)
}

func parseCA(dir string, certPEM, keyPEM []byte) (*CA, error) {
	cb, _ := pem.Decode(certPEM)
	if cb == nil {
		return nil, fmt.Errorf("decode ca cert pem")
	}
	cert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse ca cert: %w", err)
	}
	kb, _ := pem.Decode(keyPEM)
	if kb == nil {
		return nil, fmt.Errorf("decode ca key pem")
	}
	key, err := x509.ParseECPrivateKey(kb.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse ca key: %w", err)
	}
	return &CA{
		cert: cert, key: key, certPEM: certPEM, dir: dir,
		leafCache: make(map[string]*tls.Certificate),
	}, nil
}

// CACertPEM returns the root certificate in PEM form (for the download page).
func (c *CA) CACertPEM() []byte { return c.certPEM }

// LeafForHost returns a TLS certificate for host, minting and caching it on
// first use. host may be a DNS name or an IP literal.
func (c *CA) LeafForHost(host string) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cert, ok := c.leafCache[host]; ok {
		return cert, nil
	}
	// Disk cache.
	if cert, err := c.loadLeafFromDisk(host); err == nil {
		c.leafCache[host] = cert
		return cert, nil
	}
	cert, err := c.mintLeaf(host)
	if err != nil {
		return nil, err
	}
	c.leafCache[host] = cert
	_ = c.saveLeafToDisk(host, cert)
	return cert, nil
}

func (c *CA) mintLeaf(host string) (*tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("leaf key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, fmt.Errorf("leaf serial: %w", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(1, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if ip := net.ParseIP(host); ip != nil {
		tmpl.IPAddresses = []net.IP{ip}
	} else {
		tmpl.DNSNames = []string{host}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, c.cert, &key.PublicKey, c.key)
	if err != nil {
		return nil, fmt.Errorf("mint leaf: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("marshal leaf key: %w", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("leaf keypair: %w", err)
	}
	return &tlsCert, nil
}

func (c *CA) leafPath(host string) string {
	sum := sha256.Sum256([]byte(host))
	return filepath.Join(c.dir, "leaves", hex.EncodeToString(sum[:])+".pem")
}

func (c *CA) saveLeafToDisk(host string, cert *tls.Certificate) error {
	if err := os.MkdirAll(filepath.Join(c.dir, "leaves"), 0o700); err != nil {
		return err
	}
	data := append(append([]byte{}, cert.Certificate[0]...), '\n')
	// Persist the private key alongside so the leaf survives restarts.
	keyDER, err := x509.MarshalECPrivateKey(cert.PrivateKey.(*ecdsa.PrivateKey))
	if err != nil {
		return err
	}
	data = append(data, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})...)
	return os.WriteFile(c.leafPath(host), data, 0o600)
}

func (c *CA) loadLeafFromDisk(host string) (*tls.Certificate, error) {
	data, err := os.ReadFile(c.leafPath(host))
	if err != nil {
		return nil, err
	}
	certBlock, rest := pem.Decode(data)
	if certBlock == nil {
		return nil, fmt.Errorf("no cert block")
	}
	keyBlock, _ := pem.Decode(rest)
	if keyBlock == nil {
		return nil, fmt.Errorf("no key block")
	}
	certPEM := pem.EncodeToMemory(certBlock)
	keyPEM := pem.EncodeToMemory(keyBlock)
	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	return &tlsCert, nil
}