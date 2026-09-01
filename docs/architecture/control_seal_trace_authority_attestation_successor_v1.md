# Control-seal trace-authority attestation successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v71.json`
- SHA-256: `a01c1ffd657c34e1dbbbc7f67184055154745ecb91f64e61b88dc55a756c5ccd`

## Observed contradiction

V71 C5 authenticates a Unix socket endpoint with public kernel credentials and
a socket cookie. L3 then stores controller-authored requests, responses,
credentials, ancillary counts and times. Every L3 root is an unkeyed SHA-256.
The 512-byte trace receipt also has only an unkeyed self digest.

The independent validator receives no fd 4 and no authenticated provider
statement. A controller can therefore construct every C5 request, every L3
field and both receipt self digests without communicating with the fd 4 peer.
Recomputing those public preimages proves byte consistency only. It cannot
distinguish the constructed transcript from a transcript observed by the trace
authority. This violates the V71 requirement that the validator not trust the
controller.

## C6 trace-authority key and endpoint

`docs/contracts/release/control-seal-capture-contract.v6.schema.json` keeps
protocol ABI 3 and every descriptor number. It adds one contract-bound Ed25519
public key and its key identifier:

```text
TraceAuthorityKeyIDV1 = SHA256(
  "tetra.control-seal.trace-authority-key.v1\0" ||
  ed25519_public_key_32
)
```

The C6 endpoint identity is:

```text
TraceAuthorityEndpointIdentityV2 = SHA256(
  "tetra.control-seal.trace-authority-endpoint.v2\0" ||
  trace_authority_key_id_sha256 ||
  u32le(peer_pid) || u32le(peer_uid) || u32le(peer_gid) || u32le(0) ||
  u64le(SO_COOKIE)
)
```

The controller still requires `AF_UNIX`, `SOCK_SEQPACKET`,
`SO_PASSCRED=1`, one nonzero `SO_COOKIE`, one nonzero `SO_PEERCRED.pid`
and equality with the C6 endpoint identity. The public key, not a pathname or
an inferred executable, is the contract authority for the offline transcript.

## Finalize request

Candidate request and response complete before worker request. Worker request
and response complete before finalization. C6 keeps the two exact 128-byte
pidfd requests and two exact 512-byte trace receipts from C5. The controller
then sends one exact 256-byte `TetraTraceExchangeFinalizeV1` with no right and
one kernel credential:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | ASCII `T4CSTFN1` |
| 8 | 4 | ABI, 1 |
| 12 | 4 | bytes, 256 |
| 16 | 32 | capture-contract SHA-256 |
| 48 | 32 | C5 exchange SHA-256 |
| 80 | 32 | C6 endpoint identity |
| 112 | 8 | candidate request sent monotonic ns |
| 120 | 8 | candidate response received monotonic ns |
| 128 | 8 | worker request sent monotonic ns |
| 136 | 8 | worker response received monotonic ns |
| 144 | 16 | candidate response credential pid, uid, gid, zero |
| 160 | 16 | worker response credential pid, uid, gid, zero |
| 176 | 32 | candidate response SHA-256 |
| 208 | 32 | worker response SHA-256 |
| 240 | 16 | zero |

Its digest is:

```text
SHA256("tetra.control-seal.trace-finalize.v1\0" || exact_finalize_256)
```

The trace authority rejects a changed contract, endpoint, exchange root,
response digest, credential, time order, ancillary shape or request
credential. It does not accept a retry.

## Signed authority attestation

