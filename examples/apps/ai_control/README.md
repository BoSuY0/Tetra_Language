# AI Control

This Tetra Surface example uses one Tetra application and one orb shader on Linux and the web.
The profiles change the orb's color, motion and waveform. They do not change a model or
system power settings.

From the repository root, use the local Tetra compiler and choose one target:

```sh
bash examples/apps/ai_control/run.sh linux
bash examples/apps/ai_control/run.sh web
```

Linux x64 needs Vulkan 1.3, Wayland or X11, and a Surface font such as Noto Sans.
For the web target, open <http://127.0.0.1:8080/> in a browser with WebAssembly JavaScript
Promise Integration. Set `PORT` to change the port. Press Ctrl+C to stop the local server.
WebGPU runs the orb shader. Without WebGPU, Surface draws simpler animated rings.

Click the orb to cycle through Balance, Performance, Eco and Custom. Select a profile directly
with its button or keys 1–4. Drag the outer dial to set Custom intensity in 5% steps.
The setting lasts until you close the app or reload the page.

Use Left and Right to change profiles, Up and Down to adjust intensity, and M to pause or
resume motion. Tab moves focus. Enter or Space activates the focused control. Esc exits.

## Build notes

Append `--build-only` to either command to stop after building in `.cache/ai-control`.
Web builds compile `orb.t4` to WGSL. After changing the shader, run
`bash examples/apps/ai_control/rebuild-shader.sh` with SPIRV-Tools installed to regenerate
`native_shader.t4` for Linux. Add `--check` to compare without replacing the file.
