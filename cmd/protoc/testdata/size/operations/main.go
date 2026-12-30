// Exercise the extended API with the same Batch as the wire-only consumer.
package main

import (
	"io"
	"os"

	"example.org/compat"
	proto "google.golang.org/protobuf/proto"
)

func main() {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		panic(err)
	}
	batch := new(compat.Batch)
	if err := (proto.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(data, batch); err != nil {
		panic(err)
	}
	copy := proto.CloneOf(batch)
	proto.Reset(batch)
	proto.Merge(batch, copy)
	if !proto.Equal(batch, copy) {
		panic("clone or merge mismatch")
	}
	batch.SetSequence(batch.GetSequence() + 1)
	if err := proto.CheckInitialized(batch); err != nil {
		panic(err)
	}
	enc := proto.MarshalOptions{Deterministic: true}
	out, err := enc.Marshal(batch)
	if err != nil {
		panic(err)
	}
	if len(out) != enc.Size(batch) {
		panic("size mismatch")
	}
	if _, err := os.Stdout.Write(out); err != nil {
		panic(err)
	}
}
