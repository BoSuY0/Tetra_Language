# Owned String aggregate successor v7

## Predecessors and scope

This successor extends `docs/spec/runtime/ownership_v1.md`,
`docs/spec/memory/memory_core_v2.md`, and the release authority contract in
`docs/contracts/memory/memrt-lifecycle-binding.v1.json`. It preserves their
fail-closed authority and provenance rules. The D2 payload view rule recorded
in `docs/plans/2026-09-26-linux-x64-memory-completion.md` also applies.

The extension is opt-in on linux-x64 with `--memory-runtime-v2`. It does not
change the default lane or the public String value layout. It does not approve
an async, closure, global, actor, or recursive collection lifetime.

## String authority

String has two value slots: data pointer and byte length. A literal and a
borrowed String have no release authority. `.copy()` creates a separate owned
allocation with its existing authenticated allocation token. The String type
alone never proves that a value owns that allocation.

Installing an owned String in a struct field, an optional payload, an enum
payload, or a collection element moves its authority. The source becomes
unavailable. An explicit `.copy()` copies bytes and creates a distinct owner.
Whole-value moves transfer each live leaf once. An empty optional or inactive
enum payload has no live owner. Each live leaf must retain its token and its
exact storage path.

An overwrite evaluates its replacement before it releases the previous value.
It then installs the replacement value and token. A throwing replacement must
preserve the previous value on the error edge. Without that proof, the checker
refuses it. A drop releases every live leaf once. Scope and terminal cleanup
perform the same releases for leaves that remain owned.

## Private release representation

An owned String leaf uses the existing `core.OwnedAllocationSlice.str.v1`
release descriptor. Struct paths, optional-presence guards, and enum-tag guards
use the existing release ABI. Tokens remain compiler metadata outside the two
String value slots. A collection record uses the existing value/token/live
metadata for each owned leaf. A zero live bit denotes a vacant element.
Transport requires authenticated per-leaf release metadata at both ends.
Missing, ambiguous, borrowed, or stale authority must cause a source refusal.

The initial successor refuses fixed String arrays and throwing String births
inside aggregate leaves. It also refuses a whole struct move after a String
leaf replacement in a loop, and `none` after an optional String replacement
in a loop. Those two combinations need a successor-generation alias proof.
The later PLIR and lowering guards remain active. Ordinary loop replacement
followed by drop is admitted. A collection take must retain the predecessor
hole-restoration rules; allocate a replacement before taking the old element.

Borrowing a String field lends a view without transferring its token. D2
permits replacement after the view's last reachable use. It refuses a view
read after its owner was replaced or released, including a loop back edge.
Returning a borrowed view requires proven caller storage.

## Required source outcome

`n18_optional_string_copy` must build and exit 0 on explicit v2. Its present
optional owns the copied String. The return cleanup releases that one owner.
The default lane retains its predecessor source outcome.

## Admission evidence

An implemented sub-shape requires checker authority, verified PLIR, exact
lowering, and real-provider native release evidence. A descriptor or a type
layout is not sufficient. Unsupported sub-shapes must retain a precise
check-time refusal. The session report records the current implementation
boundary and native evidence; this document does not assert completion.
