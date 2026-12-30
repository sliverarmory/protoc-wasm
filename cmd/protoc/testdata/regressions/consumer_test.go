package consumer

import (
	"bytes"
	"testing"

	"example.org/regressions/static/api"
	staticchild "example.org/regressions/static/child"
	"example.org/regressions/static/ext"
	upapi "example.org/regressions/upstream/api"
	"example.org/regressions/upstream/child"
	upext "example.org/regressions/upstream/ext"
	proto "github.com/sliverarmory/protoc-wasm/staticproto"
	"google.golang.org/protobuf/encoding/protowire"
	upstream "google.golang.org/protobuf/proto"
)

func upstreamBytes(t *testing.T, m upstream.Message) []byte {
	t.Helper()
	b, err := upstream.Marshal(m)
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
	if err := proto.Unmarshal(upstreamBytes(t, want), got); err != nil {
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
	b, err := proto.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	back := new(upapi.Envelope)
	if err := upstream.Unmarshal(b, back); err != nil || !upstream.Equal(back, want) {
		t.Fatalf("upstream read %v, want %v: %v", back, want, err)
	}
}

func TestCollidingGetters(t *testing.T) {
	want := &upapi.Collision{Unknown: []byte("declared"), Size: 65537, MarshalAppend: []byte("field")}
	extra := protowire.AppendString(protowire.AppendTag(nil, 99, protowire.BytesType), "future")
	want.ProtoReflect().SetUnknown(extra)
	input := upstreamBytes(t, want)
	got := &api.Collision{Unknown: []byte("stale"), Size: 1, MarshalAppend: []byte("old")}
	if err := proto.Unmarshal(input, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.GetUnknown(), want.GetUnknown()) || !bytes.Equal(got.ProtoUnknown(), extra) {
		t.Fatalf("declared bytes %q, unrecognized wire fields %x", got.GetUnknown(), got.ProtoUnknown())
	}
	if got.Size != want.Size || got.GetSize() != want.GetSize() || !bytes.Equal(got.MarshalAppend, want.MarshalAppend) || !bytes.Equal(got.GetMarshalAppend(), want.GetMarshalAppend()) {
		t.Fatalf("size %d, marshal_append %q", got.GetSize(), got.GetMarshalAppend())
	}
	// SetUnknown must update only the declared field. The original unknown
	// wire data must survive this edit and the round trip to upstream.
	want.Unknown, want.Size, want.MarshalAppend = []byte("edited"), 17, []byte("new")
	got.SetUnknown(want.Unknown)
	got.Size = want.Size
	got.MarshalAppend = want.MarshalAppend
	prefix := []byte("prefix")
	out, err := proto.MarshalAppend(bytes.Clone(prefix), got)
	if err != nil || !bytes.HasPrefix(out, prefix) {
		t.Fatalf("MarshalAppend with prefix returned %x: %v", out, err)
	}
	if size := proto.Size(got); size != len(out)-len(prefix) || size != upstream.Size(want) {
		t.Fatalf("reported size %d, written %d, upstream %d", size, len(out)-len(prefix), upstream.Size(want))
	}
	back := new(upapi.Collision)
	if err := upstream.Unmarshal(out[len(prefix):], back); err != nil || !upstream.Equal(back, want) {
		t.Fatalf("upstream read %v, want %v: %v", back, want, err)
	}
}

// This is the package-level signature used by import-only rewrites in callers.
func marshalMessage(m proto.Message) ([]byte, error) { return proto.Marshal(m) }

func checkWireAPI(t *testing.T, want upstream.Message, src, dst proto.Message, back upstream.Message) {
	t.Helper()
	input := upstreamBytes(t, want)
	b, err := marshalMessage(src)
	if err != nil || !bytes.Equal(b, input) || proto.Size(src) != len(input) {
		t.Fatalf("default marshal: %v\nupstream %x\nstatic   %x", err, input, b)
	}
	compareDeterministic(t, want, src)
	if err := (proto.UnmarshalOptions{}).Unmarshal(input, dst); err != nil || !proto.Equal(src, dst) {
		t.Fatalf("decode %T: %v", dst, err)
	}
	if err := upstream.Unmarshal(b, back); err != nil || !upstream.Equal(back, want) {
		t.Fatalf("upstream decode %T: %v", back, err)
	}
	if err := proto.CheckInitialized(src); err != nil {
		t.Fatal(err)
	}
	clone := proto.Clone(src)
	if !proto.Equal(src, clone) {
		t.Fatalf("clone %T", src)
	}
	proto.Reset(clone)
	proto.Merge(clone, src)
	if !proto.Equal(src, clone) {
		t.Fatalf("reset and merge %T", src)
	}
	appended, err := (proto.MarshalOptions{}).MarshalAppend([]byte{0xff}, src)
	if err != nil || !bytes.Equal(appended, append([]byte{0xff}, input...)) {
		t.Fatalf("append %T: %x, %v", src, appended, err)
	}
}

func TestDirectSizeFields(t *testing.T) {
	file := &api.FileInfo{Name: "payload", Size: 1 << 40}
	file.Size++
	if file.GetSize() != file.Size {
		t.Fatal("direct field and getter differ")
	}
	checkWireAPI(t, &upapi.FileInfo{Name: file.Name, Size: file.Size}, file, new(api.FileInfo), new(upapi.FileInfo))
	dns := &api.DNSMessage{Size: 65537, Data: []byte("dns")}
	dns.Size += uint64(len(dns.Data))
	checkWireAPI(t, &upapi.DNSMessage{Size: dns.Size, Data: dns.Data}, dns, new(api.DNSMessage), new(upapi.DNSMessage))
	checkWireAPI(t, &upapi.SizeOnly{Size: 17}, &api.SizeOnly{Size: 17}, new(api.SizeOnly), new(upapi.SizeOnly))
	checkWireAPI(t, &upapi.SizeOnlyCopy{Size: 17}, &api.SizeOnlyCopy{Size: 17}, new(api.SizeOnlyCopy), new(upapi.SizeOnlyCopy))
}

func TestConvenienceNameFields(t *testing.T) {
	want := &upapi.ConvenienceNames{
		Size: 9, MarshalAppend: []byte("append"), UnmarshalMerge: []byte("merge"), CheckInitialized: true,
		GetUnknown: []byte("get"), SetUnknown: []byte("set"), Marshal_: "marshal", Unmarshal_: "unmarshal", Reset_: "reset", String_: "string", ProtoExtensions: 42,
	}
	src := &api.ConvenienceNames{
		Size: want.Size, MarshalAppend: want.MarshalAppend, UnmarshalMerge: want.UnmarshalMerge, CheckInitialized: want.CheckInitialized,
		GetUnknown: want.GetUnknown, SetUnknown: want.SetUnknown, Marshal_: want.Marshal_, Unmarshal_: want.Unmarshal_, Reset_: want.Reset_, String_: want.String_, ProtoExtensions: want.ProtoExtensions,
	}
	checkWireAPI(t, want, src, new(api.ConvenienceNames), new(upapi.ConvenienceNames))
}

func TestSetterNameFields(t *testing.T) {
	want := &upapi.SetterNames{
		Name: "name", SetName: "setter", Count: upstream.Uint32(0), HasCount: true, ClearCount: true,
		Payload: []byte{}, SetPayload: "bytes setter", Body: &upapi.SetterNames_Detail{Detail: &child.Detail{Label: "nested", Count: 42}},
		SetDetail: "message setter", SetRaw: "scalar setter", HasBody: true, ClearBody: true, HasDetail: true, ClearDetail: true,
	}
	src := &api.SetterNames{
		Name: want.Name, SetName: want.SetName, Count: proto.Uint32(0), HasCount: true, ClearCount: true,
		Payload: []byte{}, SetPayload: want.SetPayload, Body: &api.SetterNames_Detail{Detail: &staticchild.Detail{Label: "nested", Count: 42}},
		SetDetail: want.SetDetail, SetRaw: want.SetRaw, HasBody: true, ClearBody: true, HasDetail: true, ClearDetail: true,
	}
	dst := new(api.SetterNames)
	checkWireAPI(t, want, src, dst, new(upapi.SetterNames))
	if dst.Count == nil || dst.Payload == nil || dst.GetDetail().GetCount() != 42 {
		t.Fatal("decoder lost presence or omitted a oneof message without a setter")
	}
	want.Body, src.Body = &upapi.SetterNames_Raw{Raw: []byte{}}, &api.SetterNames_Raw{Raw: []byte{}}
	checkWireAPI(t, want, src, dst, new(upapi.SetterNames))
	if _, ok := dst.Body.(*api.SetterNames_Raw); !ok {
		t.Fatal("decoder lost a scalar oneof without a setter")
	}
	// Repeated wire occurrences merge a oneof message even without SetDetail.
	var split []byte
	for _, part := range []*child.Detail{{Label: "combined"}, {Count: 42}} {
		split = protowire.AppendBytes(protowire.AppendTag(split, 8, protowire.BytesType), upstreamBytes(t, part))
	}
	if err := proto.Unmarshal(split, dst); err != nil || dst.GetDetail().GetLabel() != "combined" || dst.GetDetail().GetCount() != 42 {
		t.Fatalf("oneof merge without setter: %v", err)
	}
}

func TestOneofStorageAndCaseNames(t *testing.T) {
	want := &upapi.OneofNames{
		Value: "value", Count: upstream.Uint32(0), SetValue: &upapi.OneofNames_Text{Text: "text"},
		HasCount: &upapi.OneofNames_Number{Number: 42}, ClearCount: &upapi.OneofNames_Flag{Flag: true},
		Size: &upapi.OneofNames_Data{Data: []byte("data")}, MarshalAppend: &upapi.OneofNames_Payload{Payload: []byte("payload")},
	}
	src := &api.OneofNames{
		Value: want.Value, Count: proto.Uint32(0), SetValue: &api.OneofNames_Text{Text: "text"},
		HasCount: &api.OneofNames_Number{Number: 42}, ClearCount: &api.OneofNames_Flag{Flag: true},
		Size: &api.OneofNames_Data{Data: []byte("data")}, MarshalAppend: &api.OneofNames_Payload{Payload: []byte("payload")},
	}
	checkWireAPI(t, want, src, new(api.OneofNames), new(upapi.OneofNames))
	for _, tc := range []struct {
		want *upapi.CaseNames
		src  *api.CaseNames
	}{
		{&upapi.CaseNames{Value: &upapi.CaseNames_Size{Size: 17}}, &api.CaseNames{Value: &api.CaseNames_Size{Size: 17}}},
		{&upapi.CaseNames{Value: &upapi.CaseNames_MarshalAppend{MarshalAppend: []byte("append")}}, &api.CaseNames{Value: &api.CaseNames_MarshalAppend{MarshalAppend: []byte("append")}}},
		{&upapi.CaseNames{Value: &upapi.CaseNames_CheckInitialized{CheckInitialized: "check"}}, &api.CaseNames{Value: &api.CaseNames_CheckInitialized{CheckInitialized: "check"}}},
		{&upapi.CaseNames{Value: &upapi.CaseNames_ProtoSize{ProtoSize: 42}}, &api.CaseNames{Value: &api.CaseNames_ProtoSize{ProtoSize: 42}}},
	} {
		checkWireAPI(t, tc.want, tc.src, new(api.CaseNames), new(upapi.CaseNames))
		if tc.src.Size() != upstream.Size(tc.want) {
			t.Fatal("wrapper field suppressed the message convenience method")
		}
	}
}

func TestExtensionRequiredFields(t *testing.T) {
	// Each wire occurrence omits one required field. A singular message
	// extension must merge all occurrences before checking initialization.
	number := upext.E_Detail.TypeDescriptor().Number()
	occurrence := func(part *upext.Pair) []byte {
		t.Helper()
		b, err := upstream.MarshalOptions{AllowPartial: true}.Marshal(part)
		if err != nil {
			t.Fatal(err)
		}
		return protowire.AppendBytes(protowire.AppendTag(nil, number, protowire.BytesType), b)
	}
	first := occurrence(&upext.Pair{Id: upstream.Uint32(7)})
	second := occurrence(&upext.Pair{Name: upstream.String("combined")})
	t.Run("missing", func(t *testing.T) {
		upErr := upstream.Unmarshal(first, new(upext.Container))
		staticErr := proto.Unmarshal(first, new(ext.Container))
		partial := new(ext.Container)
		if err := (proto.UnmarshalOptions{AllowPartial: true}).Unmarshal(first, partial); err != nil {
			t.Fatal(err)
		}
		if proto.GetExtension(partial, ext.E_Detail).GetId() != 7 || proto.CheckInitialized(partial) == nil {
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
		upErr := upstream.Unmarshal(wire, want)
		staticErr := proto.Unmarshal(wire, got)
		if upErr != nil || staticErr != nil {
			t.Fatalf("split extension: upstream %v, static %v", upErr, staticErr)
		}
		compareDeterministic(t, want, got)
		compareDeterministic(t, &upext.Nested{Child: want}, &ext.Nested{Child: got})
		ref := upstream.GetExtension(want, upext.E_Detail).(*upext.Pair)
		merged, err := proto.ReadExtension(got, ext.E_Detail)
		if err != nil || merged.GetId() != ref.GetId() || merged.GetName() != ref.GetName() {
			t.Fatalf("static merged %v, upstream %v: %v", merged, ref, err)
		}
		out, err := proto.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		back := new(upext.Container)
		if err := upstream.Unmarshal(out, back); err != nil || !upstream.Equal(back, want) {
			t.Fatalf("upstream read %v, want %v: %v", back, want, err)
		}
	})
}
