package compat

import (
	"os"
	"testing"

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
	stopURL     = os.Getenv("COMPAT_STOP_URL")
	writeFrame  = proto.MarshalTo
	readFrame   = proto.UnmarshalFrom
)

func init()                              { Default_Legacy_Label = os.Getenv("COMPAT_DEFAULT_LABEL") }
func pack(m message) (*anypb.Any, error) { return anypb.New(stopURL, m) }
func setTrace(t *testing.T, m *Legacy, data []byte) {
	t.Helper()
	if err := proto.SetExtension(m, E_Trace, data); err != nil {
		t.Fatal(err)
	}
}

func getTrace(m *Legacy) []byte { return proto.GetExtension(m, E_Trace) }
func unknown(m *BatchV1) []byte { return m.ProtoUnknown() }

func unpackStop(a *anypb.Any) (message, error) {
	stop := new(Route_Segment_Stop)
	return stop, a.UnmarshalTo(stopURL, stop)
}

func check(t *testing.T, got, want message) {
	t.Helper()
	if !proto.Equal(got, want) {
		t.Fatalf("%T fields differ", got)
	}
}

func checkRelay(t *testing.T, got, want *BatchV1) {
	t.Helper()
	defer got.ProtoSetUnknown(got.ProtoUnknown())
	got.ProtoSetUnknown(nil)
	check(t, got, want)
}
