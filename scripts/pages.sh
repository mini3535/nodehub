#!/bin/sh
# Build an independent static site. No server files, user data, or credentials
# are copied into the published directory.
set -eu
cd "$(dirname "$0")/.."
runtime=web/site/runtime
mkdir -p "$runtime"
trap 'rm -f "$runtime/nodehub.wasm" "$runtime/nodehub.wasm.gz" "$runtime/wasm_exec.js"' EXIT
GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$runtime/nodehub.wasm" ./cmd/browser
gzip -n -9 -c "$runtime/nodehub.wasm" > "$runtime/nodehub.wasm.gz"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$runtime/wasm_exec.js"
(cd web && ./node_modules/.bin/vue-tsc --noEmit && ./node_modules/.bin/vite build --config pages.config.ts)
cp LICENSE THIRD_PARTY_NOTICES.txt web/dist-pages/
