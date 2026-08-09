# Typed Actor Ownership Transfer v1

Status: P18.1 bounded evidence slice for the Ideal Master Plan.

## Summary

`compiler/internal/actorsafety.TypedActorOwnershipTransferCoverage()` emits
schema `tetra.actors.ownership_transfer.v1`. The coverage report ties existing
typed actor sendability checks, new PLIR moved facts, typed mailbox model
evidence, actor-transfer explain reports, and stress diagnostics into one
machine-checkable closure.

This slice does not implement a new actor runtime, scheduler, transport,
distributed ownership protocol, or safe raw-pointer typed actor payload.

## Rows

### Borrowed view copy boundary

Status: `implemented_narrow`

Evidence:

- `TestBorrowedSliceAcrossActorBoundaryRejectsUnlessCopied`
- `TestBorrowedActorSendRejectedUnlessCopied`
- `validateActorBoundaryPayloadExpr`

Boundary:

Borrowed views are rejected at typed actor boundaries unless the expression
explicitly uses `.copy()` or an owned-region slice moves with its owner.

### Owned region move

Status: `implemented_narrow`

Evidence:

- `TestActorsTypedMessagesAllowIslandTransferCheckAndLower`
- `TestActorsTypedMessagesOwnedRegionSliceMoveBuildAndRun`
- `TestOwnedRegionMessageMovesZeroCopyAndBorrowedPayloadRequiresCopy`

Boundary:

Local typed actor payloads can move an island owner and associated
region-backed slice without copying bytes. Distributed zero-copy is not
claimed.

### Sender loses access after move

Status: `implemented_narrow`

Evidence:

- `TestActorsTypedMessagesIslandTransferConsumesSource`
- `TestActorsTypedMessagesOwnedRegionSliceMoveConsumesSenderSlice`
- `TestOwnedRegionMustMoveAndSenderUseAfterMoveRejects`

Boundary:

Sender use-after-move remains a checker diagnostic, not a full race-safety
proof.

### Receiver owns moved region

Status: `implemented_narrow`

Evidence:

- `TestOwnedRegionMessageMovesZeroCopyAndBorrowedPayloadRequiresCopy`
- `TestActorsTypedMessagesOwnedRegionSliceMoveBuildAndRun`

Boundary:

Receiver ownership evidence is local scheduler-model plus current linux-x64
typed mailbox execution.

### Explicit copy fallback

Status: `implemented_narrow`

Evidence:

- `TestBorrowedActorSendRejectedUnlessCopied`
- `compiler/internal/buildreports/actor_transfer.go::actorTransferRowForPayload`
- `TestOwnedRegionMessageMovesZeroCopyAndBorrowedPayloadRequiresCopy`

Boundary:

Copy fallback is explicit and report-visible; no hidden copy-elision promotion
is claimed.

### Unsafe send contract

Status: `implemented_narrow`

Evidence:

- `TestUnsafePointerRequiresExplicitUnsafeSendContract`
- `validateTypedActorMessageType`
- `TestPlan250SafetyRuntimeMatrix`

Boundary:

Safe typed actor messages still reject pointer payloads. The unsafe-send
contract is internal checker-model evidence only.

### Semantics transfer checker

Status: `implemented_narrow`

Evidence:

- `checkTypedActorCallWithEffects`
- `validateActorBoundaryPayloadExpr`
- `consumeTypedActorTransferPayloads`

Boundary:

Source-level semantics consume moved payloads and reject borrowed escapes
conservatively.

### PLIR moved facts

Status: `implemented_narrow`

Evidence:

- `recordActorSendCall`
- `TestFromCheckedProgramRecordsTypedActorMovedFacts`
- `TestVerifyProgramRejectsFakeActorMovedFactClaims`

Boundary:

Direct checked `core.send_typed` enum constructor payloads now emit
`OpActorSend` and `FactMoved` rows for local moved island or region-backed
slice values.

### Runtime mailbox representation

Status: `implemented_narrow`

Evidence:

- `TypedMailbox`
- `TestTypedMailboxPreservesCapacityBackpressureAndOwnershipMetadata`
- `TestOwnedRegionMessageMovesZeroCopyAndBorrowedPayloadRequiresCopy`

Boundary:

Runtime mailbox evidence remains bounded local model/report evidence.

### Actor transfer report

Status: `implemented_narrow`

Evidence:

- `compiler/internal/buildreports/actor_transfer.go::BuildActorTransferReport`
- `compiler/internal/buildreports/actor_transfer.go::actorTransferRowForPayload`
- `TestActorsTypedMessagesOwnedRegionSliceMoveExplainReport`
- `TestActorsTypedMailboxExplainReportIncludesMetadataAndCopyMove`

Boundary:

Reports are evidence only and do not change safe semantics or runtime
behavior.

### Stress diagnostics

Status: `implemented_narrow`

Evidence:

- `actor_task_ownership_test.go`
- `actor_task_stress_test.go`
- typed actor consumed-source tests

Boundary:

Stress coverage is bounded compiler and runtime smoke evidence, not a full
cross-thread race proof.

## Validator Guards

`ValidateTypedActorOwnershipTransferCoverage()` rejects:

- distributed zero-copy claims;
- runtime-behavior-change claims;
- missing P18.1 rows, required facts, evidence, or boundaries;
- PLIR moved-fact rows that omit `FactMoved`, `OpActorSend`, or
  `core.send_typed`;
- missing use-after-move stress diagnostics;
- missing distributed zero-copy and runtime-behavior non-claims.

`compiler/internal/plir.VerifyFunction()` now rejects fake moved facts that
lack value/source/reason evidence or try to mark borrowed values as moved.

## Non-Claims

- Distributed pointer or region zero-copy is not claimed.
- P18.1 does not change actor runtime behavior.
- Safe typed actor raw pointer payloads remain rejected.
- Full production actor runtime remains governed by the P18.0 boundary audit.
