#!/usr/bin/env bash
set -euo pipefail

umask 077
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
tests="$root/packages/tetra-surface/tests"
base="${TMPDIR:-$root/.cache}"
mkdir -p "$base"
work="$(mktemp -d "$base/surface-hosted-wayland-XXXXXXXX")"
trap 'rm -rf -- "$work"' EXIT
mkdir -m 700 "$work/run"

# Compile a standalone source file against the compiler-owned Surface Host.
cp "$tests/present_wayland_hosted.tetra" "$work/present_wayland_hosted.tetra"
cd "$root"
./tetra build -O2 --target linux-x64 --allocator=global -o "$work/probe" \
    "$work/present_wayland_hosted.tetra"

export XDG_RUNTIME_DIR="$work/run" XDG_SESSION_TYPE=x11 TMPDIR="$work"
export LIBGL_ALWAYS_SOFTWARE=1
env -u WAYLAND_DISPLAY -u WAYLAND_SOCKET -u NIRI_SOCKET \
    xvfb-run -a dbus-run-session -- python3 "$tests/run_nested_wayland.py" \
    --rss-samples 10 "$work/probe"
