package atvremote

// This file has the protobuf messages of the protocol that the package
// uses. The field numbers come from polo.proto and remotemessage.proto of
// androidtvremote2. WIRE.md lists them. Messages that the package does
// not use (voice, audio device) are not here: the decoder skips them.

import "fmt"

// --- Pairing messages (polo.proto, package polo.wire.protobuf, proto2) ---

// Status codes of OuterMessage.
const (
	statusOK               = 200
	statusError            = 400
	statusBadConfiguration = 401
	statusBadSecret        = 402
)

// Values of Options.Encoding.EncodingType and Options.RoleType.
const (
	encodingHexadecimal = 3
	roleInput           = 1
)

// outerMessage is OuterMessage, the envelope of all pairing messages.
type outerMessage struct {
	ProtocolVersion   uint32             // 1, required
	Status            uint32             // 2, required
	PairingRequest    *pairingRequest    // 10
	PairingRequestAck *pairingRequestAck // 11
	Options           *options           // 20
	Configuration     *configuration     // 30
	ConfigurationAck  bool               // 31, an empty message
	Secret            []byte             // 40, Secret.secret (field 1)
	SecretAck         []byte             // 41, SecretAck.secret (field 1)
	HasSecretAck      bool
}

type pairingRequest struct {
	ServiceName string // 1, required
	ClientName  string // 2
}

type pairingRequestAck struct {
	ServerName string // 1
}

type encoding struct {
	Type         uint32 // 1, required
	SymbolLength uint32 // 2, required
}

type options struct {
	InputEncodings  []encoding // 1
	OutputEncodings []encoding // 2
	PreferredRole   uint32     // 3
}

type configuration struct {
	Encoding   encoding // 1, required
	ClientRole uint32   // 2, required
}

func (m encoding) marshal() []byte {
	var e encoder
	e.uintAlways(1, uint64(m.Type))
	e.uintAlways(2, uint64(m.SymbolLength))
	return e.b
}

func (m *encoding) unmarshal(b []byte) error {
	return decode(b, func(f field) error {
		switch f.num {
		case 1:
			m.Type = uint32(f.v)
		case 2:
			m.SymbolLength = uint32(f.v)
		}
		return nil
	})
}

func (m *outerMessage) marshal() []byte {
	var e encoder
	e.uintAlways(1, uint64(m.ProtocolVersion))
	e.uintAlways(2, uint64(m.Status))
	if p := m.PairingRequest; p != nil {
		var s encoder
		s.bytesAlways(1, []byte(p.ServiceName)) // required
		s.string(2, p.ClientName)
		e.bytesAlways(10, s.b)
	}
	if p := m.PairingRequestAck; p != nil {
		var s encoder
		s.string(1, p.ServerName)
		e.bytesAlways(11, s.b)
	}
	if o := m.Options; o != nil {
		var s encoder
		for _, enc := range o.InputEncodings {
			s.bytesAlways(1, enc.marshal())
		}
		for _, enc := range o.OutputEncodings {
			s.bytesAlways(2, enc.marshal())
		}
		s.uint(3, uint64(o.PreferredRole))
		e.bytesAlways(20, s.b)
	}
	if c := m.Configuration; c != nil {
		var s encoder
		s.bytesAlways(1, c.Encoding.marshal())
		s.uintAlways(2, uint64(c.ClientRole))
		e.bytesAlways(30, s.b)
	}
	if m.ConfigurationAck {
		e.bytesAlways(31, nil)
	}
	if m.Secret != nil {
		var s encoder
		s.bytesAlways(1, m.Secret)
		e.bytesAlways(40, s.b)
	}
	if m.HasSecretAck {
		var s encoder
		s.bytesAlways(1, m.SecretAck)
		e.bytesAlways(41, s.b)
	}
	return e.b
}

// firstBytes returns field 1 of a message that has one bytes field.
func firstBytes(b []byte) ([]byte, error) {
	out := []byte{}
	err := decode(b, func(f field) error {
		if f.num == 1 {
			if err := f.want(wireBytes); err != nil {
				return err
			}
			out = append([]byte{}, f.data...)
		}
		return nil
	})
	return out, err
}

