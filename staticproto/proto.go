// Package staticproto provides binary protobuf operations for messages generated
// with --go_opt=mode=static. It does not register types or use descriptors.
package staticproto

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"

	"google.golang.org/protobuf/encoding/protowire"
)

// Message is implemented by pointers to static messages.
type Message interface {
	StaticName() string
	Reset()
	Size() int
	MarshalAppend([]byte) ([]byte, error)
	Unmarshal([]byte) error
	GetUnknown() []byte
	SetUnknown([]byte)
}

func Size(m Message) int {
	if m == nil {
		return 0
	}
	return m.Size()
}

func Marshal(m Message) ([]byte, error) {
	if m == nil {
		return nil, nil
	}
	return m.MarshalAppend(make([]byte, 0, m.Size()))
}

func MarshalAppend(dst []byte, m Message) ([]byte, error) {
	if m == nil {
		return dst, nil
	}
	return m.MarshalAppend(dst)
}

func Unmarshal(b []byte, m Message) error {
	if m == nil {
		return ErrNil
	}
	return m.Unmarshal(b)
}

func Ptr[T any](v T) *T          { return &v }
func Bool(v bool) *bool          { return &v }
func String(v string) *string    { return &v }
func Int32(v int32) *int32       { return &v }
func Int64(v int64) *int64       { return &v }
func Uint32(v uint32) *uint32    { return &v }
func Uint64(v uint64) *uint64    { return &v }
func Float32(v float32) *float32 { return &v }
func Float64(v float64) *float64 { return &v }

// MarshalTo writes a varint length followed by the message, like protodelim.MarshalTo.
func MarshalTo(w io.Writer, m Message) (int, error) {
	b, err := Marshal(m)
	if err != nil {
		return 0, err
	}
	var prefix [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(prefix[:], uint64(len(b)))
	written, err := w.Write(prefix[:n])
	if err != nil {
		return written, err
	}
	if written != n {
		return written, io.ErrShortWrite
	}
	k, err := w.Write(b)
	if err == nil && k != len(b) {
		err = io.ErrShortWrite
	}
	return written + k, err
}

// UnmarshalFrom reads one varint-delimited message with a 4 MiB limit.
func UnmarshalFrom(r *bufio.Reader, m Message) error {
	n, err := binary.ReadUvarint(r)
	if err != nil {
		return err
	}
	if n > 4<<20 {
		return errors.New("staticproto: message exceeds 4 MiB")
	}
	b := make([]byte, int(n))
	if _, err := io.ReadFull(r, b); err != nil {
		if err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	return Unmarshal(b, m)
}

// Preserve the default recursion bound used by protowire.
const RecursionLimit = protowire.DefaultRecursionLimit
