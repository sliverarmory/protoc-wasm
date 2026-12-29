#!/usr/bin/env bash
# Refresh the upstream Go fixtures and provide the same tools to CI's parity test.
set -euo pipefail
cd "$(dirname "$0")/.."

protoc_version=37.1
protoc_linux_x86_64_sha256=46f17ec11a31c78aee697c1e588924b8a3c85d72ffbd10690f6b617a331e4bd8
gen_go_version=v1.36.12

tools="$PWD/.build/upstream"
mkdir -p "$tools"
if [[ -z ${NATIVE_PROTOC:-} && $(uname -s)-$(uname -m) == Linux-x86_64 ]]; then
  archive="protoc-$protoc_version-linux-x86_64.zip"
  curl -fsSL --retry 3 "https://github.com/protocolbuffers/protobuf/releases/download/v$protoc_version/$archive" -o "$tools/$archive"
  printf '%s  %s\n' "$protoc_linux_x86_64_sha256" "$tools/$archive" | sha256sum -c -
  unzip -qo "$tools/$archive" -d "$tools/protoc-$protoc_version"
  NATIVE_PROTOC="$tools/protoc-$protoc_version/bin/protoc"
fi
native=${NATIVE_PROTOC:-$(command -v protoc || true)}
if [[ -z "$native" || $("$native" --version) != "libprotoc $protoc_version" ]]; then
  echo "Set NATIVE_PROTOC to the absolute path of upstream protoc $protoc_version." >&2
  exit 1
fi

GOBIN="$tools" go install "google.golang.org/protobuf/cmd/protoc-gen-go@$gen_go_version"
plugin="$tools/protoc-gen-go"
if [[ $("$plugin" --version) != "protoc-gen-go $gen_go_version" ]]; then
  echo "Expected upstream protoc-gen-go $gen_go_version." >&2
  exit 1
fi

cd cmd/protoc/testdata/compat
"$native" --plugin=protoc-gen-go="$plugin" --go_out=. --go_opt=paths=source_relative *.proto
if [[ -n ${GITHUB_ENV:-} ]]; then
  printf 'NATIVE_PROTOC=%s\nUPSTREAM_GEN_GO=%s\n' "$native" "$plugin" >> "$GITHUB_ENV"
fi
