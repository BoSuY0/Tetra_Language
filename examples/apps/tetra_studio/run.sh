#!/usr/bin/env bash
set -euo pipefail
umask 077

cd "$(dirname "${BASH_SOURCE[0]}")/../../.."
app=examples/apps/tetra_studio/main.t4
out=.cache/tetra-studio

case "${1:-}" in
    linux)
        mkdir -p "$out"
        ./tetra build -O2 --target linux-x64 --allocator=global -o "$out/tetra-studio" "$app"
        exec "$out/tetra-studio"
        ;;
    web)
        mkdir -p "$out/web"
        ./tetra build -O2 --target wasm32-web -o "$out/web/tetra-studio.wasm" "$app"
        port="${TETRA_STUDIO_PORT:-8080}"
        manifest="$out/web/tetra-studio.wasm-web-generation.json"
        page="$(python3 -c 'import json, sys; print(json.load(sys.stdin)["surface_page"]["file"])' \
            <"$manifest")"
        printf 'Open http://127.0.0.1:%s/%s in a browser with WebGPU.\n' "$port" "$page"
        exec python3 -m http.server "$port" --bind 127.0.0.1 --directory "$out/web"
        ;;
    *)
        printf 'Usage: bash examples/apps/tetra_studio/run.sh linux|web\n' >&2
        exit 2
        ;;
esac
