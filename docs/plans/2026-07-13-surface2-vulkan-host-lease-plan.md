# Surface 2 Vulkan Host-Lease Implementation Plan

**Goal:** Connect the proven Vulkan DisplayList renderer to the persistent
Linux Host frame lease without changing Host ABI v2 or canonical appearance.

**Execution:** Primary agent only, checkpointed TDD.

## Task 1 — Renderer dispatch contract

- **Files:** `lib/core/surface_presenter_v2.tetra`, Surface semantics tests.
- **Approach:** add a bounded helper that attempts Vulkan into the same packed
  mapping and invokes CPU only for explicit fallback statuses. Publish which
  backend rendered through caller-owned result words.
- **Verification:** real Vulkan supported frame, unsupported command CPU
  fallback, invalid input no mutation.
- **Done when:** one mapping obtains canonical pixels from exactly one accepted
  backend.

## Task 2 — Host lease transaction

- **Files:** presenter module, focused Linux presenter E2E.
- **Approach:** serialize canonical sections, acquire one lease, call Task 1,
  write metrics/packet, present once; every failure cancels.
- **Verification:** generated Tetra app under the real Wayland compositor,
  existing Host lifecycle and presenter regressions.
- **Done when:** Vulkan success and CPU fallback both complete through the real
  persistent Host mapping and `present_damage`.

## Task 3 — Lazy Studio ownership

- **Files:** generated Studio runtime/template and GPU policy tests.
- **Approach:** runtime owns device/scratch/packet; static/idle scenes keep CPU;
  measured beneficial streak creates Vulkan lazily. Device loss resets policy
  and the current frame falls back before present.
- **Verification:** real Studio interaction, zero idle initialization/wakeups,
  loss/unsupported fallback and allocation telemetry.
- **Done when:** production Linux Studio uses Vulkan only for proven beneficial
  supported frames without changing pixels or idle budgets.

## Task 4 — Promotion evidence

- **Files:** W09/W12 equivalence and performance evidence.
- **Approach:** bind source/binary/scene/DisplayList/frame hashes, real
  presentation timestamps and CPU/GPU comparison to one build.
- **Verification:** clean target matrix, device-loss, latency/RSS and soak.
- **Done when:** the Vulkan Host path is promotable rather than a local fixture.
