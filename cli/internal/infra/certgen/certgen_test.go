package certgen

import (
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureCertCreates(t *testing.T) {
	dir := t.TempDir()
	g := New()

	created, err := g.EnsureCert(dir, "localhost", false)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected created=true on first run")
	}

	certBytes, err := os.ReadFile(filepath.Join(dir, "cert.pem"))
	if err != nil {
		t.Fatal(err)
	}
	keyInfo, err := os.Stat(filepath.Join(dir, "key.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if keyInfo.Mode().Perm() != 0o600 {
		t.Errorf("key.pem mode: got %o, want 0600", keyInfo.Mode().Perm())
	}
	certInfo, _ := os.Stat(filepath.Join(dir, "cert.pem"))
	if certInfo.Mode().Perm() != 0o644 {
		t.Errorf("cert.pem mode: got %o, want 0644", certInfo.Mode().Perm())
	}

	block, _ := pem.Decode(certBytes)
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	wantDNS := map[string]bool{"localhost": false, "*.localhost": false}
	for _, n := range cert.DNSNames {
		if _, ok := wantDNS[n]; ok {
			wantDNS[n] = true
		}
	}
	for n, found := range wantDNS {
		if !found {
			t.Errorf("missing DNS SAN: %s", n)
		}
	}
	loopback := net.ParseIP("127.0.0.1")
	hasLoopback := false
	for _, ip := range cert.IPAddresses {
		if ip.Equal(loopback) {
			hasLoopback = true
		}
	}
	if !hasLoopback {
		t.Error("missing IP SAN: 127.0.0.1")
	}
}

func TestEnsureCertSkipsExisting(t *testing.T) {
	dir := t.TempDir()
	g := New()
	if _, err := g.EnsureCert(dir, "localhost", false); err != nil {
		t.Fatal(err)
	}
	created, err := g.EnsureCert(dir, "localhost", false)
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("expected created=false on second run")
	}
}

func TestEnsureCertForceOverwrites(t *testing.T) {
	dir := t.TempDir()
	g := New()
	if _, err := g.EnsureCert(dir, "localhost", false); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(filepath.Join(dir, "cert.pem"))
	created, err := g.EnsureCert(dir, "localhost", true)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected created=true with force")
	}
	second, _ := os.ReadFile(filepath.Join(dir, "cert.pem"))
	if string(first) == string(second) {
		t.Fatal("force did not overwrite")
	}
}
