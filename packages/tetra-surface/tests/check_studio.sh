#!/usr/bin/env bash
set -euo pipefail
umask 077
ulimit -c 0

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
check="$root/packages/tetra-surface/tests/check_studio.sh"

drive() {
    local work="$1" binary="$2" app stream event ready=0
    check_work="$work"
    exec >"$work/drive.log" 2>&1
    trap 'finish "$?"' EXIT
    trap 'printf "Studio check at line %s: %s\n" "$LINENO" "$BASH_COMMAND" >&2' ERR
    export DISPLAY="$STUDIO_TEST_DISPLAY"
    local -a app_env=(env -u DISPLAY)
    if [[ "$window_title" == Glyphs ]]; then
        cd "$work"
        ln -s "$(fc-match -f '%{file}' 'emoji:color=true')" emoji.ttf
        # An eager Vulkan dependency would fail before main. Confine this to the test app.
        mkdir no-vulkan
        : >no-vulkan/libvulkan.so.1
        app_env+=("LD_LIBRARY_PATH=$work/no-vulkan${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}")
    fi
    if [[ "$window_title" == Levels || "$window_title" == Glyphs ]]; then
        "$work/probe" resize 640 420
    else
        "$work/probe" resize 920 584
    fi
    exec {stream}< <(niri msg --json event-stream 2>"$work/events.log")
    # Wait for the initial event so the client cannot open before we subscribe.
    IFS= read -r -t 5 -u "$stream" event
    local timeout=8
    if [[ "$binary" == *.tdx ]]; then
        # Measure the application separately from the compiler and CLI.
        timeout=40
        env -u DISPLAY XDG_CACHE_HOME="$STUDIO_TODEX_CACHE" \
            "${STUDIO_TETRA_BIN:-$root/tetra}" run "$binary" >"$work/app.log" 2>&1 &
    else
        "${app_env[@]}" "$work/probe" run 40960 "$binary" >"$work/app.log" 2>&1 &
    fi
    app=$!
    check_app="$app"
    while IFS= read -r -t "$timeout" -u "$stream" event; do
        if [[ "$event" == *"\"$window_title\""* ]]; then ready=1; break; fi
    done
    exec {stream}<&-
    if (( ! ready )); then
        printf '%s did not open a window.\n' "$window_title" >&2
        niri msg --json windows >&2 || true
        cat "$work/app.log" >&2
        return 1
    fi

    snapshot() {
        timeout 5 grim -t ppm "$work/$1.ppm"
    }
    click() { "$work/probe" click "$1" "$2" "${3:-1}"; }
    key() { "$work/probe" key "$@"; }
    drag() { "$work/probe" drag "$@"; }
    pixel() { "$work/probe" pixel "$work/$1.ppm" "$2" "$3" "$4" "${5:-3}"; }
    golden() {
        local tries
        for tries in {1..48}; do
            snapshot "$1"
            if pixel "$@" 2>"$work/golden.log"; then return 0; fi
        done
        cat "$work/golden.log" >&2
        return 1
    }
    changed() {
        local tries
        for tries in {1..48}; do
            snapshot "$2"
            if "$work/probe" delta "$work/$1.ppm" "$work/$2.ppm" \
                "$3" "$4" "$5" 2>"$work/golden.log"; then return 0; fi
        done
        cat "$work/golden.log" >&2
        return 1
    }
    motion_mode() {
        click 829 563
        "$work/probe" move 75 106
        golden motion_mode 784 555 "$1"
    }
    clipboard() {
        local actual= tries
        for tries in {1..20}; do
            if actual="$(timeout 2 wl-paste --no-newline 2>"$work/clipboard.log")" &&
               [[ "$actual" == "$1" ]]; then return 0; fi
            snapshot clipboard_wait
        done
        cat "$work/clipboard.log" >&2
        printf 'Clipboard: expected %q, got %q\n' "$1" "$actual" >&2
        return 1
    }

    memory() {
        niri msg --json windows | python3 "$root/packages/tetra-surface/tests/window_memory.py" \
            "$window_title" "$app" "$1" >>"$work/memory.log"
    }
    if [[ "$window_title" == Glyphs ]]; then
        golden glyphs 10 10 000000
        "$work/probe" ink "$work/glyphs.ppm" 20 30 110 60
        "$work/probe" glyphs "$work/glyphs.ppm"
        memory adjusted
        key Escape
        wait "$app"
        return
    fi
    if [[ "$window_title" == Levels ]]; then
        snapshot start
        key Tab
        key End
        golden adjusted 460 198 b6aaff 4
        "$work/probe" delta "$work/start.ppm" "$work/adjusted.ppm" 460 198 12
        memory adjusted
        key Escape
        wait "$app"
        return
    fi
    # Verify the first frame, button state, and all three palettes.
    golden controls 60 256 b6aaff
    memory controls
    test "$("$work/probe" size "$work/controls.ppm")" = 920x584
    pixel controls 523 508 1c1e2d
    click 716 106
    golden light 910 566 f1eff7
    click 856 106
    golden tinted 910 566 191b34
    click 786 106
    golden dark 910 566 131520
    click 253 420
    golden progress 491 489 81e1c6

    # Select box text by dragging. Copy through Wayland, paste into Markdown, and type.
    drag 579 296 810 296
    golden selection 586 287 393354
    key c Control_L
    local selected='Привіт, Україно! / Hello'
    clipboard "$selected"
    click 700 377
    key a Control_L
    key v Control_L
    key End
    key exclam Shift_L
    key a Control_L
    key c Control_L
    clipboard "$selected!"

    # Check layout changes, modal focus, and a jump to row 100,000.
    click 235 106
    golden layouts 183 106 393354
    click 322 260
    golden grid 314 340 393354
    drag 408 365 484 365
    golden split 484 356 b6aaff
    click 755 371 5
    changed split wheel 530 270 15
    click 105 481
    golden modal 561 330 b6aaff
    key Escape
    click 718 300 3
    click 779 357
    golden last_row 884 470 b6aaff

    # Freeze the animated backdrop for repeatable pixel checks.
    motion_mode 393354
    click 378 106
    golden motion 327 106 393354
    click 195 490
    changed motion morph_card 166 280 18
    click 701 273
    golden flip 771 263 b6aaff
    motion_mode 1c1e2d
    click 822 383
    click 609 369
    golden spring 609 373 b6aaff
    motion_mode 393354
    click 525 106
    golden glass 472 106 393354
    pixel glass 890 489 1c1e2d
    # This pixel is inside the uploaded swatch between texels (7, 21) and (8, 22).
    golden glass 70 265 7762dc
    memory glass
    click 853 268
    drag 268 333 137 348
    changed glass moved_glass 398 322 18

    local output
    output="$(niri msg --json outputs | python3 -c 'import json,sys; print(*json.load(sys.stdin))')"
    "$work/probe" resize 1175 750
    niri msg output "$output" scale 1.25
    # The compositor has 940 × 600 logical units and 1175 × 750 physical pixels.
    golden hidpi 1162 732 131520
    test "$("$work/probe" size "$work/hidpi.ppm")" = 1175x750
    click 94 132
    golden hidpi_controls 94 158 b6aaff
    "$work/probe" ink "$work/hidpi_controls.ppm" 100 28 218 29
    click 72 527
    golden hidpi_slider 614 611 3b3d55

    memory hidpi
    memory idle
    golden idle 94 158 b6aaff
    "$work/probe" ink "$work/idle.ppm" 100 28 218 29
    click 656 132
    golden resumed 590 132 393354
    memory glass
    niri msg action close-window
    wait "$app"
}

