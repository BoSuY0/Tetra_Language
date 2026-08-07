# Surface 2 WebGPU Swapchain Design Addendum

**Status:** Implementation addendum under the approved 2026-07-10 Surface 2
design. It does not change the public architecture or acceptance criteria.

## Observed baseline

- `surfaceHostV2BrowserBridgeSource` validates the canonical FramePacket,
  DisplayList, resource, damage and metrics sections.
- WebGPU is requested only after three measured beneficial frames, and device
  loss returns the policy to CPU.
- A ready device currently consumes no DisplayList commands. Presentation
  always copies the CPU BGRA framebuffer into a 2D canvas with `putImageData`.
- A browser canvas cannot change from an established 2D context to a WebGPU
  context. Pretending that a CPU framebuffer upload is GPU rendering would not
  satisfy W09.

## Selected design

Each browser window keeps its existing engine-owned CPU canvas and creates an
engine-owned WebGPU swapchain canvas only after the lazy device becomes ready.
The GPU canvas is backend infrastructure, not DOM-authored application UI:
application state, layout, hit testing and accessibility continue to come only
from `ResolvedScene` and the canonical packet.

The WebGPU backend parses the already validated DisplayList section and uses
the same command order, fixed-point geometry, resource generations, colors and
effect parameters as CPU/Vulkan. Unsupported commands fail the GPU attempt
without mutating either canvas. CPU presentation remains active until a real
GPU frame completes and passes the equivalence gate; then the canvases switch
atomically. Device loss immediately restores the already maintained CPU canvas
without changing scene, layout or effects.

No GPU-specific Morph styling, copied scene, HTML/SVG overlay, JavaScript app
state or handwritten flagship renderer is permitted.

## Rollout

1. Add a real-browser RED for a minimal aligned opaque DisplayList and prove
   that device readiness alone still presents through CPU.
2. Add the bounded WebGPU swapchain lifecycle and canonical command decoder.
3. Bring primitives online in the Vulkan parity order: fills/clips,
   gradients/borders, paths, images/glyphs, layers/shadows.
4. Keep unsupported lists on CPU until exact/tolerance equivalence for that
   command set passes.
5. Add generation-bound resources, damage, resize and device-loss tests.
6. Only after full Studio parity may the presenter avoid redundant CPU raster
   on GPU-owned frames.

## Failure rules

- Adapter/device/context/pipeline/allocation failure: retain CPU canvas and
  publish a bounded diagnostic.
- Malformed or unsupported command/resource: do not submit or switch canvases.
- Device loss after a GPU frame: switch to CPU before the next present.
- Resize during submission: discard the stale GPU generation; never stretch or
  reuse a mismatched texture.
- Cache eviction changes only performance.

## Acceptance

- Static/small scenes never request an adapter.
- The first supported GPU frame comes from the canonical DisplayList, not the
  CPU framebuffer.
- CPU/GPU comparison meets the existing W09 thresholds and has no missing
  effect.
- Real Chromium proves pixels, lazy activation, resize and device-loss
  fallback. Node fakes remain unit tests and cannot promote W09.
