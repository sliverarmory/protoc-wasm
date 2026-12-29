// Package compat runs the same wire checks with either set of generated types.
package compat

import (
	"bufio"
	"bytes"
	"math"
	"net"
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }

func route(t *testing.T, sender string) *Route {
	t.Helper()
	attributes, err := newStruct(map[string]any{
		"sender":     sender,
		"conditions": []any{true, nil, -3.5, map[string]any{"surface": "雪"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	leaf := &Route_Segment{
		Stops: []*Route_Segment_Stop{{
			Position: &Record_Point{X: 7, Y: -11},
			Event:    &Route_Segment_Stop_Marker{Marker: []byte{0, 0xff, 0}},
		}},
	}
	return &Route{
		Attributes: attributes,
		Root: &Route_Segment{
			Stops: []*Route_Segment_Stop{
				{
					Position: &Record_Point{},
					Elapsed:  newDuration(0),
					Event:    &Route_Segment_Stop_State{State: Record_STATE_UNSPECIFIED},
				},
				{
					Position: &Record_Point{X: -23, Y: math.MinInt64},
					Elapsed:  newDuration(2*time.Hour + time.Nanosecond),
					Event:    &Route_Segment_Stop_Correction{Correction: math.MinInt64},
				},
			},
			Branches: map[int64]*Route_Segment{
				0:             {},
				math.MinInt64: {Branches: map[int64]*Route_Segment{math.MaxInt64: leaf}},
			},
		},
	}
}

// Fixture builds the message used by both the network tests and the size comparison.
func Fixture(t *testing.T, sender string) *Batch {
	t.Helper()
	source := &Legacy{
		Id:      ptr(int64(math.MinInt64)),
		Offsets: []int32{math.MinInt32, -1, 0, 1, math.MaxInt32},
		Calibration: &Legacy_Calibration{
			Coefficients: []float64{math.Inf(-1), math.SmallestNonzeroFloat64, math.NaN(), math.Inf(1)},
		},
	}
	setTrace(t, source, []byte{0, 0xff, 1})

	b := new(Batch)
	b.SetSequence(0) // Explicit presence, even at the default value.
	b.SetSamples([]uint64{0, 127, 128, 16384, math.MaxUint64})
	b.SetSource(source)
	b.SetCreated(&timestamp{Seconds: -1, Nanos: 999999999})
	b.SetMetadata([]byte(sender))
	b.SetRoute(route(t, sender))
	// Send the first stop both directly and in Any to exercise type resolution.
	attachment, err := pack(b.GetRoute().Root.Stops[0])
	if err != nil {
		t.Fatal(err)
	}
	b.SetAttachment(attachment)
	b.SetRecords([]*Record{
		{
			Count: math.MinInt32, Limit: math.MaxUint32, Delta: math.MinInt64,
			Checksum: 0x89abcdef, Token: 0xfedcba9876543210,
			Ratio: -1.25, Distance: math.Pi, Active: true,
			Name: sender + " → 東京", Payload: []byte{0, 1, 0xff, 0x80},
			State: Record_READY, Priority: ptr(uint32(0)),
			Points: map[string]*Record_Point{
				"origin": {},
				"edge":   {X: math.MinInt32, Y: math.MaxInt64},
			},
			Calibrations: map[int32]*Legacy_Calibration{
				-1: {Unit: Legacy_Calibration_METERS.Enum(), Scale: ptr(1.0)},
				0:  {Unit: Legacy_Calibration_RAW.Enum(), Scale: ptr(0.0)},
				17: {Unit: Legacy_Calibration_FEET.Enum(), Scale: ptr(0.3048)},
			},
			Chunks:      [][]byte{{}, {0, 0x80, 0xff}, []byte(sender)},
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
	send := func(m message) {
		t.Helper()
		if _, err := writeFrame(conn, m); err != nil {
			t.Fatalf("send %T: %v", m, err)
		}
	}
	receive := func(m message) {
		t.Helper()
		if err := readFrame(reader, m); err != nil {
			t.Fatalf("receive %T: %v", m, err)
		}
	}
	expect := func(got, want message) {
		t.Helper()
		receive(got)
		check(t, got, want)
	}

	large := &Record{Payload: bytes.Repeat([]byte(sender), 4096)}
	legacy := &Legacy{Id: ptr(int64(0)), Label: ptr("anonymous")}
	full := Fixture(t, sender)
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
	if !bytes.Equal(payload.GetPayload(), large.GetPayload()) {
		t.Fatalf("large record differs (got %d bytes, want %d)", len(payload.GetPayload()), len(large.GetPayload()))
	}
	check(t, payload, large)
	expect(new(Legacy), legacy)
	got := new(Batch)
	expect(got, full)
	source := got.GetSource()
	if !got.HasSequence() || source == nil || source.Label != nil || source.GetLabel() != "anonymous" {
		t.Fatalf("lost edition presence or proto2 default: %v", got)
	}
	if trace := getTrace(source); !bytes.Equal(trace, []byte{0, 0xff, 1}) {
		t.Fatalf("incorrect proto2 trace extension: %x", trace)
	}
	c := source.GetCalibration()
	if c == nil || c.Unit != nil || c.GetUnit() != Legacy_Calibration_METERS || c.Scale != nil || c.GetScale() != 1 {
		t.Fatalf("lost nested proto2 defaults or presence: %v", c)
	}
	stop, err := unpackStop(got.GetAttachment())
	if err != nil {
		t.Fatalf("resolve nested stop in Any: %v", err)
	}
	check(t, stop, got.GetRoute().Root.Stops[0])

	// A new reader must accept unpacked samples and leave added fields unset.
	want := new(Batch)
	want.SetSequence(old.GetSequence())
	want.SetRecords(old.GetRecords())
	want.SetSamples(old.GetSamples())
	expect(new(Batch), want)

	// Read packed samples as BatchV1. Modify and reserialize the parsed message
	// so the sender can verify all fields unknown to the old reader.
	old.SetSequence(0)
	relay := new(BatchV1)
	receive(relay)
	if len(unknown(relay)) == 0 {
		t.Fatal("old reader lost unknown fields")
	}
	checkRelay(t, relay, old)
	relay.SetSequence(1)
	send(relay)
}
