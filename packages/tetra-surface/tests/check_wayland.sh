#!/usr/bin/env bash
set -euo pipefail

umask 077
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
package="$root/packages/tetra-surface"
mkdir -p "$root/.cache"
work="$(mktemp -d "$root/.cache/surface-wayland-XXXXXXXX")"
trap 'rm -rf -- "$work"' EXIT
mkdir -m 700 "$work/run"

compile_flags="$(pkg-config --cflags wayland-client vulkan)"
link_flags="$(pkg-config --libs wayland-client vulkan)"
read -r -a cflags <<<"$compile_flags"
read -r -a libs <<<"$link_flags"
"${CC:-cc}" -std=c11 -O2 -Wall -Wextra -Werror -DTETRA_SURFACE_MANAGED_WAYLAND \
    "${cflags[@]}" "$package/tests/present_wayland.c" "$package/native/canvas_present.c" \
    "$package/native/surface_wayland_transport.c" "$package/native/surface_host_v2_linux_x64.c" \
    "${libs[@]}" -o "$work/native"

cd "$root"
./tetra build -O2 --target linux-x64 --allocator=global -o "$work/tetra-app" \
    examples/cli/platforms/surface_wayland.t4

export XDG_RUNTIME_DIR="$work/run" XDG_SESSION_TYPE=x11 TMPDIR="$work"
export LIBGL_ALWAYS_SOFTWARE=1
env -u WAYLAND_DISPLAY -u WAYLAND_SOCKET -u NIRI_SOCKET \
    xvfb-run -a dbus-run-session -- python3 "$package/tests/run_nested_wayland.py" \
    "$work/native" "$work/tetra-app"

bash "$package/tests/check_hosted_wayland.sh"
