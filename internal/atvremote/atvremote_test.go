package atvremote

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/runewake2/armrest/internal/device"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestVarintAndNegativeInt32(t *testing.T) {
	for _, v := range []uint64{0, 1, 127, 128, 300, 1<<32 - 1, 1<<64 - 1} {
		b := appendVarint(nil, v)
		got, n, err := readVarint(b)
		if err != nil || got != v || n != len(b) {
			t.Errorf("varint %d: got %d, %d bytes, %v", v, got, n, err)
		}
	}
	// A negative int32 takes 10 bytes and comes back the same.
	m := &remoteMessage{PingRequest: &remotePingRequest{Val1: -2, Val2: 1 << 30}}
	b := m.marshal()
	var back remoteMessage
	if err := back.unmarshal(b); err != nil {
		t.Fatal(err)
	}
	if back.PingRequest.Val1 != -2 || back.PingRequest.Val2 != 1<<30 {
		t.Errorf("got %+v", back.PingRequest)
	}
	if _, _, err := readVarint([]byte{0x80, 0x80}); err == nil {
		t.Error("truncated varint gave no error")
	}
}

// TestKnownBytes checks messages against bytes that were encoded by hand
// from the .proto files.
func TestKnownBytes(t *testing.T) {
	cases := []struct {
		name string
		got  []byte
		want string
	}{
		// RemoteMessage{remote_key_inject(10){key_code(1)=19 direction(2)=3}}
		{"key inject", (&remoteMessage{KeyInject: &remoteKeyInject{KeyCode: 19, Direction: directionShort}}).marshal(), "5204" + "0813" + "1003"},
		// remote_ping_response(9){val1(1)=5}
		{"ping response", (&remoteMessage{PingResponse: &remotePingResponse{Val1: 5}}).marshal(), "4a02" + "0805"},
		// remote_set_active(2){active(1)=615}: 615 = 0xe7 0x04
		{"set active", (&remoteMessage{SetActive: &remoteSetActive{Active: features}}).marshal(), "1203" + "08e704"},
		// OuterMessage{protocol_version(1)=2 status(2)=200 pairing_request(10){service_name(1)="a" client_name(2)="b"}}
		{"pairing request", (&outerMessage{ProtocolVersion: 2, Status: statusOK, PairingRequest: &pairingRequest{ServiceName: "a", ClientName: "b"}}).marshal(), "0802" + "10c801" + "5206" + "0a0161" + "120162"},
		// configuration_ack(31) is an empty message, and it must be present: tag 0xfa 0x01, length 0.
		{"configuration ack", (&outerMessage{ProtocolVersion: 2, Status: statusOK, ConfigurationAck: true}).marshal(), "0802" + "10c801" + "fa0100"},
	}
	for _, c := range cases {
		if got := hex.EncodeToString(c.got); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestRemoteRoundTrip(t *testing.T) {
	msgs := []*remoteMessage{
		{Configure: &remoteConfigure{Code1: 622, DeviceInfo: &remoteDeviceInfo{Model: "SHIELD Android TV", Vendor: "NVIDIA", Unknown1: 1, Unknown2: "1", PackageName: "atvremote", AppVersion: "1.0.0"}}},
		{SetActive: &remoteSetActive{Active: 622}},
		{Error: &remoteError{Value: true, Message: []byte{0x52, 0x00}}},
		{PingRequest: &remotePingRequest{Val1: 3, Val2: 4}},
		{PingResponse: &remotePingResponse{Val1: 3}},
		{KeyInject: &remoteKeyInject{KeyCode: 23, Direction: directionStartLong}},
		{ImeKeyInject: &remoteImeKeyInject{
			AppInfo:         &remoteAppInfo{Counter: 9, Int2: 2, Int3: 3, Int4: "x", Int7: 7, Int8: 8, Label: "YouTube", AppPackage: "com.google.android.youtube.tv", Int13: 13},
			TextFieldStatus: &remoteTextFieldStatus{CounterField: 4, Value: "abc", Start: 3, End: 3, Int5: 1, Label: "Search"},
		}},
		{ImeBatchEdit: &remoteImeBatchEdit{ImeCounter: 9, FieldCounter: 4, EditInfo: []remoteEditInfo{
			{Insert: 1, TextFieldStatus: &remoteImeObject{Start: 2, End: 2, Value: "hi"}},
			{Insert: 1, TextFieldStatus: &remoteImeObject{}},
		}}},
		{ImeShowRequest: &remoteImeShowRequest{TextFieldStatus: &remoteTextFieldStatus{CounterField: 5}}},
		{Start: &remoteStart{Started: true}},
		{Start: &remoteStart{}},
		{SetVolumeLevel: &remoteSetVolumeLevel{Unknown1: 1, Unknown2: 2, PlayerModel: "SHIELD", Unknown4: 4, Unknown5: 5, VolumeMax: 100, VolumeLevel: 35, VolumeMuted: true}},
		{AppLinkLaunch: &remoteAppLinkLaunch{AppLink: "https://www.netflix.com/title"}},
	}
	for i, m := range msgs {
		var back remoteMessage
		if err := back.unmarshal(m.marshal()); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		if !reflect.DeepEqual(&back, m) {
			t.Errorf("%d: got %+v, want %+v", i, back, *m)
		}
	}
}

func TestOuterRoundTrip(t *testing.T) {
	enc := encoding{Type: encodingHexadecimal, SymbolLength: 6}
	msgs := []*outerMessage{
		{ProtocolVersion: 2, Status: statusOK, PairingRequest: &pairingRequest{ServiceName: "atvremote", ClientName: "Armrest"}},
		{ProtocolVersion: 2, Status: statusOK, PairingRequestAck: &pairingRequestAck{ServerName: "SHIELD"}},
		{ProtocolVersion: 2, Status: statusOK, Options: &options{InputEncodings: []encoding{enc}, OutputEncodings: []encoding{enc, {Type: 1, SymbolLength: 4}}, PreferredRole: roleInput}},
		{ProtocolVersion: 2, Status: statusOK, Configuration: &configuration{Encoding: enc, ClientRole: roleInput}},
		{ProtocolVersion: 2, Status: statusOK, ConfigurationAck: true},
		{ProtocolVersion: 2, Status: statusOK, Secret: []byte{1, 2, 3}},
		{ProtocolVersion: 2, Status: statusOK, HasSecretAck: true, SecretAck: []byte{4, 5}},
		{ProtocolVersion: 2, Status: statusBadSecret},
	}
	for i, m := range msgs {
		var back outerMessage
		if err := back.unmarshal(m.marshal()); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		if !reflect.DeepEqual(&back, m) {
			t.Errorf("%d: got %+v, want %+v", i, back, *m)
		}
	}
}

func TestDecodeSkipsUnknownAndRejectsBad(t *testing.T) {
	// remote_voice_end(32){session_id=1}, then remote_start{started=true}.
	b := mustHex(t, "82020208"+"01"+"c2020208"+"01")
	var m remoteMessage
	if err := m.unmarshal(b); err != nil {
		t.Fatal(err)
	}
	if m.Start == nil || !m.Start.Started {
		t.Errorf("got %+v", m)
	}
	for _, bad := range []string{"5205" + "0813", "52", "50" + "01"} {
		var m remoteMessage
		if err := m.unmarshal(mustHex(t, bad)); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func TestFraming(t *testing.T) {
	big := bytes.Repeat([]byte{7}, 300)
	var buf bytes.Buffer
	buf.Write(frame([]byte{1, 2}))
	buf.Write(frame(nil))
	buf.Write(frame(big))
	if got := buf.Bytes()[:3]; !bytes.Equal(got, []byte{2, 1, 2}) {
		t.Errorf("prefix: got %x", got)
	}
	r := bufio.NewReader(&buf)
	for _, want := range [][]byte{{1, 2}, {}, big} {
		got, err := readFrame(r)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("got %x, %v", got, err)
		}
	}
}

func TestKeyCode(t *testing.T) {
	cases := map[device.Key]int32{
		device.KeyUp:          19,
		device.KeyDown:        20,
		device.KeyLeft:        21,
		device.KeyRight:       22,
		device.KeySelect:      23,
		device.KeyBack:        4,
		device.KeyHome:        3,
		device.KeyMenu:        82,
		device.KeyPlayPause:   85,
		device.KeyCaptions:    175,
		"KEYCODE_VOLUME_UP":   24,
		"volume_down":         25,
		"MEDIA_NEXT":          87,
		"keycode_wakeup":      224,
		"KEYCODE_SLEEP":       223,
		"KEYCODE_POWER":       26,
		"KEYCODE_MEDIA_PAUSE": 127,
	}
	for k, want := range cases {
		got, err := keyCode(k)
		if err != nil || got != want {
			t.Errorf("%s: got %d, %v; want %d", k, got, err, want)
		}
	}
	for _, k := range []device.Key{"", "nope", "KEYCODE_NOPE"} {
		if _, err := keyCode(k); err == nil {
			t.Errorf("%q: no error", k)
		}
	}
}

func TestDirection(t *testing.T) {
	for p, want := range map[device.Press]int32{device.Tap: 3, device.Down: 1, device.Up: 2} {
		if got, err := direction(p); err != nil || got != want {
			t.Errorf("%s: got %d, %v", p, got, err)
		}
	}
	if _, err := direction("double"); err == nil {
		t.Error("no error for unknown press")
	}
}

func TestTextMessageBytes(t *testing.T) {
	got := hex.EncodeToString(textMessage(5, 7, "hi").marshal())
	// remote_ime_batch_edit(21){ime_counter(1)=5 field_counter(2)=7
	//   edit_info(3){insert(1)=1 text_field_status(2){start(1)=2 end(2)=2 value(3)="hi"}}}
	want := "aa0112" + "0805" + "1007" + "1a0c" + "0801" + "1208" + "0802" + "1002" + "1a026869"
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	// The cursor counts UTF-16 units: an emoji is 2 units.
	m := textMessage(1, 1, "a😀")
	if o := m.ImeBatchEdit.EditInfo[0].TextFieldStatus; o.Start != 3 || o.End != 3 {
		t.Errorf("emoji cursor: got %d %d", o.Start, o.End)
	}
}

func TestPairingSecretVector(t *testing.T) {
	// The expected hash comes from Python hashlib, with the same steps as
	// pairing.py of androidtvremote2:
	//   h = sha256(b(cn) + b(65537) + b(sn) + b(3) + bytes.fromhex("a1b2"))
	// where b(v) = v.to_bytes((v.bit_length()+7)//8, "big").
	cn, _ := new(big.Int).SetString("c3a5e1f00d"+repeat("9b", 30)+"01", 16)
	sn, _ := new(big.Int).SetString("e7"+repeat("42", 40)+"0f", 16)
	client := &rsa.PublicKey{N: cn, E: 65537}
	server := &rsa.PublicKey{N: sn, E: 3}
	got, err := pairingSecret(client, server, "B4a1b2")
	if err != nil {
		t.Fatal(err)
	}
	const want = "b4c315e198f3de3c605e2712695fc524c57cf3666c1030fa91b24b2be4681d5b"
	if hex.EncodeToString(got) != want {
		t.Errorf("got %x, want %s", got, want)
	}
	for _, bad := range []string{"b5a1b2", "b4a1b3", "b4a1", "zza1b2"} {
		if _, err := pairingSecret(client, server, bad); !errors.Is(err, ErrBadCode) {
			t.Errorf("%s: got %v, want ErrBadCode", bad, err)
		}
	}
}

func repeat(s string, n int) string { return string(bytes.Repeat([]byte(s), n)) }

// --- A fake device ---

func serverCert(t *testing.T, rsaKey bool) tls.Certificate {
	t.Helper()
	var pub, priv any
	if rsaKey {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		pub, priv = &k.PublicKey, k
	} else {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		pub, priv = &k.PublicKey, k
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "fake-shield"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}
}

// fakeConn is one connection of the fake device.
type fakeConn struct {
	t *testing.T
	c *tls.Conn
	r *bufio.Reader
}

func (f *fakeConn) read() []byte {
	f.t.Helper()
	_ = f.c.SetReadDeadline(time.Now().Add(5 * time.Second))
	b, err := readFrame(f.r)
	if err != nil {
		f.t.Fatalf("fake device read: %v", err)
	}
	return b
}

func (f *fakeConn) readRemote() *remoteMessage {
	f.t.Helper()
	var m remoteMessage
	if err := m.unmarshal(f.read()); err != nil {
		f.t.Fatalf("fake device decode: %v", err)
	}
	return &m
}

func (f *fakeConn) write(b []byte) {
	f.t.Helper()
	if _, err := f.c.Write(frame(b)); err != nil {
		f.t.Fatalf("fake device write: %v", err)
	}
}

// fakeDevice accepts TLS connections that have a client certificate.
type fakeDevice struct {
	t     *testing.T
	ln    net.Listener
	conns chan *tls.Conn
}

func newFakeDevice(t *testing.T, cert tls.Certificate) *fakeDevice {
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequireAnyClientCert,
	})
	if err != nil {
		t.Fatal(err)
	}
	d := &fakeDevice{t: t, ln: ln, conns: make(chan *tls.Conn, 4)}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				close(d.conns)
				return
			}
			d.conns <- c.(*tls.Conn)
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return d
}

