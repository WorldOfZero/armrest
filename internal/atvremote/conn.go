package atvremote

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

// Default ports of the protocol.
const (
	RemotePort  = "6466"
	PairingPort = "6467"
)

// maxFrame is the largest message that the package accepts. The device
// sends only small messages to a remote that does not use voice.
const maxFrame = 1 << 20

// withPort adds port to addr if addr has no port.
func withPort(addr, port string) string {
	if _, _, err := net.SplitHostPort(addr); err == nil {
		return addr
	}
	return net.JoinHostPort(addr, port)
}

// dialTLS connects to addr with TLS and the client certificate. It does not
// verify the certificate of the device: the device has a self-signed
// certificate, and androidtvremote2 also does not verify it.
func dialTLS(ctx context.Context, addr string, cert tls.Certificate) (*tls.Conn, error) {
	d := net.Dialer{Timeout: 5 * time.Second}
	raw, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if tc, ok := raw.(*net.TCPConn); ok {
		// Go sets no-delay by default. Set it again, so that the intent is
		// clear: each key must go out at once.
		_ = tc.SetNoDelay(true)
	}
	c := tls.Client(raw, &tls.Config{
		Certificates:       []tls.Certificate{cert},
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS12,
	})
	hctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := c.HandshakeContext(hctx); err != nil {
		raw.Close()
		return nil, fmt.Errorf("tls handshake: %w", err)
	}
	return c, nil
}

// frame returns msg with its varint length prefix, ready for one Write.
func frame(msg []byte) []byte {
	b := make([]byte, 0, len(msg)+3)
	b = appendVarint(b, uint64(len(msg)))
	return append(b, msg...)
}

// readFrame reads one message with a varint length prefix.
func readFrame(r *bufio.Reader) ([]byte, error) {
	var n uint64
	for shift := 0; ; shift += 7 {
		if shift >= 64 {
			return nil, errors.New("frame: length varint is too long")
		}
		c, err := r.ReadByte()
		if err != nil {
			if shift > 0 && err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return nil, err
		}
		n |= uint64(c&0x7f) << shift
		if c < 0x80 {
			break
		}
	}
	if n > maxFrame {
		return nil, fmt.Errorf("frame: message of %d bytes is too large", n)
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	return b, nil
}
