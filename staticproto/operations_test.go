package staticproto_test

import (
	"bytes"
	"math"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/sliverarmory/protoc-wasm/staticproto"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/structpb"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/wrapperspb"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	upstruct "google.golang.org/protobuf/types/known/structpb"
	upwrappers "google.golang.org/protobuf/types/known/wrapperspb"
)

func TestEqualAgainstUpstream(t *testing.T) {
	var nilValue *structpb.Value
	var upNilValue *upstruct.Value
	negZero := math.Copysign(0, -1)
	for _, tc := range []struct {
		name string
		x, y staticproto.Message
		a, b proto.Message
	}{
		{"nil", nil, nil, nil, nil},
		{"typed nil", nilValue, nilValue, upNilValue, upNilValue},
		{"nil interface", nilValue, nil, upNilValue, nil},
		{"empty", nilValue, &structpb.Value{}, upNilValue, &upstruct.Value{}},
		{"different type", &structpb.Value{}, &structpb.Struct{}, &upstruct.Value{}, &upstruct.Struct{}},
		{"bytes", wrapperspb.Bytes(nil), wrapperspb.Bytes([]byte{}), upwrappers.Bytes(nil), upwrappers.Bytes([]byte{})},
		{"NaN", wrapperspb.Double(math.NaN()), wrapperspb.Double(-math.NaN()), upwrappers.Double(math.NaN()), upwrappers.Double(-math.NaN())},
		{"implicit zero", wrapperspb.Double(negZero), wrapperspb.Double(0), upwrappers.Double(negZero), upwrappers.Double(0)},
		{"oneof zero", structpb.NewNumberValue(negZero), structpb.NewNumberValue(0), upstruct.NewNumberValue(negZero), upstruct.NewNumberValue(0)},
		{"oneof presence", structpb.NewBoolValue(false), &structpb.Value{}, upstruct.NewBoolValue(false), &upstruct.Value{}},
		{"nil wrapper", &structpb.Value{Kind: (*structpb.Value_StringValue)(nil)}, &structpb.Value{},
			&upstruct.Value{Kind: (*upstruct.Value_StringValue)(nil)}, &upstruct.Value{}},
		{"nil payload", structpb.NewStructValue(nil), structpb.NewStructValue(&structpb.Struct{}),
			upstruct.NewStructValue(nil), upstruct.NewStructValue(&upstruct.Struct{})},
		{"list element", &structpb.ListValue{Values: []*structpb.Value{nil}}, &structpb.ListValue{Values: []*structpb.Value{{}}},
			&upstruct.ListValue{Values: []*upstruct.Value{nil}}, &upstruct.ListValue{Values: []*upstruct.Value{{}}}},
		{"map element", &structpb.Struct{Fields: map[string]*structpb.Value{"k": nil}}, &structpb.Struct{Fields: map[string]*structpb.Value{"k": {}}},
			&upstruct.Struct{Fields: map[string]*upstruct.Value{"k": nil}}, &upstruct.Struct{Fields: map[string]*upstruct.Value{"k": {}}}},
		{"map key", &structpb.Struct{Fields: map[string]*structpb.Value{"k": nil}}, &structpb.Struct{Fields: map[string]*structpb.Value{"j": nil}},
			&upstruct.Struct{Fields: map[string]*upstruct.Value{"k": nil}}, &upstruct.Struct{Fields: map[string]*upstruct.Value{"j": nil}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := proto.Equal(tc.a, tc.b)
			if staticproto.Equal(tc.x, tc.y) != want || staticproto.Equal(tc.y, tc.x) != want {
				t.Errorf("Equal disagreed with upstream, want %v in both directions", want)
			}
		})
	}
}

