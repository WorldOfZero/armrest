// Package tlscert gets the TLS certificate of the MagicDNS name of this node
// from tailscaled, over the LocalAPI socket that a Tailscale sidecar shares
// ([[tsnet-certificate]]). The server then serves HTTPS with it on the
// tailnet and on its LAN address, so a guest on the LAN gets a valid
// certificate through the local DNS record of the name.
//
// tailscaled gives a certificate to root, or to the user id in its
// TS_PERMIT_CERT_UID environment variable.
package tlscert

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// renewBefore is the time before the end of a certificate when Source gets
// a new one. tailscaled renews its certificates 30 days before the end.
const renewBefore = 20 * 24 * time.Hour

// Source gets and keeps the certificate.
type Source struct {
	client *http.Client
	now    func() time.Time

	mu     sync.Mutex
	domain string
	cert   *tls.Certificate
	leaf   *x509.Certificate
}

// New returns a Source that talks to tailscaled on the Unix socket.
func New(socket string) *Source {
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}}
	return &Source{client: &http.Client{Transport: tr, Timeout: 60 * time.Second}, now: time.Now}
}

func (s *Source) get(ctx context.Context, path string) ([]byte, error) {
	// The LocalAPI checks this host name.
	req, err := http.NewRequestWithContext(ctx, "GET", "http://local-tailscaled.sock"+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("tailscaled %s: %s: %s", path, resp.Status, strings.TrimSpace(string(b)))
	}
	return b, nil
}

// Domain returns the MagicDNS name of the node that has a certificate,
// such as armrest.example.ts.net.
func (s *Source) Domain(ctx context.Context) (string, error) {
	s.mu.Lock()
	d := s.domain
	s.mu.Unlock()
	if d != "" {
		return d, nil
	}
	b, err := s.get(ctx, "/localapi/v0/status")
	if err != nil {
		return "", err
	}
	var st struct {
		CertDomains []string
		Self        struct{ DNSName string }
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return "", err
	}
	if len(st.CertDomains) == 0 {
		return "", errors.New("tailscaled: no certificate domain; turn on HTTPS certificates in the admin console of the tailnet")
	}
	s.mu.Lock()
	s.domain = st.CertDomains[0]
	s.mu.Unlock()
	return st.CertDomains[0], nil
}

// Load gets the certificate now, if the one in memory is missing or near
// its end.
func (s *Source) Load(ctx context.Context) error {
	s.mu.Lock()
	fresh := s.leaf != nil && s.now().Add(renewBefore).Before(s.leaf.NotAfter)
	s.mu.Unlock()
	if fresh {
		return nil
	}
	d, err := s.Domain(ctx)
	if err != nil {
		return err
	}
	b, err := s.get(ctx, "/localapi/v0/cert/"+d+"?type=pair")
	if err != nil {
		return err
	}
	// The answer is the key and the certificate chain, as PEM, in one body.
	cert, err := tls.X509KeyPair(b, b)
	if err != nil {
		return fmt.Errorf("tailscaled: certificate: %w", err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.cert, s.leaf = &cert, leaf
	s.mu.Unlock()
	return nil
}

// Keep loads the certificate again every 12 hours until ctx ends, so a
// renewed certificate takes effect without a restart.
func (s *Source) Keep(ctx context.Context, logf func(string, ...any)) {
	t := time.NewTicker(12 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Load(ctx); err != nil {
				logf("tlscert: %v", err)
			}
		}
	}
}

// GetCertificate is for tls.Config. It serves the certificate in memory,
// for any server name: guests reach the server by the same name through the
// local DNS record.
func (s *Source) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cert == nil {
		return nil, errors.New("tlscert: no certificate yet")
	}
	return s.cert, nil
}
