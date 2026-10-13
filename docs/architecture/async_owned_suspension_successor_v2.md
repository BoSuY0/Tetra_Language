# Async owned-suspension successor v2

## Status and predecessors

This successor applies first to explicit `--memory-runtime-v2` on linux-x64.
The default lane is unchanged. Native async admission is closed.

The predecessors are:

- `memory_language_api_v1.md`, sections 4 and 8: one release authority per
  allocation, cleanup on every terminal path, and the hidden Memory owner pair.
- `actor_task_entry_abi_v1.md`: authenticated Task entry and completion rules.
- `actor_runtime_integrated_v1.md`, sections 9 and 10: terminal inventory and
  mapping receipts.
- `task_owned_result_successor_v2.md`: full-generation Task identity, owner
  construction, result transfer, and the missing native admission proofs.

Their frozen contracts remain unchanged. This document does not select a Task
runtime, lift L8a, change a frontend AST, or admit an owned Task result.

The compiler already represents logical and physical async cleanup layouts.
Its capture, argument-transfer and result-adoption rows are compiler proof
inputs. They are not an allocated native frame or scheduler authority.
`AsyncFrameV1` is a Go runtime model. Its unkeyed digest is not an admission
permit for native code.

## Ownership at suspension

Only shapes with an admitted exact release carrier can be planned. The raw
Memory owner and consent-token async storage bans remain. Inout storage,
external owners, unsupported nested collections and unproved captures keep
their existing refusals.

Each live owned value must have one frame entry. The entry contains its value
words, exact release descriptor, allocation tokens, initialization guards and
live state. An owner remains live even when the continuation will not read it.
The frame must preserve the cleanup obligation on failure and cancellation.
Borrowed aliases do not create a second release entry.

A suspension transaction has two phases:

1. Prepare checks the exact Task generation, continuation identity, frame
   layout and all live release entries. The running function keeps ownership
   until this check succeeds. A refused prepare changes no ownership state.
2. Commit transfers the live entries and required value words to the retained
   frame. It clears the running function's corresponding live states. The
   scheduler must publish the suspended state only after that transfer.

The frame retains the full execution-owner identity and authenticated code and
layout digests. It must not store a reusable Memory domain handle or allocator
authority. Before the first resumed user instruction, the native runtime must
reacquire the exact generation-checked owner pair. Worker TLS, the process root,
a caller-provided pair or a readiness flag cannot replace this proof.

An awaited consume argument transfers only on a committed child call. A
successful owned result is adopted only after its authenticated result transfer
commits. A failed or cancelled call creates no successful result owner.
An unobserved result must remain owned by its producer until it is released.

## Completion, failure and cancellation

Resume and terminal cleanup must use one authenticated claim protocol. Only
one claimant may take a suspended frame's entries. A racing cancellation must
not release storage that a running continuation can still read.

On normal completion, the function transfers its declared successful result
and releases all other live entries. On failure, it transfers only its admitted
error carrier and releases the other entries. On cancellation, it releases all
retained entries. Cleanup follows the exact descriptor and initialization
guards in reverse construction order. Each successful release clears the live
state. A release contradiction remains fatal with its evidence retained.

The frame allocation has a separate release obligation. It can be released
only after the winning claimant has completed cleanup or transfer. A terminal
retry must not repeat a committed payload release. The Task's physical domain
close and final mapping receipt remain separate operations.

## Borrow proof

A borrowed value can cross an await only when the compiler and native lifetime
protocol prove that its source outlives every continuation that can read it.
A caller-borrowed parameter, an unknown pointer source, an inout reference or
an unproved closure capture does not supply that proof.

Possible proofs are an immutable static source, or an initialized owner retained
in the same authenticated frame. The latter also requires that no intervening
consume, release, overwrite or result transfer invalidates the borrow. Terminal
cleanup must exclude all continuation readers before it releases that owner.
These conditions apply to borrowed fields and aliases as well as direct locals.

The existing checker still rejects borrowed views used after await, including
views of locally owned allocations.
This successor grants no new borrow exception while native admission is closed.
Support for an aggregate, closure, global or nested collection elsewhere does
not prove that it is safe to suspend that value.

## Current implementation boundary

`ASYNCV2001` rejects explicit-v2 source suspension at check time after the
existing type, effect and borrow checks. It covers nested expressions and
statement bodies. Automatic canonical release mode does not enable this rule.
`ASYNCV2002` refuses an unproved statement or expression form in that scan.
An async declaration with no await has no new suspension admission.
The backend's `ASYNCV1001` synchronous-fallback guard remains in place.
The current source entry rules also keep `main` synchronous and reject async
targets in the legacy Task spawn operations. This successor does not change them.

Native admission requires all of the following absent pieces:

1. A protected P68 continuation leaf with an authenticated source origin and
   exact continuation/layout identity.
2. A constructor-authenticated WorkerLocal Task owner and suspension scheduler.
   The private scheduler cell in the unselected Task transport is insufficient.
3. A native frame capture/resume transaction and one completion, failure and
   cancellation cleanup claim, including values, tokens, guards and frame storage.
4. A genuine native joined, drained and frozen terminal getter and every
   required terminal receipt chain. The public producer still returns BUSY.
5. A complete final-image permit that retains the source, scheduler, startup,
   role, leaf and call-edge proofs. The current P68 permit constructor refuses.

No new flag, digest comparison, fixture census or ordinary entry wrapper can
stand in for these constructors. The existing D4 Task boundary therefore also
blocks executable owned suspension. Source admission, native frame lowering
and runtime selection must wait for those pieces.

## Required native acceptance

After the missing authority exists, compile source programs on the real Memory
provider. Cover owner capture, argument transfer, result adoption, failure,
cancellation and a cancellation/resume race. Release traces must show one
release per birth and no live owners at exit. Run at least 1,000 suspension
cycles and measure flat RSS with a fresh-process helper under the
1,600,000 KiB limit. Default rows must match the reference CLI.

Compiler metadata tests and Go frame-model tests cannot replace this evidence.
