# Control-seal seccomp terminal-manifest successor v1

Status: active authority successor.

Owner: V1-100.

Affected product phase: `V1-042S#implementation`.

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v86.json`
- SHA-256: `c7c4b7b71ea4d1de5cb4af4cb0db63ac4e4d2f25e79a1c93c71648bc80339af5`

## Observed contradiction

C17 requires ten candidate terminal calls, nine worker terminal calls and
twelve controller terminal calls. The two C17 receipt-barrier packets are
physical C5 and C7 `sendmsg` or `recvmsg` callsites. They are not logical
evidence-only rows.

The active V86 task still consumes
`control-seal-seccomp-callsite-manifest.v1.schema.json`. That immutable schema
accepts only eight candidate, nine worker and ten controller message rows.
Consequently, an exact C17 manifest cannot validate, while a manifest that
validates against the old schema omits four mandatory fixed callsites. The old
schema and the exact C17 path cannot both be satisfied.

The provisional V1-042S template implementation also models most non-message
source families as one `VALUE` field and binds only syscall arg0. It forces
args1 through 5 to zero. This is not a new authority conflict: section 3.4 and
sections 8.1 through 8.3 of `seccomp_policy_compiler_v2.md` already require
all six exact unsigned arguments. It is an implementation defect that the
active product task must reject and replace. A successor schema must not make
that false-green shape valid.

## Exact successor

`docs/contracts/release/control-seal-seccomp-callsite-manifest.v2.schema.json`
is the active validation schema for the unchanged
`ControlSealSeccompCallsiteManifestV1` object:

- the object `schema` remains
  `tetra.control-seal.seccomp-callsite-manifest.v1`;
- the object ABI remains one;
- the root and role shapes remain unchanged;
- the candidate message count is exactly ten;
- the worker message count is exactly nine; and
- the controller message count is exactly twelve.

The schema-file version changes because its accepted authority set changes.
It does not translate, restamp or reinterpret an accepted manifest. No active
V1 manifest exists yet; the V1-042S output remains a new task-owned file.

The exact terminal sequences come only from C17:

```text
C5: send,recv,recv,send,recv,send,recv,send,send,recv
C6: recv,send,recv,recv,recv,send,recv,send,recv
C7: recv,send,send,recv,send,recv,send,send,recv,send,recv,send
```

The C5 signal send and acceptance receive are rows 5 and 6. The C7 worker
COMMIT send precedes candidate COMMIT send; signal receive and acceptance send
follow. WorkerProcReady is V2. Each row has one exact terminal-page tuple,
one exact physical wrapper and one exact post-RIP. No combined message source,
generic send/receive source or count-only substitute is valid.

## Existing six-argument contract remains mandatory

Every selected C5_R2, C6_W2 and C7_R2 non-message operation still binds all
six seccomp arguments. A source family that contains mixed syscalls can use a
six-field `ARG0` through `ARG5` row. A specialized source can retain its
already-authorized named fields and literal-zero unused arguments. In both
forms, every actual argument is exact.

The following provisional shape is forbidden:

```text
fields=[VALUE]
tuple.args=[SOURCE(VALUE),0,0,0,0,0]
```

unless the governing architecture explicitly defines the syscall as having
only arg0 nonzero for that exact row. The product validator must reject:

- a non-message source field count that cannot represent its named operation;
- a pointer, size, offset, command, flag, signal, clock, wait or child argument
  that is forced to zero contrary to the named operation;
- a resolved row whose field count differs from its template source;
- a source row used other than exactly once where the selected-program
  topology requires exact-once use; or
- a tuple that fails to bind all six arguments through source values or exact
  literals.

This successor does not invent C7 counts that the base architecture leaves to
the statically enumerated named operations. V1-042S must expand those
operations from the complete active architecture, pinned UAPI and final ELF.
One placeholder row per family is not completion proof.

## Negative coverage

The renderer, product compiler, finalizer and independent validator reject:

- the old validation schema as an active V1-042S input;
- message counts `8/9/10`, `10/9/10` or any value other than `10/9/12`;
- omission, duplication, reordering or role substitution of either barrier
  callsite;
- candidate COMMIT before worker COMMIT;
- WorkerProcReadyV1;
- a `VALUE`-only non-message source that zeros required arguments;
- a missing source field, row, callsite, tuple, argument binding or syscall;
- a generic terminal source, combined role, number-only rule, IP range,
  compatibility adapter, schema translation, restamp or producer assertion;
  and
- promotion before exact final-ELF resolution and independent replay.

Every failure is fail-closed. It emits no symbolic success, resolved policy,
final policy, L14, S3, X3, Y2 or V3 success artifact.

## Invalidation and continuation

V86 and the V1 schema remain immutable historical inputs. This successor
replaces only the active V1-042S validation-schema binding and adds the exact
terminal-manifest closure. It invalidates `V1-042S#implementation` and its
exact transitive evidence, release, package and publication descendants. It
preserves completed predecessors and product bytes outside that closure.

The active chain remains `C17->L14->S3->X3->Y2->V3`. The next canonical phase
remains `V1-042S#implementation`.
