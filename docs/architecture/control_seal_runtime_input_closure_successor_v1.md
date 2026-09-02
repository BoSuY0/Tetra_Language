# Control-seal runtime-input closure successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v69.json`
- SHA-256: `853439bde51d2c30702e3c4fdb7d5f8305fdf8324e5d8d1c83a6ce2b14c58804`

## Observed contradiction

The ABI-3 records and lifecycle remain valid, but the C3 process boundary
cannot execute or independently verify that lifecycle.

The exact C3 producer receives only the contract, a pre-existing trace-receipt
pair, and one output descriptor. It receives no candidate, worker, or
controller executable. It also receives no policy template, call-site
manifest, compiler receipt, 32-object bundle, resolved C5/C6/C7 policies,
final seccomp receipt, runtime-trust manifest, or link evidence.

This is not only an omitted implementation detail. The controller must launch
the candidate and worker before an external authority can sample their pidfds
and produce their two identity-specific trace receipts. A receipt pair cannot
both predate those launches and bind those launched processes. C3 declares no
interactive trace-authority channel or inherited child/image closure that can
close this causal gap.

The exact V3 validator receives only Y2 and its output descriptor. Y2 has the
fixed fourteen-object raw bundle and intentionally omits the final executables,
RTM inputs, compiler lineage, object bundle, call-site manifest, and resolved
policies. The validator therefore cannot independently replay the inputs that
V3 requires.

The checked-in call-site manifest confirms a second gap. Candidate, worker,
and controller all name one testdata ELF. Its `_start` exits immediately. It is
a real compiler-resolution fixture, but it is not any of the three capture
roles and cannot authorize their runtime syscall instruction pointers.

Inferring repository paths, embedding an undeclared provider, accepting the
fixture as a live role, or restamping the missing inputs would violate the
active negative contract. C3 remains immutable historical evidence and is not
translated.

## C4 descriptor-only repair

`docs/contracts/release/control-seal-capture-contract.v4.schema.json` keeps
protocol ABI 3 and the C3 record layouts. It replaces only the impossible
process boundary.

The producer receives these exact descriptors:

| FD | Role |
| ---: | --- |
| 3 | canonical C4 contract |
| 4 | authenticated bidirectional trace-authority seqpacket |
| 5..7 | exact candidate, worker, and controller ELFs |
| 8 | canonical policy template |
| 9 | canonical call-site manifest |
| 10 | pinned-kernel compiler receipt |
| 11 | sealed canonical 32-object seccomp bundle |
| 12..14 | exact candidate, worker, and controller resolved policies |
| 15 | independently validated final seccomp receipt |
| 16 | exact RTM manifest |
| 17 | exact RTM link evidence |
| 18 | new bounded raw-evidence output |

Every static input has a C4 digest field. The controller rereads and hashes all
inputs, proves one coherent final-ELF set and seccomp lineage, and validates the
RTM binding before it launches a child. It passes each child only its immutable
image closure and distinct fd3 channel. No static input descriptor becomes a
child-visible evidence capability.

Fd 4 carries two exact 128-byte requests in candidate/worker order. Each
request carries one pidfd through `SCM_RIGHTS` and one kernel credential. The
contract-bound external authority returns two exact 512-byte
`TetraTraceReceiptV1` records in the same order, with no rights and one kernel
credential. This makes the launch-before-sample relation explicit without a
path, retry, hidden service, or pre-authored receipt.

The independent validator receives Y2 plus the same static input closure on
fds 4..17 and writes only fd 18. It can therefore replay C4, TRACE, L2, M, S3,
E, X3, Y2, all three executables, RTM/link evidence, compiler/object lineage,
the call-site manifest, all three resolved policies, and the final receipt.
It does not see the producer verdict and cannot use a repository path.

The active chain is `C4->L2->S3->X3->Y2->V3`. L2, S3, X3, Y2, and V3 keep
their current schema versions because each already binds the capture-contract
digest and protocol ABI 3. C4 changes the contract identity, so every
descendant is fresh by construction.

## Acceptance-runtime boundary

The checked-in call-site ELF can prove deterministic assembly, exact symbol
resolution, BPF compilation, kernel installation, and negative campaigns. It
is an acceptance-runtime fixture only until its candidate, worker, and
controller entry paths implement the complete live protocol. Its policies and
receipt are not application release evidence.

V1-042S must implement the C4 descriptor boundary and the complete live role
mechanics. A later same-commit application evidence phase must supply the
actual final application/worker/controller ELFs and regenerate the call-site
manifest and C5/C6/C7 policies. It cannot reuse acceptance-runtime instruction
pointers.

## Negative contract

Reject a missing, duplicated, reordered, aliased, writable, changed, oversized,
or digest-mismatched descriptor. Reject a regular file in place of fd 4, a
trace response without the exact provider credential, a response before its
pidfd request, an extra right or response, and any retry. Reject an ELF,
manifest, object bundle, policy, final receipt, RTM input, or link input that
belongs to another generation. Reject a validator that omits any static input,
uses the producer verdict, opens a path, or treats Y2 as if it contained an
omitted dependency. Reject the acceptance-runtime fixture as final application
capture evidence.

## Invalidation and continuation

The repair source is `V1-042S#implementation`. V70 invalidates exactly that
phase and its transitive phase descendants. It preserves completed work outside
that closure and the immutable V69 predecessor. The next canonical phase
remains `V1-042S#implementation`.
