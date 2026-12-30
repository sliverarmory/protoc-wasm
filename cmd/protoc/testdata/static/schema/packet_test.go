package packet

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"testing"

	"example.org/static/base"
	proto "github.com/sliverarmory/protoc-wasm/staticproto"
)

func TestStaticRoundTrip(t *testing.T) {
	Default_Packet_Name = "default"
	in := &Packet{
		Pair:  &base.Pair{Left: proto.Int32(-1), Right: proto.Int32(0), Extra: &base.Pair_Extra{Payload: bytes.Repeat([]byte{1}, 16384)}},
		Flags: []bool{false, true, true}, Values: []int32{math.MinInt32, -1, 0, math.MaxInt32}, Deltas: []int64{math.MinInt64, -1, 0, math.MaxInt64},
		Counters: map[bool]uint64{false: 0, true: math.MaxUint64}, Ratio: proto.Float32(float32(math.Copysign(0, -1))),
	}
	in.SetBlob(nil)
	b, err := in.MarshalAppend([]byte{1, 2, 3})
	if err != nil || len(b) != in.Size()+3 || !bytes.Equal(b[:3], []byte{1, 2, 3}) {
		t.Fatalf("append: %v length %d vs %d", err, len(b), in.Size())
	}
	got := &Packet{Name: proto.String("stale")}
	if err := got.Unmarshal(b[3:]); err != nil {
		t.Fatal(err)
	}
	clear(b)
	if !proto.Equal(in, got) || !got.HasBlob() || got.GetName() != "default" || !math.Signbit(float64(got.GetRatio())) {
		t.Fatal("round trip, reset, input isolation, -0, or oneof presence")
	}
}

func TestMergeThenValidate(t *testing.T) {
	var p Packet
	// Each partial Pair is missing one required field. Merging must precede validation.
	for _, tag := range []byte{10, 50} {
		if err := p.Unmarshal([]byte{tag, 2, 8, 1, tag, 2, 16, 2}); err != nil {
			t.Fatal(err)
		}
		pair := p.GetPair()
		if tag == 50 {
			pair = p.GetDetail()
		}
		if pair.GetLeft() != 1 || pair.GetRight() != 2 {
			t.Fatalf("lost merged values for tag %d", tag)
		}
	}
	if err := p.Unmarshal([]byte{50, 2, 8, 1, 58, 0}); err != nil || !p.HasBlob() || p.HasDetail() {
		t.Fatalf("oneof replacement: %v", err)
	}
	for _, invalid := range []*Packet{
		{Pair: new(base.Pair)},
		{Pairs: []*base.Pair{nil}},
		{Keyed: map[string]*base.Pair{"missing": nil}},
	} {
		if _, err := invalid.Marshal(); err == nil || invalid.CheckInitialized() == nil {
			t.Fatal("missing required fields")
		}
	}
	if err := p.UnmarshalMerge([]byte{66, 0}, 1); !errors.Is(err, proto.ErrDepth) {
		t.Fatalf("depth: %v", err)
	}
}

func TestMixedPackingAndUnknown(t *testing.T) {
	var p Packet
	// Mixed packing for repeated bool and sint64, plus a known number with a different wire type.
	b := []byte{16, 1, 18, 2, 0, 1, 34, 2, 1, 2, 32, 0, 8, 1}
	if err := p.Unmarshal(b); err != nil {
		t.Fatal(err)
	}
	clear(b)
	if !slices.Equal(p.Flags, []bool{true, false, true}) || !slices.Equal(p.Deltas, []int64{-1, 1, 0}) || !bytes.Equal(p.GetUnknown(), []byte{8, 1}) {
		t.Fatal("lost packed or unknown fields")
	}
}

func TestExtensions(t *testing.T) {
	Default_Label = "absent"
	pair := &base.Pair{Left: proto.Int32(0), Right: proto.Int32(1)}
	// Preserve an unknown tag and a wrong-wire-type occurrence of field 100.
	unknown := []byte{80, 1, 0xa0, 6, 1}
	pair.SetUnknown(unknown)
	if proto.HasExtension(pair, E_Label) || proto.GetExtension(pair, E_Label) != "absent" {
		t.Fatal("extension default")
	}
	for _, err := range []error{
		proto.SetExtension(pair, E_Label, "original"),
		proto.SetExtension(pair, E_Label, "replacement"),
		proto.SetExtension(pair, E_Numbers, []uint32{0, math.MaxUint32}),
		proto.SetExtension(pair, E_Linked, &base.Pair{Left: proto.Int32(-3), Right: proto.Int32(4)}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	b, err := proto.Marshal(pair)
	if err != nil {
		t.Fatal(err)
	}
	got := new(base.Pair)
	if err := proto.Unmarshal(b, got); err != nil {
		t.Fatal(err)
	}
	if !proto.HasExtension(got, E_Label) || proto.GetExtension(got, E_Label) != "replacement" || !slices.Equal(proto.GetExtension(got, E_Numbers), []uint32{0, math.MaxUint32}) || proto.GetExtension(got, E_Linked).GetLeft() != -3 {
		t.Fatal("extension round trip")
	}
	if err := proto.ClearExtension(got, E_Label); err != nil || proto.HasExtension(got, E_Label) || !bytes.HasPrefix(got.GetUnknown(), unknown) {
		t.Fatal("failed to remove just label")
	}
	// An empty embedded Pair is missing both required fields.
	got.SetUnknown([]byte{0xb2, 6, 0})
	if _, err := proto.ReadExtension(got, E_Linked); err == nil {
		t.Fatal("strict read accepted an incomplete extension")
	}
	if partial := proto.GetExtension(got, E_Linked); partial == nil || proto.CheckInitialized(partial) == nil {
		t.Fatal("expected an uninitialized partial message")
	}
	// The embedded Pair ends in a truncated varint. Neither API may accept it.
	got.SetUnknown([]byte{0xb2, 6, 1, 0x80})
	if _, err := proto.ReadExtension(got, E_Linked); err == nil || proto.GetExtension(got, E_Linked) != nil {
		t.Fatal("malformed extension was not rejected on read")
	}
}

func TestSharedCodecs(t *testing.T) {
	if new(Stamp).GetOffset() != 1 || new(StampCopy).GetOffset() != 2 {
		t.Fatal("lost per-type default")
	}
	for _, tc := range []struct {
		message proto.Message
		wire    []byte
	}{
		{&Stamp{Offset: proto.Int32(5)}, []byte{8, 10}},
		{&StampCopy{Offset: proto.Int32(5)}, []byte{8, 10}},
		{&Moved{Offset: proto.Int32(5)}, []byte{16, 10}},
		{&Plain{Offset: proto.Int32(5)}, []byte{8, 5}},
	} {
		b, err := proto.Marshal(tc.message)
		if err != nil || !bytes.Equal(b, tc.wire) || len(b) != proto.Size(tc.message) {
			t.Fatalf("%T: %x, %v", tc.message, b, err)
		}
	}
	var got StampCopy
	if err := got.Unmarshal([]byte{8, 10}); err != nil || got.GetOffset() != 5 {
		t.Fatalf("shared decode: %v, %v", got, err)
	}
}

func TestRejectMalformed(t *testing.T) {
	for _, b := range [][]byte{
		{0}, {0x80}, {0x0c}, {10, 2, 8, 1}, {10, 0}, {10, 0xff}, {26, 1, 1}, {42, 1, 8}, {34, 1, 0x80}, {11, 20}, {0x80, 0x80, 0x80, 0x80, 0x10, 1},
	} {
		if err := new(Packet).Unmarshal(b); err == nil {
			t.Errorf("accepted %x", b)
		}
	}
}
