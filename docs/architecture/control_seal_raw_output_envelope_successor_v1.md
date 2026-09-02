# Control-seal raw-output envelope successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v72.json`
- SHA-256: `3154f994ab91dd073c0cc34f00a70cae632bf76aa1ef3fa3bed69ee93332e0f1`

## Observed contradiction

V72 C6 gives the producer one output descriptor, fd 18. It gives the
independent validator one raw-evidence input descriptor, fd 3. C6 declares an
exact 3,510,272-byte, 14-object raw bundle, but it does not declare the byte
format on either descriptor.

The governing control-seal decision keeps Y2 separate from that bundle. Y2
authenticates the sealed bundle. V3 evaluates Y2 afterward. The validator must
therefore receive both the exact raw bundle and the distinct canonical Y2
receipt. One descriptor cannot identify both objects without an exact
envelope, a second descriptor, or a path. V72 declares none of these. A product
implementation would have to invent a format or a hidden fallback. Both are
forbidden.

## C7 output boundary

`docs/contracts/release/control-seal-capture-contract.v7.schema.json` retains
the complete C6 trace-authority protocol and the immutable L4 receipt. It adds
one `ControlSealRawEvidenceOutputEnvelopeV1` and changes only the producer and
validator executable names to v7.

The producer creates one new sealable regular file on fd 18. It writes exactly
3,579,904 bytes, verifies the size, seals it with `F_SEAL_GROW`,
`F_SEAL_SHRINK`, `F_SEAL_WRITE` and `F_SEAL_SEAL`, and reads the exact seal set
back. The handoff rebinds that same sealed object read-only as validator fd 3.
No pathname, second output, inferred archive, trailing byte, or writable
validator input is permitted.

The fixed component layout is:

| Offset | Bytes | Component |
| ---: | ---: | --- |
| 0 | 4,096 | envelope header |
| 4,096 | 3,510,272 | exact C6 raw bundle |
| 3,514,368 | 65,536 | canonical Y2 slot |

The total is exactly 3,579,904 bytes. The Y2 slot begins with one canonical
UTF-8 JSON value for `tetra.v1.control-seal-raw-evidence-receipt.v2`. The
header gives its logical byte count. That count is in the inclusive range 1
through 65,536. Every byte after the logical Y2 value through the end of its
slot is zero.

## Header layout

The 4,096-byte header is exact:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | ASCII `T4CSOUT1` |
| 8 | 4 | ABI, 1 |
| 12 | 4 | header bytes, 4,096 |
| 16 | 8 | total bytes, 3,579,904 |
| 24 | 8 | raw-bundle offset, 4,096 |
| 32 | 8 | raw-bundle bytes, 3,510,272 |
| 40 | 8 | Y2 offset, 3,514,368 |
| 48 | 8 | Y2 slot bytes, 65,536 |
| 56 | 8 | Y2 logical bytes |
| 64 | 32 | C7 capture-contract SHA-256 |
| 96 | 32 | raw-bundle SHA-256 |
| 128 | 32 | logical Y2 SHA-256 |
| 160 | 32 | output-envelope root SHA-256 |
| 192 | 3,904 | zero |

All integers are little-endian. The raw-bundle digest is SHA-256 of the exact
3,510,272 raw-bundle bytes. The Y2 digest is SHA-256 of only the declared
canonical logical Y2 bytes.

The output root is:

```text
SHA256(
  "tetra.control-seal.raw-output-envelope.v1\0" ||
  header_bytes[0:160] ||
  u8[32](0) ||
  header_bytes[192:4096] ||
  raw_bundle_bytes[0:3510272] ||
  y2_slot_bytes[0:65536]
)
```

The root field is zero only for this preimage. The stored field contains the
result. The preimage covers the complete fixed payload, including every zero
header byte and every zero Y2-tail byte.

## Independent validation

The validator requires one sealed, read-only, exact-size regular file on fd 3.
It validates the header, fixed offsets, component sizes, C7 digest, seal set,
reserved bytes, Y2 length and zero tail. It recomputes both component digests
and the output root. It then validates the 14-object raw bundle and canonical
Y2 under their existing schemas and proof contracts. It does not use a path,
producer verdict, inferred format, second input, or compatibility fallback.

The active chain is `C7->L4->S3->X3->Y2->V3`. L4 remains at v4 because C7 does
not change the retained bootstrap-capability table, delegated-proc-fd table,
trace record, or L4 field meaning. L4 continues to reference the immutable C6
definitions, and C7 requires byte-identical copies of those definitions.

## Negative contract

Reject a missing, short, long, sparse, unsealed or writable envelope; changed
magic, ABI, size, offset, length, C7 digest, component digest or root; overlap,
gap, second output or pathname; noncanonical Y2; a zero or oversized Y2 logical
length; a nonzero header reservation or Y2 tail; a root computed without the
zero-normalized root field or full fixed payload; and any validator that infers
an undeclared container layout.

## Invalidation and continuation

The repair source is `V1-042S#implementation`. V73 invalidates exactly that
phase and its transitive phase descendants. It preserves completed work outside
that closure and immutable V72. The next canonical phase remains
`V1-042S#implementation`.
