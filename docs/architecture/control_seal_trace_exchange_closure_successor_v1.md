# Control-seal trace-exchange closure successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v70.json`
- SHA-256: `c3519ffa21feceb83f85d48c88d1770deb0fd498fa24b359ce6d9bfc82c08b68`

## Observed contradiction

V70 C4 requires fd 4 to authenticate an exact provider kernel credential and
executable identity. Linux `SO_PEERCRED` authenticates only pid, uid and gid.
The C4 boundary supplies no provider executable, launch receipt, pidfd-to-image
binding, signature or exact identity preimage. The controller cannot derive an
executable digest from a Unix socket without an undeclared path or provider.

C4 also sends two 128-byte pidfd requests before it receives the two trace
receipts, but L2 and the raw TRACE object preserve only the 1,024 response
bytes. The V3 validator does not receive fd 4. It therefore cannot replay the
request-before-response relation, the pidfd identity joins, the peer kernel
credential or the channel instance. Accepting a controller assertion or
treating a receipt self-hash as channel authentication would be false evidence.

## C5 endpoint identity

`docs/contracts/release/control-seal-capture-contract.v5.schema.json` preserves
protocol ABI 3 and every C4 descriptor number. It removes only the unsupported
provider-executable claim. The declared fd 4 capability is authenticated by
the kernel-observed endpoint instance:

```text
TraceAuthorityEndpointIdentityV1 = SHA256(
  "tetra.control-seal.trace-authority-endpoint.v1\0" ||
  u32le(peer_pid) || u32le(peer_uid) || u32le(peer_gid) || u32le(0) ||
  u64le(SO_COOKIE)
)
```

The controller requires `AF_UNIX`, `SOCK_SEQPACKET`, `SO_PASSCRED=1`, one
nonzero `SO_COOKIE`, one nonzero `SO_PEERCRED.pid`, and equality with the C5
`trace_authority_identity_sha256`. This identity proves the exact channel
endpoint capability. It does not claim a provider executable, signature,
human identity or publication authority.

The two request roles are candidate 5 and worker 6. Their sequences are zero
and one. Each exact request digest is:

```text
SHA256("tetra.control-seal.trace-request.v1\0" || exact_request_128)
```

The ordered pair digest is:

```text
SHA256(
  "tetra.control-seal.trace-request-pair.v1\0" ||
  candidate_request_128 || worker_request_128
)
```

Each request carries exactly one pidfd and one kernel credential. Each response
carries no right and exactly one kernel credential. All four receives use
`MSG_CMSG_CLOEXEC` and reject truncation. The two request credentials equal
the controller credential. The two response credentials equal the endpoint
`SO_PEERCRED` value. L3 preserves all four observed credential triples and
all four ancillary counts.

For each response, receipt bytes 32..63 equal the request attempt binding and
receipt bytes 160..191 equal the request pidfd identity. Candidate request and
response complete before the worker request is sent. No request, response,
right, credential or retry is omitted, duplicated or reordered.

## L3 replayable trace exchange

`docs/contracts/release/control-seal-evidence-launch-receipt.v3.schema.json`
retains every L2 field and adds the exact endpoint and exchange facts. It
contains both 128-byte requests as lowercase hex, their individual and pair
digests, the two response digests and pair digest, the peer pid/uid/gid and
socket cookie, the C5 endpoint identity, four monotonic send/receive times, the
zero retry count, four credential observations, exact ancillary counts and one
exchange root.

The exchange root is:

```text
SHA256(
  "tetra.control-seal.trace-exchange.v1\0" ||
  capture_contract_sha256 || trace_authority_identity_sha256 ||
  u32le(peer_pid) || u32le(peer_uid) || u32le(peer_gid) || u32le(0) ||
  u64le(socket_cookie) ||
  u32le(candidate_request_credential_pid) ||
  u32le(candidate_request_credential_uid) ||
  u32le(candidate_request_credential_gid) || u32le(0) ||
  u32le(candidate_response_credential_pid) ||
  u32le(candidate_response_credential_uid) ||
  u32le(candidate_response_credential_gid) || u32le(0) ||
  u32le(worker_request_credential_pid) ||
  u32le(worker_request_credential_uid) ||
  u32le(worker_request_credential_gid) || u32le(0) ||
  u32le(worker_response_credential_pid) ||
  u32le(worker_response_credential_uid) ||
  u32le(worker_response_credential_gid) || u32le(0) ||
  candidate_request_sha256 || worker_request_sha256 ||
  trace_request_pair_sha256 ||
  candidate_response_sha256 || worker_response_sha256 ||
  trace_receipt_pair_sha256 ||
  u64le(candidate_request_sent_ns) ||
  u64le(candidate_response_received_ns) ||
  u64le(worker_request_sent_ns) ||
  u64le(worker_response_received_ns)
)
```

All four times are nonzero. Their exact order is candidate request, candidate
response, worker request, worker response. The last time is not later than the
existing L3 capture deadline. L3 is canonical JSON and remains inside the
existing bounded raw-bundle L slot. The TRACE object remains the exact ordered
1,024-byte response pair, so the raw bundle size, row count and offsets do not
change.

The independent validator receives Y2, C5 and the V70 static closure. It parses
L3 from the raw bundle, reconstructs both request records and every digest
preimage, validates each request-to-response equality and recomputes the
endpoint and exchange roots. It does not need the live socket, a producer
verdict, a repository path or a provider executable claim.

The active chain is `C5->L3->S3->X3->Y2->V3`. S3, X3, Y2 and V3 keep their
schema versions because they bind the exact capture-contract and launch-receipt
digests and do not reinterpret their bytes. C4 and L2 remain immutable
historical authority.

## Negative contract

Reject a regular file, stream socket, disabled `SO_PASSCRED`, zero or changed
socket cookie, zero or mismatched peer pid, endpoint digest mismatch, missing
request, wrong 128-byte request, role or sequence drift, missing pidfd right,
wrong request credential, response before its request, response without the
exact provider credential, attempt or pidfd-identity mismatch, extra right or
credential, duplicate packet, reordered pair or retry. Reject L2, an L3 with
an omitted request, a transcript assembled after the fact without exact
monotonic order, a changed exchange preimage, or a validator that trusts the
producer instead of replaying L3.

## Invalidation and continuation

The repair source is `V1-042S#implementation`. V71 invalidates exactly that
phase and its transitive phase descendants. It preserves completed work outside
that closure and the immutable V70 predecessor. The next canonical phase
remains `V1-042S#implementation`.
