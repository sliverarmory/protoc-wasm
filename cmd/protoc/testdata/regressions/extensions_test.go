package consumer

import (
	"bytes"
	"slices"
	"testing"

	"example.org/regressions/static/ext"
	"example.org/regressions/static/extra"
	up "example.org/regressions/upstream/ext"
	upextra "example.org/regressions/upstream/extra"
	upopt "example.org/regressions/upstream/options"
	sp "github.com/sliverarmory/protoc-wasm/staticproto"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestSuppliedDefaults(t *testing.T) {
	m, ref := new(ext.Defaults), new(up.Defaults)
	if m.GetLabel() != "" || m.GetData() != nil {
		t.Fatal("defaults present before setup")
	}
	ext.Default_Defaults_Label = ref.GetLabel()
	ext.Default_Defaults_Data = ref.GetData()
	t.Cleanup(func() { ext.Default_Defaults_Label = ""; ext.Default_Defaults_Data = nil })
	if m.GetLabel() != ref.GetLabel() || !bytes.Equal(m.GetData(), ref.GetData()) || m.HasData() || m.HasLabel() {
		t.Fatal("default or explicit presence")
	}
	m.GetData()[0]++
	if !bytes.Equal(m.GetData(), ref.GetData()) {
		t.Fatal("default bytes aliased")
	}
	m.SetLabel("")
	m.SetData(nil)
	if !m.HasData() || !m.HasLabel() || m.GetLabel() != "" || len(m.GetData()) != 0 {
		t.Fatal("explicit zero lost")
	}
}

func TestRangeExtensions(t *testing.T) {
	ref := new(up.Container)
	proto.SetExtension(ref, up.E_Comment, "value")
	proto.SetExtension(ref, up.E_Deltas, []int32{-123, 0, 13})
	proto.SetExtension(ref, up.E_Detail, &up.Pair{Id: proto.Uint32(1), Name: proto.String("first")})
	got := new(ext.Container)
	if err := sp.Unmarshal(upstreamBytes(t, ref), got); err != nil {
		t.Fatal(err)
	}
	var want, have []int32
	proto.RangeExtensions(ref, func(k protoreflect.ExtensionType, v any) bool {
		want = append(want, int32(k.TypeDescriptor().Number()))
		return true
	})
	slices.Sort(want)
	err := sp.RangeExtensions(got, func(k sp.ExtensionType, v any) bool {
		have = append(have, int32(k.FieldNumber()))
		switch k {
		case ext.E_Comment:
			if v.(string) != proto.GetExtension(ref, up.E_Comment).(string) {
				t.Error("string extension")
			}
		case ext.E_Deltas:
			if !slices.Equal(v.([]int32), proto.GetExtension(ref, up.E_Deltas).([]int32)) {
				t.Error("packed extension")
			}
		case ext.E_Detail:
			if v.(*ext.Pair).GetId() != 1 {
				t.Error("message extension")
			}
		}
		return true
	})
	if err != nil || !slices.Equal(have, want) {
		t.Fatalf("range: %v, %v vs %v", err, have, want)
	}
	calls := 0
	if err := sp.RangeExtensions(got, func(sp.ExtensionType, any) bool { calls++; return false }); err != nil || calls != 1 {
		t.Fatal("early exit")
	}
	compareDeterministic(t, ref, got)
	a, b := proto.CloneOf(ref), sp.CloneOf(got)
	proto.Merge(a, ref)
	sp.Merge(b, got)
	compareDeterministic(t, a, b)
	if proto.Equal(a, ref) != sp.Equal(b, got) {
		t.Fatal("merged extension equality")
	}
}

func TestExternalExtension(t *testing.T) {
	ref := new(up.Container)
	keys := []sp.ExtensionType{extra.E_External}
	opts := sp.UnmarshalOptions{Extensions: keys, DiscardUnknown: true}
	got := new(ext.Container)
	part := &up.Pair{Id: proto.Uint32(4)}
	proto.SetExtension(ref, upextra.E_External, part)
	incomplete, err := proto.MarshalOptions{AllowPartial: true}.Marshal(ref)
	if err != nil {
		t.Fatal(err)
	}
	if opts.Unmarshal(incomplete, got) == nil || proto.Unmarshal(incomplete, new(up.Container)) == nil {
		t.Fatal("incomplete external extension accepted")
	}
	part.Name = proto.String("ok")
	part.ProtoReflect().SetUnknown(upstreamBytes(t, &upopt.Future{Version: 4}))
	proto.SetExtension(ref, up.E_Comment, "other")
	wire := upstreamBytes(t, ref)
	if err := (proto.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(wire, ref); err != nil {
		t.Fatal(err)
	}
	if err := opts.Unmarshal(wire, got); err != nil {
		t.Fatal(err)
	}
	if sp.GetExtension(got, extra.E_External).GetName() != part.GetName() {
		t.Fatal("lost external key")
	}
	out, err := sp.MarshalOptions{Deterministic: true, Extensions: keys}.Marshal(got)
	want, _ := proto.MarshalOptions{Deterministic: true}.Marshal(ref)
	if err != nil || !bytes.Equal(out, want) {
		t.Fatalf("external wire: %x vs %x, %v", out, want, err)
	}
}
