package tlscert

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// fakeTailscaled serves the two LocalAPI paths on a Unix socket.
func fakeTailscaled(t *testing.T, notAfter time.Time) (string, *atomic.Int32) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "armrest.example.ts.net"},
		DNSNames: []string{"armrest.example.ts.net"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: notAfter}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	kb, _ := x509.MarshalECPrivateKey(key)
	pair := append(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	var certCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/localapi/v0/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "local-tailscaled.sock" {
			http.Error(w, "bad host", 403)
			return
		}
		w.Write([]byte(`{"CertDomains":["armrest.example.ts.net"],"Self":{"DNSName":"armrest.example.ts.net."}}`))
	})
	mux.HandleFunc("/localapi/v0/cert/armrest.example.ts.net", func(w http.ResponseWriter, r *http.Request) {
		certCalls.Add(1)
		if r.URL.Query().Get("type") != "pair" {
			http.Error(w, "type", 400)
			return
		}
		w.Write(pair)
	})
	sock := filepath.Join(t.TempDir(), "ts.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return sock, &certCalls
}

func TestLoadAndServe(t *testing.T) {
	sock, calls := fakeTailscaled(t, time.Now().Add(90*24*time.Hour))
	s := New(sock)
	if _, err := s.GetCertificate(nil); err == nil {
		t.Fatal("a certificate before Load")
	}
	if err := s.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	c, err := s.GetCertificate(nil)
	if err != nil || c == nil {
		t.Fatal(err)
	}
	if d, _ := s.Domain(context.Background()); d != "armrest.example.ts.net" {
		t.Errorf("domain = %q", d)
	}
	// A fresh certificate is not fetched again.
	s.Load(context.Background())
	if n := calls.Load(); n != 1 {
		t.Errorf("cert calls = %d, want 1", n)
	}
}

func TestRenewsNearTheEnd(t *testing.T) {
	sock, calls := fakeTailscaled(t, time.Now().Add(10*24*time.Hour))
	s := New(sock)
	s.Load(context.Background())
	s.Load(context.Background())
	if n := calls.Load(); n != 2 {
		t.Errorf("cert calls = %d, want 2 for a certificate near its end", n)
	}
}
