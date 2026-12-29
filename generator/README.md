# Go generator fork

The six files in `internal_gengo/` were copied unchanged from
[protobuf-go v1.36.12](https://github.com/protocolbuffers/protobuf-go/tree/cdd4c5f7406e82462949c7a65defa9f3029c162d/cmd/protoc-gen-go/internal_gengo).
They control the generated Go source. The generator and its upstream dependencies
are covered by the [Go Authors' license](LICENSE).

`generator.go` adapts the same release's `cmd/protoc-gen-go/main.go`. The
standalone command uses `protogen.Options.Run`. The embedded compiler calls
`Generate` directly with a serialized plugin request. Both entry points use the
same flags and callback.

The local module path under `google.golang.org/protobuf` lets the fork import
the original generator's internal Go packages. The repository root resolves
this module with a local `replace` directive. Keep the runtime version in both
modules aligned when rebasing the generator.

Run `go test ./...` from this directory to test the nested module.
