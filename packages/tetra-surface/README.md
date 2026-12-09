# Tetra Surface

The Surface sources and native files ship as a separate package. Keep
`packages/tetra-surface` next to the Tetra source tree, or under `share/tetra`
next to a `bin` install. The compiler checks the exact hashes of the legacy
objects before linking them. Ordinary Tetra programs do not load those files.

The Linux x64 capsule builds the native presenter through the C ABI. Build it
with a C compiler, `pkg-config`, Vulkan headers and loader, and XCB headers and
library. To display a window, use an X server and a Vulkan driver with XCB
surface and swapchain support.

```bash
root=$PWD
mkdir -p "$root/.cache"
out=$(mktemp -d "$root/.cache/surface-smoke-XXXXXXXX")
(cd packages/tetra-surface && "$root/tetra" build -o "$out/presenter")
./tetra build --target linux-x64 --allocator=arena -o "$out/rectangles" \
  examples/cli/platforms/surface_commands.t4
./tetra build --target linux-x64 --allocator=arena -o "$out/scene" \
  examples/cli/platforms/surface_scene.t4
set -o pipefail
"$out/scene" | "$out/presenter"
"$out/scene" | TETRA_SURFACE_HEADLESS=1 "$out/presenter"
```

`lib.surface.canvas` accepts a `StringBuf` title. `DrawList` stores rectangle
commands in a `Vec<i32>`. Send frames to a pipe whose reader is the native
presenter. Close the pipe to end the session. The process boundary keeps the
system linker separate from Tetra's authenticated memory runtime. This short
client keeps draw data for the life of the process in an arena.

For a Surface 2 display list, call `open_scene` and pack the list and its
resources with `lib.core.surface_gpu.pack_display_list_vulkan`. Send the used
words with `present_scene_words`, or pass a `Vec<i32>` to `present_scene`. Reuse
the command and resource scratch space between frames. This API accepts full
scenes up to 4096 pixels per axis. The scene size stays fixed; the presenter
crops it or pads it with black when the window changes size.

The capsule computes the Surface scene with the same shader as the offscreen
renderer. It copies the result on the GPU to an acquired BGRA swapchain image
and calls `vkQueuePresentKHR`. Headless mode validates the same commands and
resources without opening a display or creating a GPU device.

The in-process Wayland host presents through a Vulkan swapchain on the same
window that receives input and presentation events. If the scene or device
does not support that path, the CPU renderer presents to the same window.
Offscreen Vulkan rendering still accepts a buffer for headless pixel tests.
Build native Vulkan applications with `--allocator=arena` until the standalone
memory runtime can admit the Wayland and Vulkan libraries' thread-local storage.

Run the headless checks with:

```bash
python3 packages/tetra-surface/tests/check_canvas.py \
  "$out/presenter" "$out/rectangles" "$out/scene"
```

To check the displayed colors, run the same command under `xvfb-run -a` and add
`--window`. This check also needs the ImageMagick `import` command and an
XCB-capable Vulkan driver, such as Lavapipe.

For the in-process Wayland path, run `bash packages/tetra-surface/tests/check_wayland.sh`.
It checks the native host and a compiled Tetra application under an isolated
Niri compositor. Install the Vulkan and Wayland development libraries and
provide `niri`, `xvfb-run`, and `dbus-run-session` on `PATH`.

Build the compact Linux x64 compiler with `bash scripts/dev/bootstrap.sh --compact`.
Put `strip` and [UPX][upx] on `PATH`. The script rejects a result of 25 MB or more.

[upx]: https://github.com/upx/upx/releases