func (m *outerMessage) unmarshal(b []byte) error {
	return decode(b, func(f field) error {
		var err error
		switch f.num {
		case 1:
			m.ProtocolVersion = uint32(f.v)
		case 2:
			m.Status = uint32(f.v)
		case 10:
			m.PairingRequest = &pairingRequest{}
			err = decode(f.data, func(g field) error {
				switch g.num {
				case 1:
					m.PairingRequest.ServiceName = string(g.data)
				case 2:
					m.PairingRequest.ClientName = string(g.data)
				}
				return nil
			})
		case 11:
			m.PairingRequestAck = &pairingRequestAck{}
			err = decode(f.data, func(g field) error {
				if g.num == 1 {
					m.PairingRequestAck.ServerName = string(g.data)
				}
				return nil
			})
		case 20:
			o := &options{}
			m.Options = o
			err = decode(f.data, func(g field) error {
				switch g.num {
				case 1, 2:
					var enc encoding
					if err := enc.unmarshal(g.data); err != nil {
						return err
					}
					if g.num == 1 {
						o.InputEncodings = append(o.InputEncodings, enc)
					} else {
						o.OutputEncodings = append(o.OutputEncodings, enc)
					}
				case 3:
					o.PreferredRole = uint32(g.v)
				}
				return nil
			})
		case 30:
			c := &configuration{}
			m.Configuration = c
			err = decode(f.data, func(g field) error {
				switch g.num {
				case 1:
					return c.Encoding.unmarshal(g.data)
				case 2:
					c.ClientRole = uint32(g.v)
				}
				return nil
			})
		case 31:
			m.ConfigurationAck = true
		case 40:
			m.Secret, err = firstBytes(f.data)
		case 41:
			m.HasSecretAck = true
			m.SecretAck, err = firstBytes(f.data)
		}
		if err != nil {
			return fmt.Errorf("field %d: %w", f.num, err)
		}
		return nil
	})
}

// --- Remote messages (remotemessage.proto, package remote, proto3) ---

// Values of RemoteDirection.
const (
	directionUnknown   = 0
	directionStartLong = 1
	directionEndLong   = 2
	directionShort     = 3
)

// Feature bits of RemoteConfigure.code1 and RemoteSetActive.active, as in
// remote.py of androidtvremote2.
const (
	featurePing    = 1 << 0
	featureKey     = 1 << 1
	featureIME     = 1 << 2
	featureVoice   = 1 << 3
	featurePower   = 1 << 5
	featureVolume  = 1 << 6
	featureAppLink = 1 << 9
)

// remoteMessage is RemoteMessage. Only one field is set in each message.
type remoteMessage struct {
	Configure      *remoteConfigure      // 1
	SetActive      *remoteSetActive      // 2
	Error          *remoteError          // 3
	PingRequest    *remotePingRequest    // 8
	PingResponse   *remotePingResponse   // 9
	KeyInject      *remoteKeyInject      // 10
	ImeKeyInject   *remoteImeKeyInject   // 20
	ImeBatchEdit   *remoteImeBatchEdit   // 21
	ImeShowRequest *remoteImeShowRequest // 22
	Start          *remoteStart          // 40
	SetVolumeLevel *remoteSetVolumeLevel // 50
	AppLinkLaunch  *remoteAppLinkLaunch  // 90
}

type remoteDeviceInfo struct {
	Model       string // 1
	Vendor      string // 2
	Unknown1    int32  // 3
	Unknown2    string // 4
	PackageName string // 5
	AppVersion  string // 6
}

type remoteConfigure struct {
	Code1      int32             // 1
	DeviceInfo *remoteDeviceInfo // 2
}

type remoteSetActive struct {
	Active int32 // 1
}

type remoteError struct {
	Value bool // 1
	// Message (field 2) is the RemoteMessage that failed. The package
	// keeps it raw, for the log.
	Message []byte
}

type remotePingRequest struct {
	Val1 int32 // 1
	Val2 int32 // 2
}

type remotePingResponse struct {
	Val1 int32 // 1
}

type remoteKeyInject struct {
	KeyCode   int32 // 1, RemoteKeyCode
	Direction int32 // 2, RemoteDirection
}

type remoteAppInfo struct {
	Counter    int32  // 1
	Int2       int32  // 2
	Int3       int32  // 3
	Int4       string // 4
	Int7       int32  // 7
	Int8       int32  // 8
	Label      string // 10
	AppPackage string // 12
	Int13      int32  // 13
}

