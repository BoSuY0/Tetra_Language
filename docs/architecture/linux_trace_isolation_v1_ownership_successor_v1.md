# Linux Trace Isolation v1 Ownership Successor v1

Status: active successor contract for Product Orchestration V45.

## 1. Reproduced V44 contradiction

The V44 `V1-041T.implementation_producer.0` has six output edges whose task-I/O
paths are evidence-only. The live WK-EXE-02 controller therefore rejects the
contract before staging, first at
`docs/contracts/release/trace-isolation-hook-manifest.v1.schema.json`.

Four of those rows are normative `N:` sources owned by V1-041T: the hook
manifest schema, receipt schema, complete config, and Linux patch. The other
two are `G:` build products: the kernel image and initramfs. Treating those
build products as implementation-producer outputs would require an unbound
Linux source archive and would turn evidence into a simulated local artifact.

V44 also requires the exact P113 decision as a `must_exist` authority-baseline
input even though the V44 source commit omits it. The original authority row
pins 8,827 bytes with SHA-256
`dd3a72662ed5c64dfd8db5bc41b546e455b6639e10f87ef1570104f20ac552ba`.
Those exact bytes remain available in the independently rendered authority
template and are restored without editing their content.

## 2. Exact ownership repair

V1-100 owns this machine-authority successor. V45 makes only these changes:

- the four normative `N:` rows become implementation-phase task-I/O and local
  catalog outputs while retaining V1-041T as their sole writer;
- the kernel image and initramfs remain evidence-only and bind to the existing
  real `V1-041T.integration.0` double-clean, network-denied kernel build;
- the two output claims, evidence requirements, aggregate producer closure,
  and validator parameter digests follow that integration producer; and
- the exact P113 bytes become a source-bound authority-baseline member.

WK-EXE-02 remains the unchanged product execution owner. WK-EXE-05 remains
outside the product runner boundary. V45 refreshes every versioned selector
identity after V44-to-V45 path replacement and recomputes all case, proof,
evidence, registry, generation, and active-manifest digests.

## 3. Invalidation and negative rules

The repair reopens `V1-041T#implementation` and invalidates its exact 204-phase
descendant closure. Bootstrap trust and completed implementations through
V1-041P remain reusable. No product evidence is reusable.

- An implementation edge without an implementation-phase writable owner fails.
- A kernel image or initramfs attributed to the implementation producer fails.
- A P113 byte, size, digest, locator, producer, or baseline-state change fails.
- A stale selector hash or universal case-id suffix fails.
- A mock Linux archive, stock kernel, compatibility patch, stale image,
  evidence restamp, or output deletion cannot satisfy the successor.
