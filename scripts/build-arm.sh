#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
: "${TIZEN_GO:?Set TIZEN_GO to the patched Go1.25.7 bin/go}"
mkdir -p "$ROOT/dist"
export GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=1 GOTOOLCHAIN=local
export CC="$ROOT/scripts/zig-arm-cc.sh"
export ZIG_GLOBAL_CACHE_DIR="${ZIG_GLOBAL_CACHE_DIR:-$ROOT/.build/zig-global}"
export ZIG_LOCAL_CACHE_DIR="${ZIG_LOCAL_CACHE_DIR:-$ROOT/.build/zig-local}"
cd "$ROOT/.build/server"
"$TIZEN_GO" build -tags=nosqlite -buildmode=c-shared -trimpath \
  -ldflags='-s -w -checklinkname=0 -extldflags=-Wl,--hash-style=both -X server/version.Version=MatriX.147' \
  -o "$ROOT/dist/libtorrserver.so" ./tizenlibrary
python3 "$ROOT/scripts/check-elf.py" "$ROOT/dist/libtorrserver.so"
