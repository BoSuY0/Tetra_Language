# Independent Unicode batch expectations: source draft

The Unicode 17 lock provides independent corpus **bytes**, but it does
not define the Tetra-native batches, exact frame encoding or rejection
oracle. The frozen checker and Go tests describe a reproducible recipe.
They are not an independent reviewed implementation of that recipe.
This draft specifies what to pin before producing admissible
[SWO-83 expectations](test_unicode_receipt_reconciliation.md).
Nothing here approves a roster, observes a run, or is a reader input.

## Inputs available now

[The text semantic input lock](../contracts/surface/text-semantic-input-lock.v1.json)
names the official Unicode 17 raw BidiCharacterTest and LineBreakTest
bytes and the separate LineBreak property table. Its Git object is
`7c78e60d47778d4a56db9d4811d887ce5c768fea` at both the historical
SWO-57 approved source and SWO-75. It pins these raw sources:

- `BidiCharacterTest.txt`, 6,880,771 bytes,
  `a3e6e905ab5afbe318a96df5401d0372a04cd73ef139ab5e3cf0ae241c255488`.
- `auxiliary/LineBreakTest.txt`, 3,166,819 bytes,
  `e69884e0dde6a8724873f885d68c52dc14518abf9ae4ca9e2283b8773db3b752`.
- `LineBreak.txt`, 263,180 bytes,
  `e6a18fa91f8f6a6f8e534b1d3f128c21ada45bfe152eb6b1bcc5e15fd8ac92e6`.

SWO-83 compares the **compressed** file identity, not the raw SHA above.
Under `tools/unicodegen/testdata/17.0.0/`, the Bidi gzip is 409,230 bytes
at Git object `28bbdf5492a2527bd6b3fcd18a85564ec4bb39e1` with SHA-256
`9dc3ac3d145e65988da136d6d29f261fe1856c0cde3b5cf9f73107f35d5dbb9a`.
The LineBreak gzip is 222,617 bytes at Git object
`84a43e69571a713c53066caf490139b3b2a5d7b7` with SHA-256
`45ee5e5f541bccd988ccf54c28d9ce8dee6442e54d10d4d715b8a1642a165c98`.
Both objects match historical SWO-57 and SWO-75. The compressed hashes
and the LineBreak property-table hash were checked. The full
uncompressed test-corpus hashes and row counts were not recomputed here.

[The Surface text oracle packer](../../tools/cmd/generate-surface-text-v1/main.go)
and [bundle validator](../../tools/cmd/validate-surface-text-inputs/main.go)
preserve or check bytes and require nonempty semantic text. Their
`validateConformanceSource` functions do not decode Bidi fields,
assign mandatory LineBreak boundaries, pack the checker protocol or
select rejection controls. The text lock is a normative input authority
for Surface semantics, not an approval for this native harness roster.
[SWO-57](../../tools/cmd/verify/nested_contract.go) also explicitly leaves
dynamic Unicode batches and other release gates unresolved.

## What the historical source implies

The [Go fixture decoder](../../compiler/tests/semantics/surface_text_unicode_fixture_test.go)
strips comments and blank lines and keeps data-row order. The
[Bidi and LineBreak packers][packers]
then define new semantics on top of the raw rows:

- Bidi uses the five official fields. The row stores little-endian
  16-bit UTF-8 length, scalar count and visual count, the two direction
  bytes, text, levels plus one (so removed `x` is zero), and visual indices.
- LineBreak stores little-endian 16-bit text length and scalar count,
  the UTF-8 text, and one byte per boundary including both ends. The
  corpus gives opportunity (`÷`) or no opportunity (`×`), not the checker
  byte distinguishing allowed from mandatory. The harness writes zero
  for prohibited, one for allowed, and two for terminal or an allowed
  interior break after one of seven hard-break scalars. Pinned
  `LineBreak.txt` agrees on those scalars (BK, CR, LF, NL); applying the
  end-of-row rule and this exact packing is still harness policy.

The [shared checker](../../compiler/tests/semantics/testdata/surface_text_unicode_runner.t4)
uses a 16-byte header: `B170` or `L170`, then zero-based first row,
row count and body byte count as little-endian 32-bit words. It rejects
an empty body or one above 262,144 bytes, and more than 4,096 rows.
A positive checker call expects empty stderr and native exit 42 with
`P` + the exact six lowercase hex digits for rows + `000000`.
Expected rejection is exit 1, empty stderr and
`F` + the exact hex row and nonzero check code. A generic nonzero or
a passing Go parent supplies neither. Checker templates and the
runtime/compiler input closure need their own revision and binary pins.

[The Go batch schedule](../../compiler/tests/semantics/surface_text_unicode_conformance_test.go)
is 4,096 rows per window, with inclusive `%05d-%05d` names. Assuming the
source counts and a whole-file selection, the arithmetic is:

| Subject | Source rows | Batch calls | Last inclusive window | Expected status |
| --- | ---: | ---: | --- | --- |
| BidiCharacter | 91,707 | 23 | `90112-91706` | `P00063b000000` |
| LineBreak | 19,338 | 5 | `16384-19337` | `P000b8a000000` |

