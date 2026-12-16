#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "${BASH_SOURCE[0]}")/../../.."
app=examples/apps/ai_control
out=.cache/ai-control

case "${1:-linux}" in
    linux)
        mkdir -p "$out"
        ./tetra build -O2 --target linux-x64 --allocator=global -o "$out/control" "$app/main.t4"
        if [[ "${2:-}" != --build-only ]]; then
            exec "$out/control"
        fi
        ;;
    web)
        mkdir -p "$out/web"
        ./tetra build -O2 --target wasm32-web -o "$out/web/control.wasm" "$app/main.t4"
        if [[ "${2:-}" != --build-only ]]; then
            exec python3 -m http.server "${PORT:-8080}" --bind 127.0.0.1 --directory "$out/web"
        fi
        ;;
    *)
        echo "Usage: bash $app/run.sh linux|web [--build-only]" >&2
        exit 2
        ;;
esac
