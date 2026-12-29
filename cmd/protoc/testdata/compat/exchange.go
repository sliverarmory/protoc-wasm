// Package compat runs the same wire checks with either set of generated types.
package compat

import (
	"bufio"
	"bytes"
	"math"
	"net"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/encoding/protodelim"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func batch(sender string) *Batch {
	source := &Legacy{
		Id:      proto.Int64(math.MinInt64),
		Offsets: []int32{math.MinInt32, -1, 0, 1, math.MaxInt32},
	}
	proto.SetExtension(source, E_Trace, []byte{0, 0xff, 1})

	b := new(Batch)
	b.SetSequence(0) // Explicit presence, even at the default value.
	b.SetSamples([]uint64{0, 127, 128, 16384, math.MaxUint64})
	b.SetSource(source)
	b.SetCreated(&timestamppb.Timestamp{Seconds: -1, Nanos: 999999999})
	b.SetMetadata([]byte(sender))
	b.SetRecords([]*Record{
		{
			Count: math.MinInt32, Limit: math.MaxUint32, Delta: math.MinInt64,
			Checksum: 0x89abcdef, Token: 0xfedcba9876543210,
			Ratio: -1.25, Distance: math.Pi, Active: true,
			Name: sender + " → 東京", Payload: []byte{0, 1, 0xff, 0x80},
			State: Record_READY, Priority: proto.Uint32(0),
			Points: map[string]*Record_Point{
				"origin": {},
				"edge":   {X: math.MinInt32, Y: math.MaxInt64},
			},
			Destination: &Record_Address{Address: ""},
		},
		{
			State:       Record_State(999), // Unknown open enum value.
			Destination: &Record_Location{Location: &Record_Point{X: 17, Y: -42}},
		},
		{}, // Absent priority and oneof.
	})
	return b
}

// Exchange writes several length-delimited frames and reads back a message
// relayed through an older schema. The receiver builds its own expectations.
func Exchange(t *testing.T, conn net.Conn, local, sender string) {
	reader := bufio.NewReader(conn)
	send := func(m proto.Message) {
		t.Helper()
		if _, err := protodelim.MarshalTo(conn, m); err != nil {
			t.Fatalf("send %T: %v", m, err)
		}
	}
	receive := func(m proto.Message) {
		t.Helper()
		if err := protodelim.UnmarshalFrom(reader, m); err != nil {
			t.Fatalf("receive %T: %v", m, err)
		}
	}
	expect := func(got, want proto.Message, opts ...cmp.Option) {
		t.Helper()
		receive(got)
		if diff := cmp.Diff(want, got, protocmp.Transform(), cmp.Options(opts)); diff != "" {
			t.Fatalf("%T fields differ (-want +got):\n%s", got, diff)
		}
	}

	large := &Record{Payload: bytes.Repeat([]byte(sender), 4096)}
	legacy := &Legacy{Id: proto.Int64(0), Label: proto.String("anonymous")}
	full := batch(sender)
	old := new(BatchV1)
	old.SetSequence(math.MaxUint64)
	old.SetRecords(full.GetRecords())
	old.SetSamples(full.GetSamples())

	if local == sender {
		send(new(Record))
		send(large)
		send(legacy)
		send(full)
		send(old)
		send(full)

		// Only the sequence should change on the way through the old reader.
		full.SetSequence(1)
		expect(new(Batch), full)
		return
	}

	// Consecutive frames include an empty message and one larger than the reader buffer.
	expect(new(Record), new(Record))
	payload := new(Record)
	receive(payload)
	if !proto.Equal(payload, large) {
		t.Fatalf("large record differs (got %d bytes, want %d)", len(payload.GetPayload()), len(large.GetPayload()))
	}
	expect(new(Legacy), legacy)
	got := new(Batch)
	expect(got, full)
	source := got.GetSource()
	if !got.HasSequence() || source == nil || source.Label != nil || source.GetLabel() != "anonymous" {
		t.Fatalf("lost edition presence or proto2 default: %v", got)
	}

	// A new reader must accept unpacked samples and leave added fields unset.
	want := new(Batch)
	want.SetSequence(old.GetSequence())
	want.SetRecords(old.GetRecords())
	want.SetSamples(old.GetSamples())
	expect(new(Batch), want)

	// Read packed samples as BatchV1. Modify and reserialize the parsed message
	// so the sender can verify the unknown source, timestamp and metadata.
	old.SetSequence(0)
	relay := new(BatchV1)
	expect(relay, old, protocmp.IgnoreUnknown())
	if len(relay.ProtoReflect().GetUnknown()) == 0 {
		t.Fatal("old reader lost unknown fields")
	}
	relay.SetSequence(1)
	send(relay)
}
