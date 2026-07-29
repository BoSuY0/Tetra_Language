# Surface 2 Vulkan Host-Lease Design Addendum

**Status:** Implementation addendum under the approved Surface 2 design and
frozen Host ABI v2.

## Observed baseline

- `surface_presenter_v2.render_and_present_cpu_cached` serializes the canonical
  DisplayList/resources/damage, acquires one persistent Host mapping, renders
  CPU into that mapping, writes metrics and calls `present_damage`.
- The Vulkan backend already consumes the same committed DisplayList through a
  bounded caller-owned command/resource packet and writes BGRA words into a
  caller-owned output slice.
- Production Linux Studio always calls the CPU presenter. Vulkan parity tests
  do not currently reach the persistent Wayland lease.
- Host ABI v2 is frozen. Its FramePacket has no backend-private command section.

## Selected design

Add a trusted GPU-aware presentation entry beside the existing CPU entry. It
performs the same serialization and acquires exactly one Host lease. Inside the
scoped mapping it may attempt Vulkan only when explicitly enabled and a
caller-owned device is ready. Vulkan success is presented directly from that
lease. `unsupported`, device state/loss or budget results trigger canonical CPU
rendering into the same lease before presentation. Invalid canonical input
still fails and cancels the lease.

The application never receives the mapping, Vulkan pointer or backend packet.
No callback crosses FFI, no Host C DisplayList parser is introduced, and no
FramePacket field changes. Backend choice changes metrics/performance only.

## State and failure rules

- Device, private packet and command scratch are runtime-owned, bounded and
  generation-checked.
- One lease has exactly one successful renderer and one `present_damage`.
- Vulkan may not partially mutate output on a non-success status; existing
  public/native no-mutation contracts are prerequisites.
- Unsupported or lost device falls back before presentation; no blank/stale
  frame is allowed.
- Canonical validation failure cancels rather than falling back.
- Web and headless continue using their existing presenter paths until their
  backend-specific ownership contracts are complete.

## Acceptance

- A real Linux Tetra-authored scene reaches DisplayList → Vulkan → acquired
  persistent Wayland mapping → FramePacket → compositor present.
- A deliberately unsupported command reaches the same mapping through CPU and
  still presents the canonical frame.
- Stale generation, failed render and failed metrics cancel the lease.
- CPU/Vulkan output remains byte-equivalent and idle does not initialize/wake
  Vulkan.
