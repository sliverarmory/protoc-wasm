#!/usr/bin/env bash
# Rebuild the embedded compiler from pinned source, on Linux or macOS.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p .build

fetch() {
  local url=$1 digest=$2 file=$3
  if [[ ! -f "$file" ]]; then
    curl -fLsS --retry 3 "$url" -o "$file.tmp"
    mv "$file.tmp" "$file"
  fi
  printf '%s  %s\n' "$digest" "$file" | shasum -a 256 --check
}

if [[ -z ${WASI_SDK_PREFIX:-} ]]; then
  case "$(uname -s)-$(uname -m)" in
    Linux-x86_64) host=x86_64-linux; sha=87d1d1a2879d139cdc624b968efad3d4a97b8078cdff95e63ac88ecafd1a0171 ;;
    Linux-aarch64) host=arm64-linux; sha=052ad773397dc9e5aa99fb4cfef694175e6b1e81bb2ad1d3c8e7b3fc81441b7c ;;
    Darwin-arm64) host=arm64-macos; sha=e11552913e3f99e834d7fe7da1bd081abaf764759ed76b6097a34c63fc83665e ;;
    Darwin-x86_64) host=x86_64-macos; sha=d0de2fd3ea5c57060efa87e4356c164bec3689972f2386f0c9a89c58e10cec8d ;;
    *) echo 'Set WASI_SDK_PREFIX to a local WASI SDK 29 installation.' >&2; exit 1 ;;
  esac
  sdk=wasi-sdk-29.0-$host
  fetch "https://github.com/WebAssembly/wasi-sdk/releases/download/wasi-sdk-29/$sdk.tar.gz" \
    "$sha" ".build/$sdk.tar.gz"
  WASI_SDK_PREFIX="$PWD/.build/$sdk"
  if [[ ! -d "$WASI_SDK_PREFIX" ]]; then
    tar -xzf ".build/$sdk.tar.gz" -C .build
  fi
fi

fetch https://codeload.github.com/protocolbuffers/protobuf/tar.gz/refs/tags/v37.1 \
  8925a1372fbf57fdacf5968eb957f8f0812b25bbe4a683021cee06ce1073fad7 .build/protobuf.tar.gz
fetch https://codeload.github.com/abseil/abseil-cpp/tar.gz/refs/tags/20250814.1 \
  1692f77d1739bacf3f94337188b78583cf09bab7e420d2dc6c5605a4f86785a1 .build/abseil.tar.gz
for dep in protobuf abseil; do
  mkdir -p ".build/$dep"
  tar -xzf ".build/$dep.tar.gz" -C ".build/$dep" --strip-components=1
done
patch -d .build/protobuf -p1 < wasm/wasi.patch
cp wasm/subprocess.cc .build/protobuf/src/google/protobuf/compiler/
cmake -S wasm -B .build -G Ninja -DCMAKE_BUILD_TYPE=MinSizeRel \
  -DCMAKE_TOOLCHAIN_FILE="$WASI_SDK_PREFIX/share/cmake/wasi-sdk.cmake"
cmake --build .build --target protoc --parallel "${JOBS:-4}"
cp .build/protoc.wasm cmd/protoc/
chmod 0644 cmd/protoc/protoc.wasm
bash wasm/includes.sh
shasum -a 256 cmd/protoc/protoc.wasm
