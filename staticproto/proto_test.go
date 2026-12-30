package staticproto_test

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"

	"github.com/sliverarmory/protoc-wasm/staticproto"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/structpb"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/wrapperspb"
	"google.golang.org/protobuf/encoding/protodelim"
	"google.golang.org/protobuf/proto"
	upstruct "google.golang.org/protobuf/types/known/structpb"
	upwrappers "google.golang.org/protobuf/types/known/wrapperspb"
)

func TestDelimited(t *testing.T) {
	var frames bytes.Buffer
	sizes := []int{0, 1, 126, 127, 128, 16383, 16384}
	for _, size := range sizes {
		data := bytes.Repeat([]byte{0xfe}, size)
		var upstream bytes.Buffer
		if _, err := protodelim.MarshalTo(&upstream, upwrappers.Bytes(data)); err != nil {
			t.Fatal(err)
		}
		n, err := staticproto.MarshalTo(&frames, wrapperspb.Bytes(data))
		if err != nil || n != upstream.Len() || !bytes.Equal(frames.Bytes()[frames.Len()-n:], upstream.Bytes()) {
			t.Fatalf("frame length %d: wrote %d, want %d, err %v", size, n, upstream.Len(), err)
		}
	}
	r := bufio.NewReaderSize(&frames, 16)
	got := new(wrapperspb.BytesValue)
	for _, size := range sizes {
		if err := staticproto.UnmarshalFrom(r, got); err != nil || !bytes.Equal(got.Value, bytes.Repeat([]byte{0xfe}, size)) {
			t.Fatalf("read frame length %d: %v", size, err)
		}
	}
	if err := staticproto.UnmarshalFrom(r, got); !errors.Is(err, io.EOF) {
		t.Fatalf("end of stream: %v", err)
	}
}

type shortWriter int

func (w *shortWriter) Write(p []byte) (int, error) {
	if *w == 0 {
		return len(p) - 1, nil
	}
	*w--
	return len(p), nil
}

func TestFrameErrors(t *testing.T) {
	for _, prefix := range []shortWriter{0, 1} {
		if _, err := staticproto.MarshalTo(&prefix, wrapperspb.String("hello")); !errors.Is(err, io.ErrShortWrite) {
			t.Errorf("short write: %v", err)
		}
	}
	for _, b := range [][]byte{{0x80}, {1}, {3, 1}, bytes.Repeat([]byte{0xff}, 11), binary.AppendUvarint(nil, (4<<20)+1)} {
		if err := staticproto.UnmarshalFrom(bufio.NewReader(bytes.NewReader(b)), new(wrapperspb.BytesValue)); err == nil {
			t.Errorf("accepted broken frame %x", b)
		}
	}
}

func TestNilAndInvalidString(t *testing.T) {
	for _, dst := range []staticproto.Message{nil, (*wrapperspb.StringValue)(nil)} {
		if !errors.Is(staticproto.Unmarshal(nil, dst), staticproto.ErrNil) {
			t.Fatal("expected nil destination error")
		}
		if b, err := staticproto.MarshalAppend([]byte{1}, dst); err != nil || !bytes.Equal(b, []byte{1}) || staticproto.Size(dst) != 0 {
			t.Fatalf("nil append: %x, %v", b, err)
		}
	}
	if _, err := staticproto.Marshal(wrapperspb.String("\xff")); !errors.Is(err, staticproto.ErrUTF8) {
		t.Fatalf("encode: %v", err)
	}
	if err := staticproto.Unmarshal([]byte{10, 1, 0xff}, new(wrapperspb.StringValue)); !errors.Is(err, staticproto.ErrUTF8) {
		t.Fatalf("decode: %v", err)
	}
}

