package staticproto

import (
	"errors"

	"google.golang.org/protobuf/encoding/protowire"
)

// Errors and wire helpers used by the generated codecs.
var (
	ErrNil   = errors.New("staticproto: nil destination")
	ErrDepth = errors.New("staticproto: recursion limit exceeded")
	ErrUTF8  = errors.New("staticproto: invalid UTF-8 string")
)

func Missing(name string) error {
	return errors.New("staticproto: missing required field " + name)
}

// StartBytes writes the tag and reserves space for a length prefix.
//
//go:noinline
func StartBytes(b []byte, tag string) ([]byte, int) {
	b = append(b, tag...)
	return append(b, 0), len(b)
}

// FinishBytes fills the one-byte placeholder at start with the actual length.
// This avoids walking a nested message again to size it before every append.
func FinishBytes(b []byte, start int) []byte {
	n := uint64(len(b) - start - 1)
	if n < 128 {
		b[start] = byte(n)
		return b
	}
	width := protowire.SizeVarint(n)
	b = append(b, make([]byte, width-1)...)
	copy(b[start+width:], b[start+1:])
	protowire.AppendVarint(b[:start], n)
	return b
}

// Decoder reads one field at a time. Raw and Bytes alias the input until
// consumed. Generated code copies all bytes it retains, including unknowns.
type Decoder struct {
	Rest   []byte
	Raw    []byte
	Number protowire.Number
	Type   protowire.Type
	Bits   uint64
	Bytes  []byte
	Err    error
}

func (d *Decoder) Next() bool {
	if len(d.Rest) == 0 || d.Err != nil {
		return false
	}
	num, typ, n := protowire.ConsumeTag(d.Rest)
	if n < 0 {
		d.Err = protowire.ParseError(n)
		return false
	}
	if !num.IsValid() {
		d.Err = errors.New("staticproto: invalid field number")
		return false
	}
	d.Number, d.Type = num, typ
	b := d.Rest[n:]
	var k int
	switch typ {
	case protowire.VarintType:
		d.Bits, k = protowire.ConsumeVarint(b)
	case protowire.Fixed32Type:
		var v uint32
		v, k = protowire.ConsumeFixed32(b)
		d.Bits = uint64(v)
	case protowire.Fixed64Type:
		d.Bits, k = protowire.ConsumeFixed64(b)
	case protowire.BytesType:
		d.Bytes, k = protowire.ConsumeBytes(b)
	case protowire.StartGroupType:
		d.Bytes, k = protowire.ConsumeGroup(num, b)
	default:
		d.Err = errors.New("staticproto: invalid wire type or unexpected end group")
		return false
	}
	if k < 0 {
		d.Err = protowire.ParseError(k)
		return false
	}
	d.Raw, d.Rest = d.Rest[:n+k], b[k:]
	return true
}

// Keep slice growth here, out of the generated code for each field.
// Known fields pass a precomputed wire tag or an empty tag for packed items.
//
//go:noinline
func AppendUnknown(b, raw []byte) []byte {
	return append(b, raw...)
}

//go:noinline
func AppendVarint(b []byte, tag string, v uint64) []byte {
	return protowire.AppendVarint(append(b, tag...), v)
}

//go:noinline
func AppendFixed32(b []byte, tag string, v uint32) []byte {
	return protowire.AppendFixed32(append(b, tag...), v)
}

//go:noinline
func AppendFixed64(b []byte, tag string, v uint64) []byte {
	return protowire.AppendFixed64(append(b, tag...), v)
}

//go:noinline
func AppendBytes(b []byte, tag string, v []byte) []byte {
	return protowire.AppendBytes(append(b, tag...), v)
}

//go:noinline
func AppendString(b []byte, tag string, v string) []byte {
	return protowire.AppendString(append(b, tag...), v)
}

// AppendScalars accepts either a packed list or a single unpacked value.
// The generated caller has already checked for the two allowed wire types.
func AppendScalars[T any](dst []T, d *Decoder, typ protowire.Type, convert func(uint64) T) []T {
	if d.Type == typ {
		return append(dst, convert(d.Bits))
	}
	for b := d.Bytes; len(b) > 0; {
		var bits uint64
		var n int
		switch typ {
		case protowire.Fixed32Type:
			var v uint32
			v, n = protowire.ConsumeFixed32(b)
			bits = uint64(v)
		case protowire.Fixed64Type:
			bits, n = protowire.ConsumeFixed64(b)
		default:
			bits, n = protowire.ConsumeVarint(b)
		}
		if n < 0 {
			d.Err = protowire.ParseError(n)
			break
		}
		dst = append(dst, convert(bits))
		b = b[n:]
	}
	return dst
}
