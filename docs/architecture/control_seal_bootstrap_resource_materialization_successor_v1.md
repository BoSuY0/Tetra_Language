# Control-seal bootstrap-resource materialization successor v1

## Status and owner

- Status: active authority repair for `V1-042S#implementation`.
- Owner layer: `V1-100` architecture authority.
- Predecessor authority: Product Orchestration V76.
- Active chain: `C11->L7->S3->X3->Y2->V3`.
- Wire compatibility: the 2,048-byte bootstrap envelope is unchanged.

## Predecessor contradiction

C10 defines the descriptor-identity preimage as the exact descriptor row plus
a 72-byte class extension. It does not assign the class flag, primary digest
or secondary digest for any row. It also does not define the bound proc
directory digest preimage.

L6 preserves nine final identity digests and the bootstrap envelope digest. It
does not preserve the exact envelope bytes or the class-extension inputs. An
independent validator cannot reconstruct any row. It cannot reject values that
the controller selected after observing the object.

The missing inputs make the C10/L6 independent-replay claim impossible. A
digest-only implementation would be self-certification. It is forbidden.

## Successor boundary

C11 retains all C10 reservation and sink-adoption rules. It adds the exact
`ControlSealBootstrapResourceReceiptV1` profile. L7 retains every L6 field. It
adds the exact 2,048-byte envelope, the exact 1,536-byte resource receipt, the
resource-receipt digest and the fixed replay profile.

The controller creates no bootstrap resource before it sends
`CaptureReadyAcceptedV1`. It samples `creation_started_ns` only after that send
completes. It creates the eight raw objects in this order:

1. the receipt memfd shared by rows 0 and 3;
2. the bound candidate proc directory for row 1;
3. the candidate seqpacket endpoint for row 2;
4. the worker endpoint from the same socketpair for row 8;
5. the immutable candidate ELF copy for row 4;
6. the immutable RTM link-evidence copy for row 5;
7. the snapshot-container memfd for row 6;
8. the snapshot-receipt memfd for row 7.

Rows 0 and 3 use one raw memfd through distinct open-file descriptions. Rows 6
and 7 each have one worker RW description and one controller-retained RO
monitor. Reopening an owned memfd through its proc-fd entry is allowed only for
this distinct-OFD operation. The controller must immediately recheck the same
device and inode, the requested access mode and `FD_CLOEXEC`. This allowance is
not a repository path, runtime-input fallback or validator path.

The immutable row-4 object contains exactly the C11-bound candidate ELF bytes.
The immutable row-5 object contains exactly the C11-bound RTM link-evidence
bytes. Both objects are full-read, hashed, sealed and reopened read-only before
the envelope freezes. Row 5 additionally binds the C11 contract digest through
its fixed secondary class extension.

The controller opens the candidate proc directory as
`O_PATH|O_DIRECTORY|O_CLOEXEC`. It requires the procfs magic, the controller's
proc mount-namespace identity, the candidate TGID and the same nonzero
starttime that Ready reauthentication used. It enables and rereads
`SO_PASSCRED=1` on both direct endpoints. It reads both nonzero `SO_COOKIE`
values and both endpoint stat identities before the envelope freezes.

## Bound proc-directory digest

The digest domain is:

```text
tetra.control-seal.bound-proc-directory.v1\0
```

The exact preimage is:

```text
DOMAIN
|| attempt32
|| generation32
|| candidate_identity32
|| candidate_tgid_u32le
|| candidate_starttime_u64le
|| procfs_magic_u64le
|| proc_mount_namespace_dev_u64le
|| proc_mount_namespace_ino_u64le
|| exact_ordinal_1_row128_with_bytes88_119_zero
```

The proc magic must equal Linux `PROC_SUPER_MAGIC`. The namespace device and
inode come from the controller's open `/proc/self/ns/mnt` object. The row
contains the bound proc-directory stat identity and exact descriptor flags.

## Fixed descriptor-identity extensions

All class flags are zero. No implementation can choose a class-extension
value. The extensions are exact:

| Row | Class | Primary | Secondary |
| ---: | --- | --- | --- |
| 0 | MEMFD | ZERO32 | ZERO32 |
| 1 | BOUND_PROC_DIRECTORY | proc-binding SHA-256 | ZERO32 |
| 2 | UNIX_SEQPACKET_ENDPOINT | channel-pair SHA-256 | ZERO32 |
| 3 | MEMFD | ZERO32 | ZERO32 |
| 4 | IMMUTABLE_FILE | candidate ELF SHA-256 | ZERO32 |
| 5 | IMMUTABLE_FILE | RTM link-evidence SHA-256 | C11 SHA-256 |
| 6 | MEMFD | ZERO32 | ZERO32 |
| 7 | MEMFD | ZERO32 | ZERO32 |
| 8 | UNIX_SEQPACKET_ENDPOINT | channel-pair SHA-256 | ZERO32 |

For each row, the object-identity preimage is:

