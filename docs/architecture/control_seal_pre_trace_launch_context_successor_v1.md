# Control-seal pre-trace launch-context successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v74.json`
- SHA-256: `a22cc70f870259426fdf11119aa4d0b701d512d32ba9872178820120719bd256`

## Observed contradiction

V74 C8 launches the candidate and worker with an immutable image and one
distinct fd 3 channel. The environment is empty and each target receives only
its role name in `argv[0]`. The controller then waits for each target to send
`TetraTraceHelloV1`.

The Hello record must contain the exact nonzero C8 attempt binding. The child
cannot read C8, and V74 defines no packet, descriptor, argument, environment
row, image field, or deterministic preimage that gives the attempt to the
child. The candidate later has the same problem for the execution generation,
controller identity, capture-contract digest, receipt-sink policy digest, and
CaptureReady callsite digest required by `CaptureReadyV1`. An embedded value,
path lookup, undeclared argument, hidden provider, or zero placeholder would
violate the C8 child-input and execution-identity boundaries.

V74 also names one `final_elf_set_sha256` in the manifest, all three resolved
policies, the compiler receipt, and the final receipt. It does not define the
byte preimage for the ordered candidate, worker, and controller images. The
acceptance projector happens to hash one fixture ELF once. That projector
behavior cannot authorize a one-image rule or a distinct three-image set, and
an independent validator cannot replay an opaque asserted digest.

## C9 pre-trace launch context

`docs/contracts/release/control-seal-capture-contract.v9.schema.json` retains
protocol ABI 3, every C8 descriptor number, the output envelope, and the C8
execution-identity closure. It changes the executable names to v9 and adds
these required fields:

- `controller_identity_sha256`
- `receipt_sink_policy_sha256`
- `capture_ready_callsite_sha256`
- `pre_trace_launch_context_profile`
- `final_elf_set_profile`

The three digest fields are nonzero exact C9 inputs. They are not inferred
from a path, environment, command name, self-report, or repository state.

`ControlSealPreTraceLaunchContextV1` is exactly 256 little-endian bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | ASCII `T4CSLCX1` |
| 8 | 4 | ABI, 1 |
| 12 | 4 | bytes, 256 |
| 16 | 4 | image role, candidate 5 or worker 6 |
| 20 | 4 | flags, `0x0f` |
| 24 | 8 | sequence, candidate 0 or worker 1 |
| 32 | 32 | C9 attempt binding |
| 64 | 32 | C9 execution generation |
| 96 | 32 | exact role ELF SHA-256 |
| 128 | 32 | C9 controller identity |
| 160 | 32 | SHA-256 of exact canonical C9 bytes |
| 192 | 32 | C9 receipt-sink policy digest |
| 224 | 32 | C9 CaptureReady callsite digest |

Flags mean `NO_RIGHTS`, `KERNEL_CREDENTIAL_REQUIRED`, `IMMUTABLE_CONTEXT`, and
`HELLO_ECHO_REQUIRED`. Every digest is nonzero. Candidate and worker contexts
must differ in role, sequence, and role ELF digest. All other bytes are equal.

After both descriptor-launched execs, the controller sends the candidate
context and then the worker context. Each packet has no rights. `SO_PASSCRED`
causes the receiver to obtain exactly one kernel credential. The child
requires that credential and the fd 3 `SO_PEERCRED` value to identify the same
controller pid, uid, and gid. It validates every context field before it sends
anything. It then constructs the existing 64-byte `TetraTraceHelloV1` from the
context role and the attempt at offset 32. The environment remains empty.

The exact packet order is:

```text
CANDIDATE_CONTEXT
WORKER_CONTEXT
CANDIDATE_HELLO
WORKER_HELLO
```

There is no retry. No child-sensitive authority is transferred. The existing
two-sample trace receipts still precede every proc, result, receipt-sink, and
terminal capability.

The individual and ordered-pair digests are:

```text
context_sha256 = SHA256(
  "tetra.control-seal.pre-trace-launch-context.v1\0" || context_256
)

context_pair_sha256 = SHA256(
  "tetra.control-seal.pre-trace-launch-context-pair.v1\0" ||
  candidate_context_256 || worker_context_256
)
```

## L5 replay closure

`docs/contracts/release/control-seal-evidence-launch-receipt.v5.schema.json`
retains every L4 field and meaning. It adds the exact two context packets,
their individual and pair digests, the existing two exact Hello packets and
their digests, both Hello kernel credentials, the four ordered nonzero
controller monotonic observations, zero rights, and a zero retry count.

The four times are strictly ordered as candidate-context send, worker-context
send, candidate-Hello receive, and worker-Hello receive. The last observation
is not later than the first trace-authority request. The candidate context is
replayed against C9 and `CaptureReadyV1`. The worker context is replayed
against C9, its Hello, trace receipt, and later bootstrap envelope. A context,
Hello, role, sequence, credential, time, digest, or equality mismatch fails
closed.

The active chain is `C9->L5->S3->X3->Y2->V3`. S3, X3, Y2, and V3 keep their
schema versions because they bind the exact launch-receipt and capture-contract
digests and do not reinterpret either value. C8 and L4 remain immutable
historical inputs.

## Ordered final ELF set

`ControlSealFinalELFSetV2` permits repeated or distinct role images. It has the
fixed role order candidate 5, worker 6, controller 7. Its digest is:

```text
SHA256(
  "tetra.control-seal.final-elf-set.v2\0" ||
  u32le(3) ||
  u32le(5) || candidate_elf_sha256 ||
  u32le(6) || worker_elf_sha256 ||
  u32le(7) || controller_elf_sha256
)
```

The callsite manifest must put that exact digest in every role owner. The
three resolved policies and both compiler receipts must copy it. The producer
and independent validator recompute it from the exact descriptor bytes. A
one-image shortcut, unordered set, path, duplicate omission, copied assertion,
old v1 domain, or role substitution rejects.

## Invalidation and continuation

The repair source is `V1-042S#implementation`. V75 invalidates exactly that
phase and its transitive phase descendants. It preserves completed work
outside that closure and immutable V74. The next canonical phase remains
`V1-042S#implementation`.
