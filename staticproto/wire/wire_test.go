package wire_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/sliverarmory/protoc-wasm/staticproto/wire"
	up "google.golang.org/protobuf/encoding/protowire"
)

func TestScalarEncoding(t *testing.T) {
	for _, flag := range []bool{true, false} {
		if wire.EncodeBool(flag) != up.EncodeBool(flag) {
			t.Errorf("EncodeBool(%t)", flag)
		}
	}
	for bit := 0; bit < 64; bit++ {
		p := uint64(1) << bit
		for _, v := range []uint64{p - 1, p, p + 1, ^p, ^uint64(0)} {
			encoded := up.AppendVarint(nil, v)
			if wire.SizeVarint(v) != up.SizeVarint(v) || !bytes.Equal(wire.AppendVarint(nil, v), encoded) {
				t.Fatalf("varint %d", v)
			}
			if wire.EncodeZigZag(int64(v)) != up.EncodeZigZag(int64(v)) || wire.DecodeZigZag(v) != up.DecodeZigZag(v) {
				t.Fatalf("zigzag %d", v)
			}
			f32, f64 := up.AppendFixed32(nil, uint32(v)), up.AppendFixed64(nil, v)
			if !bytes.Equal(wire.AppendFixed32(nil, uint32(v)), f32) || !bytes.Equal(wire.AppendFixed64(nil, v), f64) {
				t.Fatalf("fixed %d", v)
			}
			checkInput(t, encoded)
			checkInput(t, f32)
			checkInput(t, f64)
		}
	}
	for _, n := range []int{0, 1, 127, 128, 16383, 16384} {
		body := strings.Repeat("x", n)
		want := up.AppendString(nil, body)
		if wire.SizeBytes(n) != up.SizeBytes(n) || !bytes.Equal(wire.AppendString(nil, body), want) || !bytes.Equal(wire.AppendBytes(nil, []byte(body)), want) {
			t.Fatalf("bytes length %d", n)
		}
		checkInput(t, want)
		checkInput(t, want[:len(want)-1])
	}
}

func TestFieldNumbers(t *testing.T) {
	for _, n := range []up.Number{-1, 0, 1, 15, 16, up.FirstReservedNumber, up.LastReservedNumber, up.MaxValidNumber, up.MaxValidNumber + 1, math.MaxInt32} {
		if wire.Number(n).IsValid() != n.IsValid() {
			t.Errorf("IsValid(%d)", n)
		}
		for typ := up.Type(0); typ <= 7; typ++ {
			tag := up.AppendTag(nil, n, typ)
			if got := wire.AppendTag(nil, wire.Number(n), wire.Type(typ)); !bytes.Equal(got, tag) {
				t.Fatalf("AppendTag(%d, %d)=%x want %x", n, typ, got, tag)
			}
			checkInput(t, tag)
			checkInput(t, up.AppendFixed64(tag, 0))
		}
	}
	// Field number one beyond the signed representation.
	checkInput(t, up.AppendVarint(nil, 1<<34))
}

// Extend a varint without changing its value.
func overlong(b []byte) []byte {
	b[len(b)-1] |= 128
	return append(b, 0)
}

func TestMalformedAndOverlong(t *testing.T) {
	b := up.AppendVarint(nil, math.MaxUint64)
	for n := 0; n <= len(b); n++ {
		checkInput(t, b[:n])
	}
	for i := 0; i <= 255; i++ {
		b[9] = byte(i)
		checkInput(t, b)
	}
	tag := overlong(up.AppendTag(nil, 1, up.VarintType))
	checkInput(t, append(tag, overlong(up.AppendVarint(nil, 1))...))
	checkInput(t, up.AppendVarint(overlong(up.AppendVarint(nil, 1)), 42))
}

