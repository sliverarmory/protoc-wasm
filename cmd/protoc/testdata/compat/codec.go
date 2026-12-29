package compat

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"google.golang.org/protobuf/encoding/protodelim"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Only this adapter changes between the standard and static TCP peers.
const backend = "embedded"

type message = proto.Message
type timestamp = timestamppb.Timestamp

var (
	newStruct   = structpb.NewStruct
	newDuration = durationpb.New
	pack        = anypb.New
	writeFrame  = protodelim.MarshalTo
	readFrame   = protodelim.UnmarshalFrom
)

func setTrace(_ *testing.T, m *Legacy, data []byte) { proto.SetExtension(m, E_Trace, data) }
func getTrace(m *Legacy) []byte                     { return proto.GetExtension(m, E_Trace).([]byte) }
func unpackStop(a *anypb.Any) (message, error)      { return a.UnmarshalNew() }
func unknown(m *BatchV1) []byte                     { return m.ProtoReflect().GetUnknown() }

func check(t *testing.T, got, want message, opts ...cmp.Option) {
	t.Helper()
	if diff := cmp.Diff(want, got, protocmp.Transform(), cmpopts.EquateNaNs(), cmp.Options(opts)); diff != "" {
		t.Fatalf("%T fields differ (-want +got):\n%s", got, diff)
	}
}

func checkRelay(t *testing.T, got, want *BatchV1) {
	t.Helper()
	check(t, got, want, protocmp.IgnoreUnknown())
}
