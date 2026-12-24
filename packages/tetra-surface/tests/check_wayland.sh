#!/usr/bin/env bash
set -euo pipefail

umask 077
ulimit -c 0
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
package="$root/packages/tetra-surface"
base="${TMPDIR:-$root/.cache}"
mkdir -p "$base"
# Niri's IPC socket must fit in a Unix socket address.
work="$(mktemp -d "$base/sl-XXXXXXXX")"
trap 'cd "$root"; rm -rf -- "$work"' EXIT
mkdir -m 700 "$work/run" "$work/tmp"

mode="${1:-all}"
case "$mode" in all|quick|headless|x11|wayland|stress) ;; *) exit 2 ;; esac
export XDG_RUNTIME_DIR="$work/run" XDG_SESSION_TYPE=x11 TMPDIR="$work/tmp"
export XDG_CACHE_HOME="$work/cache"
export MESA_SHADER_CACHE_DISABLE=true __GL_SHADER_DISK_CACHE=0
unset WAYLAND_DISPLAY WAYLAND_SOCKET NIRI_SOCKET

for shader in screen.vert scene.frag blur.comp composite.frag; do
    glslangValidator --target-env vulkan1.2 -V -Os \
        -o "$work/$shader.spv" "$package/tests/graph_shaders/$shader"
done
ln -s "$(fc-match -f '%{file}' 'sans:lang=uk')" "$work/regular.ttf"
ln -s "$(fc-match -f '%{file}' 'emoji:color=true')" "$work/emoji.ttf"

cd "$root"
./tetra build -O2 --target linux-x64 --allocator=global -o "$work/graph-probe" \
    "$package/tests/linux_render_graph.t4"
cd "$work"
if [[ "$mode" == all || "$mode" == quick || "$mode" == headless ]]; then
    printf H >test-mode
    env -u DISPLAY ./graph-probe
fi
if [[ "$mode" == all || "$mode" == quick || "$mode" == x11 ]]; then
    printf X >test-mode
    timeout 30 xvfb-run -a ./graph-probe
    xpackages=(x11 x11-xcb xcb xi xrandr xcursor xkbcommon xkbcommon-x11 xtst)
    xcompile="$(pkg-config --cflags "${xpackages[@]}")"
    xlink="$(pkg-config --libs "${xpackages[@]}")"
    read -r -a xflags <<<"$xcompile"
    read -r -a xlibs <<<"$xlink"
    "${CC:-cc}" -std=c11 -O2 -Wall -Wextra -Werror "${xflags[@]}" -I"$package/native" \
        "$package/tests/linux_x11_io.c" "$package/native/surface_linux_x11.c" \
        "$package/native/surface_linux_window.c" "${xlibs[@]}" -o "$work/x11-input"
    timeout 30 xvfb-run -a -s '-screen 0 1024x768x24 -noreset' \
        bash "$package/tests/run_x11_input.sh" "$work/x11-input"
fi
if [[ "$mode" == all || "$mode" == quick || "$mode" == wayland ]]; then
    wpackages=(wayland-client wayland-server wayland-cursor xkbcommon)
    wcompile="$(pkg-config --cflags "${wpackages[@]}")"
    wlink="$(pkg-config --libs "${wpackages[@]}")"
    read -r -a wflags <<<"$wcompile"
    read -r -a wlibs <<<"$wlink"
    "${CC:-cc}" -std=c11 -O2 -Wall -Wextra -Werror -pthread "${wflags[@]}" -I"$package/native" \
        "$package/tests/linux_wayland_io.c" "$package/native/surface_linux_wayland.c" \
        "$package/native/surface_linux_window.c" "${wlibs[@]}" -o "$work/wayland-input"
    timeout 30 "$work/wayland-input"
fi
if [[ "$mode" == quick || "$mode" == wayland ]]; then
    printf W >test-mode
    xvfb-run -a dbus-run-session -- python3 "$package/tests/run_nested_wayland.py" \
        --fractional "$work/graph-probe"
fi
if [[ "$mode" == all || "$mode" == stress ]]; then
    printf S >test-mode
    xvfb-run -a dbus-run-session -- python3 "$package/tests/run_nested_wayland.py" \
        --fractional --rss-samples 10 "$work/graph-probe"
fi