type remoteTextFieldStatus struct {
	CounterField int32  // 1
	Value        string // 2
	Start        int32  // 3
	End          int32  // 4
	Int5         int32  // 5
	Label        string // 6
}

type remoteImeKeyInject struct {
	AppInfo         *remoteAppInfo         // 1
	TextFieldStatus *remoteTextFieldStatus // 2
}

type remoteImeObject struct {
	Start int32  // 1
	End   int32  // 2
	Value string // 3
}

type remoteEditInfo struct {
	Insert          int32            // 1
	TextFieldStatus *remoteImeObject // 2
}

type remoteImeBatchEdit struct {
	ImeCounter   int32            // 1
	FieldCounter int32            // 2
	EditInfo     []remoteEditInfo // 3
}

type remoteImeShowRequest struct {
	TextFieldStatus *remoteTextFieldStatus // 2
}

type remoteStart struct {
	Started bool // 1
}

type remoteSetVolumeLevel struct {
	Unknown1    uint32 // 1
	Unknown2    uint32 // 2
	PlayerModel string // 3
	Unknown4    uint32 // 4
	Unknown5    uint32 // 5
	VolumeMax   uint32 // 6
	VolumeLevel uint32 // 7
	VolumeMuted bool   // 8
}

type remoteAppLinkLaunch struct {
	AppLink string // 1
}

// sub writes a nested message. A nil message is not written. A present
// message is written also when it is empty, so that the receiver sees
// that the field is set.
func sub(e *encoder, num int, present bool, body func(s *encoder)) {
	if !present {
		return
	}
	var s encoder
	body(&s)
	e.bytesAlways(num, s.b)
}

func (m *remoteDeviceInfo) encode(s *encoder) {
	s.string(1, m.Model)
	s.string(2, m.Vendor)
	s.int32(3, m.Unknown1)
	s.string(4, m.Unknown2)
	s.string(5, m.PackageName)
	s.string(6, m.AppVersion)
}

func (m *remoteAppInfo) encode(s *encoder) {
	s.int32(1, m.Counter)
	s.int32(2, m.Int2)
	s.int32(3, m.Int3)
	s.string(4, m.Int4)
	s.int32(7, m.Int7)
	s.int32(8, m.Int8)
	s.string(10, m.Label)
	s.string(12, m.AppPackage)
	s.int32(13, m.Int13)
}

func (m *remoteTextFieldStatus) encode(s *encoder) {
	s.int32(1, m.CounterField)
	s.string(2, m.Value)
	s.int32(3, m.Start)
	s.int32(4, m.End)
	s.int32(5, m.Int5)
	s.string(6, m.Label)
}

func (m *remoteImeObject) encode(s *encoder) {
	s.int32(1, m.Start)
	s.int32(2, m.End)
	s.string(3, m.Value)
}