func TestGroups(t *testing.T) {
	const outer = 1
	const inner = 200
	b := up.AppendTag(nil, inner, up.StartGroupType)
	b = up.AppendString(up.AppendTag(b, 3, up.BytesType), "payload")
	b = up.AppendFixed64(up.AppendTag(b, 4, up.Fixed64Type), 42)
	b = up.AppendFixed32(up.AppendTag(b, 5, up.Fixed32Type), 43)
	b = up.AppendVarint(up.AppendTag(b, 6, up.VarintType), 44)
	checkInput(t, up.AppendTag(b, outer, up.EndGroupType)) // mismatched inner end
	b = overlong(up.AppendTag(b, inner, up.EndGroupType))
	checkInput(t, up.AppendTag(b, inner, up.EndGroupType)) // mismatched outer end
	b = overlong(overlong(up.AppendTag(b, outer, up.EndGroupType)))
	b = up.AppendVarint(up.AppendTag(b, 1, up.VarintType), 1) // trailing field
	for i := 0; i <= len(b); i++ {
		checkInput(t, b[:i])
		checkInput(t, append(up.AppendTag(nil, outer, up.StartGroupType), b[:i]...))
	}
	if wire.DefaultRecursionLimit != up.DefaultRecursionLimit {
		t.Fatal("different group recursion limit")
	}
	for depth := up.DefaultRecursionLimit; depth <= up.DefaultRecursionLimit+2; depth++ {
		start := bytes.Repeat(up.AppendTag(nil, outer, up.StartGroupType), depth)
		end := bytes.Repeat(up.AppendTag(nil, outer, up.EndGroupType), depth)
		group := append(start, end...)
		checkInput(t, group)
		checkInput(t, group[1:])
	}
}

func TestParseError(t *testing.T) {
	if wire.ParseError(-1) != io.ErrUnexpectedEOF {
		t.Fatal("truncated input must report unexpected EOF")
	}
	for n := -7; n <= 1; n++ {
		got, want := wire.ParseError(n), up.ParseError(n)
		if (got == nil) != (want == nil) || got != nil && got.Error() != strings.Join(strings.Fields(want.Error()), " ") {
			t.Errorf("ParseError(%d) = %v want %v", n, got, want)
		}
	}
	readErr := errors.New("read failed")
	if _, err := wire.ReadVarint(failedReader{readErr}); err != readErr {
		t.Errorf("ReadVarint error %v", err)
	}
}

type failedReader struct{ err error }

func (r failedReader) ReadByte() (byte, error) { return 0, r.err }

func FuzzConsume(f *testing.F) {
	f.Add(up.AppendVarint(nil, math.MaxUint64))
	f.Add(up.AppendTag(up.AppendTag(nil, 1, up.StartGroupType), 1, up.EndGroupType))
	f.Add(up.AppendBytes(up.AppendTag(nil, 1, up.BytesType), nil))
	f.Fuzz(checkInput)
}

func checkInput(t *testing.T, b []byte) {
	t.Helper()
	v, n := wire.ConsumeVarint(b)
	w, m := up.ConsumeVarint(b)
	if v != w || n != m {
		t.Fatalf("varint %x: (%d,%d) want (%d,%d)", b, v, n, w, m)
	}
	f32, n := wire.ConsumeFixed32(b)
	g32, m := up.ConsumeFixed32(b)
	if f32 != g32 || n != m {
		t.Fatalf("fixed32 %x", b)
	}
	f64, n := wire.ConsumeFixed64(b)
	g64, m := up.ConsumeFixed64(b)
	if f64 != g64 || n != m {
		t.Fatalf("fixed64 %x", b)
	}
	num, typ, n := wire.ConsumeTag(b)
	number, kind, m := up.ConsumeTag(b)
	if num != wire.Number(number) || typ != wire.Type(kind) || n != m {
		t.Fatalf("tag %x: (%d,%d,%d) want (%d,%d,%d)", b, num, typ, n, number, kind, m)
	}
	num, typ, n = wire.ConsumeField(b)
	number, kind, m = up.ConsumeField(b)
	if num != wire.Number(number) || typ != wire.Type(kind) || n != m {
		t.Fatalf("field %x: (%d,%d,%d) want (%d,%d,%d)", b, num, typ, n, number, kind, m)
	}
	body, n := wire.ConsumeBytes(b)
	want, m := up.ConsumeBytes(b)
	if n != m || !bytes.Equal(body, want) || (body == nil) != (want == nil) {
		t.Fatalf("bytes %x: (%x,%d) want (%x,%d)", b, body, n, want, m)
	}
	body, n = wire.ConsumeGroup(1, b)
	want, m = up.ConsumeGroup(1, b)
	if n != m || !bytes.Equal(body, want) || (body == nil) != (want == nil) {
		t.Fatalf("group %x: (%x,%d) want (%x,%d)", b, body, n, want, m)
	}
	a, c := bytes.NewReader(b), bytes.NewReader(b)
	got, err := wire.ReadVarint(a)
	value, wantErr := binary.ReadUvarint(c)
	if got != value || a.Len() != c.Len() || (err == nil) != (wantErr == nil) || err != nil && err.Error() != wantErr.Error() {
		t.Fatalf("read %x: (%d,%v) want (%d,%v)", b, got, err, value, wantErr)
	}
}
