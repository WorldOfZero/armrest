package atvremote

import (
	"bufio"
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// pairingTimeout is the time that Pair waits for each answer of the device.
// The wait for the code has no limit other than ctx.
const pairingTimeout = 10 * time.Second

// ErrBadCode tells that the pairing code is not the code on the screen.
var ErrBadCode = errors.New("atvremote: the pairing code does not match")

// Pair pairs Armrest with the device at addr, once. If addr has no port,
// Pair uses port 6467. Pair makes the client certificate in stateDir if it
// does not exist. The device then shows a code of 6 hex digits on the
// screen. Pair calls code to get it from the person.
//
// After Pair returns nil, the device accepts the client certificate on
// port 6466, and a Shield with the same stateDir can connect.
func Pair(ctx context.Context, addr string, stateDir string, code func(ctx context.Context) (string, error)) error {
	cert, err := loadOrCreateCert(stateDir)
	if err != nil {
		return fmt.Errorf("client certificate: %w", err)
	}
	conn, err := dialTLS(ctx, withPort(addr, PairingPort), cert)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	r := bufio.NewReader(conn)
	send := func(m *outerMessage) error {
		m.ProtocolVersion = 2
		m.Status = statusOK
		_ = conn.SetWriteDeadline(time.Now().Add(pairingTimeout))
		_, err := conn.Write(frame(m.marshal()))
		return err
	}
	recv := func(what string) (*outerMessage, error) {
		_ = conn.SetReadDeadline(time.Now().Add(pairingTimeout))
		b, err := readFrame(r)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("wait for %s: %w", what, err)
		}
		var m outerMessage
		if err := m.unmarshal(b); err != nil {
			return nil, fmt.Errorf("decode %s: %w", what, err)
		}
		if m.Status != statusOK {
			if m.Status == statusBadSecret {
				return nil, ErrBadCode
			}
			return nil, fmt.Errorf("device answered status %d to the %s step", m.Status, what)
		}
		return &m, nil
	}

	if err := send(&outerMessage{PairingRequest: &pairingRequest{ServiceName: "atvremote", ClientName: "Armrest"}}); err != nil {
		return err
	}
	m, err := recv("pairing request ack")
	if err != nil {
		return err
	}
	if m.PairingRequestAck == nil {
		return errors.New("device did not acknowledge the pairing request")
	}
	hexCode := encoding{Type: encodingHexadecimal, SymbolLength: 6}
	if err := send(&outerMessage{Options: &options{InputEncodings: []encoding{hexCode}, PreferredRole: roleInput}}); err != nil {
		return err
	}
	if m, err = recv("options"); err != nil {
		return err
	}
	if m.Options == nil {
		return errors.New("device did not send its options")
	}
	if err := send(&outerMessage{Configuration: &configuration{Encoding: hexCode, ClientRole: roleInput}}); err != nil {
		return err
	}
	if m, err = recv("configuration ack"); err != nil {
		return err
	}
	if !m.ConfigurationAck {
		return errors.New("device did not acknowledge the configuration")
	}

	// The device now shows the code.
	_ = conn.SetReadDeadline(time.Time{})
	c, err := code(ctx)
	if err != nil {
		return err
	}
	peers := conn.ConnectionState().PeerCertificates
	if len(peers) == 0 {
		return errors.New("device sent no certificate")
	}
	serverKey, ok := peers[0].PublicKey.(*rsa.PublicKey)
	if !ok {
		return errors.New("device certificate has no RSA key")
	}
	secret, err := pairingSecret(&cert.PrivateKey.(*rsa.PrivateKey).PublicKey, serverKey, c)
	if err != nil {
		return err
	}
	if err := send(&outerMessage{Secret: secret}); err != nil {
		return err
	}
	if m, err = recv("secret ack"); err != nil {
		return err
	}
	if !m.HasSecretAck {
		return errors.New("device did not acknowledge the secret")
	}
	return nil
}

// pairingSecret computes the secret of the pairing, as pairing.py of
// androidtvremote2 does. It is SHA-256 over the client modulus, the client
// exponent, the server modulus, the server exponent (each as big-endian
// bytes with no leading zeros), and the bytes of the code after the first
// byte. The first byte of the hash must be equal to the first byte of the
// code. Else the code is wrong, and pairingSecret returns ErrBadCode.
func pairingSecret(client, server *rsa.PublicKey, code string) ([]byte, error) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return nil, fmt.Errorf("%w: the code must have 6 hex digits", ErrBadCode)
	}
	codeBytes, err := hex.DecodeString(code)
	if err != nil {
		return nil, fmt.Errorf("%w: the code must have 6 hex digits", ErrBadCode)
	}
	h := sha256.New()
	h.Write(client.N.Bytes())
	h.Write(minimalBytes(client.E))
	h.Write(server.N.Bytes())
	h.Write(minimalBytes(server.E))
	h.Write(codeBytes[1:])
	sum := h.Sum(nil)
	if sum[0] != codeBytes[0] {
		return nil, ErrBadCode
	}
	return sum, nil
}

// minimalBytes returns v as big-endian bytes with no leading zeros.
func minimalBytes(v int) []byte {
	var b []byte
	for x := uint64(v); x > 0; x >>= 8 {
		b = append([]byte{byte(x)}, b...)
	}
	return b
}