finish() {
    local status="$1"
    printf '%s\n' "$status" >"$check_work/result"
    if (( status != 0 )) && [[ -n "${check_app:-}" ]]; then
        if niri msg action close-window >/dev/null 2>&1; then wait "$check_app" || true; fi
    fi
    niri msg action quit -s >/dev/null 2>&1 || true
}

if [[ "${1:-}" == --drive ]]; then
    drive "$2" "$3"
    exit
fi
if [[ "${1:-}" == --nested ]]; then
    export STUDIO_TEST_DISPLAY="$DISPLAY"
    exec niri -c "$2/niri.kdl" -- bash "$check" --drive "$2" "$3"
fi

cd "$root"
base="${TMPDIR:-$root/.cache}"
mkdir -p "$base"
work="$(mktemp -d "$base/studio-check-XXXXXXXX")"
trap 'rm -rf -- "$work"' EXIT
mkdir -m 700 "$work/run" "$work/tmp" "$work/compiler"
export STUDIO_TODEX_CACHE="${XDG_CACHE_HOME:-$HOME/.cache}"
export XDG_RUNTIME_DIR="$work/run" XDG_CACHE_HOME="$work/cache" TMPDIR="$work/tmp"
export TETRA_VERIFY_IMAGE_ROOT="$root" TETRA_VERIFY_CACHE_ROOT="$work/compiler"
export MESA_SHADER_CACHE_DISABLE=true __GL_SHADER_DISK_CACHE=0 RUST_LOG=niri=info NO_COLOR=1
unset WAYLAND_DISPLAY WAYLAND_SOCKET NIRI_SOCKET
# The memory limit includes the pages of the Vulkan driver. The NVIDIA driver alone maps about
# 200 MiB and can never pass. Use the Intel driver, if the system has it, when no driver is
# chosen or when the desktop session chose NVIDIA for all programs.
intel=/usr/share/vulkan/icd.d/intel_icd.json
case "${VK_DRIVER_FILES:-${VK_ICD_FILENAMES:-}}" in
    '' | *nvidia*) if [[ -f "$intel" ]]; then export VK_DRIVER_FILES="$intel"; fi ;;