// Cross-check nested maps, repeated messages and oneofs against the same
// upstream schema. Compare decoded values because map order is unspecified.
func FuzzValueRoundTrip(f *testing.F) {
	for _, v := range []any{nil, false, 0.5, "value", map[string]any{"key": []any{1, "two", nil}}} {
		m, err := upstruct.NewValue(v)
		if err != nil {
			f.Fatal(err)
		}
		b, err := proto.Marshal(m)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var want, got upstruct.Value
		if err := proto.Unmarshal(data, &want); err != nil {
			return
		}
		var m structpb.Value
		if err := staticproto.Unmarshal(data, &m); err != nil {
			t.Fatalf("upstream accepted the message: %v", err)
		}
		wire, err := staticproto.Marshal(&m)
		if err != nil || len(wire) != m.Size() {
			t.Fatalf("marshal: %v, wrote %d bytes, Size %d", err, len(wire), m.Size())
		}
		if err := proto.Unmarshal(wire, &got); err != nil || !proto.Equal(&want, &got) {
			t.Fatalf("upstream read: %v, got %v, want %v", err, &got, &want)
		}
	})
}

func TestFrameLimitsAgainstUpstream(t *testing.T) {
	data := bytes.Repeat([]byte("record"), 713000)
	var ref, encoded bytes.Buffer
	upstream := upwrappers.Bytes(data)
	if _, err := protodelim.MarshalTo(&ref, upstream); err != nil {
		t.Fatal(err)
	}
	if _, err := (staticproto.MarshalOptions{Deterministic: true}).MarshalTo(&encoded, wrapperspb.Bytes(data)); err != nil || !bytes.Equal(encoded.Bytes(), ref.Bytes()) {
		t.Fatalf("write: %v", err)
	}
	size := int64(proto.Size(upstream))
	for _, limit := range []int64{0, 1, size - 1, size, size + 1, -1} {
		want, got := new(upwrappers.BytesValue), new(wrapperspb.BytesValue)
		upErr := protodelim.UnmarshalOptions{MaxSize: limit}.UnmarshalFrom(bytes.NewReader(ref.Bytes()), want)
		err := staticproto.UnmarshalOptions{MaxSize: limit}.UnmarshalFrom(bytes.NewReader(encoded.Bytes()), got)
		if (err == nil) != (upErr == nil) || !bytes.Equal(want.Value, got.Value) || (err != nil && !errors.Is(err, staticproto.ErrFrameSize)) {
			t.Fatalf("limit %d: upstream %v, static %v", limit, upErr, err)
		}
	}
}

// Shadow optional conveniences with fields: Message and all package-level
// operations must work using codec hooks alone.
type hooksOnly struct {
	*wrapperspb.BytesValue
	Size, MarshalAppend, Unmarshal, CheckInitialized int

	sized    staticproto.MarshalOptions
	checked  staticproto.UnmarshalOptions
	capacity int
}

func (m *hooksOnly) ProtoSize(o staticproto.MarshalOptions) int {
	m.sized = o
	return m.BytesValue.ProtoSize(o)
}

func (m *hooksOnly) ProtoMarshal(b []byte, o staticproto.MarshalOptions) ([]byte, error) {
	m.capacity = cap(b)
	return m.BytesValue.ProtoMarshal(b, o)
}

func (m *hooksOnly) ProtoCheck(o staticproto.UnmarshalOptions) error {
	m.checked = o
	return m.BytesValue.ProtoCheck(o)
}

func TestCodecHooksOnly(t *testing.T) {
	m := &hooksOnly{BytesValue: wrapperspb.Bytes([]byte("payload")), Size: 99}
	var message staticproto.Message = m
	opts := staticproto.MarshalOptions{Deterministic: true, AllowPartial: true}
	b, err := opts.Marshal(message)
	if err != nil || !m.sized.Deterministic || !m.sized.AllowPartial || m.capacity != len(b) {
		t.Fatalf("marshal did not size with caller options: %x, %v, %+v, capacity %d", b, err, m.sized, m.capacity)
	}
	if err := staticproto.CheckInitialized(message); err != nil || m.checked.RecursionLimit != staticproto.RecursionLimit {
		t.Fatalf("initialization did not use codec hook: %+v, %v", m.checked, err)
	}
	if err := staticproto.Unmarshal(b, message); err != nil || string(m.Value) != "payload" {
		t.Fatalf("unmarshal using hooks: %q, %v", m.Value, err)
	}
	staticproto.Reset(message)
	if m.Value != nil || staticproto.Size(message) != 0 {
		t.Fatal("reset using hooks")
	}
}
