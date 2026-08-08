# Surface 2 Truthful Golden Workflow Design

## Status

Approved by the existing Surface 2 final plan: capture, human approval and
comparison are separate operations, and comparison must never update a
baseline.

## Problem

The historical `tools/cmd/surface-golden` renders handcrafted JSON scenes in Go
and writes baseline, current and diff artifacts in one invocation. It is not
the canonical Tetra source → ResolvedScene → DisplayList → Host packet → pixels
path and permits a current output to authorize itself as its own golden.

## Selected design

Replace the historical renderer with one public workflow over real Surface 2
artifacts:

```text
capture(FramePacket, HostPacket, frame, provenance)
  -> immutable candidate bundle

approve(candidate bundle, expected frame SHA-256, reviewer, approval id)
  -> immutable approved baseline bundle

compare(candidate bundle, approved baseline bundle)
  -> comparison report + optional diff artifact
```

The operations have disjoint write authority:

- `capture` may write only a new candidate directory. It cannot accept a
  baseline path and cannot emit approval metadata.
- `approve` verifies the candidate bundle and an operator-supplied expected
  frame SHA-256 before writing a new baseline directory. It requires non-empty
  reviewer and approval identifiers. It never renders or modifies a candidate.
- `compare` opens candidate and baseline bundles read-only. Its only output is
  a comparison report/diff directory. It never writes under either input root.

## Canonical inputs and identity

Capture strictly decodes the existing canonical Surface 2 FramePacket and Host
ABI v2 packet through `internal/surface2frame`. Window, generation, logical
dimensions, scale and Host section hashes must match. The presented frame hash
must equal the frame hash in the existing `tetra.surface.provenance.v2` report.

Every bundle manifest binds:

- exact git HEAD;
- target and visual case id;
- FramePacket, HostPacket, frame and provenance SHA-256;
- window/generation/width/height/scale;
- byte lengths and relative artifact paths;
- producer schema and operation.

Paths are repository-relative or bundle-relative and cannot escape their root.
Writes use a sibling temporary directory plus rename; an existing destination
is rejected instead of overwritten.

## Comparison

CPU canonical comparison is byte-exact. GPU tolerance belongs to the later
CPU/GPU equivalence gate and cannot weaken an approved CPU baseline. A mismatch
produces a non-promotable report with changed-byte count and maximum channel
delta. The report binds both manifest hashes.

## Failure behavior

- malformed/stale/mismatched packet or provenance: no candidate is published;
- wrong expected SHA, missing reviewer, or reused approval id: no baseline is
  published;
- missing or mutated bundle artifact: approval/comparison fails before output;
- existing candidate/baseline destination: fail closed;
- compare mismatch: report is written atomically but exits non-zero;
- comparison never has a code path that writes a baseline.

## Migration

The handcrafted JSON renderer and v1 visual-report producer are deleted. The
new implementation keeps the existing command directory only as the migration
location; its schemas and flags are Surface 2-only and intentionally breaking.
Legacy release scripts remain fail-closed.

## Verification

Tests must first prove:

1. capture cannot create or mutate a baseline;
2. approve rejects a wrong expected hash and preserves an existing baseline;
3. compare detects a changed frame and leaves baseline bytes unchanged;
4. malformed packet/provenance never publishes a candidate;
5. the happy path uses canonical packet/frame fixtures and produces three
   independently validated manifests.

