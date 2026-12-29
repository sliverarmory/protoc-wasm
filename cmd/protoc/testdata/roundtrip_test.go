package contact

import (
	"testing"

	"google.golang.org/protobuf/proto"
)

func TestRoundTrip(t *testing.T) {
	in := new(Book)
	in.SetEntries([]*Address{{Name: proto.String("Ada")}})
	data, err := proto.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	out := new(Book)
	if err := proto.Unmarshal(data, out); err != nil || !proto.Equal(in, out) {
		t.Fatalf("round trip: %v, %v", out, err)
	}
	if new(Legacy).GetLabel() != "anonymous" {
		t.Fatal("missing proto2 default")
	}
}
