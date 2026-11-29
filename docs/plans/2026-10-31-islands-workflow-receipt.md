# Islands workflow receipt (run i1, started 2026-10-31)

This receipt records each wave of the Islands workflow run i1: what landed per spec form, MC
check or roadmap task, the native evidence behind it, and what stays open, refused or blocked.
Roadmap status is derived by the task graph from evidence; this file marks nothing DONE. One
section per wave, 40 lines or fewer, written by the wave integrator. Nothing here is committed.

## Islands run i1, wave 1

Gate: green. Repair round edited no repository source; no lane change was backed out.

Landed (V1-024, MC-30..37 done text):
- Lock contention: native `domain_move` now pins each domain once, takes ascending nonblocking
  transfer locks (CAS 1 to bit63|1), returns BUSY before any metadata read and unwinds in
  reverse; the process domain takes no pin or lock. New preflight returns SIZE_OVERFLOW.
  21 DomainMove tests pass, 5 new (contention, ordering, fault sweep, admission, two threads).
  Provider code 25,621 to 27,044 B; the full Memory provider wire was restamped (86d418f3...).
- Transfer count 257: the islandkernel Go model returns RESOURCE_EXHAUSTED, matching native.
- Live compiler-tracked borrow: 27 use-after-consume negatives refused, 27 positives exit 0
  with one Island birth released once.
- MC-30 work loop (default lane, route v2): births equal releases (8,000 and 16,000 for
  N=1,000 and 2,000), fresh RSS 456 KiB at both N.
- Island native rows V14 (spec forms, loops, services) on default and v2; the two named-enum
  rows are defect rows that must fail closed with no executable until a wave admits them.
- V13 aggregate transfer heap rows run through a THP-disabled fresh-process helper: 24/24 runs,
  births == releases == N, peaks 468-476 KiB. They passed under full-stage load this wave.
- V1-042 Island residue: native owner-arena extent test, 8 cases on both profiles (8,392,704 B,
  1 mmap, 1 madvise, 1 freeze, 1 munmap). islands_double_free header describes the
  compile-time negative.

Gate evidence: Go stage 37,830 pass, 0 test failures; compiler/tests/memory hit the 45m package
timeout, as in memory w13/w2 and actors a1/w1; its 101 unfinished soak subtests pass on a
rerun of their two parents (216 pass, 0 fail, 1,161.8 s at 4 slots).
Corpus vs accepted 10c: 547 builds, 0 lost, V2 545 to 545, 0 native deltas, legacy equals base.
Trust 0 stale at a fixed point; gofmt and line-length clean.

Open, refused or blocked:
- MC-30 all-region storage cannot hold: every v2 allocation is Heap (no multi-allocation
  function region in allocplan/lowering). No LIFO region cleanup log. No MC-31 request domain.
- Logical-sum mismatch and zero-count rejects are not enforced: actorsrt task-result transport
  passes logical sums that differ from requested sums (actors run).
- SOUNDNESS (pre-existing): a slice is not invalidated after its owner moves into a struct
  field; native exit 139, the same with the pre-wave CLI. Borrow checking is use-based, not
  lexical as the spec says.
- runtimeabi DomainMoveV2 returns InvalidArgument above 256 entries (native: RESOURCE_EXHAUSTED).
- reports/v1_0/memory/region-transfer.json and kernel/memrt-binding.json remain unproduced.
- Non-x64 Island targets need a successor contract (user decision); x86/x32 smokes pending.
