# P41 — Cross-language JCS unsigned-64 encoding

Status: `DECIDED`

## Decision ID

`P41-JCS-UINT64-DECIMAL-STRING-V1`

## Problem

P39 places generation, round, byte-count and monotonic values in RFC 8785 JSON
objects without fixing their JSON representation. Go can decode an exact
`uint64`, while Python and common JSON/JCS paths can pass through binary64 and
lose precision above `2^53 - 1`. Engine equality would then be platform- and
parser-dependent.

## Current observed state

- P39 uses `round_u64` in capacity leases.
- P39 uses `plan_generation_u64` and `bytes_u64` in the V2 pointer.
- P39 uses monotonic and size fields in staged context and receipts.
- The three WK-EXE-01 schemas did not exist at the review boundary.
- The current validator has no uniform full-range unsigned-64 codec.

## Hard constraints

1. Go and Python must preserve every value from zero through `2^64 - 1`.
2. RFC 8785 canonical bytes must not depend on floating-point conversion.
3. Leading zeros, signs, exponent notation and whitespace are forbidden.
4. Bounds are checked before conversion, allocation or arithmetic.
5. Binary framing remains fixed-width big-endian where specified.

## Affected modules and contracts

- all three WK-EXE-01 JSON schemas;
- `AuthorityManifestV2` and `StagedValidationContextV2`;
- execution, attempt, result, capacity and staleness receipts;
- Go canonical encoding and receipt model packages;
- independent Python Engine B canonical encoding;
- mutation corpus and schema fixtures.

## Alternatives and weighted decision matrix

Weights are correctness 30, security 20, machine verification 20, bounded
resources 10, maintainability 10, performance 5 and implementation cost 5.

| Alternative | C | S | V | B | M | P | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Unbounded JSON number | 1 | 2 | 1 | 3 | 4 | 5 | 5 | 210 |
| JSON number capped at `2^53 - 1` | 4 | 4 | 4 | 5 | 4 | 5 | 4 | 415 |
| Canonical checked decimal string | 5 | 5 | 5 | 5 | 5 | 4 | 4 | 490 |

## Selected design

Every semantic unsigned-64 value in a JCS JSON authority or receipt is a JSON
string. Its lexical grammar is:

```text
0|[1-9][0-9]{0,19}
```

After lexical validation, the decoder performs checked decimal accumulation
and rejects values greater than `18446744073709551615`. It never parses through
floating point, signed integer fallback or implementation-native JSON number.

Field names retain the `_u64` suffix. Binary preimages encode the parsed value
as `u64be`. JCS treats the value as an ordinary JSON string, so both engines
canonicalize identical Unicode bytes.

## Exact invariants

1. Zero is encoded only as JSON string `"0"`.
2. A positive value begins with digits `1` through `9`.
3. The maximum lexical length is 20 ASCII bytes.
4. Parsed value is at most `18446744073709551615`.
5. JSON number tokens are schema-invalid for semantic unsigned-64 fields.
6. `+`, `-`, exponent, decimal point, whitespace and leading zero are invalid.
7. Decoding uses checked multiply-by-ten and add before state mutation.
8. Encoding emits the shortest base-ten form with no locale dependency.
9. Binary conversion occurs only after successful lexical and range checks.
10. A schema may impose a smaller semantic maximum without changing the codec.

## Ownership and lifecycle

The shared schema defines the lexical ABI. Engine A and Engine B implement
independent parsers and checked conversion. The seal verifier compares their
ordered results and exact canonical bytes but does not normalize a rejected
value. Receipts remain immutable after encoding.

## ABI and data layout

JSON representation is a quoted ASCII decimal string. Binary representation is
exactly eight bytes in network order. The conversion is bijective over the full
unsigned-64 domain.

## Failure behavior

Invalid input fails before allocation or state change. Closed codes are:

- `JCS_U64_TYPE_INVALID`
- `JCS_U64_LEXICAL_INVALID`
- `JCS_U64_LEADING_ZERO`
- `JCS_U64_OVERFLOW`
- `JCS_U64_BINARY_WIDTH_MISMATCH`
- `JCS_U64_ENGINE_DIVERGENCE`

## Concurrency and memory ordering

Encoding and decoding are pure operations over immutable bytes. A parsed value
is published to a receipt only after validation completes. No partial parse or
overflowed accumulator becomes visible.

## Resource limits

- lexical bytes: at most 20;
- accumulator width: exactly 64 bits with checked operations;
- temporary allocation: at most 20 bytes plus fixed parser state;
- binary output: exactly eight bytes.

## Migration path

1. Add one closed `$defs.semantic_u64` schema definition to each schema family.
2. Convert every P39 semantic unsigned-64 field to that definition.
3. Add Go and independent Python positive boundary vectors.
4. Add all lexical, type and overflow negatives.
5. Reject prior numeric encodings rather than coercing them.
6. Render only after both engines produce byte-identical vectors.

## Compatibility boundary

This decision clarifies every P39 `*_u64` field in JCS JSON. Existing numeric
draft bytes are not compatible evidence. Binary `u64be` formats remain
unchanged. Fields whose schemas intentionally use a smaller integer domain may
still use JSON number only when they are not semantic unsigned-64 fields and
their exact safe bound is explicit.

## Negative tests

- JSON number `0` instead of string `"0"`;
- empty string, whitespace or non-ASCII digit;
- `+1`, `-1`, `01`, `1.0`, `1e3`;
- `18446744073709551616`;
- 21 digits even when numerically prefixed by zeros;
- Go acceptance with Python rejection or the inverse;
- binary output shorter or longer than eight bytes;
- unchecked wrap during decimal accumulation.

## Evidence gates

1. Boundary vectors cover zero, one, `2^53 - 1`, `2^53`, `2^63`,
   `2^64 - 2` and `2^64 - 1`.
2. Go and Python emit identical JCS and binary bytes.
3. Every negative vector rejects with the same closed category.
4. Schema, model and runtime field inventories are set-equal.
5. No semantic unsigned-64 field remains a JSON number.

## Rejected alternatives

Full-range JSON numbers are not portable across JCS implementations. A
`2^53 - 1` cap is safe but silently narrows generation, byte-count and
monotonic contracts. Decimal strings retain the complete domain with a small,
fully testable codec.

## Residual risks

A future schema author could add a new `_u64` field without the shared schema
reference. The schema inventory test must reject that drift. Human readers may
expect a JSON number; field suffixes and schema descriptions make the string
ABI explicit.

## Decision authority

`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

## Independent reviewer agent IDs

- `/root/workflow_kernel_preflight`
- `/root/execution_contract_architect`

These are internal swarm reviews, not human signatures.

## Source digests

- P39: `0a259068d49fe3972b8580f6d82c42948f04644ee294c6aa3309a39fbac762fa`
- pre-migration validator:
  `a4d58de15d4601764b5e126c3a7f0ab76daf5cea822538869a8c24f104a00243`

## Change-control rule

Changing the lexical grammar, maximum, JSON type, binary width or byte order
creates a successor ABI version and invalidates every affected plan and runtime
receipt. Coercion is forbidden.
