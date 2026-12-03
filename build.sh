#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DIST_DIR="$SCRIPT_DIR/dist"
mkdir -p "$DIST_DIR"

echo "Building Go WebAssembly binary..."
GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o "$DIST_DIR/app.wasm" ./cmd/gitscrub

GOROOT="$(go env GOROOT)"
if [ -f "$GOROOT/lib/wasm/wasm_exec.js" ]; then
  cp "$GOROOT/lib/wasm/wasm_exec.js" "$DIST_DIR/wasm_exec.js"
elif [ -f "$GOROOT/misc/wasm/wasm_exec.js" ]; then
  cp "$GOROOT/misc/wasm/wasm_exec.js" "$DIST_DIR/wasm_exec.js"
else
  echo "Error: wasm_exec.js not found in GOROOT ($GOROOT)" >&2
  exit 1
fi

cp "$SCRIPT_DIR/web/index.html" "$DIST_DIR/index.html"
cp "$SCRIPT_DIR/web/favicon.svg" "$DIST_DIR/favicon.svg"
cp "$SCRIPT_DIR/web/styles.css" "$DIST_DIR/styles.css"
cp "$SCRIPT_DIR/web/_headers" "$DIST_DIR/_headers"

echo "Build complete in $DIST_DIR"