The native Go hook observes calls, not groups. The source has four Bidi
and eight LineBreak rejection calls, in addition to the 28 batch calls.
SWO-57's ten Go rejection IDs include both `failure-status` groups;
they are not ten native calls. Both groups contain distinct
`inline-row-41` and `inline-row-255` invocations. Rejection frame and
status policy must explicitly bind:

| Subject | Control(s) | Source recipe and expected check |
| --- | --- | --- |
| Bidi | Inline 41 and 255 | Flip paragraph level in a 256-row prefix; row 41 or 255, check 1. |
| Bidi | `removed-scalar-level`, `visual-order` | Two-row calls: rows 41/255, checks 5/6. |
| LineBreak | Inline 41 and 255 | Flip the initial boundary in a 256-row prefix; check 2. |
| LineBreak | `terminal-boundary` | Replace the terminal boundary with allowed; row 0, check n+2. |
| LineBreak | `wrong-fixture` | Change the tag to B; row 0, check 0x1005. |
| LineBreak | `oversized`, `malformed-row` | Change body/row lengths; checks 0x1006/0x1001. |
| LineBreak | `truncated`, `trailing` | Remove a byte or append zero; checks 0x1007/0x1008. |

Here `n` is row zero's scalar count. The decoded row order, altered
bytes and first-failure rule matter; the names alone cannot supply
exact rejections. In particular the official corpus contains no
Tetra-private rejection checks. Review the positive body byte limits
and both checker-specific row limits as part of the independent codec.

[packers]: ../../compiler/tests/semantics/surface_text_unicode_conformance_runner_test.go

## Coverage and applicability

- Default or non-`1` exhaustive switch: the Go tests skip. That is not
  whole-file evidence and does not excuse a required still-unobserved case.
- Exhaustive switch `1`, both Bidi range fields empty: the whole-file
  request is eligible for this proposal on Linux x64. Every expected
  explicit call is separate. The harness runs rejection controls first
  and can stop after a failure; later absent calls stay not observed.
- Valid Bidi bounds: the standalone Bidi test takes a half-open range
  within the corpus (`0 <= start < end <= 91707`). A proper subset
  omits the whole-file Bidi rejection group. A nonempty configured
  range, even if it spans the entire corpus, is outside the SWO-75/83
  whole-file seam. The LineBreak harness does not consume Bidi bounds;
  the shared whole-file evidence scope still requires both fields empty.
- Invalid Bidi bounds or unsupported target are not a usable scope.
  An invalid standalone Bidi range fails its configuration, not the
  native conformance protocol. Do not convert this into corpus failure
  or pass.

Source arithmetic and a proposed window set are not dynamic runtime
discovery. Distinguish an expected but not observed row, an explicitly
inapplicable row with a separately reviewed reason, and an independently
bound failing terminal. Do not drop obligations based on candidate
subtests, flags, early exits, or output. None was observed for this task.

## Minimum independent manifest

A future draft generator can take separately selected corpus bytes
and a vetted decoder/encoder only after the reviewer fixes the policy
above. Its proposed bytes and digest cannot set approval. The
independent authority needs to bind at least these typed inputs:

| Record | Required input, not inferred from candidate output |
| --- | --- |
| Profile | Unicode version, protocol, Linux x64 scope and exact switches, coverage policy. |
| Sources | Raw and compressed fixture paths, sizes and SHA-256; property-table identity. |
| Codec | Reviewed decoder/encoder revision and digest; row order, bounds and packing rules. |
| Schedule | Subject, exact call IDs, row windows and coverage; explicit applicability rules. |
| Rejections | Case and call label, mutation or exact frame, expected row/check, exit 1. |
| Expectations | Per-call frame size/SHA-256, status, fixture and independent checker pins. |
| Approval | Reviewed manifest bytes and separate authority; a draft digest is only identity. |

At ingestion, compare the approved manifest and source pins to the
independently bound candidate, environment, target and attempt. A
different observer must bind actual receipt bytes; expected frame
hashes, fixture pins and checker build pins do not attest runtime.
This task does not supply the reviewed Tetra codec/policy, expanded
manifest or independent checker closure. Copying candidate test
functions into a proposer would make the
candidate select its own expectations, so no adapter was added.

## Tiny source check

A metadata-only check read the first official LineBreak data row
(`× 2757 × 2757 ÷`). Under the source recipe, its 29-byte single-row
positive illustration has final boundary byte 2. Flipping that byte to
1 is the source's `terminal-boundary` control; changing the header tag
to B is `wrong-fixture`. These are calculated byte vectors, not native
results or a one-row substitute for the first 4,096-row batch:

- Positive, `P000001000000`:
  `1c4f7d5367541bcc7ba6ce11145e6fb9f4c7d421abff043f1d9a4fadb6c2a2d2`.
- Terminal boundary, `F000000000004`:
  `fb970804ec3ed5ad03ed389d47f184a39a8f0565c21178d5af3859b8298da01f`.
- Wrong fixture, `F000000001005`:
  `d4124f0aeff852ee77587fb6fac8e2300a5fdb70a2f15ef68be9f261277d8f05`.

No checker or compiler ran. No frame list or profile was approved.