func (m *remoteMessage) marshal() []byte {
	var e encoder
	if c := m.Configure; c != nil {
		sub(&e, 1, true, func(s *encoder) {
			s.int32(1, c.Code1)
			sub(s, 2, c.DeviceInfo != nil, func(d *encoder) { c.DeviceInfo.encode(d) })
		})
	}
	if a := m.SetActive; a != nil {
		sub(&e, 2, true, func(s *encoder) { s.int32(1, a.Active) })
	}
	if r := m.Error; r != nil {
		sub(&e, 3, true, func(s *encoder) {
			s.bool(1, r.Value)
			s.bytes(2, r.Message)
		})
	}
	if p := m.PingRequest; p != nil {
		sub(&e, 8, true, func(s *encoder) {
			s.int32(1, p.Val1)
			s.int32(2, p.Val2)
		})
	}
	if p := m.PingResponse; p != nil {
		sub(&e, 9, true, func(s *encoder) { s.int32(1, p.Val1) })
	}
	if k := m.KeyInject; k != nil {
		sub(&e, 10, true, func(s *encoder) {
			s.int32(1, k.KeyCode)
			s.int32(2, k.Direction)
		})
	}
	if k := m.ImeKeyInject; k != nil {
		sub(&e, 20, true, func(s *encoder) {
			sub(s, 1, k.AppInfo != nil, func(d *encoder) { k.AppInfo.encode(d) })
			sub(s, 2, k.TextFieldStatus != nil, func(d *encoder) { k.TextFieldStatus.encode(d) })
		})
	}
	if b := m.ImeBatchEdit; b != nil {
		sub(&e, 21, true, func(s *encoder) {
			s.int32(1, b.ImeCounter)
			s.int32(2, b.FieldCounter)
			for i := range b.EditInfo {
				ei := &b.EditInfo[i]
				sub(s, 3, true, func(d *encoder) {
					d.int32(1, ei.Insert)
					sub(d, 2, ei.TextFieldStatus != nil, func(o *encoder) { ei.TextFieldStatus.encode(o) })
				})
			}
		})
	}
	if r := m.ImeShowRequest; r != nil {
		sub(&e, 22, true, func(s *encoder) {
			sub(s, 2, r.TextFieldStatus != nil, func(d *encoder) { r.TextFieldStatus.encode(d) })
		})
	}
	if st := m.Start; st != nil {
		sub(&e, 40, true, func(s *encoder) { s.bool(1, st.Started) })
	}
	if v := m.SetVolumeLevel; v != nil {
		sub(&e, 50, true, func(s *encoder) {
			s.uint(1, uint64(v.Unknown1))
			s.uint(2, uint64(v.Unknown2))
			s.string(3, v.PlayerModel)
			s.uint(4, uint64(v.Unknown4))
			s.uint(5, uint64(v.Unknown5))
			s.uint(6, uint64(v.VolumeMax))
			s.uint(7, uint64(v.VolumeLevel))
			s.bool(8, v.VolumeMuted)
		})
	}
	if a := m.AppLinkLaunch; a != nil {
		sub(&e, 90, true, func(s *encoder) { s.string(1, a.AppLink) })
	}
	return e.b
}

func decodeDeviceInfo(b []byte) (*remoteDeviceInfo, error) {
	m := &remoteDeviceInfo{}
	return m, decode(b, func(f field) error {
		switch f.num {
		case 1:
			m.Model = string(f.data)
		case 2:
			m.Vendor = string(f.data)
		case 3:
			m.Unknown1 = f.int32()
		case 4:
			m.Unknown2 = string(f.data)
		case 5:
			m.PackageName = string(f.data)
		case 6:
			m.AppVersion = string(f.data)
		}
		return nil
	})
}

func decodeAppInfo(b []byte) (*remoteAppInfo, error) {
	m := &remoteAppInfo{}
	return m, decode(b, func(f field) error {
		switch f.num {
		case 1:
			m.Counter = f.int32()
		case 2:
			m.Int2 = f.int32()
		case 3:
			m.Int3 = f.int32()
		case 4:
			m.Int4 = string(f.data)
		case 7:
			m.Int7 = f.int32()
		case 8:
			m.Int8 = f.int32()
		case 10:
			m.Label = string(f.data)
		case 12:
			m.AppPackage = string(f.data)
		case 13:
			m.Int13 = f.int32()
		}
		return nil
	})
}

func decodeTextFieldStatus(b []byte) (*remoteTextFieldStatus, error) {
	m := &remoteTextFieldStatus{}
	return m, decode(b, func(f field) error {
		switch f.num {
		case 1:
			m.CounterField = f.int32()
		case 2:
			m.Value = string(f.data)
		case 3:
			m.Start = f.int32()
		case 4:
			m.End = f.int32()
		case 5:
			m.Int5 = f.int32()
		case 6:
			m.Label = string(f.data)
		}
		return nil
	})
}

func decodeImeObject(b []byte) (*remoteImeObject, error) {
	m := &remoteImeObject{}
	return m, decode(b, func(f field) error {
		switch f.num {
		case 1:
			m.Start = f.int32()
		case 2:
			m.End = f.int32()
		case 3:
			m.Value = string(f.data)
		}
		return nil
	})
}

// wantBytes checks the wire type of the nested message fields, so that a
// bad message gives an error and not a wrong value.
func wantBytes(f field, nums ...int) error {
	for _, n := range nums {
		if f.num == n {
			return f.want(wireBytes)
		}
	}
	return nil
}