func TestCloneAndMergeAgainstUpstream(t *testing.T) {
	for _, tc := range []struct {
		name     string
		dst, src any
	}{
		{"merge nested and replace key", map[string]any{"keep": true, "replace": map[string]any{"old": true}}, map[string]any{"replace": map[string]any{"new": false}}},
		{"append", []any{"a"}, []any{"b", map[string]any{"c": 1}}},
		{"replace oneof", []any{"a"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dst, err := structpb.NewValue(tc.dst)
			if err != nil {
				t.Fatal(err)
			}
			src, err := structpb.NewValue(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			upDst, err := upstruct.NewValue(tc.dst)
			if err != nil {
				t.Fatal(err)
			}
			upSrc, err := upstruct.NewValue(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			staticproto.Merge(dst, src)
			proto.Merge(upDst, upSrc)
			copyDst := staticproto.CloneOf(dst)
			if copyDst == dst || !staticproto.Equal(copyDst, dst) {
				t.Fatal("CloneOf must return a distinct equal message")
			}
			upCopy := proto.CloneOf(upDst)
			// Mutating a deep node in the source must not change the destination.
			switch v := tc.src.(type) {
			case []any:
				src.GetListValue().Values[len(v)-1].GetStructValue().Fields["c"].Reset()
			case map[string]any:
				src.GetStructValue().Fields["replace"].GetStructValue().Fields["new"].Reset()
			default:
				src.Kind.(*structpb.Value_BoolValue).BoolValue = true
			}
			if diff := cmp.Diff(upDst.AsInterface(), dst.AsInterface()); diff != "" {
				t.Errorf("merge (-upstream +static)\n%s", diff)
			}
			staticproto.Merge(dst, dst)
			proto.Merge(upDst, upDst)
			if diff := cmp.Diff(upDst.AsInterface(), dst.AsInterface()); diff != "" {
				t.Errorf("self merge (-upstream +static)\n%s", diff)
			}
			if diff := cmp.Diff(upCopy.AsInterface(), copyDst.AsInterface()); diff != "" {
				t.Errorf("clone (-upstream +static)\n%s", diff)
			}
		})
	}
}

func TestNilCloneAndMerge(t *testing.T) {
	var nilValue *structpb.Value
	if staticproto.Clone(nil) != nil || staticproto.Clone(nilValue) != nilValue || staticproto.CloneOf(nilValue) != nil {
		t.Fatal("Clone lost nil or concrete type")
	}
	dst := structpb.NewBoolValue(true)
	staticproto.Merge(dst, nilValue)
	if !dst.GetBoolValue() {
		t.Fatal("typed nil source modified destination")
	}
	staticproto.Merge(dst, structpb.NewStructValue(nil))
	if dst.GetStructValue() == nil {
		t.Fatal("missing oneof message after merge")
	}
	for name, f := range map[string]func(){
		"invalid destination": func() { staticproto.Merge(nilValue, dst) },
		"invalid source":      func() { staticproto.Merge(dst, nil) },
		"different types":     func() { staticproto.Merge(dst, &structpb.Struct{}) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("expected panic")
				}
			}()
			f()
		})
	}
}

func TestUnknownOperationsAgainstUpstream(t *testing.T) {
	field := func(num protowire.Number, n uint64) []byte {
		return protowire.AppendVarint(protowire.AppendTag(nil, num, protowire.VarintType), n)
	}
	a, b, c := field(100, 1), field(101, 2), field(100, 3)
	x, y := wrapperspb.Bytes(a), wrapperspb.Bytes(a)
	upX, upY := upwrappers.Bytes(bytes.Clone(a)), upwrappers.Bytes(bytes.Clone(a))
	raw := bytes.Join([][]byte{a, b, c}, nil)
	x.ProtoSetUnknown(raw)
	upX.ProtoReflect().SetUnknown(bytes.Clone(raw))
	for _, fields := range [][][]byte{{a, c, b}, {b, c, a}, {a, b, b}} {
		other := bytes.Join(fields, nil)
		y.ProtoSetUnknown(other)
		upY.ProtoReflect().SetUnknown(other)
		if staticproto.Equal(x, y) != proto.Equal(upX, upY) {
			t.Errorf("different equality for %x and %x", raw, other)
		}
	}
	cloned := staticproto.Clone(x).(*wrapperspb.BytesValue)
	cloned.Value[0]++
	cloned.ProtoUnknown()[0]++
	if !bytes.Equal(x.Value, upX.Value) || !bytes.Equal(x.ProtoUnknown(), upX.ProtoReflect().GetUnknown()) {
		t.Fatal("cloned bytes alias original")
	}
	staticproto.Merge(x, x)
	proto.Merge(upX, upX)
	if !bytes.Equal(x.ProtoUnknown(), upX.ProtoReflect().GetUnknown()) {
		t.Fatal("self merge lost unknown fields")
	}
}
