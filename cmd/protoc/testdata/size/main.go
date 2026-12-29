// This is the whole executable being measured. Its only input is a Batch
// encoded by the independent upstream peer in TestStaticBinarySize.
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
	old := new(compat.BatchV1)
	if err := proto.Unmarshal(data, old); err != nil {
		panic(err)
	}
	old.SetSequence(old.GetSequence() + 1)
	batch := new(compat.Batch)
	if err := proto.Unmarshal(encode(old), batch); err != nil {
		panic(err)
	}
	if _, err := os.Stdout.Write(encode(batch)); err != nil {
		panic(err)
	}
}

func encode(m proto.Message) []byte {
	b, err := proto.Marshal(m)
	if err != nil {
		panic(err)
	}
	if len(b) != proto.Size(m) {
		panic("Size disagrees with Marshal")
	}
	return b
}
