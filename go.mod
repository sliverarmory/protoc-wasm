module github.com/sliverarmory/protoc-wasm

go 1.25.0

require (
	github.com/google/go-cmp v0.7.0
	github.com/tetratelabs/wazero v1.12.0
	google.golang.org/protobuf v1.36.12
	google.golang.org/protobuf/sliverarmory v0.0.0
)

require golang.org/x/sys v0.44.0 // indirect

replace google.golang.org/protobuf/sliverarmory => ./generator
