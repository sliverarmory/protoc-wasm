#!/usr/bin/env bash
# Mirror the list installed by protoc, including edition feature definitions.
set -euo pipefail
src=.build/protobuf
dst=cmd/protoc/include/google/protobuf
mkdir -p "$dst/compiler"
cp "$src"/src/google/protobuf/compiler/plugin.proto "$dst/compiler/"
cp "$src"/src/google/protobuf/{any,api,cpp_features,cpp_file_options,cpp_options,descriptor,duration,empty,field_mask,json_enumvalue_options,json_options,source_context,struct,timestamp,type,wrappers}.proto "$dst/"
cp "$src"/{csharp/google/protobuf/c_sharp_features,go/google/protobuf/go_features,java/core/src/main/resources/google/protobuf/java_features}.proto "$dst/"
