# Surface 2 Vulkan Separable Shadow Implementation Plan

**Goal:** Add a bounded CPU-exact O(r) Vulkan path for one non-affine shadow
with radius 11..16 while preserving CPU fallback outside the accepted subset.

**Context:** Implements the approved W09 full-equivalence direction without
mechanically expanding the existing O(r^2) shader.

**Execution:** Primary agent executes locally with TDD; subagents are forbidden.

## Task 1 — RED and packet bounds

- **Files:** `compiler/tests/semantics/surface_gpu_vulkan_test.go`,
  `lib/core/surface_gpu.tetra`.
- **Approach:** Extend the exact mixed-resource fixture to radius 16, add
  radius-17 and two-large-shadow no-mutation negatives.
- **Verification:** Focused mixed Vulkan test must fail at the existing
  unsupported checkpoint before implementation.
- **Done when:** RED distinguishes public preflight from native dispatch.

## Task 2 — Public and trusted-native validation

- **Files:** `lib/core/surface_gpu.tetra`,
  `compiler/internal/buildnative/native/surface_v2_vulkan_linux_x64.c`.
- **Approach:** Admit one non-affine radius <=16 shadow; count large shadows,
  retain affine rejection and cap the mapped target at 16 MiB. Native validation
  independently enforces the same safety subset.
- **Verification:** Radius 17, duplicate large shadow and over-budget target
  remain no-mutation failures.
- **Done when:** Malformed/unbounded work cannot reach command recording.

## Task 3 — Horizontal phase and barrier

- **Files:** `compiler/internal/buildnative/native/surface_v2_vulkan_probe.comp`,
  `compiler/internal/buildnative/native/surface_v2_vulkan_minimal.h`,
  `compiler/internal/buildnative/native/surface_v2_vulkan_linux_x64.c`.
- **Approach:** Add a phase mode that writes one horizontal mask plane, declare
  the minimal Vulkan buffer-barrier ABI, dispatch horizontal then ordered main
  work in one command buffer.
- **Verification:** Generator compiles GLSL/C and native object tests pass.
- **Done when:** The main phase reads only barrier-visible initialized scratch.

## Task 4 — Exact ordered vertical blend

- **Files:** `compiler/internal/buildnative/native/surface_v2_vulkan_probe.comp`.
- **Approach:** For the single large shadow, sum horizontal masks vertically,
  apply CPU rounding, current clip coverage and existing premultiplied blend at
  opcode 17. Small shadows retain the old path.
- **Verification:** All radius-16 halo pixels equal CPU; command order, clips
  and opacity fixtures remain green.
- **Done when:** No missing/different effect exists in the accepted subset.

## Task 5 — Integration and evidence

- **Files:** generated Vulkan object, W09 workflow/evidence files.
- **Approach:** Regenerate twice, run focused count-five, full GPU/Vulkan,
  trusted-native and real Wayland presenter checks; record performance and
  exact residuals.
- **Verification:** `jq empty`, `git diff --check`, `graphify update .`.
- **Done when:** Real target evidence proves radius 16 and CPU fallback proves
  all rejected cases without claiming full W09 completion.