After it receives and validates the finalize request, the trace authority sends
one exact 512-byte `TetraTraceAuthorityAttestationV1`. It carries no right and
one kernel credential:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | ASCII `T4CSTRACEAUTHV1` plus NUL |
| 16 | 4 | bytes, 512 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | flags, 31 |
| 28 | 4 | pidfd request count, 2 |
| 32 | 32 | capture-contract SHA-256 |
| 64 | 32 | C6 endpoint identity |
| 96 | 32 | trace-authority key identifier |
| 128 | 32 | request-pair SHA-256 |
| 160 | 32 | response-pair SHA-256 |
| 192 | 32 | exchange SHA-256 |
| 224 | 32 | finalize-request SHA-256 |
| 256 | 32 | candidate request SHA-256 |
| 288 | 32 | worker request SHA-256 |
| 320 | 32 | candidate response SHA-256 |
| 352 | 32 | worker response SHA-256 |
| 384 | 16 | provider-observed candidate request pid, uid, gid, cmsg count |
| 400 | 16 | provider-observed worker request pid, uid, gid, cmsg count |
| 416 | 8 | provider candidate request received monotonic ns |
| 424 | 8 | provider candidate response sent monotonic ns |
| 432 | 8 | provider worker request received monotonic ns |
| 440 | 8 | provider worker response sent monotonic ns |
| 448 | 64 | Ed25519 signature |

The exact flags value 31 signs five provider assertions:

- bit 0: candidate request right, credential and receive flags are exact;
- bit 1: worker request right, credential and receive flags are exact;
- bit 2: finalize has zero rights, the same controller credential and exact
  receive flags;
- bit 3: both responses were sent before the bound finalize was accepted;
- bit 4: retry count is zero and provider monotonic order is exact.

The signature is:

```text
Ed25519.Sign(
  trace_authority_private_key,
  "tetra.control-seal.trace-authority-attestation.v1\0" ||
  attestation_bytes_0_through_447
)
```

The signature binds both exact requests, both exact responses, the
controller-observed exchange root, the finalize record, the provider-observed
request credentials and the provider monotonic order. The contract-bound
public key lets the independent validator distinguish a provider-produced
transcript from controller-authored bytes.

## L4 replay

`docs/contracts/release/control-seal-evidence-launch-receipt.v4.schema.json`
retains every L3 field. It adds the public key and key identifier, exact
finalize bytes and digest, finalize credential and send time, exact attestation
bytes and digest, the duplicated signature, provider times, attestation packet
credential and ancillary facts, the six-packet order and an attested exchange
root:

```text
SHA256(
  "tetra.control-seal.trace-attested-exchange.v1\0" ||
  trace_exchange_sha256 ||
  trace_finalize_request_sha256 ||
  trace_authority_attestation_sha256
)
```

The validator parses L4 from Y2. It reconstructs both 128-byte requests and the
256-byte finalize request. It validates both 512-byte trace receipts and the
512-byte authority attestation. It recomputes the C6 key identifier, endpoint,
all request and response digests, the exchange root, the finalize digest, the
attestation digest and the attested exchange root. It verifies the Ed25519
signature with the exact C6 public key. It requires every duplicated field to
equal its binary record. It does not use fd 4, a pathname, a producer verdict
or a controller assertion as authenticity.

The active chain is `C6->L4->S3->X3->Y2->V3`. S3, X3, Y2 and V3 keep their
schema versions because they bind the exact capture-contract and launch-receipt
digests and do not reinterpret their bytes. C5 and L3 remain immutable
historical authority.

## Negative contract

Reject a missing, zero, changed or noncanonical public key; a key-identifier or
endpoint mismatch; an omitted, duplicated, reordered or retried packet; a
finalize request sent before both responses; a right on the finalize or
attestation packet; a missing or changed kernel credential; a changed request,
response, time, ancillary count, exchange root or finalize digest; an
attestation issued before finalization; a signature with the wrong key,
domain, preimage or byte range; a duplicated JSON signature that differs from
bytes 448 through 511; L3; and any validator that accepts unkeyed transcript
consistency as provider authentication.

## Invalidation and continuation

The repair source is `V1-042S#implementation`. V72 invalidates exactly that
phase and its transitive phase descendants. It preserves completed work outside
that closure and the immutable V71 predecessor. The next canonical phase
remains `V1-042S#implementation`.
