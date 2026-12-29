# protoc-wasm

Generate Go code with one executable. The `protoc` command embeds the C++ Protocol Buffers
compiler built for WASI, its standard import files, and a local fork of `protoc-gen-go`.
It runs the compiler with [wazero](https://github.com/tetratelabs/wazero) and calls
the Go generator in process. No C++ runtime, separate WebAssembly runtime, or plugin
installation is required for Go generation.

## Use

Download the archive for your OS and architecture and `SHA256SUMS` from
[GitHub Releases](https://github.com/sliverarmory/protoc-wasm/releases).
After verifying the checksum, extract the archive. Run the included command by
path to keep it separate from an existing installation.

```sh
mkdir -p generated
./protoc -I cmd/protoc/testdata --go_out=generated \
  --go_opt=paths=source_relative address.proto book.proto
```

The example uses the schemas in this checkout. For your own schemas, use their
import directory after `-I`. Set `option go_package` in the schema or supply
the usual `--go_opt=Mfile.proto=example.org/project/pkg` mapping. Generated
code uses the standard `google.golang.org/protobuf` runtime.

The archive also includes a standalone `protoc-gen-go` executable. You can use
it with a native compiler or override the built-in generator explicitly.

```sh
./protoc --plugin=protoc-gen-go=/path/to/protoc-gen-go \
  --go_out=. --go_opt=paths=source_relative example.proto
```

Other plugins, including `protoc-gen-go-grpc`, run as native processes from
`PATH` or a supplied `--plugin` path. Use trusted plugins and command lines.
The compiler has the caller's normal filesystem access. This CLI uses WASI for
portability and does not isolate untrusted workloads. Wazero caches compiled
code in the user's cache directory under `protoc-wasm` when writable.

On Windows, use `protoc.exe`. Use forward slashes in response files. Normal
command-line drive paths are translated to WASI paths. UNC paths are unsupported.

## Develop

Use Go 1.25 or newer. The checked-in WebAssembly module and imports allow a
normal Go build from a clean checkout. Both commands support `CGO_ENABLED=0`.

```sh
mkdir -p bin
go build -o bin/ ./cmd/...
go test ./...
(cd generator && go test ./...)
```

To change Go output, start in [generator/internal_gengo](generator/internal_gengo).
The [generator module](generator/README.md) shares its implementation between
the built-in generator and the executable. Keep the root and nested modules
together when building. The root module resolves the local fork with `replace`.

For byte comparisons against upstream, set `NATIVE_PROTOC` and `UPSTREAM_GEN_GO`
to absolute paths to the reference compiler and plugin and run
`go test -count=1 -v ./cmd/protoc`. CI also compiles and round-trips messages
from the generated Go package and checks diagnostics and plugin selection.

### Rebuild WebAssembly

Run `./wasm/build.sh` on Linux or macOS with Bash, curl, tar, patch, shasum,
CMake 3.20+ and Ninja. Set `JOBS` to control parallelism (default 4). The
script verifies the archives before unpacking them in `.build/`. It downloads
WASI SDK 29.0 unless you provide `WASI_SDK_PREFIX` pointing to that SDK.
Commit the regenerated `cmd/protoc/protoc.wasm` and `cmd/protoc/include/` with
source changes. The Rebuild WebAssembly workflow builds from source on demand
and on PRs that change these inputs, tests the result and uploads the module.

The compiler fork is maintained as [a small patch](wasm/wasi.patch) and a
[replacement for POSIX subprocess handling](wasm/subprocess.cc). The upstream
compiler still owns parsing, descriptor handling and writing output. The host
handles plugin calls using serialized `CodeGeneratorRequest` and
`CodeGeneratorResponse` messages. The single-threaded WASI build uses upb's
non-exception WebAssembly mode and disables zlib.

## Releases

CI runs on Linux, macOS and Windows for pushes to main and pull requests.
Pushing a version tag such as `v0.1.0` reruns the tests, cross-compiles the
commands and publishes a GitHub Release only after all jobs and checksums pass.
Pre-release tags produce GitHub prereleases. The build covers macOS, Windows,
Linux, DragonFly BSD, FreeBSD, NetBSD, OpenBSD, illumos and Solaris.
32-bit ARM builds require ARMv7. Run these commands from the repository root
to inspect the complete target list or build a subset into an empty directory.

```sh
go run ./tools/release -list
go run ./tools/release -version v0.1.0 -targets linux/amd64,windows/arm64 -out dist
```

## Sources and notices

- [protobuf v37.1](https://github.com/protocolbuffers/protobuf/tree/cd9ea386b0feb3983d4e9ea59bd5c07bd36f8183), including standard imports, upb and utf8_range
- [protobuf-go v1.36.12](https://github.com/protocolbuffers/protobuf-go/tree/cdd4c5f7406e82462949c7a65defa9f3029c162d/cmd/protoc-gen-go)
- [Abseil 20250814.1](https://github.com/abseil/abseil-cpp/tree/d38452e1ee03523a208362186fd42248ff2609f6) and [WASI SDK 29.0](https://github.com/WebAssembly/wasi-sdk/releases/tag/wasi-sdk-29)
- [Aperture Robotics' single-threaded WASI stubs](https://github.com/aperturerobotics/protobuf/blob/47cced4c3e9a13f1f73c7ab5d8319c109b0d279d/src/google/protobuf/compiler/wasi_stubs.cc), adapted in `wasm/wasi_stubs.cc`
- [wazero v1.12.0](https://github.com/tetratelabs/wazero/tree/v1.12.0)

See [LICENSE](LICENSE), [generator/LICENSE](generator/LICENSE) and [licenses](licenses).
