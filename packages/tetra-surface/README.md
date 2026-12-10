# Tetra Surface

The Surface sources and native files ship as a separate package. Keep
`packages/tetra-surface` next to the Tetra source tree, or under `share/tetra`
next to a `bin` install. The compiler checks the exact hashes of the legacy
objects before linking them. Ordinary Tetra programs do not load those files.

The Linux x64 Wayland Host runs inside the Tetra process. It presents through a
Vulkan swapchain on the same window that receives input and presentation
events. If the scene or device does not support that path, the Surface runtime
uses its CPU renderer. Offscreen Vulkan can also render into a headless buffer.

Use `--allocator=global` for the low-level Host APIs. A scoped Island can hold
the frame packet while the Host presents it. The memory runtime preserves the
thread pointer used by the dynamic loader and the Wayland and Vulkan libraries.

```bash
bash packages/tetra-surface/tests/check_wayland.sh
```

This test runs the C reference client and the high-level
`examples/cli/platforms/surface_wayland.t4` example. The example uses
`--allocator=global` and presents in-process. The test needs a C compiler,
`pkg-config`, the Wayland and Vulkan development libraries, a Vulkan device,
`niri`, `xvfb-run`, and `dbus-run-session`.

The same test runs the [hosted probe](tests/check_hosted_wayland.sh). The probe
presents 10,000 frames in-process under `--allocator=global`. It allows up to
1 MiB of resident memory growth after the first 1,000 frames. You can run the
probe on its own without building the C reference client.

The separate C ABI capsule still supports XCB. To build it, install a C
compiler, `pkg-config`, and the XCB and Vulkan development libraries. The
capsule's headless mode validates scene commands without opening a display.

Build the compact Linux x64 compiler with `bash scripts/dev/bootstrap.sh --compact`.
Put `strip` and [UPX][upx] on `PATH`. The script rejects a result of 25 MB or more.

[upx]: https://github.com/upx/upx/releases
