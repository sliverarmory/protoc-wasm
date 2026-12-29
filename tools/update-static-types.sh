#!/usr/bin/env bash
# Regenerate static well-known types and the compatibility examples.
set -euo pipefail
cd "$(dirname "$0")/.."
go run ./cmd/protoc -I cmd/protoc/include --go_out=. \
  --go_opt=mode=static --go_opt=module=github.com/sliverarmory/protoc-wasm \
  google/protobuf/{any,duration,empty,field_mask,struct,timestamp,wrappers}.proto

cd cmd/protoc/testdata/compat
go run ../.. --go_out=../static --go_opt=mode=static --go_opt=paths=source_relative *.proto
