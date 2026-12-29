package staticproto

import "google.golang.org/protobuf/encoding/protowire"

// Extension represents a generated, statically typed extension key. Extension
// data lives in the unknown-field buffer so that readers without the key can
// always forward the original wire data.
type Extension[M Message, V any] struct {
	Number   protowire.Number
	WireType protowire.Type
	Packable bool
	Encode   func(V) ([]byte, error)
	Decode   func([]byte) (V, error)
}

func (key *Extension[M, V]) matches(d *Decoder) bool {
	return d.Number == key.Number && (d.Type == key.WireType || key.Packable && d.Type == protowire.BytesType)
}

func HasExtension[M Message, V any](m M, key *Extension[M, V]) bool {
	d := Decoder{Rest: m.GetUnknown()}
	for d.Next() {
		if key.matches(&d) {
			return true
		}
	}
	return false
}

// GetExtension decodes a snapshot of the extension, returning its default
// for missing or malformed data. Use ReadExtension to distinguish a decode
// error, and SetExtension to persist edits to returned messages or slices.
func GetExtension[M Message, V any](m M, key *Extension[M, V]) V {
	v, err := ReadExtension(m, key)
	if err != nil {
		v, _ = key.Decode(nil)
	}
	return v
}

// ReadExtension validates the extension payload on demand.
func ReadExtension[M Message, V any](m M, key *Extension[M, V]) (V, error) {
	return key.Decode(m.GetUnknown())
}

func SetExtension[M Message, V any](m M, key *Extension[M, V], v V) error {
	b, err := key.Encode(v)
	if err != nil {
		return err
	}
	return replaceExtension(m, key, b)
}

func ClearExtension[M Message, V any](m M, key *Extension[M, V]) error {
	return replaceExtension(m, key, nil)
}

func replaceExtension[M Message, V any](m M, key *Extension[M, V], b []byte) error {
	d := Decoder{Rest: m.GetUnknown()}
	var out []byte
	for d.Next() {
		if !key.matches(&d) {
			out = append(out, d.Raw...)
		}
	}
	if d.Err != nil {
		return d.Err
	}
	m.SetUnknown(append(out, b...))
	return nil
}
