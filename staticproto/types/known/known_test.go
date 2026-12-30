package known_test

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/sliverarmory/protoc-wasm/staticproto"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/anypb"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/durationpb"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/emptypb"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/fieldmaskpb"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/structpb"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/timestamppb"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/wrapperspb"
	"google.golang.org/protobuf/proto"
	upany "google.golang.org/protobuf/types/known/anypb"
	upduration "google.golang.org/protobuf/types/known/durationpb"
	upempty "google.golang.org/protobuf/types/known/emptypb"
	upmask "google.golang.org/protobuf/types/known/fieldmaskpb"
	upstruct "google.golang.org/protobuf/types/known/structpb"
	uptime "google.golang.org/protobuf/types/known/timestamppb"
	upwrappers "google.golang.org/protobuf/types/known/wrapperspb"
)

func TestWireCompatibility(t *testing.T) {
	items := map[string]any{"mixed": []any{nil, false, 0, "", map[string]any{"nested": []byte{0xff}}}}
	values, err := structpb.NewStruct(items)
	if err != nil {
		t.Fatal(err)
	}
	upValues, err := upstruct.NewStruct(items)
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(-1, 999999999)
	upPacked, err := upany.New(uptime.New(stamp))
	if err != nil {
		t.Fatal(err)
	}
	packed, err := anypb.New(upPacked.GetTypeUrl(), timestamppb.New(stamp))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		static   staticproto.Message
		upstream proto.Message
	}{
		{packed, upPacked},
		{durationpb.New(-time.Second - 1), upduration.New(-time.Second - 1)},
		{new(emptypb.Empty), new(upempty.Empty)},
		{&fieldmaskpb.FieldMask{Paths: []string{"a.b", "c"}}, &upmask.FieldMask{Paths: []string{"a.b", "c"}}},
		{values, upValues},
		{timestamppb.New(stamp), uptime.New(stamp)},
		{wrapperspb.UInt64(math.MaxUint64), upwrappers.UInt64(math.MaxUint64)},
		{wrapperspb.Bytes([]byte{0, 0xff}), upwrappers.Bytes([]byte{0, 0xff})},
	} {
		t.Run(string(proto.MessageName(tc.upstream)), func(t *testing.T) {
			data, err := staticproto.Marshal(tc.static)
			if err != nil || len(data) != staticproto.Size(tc.static) {
				t.Fatalf("static marshal: %v, size = %d, encoded %d", err, staticproto.Size(tc.static), len(data))
			}
			dst := tc.upstream.ProtoReflect().New().Interface()
			if err := proto.Unmarshal(data, dst); err != nil || !proto.Equal(dst, tc.upstream) {
				t.Fatalf("static to upstream: %v, got %v, want %v", err, dst, tc.upstream)
			}
			data, err = proto.Marshal(tc.upstream)
			if err != nil {
				t.Fatal(err)
			}
			got := tc.static.ProtoNew()
			if err := staticproto.Unmarshal(data, got); err != nil || !staticproto.Equal(got, tc.static) {
				t.Fatalf("upstream to static: %v, got %v, want %v", err, got, tc.static)
			}
		})
	}
}

type namedValue struct {
	*wrapperspb.StringValue
	name string
}

func (v namedValue) StaticName() string { return v.name }

func TestCallerSuppliedNames(t *testing.T) {
	m := wrapperspb.String("hello")
	if got := staticproto.MessageName(m); got != "" {
		t.Fatalf("unexpected embedded name %q", got)
	}
	name := string(proto.MessageName(new(upwrappers.StringValue)))
	if got := staticproto.MessageName(namedValue{m, name}); got != name {
		t.Fatalf("caller name %q, want %q", got, name)
	}
	for _, url := range []string{"", name, "prefix/"} {
		if _, err := anypb.New(url, m); err == nil {
			t.Errorf("accepted invalid type URL %q", url)
		}
	}
}

func TestUnpack(t *testing.T) {
	ref, err := upany.New(upwrappers.String("hello"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := anypb.New(ref.TypeUrl, wrapperspb.String("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.UnmarshalTo(string(proto.MessageName(new(upwrappers.BytesValue))), new(wrapperspb.BytesValue)); err == nil {
		t.Fatal("accepted a mismatched destination with the same wire shape")
	}
	dst := new(wrapperspb.StringValue)
	a.TypeUrl = "prefixgoogle.protobuf.StringValue"
	if a.MessageIs(ref.TypeUrl) {
		t.Fatal("matched a partial type name")
	}
	a.TypeUrl = "custom.example/types/google.protobuf.StringValue"
	if err := a.UnmarshalTo(ref.TypeUrl, dst); err != nil || dst.Value != "hello" {
		t.Fatalf("unpack with custom prefix: %q, %v", dst.Value, err)
	}
}

func TestTimeConversions(t *testing.T) {
	for _, d := range []time.Duration{math.MinInt64, -1, 0, 1, math.MaxInt64} {
		x := durationpb.New(d)
		if !x.IsValid() || x.AsDuration() != d {
			t.Errorf("duration round trip: %d", d)
		}
	}
	if (&durationpb.Duration{Seconds: 1, Nanos: -1}).IsValid() {
		t.Error("accepted a duration with opposite signs")
	}
	if (&durationpb.Duration{Seconds: 315_576_000_000}).AsDuration() != math.MaxInt64 {
		t.Error("expected duration saturation")
	}
	ts := timestamppb.New(time.Unix(-1, 999999999))
	if !ts.IsValid() || ts.AsTime().UnixNano() != -1 || ts.AsTime().Location() != time.UTC {
		t.Error("timestamp round trip before Unix epoch failed")
	}
	ts.Nanos++
	if ts.IsValid() {
		t.Error("accepted a timestamp with 1e9 nanoseconds")
	}
}

func TestStructConversions(t *testing.T) {
	m, err := structpb.NewStruct(map[string]any{"data": []any{nil, math.Inf(-1), []byte{0xff}}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"data": []any{nil, "-Infinity", "/w=="}}
	if got := m.AsMap(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, invalid := range []any{"\xff", map[string]any{"\xff": true}, []any{make(chan int)}} {
		if _, err := structpb.NewValue(invalid); err == nil {
			t.Errorf("accepted invalid value %v", invalid)
		}
	}
}