```text
"tetra.control-seal.bootstrap-object-identity.v1\0"
|| attempt32
|| generation32
|| exact_row128_with_bytes88_119_zero
|| class_u32le
|| zero_class_flags_u32le
|| primary_sha32
|| secondary_sha32
```

The validator recomputes the proc binding and channel-pair digest before it
uses them as extension inputs. It obtains immutable content digests from the
C11 descriptor-only static closure. It never trusts an extension digest only
because L7 contains it.

## Resource receipt ABI

`ControlSealBootstrapResourceReceiptV1` is exactly 1,536 little-endian bytes.
Its digest is:

```text
SHA256("tetra.control-seal.bootstrap-resource-receipt.v1\0"
       || exact_resource_receipt_1536)
```

The layout is exact:

Flag bits are `READY_ACCEPTED_BEFORE_CREATION`, `PRE_READY_COUNTS_ZERO`,
`PROC_BINDING_REPLAYABLE`, `CHANNEL_PAIR_REPLAYABLE`,
`OBJECT_EXTENSIONS_FIXED` and `ENVELOPE_BYTES_PRESERVED` at bits 0 through 5.
All other bits are zero.

```text
0     u8[8]   magic = "T4CSRES1"
8     u32     abi = 1
12    u32     bytes = 1536
16    u32     flags = 63
20    u32     descriptor_row_count = 9
24    u32     raw_object_count = 8
28    u32     object_extension_count = 9
32    u8[32]  attempt_binding_sha256
64    u8[32]  execution_generation_id
96    u8[32]  capture_ready_accepted_sha256
128   u8[32]  bootstrap_envelope_sha256
160   u8[32]  descriptor_table_sha256
192   u8[32]  proc_binding_sha256
224   u8[32]  proc_transfer_channel_pair_sha256
256   u8[32]  controller_identity_sha256
288   u8[32]  candidate_identity_sha256
320   u64     ready_accepted_sent_monotonic_ns
328   u64     resource_creation_started_monotonic_ns
336   u64     envelope_frozen_monotonic_ns
344   u32     pre_ready_sensitive_object_count = 0
348   u32     pre_ready_sensitive_right_count = 0
352   u32     controller_pid
356   u32     controller_tid
360   u32     candidate_tgid
364   u32     zero
368   u64     candidate_starttime
376   u64     procfs_magic
384   u64     proc_mount_namespace_dev
392   u64     proc_mount_namespace_ino
400   u64     procdir_st_dev
408   u64     procdir_st_ino
416   u32     procdir_st_mode
420   u32     procdir_st_uid
424   u32     procdir_st_gid
428   u32     procdir_st_nlink
432   u64     candidate_socket_cookie
440   u64     worker_socket_cookie
448   u64     candidate_socket_st_dev
456   u64     candidate_socket_st_ino
464   u64     worker_socket_st_dev
472   u64     worker_socket_st_ino
480   u32     AF_UNIX
484   u32     SOCK_SEQPACKET
488   u32     protocol = 0
492   u32     candidate_SO_PASSCRED = 1
496   u32     worker_SO_PASSCRED = 1
500   u32     class_flags = 0
504   u64[8]  ordered_raw_object_creation_monotonic_ns
568   u8[720] nine ObjectExtensionV1 records
1288  u8[248] zero
```

Each 80-byte `ObjectExtensionV1` is:

```text
0   u32     ordinal
4   u32     class
8   u32     class_flags = 0
12  u32     zero
16  u8[32]  primary_sha256
48  u8[32]  secondary_sha256
```

The socketpair syscall creates rows 2 and 8 atomically. Their two creation
timestamps are equal. Other creation timestamps are nondecreasing in the
listed order. The complete time relation is:

```text
ready_accepted_sent < creation_started
creation_started <= creation[0]
creation[0] <= ... <= creation[7]
creation[2] = creation[3]
creation[7] <= envelope_frozen
```

The source callsite proof gives the strict syscall order when two monotonic
samples are equal.

## L7 replay

L7 encodes the envelope as exactly 4,096 lowercase hexadecimal characters and
the resource receipt as exactly 3,072 lowercase hexadecimal characters. It
also preserves the resource-receipt SHA-256.

The independent validator performs this order:

1. parse the exact resource receipt;
2. parse the exact envelope;
3. recompute the bound proc-directory digest;
4. recompute the direct channel-pair digest;
5. derive the nine fixed extensions;
6. recompute all nine object identities;
7. recompute the descriptor-table digest;
8. recompute the envelope digest;
9. recompute the resource-receipt digest;
10. replay every L7 equality field.

Digest-only input, inferred rows and controller-selected extensions reject.

## Invalidation and retained work

The successor invalidates `V1-042S#implementation` and its exact transitive
descendants. V76 remains immutable. Completed work outside that closure stays
reusable. C10/L6 product code remains reusable where C11/L7 retain the same
behavior. V76 product evidence is not reusable for the active lineage.

The next ready phase remains `V1-042S#implementation` in canonical order.
