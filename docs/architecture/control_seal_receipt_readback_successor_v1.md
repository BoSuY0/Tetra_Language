# Control-seal receipt-readback successor v1

Owner: V1-100

Immutable predecessor:

- docs/contracts/release/v1-authority-manifest.v77.json
- SHA-256: ad939daaa00ab58f276f073caea0815f0200ad624a64df9fd489515e872836d9

## Observed contradiction

V77 C11 defines ReceiptSealReadbackV1 with two inputs named
before_fstat_sha256 and after_fstat_sha256. It does not define either digest
preimage. V77 L7 preserves only the final receipt-readback digest. It does not
preserve the exact 160-byte runtime receipt or either stat observation.

An independent validator cannot recompute either missing stat digest or the
final readback digest. A producer can only invent an unowned stat preimage,
accept a self-reported digest, or treat a digest-only assertion as an
observation. Each option violates the active independent-replay contract.

For the V78 lineage, this successor replaces only the incomplete receipt
seal/readback and candidate sink-adoption digest meanings. It supersedes the
conflicting readback text in ADR-CONTROL-SEAL-EVIDENCE-V1 and execution-kernel
section 8.12M. Those predecessor sources remain immutable historical inputs.

## C12 exact receipt-readback record

docs/contracts/release/control-seal-capture-contract.v12.schema.json retains
all C11 wire records, packet counts, packet order, descriptor identities,
resource materialization, pre-trace contexts, final ELF-set rules and
use-before-COMMIT prohibition. It changes the producer and validator
executable names to v12. It adds
ControlSealReceiptSealReadbackV2 as one exact 768-byte little-endian record:

~~~text
0    u8[8]   magic = "T4CSRBR2"
8    u32     abi = 2
12   u32     record_bytes = 768
16   u32     flags = 255
20   u32     monitor_descriptor_role = CONTROLLER_RETAINED_PREOPENED_RO
24   u8[32]  attempt_binding_sha256
56   u8[32]  execution_generation_id
88   u8[32]  sink_object_identity_sha256
120  u8[32]  bootstrap_commit_sha256
152  u8[32]  private_sink_reservation_sha256
184  u8[32]  controller_identity_sha256
216  u8[32]  C7_R2_program_sha256
248  u8[32]  terminal_callsite_manifest_sha256
280  u8[64]  before_stat
344  u8[160] exact_runtime_receipt
504  u8[32]  runtime_receipt_sha256
536  u8[64]  after_stat
600  u8[32]  pread64_callsite_sha256
632  u8[32]  before_fstat_callsite_sha256
664  u8[32]  after_fstat_callsite_sha256
696  u8[32]  seal_readback_callsite_sha256
728  u64     observation_started_monotonic_ns
736  u64     receipt_read_monotonic_ns
744  u64     observation_completed_monotonic_ns
752  u64     pread64_offset = 0
760  i32     pread64_result = 160
764  i32     pread64_errno = 0
~~~

Each exact 64-byte ReceiptMonitorStatV2 is:

~~~text
0   u64 st_dev
8   u64 st_ino
16  u32 st_mode
20  u32 st_uid
24  u32 st_gid
28  u32 st_nlink
32  u64 st_size = 160
40  u32 raw_F_GETFL
44  u32 raw_F_GETFD = FD_CLOEXEC
48  u32 seals = 15
52  i32 fstat_result = 0
56  i32 fstat_errno = 0
60  u32 reserved_zero
~~~

The before and after stat records must be byte-identical. Their object fields
must equal the row-0 sink identity inputs. The monitor access mode must be
O_RDONLY, O_APPEND must be clear, and every reserved byte must be zero. The
runtime receipt must be the exact canonical MemrtControlSealReceiptV1. Its
digest is recomputed from the exact 160 bytes. The four callsite digests are
recomputed from the exact C7_R2 program and terminal callsite manifest. All
three times are monotonic in record order.

The controller builds the record through its retained preopened distinct-OFD
read-only monitor. It does so after both COMMIT sends and before the first
candidate proc open. A candidate assertion is not an observation.

ReceiptSealReadbackV2 is:

~~~text
SHA256(
  "tetra.control-seal.receipt-seal-readback.v2\0" ||
  exact_ControlSealReceiptSealReadbackV2_768
)
~~~

There is no intermediate stat digest.

## Candidate sink adoption v2

CandidateReceiptSinkAdoptionV2 completes only after the controller produces
and validates the exact readback record. Its digest is:

~~~text
SHA256(
  "tetra.control-seal.candidate-receipt-sink-adoption.v2\0" ||
  attempt_binding_sha256 ||
  execution_generation_id ||
  private_sink_reservation_sha256 ||
  bootstrap_commit_sha256 ||
  sink_object_identity_sha256 ||
  receipt_seal_readback_v2_sha256 ||
  C5_R2_program_sha256 ||
  pre_dup3_fcntl_callsite_sha256 ||
  dup3_198_to_199_callsite_sha256 ||
  close_198_callsite_sha256 ||
  u32le(198) ||
  u32le(199) ||
  i32le(EBADF)
)
~~~

The v2 domain prevents a V1 digest from being reinterpreted. The existing
128-byte PREPARE_ACK, ordered ACK-pair digest, 128-byte COMMIT and bootstrap
wire do not change.

## L8 independent replay

docs/contracts/release/control-seal-evidence-launch-receipt.v8.schema.json
retains every L7 field and meaning. It adds the required lowercase
candidate_receipt_seal_readback_hex field with exactly 1,536 hexadecimal
characters. It changes the reservation replay profile to
ControlSealBootstrapReservationReplayV2.

The independent validator parses the exact 768 bytes. It recomputes the C7_R2
program and four callsite digests, row-0 object equality, both stat
observations, the canonical runtime receipt, its digest,
ReceiptSealReadbackV2 and CandidateReceiptSinkAdoptionV2. It then checks the
existing L8 digest fields for exact equality. It does not accept a producer
verdict, an unnamed stat digest, a digest-only record, a path lookup or a
compatibility fallback.

The active chain is C12->L8->S3->X3->Y2->V3. S3, X3, Y2 and V3 keep their
schema versions because they bind exact launch-receipt and capture-contract
digests without reinterpreting either digest. C11 and L7 remain immutable
historical inputs.

## Required negative coverage

The implementation, producer and validator must reject:

- a missing, short, long, noncanonical or digest-only readback record;
- a V1 readback or candidate-adoption digest;
- a self-reported before or after stat digest;
- observation before both COMMIT sends or after the first proc open;
- a non-controller, writable, same-OFD or substituted monitor;
- changed sink object metadata, access flags, size or seals;
- unstable before and after stat bytes;
- a missing, partial, substituted or noncanonical runtime receipt;
- a changed C7_R2 program, callsite manifest or callsite digest;
- a changed syscall offset, result or errno;
- reversed or unequal monotonic boundaries;
- a missing, reordered, copied or mismatched L8 byte or digest field.

## Invalidation and continuation

The repair source is V1-042S#implementation. V78 invalidates exactly that
phase and its transitive phase descendants. It preserves completed work
outside that closure and immutable V77. The next canonical phase remains
V1-042S#implementation.
