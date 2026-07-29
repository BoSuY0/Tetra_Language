# Surface 2 WebGPU Swapchain Implementation Plan

**Goal:** Turn the existing lazy WebGPU device probe into a real consumer of
the canonical Surface 2 DisplayList with truthful browser pixel evidence.

**Context:** The approved Surface 2 design requires lazy WebGPU over the same
DisplayList. The current bridge stops at device readiness and always presents
CPU pixels through `putImageData`.

**Execution:** Primary agent only, TDD in bounded vertical slices.

## Task 1 — Real browser RED and packet visibility

- **Files:** `compiler/internal/backend/wasm32_web/surface_host_v2.go`, its
  tests, and the existing compiler-owned Chromium/CDP runner where reuse is
  possible.
- **Approach:** expose the validated DisplayList pointer/count only inside the
  Host bridge; author a real localhost Chromium fixture with an aligned opaque
  canonical frame and a marker distinguishing CPU from WebGPU presentation.
- **Verification:** affected wasm32 backend tests plus the exact real Chromium
  fixture.
- **Done when:** RED fails because the ready device never consumes or presents
  the DisplayList, not because WebGPU is unavailable.

## Task 2 — Lazy swapchain and aligned fill slice

- **Files:** the browser Host bridge and focused tests from Task 1.
- **Approach:** create/configure an engine-owned WebGPU canvas only after device
  readiness; decode balanced opacity plus aligned fill commands from the
  validated list; render in canonical order; switch only after successful
  submission. Preserve CPU fallback and current input/a11y ownership.
- **Verification:** Node lifecycle negatives, real Chromium pixels, resize and
  device-loss fallback; affected wasm32 suite.
- **Done when:** the supported fixture presents WebGPU-generated pixels while
  unsupported and lost-device frames remain canonical CPU output.

## Task 3 — Primitive/resource parity expansion

- **Files:** browser backend, shared fixtures and W09 equivalence evidence.
- **Approach:** add clips, rounded coverage, gradients/borders, PathBlob,
  images, glyph masks, opacity and shadows in the already proven Vulkan order.
  Each command begins with a CPU comparison fixture and stays fail-closed until
  it passes.
- **Verification:** focused count-five, affected backend suite and real
  browser equivalence matrix.
- **Done when:** every production Studio command/effect is accepted without a
  backend-specific style or missing effect.

## Task 4 — Damage, resources and promotion

- **Files:** browser Host bridge, FramePacket/resource tests, Studio browser
  E2E, W09/W12 evidence.
- **Approach:** bind pipelines/resources to generation, retain bounded caches,
  reject stale resize/submission, render only canonical damage, and stop CPU
  raster only after the GPU command matrix and device-loss path are complete.
- **Verification:** real Studio keyboard/IME/resize/device-loss, CPU/GPU visual
  thresholds, idle RSS/CPU and Web latency runs.
- **Done when:** WebGPU is a real production backend and improves measured
  animated workloads without regressing idle behavior or canonical appearance.