func (m *remoteMessage) unmarshal(b []byte) error {
	return decode(b, func(f field) error {
		if err := wantBytes(f, 1, 2, 3, 8, 9, 10, 20, 21, 22, 40, 50, 90); err != nil {
			return err
		}
		var err error
		switch f.num {
		case 1:
			c := &remoteConfigure{}
			m.Configure = c
			err = decode(f.data, func(g field) error {
				var err error
				switch g.num {
				case 1:
					c.Code1 = g.int32()
				case 2:
					c.DeviceInfo, err = decodeDeviceInfo(g.data)
				}
				return err
			})
		case 2:
			a := &remoteSetActive{}
			m.SetActive = a
			err = decode(f.data, func(g field) error {
				if g.num == 1 {
					a.Active = g.int32()
				}
				return nil
			})
		case 3:
			r := &remoteError{}
			m.Error = r
			err = decode(f.data, func(g field) error {
				switch g.num {
				case 1:
					r.Value = g.bool()
				case 2:
					r.Message = append([]byte{}, g.data...)
				}
				return nil
			})
		case 8:
			p := &remotePingRequest{}
			m.PingRequest = p
			err = decode(f.data, func(g field) error {
				switch g.num {
				case 1:
					p.Val1 = g.int32()
				case 2:
					p.Val2 = g.int32()
				}
				return nil
			})
		case 9:
			p := &remotePingResponse{}
			m.PingResponse = p
			err = decode(f.data, func(g field) error {
				if g.num == 1 {
					p.Val1 = g.int32()
				}
				return nil
			})
		case 10:
			k := &remoteKeyInject{}
			m.KeyInject = k
			err = decode(f.data, func(g field) error {
				switch g.num {
				case 1:
					k.KeyCode = g.int32()
				case 2:
					k.Direction = g.int32()
				}
				return nil
			})
		case 20:
			k := &remoteImeKeyInject{}
			m.ImeKeyInject = k
			err = decode(f.data, func(g field) error {
				var err error
				switch g.num {
				case 1:
					k.AppInfo, err = decodeAppInfo(g.data)
				case 2:
					k.TextFieldStatus, err = decodeTextFieldStatus(g.data)
				}
				return err
			})
		case 21:
			be := &remoteImeBatchEdit{}
			m.ImeBatchEdit = be
			err = decode(f.data, func(g field) error {
				switch g.num {
				case 1:
					be.ImeCounter = g.int32()
				case 2:
					be.FieldCounter = g.int32()
				case 3:
					var ei remoteEditInfo
					err := decode(g.data, func(h field) error {
						var err error
						switch h.num {
						case 1:
							ei.Insert = h.int32()
						case 2:
							ei.TextFieldStatus, err = decodeImeObject(h.data)
						}
						return err
					})
					if err != nil {
						return err
					}
					be.EditInfo = append(be.EditInfo, ei)
				}
				return nil
			})
		case 22:
			r := &remoteImeShowRequest{}
			m.ImeShowRequest = r
			err = decode(f.data, func(g field) error {
				var err error
				if g.num == 2 {
					r.TextFieldStatus, err = decodeTextFieldStatus(g.data)
				}
				return err
			})
		case 40:
			st := &remoteStart{}
			m.Start = st
			err = decode(f.data, func(g field) error {
				if g.num == 1 {
					st.Started = g.bool()
				}
				return nil
			})
		case 50:
			v := &remoteSetVolumeLevel{}
			m.SetVolumeLevel = v
			err = decode(f.data, func(g field) error {
				switch g.num {
				case 1:
					v.Unknown1 = uint32(g.v)
				case 2:
					v.Unknown2 = uint32(g.v)
				case 3:
					v.PlayerModel = string(g.data)
				case 4:
					v.Unknown4 = uint32(g.v)
				case 5:
					v.Unknown5 = uint32(g.v)
				case 6:
					v.VolumeMax = uint32(g.v)
				case 7:
					v.VolumeLevel = uint32(g.v)
				case 8:
					v.VolumeMuted = g.bool()
				}
				return nil
			})
		case 90:
			a := &remoteAppLinkLaunch{}
			m.AppLinkLaunch = a
			err = decode(f.data, func(g field) error {
				if g.num == 1 {
					a.AppLink = string(g.data)
				}
				return nil
			})
		}
		if err != nil {
			return fmt.Errorf("field %d: %w", f.num, err)
		}
		return nil
	})
}
