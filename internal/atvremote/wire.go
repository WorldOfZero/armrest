package atvremote

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// This file is a small protobuf encoder and decoder. It knows only the
// wire format: varints, fixed 32 and 64 bit values, and length-delimited
// fields. The messages in messages.go use it.

// Wire types of protobuf.
const (
	wireVarint  = 0
	wireFixed64 = 1
	wireBytes   = 2
	wireFixed32 = 5
)

var errTruncated = errors.New("protobuf: truncated message")

// appendVarint adds v to b as a varint.
func appendVarint(b []byte, v uint64) []byte {
	return binary.AppendUvarint(b, v)
}

// readVarint reads a varint from the start of b. It returns the value and
// the number of bytes that it used.
func readVarint(b []byte) (uint64, int, error) {
	v, n := binary.Uvarint(b)
	if n == 0 {
		return 0, 0, errTruncated
	}
	if n < 0 {
		return 0, 0, errors.New("protobuf: varint overflows 64 bits")
	}
	return v, n, nil
}

// encoder builds one message.
type encoder struct {
	b []byte
}

func (e *encoder) tag(field, wire int) {
	e.b = appendVarint(e.b, uint64(field)<<3|uint64(wire))
}

// uint writes a varint field. It skips zero, as proto3 does.
func (e *encoder) uint(field int, v uint64) {
	if v != 0 {
		e.uintAlways(field, v)
	}
}

// uintAlways writes a varint field, also when it is zero. Use it for the
// required fields of proto2.
func (e *encoder) uintAlways(field int, v uint64) {
	e.tag(field, wireVarint)
	e.b = appendVarint(e.b, v)
}

// int32 writes an int32 field. A negative value takes 10 bytes, as in
// protobuf.
func (e *encoder) int32(field int, v int32) {
	e.uint(field, uint64(int64(v)))
}

func (e *encoder) bool(field int, v bool) {
	if v {
		e.uint(field, 1)
	}
}

// bytes writes a length-delimited field. It skips an empty value.
func (e *encoder) bytes(field int, v []byte) {
	if len(v) > 0 {
		e.bytesAlways(field, v)
	}
}

// bytesAlways writes a length-delimited field, also when it is empty. Use
// it for a nested message that is present but empty.
func (e *encoder) bytesAlways(field int, v []byte) {
	e.tag(field, wireBytes)
	e.b = appendVarint(e.b, uint64(len(v)))
	e.b = append(e.b, v...)
}

func (e *encoder) string(field int, v string) {
	e.bytes(field, []byte(v))
}

// field is one field that the decoder read.
type field struct {
	num  int
	wire int
	// v is the value of a varint, fixed32, or fixed64 field.
	v uint64
	// data is the value of a length-delimited field. It points into the
	// message.
	data []byte
}

func (f field) int32() int32 { return int32(int64(f.v)) }
func (f field) bool() bool   { return f.v != 0 }

// decode calls fn for each field of the message b, in order.
func decode(b []byte, fn func(f field) error) error {
	for len(b) > 0 {
		key, n, err := readVarint(b)
		if err != nil {
			return err
		}
		b = b[n:]
		f := field{num: int(key >> 3), wire: int(key & 7)}
		if f.num <= 0 {
			return fmt.Errorf("protobuf: bad field number %d", f.num)
		}
		switch f.wire {
		case wireVarint:
			f.v, n, err = readVarint(b)
			if err != nil {
				return err
			}
			b = b[n:]
		case wireFixed64:
			if len(b) < 8 {
				return errTruncated
			}
			f.v = binary.LittleEndian.Uint64(b)
			b = b[8:]
		case wireFixed32:
			if len(b) < 4 {
				return errTruncated
			}
			f.v = uint64(binary.LittleEndian.Uint32(b))
			b = b[4:]
		case wireBytes:
			l, n, err := readVarint(b)
			if err != nil {
				return err
			}
			b = b[n:]
			if l > uint64(len(b)) {
				return errTruncated
			}
			f.data = b[:l]
			b = b[l:]
		default:
			return fmt.Errorf("protobuf: wire type %d of field %d is not supported", f.wire, f.num)
		}
		if err := fn(f); err != nil {
			return err
		}
	}
	return nil
}

// want returns an error if the field does not have the wire type w.
func (f field) want(w int) error {
	if f.wire != w {
		return fmt.Errorf("protobuf: field %d has wire type %d, want %d", f.num, f.wire, w)
	}
	return nil
}
