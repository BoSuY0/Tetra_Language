# P45 — Framed publication-attempt identity

Status: `DECIDED`

## Decision ID

`P45-PUBLICATION-ATTEMPT-ID-PREIMAGE-V1`

## Problem

P39 D05 writes the attempt identity as a raw concatenation of channel, intent
digest, nonce and execution-generation identity. It does not define a domain,
lengths or fixed widths. Different field tuples could therefore share one byte
stream, and implementations could hash lower-hex text or raw digest bytes.

## Current observed state

- P39 defines two channels, RC and FINAL.
- Intent SHA-256 is already a 32-byte digest represented as lower hex in JSON.
- The nonce and execution-generation identity lacked an exact binary width.
- No production publisher task has run; this is an architecture-time closure.

## Hard constraints

1. Different typed field tuples must never share a preimage.
2. Go, Python and protected workflow implementations must hash identical bytes.
3. Nonce reuse and cross-generation reuse must reject before external access.
4. The identity must remain independent of mutable platform run IDs.
5. JSON and binary encodings must have one reversible mapping.

## Affected modules and contracts

- `PublicationAttemptV1` and terminal outcome receipts;
- GitHub dispatcher plan and identity;
- RC and final A7 observer/publisher task contracts;
- capability, legal-policy and repository-identity receipts;
- proof-engine vectors and publication negative fixtures.

## Alternatives and weighted decision matrix

Weights are correctness 30, security 20, machine verification 20, bounded
resources 10, maintainability 10, performance 5 and implementation cost 5.

| Alternative | C | S | V | B | M | P | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Retain raw text concatenation | 1 | 2 | 1 | 5 | 4 | 5 | 5 | 235 |
| Length-prefix variable text fields | 5 | 5 | 5 | 4 | 4 | 4 | 3 | 465 |
| Domain plus fixed typed fields | 5 | 5 | 5 | 5 | 5 | 5 | 4 | 495 |

## Selected design

All JSON inputs are validated before decoding. The binary preimage is:

```text
"tetra-publication-attempt-v1\0" ||
channel_u8 ||
intent_sha256_raw32 ||
intent_nonce_raw32 ||
execution_generation_id_raw32
```

Channel values are `RC=0` and `FINAL=1`. Intent digest, nonce and execution
generation are each exactly 64 lower-hex JSON bytes decoded to exactly 32 raw
bytes. The attempt ID is SHA-256 of the preimage and is serialized as 64
lower-hex bytes.

## Exact invariants

1. The domain string and terminal NUL are exact ASCII bytes.
2. Channel is one byte and has only values zero or one.
3. Each remaining field decodes to exactly 32 bytes.
4. Uppercase hex, odd length, zero-length and nonhex input reject.
5. Nonce is generated independently for every attempt.
6. One nonce cannot appear in two attempts within an execution generation.
7. RC and FINAL with otherwise equal fields produce different IDs.
8. Attempt identity never incorporates GitHub run ID, time or credentials.
9. Every dependent receipt repeats and verifies the exact attempt ID.
10. A retry creates a fresh nonce and new A/B task instances.

## Ownership and lifecycle

The preflight producer owns intent bytes and a cryptographic 256-bit nonce.
The scheduler owns execution-generation identity. The controller computes the
attempt ID before A7 observation. Observer, publisher, policy proxy and every
external receipt consume it read-only. A terminal attempt can never reopen.

## ABI and data layout

The preimage has 29 domain bytes including NUL, one channel byte and 96 digest
bytes. The exact total is 126 bytes. JSON uses lower-hex strings; binary hashing
uses decoded raw bytes. No length prefix is needed because every variable is
replaced by a fixed typed width.

## Failure behavior

Failure exposes no credential and performs no external mutation. Closed codes
are:

- `PUBLICATION_ATTEMPT_CHANNEL_INVALID`
- `PUBLICATION_ATTEMPT_FIELD_WIDTH`
- `PUBLICATION_ATTEMPT_HEX_INVALID`
- `PUBLICATION_ATTEMPT_NONCE_REUSE`
- `PUBLICATION_ATTEMPT_PREIMAGE_MISMATCH`
- `PUBLICATION_ATTEMPT_ID_MISMATCH`
- `PUBLICATION_ATTEMPT_CROSS_GENERATION`

## Concurrency and memory ordering

Intent, nonce and generation bytes are immutable before computation. The
controller release-publishes the attempt receipt only after all three fields
and the channel validate. Observer and publisher acquire-validate the receipt.
Concurrent attempts use distinct nonces and disjoint receipt roots.

## Resource limits

- preimage: exactly 126 bytes;
- decoded fields: exactly 96 bytes total;
- output: exactly 32 raw or 64 lower-hex bytes;
- nonce registry: bounded by live plus retained publication attempts.

## Migration path

1. Add the fixed-width fields to static and runtime schemas.
2. Add independent Go and Python preimage implementations.
3. Replace every unframed P39 formula in roadmap and decision ledger.
4. Add collision, width, channel and nonce-reuse fixtures.
5. Invalidate draft publication-attempt evidence.

## Compatibility boundary

P45 supersedes only P39 D05's unframed identity formula. Its state machine,
terminal nonauthorization behavior, A7 split and retry semantics remain
normative. No earlier draft attempt identity is publication evidence.

## Negative tests

- hash lower-hex text rather than raw bytes;
- omit the domain NUL;
- use a channel string or value two;
- truncate or extend any 32-byte field;
- use uppercase or nonhex JSON;
- reuse a nonce in the same or another channel;
- reuse an attempt ID in another execution generation;
- include mutable run ID or timestamp;
- reopen a terminal attempt with a new nonce;
- accept a dependent receipt with a mismatched attempt ID.

## Evidence gates

1. Go and Python emit identical preimage and digest vectors.
2. RC/FINAL separation and every one-bit mutation change the result.
3. Width, lexical and nonce-reuse negatives all reject.
4. Observer, publisher, dispatcher, repository and legal receipts are set-equal
   on the attempt ID.
5. No credential activation occurs before the same-attempt GO record.

## Rejected alternatives

Raw concatenation is ambiguous and leaves raw-versus-text hashing undefined.
Length-framed text is sound but larger and permits multiple lexical forms.
Fixed typed widths provide the smallest fully replayable preimage.

## Residual risks

A broken nonce source could repeat 32 bytes. The controller retains a bounded
nonce-use index and rejects repetition. A future non-SHA execution-generation
identifier requires a successor preimage version rather than implicit padding.

## Decision authority

`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

## Independent reviewer agent IDs

- `/root/execution_contract_architect/wk_exe_01_schema_review`
- `/root/execution_contract_architect`

These are internal swarm reviews, not human signatures.

## Source digests

- P39: `0a259068d49fe3972b8580f6d82c42948f04644ee294c6aa3309a39fbac762fa`
- P42 preflight is a direct workflow result input.

## Change-control rule

Changing domain, channel values, field width, raw-versus-text rule or nonce
uniqueness creates a new attempt-ID version and invalidates every dependent
publication receipt.
