# Surface 2 Vulkan Separable Shadow Design Addendum

**Status:** Approved-plan implementation addendum for W09 CPU/GPU canonical
appearance and bounded GPU resources.

## Observed baseline

- The Vulkan mixed renderer consumes the canonical packed DisplayList and
  writes BGRA pixels through one host-visible storage buffer.
- Non-affine blur radii through 10 are exact, but the shader recomputes a
  two-dimensional box kernel for every destination pixel: `O(r^2)` work.
- CPU shadow blur performs horizontal rounding followed by vertical rounding.
- The compute workgroup is 8x8. Native code owns command-buffer recording and
  can place a storage-buffer barrier between dispatches.
- One persistent target buffer is generation-owned and reused. Unbounded extra
  planes would violate the GPU/cache budget and increase mapped RSS.

## Selected bounded design

Support one non-affine large shadow with radius 11..16 per DisplayList through
one additional full-target `uint` mask plane:

1. A horizontal-mask compute phase scans the one accepted shadow command and
   writes CPU-identical horizontal rounded coverage into the scratch plane.
2. A Vulkan storage-buffer barrier makes shader writes visible.
3. The existing ordered DisplayList phase performs the vertical sum from that
   plane, rounds exactly like CPU, applies the current clip/opacity state and
   blends at the original command position.

This reduces the accepted large-shadow work from `O(r^2)` to `O(r)` without a
second full-size plane. Scene, DisplayList, FramePacket and Host ABI do not
change.

## Bounds and failures

- At most one radius-11..16 non-affine shadow is accepted per frame.
- Positive affine blur remains unsupported.
- Two large shadows, radius >16, malformed command state or a target buffer
  above the 16 MiB mapped-buffer budget return an explicit non-success before
  destination mutation so the presenter uses canonical CPU.
- Small radii retain the existing single-dispatch implementation.
- Device loss and allocation failure retain the current CPU fallback contract.
- The scratch plane is part of the persistent generation-owned Vulkan target
  buffer and is released on static demotion/device destroy.

## Canonical equivalence

The horizontal phase uses the same source coverage, work bounds, kernel and
`(sum + kernel/2) / kernel` rounding as CPU. The ordered phase applies the same
vertical rounding and existing BGRA blend. Eviction/backend selection changes
performance only.

## Acceptance

- Radius 16 matches CPU byte-for-byte across a clipped halo on real Vulkan.
- Radius 17 and a second large shadow fail before mutation and render through
  CPU in the real presenter.
- Small-radius, resources, clips, opacity and affine fail-closed regressions
  remain green.
- Persistent target stats prove bounded creation/reuse and device teardown.
- The accepted large-radius path is faster than the prior quadratic reference
  on a representative bounded target; no promotion claim is made without a
  measured real Studio workload.
