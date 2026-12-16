#!/usr/bin/env bash
set -euo pipefail
export CGO_ENABLED=1
case "${1:-}" in
 windows-amd64)
  export GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc
  lib=pigdesk.dll ;;
 android-arm64)
  export GOOS=android GOARCH=arm64
  export CC="${ANDROID_NDK_HOME:?}/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android24-clang"
  lib=libpigdesk.so ;;
 *) echo 'Expected windows-amd64 or android-arm64' >&2; exit 2 ;;
esac
mkdir -p out
go build -mod=mod -trimpath -buildmode=c-shared -o "out/$lib" ./native
file "out/$lib"
cp go.mod go.sum out/
sha256sum "out/$lib" >> "${GITHUB_STEP_SUMMARY:-/dev/stdout}"