func (d *fakeDevice) accept() *fakeConn {
	d.t.Helper()
	select {
	case c := <-d.conns:
		d.t.Cleanup(func() { c.Close() })
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		if err := c.Handshake(); err != nil {
			d.t.Fatalf("fake device handshake: %v", err)
		}
		if len(c.ConnectionState().PeerCertificates) == 0 {
			d.t.Fatal("client sent no certificate")
		}
		return &fakeConn{t: d.t, c: c, r: bufio.NewReader(c)}
	case <-time.After(5 * time.Second):
		d.t.Fatal("no connection")
		return nil
	}
}

// handshake does the configure and set-active steps and sends
// remote_start.
func (f *fakeConn) handshake(started bool) {
	f.t.Helper()
	supported := int32(features | featureVoice)
	f.write((&remoteMessage{Configure: &remoteConfigure{Code1: supported, DeviceInfo: &remoteDeviceInfo{Model: "SHIELD Android TV", Vendor: "NVIDIA", AppVersion: "5.0"}}}).marshal())
	m := f.readRemote()
	if m.Configure == nil || m.Configure.Code1 != features || m.Configure.DeviceInfo == nil || m.Configure.DeviceInfo.PackageName != "atvremote" {
		f.t.Fatalf("configure answer: %+v", m.Configure)
	}
	f.write((&remoteMessage{SetActive: &remoteSetActive{}}).marshal())
	m = f.readRemote()
	if m.SetActive == nil || m.SetActive.Active != features {
		f.t.Fatalf("set active answer: %+v", m)
	}
	f.write((&remoteMessage{Start: &remoteStart{Started: started}}).marshal())
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestShieldSession(t *testing.T) {
	dir := t.TempDir()
	if _, err := loadOrCreateCert(dir); err != nil {
		t.Fatal(err)
	}
	dev := newFakeDevice(t, serverCert(t, false))
	s := New("shield", dev.ln.Addr().String(), dir, t.Logf)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Not connected: Key fails at once.
	start := time.Now()
	if err := s.Key(ctx, device.KeyUp, device.Tap); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("got %v, want ErrNotConnected", err)
	}
	if time.Since(start) > 50*time.Millisecond {
		t.Error("Key waited while not connected")
	}

	var changes atomic.Int32
	done := make(chan struct{})
	go func() { s.Run(ctx, func() { changes.Add(1) }); close(done) }()

	f := dev.accept()
	f.handshake(true)
	waitFor(t, "online", func() bool { return s.State().Online })
	st := s.State()
	if !st.Observed || st.Power != device.PowerOn {
		t.Errorf("state %+v", st)
	}

	// Ping.
	f.write((&remoteMessage{PingRequest: &remotePingRequest{Val1: 42, Val2: 1}}).marshal())
	if m := f.readRemote(); m.PingResponse == nil || m.PingResponse.Val1 != 42 {
		t.Fatalf("ping answer: %+v", m)
	}

	// Current app, IME counters, volume, text focus.
	f.write((&remoteMessage{ImeKeyInject: &remoteImeKeyInject{
		AppInfo:         &remoteAppInfo{Counter: 11, AppPackage: "com.netflix.ninja"},
		TextFieldStatus: &remoteTextFieldStatus{CounterField: 3},
	}}).marshal())
	f.write((&remoteMessage{SetVolumeLevel: &remoteSetVolumeLevel{VolumeMax: 15, VolumeLevel: 6, VolumeMuted: false}}).marshal())
	f.write((&remoteMessage{ImeShowRequest: &remoteImeShowRequest{TextFieldStatus: &remoteTextFieldStatus{CounterField: 4}}}).marshal())
	waitFor(t, "text field", func() bool { return s.State().TextField })
	st = s.State()
	if st.App != "com.netflix.ninja" || st.Volume == nil || st.Volume.Level != 40 || st.Volume.Muted {
		t.Errorf("state %+v, volume %+v", st, st.Volume)
	}
	if st.TextAsks != 1 {
		t.Errorf("text asks = %d, want 1", st.TextAsks)
	}
	// A second keyboard of the device asks again.
	f.write((&remoteMessage{ImeShowRequest: &remoteImeShowRequest{TextFieldStatus: &remoteTextFieldStatus{CounterField: 5}}}).marshal())
	waitFor(t, "a second ask", func() bool { return s.State().TextAsks == 2 })

	// Keys: each key is one frame with the right direction.
	presses := []struct {
		k    device.Key
		p    device.Press
		code int32
		dir  int32
	}{
		{device.KeySelect, device.Tap, 23, directionShort},
		{device.KeyRight, device.Down, 22, directionStartLong},
		{device.KeyRight, device.Up, 22, directionEndLong},
		{"KEYCODE_VOLUME_UP", device.Tap, 24, directionShort},
	}
	for _, p := range presses {
		if err := s.Key(ctx, p.k, p.p); err != nil {
			t.Fatal(err)
		}
		m := f.readRemote()
		if m.KeyInject == nil || m.KeyInject.KeyCode != p.code || m.KeyInject.Direction != p.dir {
			t.Errorf("%s %s: got %+v", p.k, p.p, m.KeyInject)
		}
	}

	// Text uses the ime counter of the key inject and the field counter of
	// the show request.
	if err := s.SetText(ctx, "stranger"); err != nil {
		t.Fatal(err)
	}
	m := f.readRemote()
	want := textMessage(11, 5, "stranger") // the field of the second show request
	if !reflect.DeepEqual(m, want) {
		t.Errorf("text: got %+v", m.ImeBatchEdit)
	}

	// An edit: two deletes (KEYCODE_DEL, a short press each), then only
	// the new letters. "stranger" to "strangest".
	if err := s.EditText(ctx, 2, "est"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if m := f.readRemote(); m.KeyInject == nil || m.KeyInject.KeyCode != 67 || m.KeyInject.Direction != directionShort {
			t.Fatalf("delete %d: got %+v", i, m)
		}
	}
	if m := f.readRemote(); !reflect.DeepEqual(m, textMessage(11, 5, "est")) {
		t.Errorf("edit: got %+v", m.ImeBatchEdit)
	}

	// Power: on is already on, so nothing goes out. Off sends SLEEP.
	if err := s.SetPower(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPower(ctx, false); err != nil {
		t.Fatal(err)
	}
	if m := f.readRemote(); m.KeyInject == nil || m.KeyInject.KeyCode != 223 || m.KeyInject.Direction != directionShort {
		t.Errorf("power off: got %+v", m)
	}
	f.write((&remoteMessage{Start: &remoteStart{Started: false}}).marshal())
	waitFor(t, "power off", func() bool { return s.State().Power == device.PowerOff })
	if err := s.SetPower(ctx, true); err != nil {
		t.Fatal(err)
	}
	if m := f.readRemote(); m.KeyInject == nil || m.KeyInject.KeyCode != 224 {
		t.Errorf("power on: got %+v", m)
	}
	if changes.Load() < 4 {
		t.Errorf("changed called %d times", changes.Load())
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	if s.State().Online {
		t.Error("online after Run returned")
	}
}

func TestShieldReconnect(t *testing.T) {
	dir := t.TempDir()
	if _, err := loadOrCreateCert(dir); err != nil {
		t.Fatal(err)
	}
	dev := newFakeDevice(t, serverCert(t, false))
	s := New("shield", dev.ln.Addr().String(), dir, t.Logf)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx, nil)

	f := dev.accept()
	f.handshake(true)
	waitFor(t, "online", func() bool { return s.State().Online })
	f.c.Close()
	waitFor(t, "offline", func() bool { return !s.State().Online })
	if err := s.Key(ctx, device.KeyBack, device.Tap); !errors.Is(err, ErrNotConnected) {
		t.Errorf("got %v, want ErrNotConnected", err)
	}
	// The state stays known while offline.
	if st := s.State(); st.Power != device.PowerOn {
		t.Errorf("state %+v", st)
	}

	start := time.Now()
	f2 := dev.accept()
	if d := time.Since(start); d > time.Second {
		t.Errorf("reconnect took %v", d)
	}
	f2.handshake(true)
	waitFor(t, "online again", func() bool { return s.State().Online })
	if err := s.Key(ctx, device.KeyBack, device.Tap); err != nil {
		t.Fatal(err)
	}
	if m := f2.readRemote(); m.KeyInject == nil || m.KeyInject.KeyCode != 4 {
		t.Errorf("got %+v", m)
	}
}

func TestBackoffGrows(t *testing.T) {
	// A port with nothing on it: Run must keep trying with a growing wait.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	dir := t.TempDir()
	if _, err := loadOrCreateCert(dir); err != nil {
		t.Fatal(err)
	}
	var tries []time.Time
	logf := func(string, ...any) { tries = append(tries, time.Now()) }
	s := New("shield", addr, dir, logf)
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	s.Run(ctx, nil)
	// Waits of 100, 200, 400 ms fit in 800 ms: 3 or 4 tries.
	if len(tries) < 3 || len(tries) > 4 {
		t.Fatalf("%d tries in 800 ms", len(tries))
	}
	if d := tries[2].Sub(tries[1]); d < 180*time.Millisecond {
		t.Errorf("second wait %v, want about 200 ms", d)
	}
}

func TestPair(t *testing.T) {
	dir := t.TempDir()
	srvCert := serverCert(t, true)
	dev := newFakeDevice(t, srvCert)
	codes := make(chan string, 1)
	errc := make(chan error, 1)
	go func() {
		errc <- Pair(context.Background(), dev.ln.Addr().String(), dir, func(context.Context) (string, error) {
			return <-codes, nil
		})
	}()

	f := dev.accept()
	readOuter := func() *outerMessage {
		var m outerMessage
		if err := m.unmarshal(f.read()); err != nil {
			t.Fatal(err)
		}
		if m.ProtocolVersion != 2 || m.Status != statusOK {
			t.Fatalf("envelope %+v", m)
		}
		return &m
	}
	ok := func(m outerMessage) []byte {
		m.ProtocolVersion, m.Status = 2, statusOK
		return m.marshal()
	}
	hexCode := encoding{Type: encodingHexadecimal, SymbolLength: 6}

	if m := readOuter(); m.PairingRequest == nil || m.PairingRequest.ServiceName != "atvremote" {
		t.Fatalf("pairing request %+v", m)
	}
	f.write(ok(outerMessage{PairingRequestAck: &pairingRequestAck{ServerName: "SHIELD"}}))
	if m := readOuter(); m.Options == nil || !reflect.DeepEqual(m.Options.InputEncodings, []encoding{hexCode}) || m.Options.PreferredRole != roleInput {
		t.Fatalf("options %+v", m.Options)
	}
	f.write(ok(outerMessage{Options: &options{InputEncodings: []encoding{hexCode}, PreferredRole: roleInput}}))
	if m := readOuter(); m.Configuration == nil || m.Configuration.Encoding != hexCode || m.Configuration.ClientRole != roleInput {
		t.Fatalf("configuration %+v", m.Configuration)
	}
	f.write(ok(outerMessage{ConfigurationAck: true}))

	// The device makes a code that fits the two keys, as a real device
	// does, and computes the secret on its own.
	clientPub := f.c.ConnectionState().PeerCertificates[0].PublicKey.(*rsa.PublicKey)
	serverPub := &srvCert.PrivateKey.(*rsa.PrivateKey).PublicKey
	h := sha256.New()
	h.Write(clientPub.N.Bytes())
	h.Write(big.NewInt(int64(clientPub.E)).Bytes())
	h.Write(serverPub.N.Bytes())
	h.Write(big.NewInt(int64(serverPub.E)).Bytes())
	h.Write([]byte{0x12, 0x34})
	sum := h.Sum(nil)
	codes <- fmt.Sprintf("%02X1234", sum[0])

	if m := readOuter(); !bytes.Equal(m.Secret, sum) {
		t.Fatalf("secret %x, want %x", m.Secret, sum)
	}
	f.write(ok(outerMessage{HasSecretAck: true, SecretAck: sum}))
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	// The certificate stays in dir for the remote connection.
	cert, err := loadCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(cert.Certificate[0], f.c.ConnectionState().PeerCertificates[0].Raw) {
		t.Error("stored certificate is not the one used for pairing")
	}
}

func TestPairBadStatus(t *testing.T) {
	dev := newFakeDevice(t, serverCert(t, true))
	errc := make(chan error, 1)
	go func() {
		errc <- Pair(context.Background(), dev.ln.Addr().String(), t.TempDir(), func(context.Context) (string, error) {
			return "000000", nil
		})
	}()
	f := dev.accept()
	f.read()
	f.write((&outerMessage{ProtocolVersion: 2, Status: statusError}).marshal())
	if err := <-errc; err == nil {
		t.Fatal("no error for status 400")
	}
}
