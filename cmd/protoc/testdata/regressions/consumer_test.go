package consumer

import (
	"bytes"
	"testing"

	"example.org/regressions/static/api"
	"example.org/regressions/static/ext"
	upapi "example.org/regressions/upstream/api"
	"example.org/regressions/upstream/child"
	upext "example.org/regressions/upstream/ext"
	"github.com/sliverarmory/protoc-wasm/staticproto"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func upstreamBytes(t *testing.T, m proto.Message) []byte {
	t.Helper()
	b, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestImportedNamesAndPublicAliases(t *testing.T) {
	// Item, its oneof wrappers, State and its constants are all re-exported
	// by api. The concrete types come from the x and child packages.
	want := &upapi.Envelope{
		Item: &upapi.Item{State: upapi.State_READY, Value: &upapi.Item_Text{Text: "first"}},
		Body: &upapi.Envelope_Detail{Detail: &child.Detail{Label: "nested", Count: 42}},
	}
	got := new(api.Envelope)
	if err := staticproto.Unmarshal(upstreamBytes(t, want), got); err != nil {
		t.Fatal(err)
	}
	var item *api.Item = got.GetItem()
	var state api.State = item.GetState()
	if state != api.State_READY || item.GetText() != "first" ||
		got.GetDetail().GetLabel() != "nested" || got.GetDetail().GetCount() != 42 {
		t.Fatalf("decoded item %v, detail %v", item, got.GetDetail())
	}

	item.Value = &api.Item_Number{Number: -9}
	want.Item.Value = &upapi.Item_Number{Number: -9}
	b, err := staticproto.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	back := new(upapi.Envelope)
	if err := proto.Unmarshal(b, back); err != nil || !proto.Equal(back, want) {
		t.Fatalf("upstream read %v, want %v: %v", back, want, err)
	}
}

func TestCollidingGetters(t *testing.T) {
	want := &upapi.Collision{Unknown: []byte("declared"), Size: 65537, MarshalAppend: []byte("field")}
	extra := protowire.AppendString(protowire.AppendTag(nil, 99, protowire.BytesType), "future")
	want.ProtoReflect().SetUnknown(extra)
	input := upstreamBytes(t, want)
	got := new(api.Collision)
	if err := staticproto.Unmarshal(input, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.GetUnknown(), want.GetUnknown()) || !bytes.Equal(got.ProtoUnknown(), extra) {
		t.Fatalf("declared bytes %q, unrecognized wire fields %x", got.GetUnknown(), got.ProtoUnknown())
	}
	if got.GetSize() != want.GetSize() || !bytes.Equal(got.GetMarshalAppend(), want.GetMarshalAppend()) {
		t.Fatalf("size %d, marshal_append %q", got.GetSize(), got.GetMarshalAppend())
	}
	// SetUnknown must update only the declared field. The original unknown
	// wire data must survive this edit and the round trip to upstream.
	want.Unknown, want.Size, want.MarshalAppend = []byte("edited"), 17, []byte("new")
	got.SetUnknown(want.Unknown)
	got.SetSize(want.Size)
	got.SetMarshalAppend(want.MarshalAppend)
	prefix := []byte("prefix")
	out, err := staticproto.MarshalAppend(bytes.Clone(prefix), got)
	if err != nil || !bytes.HasPrefix(out, prefix) {
		t.Fatalf("MarshalAppend with prefix returned %x: %v", out, err)
	}
	if size := staticproto.Size(got); size != len(out)-len(prefix) || size != proto.Size(want) {
		t.Fatalf("reported size %d, written %d, upstream %d", size, len(out)-len(prefix), proto.Size(want))
	}
	back := new(upapi.Collision)
	if err := proto.Unmarshal(out[len(prefix):], back); err != nil || !proto.Equal(back, want) {
		t.Fatalf("upstream read %v, want %v: %v", back, want, err)
	}
}

func TestExtensionRequiredFields(t *testing.T) {
	// Each wire occurrence omits one required field. A singular message
	// extension must merge all occurrences before checking initialization.
	number := upext.E_Detail.TypeDescriptor().Number()
	occurrence := func(part *upext.Pair) []byte {
		t.Helper()
		b, err := proto.MarshalOptions{AllowPartial: true}.Marshal(part)
		if err != nil {
			t.Fatal(err)
		}
		return protowire.AppendBytes(protowire.AppendTag(nil, number, protowire.BytesType), b)
	}
	first := occurrence(&upext.Pair{Id: proto.Uint32(7)})
	second := occurrence(&upext.Pair{Name: proto.String("combined")})
	t.Run("missing", func(t *testing.T) {
		upErr := proto.Unmarshal(first, new(upext.Container))
		staticErr := staticproto.Unmarshal(first, new(ext.Container))
		partial := new(ext.Container)
		if err := (staticproto.UnmarshalOptions{AllowPartial: true}).Unmarshal(first, partial); err != nil {
			t.Fatal(err)
		}
		if staticproto.GetExtension(partial, ext.E_Detail).GetId() != 7 || staticproto.CheckInitialized(partial) == nil {
			t.Fatal("partial extension lost or considered initialized")
		}
		if upErr == nil || staticErr == nil {
			t.Fatalf("missing required field: upstream %v, static %v", upErr, staticErr)
		}
	})
	t.Run("split", func(t *testing.T) {
		wire := append(first, second...)
		want := new(upext.Container)
		got := new(ext.Container)
		upErr := proto.Unmarshal(wire, want)
		staticErr := staticproto.Unmarshal(wire, got)
		if upErr != nil || staticErr != nil {
			t.Fatalf("split extension: upstream %v, static %v", upErr, staticErr)
		}
		compareDeterministic(t, want, got)
		compareDeterministic(t, &upext.Nested{Child: want}, &ext.Nested{Child: got})
		ref := proto.GetExtension(want, upext.E_Detail).(*upext.Pair)
		merged, err := staticproto.ReadExtension(got, ext.E_Detail)
		if err != nil || merged.GetId() != ref.GetId() || merged.GetName() != ref.GetName() {
			t.Fatalf("static merged %v, upstream %v: %v", merged, ref, err)
		}
		out, err := staticproto.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		back := new(upext.Container)
		if err := proto.Unmarshal(out, back); err != nil || !proto.Equal(back, want) {
			t.Fatalf("upstream read %v, want %v: %v", back, want, err)
		}
	})
}
