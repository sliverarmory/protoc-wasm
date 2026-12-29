package compat

import (
	"reflect"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	proto "github.com/sliverarmory/protoc-wasm/staticproto"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/anypb"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/durationpb"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/structpb"
	"github.com/sliverarmory/protoc-wasm/staticproto/types/known/timestamppb"
)

const backend = "static"

type message = proto.Message
type timestamp = timestamppb.Timestamp

var (
	newStruct   = structpb.NewStruct
	newDuration = durationpb.New
	pack        = anypb.New
	writeFrame  = proto.MarshalTo
	readFrame   = proto.UnmarshalFrom
)

func setTrace(t *testing.T, m *Legacy, data []byte) {
	t.Helper()
	if err := proto.SetExtension(m, E_Trace, data); err != nil {
		t.Fatal(err)
	}
}

func getTrace(m *Legacy) []byte { return proto.GetExtension(m, E_Trace) }
func unknown(m *BatchV1) []byte { return m.GetUnknown() }

func unpackStop(a *anypb.Any) (message, error) {
	stop := new(Route_Segment_Stop)
	return stop, a.UnmarshalTo(stop)
}

func check(t *testing.T, got, want message) {
	t.Helper()
	// Compare actual fields, including private presence and unknown bytes.
	// An encoded byte comparison would depend on map iteration order.
	if diff := cmp.Diff(want, got, cmpopts.EquateNaNs(), cmpopts.EquateEmpty(), cmp.Exporter(func(reflect.Type) bool { return true })); diff != "" {
		t.Fatalf("%T fields differ (-want +got):\n%s", got, diff)
	}
}

func checkRelay(t *testing.T, got, want *BatchV1) {
	t.Helper()
	defer got.SetUnknown(got.GetUnknown())
	got.SetUnknown(nil)
	check(t, got, want)
}