esac

export window_title="Tetra Studio"
source=examples/apps/tetra_studio/main.t4
if [[ "${1:-}" == --levels ]]; then
    export window_title=Levels
    source=examples/apps/surface_levels/main.t4
    shift
elif [[ "${1:-}" == --glyphs ]]; then
    export window_title=Glyphs
    source=packages/tetra-surface/tests/linux_batch_glyphs.t4
    shift
fi
if [[ $# -gt 0 ]]; then
    binary="$(realpath -- "$1")"
else
    binary="$work/studio"
    "${STUDIO_TETRA_BIN:-$root/tetra}" build -O2 --target linux-x64 --allocator=global \
        -o "$binary" "$source" >"$work/build.log" 2>&1 || {
        cat "$work/build.log" >&2
        exit 1
    }
fi
read -r -a xlibs <<<"$(pkg-config --cflags --libs x11 xtst)"
"${CC:-cc}" -O2 -Wall -Wextra -Werror packages/tetra-surface/tests/studio_probe.c \
    "${xlibs[@]}" -o "$work/probe"
cat >"$work/niri.kdl" <<CONFIG
animations { off; }
hotkey-overlay { skip-at-startup; }
layout { gaps 0; }
prefer-no-csd
window-rule {
    match title="^$window_title$"
    open-fullscreen true
}
CONFIG

status=0
timeout 60 xvfb-run -a -s '-screen 0 1280x800x24' dbus-run-session -- \
    bash "$check" --nested "$work" "$binary" >"$work/niri.log" 2>&1 || status=$?
if (( status != 0 )) || [[ ! -f "$work/result" || "$(cat "$work/result")" != 0 ]]; then
    tail -40 "$work/niri.log" >&2
    if [[ -f "$work/drive.log" ]]; then tail -60 "$work/drive.log" >&2; fi
    if [[ -f "$work/app.log" ]]; then cat "$work/app.log" >&2; fi
    if [[ -f "$work/memory.log" ]]; then cat "$work/memory.log" >&2; fi
    exit 1
fi
cat "$work/app.log" "$work/memory.log"
printf 'Passed: %s on nested Wayland.\n' "$window_title"
