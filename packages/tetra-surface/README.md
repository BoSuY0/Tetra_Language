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
./tetra build --target linux-x64 --allocator=arena -o "$out/client" \
  examples/platforms/surface_commands.t4
set -o pipefail
"$out/client" | "$out/presenter"
"$out/client" | TETRA_SURFACE_HEADLESS=1 "$out/presenter"
```

`lib.surface.canvas` accepts a `StringBuf` title. `DrawList` stores rectangle
commands in a `Vec<i32>`. Send frames to a pipe whose reader is the native
presenter. Close the pipe to end the session. The process boundary keeps the
system linker separate from Tetra's authenticated memory runtime. This short
client keeps draw data for the life of the process in an arena.

The presenter draws directly into an acquired swapchain image and presents it
with `vkQueuePresentKHR`. It sends no pixels back to the client. Headless mode
checks the same command stream without opening a window. The legacy Surface 2
frame-mapping API remains separate and retains its offscreen renderer.

Build the compact Linux x64 compiler with `bash scripts/dev/bootstrap.sh --compact`.
Put `strip` and [UPX][upx] on `PATH`. The script rejects a result of 25 MB or more.

[upx]: https://github.com/upx/upx/releases
