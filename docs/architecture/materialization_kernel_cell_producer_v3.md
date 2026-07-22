# Materialization Kernel-cell Producer V3

Status: `DECIDED`.

Activation: `PENDING_EXACT_CANONICAL_NONAUTHOR_REVIEW`.

Instance evidence: `false`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

## 1. Canonical identity and provenance

This document is the canonical versioned contract for the deterministic
Landlock/kernel-config/initramfs/ext4/fs-verity/QEMU producer consumed by
Materialization V3. It is self-contained: the two accepted source records are
embedded byte-for-byte below, so an implementer does not need workflow state
to recover architecture semantics.

The immutable source digests are:

```text
P333_BASE_SHA256=
689a55390b478b329f7700d5951c997db5c899c5a51bce992d3b4671241e1935
P338_OVERRIDE_SHA256=
dc8b89f026bb06b71acdf1d22388afcf44ae877016925592cc3865c22d23d2d6
P342_ACCEPTANCE_RESULT_SHA256=
98e96e0c980386a9f2ab7851e7d68fe8e668c47a59c8bb270535cd301180795b
EFFECTIVE_CONTRACT=
P333_ALL_BYTES_EXCEPT_EXACT_P338_REPLACEMENT_REGIONS
```

P342 is an independent agent review receipt, not a human signature, legal
approval or instance-execution result. The canonical document digest is
published externally in the active authority registry after a fresh review of
these exact bytes; a document cannot contain its own final digest.

## 2. Normative composition rule

Appendix A is the complete P333 base. Appendix B is the complete P338 targeted
override. P338 replaces only:

1. P333 section 13.11 constructibility-fixture constructor, fixture bytes,
   payload identities, frame digests and stream digest; and
2. the P333 sections 12.4 through 12.6 branch for the crash after durable final
   owner publication and FD 15 fsync but before journal creation.

Every other P333 byte remains normative. Where imported lifecycle metadata
says that canonical integration or a targeted review is pending, this
canonical preface controls: the design is decided, exact-byte activation is
pending one fresh non-author review, and real producer instance evidence is
future. No imported author self-verdict counts as independent acceptance.

## 3. Invariants, ownership and failure boundary

The trusted launcher is the sole owner of admission descriptors, the OFD
lease, durable owner record, journal roots, cgroup recovery root and producer
FD 13. The producer executes by `execveat(13, "", argv, envp,
AT_EMPTY_PATH)` and may never select executable, lock or authority bytes by
pathname. Owner publication is durable before journal ordinal zero. A missing,
corrupt, aliased or substituted owner, journal, schema, source, toolchain,
endpoint or digest fails closed before allocation.

All resources, queues, files, directories, crash cuts, timeouts and retention
sets are bounded by the embedded contract. Exactly six ordered results cover
LL-K8/LL-K9/LL-K10 across Intel and AMD. No second producer family, ambient
firmware, implicit `PATH`, network-after-capture, V1/V2 restamp or mutable-path
identity is compatible.

## 4. Compatibility and migration

P322, P325 and all V1/V2 objects remain immutable history. Migration creates
new V3 objects from source bytes and never mutates, aliases or restamps an old
object. Changes to either embedded source digest, the composition rule,
source/toolchain binding, producer executable, schema/domain/preimage,
consumer endpoint, review subject or canonical document digest require a
versioned successor and invalidate every typed descendant through
Materialization, G04/G06, P219/P224/P245, renderer projections and release
evidence.

## 5. Negative examples

The contract rejects at least these cases before work or acceptance:

- execute a diagnostic pathname instead of immutable FD 13;
- unlink and recreate a pathname to impersonate the OFD lease;
- create journal ordinal zero before durable owner publication;
- substitute TLS, source, toolchain, schema, endpoint or authority identity;
- omit or duplicate one of six results or twelve consumer equalities;
- change one constructor pointer, fixture byte, frame byte or identity domain;
- reuse a V1/V2 result, stale review or report after an invalidating change;
- claim kernel build, KVM qualification or publication from this design record.

## 6. Review evidence and change control

The accepted staging review is P342 at the digest above. Activation additionally
requires one fresh non-author review of the final canonical digest, exact
source-substring replay, composition-rule checks, two quiet reads, mode `0644`,
line-length validation and `git diff --check`. Any admitted P0/P1 triggers one
bounded canonical patch and targeted recheck. P2/P3 hardening does not reopen
this frozen design family.

This document exceeds the default prose-ADR size limit because its exact
consumer is an autonomous implementation agent and the accepted contract
contains 73 identity schemas, 150 fixture pointers, 138 initramfs entries,
crash-cut tables and executable negative vectors. Until the repeated rows are
materialized as independently validated versioned registries, embedding the
accepted bytes is the conservative self-contained, non-lossy canonical
projection. The later schema materialization may reference this canonical
digest but may not silently delete semantics.

## Appendix A — exact P333 base bytes

# P333 Landlock kernel producer final consolidated repair

Decision ID:
`P333-LANDLOCK-KERNEL-CONFIG-IMAGE-PRODUCER-V3`.

Status: `DECIDED_PROPOSAL_PENDING_TARGETED_NONAUTHOR_RECHECK`.

Author verdict: `ACCEPTABLE`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Author: `/root/g2_a8_v7_repair_author`.

This is the standalone V3 successor to P325. It preserves the selected
producer family and every valid P325 contract byte in normative form. It
repairs exactly the five admitted P329 findings. P325 and P329 remain
immutable provenance; this record imports no hidden normative requirement
from either file.

This record decides a future producer contract. It creates no kernel,
initramfs, ext4 image, QEMU binary, firmware instance, KVM result, canonical
schema, qualification or publication. Targeted source-disjoint recheck is
required before canonical integration. The recheck may reopen this frozen
design only through a current-byte P0 or P1 that satisfies the workflow
admission rule.

## 1. Finite decision

The selected family remains:

```text
source-pinned allnoconfig
two clean Linux Kconfig roots
two source-disjoint full-config validators
two deterministic kernel builds
uncompressed deterministic newc
two deterministic ext4 seed builds per cell
private full writable disk copy per boot
per-file fs-verity
source-built QEMU 11.0.2 on KVM
descriptor-only producer executable authority
pre-opened immutable singleton authority
durable owner-before-journal recovery authority
exactly six bounded qualification boots
```

The six rows remain, in this order:

```text
01 LL-K8  x86_64-intel-kvm
02 LL-K8  x86_64-amd-kvm
03 LL-K9  x86_64-intel-kvm
04 LL-K9  x86_64-amd-kvm
05 LL-K10 x86_64-intel-kvm
06 LL-K10 x86_64-amd-kvm
```

No implementer selects another config baseline, archive, filesystem recipe,
firmware, machine, accelerator, CPU mode, device, command, protocol frame,
schema field, timeout, executable path authority, lease object, journal
transition or recovery action.

## 2. Frozen inputs and provenance

All packet-required digests were reproduced from complete current LF bytes:

```text
P333_PACKET=
117c8609b1ebff006c1c05876e97bb447c28be27cf0ab71bdafabd4d5b1af9c5
P325_SUBJECT=
4601219a4921bff741b88d953306f315a232bfab5d70f5e2b437b1a80969b3a2
P325_AUTHOR_RESULT=
951cb6cc17e23b0cde624342506bdff576f2df42f31282f249ab859361cc06c3
P329_REVIEW=
c334a61ecd659d32fdc9988aacc1e6ae1e51d193552f1accbb5c6b41967343e7
P316=
9e3dae305814d4e44d6db495ed106312c9d7372a3b2fc308c067e9631243022f
G0_MAT=
2bd0480839e321a22aeeab5d8bed94eae64cf3d3d87f7ec655499eddd4ddccae
```

Their repository paths are:

```text
packets/P333-p325-final-consolidated-repair.md
decisions/P325-landlock-kernel-config-image-producer-consolidated-repair.md
results/P325.md
results/P329.md
debates/P316-p311-author-p312-rebuttal.md
results/G0-MAT.md
```

The inherited source/tool provenance is retained exactly:

```text
P322_SUBJECT=
fac1dc6fa8101379bb3b8639c5b2f3cf7de4bbc693cec2044d7d876405053b71
G2_P322_REVIEW1=
04fd01b208049e547040475252da4c665f8e3c2b5a39807b861eafa5e025aef3
LEGACY_P320_PACKET=
cdcf81013e2ecd901ccdd62593f85ad857defabef9a68b5606c34f0dfbc231a3
HISTORICAL_REJECTED_P318_NATIVE_TOOLCHAIN_V3=
f594b7443c5d1c638ba605383fd98e2971731ea50cc1136bb991ed248eb84856
ROOT_KERNEL_SOURCE_AUDIT=
81c2386376fcb23a9287e85be2490e21b52699c82fd298e15232c5a736812251
ROOT_OFFICIAL_SOURCE_AUDIT=
7316b9dca9fed657aed7e07901b51897a7baf759acb95e3505974e4c518ea1a0
ROOT_A8_TOOLCHAIN_AUDIT=
b71c05bc3717e12a20937dce2ce23dcea75ceb262bd351fec4780ffa83de0919
```

The current contradiction ledger is diagnostic state, not an identity input.
No mutable ledger digest is promoted through this successor.
The P318 digest is diagnostic history only. Normative tool authority is the
complete accepted V3 capsule binding in sections 13.5.1 and 13.9.

### 2.1 Linux source identities

All source objects are under signed tag fingerprint:

```text
ABAF11C65A2970B130ABE3C479BE3E4300411886
```

The exact objects are:

```text
cell   tag       commit
LL-K8  v7.0      028ef9c96e96197026887c0f092424679298aae8
tree
6e2e13adb3ebf0a7a19583d58009f8372b592387

cell   tag       commit
LL-K9  v7.1      8cd9520d35a6c38db6567e97dd93b1f11f185dc6
tree
96667ed2997d7b49f3e9a36c4297b1faca4d87e3

cell   tag       commit
LL-K10 v7.2-rc3  a13c140cc289c0b7b3770bce5b3ad42ab35074aa
tree
d9437e736cf07ba277c13260966ff39c45a58767
```

The UAPI and erratum source bytes remain:

```text
seccomp_filter.rst=
cd51ec8cf62f5029614e8c14d43d52ce1b69efbdb73e1f8c7d1c93d646b06ad7
landlock.rst=
01dca210e4a1839c45bb181f7b886465bcbd9e66f55e4f450a76091966aeabf2
landlock.h=
1ba3d648f9abba84f2068279c8a0a1a1249ce8f29758957ed57ccc51773c8166
abi1_erratum=
e7926361aa3f5ba493055a91de87d8d8bf81aeff22d9dce7ebca5a2f3e7ab6ee
abi4_erratum=
6f249077f25a3126be1ec8f1181e29584cc05528168baef3010eccfe09b5f658
abi6_erratum=
60de56084128a79e43dc7058a69c42759faf0d7309be491adf9ab4c08426028b
```

### 2.2 Tool and source locks

```text
GCC_VERSION=16.1
GCC_SOURCE_SHA256=
50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79
BINUTILS_VERSION=2.46.1
BINUTILS_SOURCE_SHA256=
e127a709cba24c76de8936cb7083dd768f28cd37eb010492e2f19b71eb1294e4
QEMU_VERSION=11.0.2
QEMU_SOURCE_BYTES=141403712
QEMU_SOURCE_SHA256=
3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5
QEMU_SIGNATURE_SHA256=
90930d077385f63676da944f9e849767eca75a25657425d7bdae968af7aaf811
QEMU_SIGNER=CEACC9E15534EBABB82D3FA03353C9CEF108B584
E2FSPROGS_VERSION=1.47.4
E2FSPROGS_SOURCE_BYTES=7337236
E2FSPROGS_SOURCE_SHA256=
fd5bf388cbdbe006a3d3b318d983b2948382440acc85a87f1e7d108653e8db0b
E2FSPROGS_SUMS_SIGNATURE_BYTES=1062
E2FSPROGS_SUMS_SIGNATURE_SHA256=
0259700d11fce6ef72001e131f1efd714815fef53559555f069539eee9a91cb7
E2FSPROGS_SIGNER=B8868C80BA62A1FFFAF5FDA9632D3A06589DA6B1
```

The QEMU tag inspection additionally binds this official source observation:

```text
QEMU_GIT_COMMIT=e545d8bb9d63e9dd61542b88463183314cff9482
QEMU_GIT_TREE=84f6a16912ed8b271a32beb2a2fe037f176766dd
hw/i386/vapic.c=
22588f0de947cc1d0c9da2b3c7011ce5426411cf9c61c5a2d5e796b7510d7eca
pc-bios/meson.build=
2ba0809cad7164b37aa389b1dbfab5010a76a7d02486d6c9acb14b7f3bfb3f0b
pc-bios/optionrom/Makefile=
eda68cbb09478c38e61fd8856453f0cbbd01a9fc28aaec77be0578a5b611078a
pc-bios/optionrom/kvmvapic.S=
ac84d0df42b009c481b18caab9353c06391d47d4f8a0a85d1395f989c2831e9b
pc-bios/optionrom/linuxboot_dma.c=
95c637c3da21688f1beeba77b56707326d8dbe6a2d8c78bd3f77eda7427f7779
scripts/signrom.py=
01833bce2a07001514444e88071eba5c8c65f3912b0515160b3b9a329e7c1b2e
```

The build closure contains source-built make, Bash, Perl, Python, flex,
bison, bc, OpenSSL, pkg-config, GCC, binutils and all causal loader, DSO,
resource and read-trace rows. Kernel BTF, modules and signing are disabled.
No ambient executable, DSO, resource, search result or host compiler enters.
These source/version rows do not confer tool authority by themselves. Every
kernel, QEMU, ext4, newc, producer and guest build manifest embeds the exact
`AcceptedNativeToolchainCapsuleBindingV3` from the request. Its contract
bytes, raw digest, semantic ID, accepted review set, schema bundle and source
set must equal the FD 5 closure. P318 cannot satisfy that equality.

## 3. Hard constraints and affected contracts

The hard constraints are:

1. all three source commits and their signed identities are immutable;
2. Kconfig starts from `allnoconfig`, never defconfig;
3. complete config and artifacts are produced twice and compared by bytes;
4. newc is uncompressed and ext4 is a deterministic private-copy design;
5. fs-verity proves content integrity only;
6. QEMU is 11.0.2, `pc-q35-11.0`, KVM-only and source-built;
7. all process authority is descriptor-derived and bounded;
8. one host admits one whole six-run request at a time;
9. every schema and identity preimage is closed in this record; and
10. evidence-instance bytes remain prospective and are never invented here.

Affected contracts are P316, the corrected Materialization ADR,
ArchitectureAcceptanceV1 successors, Materialization schemas and profiles,
kernel cells, launcher, G04, G06, qualification, publication, P219, P224,
P245 and every state projection derived from those consumers.

## 4. Alternatives and weighted adjudication

Scores are 1 through 5. Weights are exactly:

```text
25 20 12 10 9 7 7 4 4 2
```

The criteria are correctness, security, version fidelity, ownership,
bounded failure, ABI closure, evidence, performance, maintainability and
implementation cost. Maximum is 500.

```text
option                         C S V O B A E P M I total
defconfig_plus_fragment        3 3 3 4 3 3 3 5 4 5   326
allnoconfig_one_replayer       5 5 4 5 4 4 4 4 3 3   449
allnoconfig_two_validators     5 5 5 5 5 5 5 4 4 2   486
```

`allnoconfig_two_validators` remains selected. The other strongest choices
either import a moving defconfig policy or share one normalization/parser
fault. The repair does not introduce another design family.

The arithmetic is:

```text
defconfig=326
one_replayer=449
two_validators=486
```

For the five P329 repair surfaces, the same criteria and weights compare the
three strongest implementable families:

```text
option                         C S V O B A E P M I total
path_exec_path_lock_memo       2 2 3 2 2 2 2 4 4 5   234
fd_exec_lock_fd_partial_owner  4 4 4 4 4 4 3 4 4 3   391
typed_fd_complete_replay       5 5 5 5 5 5 5 4 4 2   486
```

`typed_fd_complete_replay` is selected. The first option permits executable
and lock namespace substitution and cannot replay owner state. The second
closes path authority but leaves role/schema construction and crash identity
underdefined. The selected option is the only family with descriptor-only
execution, immutable singleton identity, independent constructors and a
durable owner-before-journal proof. Its extra implementation cost cannot
outweigh correctness, security or machine-verifiable replay.

## 5. Canonical scalar, object and identity algebra

All metadata uses strict JSON Schema Draft 2020-12 and RFC 8785 JCS. JCS has
no terminal LF. Objects reject unrecognized, duplicate or missing keys. Strings
must be NFC UTF-8. Null, floats, negative zero and unpaired surrogates reject.

```text
u8=JSON integer 0..255
u16=JSON integer 0..65535
u32=JSON integer 0..4294967295
u53=JSON integer 0..9007199254740991
h40=lowercase ASCII [0-9a-f]{40}
h64=lowercase ASCII [0-9a-f]{64}
uuid=lowercase RFC-4122 canonical UUID text
token=ASCII 1..4096 bytes without NUL
relpath=ASCII 1..4096 bytes; slash-separated [A-Za-z0-9._-]+ segments;
        no empty, dot, dot-dot, leading slash, trailing slash or backslash
optional_relpath=the empty string or a value satisfying relpath
newc_path=the single byte . or a value satisfying relpath
file_mode=0400|0444|0555|0600|0644|0700|0755
newc_mode=0040755|0040555|0041777|0100444|0100555
cell=LL-K8|LL-K9|LL-K10
host_class=x86_64-intel-kvm|x86_64-amd-kvm
```

`file_mode` and `newc_mode` are strings. They are not JSON integers. This
separates regular-file permission representation from newc type and sticky
bits. A mode outside its declared enum rejects.

Arrays retain declared order. Set arrays sort by raw ASCII key and reject
duplicates. Every count field equals the corresponding array length.

Unless a schema table declares a custom preimage, an object with an identity
key uses:

```text
body=JCS(the complete object with only its identity key removed)
id=SHA256(ASCII(domain) || U8(0) || U64BE(len(body)) || body)
```

All nested identities are recomputed inside-out. A caller-supplied ID is never
trusted. SHA-256 consumes bytes, not hexadecimal text, except where `ASCII`
is explicit.

Every identity has one canonical external URI:

```text
urn:tetra:identity:<domain>:sha256:<lowercase-id>
```

`<domain>` is the exact section 13.10 ASCII domain and `<lowercase-id>` is
the recomputed 64-character identity. URI text is a locator, never authority;
acceptance still requires exact schema, bytes, digest, length and identity.

`TypedIdentityReferenceV2` has exactly these keys:

```text
schema
expected_schema
object_id
content_sha256
byte_length
```

`schema` is `TypedIdentityReferenceV2`. The two digests are `h64`, length is
`u53`, and `expected_schema` is a closed schema token from section 13. Kind,
length, bytes, content digest and recomputed object ID must all match.

Path text conveys no authority. Relative opens use an already-open directory
FD plus `openat2` with these exact resolution flags:

```text
RESOLVE_BENEATH
RESOLVE_NO_MAGICLINKS
RESOLVE_NO_SYMLINKS
RESOLVE_NO_XDEV
```

Every input is the expected regular-file or directory type, owned by the
producer UID, with no group or other write bit. Mount ID, device, inode and
open-file-description access mode are identity-bound.

## 6. Complete kernel configuration V2

The config ABI is `TETRA-LANDLOCK-KERNEL-CONFIG-V2`. The base has exactly 97
sorted unique rows. Every row is ASCII and the block ends with one LF.

```text
CONFIG_64BIT=y
CONFIG_ACPI=y
CONFIG_BINFMT_ELF=y
CONFIG_BLK_DEV=y
CONFIG_BLK_DEV_INITRD=y
CONFIG_BLOCK=y
CONFIG_BPF=y
CONFIG_BPF_JIT=n
CONFIG_BPF_SYSCALL=n
CONFIG_CGROUPS=y
CONFIG_CGROUP_PIDS=y
CONFIG_CGROUP_SCHED=y
CONFIG_CMDLINE_BOOL=n
CONFIG_COREDUMP=n
CONFIG_CRYPTO=y
CONFIG_CRYPTO_SHA256=y
CONFIG_DEBUG_FS=n
CONFIG_DEBUG_INFO_NONE=y
CONFIG_DEBUG_KERNEL=y
CONFIG_DEFAULT_HOSTNAME="tetra-cell"
CONFIG_DEVTMPFS=y
CONFIG_DEVTMPFS_MOUNT=y
CONFIG_DRM=n
CONFIG_EFI=n
CONFIG_EXPERT=y
CONFIG_EXT4_FS=y
CONFIG_EXT4_FS_POSIX_ACL=y
CONFIG_EXT4_FS_SECURITY=y
CONFIG_FAIR_GROUP_SCHED=y
CONFIG_FORTIFY_SOURCE=y
CONFIG_FS_VERITY=y
CONFIG_FW_LOADER=n
CONFIG_HYPERVISOR_GUEST=y
CONFIG_IA32_EMULATION=n
CONFIG_INET=y
CONFIG_INITRAMFS_SOURCE=""
CONFIG_IPC_NS=y
CONFIG_KALLSYMS=n
CONFIG_KEXEC=n
CONFIG_KVM_GUEST=y
CONFIG_LOCALVERSION_AUTO=n
CONFIG_LSM="landlock"
CONFIG_MAGIC_SYSRQ=n
CONFIG_MEMCG=y
CONFIG_MODULES=n
CONFIG_MULTIUSER=y
CONFIG_NAMESPACES=y
CONFIG_NET=y
CONFIG_NETDEVICES=n
CONFIG_NET_NS=y
CONFIG_PARAVIRT=y
CONFIG_PCI=y
CONFIG_PCI_MSI=y
CONFIG_PID_NS=y
CONFIG_PRINTK=y
CONFIG_PROC_FS=y
CONFIG_RD_BZIP2=n
CONFIG_RD_GZIP=n
CONFIG_RD_LZ4=n
CONFIG_RD_LZMA=n
CONFIG_RD_LZO=n
CONFIG_RD_XZ=n
CONFIG_RD_ZSTD=n
CONFIG_SECCOMP=y
CONFIG_SECCOMP_FILTER=y
CONFIG_SECURITY=y
CONFIG_SECURITY_LANDLOCK=y
CONFIG_SERIAL_8250=y
CONFIG_SERIAL_8250_CONSOLE=y
CONFIG_SERIAL_CORE=y
CONFIG_SERIAL_CORE_CONSOLE=y
CONFIG_SHMEM=y
CONFIG_SMP=y
CONFIG_SOUND=n
CONFIG_STACKPROTECTOR=y
CONFIG_STACKPROTECTOR_STRONG=y
CONFIG_STRICT_KERNEL_RWX=y
CONFIG_SUSPEND=n
CONFIG_SYSFS=y
CONFIG_SYSVIPC=y
CONFIG_TMPFS=y
CONFIG_TMPFS_XATTR=y
CONFIG_TTY=y
CONFIG_UNIX=y
CONFIG_USB_SUPPORT=n
CONFIG_USER_NS=y
CONFIG_UTS_NS=y
CONFIG_VIRTIO=y
CONFIG_VIRTIO_BLK=y
CONFIG_VIRTIO_CONSOLE=y
CONFIG_VIRTIO_MENU=y
CONFIG_VIRTIO_PCI=y
CONFIG_VT=n
CONFIG_WIRELESS=n
CONFIG_X86=y
CONFIG_X86_64=y
CONFIG_X86_X32_ABI=n
```

The exact two-row overlays are:

```text
LL-K8
CONFIG_BUILD_SALT="tetra-ll-k8-v1"
CONFIG_LOCALVERSION="-tetra-ll-k8-v1"

LL-K9
CONFIG_BUILD_SALT="tetra-ll-k9-v1"
CONFIG_LOCALVERSION="-tetra-ll-k9-v1"

LL-K10
CONFIG_BUILD_SALT="tetra-ll-k10-v1"
CONFIG_LOCALVERSION="-tetra-ll-k10-v1"
```

Each merged intent has exactly 99 sorted unique rows. An overlay may replace
only `BUILD_SALT` and `LOCALVERSION`. Duplicate input symbols reject.

### 6.1 Dependency closure disposition

The added positive dependency rows are exactly:

```text
CONFIG_MULTIUSER=y
CONFIG_PARAVIRT=y
CONFIG_SHMEM=y
CONFIG_STACKPROTECTOR=y
CONFIG_SYSVIPC=y
CONFIG_VIRTIO_MENU=y
```

Their required children are, respectively, Landlock/security-visible base
facilities, KVM guest support, tmpfs, strong stack protector, IPC namespaces
and virtio PCI. `CONFIG_EXPERT=y` selects `CONFIG_DEBUG_KERNEL=y`; therefore
the latter is `y`, while `CONFIG_DEBUG_INFO_NONE=y` keeps debug information
off.

`CONFIG_X86_X32` is absent from all three pinned symbol tables. It is replaced
by `CONFIG_X86_X32_ABI=n`. `CONFIG_EMBEDDED` is also absent. These removed
names are not passed to Kconfig.

The following normalized postconditions are exact:

```text
CONFIG_COMPAT=n
CONFIG_HIBERNATION=n
CONFIG_RANDOMIZE_BASE=n
```

They are invisible when their parent conditions are false and therefore may
be absent from `.config`. Both validators normalize absence to `n` only after
proving the source symbol exists, has Boolean type and has false visibility.
An absent requested row or an absent visible symbol still rejects.

### 6.2 Dual-root Kconfig replay

For each commit the producer creates private `cfg-a` and `cfg-b` roots. It
writes independently opened 0400 intent files. The exact environment is:

```text
env -i
ARCH=x86_64
HOME=/nonexistent
KBUILD_ABS_SRCTREE=0
KBUILD_BUILD_HOST=tetra-build
KBUILD_BUILD_TIMESTAMP=@1783987200
KBUILD_BUILD_USER=tetra
KBUILD_BUILD_VERSION=1
KCONFIG_CONFIG=.config
LANG=C
LC_ALL=C
MAKEFLAGS=-j1
PATH=/proc/self/fd/5/bin
SOURCE_DATE_EPOCH=1783987200
SRCARCH=x86
TZ=UTC
```

Umask is 0022. stdin is `/dev/null`. stdout and stderr are separate bounded
regular files. Only the selected root changes in this argv:

```text
/proc/self/fd/5/bin/make
-f
/proc/self/fd/4/Makefile
-C
/proc/self/fd/4
O=/proc/self/fd/7/work/LL-K8/cfg-a
KCONFIG_ALLCONFIG=/proc/self/fd/10
allnoconfig
```

The cell and `cfg-a` tokens change to the selected row. `cfg-b` uses its own
root and intent FD. Each root then receives, in order:

```text
make -s olddefconfig
make -s listnewconfig
make -s kernelrelease
```

The full descriptor paths and environment remain fixed. `olddefconfig` must
not change one byte. `listnewconfig`, every stderr and all unexpected stdout
are empty. Expected releases are:

```text
LL-K8=7.0.0-tetra-ll-k8-v1
LL-K9=7.1.0-tetra-ll-k9-v1
LL-K10=7.2.0-rc3-tetra-ll-k10-v1
```

Validator A is source-disjoint Rust. Validator B is source-disjoint Go. Each
parses the source Kconfig graph, the 97-row base, two-row overlay and complete
`.config`. They independently require 99 retained requests, the three exact
normalized postconditions, zero unrecognized names, zero dependency drops, zero
prompts and one semantic value per source symbol. Their semantic maps and
full-config row counts must agree.

Full config identities are:

```text
config_bytes_sha256=SHA256(exact .config bytes)
semantic_body=JCS(sorted array of {symbol,type,value,visibility})
config_semantic_sha256=SHA256(
  "tetra.kernel-full-config.v2" || U8(0) ||
  U64BE(len(semantic_body)) || semantic_body
)
```

The full row count is an instance field because compiler capability symbols
are toolchain-derived. Both roots for one cell must have the same count,
bytes, semantic map, digests and release. No count is guessed here.

## 7. Exact kernel build

The accepted full config is copied into two new private roots. Each uses the
section 6 environment plus:

```text
KCFLAGS=-ffile-prefix-map=/proc/self/fd/4=/usr/src/linux
KCPPFLAGS=-fmacro-prefix-map=/proc/self/fd/4=/usr/src/linux
KBUILD_OUTPUT=/proc/self/fd/7/work/LL-K8/build-a
```

The exact argv is:

```text
/proc/self/fd/5/bin/make
-f
/proc/self/fd/4/Makefile
-C
/proc/self/fd/4
O=/proc/self/fd/7/work/LL-K8/build-a
-j1
V=1
bzImage
vmlinux
System.map
```

`build-b` changes only the private output root. Source mtimes are normalized
to epoch 1783987200. No ccache, distcc, ambient Git state, random seed, wall
clock, hostname, user or inherited environment is visible.

Both builds must agree byte for byte on:

```text
.config
arch/x86/boot/bzImage
vmlinux
System.map
include/config/kernel.release
```

Two ELF/bzImage validators prove x86_64, expected release, no unexpected
build path, no modules and no appended data. Every output has a raw SHA-256,
byte length and `file_mode` in `KernelArtifactBindingV2`.

## 8. Deterministic initramfs

The archive schema is `TetraInitramfsNewcV3`. Compression is exactly
`NONE`. The file is `initramfs.cpio`. Host cpio, gzip, xz, zstd and lz4
reject.

All seven executable payloads and root `init` are static x86_64 ET_EXEC,
have no `PT_INTERP` or `DT_NEEDED`, and pass two source-disjoint ELF
parsers. Their sources, build commands, tool closure, complete bytes, size,
SHA-256, build ID, fs-verity descriptor and measurement are distinct required
rows of `P316GuestPayloadManifestV3`. One executable cannot satisfy two
roles. The P316 roles are exactly:

```text
AuthorityCoordinatorV4
TetraAuthorityConstructorV4
AuthorityRustProducerV3
AuthorityGoReplayerV4
AuthorityComparatorARustNoStdV1
AuthorityComparatorBStaticGoV1
TetraCellRunnerV3
TetraGuestInitV3
```

Entries are exactly the following 138 rows. The numeric range is expanded
before hashing; it is not a producer choice.

```text
001 .                                      DIR 0040755 GENERATED
002 bin                                    DIR 0040755 GENERATED
003 bin/authority-comparator-a-rust        REG 0100555 EXECUTABLE
004 bin/authority-comparator-b-go          REG 0100555 EXECUTABLE
005 bin/authority-constructor-v4           REG 0100555 EXECUTABLE
006 bin/authority-coordinator-v4           REG 0100555 EXECUTABLE
007 bin/authority-go-replayer-v4           REG 0100555 EXECUTABLE
008 bin/authority-rust-producer-v3         REG 0100555 EXECUTABLE
009 bin/tetra-cell-runner                  REG 0100555 EXECUTABLE
010 data                                   DIR 0040755 GENERATED
011 data/authority-role-fd-manifest-v1.jcs REG 0100444 ROLE_MANIFEST
012 data/roles                             DIR 0040755 GENERATED
013 data/roles/role-001.jcs REG 0100444 ROLE_OBJECT
014 data/roles/role-002.jcs REG 0100444 ROLE_OBJECT
015 data/roles/role-003.jcs REG 0100444 ROLE_OBJECT
016 data/roles/role-004.jcs REG 0100444 ROLE_OBJECT
017 data/roles/role-005.jcs REG 0100444 ROLE_OBJECT
018 data/roles/role-006.jcs REG 0100444 ROLE_OBJECT
019 data/roles/role-007.jcs REG 0100444 ROLE_OBJECT
020 data/roles/role-008.jcs REG 0100444 ROLE_OBJECT
021 data/roles/role-009.jcs REG 0100444 ROLE_OBJECT
022 data/roles/role-010.jcs REG 0100444 ROLE_OBJECT
023 data/roles/role-011.jcs REG 0100444 ROLE_OBJECT
024 data/roles/role-012.jcs REG 0100444 ROLE_OBJECT
025 data/roles/role-013.jcs REG 0100444 ROLE_OBJECT
026 data/roles/role-014.jcs REG 0100444 ROLE_OBJECT
027 data/roles/role-015.jcs REG 0100444 ROLE_OBJECT
028 data/roles/role-016.jcs REG 0100444 ROLE_OBJECT
029 data/roles/role-017.jcs REG 0100444 ROLE_OBJECT
030 data/roles/role-018.jcs REG 0100444 ROLE_OBJECT
031 data/roles/role-019.jcs REG 0100444 ROLE_OBJECT
032 data/roles/role-020.jcs REG 0100444 ROLE_OBJECT
033 data/roles/role-021.jcs REG 0100444 ROLE_OBJECT
034 data/roles/role-022.jcs REG 0100444 ROLE_OBJECT
035 data/roles/role-023.jcs REG 0100444 ROLE_OBJECT
036 data/roles/role-024.jcs REG 0100444 ROLE_OBJECT
037 data/roles/role-025.jcs REG 0100444 ROLE_OBJECT
038 data/roles/role-026.jcs REG 0100444 ROLE_OBJECT
039 data/roles/role-027.jcs REG 0100444 ROLE_OBJECT
040 data/roles/role-028.jcs REG 0100444 ROLE_OBJECT
041 data/roles/role-029.jcs REG 0100444 ROLE_OBJECT
042 data/roles/role-030.jcs REG 0100444 ROLE_OBJECT
043 data/roles/role-031.jcs REG 0100444 ROLE_OBJECT
044 data/roles/role-032.jcs REG 0100444 ROLE_OBJECT
045 data/roles/role-033.jcs REG 0100444 ROLE_OBJECT
046 data/roles/role-034.jcs REG 0100444 ROLE_OBJECT
047 data/roles/role-035.jcs REG 0100444 ROLE_OBJECT
048 data/roles/role-036.jcs REG 0100444 ROLE_OBJECT
049 data/roles/role-037.jcs REG 0100444 ROLE_OBJECT
050 data/roles/role-038.jcs REG 0100444 ROLE_OBJECT
051 data/roles/role-039.jcs REG 0100444 ROLE_OBJECT
052 data/roles/role-040.jcs REG 0100444 ROLE_OBJECT
053 data/roles/role-041.jcs REG 0100444 ROLE_OBJECT
054 data/roles/role-042.jcs REG 0100444 ROLE_OBJECT
055 data/roles/role-043.jcs REG 0100444 ROLE_OBJECT
056 data/roles/role-044.jcs REG 0100444 ROLE_OBJECT
057 data/roles/role-045.jcs REG 0100444 ROLE_OBJECT
058 data/roles/role-046.jcs REG 0100444 ROLE_OBJECT
059 data/roles/role-047.jcs REG 0100444 ROLE_OBJECT
060 data/roles/role-048.jcs REG 0100444 ROLE_OBJECT
061 data/roles/role-049.jcs REG 0100444 ROLE_OBJECT
062 data/roles/role-050.jcs REG 0100444 ROLE_OBJECT
063 data/roles/role-051.jcs REG 0100444 ROLE_OBJECT
064 data/roles/role-052.jcs REG 0100444 ROLE_OBJECT
065 data/roles/role-053.jcs REG 0100444 ROLE_OBJECT
066 data/roles/role-054.jcs REG 0100444 ROLE_OBJECT
067 data/roles/role-055.jcs REG 0100444 ROLE_OBJECT
068 data/roles/role-056.jcs REG 0100444 ROLE_OBJECT
069 data/roles/role-057.jcs REG 0100444 ROLE_OBJECT
070 data/roles/role-058.jcs REG 0100444 ROLE_OBJECT
071 data/roles/role-059.jcs REG 0100444 ROLE_OBJECT
072 data/roles/role-060.jcs REG 0100444 ROLE_OBJECT
073 data/roles/role-061.jcs REG 0100444 ROLE_OBJECT
074 data/roles/role-062.jcs REG 0100444 ROLE_OBJECT
075 data/roles/role-063.jcs REG 0100444 ROLE_OBJECT
076 data/roles/role-064.jcs REG 0100444 ROLE_OBJECT
077 data/roles/role-065.jcs REG 0100444 ROLE_OBJECT
078 data/roles/role-066.jcs REG 0100444 ROLE_OBJECT
079 data/roles/role-067.jcs REG 0100444 ROLE_OBJECT
080 data/roles/role-068.jcs REG 0100444 ROLE_OBJECT
081 data/roles/role-069.jcs REG 0100444 ROLE_OBJECT
082 data/roles/role-070.jcs REG 0100444 ROLE_OBJECT
083 data/roles/role-071.jcs REG 0100444 ROLE_OBJECT
084 data/roles/role-072.jcs REG 0100444 ROLE_OBJECT
085 data/roles/role-073.jcs REG 0100444 ROLE_OBJECT
086 data/roles/role-074.jcs REG 0100444 ROLE_OBJECT
087 data/roles/role-075.jcs REG 0100444 ROLE_OBJECT
088 data/roles/role-076.jcs REG 0100444 ROLE_OBJECT
089 data/roles/role-077.jcs REG 0100444 ROLE_OBJECT
090 data/roles/role-078.jcs REG 0100444 ROLE_OBJECT
091 data/roles/role-079.jcs REG 0100444 ROLE_OBJECT
092 data/roles/role-080.jcs REG 0100444 ROLE_OBJECT
093 data/roles/role-081.jcs REG 0100444 ROLE_OBJECT
094 data/roles/role-082.jcs REG 0100444 ROLE_OBJECT
095 data/roles/role-083.jcs REG 0100444 ROLE_OBJECT
096 data/roles/role-084.jcs REG 0100444 ROLE_OBJECT
097 data/roles/role-085.jcs REG 0100444 ROLE_OBJECT
098 data/roles/role-086.jcs REG 0100444 ROLE_OBJECT
099 data/roles/role-087.jcs REG 0100444 ROLE_OBJECT
100 data/roles/role-088.jcs REG 0100444 ROLE_OBJECT
101 data/roles/role-089.jcs REG 0100444 ROLE_OBJECT
102 data/roles/role-090.jcs REG 0100444 ROLE_OBJECT
103 data/roles/role-091.jcs REG 0100444 ROLE_OBJECT
104 data/roles/role-092.jcs REG 0100444 ROLE_OBJECT
105 data/roles/role-093.jcs REG 0100444 ROLE_OBJECT
106 data/roles/role-094.jcs REG 0100444 ROLE_OBJECT
107 data/roles/role-095.jcs REG 0100444 ROLE_OBJECT
108 data/roles/role-096.jcs REG 0100444 ROLE_OBJECT
109 data/roles/role-097.jcs REG 0100444 ROLE_OBJECT
110 data/roles/role-098.jcs REG 0100444 ROLE_OBJECT
111 data/roles/role-099.jcs REG 0100444 ROLE_OBJECT
112 data/roles/role-100.jcs REG 0100444 ROLE_OBJECT
113 data/roles/role-101.jcs REG 0100444 ROLE_OBJECT
114 data/roles/role-102.jcs REG 0100444 ROLE_OBJECT
115 data/roles/role-103.jcs REG 0100444 ROLE_OBJECT
116 data/roles/role-104.jcs REG 0100444 ROLE_OBJECT
117 data/roles/role-105.jcs REG 0100444 ROLE_OBJECT
118 data/roles/role-106.jcs REG 0100444 ROLE_OBJECT
119 data/roles/role-107.jcs REG 0100444 ROLE_OBJECT
120 data/roles/role-108.jcs REG 0100444 ROLE_OBJECT
121 data/roles/role-109.jcs REG 0100444 ROLE_OBJECT
122 data/roles/role-110.jcs REG 0100444 ROLE_OBJECT
123 data/roles/role-111.jcs REG 0100444 ROLE_OBJECT
124 data/roles/role-112.jcs REG 0100444 ROLE_OBJECT
125 data/roles/role-113.jcs REG 0100444 ROLE_OBJECT
126 data/roles/role-114.jcs REG 0100444 ROLE_OBJECT
127 data/roles/role-115.jcs REG 0100444 ROLE_OBJECT
128 data/roles/role-116.jcs REG 0100444 ROLE_OBJECT
129 data/roles/role-117.jcs REG 0100444 ROLE_OBJECT
130 data/roles/role-118.jcs REG 0100444 ROLE_OBJECT
131 data/roles/role-119.jcs REG 0100444 ROLE_OBJECT
132 data/roles/role-120.jcs REG 0100444 ROLE_OBJECT
133 dev                                    DIR 0040755 GENERATED
134 init                                   REG 0100555 EXECUTABLE
135 proc                                   DIR 0040555 GENERATED
136 run                                    DIR 0040755 GENERATED
137 sys                                    DIR 0040555 GENERATED
138 tmp                                    DIR 0041777 GENERATED
```

Role objects are exactly `AuthorityRoleObjectV4` ordinals one through 120.
Row `12+n` has path `data/roles/role-NNN.jcs`, where both `n` and
`NNN` are the same one-based ordinal and `NNN` is three decimal digits.
The request may declare a prefix of one through 120 roles. Unused suffix
objects are canonical `UNASSIGNED` objects bound to the same request and
cannot grant a right. Deleting suffix rows, sparse numbering, or treating a
role as an executable rejects. This keeps archive layout fixed while P316
retains the exact one-to-120 capability bound.

`AuthorityRoleFdManifestV1` binds request, P316 plan, every role object,
declared role count, the unused suffix, rights count, FD ordinal and object
digest. Its role rows are contiguous. The manifest is FD 3 at target release;
declared roles occupy FDs 4 through `3+role_count`. No suffix object is sent.
The last possible role FD is 123.

The immutable guest image authority is descriptor-only:

```text
init opens and verifies coordinator              source FD 192
init opens and verifies constructor              source FD 193
init opens and verifies Rust target              source FD 194
init opens and verifies Go target                source FD 195
init opens and verifies comparator A             source FD 196
init opens and verifies comparator B             source FD 197
init opens and verifies cell runner               source FD 198
init opens and verifies role manifest             source FD 199
init opens and verifies roles 001..120            source FDs 200..319
init execs coordinator                            execveat FD 192
coordinator duplicates constructor for child      FD 127
coordinator duplicates selected target for child  FD 125
coordinator sends manifest and declared roles      FDs 3..123
```

The coordinator uses the Rust target for Rust-A and Rust-B, then the Go target
for Go-A and Go-B. Comparator A and comparator B independently compare every
byte, EOF and all six pairings of the four sealed spools. The launcher and
coordinator validate content digest, build ID, fs-verity identity, mount,
device and inode before any duplicate or `execveat(AT_EMPTY_PATH)`.
Namespace paths are diagnostic after the initial immutable-root lookup.
No executable role is collapsed into `tetra-cell-runner`, reopened by a
target, or selected from ambient `PATH`.

Raw path bytes determine archive order. Parents precede children. Symlinks,
hard links, device nodes, sockets, FIFOs, xattrs and ACLs reject.

Every member has newc magic `070701` and a 110-byte header. Eight-digit hex
uses lowercase digits and leading zeroes. `ino` is the ordinal. uid, gid,
device fields and check are zero. mtime is 1783987200. A directory has nlink
two and bytes zero. A file has nlink one and exact payload bytes.

`namesize` includes one NUL. Header plus name and file data each receive
zero padding to four-byte alignment. `TRAILER!!!` is the sole extra record,
has namesize 11, and has every other numeric field zero. Terminal zero padding
reaches one 512-byte boundary. No byte follows it.

`InitramfsEntryV3` has exactly:

```text
ordinal
path
kind
mode
payload_role
artifact_binding_id
ino
uid
gid
mtime
nlink
bytes
sha256
entry_id
```

`kind` is `DIR|REG`; `mode` is `newc_mode`; `payload_role` is
`GENERATED|EXECUTABLE|ROLE_MANIFEST|ROLE_OBJECT`. A generated directory
uses the SHA-256 of empty bytes and 64 zeroes for `artifact_binding_id`.
A regular row binds one immutable payload artifact.

`P316GuestPayloadManifestV3` has exactly:

```text
schema
p316_sha256
request_id
executable_row_count
executable_rows
role_manifest
role_row_count
role_rows
source_fd_row_count
source_fd_rows
constructor_child_fd
target_child_fd
target_manifest_fd
target_last_role_fd
manifest_id
```

Executable rows are the eight printed roles. Role rows are exactly 120.
Source-FD rows are exactly 128 and bind FDs 192 through 319. Child constants
are 127, 125, 3 and 123. Every artifact row binds path, mode, size, digest,
source manifest, build manifest, build ID, fs-verity descriptor, measurement,
mount, device and inode. The domain is
`tetra.p316-guest-payload-manifest.v3`.

`InitramfsManifestV3` has exactly:

```text
schema
format
compression
epoch
entry_count
entries
guest_payload_manifest
archive_bytes
archive_sha256
writer_a_interface_id
writer_b_interface_id
validator_a_interface_id
validator_b_interface_id
manifest_id
```

Entry count is 138. Domain is `tetra.initramfs-newc-manifest.v3`. Writer A
is a source-pinned Rust `no_std` newc engine. Writer B is a static Go newc
engine with a disjoint archive implementation. Both receive the same typed
manifest and immutable FDs, write without host cpio, and must emit equal
archive bytes and equal `InitramfsManifestV3` bytes. Parser A and parser B
independently reconstruct all 138 rows, every role binding, one trailer and
exact EOF. Two quiet reads of the accepted archive must match.

A different executable inode, collapsed role, missing role object, swapped
role ordinal, manifest/FD disagreement, writer inequality, parser inequality,
trailing byte or path reopen rejects before a guest boot.

## 9. Deterministic ext4 and fs-verity

Each cell has this exact 1 GiB seed recipe:

```text
disk_bytes=1073741824
block_bytes=4096
block_count=262144
inode_bytes=256
inode_count=8192
reserved_percent=0
label=TETRA-MAT-V1
mountpoint=/data
journal_mebibytes=64
```

The corrected six values are:

```text
LL-K8 UUID=68e0a06e-b72f-4243-8331-3287b89ba946
LL-K8 seed=1714e9c8-c60f-4988-88d8-f007f27d2bfe
LL-K9 UUID=7c2af8dc-d6c2-4c5d-8f52-11282b186392
LL-K9 seed=a1c1a4d7-b4cc-4675-b93a-21fa85a8cd93
LL-K10 UUID=6018bf6d-bcaf-415e-87b1-4df01eb191ac
LL-K10 seed=1bdedccd-0305-48be-8175-e2e8776985c3
```

UUID raw preimage is:

```text
SHA256("tetra.materialization.ext4.uuid.v1" || U8(0) || ASCII(cell))
```

Hash-seed raw preimage replaces `uuid` with `hash-seed`. The first 16 bytes
are taken, then RFC 4122 version-four and variant bits replace the indicated
bits. GNU SHA-256 and OpenSSL independently reproduce all six printed values.

The exact raw digests are:

```text
LL-K8 UUID raw=
68e0a06eb72fe24303313287b89ba94663b287fb1a11c509d636fd0a2f01a58e
LL-K8 seed raw=
1714e9c8c60f498808d8f007f27d2bfe100dd2d1199f4d1431f13f7bc276c806
LL-K9 UUID raw=
7c2af8dcd6c2dc5dcf5211282b1863928adff9bc37b7cd4eddf3c7e7314a3894
LL-K9 seed raw=
a1c1a4d7b4cc6675793a21fa85a8cd93527068649727aad1caefe7463d8771ee
LL-K10 UUID raw=
6018bf6dbcafb15e87b14df01eb191ac7e679439e0295cfe107fc0226b6b6043
LL-K10 seed raw=
1bdedccd030518be4175e2e8776985c3fb3b8d6baa6e0730c63d46833a34916f
```

The producer creates a fully allocated zero-filled 0600 regular file with
`O_CREAT|O_EXCL`. Sparse extents, reflinks and copy-on-write sharing reject.
`SOURCE_DATE_EPOCH=1783987200`, `TZ=UTC`, locale C, umask 0022 and
`MKE2FS_CONFIG=/dev/null` are exact.

The mke2fs argv is:

```text
/proc/self/fd/5/bin/mke2fs
-t
ext4
-b
4096
-I
256
-N
8192
-m
0
-L
TETRA-MAT-V1
-M
/data
-U
CELL_UUID
-O
EXT4_FEATURES_V2
-E
CELL_EXTENDED_OPTIONS
-J
size=64
-F
/proc/self/fd/11
262144
```

`CELL_UUID` is the exact selected table UUID. `EXT4_FEATURES_V2` is one token
formed by joining this exact order with commas:

```text
none
has_journal
ext_attr
dir_index
filetype
extent
64bit
flex_bg
sparse_super
large_file
huge_file
dir_nlink
extra_isize
metadata_csum
verity
```

The three exact `CELL_EXTENDED_OPTIONS` tokens are:

```text
LL-K8=
nodiscard,lazy_itable_init=0,lazy_journal_init=0,
hash_seed=1714e9c8-c60f-4988-88d8-f007f27d2bfe,
root_owner=0:0,root_perms=0755

LL-K9=
nodiscard,lazy_itable_init=0,lazy_journal_init=0,
hash_seed=a1c1a4d7-b4cc-4675-b93a-21fa85a8cd93,
root_owner=0:0,root_perms=0755

LL-K10=
nodiscard,lazy_itable_init=0,lazy_journal_init=0,
hash_seed=1bdedccd-0305-48be-8175-e2e8776985c3,
root_owner=0:0,root_perms=0755
```

Each displayed three-line value is concatenated without a byte between lines.
No warning is accepted. The producer then runs:

```text
e2fsck -fn /proc/self/fd/11
dumpe2fs -h /proc/self/fd/11
```

Two structured parsers agree on every recipe field and clean state. Two seed
builds per cell are byte-identical. One-bit UUID or seed mutation returns
`EXT4_LAYOUT_MISMATCH`.

### 9.1 Private writable instance

The seed is never booted. Each run receives an O_EXCL, fully allocated,
positional copy. Source and destination raw SHA-256 must agree before QEMU.
The file and parent are fsynced. FICLONE, `copy_file_range`, sparse copying
and shared backing are forbidden. No instance is reused.

The guest mount options are exactly:

```text
rw,nosuid,nodev,noexec,noatime,nodiratime,errors=remount-ro,
data=ordered,barrier=1,commit=1
```

The displayed two lines form one comma-joined token. The init process mounts
proc, sysfs and devtmpfs first, validates label and UUID, and rejects any
pre-existing materialization object.

Every output file follows this order:

1. `openat2` under `/data` with `O_CREAT|O_EXCL|O_WRONLY`, mode 0600;
2. write all bytes, `fdatasync`, verify size and raw SHA-256, then close;
3. reopen once read-only and prove that no writable FD remains;
4. enable fs-verity version 1, SHA-256, block 4096 and zero salt/signature;
5. read the complete fs-verity descriptor;
6. measure the exact 32-byte fs-verity file digest;
7. require `STATX_ATTR_VERITY` and a second read-only byte replay;
8. chmod 0444, fsync file and ancestors, then call `syncfs`.

Enabling after chmod or while a writable FD exists rejects. A post-enable
writable open must fail with `EPERM`.

The descriptor has version one, SHA-256, log block size 12, zero salt and
signature sizes, exact data size, a 32-byte root hash, zero root-hash padding
and zero reserved bytes. Raw SHA-256, measured digest, root hash and descriptor
SHA-256 are distinct fields.

After the last result the guest calls `syncfs`, remounts read-only, unmounts
cleanly and enters the shutdown protocol in section 11. Host disk reads are
not authoritative until QEMU has exited and its writer is closed.

fs-verity does not authenticate a publisher, bind a pathname, protect ext4
metadata, make the image immutable or prove host/guest reader independence.

## 10. Exact QEMU 11.0.2 closure

QEMU is built twice from the source in section 2. The only configure argv is:

```text
/proc/self/fd/5/bin/bash
/proc/self/fd/4/configure
--target-list=x86_64-softmmu
--enable-kvm
--disable-tcg
```

The build root is private, `PKG_CONFIG_LIBDIR` names only the pinned toolchain
root, and the complete environment is recorded in `QemuBuildManifestV2`.
Every configure probe reads only declared compiler, loader, DSO, header and
resource rows. The exact build argv is:

```text
/proc/self/fd/5/bin/make
-C
/proc/self/fd/7/work/qemu-build-a
-j1
V=1
qemu-system-x86_64
```

The second build changes only `qemu-build-a` to `qemu-build-b`. Both binaries,
configure summaries, Meson option maps and expanded command traces agree.
KVM must be enabled and TCG disabled.

The QEMU tree pins SeaBIOS gitlink:

```text
b52ca86e094d19b58e2304417787e96b940e39c6
```

Two SeaBIOS roots run the source `defconfig` and single-job build under the
pinned GCC/binutils closure. The complete generated `.config` and expanded
commands enter `SeaBiosBuildManifestV2`. Both roots produce the same exact
`bios-256k.bin` bytes.

The QEMU option-ROM build receives exact `CC`, `OBJCOPY`, `PYTHON`,
`TOPSRC_DIR`, `TARGET_DIR`, empty `EXTRA_CFLAGS` and `V=1`. Its only target
argv is:

```text
/proc/self/fd/5/bin/make
-f
/proc/self/fd/4/pc-bios/optionrom/Makefile
-C
/proc/self/fd/7/work/optionrom-a
-j1
V=1
linuxboot_dma.bin
kvmvapic.bin
```

`optionrom-b` changes only its private root. The Makefile-fixed pipeline uses
GCC, objcopy and `scripts/signrom.py`; both roots must agree on expanded
commands and both output files.

### 10.1 Immutable resource set

The accepted resource set has exactly three rows:

```text
01 bios-256k.bin    FIRMWARE FD6_DIRECT
02 kvmvapic.bin     OPTION_ROM FD9_LOOKUP
03 linuxboot_dma.bin OPTION_ROM FD9_LOOKUP
```

The set is sorted by logical name in its manifest; the printed ordinal is the
normative manifest order. `bios-256k.bin` comes from the pinned SeaBIOS build.
The other two come from the pinned QEMU option-ROM build.

FD 9 is an immutable directory containing exactly:

```text
kvmvapic.bin
linuxboot_dma.bin
```

Both are 0444 regular files. The directory and its parent chain are 0555.
There is no symlink, mount crossing, extra entry or writable description.
Each file receives future exact bytes, SHA-256, build ID, inode binding and
two quiet-read receipts in `QemuResourceManifestV2`.

Official QEMU 11.0.2 `hw/i386/vapic.c` registers `kvmvapic.bin` when the VAPIC
device is realized. `-nodefaults` does not remove that read. Direct kernel
boot registers `linuxboot_dma.bin`. Therefore all three rows are mandatory.

The normalized resource read trace contains exactly three successful rows:

```text
bios-256k.bin     source_fd=6 lookup=DIRECT_FD
kvmvapic.bin      source_fd=9 lookup=QEMU_DATA_DIR
linuxboot_dma.bin source_fd=9 lookup=QEMU_DATA_DIR
```

Each row binds logical name, resolved mount ID, device, inode, offset ranges,
total bytes, read count, raw SHA-256 and resource binding ID. A fourth
resource read, a missing row, a partial read or an inode mismatch returns
`QEMU_FIRMWARE_MISMATCH`.

### 10.2 Host profile, FD table and argv

Each host class has one `HostKvmProfileV2`. It binds vendor, family, model,
stepping, microcode, `/dev/kvm` major/minor, KVM API version, extensions,
normalized CPUID, MSRs, kernel release, mitigations and profile ID. Intel
cannot satisfy AMD or conversely.

The QEMU child FD table is exactly:

```text
fd access purpose
0  R      closed /dev/null
1  W      bounded serial log
2  W      bounded diagnostic log
3  R      bzImage
4  R      initramfs.cpio
5  RW     private ext4 instance, exclusive
6  R      bios-256k.bin
7  RW     connected AF_UNIX SOCK_STREAM control
8  RW     connected AF_UNIX SOCK_STREAM QMP
9  O_PATH immutable data directory with two option ROMs
```

Every other FD is closed before exec. Umask is 0077. PATH is absent.
`execveat` uses the already-open QEMU executable FD. The exact argv is:

```text
qemu-system-x86_64
-name
tetra-mat-LL-K8,debug-threads=on
-machine
pc-q35-11.0,accel=kvm,usb=off,vmport=off,dump-guest-core=off
-accel
kvm
-cpu
host,migratable=off
-smp
2,sockets=1,dies=1,cores=2,threads=1
-m
1536M
-nodefaults
-no-user-config
-display
none
-vga
none
-parallel
none
-monitor
none
-chardev
stdio,id=serial0,mux=off,signal=off
-serial
chardev:serial0
-chardev
socket,id=ctl0,fd=7
-device
virtio-serial-pci,id=vserial0,max_ports=1
-device
virtserialport,chardev=ctl0,name=org.tetra.materialization.v2
-chardev
socket,id=qmp0,fd=8
-mon
chardev=qmp0,mode=control
-blockdev
FILE_BLOCKDEV_V2
-blockdev
driver=raw,node-name=matraw,file=matfile,read-only=off
-device
virtio-blk-pci,drive=matraw,id=matdisk,write-cache=off
-global
virtio-blk-pci.serial=TETRA-MAT-V1
-kernel
/proc/self/fd/3
-initrd
/proc/self/fd/4
-append
KERNEL_CMDLINE_V2
-rtc
base=2026-07-14T00:00:00,clock=vm,driftfix=none
-no-reboot
-no-shutdown
-nic
none
-sandbox
QEMU_SANDBOX_V2
-bios
/proc/self/fd/6
-L
/proc/self/fd/9
```

`FILE_BLOCKDEV_V2` is one token made by concatenating these lines:

```text
driver=file,node-name=matfile,filename=/proc/self/fd/5,
aio=threads,locking=on,cache.direct=on,cache.no-flush=off
```

`QEMU_SANDBOX_V2` is one token made the same way:

```text
on,obsolete=deny,elevateprivileges=deny,
spawn=deny,resourcecontrol=deny
```

`KERNEL_CMDLINE_V2` joins these lines with one ASCII space:

```text
console=ttyS0,115200n8
earlycon=uart,io,0x3f8,115200n8
panic=-1
oops=panic
nokaslr
init=/init
random.trust_cpu=off
tetra.cell=LL-K8
tetra.protocol=2
```

Only the cell changes in `-name`, command line and bound artifacts. No NIC,
VGA, USB, audio, balloon, entropy device, SCSI, IDE disk, floppy, monitor,
graphical display, TCG or alternate firmware is allowed.

QMP `query-machines`, `query-kvm`, `query-cpus-fast` and `query-block` must
prove the selected machine, active KVM, two CPUs and one writable raw node.

## 11. Boot and exact shutdown protocol

The control stream contains only 4096-byte `TetraBootFrameV2` records.
Integers are little-endian. Offsets are:

```text
0..7     ASCII TMATV2 followed by two NUL bytes
8..9     version u16, exactly 2
10..11   type u16
12..15   flags u32, exactly 0
16..23   sequence u64
24..27   payload_len u32, 0..4032
28..31   reserved u32, exactly 0
32..63   SHA-256 of payload bytes
64..4095 payload followed by zero padding
```

Types and directions are exact:

```text
1   READY             guest_to_host
2   REQUEST           host_to_guest
3   RESULT            guest_to_host
4   SHUTDOWN_REQUEST  host_to_guest
5   SHUTDOWN_ACK      guest_to_host
255 ERROR             either declared direction
```

Each direction has its own sequence, starting at one and increasing by one.
The successful sequence is:

```text
guest_to_host 1 READY
host_to_guest 1 REQUEST
guest_to_host 2 RESULT
host_to_guest 2 SHUTDOWN_REQUEST
guest_to_host 3 SHUTDOWN_ACK
```

Payloads are strict JCS without LF. Short or long frames, nonzero padding,
unrecognized types, sequence drift, digest mismatch or schema drift reject.

`ReadyPayloadV2` has exactly:

```text
schema direction type sequence cell landlock_abi kernel_release
config_bytes_sha256 bzimage_sha256 initramfs_sha256 disk_uuid
boot_nonce ready_id
```

`RequestPayloadV2` has exactly:

```text
schema direction type sequence cell request_id expected_landlock_abi
expected_errata_set_id operation_set_id input_manifest_id
deadline_boottime_ns request_frame_id
```

`ResultPayloadV2` has exactly:

```text
schema direction type sequence cell request_id landlock_abi
errata_set_id behavior_result_id verity_manifest_id serial_sha256
status result_frame_id
```

Directions and type strings equal their frame table rows. READY ABI is 8, 9
or 10 for the selected cell. RESULT status is exactly `SUCCESS|FAILURE`.

### 11.1 Shutdown request

`ShutdownRequestPayloadV2` has exactly:

```text
schema
direction
type
sequence
cell
request_id
final_sync_id
phase
deadline_boottime_ns
shutdown_request_id
```

Values are exact:

```text
schema=ShutdownRequestPayloadV2
direction=host_to_guest
type=SHUTDOWN_REQUEST
sequence=2
phase=REQUEST_POWERDOWN
```

Its custom preimage is:

```text
body=JCS(the object without shutdown_request_id)
shutdown_request_id=SHA256(
  "tetra.shutdown-request.v2" || U8(0) ||
  U64BE(len(body)) || body
)
```

The deadline is the parent's exact absolute `CLOCK_BOOTTIME` nanoseconds and
is strictly later than request transmission by 10,000,000,000 ns.

### 11.2 Shutdown acknowledgment

`ShutdownAckPayloadV2` has exactly:

```text
schema
direction
type
sequence
cell
request_id
final_sync_id
shutdown_request_id
phase
status
guest_boottime_ns
shutdown_ack_id
```

Values are exact:

```text
schema=ShutdownAckPayloadV2
direction=guest_to_host
type=SHUTDOWN_ACK
sequence=3
phase=READY_TO_POWERDOWN
status=SHUTDOWN_READY
```

Its custom preimage is:

```text
body=JCS(the object without shutdown_ack_id)
shutdown_ack_id=SHA256(
  "tetra.shutdown-ack.v2" || U8(0) ||
  U64BE(len(body)) || body
)
```

The IDs, cell and `final_sync_id` must equal the accepted request state.
`guest_boottime_ns` is no later than the request deadline.

The guest performs final `syncfs`, read-only remount and clean unmount before
serializing the acknowledgment. After the complete frame is written, it calls
poweroff. The host accepts the acknowledgment, waits for QMP STOP, sends QMP
quit, waits for QEMU exit, closes the disk writer, then runs `e2fsck -fn`.

The exact shutdown failures are:

```text
SHUTDOWN_REQUEST_MISSING
SHUTDOWN_DIRECTION_INVALID
SHUTDOWN_ACK_MISSING
SHUTDOWN_ACK_LOST
SHUTDOWN_ACK_TIMEOUT
SHUTDOWN_ACK_INVALID
SHUTDOWN_STOP_TIMEOUT
SHUTDOWN_EXIT_TIMEOUT
SHUTDOWN_UNCLEAN
```

Missing means that the next complete state transition omits the required
frame. Wrong direction maps to `SHUTDOWN_DIRECTION_INVALID`. One through 4095
ack bytes followed by EOF maps to `SHUTDOWN_ACK_LOST`. No ack byte by the
absolute deadline maps to `SHUTDOWN_ACK_TIMEOUT`. A complete wrong-key,
wrong-type, wrong-phase, wrong-status, wrong-sequence or wrong-ID ack maps to
`SHUTDOWN_ACK_INVALID`. No failure is inferred from free text.

### 11.3 Deadlines and bounds

```text
QMP greeting after exec                 5 seconds
READY after exec                       30 seconds
RESULT after REQUEST                  120 seconds
SHUTDOWN_ACK after request             10 seconds
QMP STOP after acknowledgment          10 seconds
QEMU exit after QMP quit               10 seconds
absolute producer run                 180 seconds
serial bytes                     16777216
diagnostic bytes                  4194304
QMP bytes                         1048576
control frames                         128
```

On a deadline the parent sends QMP quit, waits two seconds, sends SIGTERM,
waits two seconds, sends SIGKILL through the pidfd, kills the cgroup and reaps
the child. The instance is nonaccepting.

## 12. Host-global lease, owner, journal and recovery

One descriptor-rooted host-global admission domain covers the complete
six-run request. The trusted launcher supplies:

```text
FD 10  O_RDWR|O_CLOEXEC canonical immutable admission-lock inode
FD 11  R current host boot-id bytes
FD 12  O_PATH delegated cgroup-v2 recovery root
FD 14  O_PATH canonical journal-v2 directory
FD 15  O_PATH canonical leases-v2 directory
FD 16  O_PATH canonical quarantine-v2 directory
```

The six descriptors are opened before the producer exists. Their launcher
receipt binds mount ID, major/minor device, inode, generation, file-handle
digest, mode, owner, open flags and expected content digest where content
exists. The lock parent is owned by the launcher, is not producer-writable,
and is in the accepted immutable host profile. Journal, lease and quarantine
objects are created only through FDs 14, 15 and 16.

NFS, overlay, tmpfs, unsupported fsync, missing OFD locks, missing
`RENAME_NOREPLACE`, unstable file handles or a host-profile identity
mismatch rejects before allocation.

### 12.1 Immutable descriptor-only admission lease

`HostAdmissionAnchorV3` has exactly:

```text
schema
host_profile_id
admission_domain_id
mount_id
device_major
device_minor
inode
inode_generation
file_handle_sha256
content_bytes
content_sha256
fsverity_descriptor_sha256
fsverity_measurement
lock_start
lock_length
anchor_id
```

The lock range is exactly `l_whence=SEEK_SET`, `l_start=0`, `l_len=1`.
The anchor is one root-owned mode-0600 regular, one-link, zero-byte,
non-set-ID, non-capability file. Both fs-verity fields are 64 zeroes because
an fs-verity file cannot supply the writable description required by an OFD
write lock. The launcher performs two
quiet reads, verifies the canonical host-profile identity and passes the
already-open FD 10. The producer repeats `fstat`, file-handle and content
checks and uses nonblocking `F_OFD_SETLK` directly on FD 10.

Before acquiring the lock, the producer installs a seccomp rule that rejects
`write`, `writev`, `pwrite64`, `pwritev`, `ftruncate`, writable mmap and
mutation ioctls when their FD argument is 10. `fcntl` lock operations remain
allowed. Thus the passed O_RDWR description can lock but cannot mutate the
anchor through producer code.

The producer never calls `open`, `openat`, `openat2` or `O_CREAT` for
the lock and never accepts a producer-selected lock root. A path is
diagnostic only. Replacement before the launcher open cannot match the
profile mount/device/inode/generation/file-handle/content/fs-verity tuple and
returns `ADMISSION_ROOT_MISMATCH`. Rename, unlink or replacement after the
open cannot alter the open description or OFD lock inode. A second launcher
must also match the same canonical tuple; a recreated pathname therefore
returns `ADMISSION_ROOT_MISMATCH`, not a second lease.

`EACCES` or `EAGAIN` from the one-byte OFD write lock returns
`ADMISSION_BUSY` before capacity checks, work names, owner publication or
disk allocation. The lock remains held through recovery, all six runs,
publication, terminal cleanup, owner archival and every parent fsync.
No child inherits FD 10. Closing the final producer reference releases it.

FD 11 contains exactly 36 lowercase canonical UUID bytes and no LF. Two
quiet reads must agree with the launcher's boot-ID receipt. PID is diagnostic;
the OFD lock and immutable owner object are liveness authority.

### 12.2 Durable owner publication before journal zero

`HostLeaseOwnerV2` has exactly:

```text
schema
request_id
run_id
boot_id
launcher_instance_id
host_profile_id
admission_anchor_id
lock_mount_id
lock_device_major
lock_device_minor
lock_inode
lock_inode_generation
lock_start
lock_length
producer_exec_binding_id
producer_pid
process_start_ticks
journal_directory_id
leases_directory_id
created_boottime_ns
owner_state
owner_id
```

`owner_state` is exactly `ACTIVE`. The identity domain is
`tetra.host-lease-owner.v2`. `owner_id` is the default section 5 identity
over all preceding keys. The final leaf is exactly
`leases-v2/<owner_id>.jcs`; because FD 15 already names `leases-v2`, the
producer passes only `<owner_id>.jcs` to descriptor-relative syscalls.

Owner publication is exactly:

```text
1 construct and validate complete HostLeaseOwnerV2 bytes
2 create .owner-<owner_id>.tmp with O_WRONLY|O_EXCL|O_CLOEXEC, mode 0600
3 write all bytes; fdatasync; pread twice through a read-only duplicate
4 require both reads equal expected bytes, size and owner_id
5 renameat2 temp to <owner_id>.jcs with RENAME_NOREPLACE
6 fsync FD 15
7 open final leaf beneath FD 15 with no-follow/beneath constraints
8 read twice and revalidate bytes, inode, owner_id and directory binding
9 only then create the request journal and ordinal zero
```

A final-name collision is accepted only as crash replay when both quiet reads
equal the exact expected owner bytes and the same inode was observed in the
pending transaction. Different bytes return `RECOVERY_AMBIGUOUS`. Owner
publication never uses overwrite, exchange, append or in-place mutation.

### 12.3 Durable journal

The request journal leaf is exactly `run-<request_id>` under FD 14. It is
created with `mkdirat`, mode 0700, only after the owner final leaf and FD 15
fsync are durable. Every state change appends one `O_EXCL` regular file
named by a 20-digit decimal ordinal plus `.jcs`. A state file is 0600 strict
JCS. The producer writes all bytes, calls `fdatasync`, closes it and fsyncs
the journal directory before performing the state effect. There is no
in-place journal rewrite or truncation.

`HostWorkJournalEntryV2` has exactly:

```text
schema
request_id
run_id
owner_id
owner_object_sha256
ordinal
state
cell
host_class
work_relpath
cgroup_relpath
disk_instance_id
staging_manifest_id
final_relpath
previous_entry_id
created_boottime_ns
entry_id
```

Every entry binds the same `owner_id` and exact owner-file raw SHA-256.
Ordinal zero cannot exist until the final owner object is durable. Before a
cell or host is selected its enum is `NONE`; absent IDs and relative paths
are exact empty strings, never null. The entry domain is
`tetra.host-work-journal-entry.v2`.

Journal states are exactly:

```text
LEASED
RECOVERY_COMPLETE
PREFLIGHT_RESERVED
BUILD_WORK_OPEN
SEEDS_DURABLE
INSTANCE_PREPARED
QEMU_RUNNING
GUEST_RESULT_DURABLE
QEMU_REAPED
INSTANCE_CLASSIFIED
RESULT_STAGED
PUBLISH_INTENT
PUBLISHED
CLEANUP_COMPLETE
ABORT_INTENT
ABORTED
```

Ordinals begin at zero and increase by one. `previous_entry_id` is empty
only at ordinal zero; otherwise it equals the preceding entry ID. Unlisted
edges reject. The six run rows repeat states from `INSTANCE_PREPARED`
through `INSTANCE_CLASSIFIED` in matrix order.

### 12.4 Owner classification and startup replay

After acquiring FD 10 and before preflight, the producer enumerates owner
objects through FD 15 and journals through FD 14 in raw ASCII order. For each
journal it validates the final owner object first, then the complete journal
hash chain. Classification is exactly:

```text
ACTIVE_SELF       held FD 10, expected owner ID, current boot, valid chain
STALE_SAME_BOOT   current boot, different valid owner, terminal/nonlive chain
STALE_PRIOR_BOOT  different well-formed boot, valid owner and chain
CORRUPT_OWNER     missing, malformed, substituted or mismatched owner/chain
```

A missing owner for any journal, corrupt owner bytes, owner-path substitution,
wrong owner digest, mixed owner IDs or a journal without ordinal zero is
`CORRUPT_OWNER`. It returns `RECOVERY_AMBIGUOUS` and prohibits capacity
reservation, work creation and allocation. A PID cannot override a class.

A durable owner with no journal is classified by boot ID as stale same-boot
or stale prior-boot, archived with reason `OWNER_NO_JOURNAL`, and never
adopted by a different request. The current invocation can resume its exact
owner only when its request, run, launcher, executable, lock tuple and bytes
all match.

For a state at or after `QEMU_RUNNING` and before `QEMU_REAPED`, recovery
opens the recorded cgroup under FD 12, writes `1` to `cgroup.kill`, waits
five seconds for `cgroup.events populated=0`, and proves no process holds
the recorded disk inode writable. Failure returns `RECOVERY_WRITER_LIVE`
and retains every byte.

### 12.5 Exact owner and journal crash cuts

Owner publication has these exact replay results:

```text
cut before temp creation
  no owner and no journal; restart owner publication
cut during temp write or before temp fdatasync
  validate exact temp name; unlink temp; fsync FD 15; restart
cut after temp fdatasync but before final rename
  re-read exact temp; complete rename and FD 15 fsync
cut after final rename but before FD 15 fsync
  exact final bytes cause FD 15 fsync; different bytes reject
cut after FD 15 fsync but before journal mkdir
  classify durable OWNER_NO_JOURNAL; archive; use a new owner
cut after journal mkdir but before ordinal zero
  exact owner plus empty journal emits ordinal zero
cut after ordinal-zero fdatasync but before journal-dir fsync
  exact ordinal zero causes journal-dir fsync; mismatch rejects
cut after journal-dir fsync
  replay from the durable owner-bound journal
```

Journal recovery uses this exact table:

```text
last durable state       recovery result
LEASED                   append ABORT_INTENT, then ABORTED
RECOVERY_COMPLETE        append ABORT_INTENT, then ABORTED
PREFLIGHT_RESERVED       release reservation; ABORTED
BUILD_WORK_OPEN          remove typed unsealed work; ABORTED
SEEDS_DURABLE            remove unpublished seed replicas; ABORTED
INSTANCE_PREPARED        verify no writer; delete instance; ABORTED
QEMU_RUNNING             kill/reap; quarantine instance; ABORTED
GUEST_RESULT_DURABLE     kill/reap; quarantine instance; ABORTED
QEMU_REAPED              classify disk; quarantine instance; ABORTED
INSTANCE_CLASSIFIED      remove partial request result; ABORTED
RESULT_STAGED            validate staging; remove it; ABORTED
PUBLISH_INTENT           replay final-name classification
PUBLISHED                validate canonical bytes; finish cleanup
CLEANUP_COMPLETE         archive owner and journal
ABORT_INTENT             finish the recorded recovery action
ABORTED                  prove no writer, partial output or live cgroup
```

At `PUBLISH_INTENT`, exact final bytes advance to `PUBLISHED`; absence
advances to `ABORTED`; different bytes return `OUTPUT_COLLISION`.
Recovery never overwrites or merges a final name. Every recovery action has a
durable intent and completion entry. A second crash repeats the same
idempotent classification.

### 12.6 Owner archive, removal and bounded retention

After `CLEANUP_COMPLETE` or verified terminal `ABORTED`, the producer
writes `HostLeaseOwnerTerminalV2` with owner ID, journal terminal ID, final
state, reason, completion boot ID, completion boottime and terminal ID.
It fsyncs the terminal object, moves the owner with
`RENAME_NOREPLACE` into fixed `leases-v2/archive`, and fsyncs both source
and archive directories. No active, corrupt or referenced owner is moved.

At most 64 complete terminal owner objects are retained, ordered by terminal
journal ordinal, completion boottime and owner ID. Before a 65th is archived,
the oldest eligible object is folded into
`HostLeaseOwnerRetentionAccumulatorV1`. The accumulator has a sequence,
previous accumulator ID, evicted owner ID, owner raw SHA-256, terminal ID,
journal archive ID, 64 Merkle-mountain-range peaks, and accumulator ID. Two
alternating no-replace checkpoint slots plus a one-byte generation selector
are written, read back and parent-fsynced before the exact archived owner is
unlinked and the archive parent is fsynced.

Removal requires terminal journal archive, no accepted-result reference, no
live cgroup, no writable disk holder, exact owner bytes and a durable
accumulator checkpoint. A crash before checkpoint durability retains the
owner. A crash after checkpoint durability repeats an idempotent exact-inode
unlink. Active or ambiguous owners never count as eviction candidates.
Archive bytes are bounded to 1,048,576 and terminal objects to 64; inability
to evict safely returns `CAPACITY_EXCEEDED` before new allocation.

### 12.7 Bounded quarantine

Quarantine contains at most two entries. Each directory is named by disk
instance ID and contains the disk plus `QuarantineReceiptV2`. The receipt
binds failure code, journal entry ID, owner ID, cell, host, inode, raw
SHA-256, byte length, creation boot ID, boottime and receipt ID.

Same-boot entries older than 86,400,000,000,000 ns are removed only after
proving no writer, no accepted reference and exact receipt bytes. Prior-boot
entries receive the same proof during startup recovery. Before a third entry,
the oldest safe entry by journal ordinal is removed and the parent is fsynced.
If neither is safely removable, `QUARANTINE_CAPACITY` rejects and no third
entry is created.

Quarantine never becomes seed, retry state, accepted evidence or input. Every
retry uses a new request ID and newly produced two-root seed bytes.

## 13. Closed schema graph

The scalar algebra in section 5 additionally defines:

```text
bool=JSON true|false
nonempty_array<T,N,M>=array of T with length N..M
exact_array<T,N>=array of T with length exactly N
```

Every schema below has `additionalProperties=false`. Every listed field is
required. The order printed here is schema order; JCS determines serialized
key order. A reference to another schema means the complete nested object,
not a naked digest, unless the field explicitly ends in `_id`.

### 13.1 Common artifact schemas

`ArtifactFileV2` has exactly:

```text
schema:ArtifactFileV2
path:relpath
bytes:u53
sha256:h64
mode:file_mode
producer_interface_id:token
replayer_interface_id:token
binding_id:h64
```

`ArtifactManifestRowV2` has exactly:

```text
schema:ArtifactManifestRowV2
ordinal:u16
logical_name:token
artifact:ArtifactFileV2
row_id:h64
```

`OrderedArtifactManifestV2` has exactly:

```text
schema:OrderedArtifactManifestV2
kind:EXECUTABLE|LOADER|DSO|UAPI|LOG|TRANSCRIPT|SOURCE|RESOURCE|READ_TRACE
row_count:u16
rows:nonempty_array<ArtifactManifestRowV2,1,65535>
manifest_id:h64
```

Ordinals are contiguous from one. Rows sort by ordinal and logical name.
`row_count` equals the array length. An artifact path occurs once in the
complete published tree.

`ReplayReceiptV2` has exactly:

```text
schema:ReplayReceiptV2
kind:CONFIG|KERNEL|INITRAMFS|EXT4|QEMU|SCHEMA
root_a_id:h64
root_b_id:h64
bytes_equal:bool
semantic_equal:bool
validator_a_id:h64
validator_b_id:h64
receipt_id:h64
```

Both Boolean fields must be true for an accepting result.

#### 13.1.1 Closed build and read-trace schemas

`BuildEnvironmentRowV3` has exactly:

```text
schema:BuildEnvironmentRowV3
ordinal:u16
name:token
value:token
row_id:h64
```

Rows sort by ordinal and name. Duplicate names reject.

`DeterministicBuildManifestV3` has exactly:

```text
schema:DeterministicBuildManifestV3
logical_product:PRODUCER|KERNEL|INITRAMFS|EXT4|QEMU|
  GUEST_INIT|COORDINATOR|CONSTRUCTOR|RUST_TARGET|GO_TARGET|
  COMPARATOR_A|COMPARATOR_B|CELL_RUNNER
accepted_toolchain_capsule:AcceptedNativeToolchainCapsuleBindingV3
source_manifest_id:h64
input_manifest:OrderedArtifactManifestV2
argv_count:u16
argv:nonempty_array<token,1,65535>
environment_count:u16
environment:nonempty_array<BuildEnvironmentRowV3,1,65535>
source_fd_manifest:OrderedArtifactManifestV2
output_manifest:OrderedArtifactManifestV2
command_trace_sha256:h64
build_manifest_id:h64
```

Counts equal their arrays. Source-FD artifacts use kind `RESOURCE`.
Every existing `build_manifest_id` in this record identifies one complete
`DeterministicBuildManifestV3`; a naked caller-chosen digest is invalid.

`ReadTraceRowV3` has exactly:

```text
schema:ReadTraceRowV3
ordinal:u53
operation:OPENAT2|PREAD|MMAP_READ|STATX
logical_name:token
source_fd:u16
relpath:optional_relpath
mount_id:u53
device_major:u32
device_minor:u32
inode:u53
offset:u53
bytes:u53
content_sha256:h64
row_id:h64
```

`ReadTraceV3` has exactly:

```text
schema:ReadTraceV3
producer_interface_id:token
row_count:u53
rows:nonempty_array<ReadTraceRowV3,1,1048576>
raw_transcript_sha256:h64
trace_id:h64
```

Rows are execution order, ordinals are contiguous from one, and count equals
length. Trace artifacts are also published in an
`OrderedArtifactManifestV2` whose kind is `READ_TRACE`.

### 13.2 Source and toolchain schemas

`KernelSourceBindingV2` has exactly:

```text
schema:KernelSourceBindingV2
cell:cell
tag:v7.0|v7.1|v7.2-rc3
commit:h40
tree:h40
signer_fingerprint:h40
normalized_archive:ArtifactFileV2
uapi_manifest:OrderedArtifactManifestV2
producer_interface_id:token
replayer_interface_id:token
binding_id:h64
```

The cell selects exactly the source row in section 2. The UAPI manifest has
six rows and kind `UAPI`.

`KernelSourceSetV2` has exactly:

```text
schema:KernelSourceSetV2
row_count:u8
rows:exact_array<KernelSourceBindingV2,3>
set_id:h64
```

Rows sort `LL-K8`, `LL-K9`, `LL-K10`; `row_count` is three.

`ToolSourceV2` has exactly:

```text
schema:ToolSourceV2
name:GCC|BINUTILS|QEMU|E2FSPROGS|SEABIOS
version:token
source_bytes:u53
source_sha256:h64
signature_sha256:h64
signer_fingerprint:h40
build_manifest_id:h64
tool_source_id:h64
```

If an upstream format has no separate signature object, `signature_sha256`
is the SHA-256 of empty bytes and `signer_fingerprint` is 40 zeroes. This is
an exact representation, not an omitted value.

`ToolchainBindingV3` has exactly:

```text
schema:ToolchainBindingV3
accepted_toolchain_capsule:AcceptedNativeToolchainCapsuleBindingV3
tool_sources:exact_array<ToolSourceV2,5>
executables:OrderedArtifactManifestV2
loaders:OrderedArtifactManifestV2
dsos:OrderedArtifactManifestV2
resources:OrderedArtifactManifestV2
read_trace_artifacts:OrderedArtifactManifestV2
read_trace:ReadTraceV3
environment_sha256:h64
command_trace_sha256:h64
producer_interface_id:token
replayer_interface_id:token
binding_id:h64
```

Tool sources sort by the printed name enum. All manifest counts are positive
and exact. No ambient row is permitted.

### 13.3 Kernel and initramfs schemas

`KernelConfigBindingV2` has exactly:

```text
schema:KernelConfigBindingV2
cell:cell
source_binding_id:h64
config_abi:TETRA-LANDLOCK-KERNEL-CONFIG-V2
base_intent_sha256:h64
base_row_count:u16
overlay_sha256:h64
overlay_row_count:u8
merged_intent_sha256:h64
merged_row_count:u16
full_config:ArtifactFileV2
full_row_count:u16
config_bytes_sha256:h64
config_semantic_sha256:h64
kernel_release:token
replay_receipt:ReplayReceiptV2
binding_id:h64
```

Counts are 97, two and 99 for base, overlay and merged rows. Full row count is
greater than 99. Release equals section 6.

`KernelArtifactRowV2` has exactly:

```text
schema:KernelArtifactRowV2
ordinal:u8
kind:CONFIG|BZIMAGE|VMLINUX|SYSTEM_MAP|KERNEL_RELEASE
artifact:ArtifactFileV2
row_id:h64
```

`KernelArtifactBindingV2` has exactly:

```text
schema:KernelArtifactBindingV2
cell:cell
config_binding_id:h64
row_count:u8
rows:exact_array<KernelArtifactRowV2,5>
replay_receipt:ReplayReceiptV2
binding_id:h64
```

Rows have the exact section 7 order and count five.

`InitramfsBindingV3` has exactly:

```text
schema:InitramfsBindingV3
cell:cell
manifest:InitramfsManifestV3
archive:ArtifactFileV2
replay_receipt:ReplayReceiptV2
binding_id:h64
```

`InitramfsEntryV3`, `P316GuestPayloadManifestV3` and
`InitramfsManifestV3` use the complete keys, modes, counts and domains in
section 8. `InitramfsEntryV3.path` is `newc_path`; this permits only the
single root row `.` in addition to normalized `relpath`. No unlisted entry
schema, executable role, FD row or archive member exists.

`GuestImmutableArtifactV3` has exactly:

```text
schema:GuestImmutableArtifactV3
logical_role:token
archive_path:relpath
bytes:u53
sha256:h64
source_manifest_id:h64
build_manifest_id:h64
accepted_toolchain_capsule:AcceptedNativeToolchainCapsuleBindingV3
elf_build_id_sha256:h64
fsverity_descriptor_sha256:h64
fsverity_measurement:h64
mount_id:u53
device_major:u32
device_minor:u32
inode:u53
inode_generation:u53
mode:0444|0555
artifact_id:h64
```

`GuestExecutableRowV3` has exactly:

```text
schema:GuestExecutableRowV3
ordinal:u8
logical_role:token
archive_path:relpath
artifact:GuestImmutableArtifactV3
row_id:h64
```

Its eight rows follow the section 8 role order.

`GuestRoleRowV3` has exactly:

```text
schema:GuestRoleRowV3
ordinal:u8
archive_path:relpath
disposition:DECLARED|UNASSIGNED
p316_role_schema_id:h64
object_bytes:u53
object_sha256:h64
object_id:h64
row_id:h64
```

`GuestSourceFdRowV3` has exactly:

```text
schema:GuestSourceFdRowV3
ordinal:u16
source_fd:u16
kind:EXECUTABLE|ROLE_MANIFEST|ROLE_OBJECT
logical_role:token
artifact_or_object_id:h64
row_id:h64
```

The executable, role and FD arrays have counts eight, 120 and 128.
`role_manifest` is a complete `GuestImmutableArtifactV3` with mode 0444.
The complete field types of `P316GuestPayloadManifestV3` are:

```text
schema=P316GuestPayloadManifestV3
p316_sha256=the exact section 2 P316 digest
request_id=h64
executable_row_count=8
executable_rows=exact_array<GuestExecutableRowV3,8>
role_manifest=GuestImmutableArtifactV3
role_row_count=120
role_rows=exact_array<GuestRoleRowV3,120>
source_fd_row_count=128
source_fd_rows=exact_array<GuestSourceFdRowV3,128>
constructor_child_fd=127
target_child_fd=125
target_manifest_fd=3
target_last_role_fd=123
manifest_id=h64
```

### 13.4 ext4 and fs-verity schemas

`Ext4RecipeV2` has exactly:

```text
schema:Ext4RecipeV2
cell:cell
disk_bytes:u53
block_bytes:u32
block_count:u32
inode_bytes:u16
inode_count:u32
reserved_percent:u8
label:TETRA-MAT-V1
mountpoint:/data
journal_mebibytes:u16
uuid:uuid
hash_seed:uuid
features:exact_array<token,15>
extended_options:exact_array<token,6>
recipe_id:h64
```

Every numeric value, UUID, seed and ordered token comes from section 9.

`Ext4SeedBindingV2` has exactly:

```text
schema:Ext4SeedBindingV2
cell:cell
recipe:Ext4RecipeV2
seed:ArtifactFileV2
seed_sha256:h64
build_a_id:h64
build_b_id:h64
parser_a_id:h64
parser_b_id:h64
replay_receipt:ReplayReceiptV2
binding_id:h64
```

`WritableDiskBindingV2` has exactly:

```text
schema:WritableDiskBindingV2
cell:cell
host_class:host_class
seed_binding_id:h64
instance_nonce:h64
disk_bytes:u53
mode:0600
preboot_sha256:h64
postboot_sha256:h64
e2fsck_receipt_id:h64
nonreuse_receipt_id:h64
quarantine_receipt_id:h64
binding_id:h64
```

On an accepted result `quarantine_receipt_id` is 64 zeroes. On rejection it
is either a valid receipt ID or 64 zeroes if no disk existed.

`FsVerityRowV2` has exactly:

```text
schema:FsVerityRowV2
ordinal:u16
path:relpath
bytes:u53
raw_sha256:h64
descriptor_sha256:h64
root_hash:h64
measured_digest:h64
statx_attributes:u53
mode:0444
row_id:h64
```

`FsVerityManifestV2` has exactly:

```text
schema:FsVerityManifestV2
request_id:h64
row_count:u16
rows:nonempty_array<FsVerityRowV2,1,120>
writer_interface_id:token
reader_interface_id:token
manifest_id:h64
```

Rows sort by raw path, ordinals are contiguous and paths equal the request
output paths exactly.

### 13.5 QEMU and host schemas

`QemuResourceRowV2` has exactly:

```text
schema:QemuResourceRowV2
ordinal:u8
logical_name:bios-256k.bin|kvmvapic.bin|linuxboot_dma.bin
kind:FIRMWARE|OPTION_ROM
lookup:DIRECT_FD|QEMU_DATA_DIR
source_fd:6|9
artifact:ArtifactFileV2
build_manifest_id:h64
read_trace_id:h64
row_id:h64
```

`QemuResourceManifestV2` has exactly:

```text
schema:QemuResourceManifestV2
qemu_version:11.0.2
row_count:u8
rows:exact_array<QemuResourceRowV2,3>
data_directory_binding_id:h64
manifest_id:h64
```

Rows and routes equal section 10. `row_count` is three.

`QemuRuntimeBindingV2` has exactly:

```text
schema:QemuRuntimeBindingV2
version:11.0.2
source_sha256:h64
binary:ArtifactFileV2
pt_interp:ArtifactFileV2
loaders:OrderedArtifactManifestV2
dsos:OrderedArtifactManifestV2
resource_manifest:QemuResourceManifestV2
machine:pc-q35-11.0
accelerator:kvm
cpu_mode:host,migratable=off
device_set_id:h64
argv_sha256:h64
environment_sha256:h64
build_manifest_id:h64
read_trace_id:h64
binding_id:h64
```

Every `read_trace_id` in the three resource rows and runtime binding equals
one complete `ReadTraceV3.trace_id`. Its rows prove the FD 6 BIOS read and
the two FD 9 option-ROM reads with exact offsets, bytes, inodes and digests.
The corresponding published artifact manifest has kind `READ_TRACE`.

`HostObservationRowV2` has exactly:

```text
schema:HostObservationRowV2
ordinal:u16
kind:KVM_EXTENSION|CPUID|MSR|MITIGATION
key:token
value:token
value_sha256:h64
row_id:h64
```

`HostKvmProfileV2` has exactly:

```text
schema:HostKvmProfileV2
host_class:host_class
vendor:GenuineIntel|AuthenticAMD
family:u16
model:u16
stepping:u16
microcode:token
kvm_major:u32
kvm_minor:u32
kvm_api_version:u32
kernel_release:token
row_count:u16
rows:nonempty_array<HostObservationRowV2,1,65535>
profile_sha256:h64
profile_id:h64
```

Rows sort by kind, key and ordinal. Count equals length.

#### 13.5.1 Tool authority and executable identity schemas

`AcceptedNativeToolchainCapsuleBindingV3` has exactly:

```text
schema:AcceptedNativeToolchainCapsuleBindingV3
capsule_version:NATIVE_TOOLCHAIN_CAPSULE_V3
canonical_contract_path:token
canonical_contract_bytes:u53
canonical_contract_sha256:h64
canonical_contract_semantic_id:h64
subject_decision_id:token
subject_sha256:h64
accepted_review_set_id:h64
accepted_review_set_sha256:h64
schema_bundle_id:h64
source_set_id:h64
producer_interface_id:token
replayer_interface_id:token
binding_id:h64
```

The corrected Materialization ADR supplies this complete binding only after
P330 and its required independent acceptance are final. The canonical path
is diagnostic; exact bytes, raw digest, semantic ID, subject decision digest,
accepted review-set ID and schema/source identities are all equality-bound.
P318 is historical diagnostic provenance and cannot populate any V3 request
or build identity. A missing, rejected, self-reviewed, path-substituted or
digest-mismatched capsule fails closed.

`ImmutableExecutableArtifactV3` has exactly:

```text
schema:ImmutableExecutableArtifactV3
logical_role:MATERIALIZATION_PRODUCER
diagnostic_path:token
artifact_bytes:u53
artifact_sha256:h64
source_manifest_id:h64
build_manifest_id:h64
accepted_toolchain_capsule:AcceptedNativeToolchainCapsuleBindingV3
elf_build_id_sha256:h64
fsverity_descriptor_sha256:h64
fsverity_measurement:h64
mount_id:u53
device_major:u32
device_minor:u32
inode:u53
inode_generation:u53
file_handle_sha256:h64
mode:0555
artifact_id:h64
```

`ProducerExecutableBindingV3` has exactly:

```text
schema:ProducerExecutableBindingV3
decision_id:P333-LANDLOCK-KERNEL-CONFIG-IMAGE-PRODUCER-V3
executable:ImmutableExecutableArtifactV3
source_fd:13
open_flags:O_RDONLY|O_CLOEXEC
exec_fd_flags:FD_CLOEXEC_CLEARED_FOR_ENTRY_ATTESTATION
exec_method:EXECVEAT_AT_EMPTY_PATH
launcher_receipt_id:h64
binding_id:h64
```

`ProducerExecIdentityReceiptV1` has exactly:

```text
schema:ProducerExecIdentityReceiptV1
request_id:h64
producer_exec_binding_id:h64
first_read_sha256:h64
second_read_sha256:h64
observed_mount_id:u53
observed_device_major:u32
observed_device_minor:u32
observed_inode:u53
observed_inode_generation:u53
observed_file_handle_sha256:h64
observed_fsverity_measurement:h64
namespace_path_state:ORIGINAL|RENAMED|UNLINKED|REPLACED
exec_method:EXECVEAT_AT_EMPTY_PATH
executed_inode:u53
executed_artifact_sha256:h64
receipt_id:h64
```

Two reads, artifact identity and executed inode must equal the request
binding. `namespace_path_state` is diagnostic and cannot select bytes.

#### 13.5.2 Admission, owner and recovery schemas

`HostAdmissionAnchorV3` uses the exact section 12.1 keys and these types:

```text
schema:HostAdmissionAnchorV3
host_profile_id:h64
admission_domain_id:h64
mount_id:u53
device_major:u32
device_minor:u32
inode:u53
inode_generation:u53
file_handle_sha256:h64
content_bytes:u53
content_sha256:h64
fsverity_descriptor_sha256:h64
fsverity_measurement:h64
lock_start:0
lock_length:1
anchor_id:h64
```

`DescriptorDirectoryIdentityV3` has exactly:

```text
schema:DescriptorDirectoryIdentityV3
role:JOURNAL|LEASES|QUARANTINE|CGROUP
source_fd:12|14|15|16
mount_id:u53
device_major:u32
device_minor:u32
inode:u53
inode_generation:u53
file_handle_sha256:h64
mode:0555|0700
access:O_PATH
identity_id:h64
```

`HostAdmissionLauncherReceiptV3` has exactly:

```text
schema:HostAdmissionLauncherReceiptV3
launcher_instance_id:h64
anchor:HostAdmissionAnchorV3
lock_source_fd:10
journal_directory:DescriptorDirectoryIdentityV3
leases_directory:DescriptorDirectoryIdentityV3
quarantine_directory:DescriptorDirectoryIdentityV3
boot_id_sha256:h64
cgroup_root:DescriptorDirectoryIdentityV3
parent_nonwritable:bool
two_quiet_reads_equal:bool
receipt_id:h64
```

Both Boolean values must be true. The four role/FD pairs are fixed and each
nested identity is recomputed before producer execution.

`HostLeaseOwnerV2` uses the exact section 12.2 order and these types:

```text
schema:HostLeaseOwnerV2
request_id:h64
run_id:h64
boot_id:uuid
launcher_instance_id:h64
host_profile_id:h64
admission_anchor_id:h64
lock_mount_id:u53
lock_device_major:u32
lock_device_minor:u32
lock_inode:u53
lock_inode_generation:u53
lock_start:0
lock_length:1
producer_exec_binding_id:h64
producer_pid:u32
process_start_ticks:u53
journal_directory_id:h64
leases_directory_id:h64
created_boottime_ns:u53
owner_state:ACTIVE
owner_id:h64
```

`HostLeaseOwnerTerminalV2` has exactly:

```text
schema:HostLeaseOwnerTerminalV2
owner_id:h64
owner_raw_sha256:h64
journal_terminal_id:h64
final_state:CLEANUP_COMPLETE|ABORTED
reason:CLEAN|OWNER_NO_JOURNAL|RECOVERED_ABORT
completion_boot_id:uuid
completion_boottime_ns:u53
terminal_id:h64
```

`HostLeaseOwnerRetentionAccumulatorV1` has exactly:

```text
schema:HostLeaseOwnerRetentionAccumulatorV1
sequence:u53
previous_accumulator_id:h64
evicted_owner_id:h64
owner_raw_sha256:h64
terminal_id:h64
journal_archive_id:h64
peak_count:u8
peaks:exact_array<h64,64>
accumulator_id:h64
```

Unused peaks are 64 zeroes. `peak_count` is zero through 64 and selects the
nonzero prefix.

`HostWorkJournalEntryV2` uses the exact section 12.3 keys and these types:

```text
schema:HostWorkJournalEntryV2
request_id:h64
run_id:h64
owner_id:h64
owner_object_sha256:h64
ordinal:u53
state:journal_state
cell:NONE|LL-K8|LL-K9|LL-K10
host_class:NONE|x86_64-intel-kvm|x86_64-amd-kvm
work_relpath:optional_relpath
cgroup_relpath:optional_relpath
disk_instance_id:h64
staging_manifest_id:h64
final_relpath:optional_relpath
previous_entry_id:h64
created_boottime_ns:u53
entry_id:h64
```

At ordinal zero, `previous_entry_id` is 64 zeroes. An absent object or path
uses 64 zeroes or the exact empty string as its declared type requires.

`QuarantineReceiptV2` has exactly:

```text
schema:QuarantineReceiptV2
failure_code:failure_code
journal_entry_id:h64
owner_id:h64
cell:cell
host_class:host_class
disk_inode:u53
raw_sha256:h64
byte_length:u53
creation_boot_id:uuid
created_boottime_ns:u53
receipt_id:h64
```

### 13.6 Protocol, timing and cleanup schemas

The five success payload schemas are closed and constructible.

`ReadyPayloadV2` has exactly:

```text
schema:ReadyPayloadV2
direction:guest_to_host
type:READY
sequence:1
cell:cell
landlock_abi:8|9|10
kernel_release:token
config_bytes_sha256:h64
bzimage_sha256:h64
initramfs_sha256:h64
disk_uuid:uuid
boot_nonce:h64
ready_id:h64
```

`RequestPayloadV2` has exactly:

```text
schema:RequestPayloadV2
direction:host_to_guest
type:REQUEST
sequence:1
cell:cell
request_id:h64
expected_landlock_abi:8|9|10
expected_errata_set_id:h64
operation_set_id:h64
input_manifest_id:h64
deadline_boottime_ns:u53
request_frame_id:h64
```

`ResultPayloadV2` has exactly:

```text
schema:ResultPayloadV2
direction:guest_to_host
type:RESULT
sequence:2
cell:cell
request_id:h64
landlock_abi:8|9|10
errata_set_id:h64
behavior_result_id:h64
verity_manifest_id:h64
serial_sha256:h64
status:SUCCESS|FAILURE
result_frame_id:h64
```

`ShutdownRequestPayloadV2` and `ShutdownAckPayloadV2` have the exact
ordered fields, fixed values and custom preimages in sections 11.1 and 11.2.
Their remaining field types are:

```text
cell:cell
request_id:h64
final_sync_id:h64
deadline_boottime_ns:u53
shutdown_request_id:h64
guest_boottime_ns:u53
shutdown_ack_id:h64
```

READY, REQUEST and RESULT use the section 5 default preimage with domains:

```text
ReadyPayloadV2 ready_id tetra.ready-payload.v2
RequestPayloadV2 request_frame_id tetra.request-payload.v2
ResultPayloadV2 result_frame_id tetra.result-payload.v2
```

The shutdown domains are exactly `tetra.shutdown-request.v2` and
`tetra.shutdown-ack.v2`. No other ID preimage or payload domain exists.

`BootFrameReceiptV3` has exactly:

```text
schema:BootFrameReceiptV3
ordinal:u8
direction:guest_to_host|host_to_guest
type:READY|REQUEST|RESULT|SHUTDOWN_REQUEST|SHUTDOWN_ACK
sequence:u53
payload_schema:token
payload_bytes:u32
payload_sha256:h64
payload_id:h64
header_sha256:h64
frame_bytes:4096
frame_sha256:h64
receipt_id:h64
```

`BootProtocolBindingV3` has exactly:

```text
schema:BootProtocolBindingV3
protocol_version:2
frame_bytes:4096
frame_count:5
frames:exact_array<BootFrameReceiptV3,5>
control_stream_sha256:h64
qmp_stop_event_id:h64
binding_id:h64
```

The frame constructor serializes the complete payload object to JCS, computes
its digest, writes the exact section 11 header, writes payload bytes, then
zero-fills through byte 4095. The five frames use the section 11 order,
directions and sequences. Each payload ID, header digest, frame digest and
control-stream digest is recomputed from bytes. A receipt cannot substitute
for its frame.

`TimingV2` has exactly:

```text
schema:TimingV2
clock:CLOCK_BOOTTIME
exec_ns:u53
qmp_greeting_ns:u53
ready_ns:u53
request_ns:u53
result_ns:u53
shutdown_request_ns:u53
shutdown_ack_ns:u53
qmp_stop_ns:u53
qmp_quit_ns:u53
exit_ns:u53
timing_id:h64
```

Values are nondecreasing and satisfy section 11 deadlines.

`CleanupReceiptV3` has exactly:

```text
schema:CleanupReceiptV3
request_id:h64
owner_id:h64
no_live_child:bool
no_live_cgroup:bool
no_open_writer:bool
no_work_disk:bool
no_partial_output:bool
quarantine_count:u8
journal_terminal_state:CLEANUP_COMPLETE|ABORTED
owner_terminal_id:h64
owner_archived:bool
parent_fsync_complete:bool
receipt_id:h64
```

All five absence Booleans, `owner_archived` and
`parent_fsync_complete` are true for an accepted result. Quarantine count
is zero through two.

`AdmissionReceiptV3` has exactly:

```text
schema:AdmissionReceiptV3
request_id:h64
lease_owner_id:h64
owner_object_sha256:h64
admission_anchor_id:h64
launcher_receipt_id:h64
producer_exec_receipt_id:h64
lock_mount_id:u53
lock_device_major:u32
lock_device_minor:u32
lock_inode:u53
lock_inode_generation:u53
lock_start:0
lock_length:1
host_boot_id:uuid
startup_recovery_count:u16
startup_recovery_set_id:h64
journal_first_entry_id:h64
journal_last_entry_id:h64
second_launch_probe:ADMISSION_BUSY
preopen_substitution_probe:ADMISSION_ROOT_MISMATCH
postopen_path_probe:SAME_OPEN_INODE
lease_released_after_cleanup:bool
receipt_id:h64
```

The Boolean is true only after terminal cleanup and owner archival. The three
probe enums are mandatory future evidence, not current claims.

`FailureNoneV3` has exactly:

```text
schema:FailureNoneV3
kind:NONE
```

`FailureSomeV3` has exactly:

```text
schema:FailureSomeV3
kind:SOME
failure_code:failure_code
phase:failure_phase
errno:u32
detail_sha256:h64
```

`failure` is a `oneOf` of these disjoint schemas. Null never represents
absence.

### 13.7 Per-run result schema

`MaterializationKernelCellProducerResultV3` has exactly these keys:

```text
schema
producer_interface_id
request_id
run_id
cell
host_class
producer_exec_binding
producer_exec_receipt_id
accepted_toolchain_capsule
source_binding
toolchain_binding
kernel_config_binding
kernel_artifact_binding
initramfs_binding
ext4_seed_binding
writable_disk_binding
fsverity_manifest
qemu_runtime_binding
host_kvm_profile
boot_protocol_binding
landlock_abi
errata_set_id
behavior_result_id
serial_log_binding
diagnostic_log_binding
qmp_transcript_binding
timing
cleanup_receipt
admission_receipt_id
status
failure
nonclaims
producer_result_id
```

The types, in the same order, are:

```text
schema=MaterializationKernelCellProducerResultV3
producer_interface_id=token
request_id=h64
run_id=h64
cell=cell
host_class=host_class
producer_exec_binding=ProducerExecutableBindingV3
producer_exec_receipt_id=h64
accepted_toolchain_capsule=AcceptedNativeToolchainCapsuleBindingV3
source_binding=KernelSourceBindingV2
toolchain_binding=ToolchainBindingV3
kernel_config_binding=KernelConfigBindingV2
kernel_artifact_binding=KernelArtifactBindingV2
initramfs_binding=InitramfsBindingV3
ext4_seed_binding=Ext4SeedBindingV2
writable_disk_binding=WritableDiskBindingV2
fsverity_manifest=FsVerityManifestV2
qemu_runtime_binding=QemuRuntimeBindingV2
host_kvm_profile=HostKvmProfileV2
boot_protocol_binding=BootProtocolBindingV3
landlock_abi=8|9|10
errata_set_id=h64
behavior_result_id=h64
serial_log_binding=ArtifactFileV2
diagnostic_log_binding=ArtifactFileV2
qmp_transcript_binding=ArtifactFileV2
timing=TimingV2
cleanup_receipt=CleanupReceiptV3
admission_receipt_id=h64
status=ACCEPTED|REJECTED
failure=FailureNoneV3|FailureSomeV3
nonclaims=exact_array<nonclaim,8>
producer_result_id=h64
```

The complete accepted capsule object must be byte-equal in the executable,
request, every result and result set. `ACCEPTED` requires
`FailureNoneV3`, all positive invariants and an empty diagnostic log.
`REJECTED` requires `FailureSomeV3`. The domain is
`tetra.materialization-kernel-cell-producer-result.v3`.

### 13.8 Aggregate and result-set schemas

`AggregateBindingRowV3` has exactly:

```text
schema:AggregateBindingRowV3
ordinal:u8
cell:cell
binding_schema:token
binding_id:h64
row_id:h64
```

`AggregateBindingSetV3` has exactly:

```text
schema:AggregateBindingSetV3
kind:SOURCE|CONFIG|KERNEL_IMAGE|INITRAMFS|EXT4_SEED
row_count:u8
rows:exact_array<AggregateBindingRowV3,3>
set_id:h64
```

Rows sort by cell and count is three.

`MaterializationKernelCellProducerResultSetV3` has exactly:

```text
schema
decision_id
decision_sha256
request_id
producer_exec_binding
producer_exec_receipt
accepted_toolchain_capsule
source_set
kernel_config_set
kernel_image_set
initramfs_set
ext4_seed_set
qemu_runtime_binding_id
admission_receipt
results
result_count
consumer_endpoint_manifest
nonclaims
result_set_id
```

Its types are:

```text
schema=MaterializationKernelCellProducerResultSetV3
decision_id=P333-LANDLOCK-KERNEL-CONFIG-IMAGE-PRODUCER-V3
decision_sha256=h64
request_id=h64
producer_exec_binding=ProducerExecutableBindingV3
producer_exec_receipt=ProducerExecIdentityReceiptV1
accepted_toolchain_capsule=AcceptedNativeToolchainCapsuleBindingV3
source_set=AggregateBindingSetV3
kernel_config_set=AggregateBindingSetV3
kernel_image_set=AggregateBindingSetV3
initramfs_set=AggregateBindingSetV3
ext4_seed_set=AggregateBindingSetV3
qemu_runtime_binding_id=h64
admission_receipt=AdmissionReceiptV3
results=exact_array<MaterializationKernelCellProducerResultV3,6>
result_count=6
consumer_endpoint_manifest=ConsumerEndpointManifestV2
nonclaims=exact_array<nonclaim,8>
result_set_id=h64
```

Results have section 1 order. Every aggregate row equals the corresponding
unique per-cell binding in both host results. The executable binding, accepted
toolchain capsule, owner, admission anchor and receipt IDs are equal across
request, result set and all six results. The domain is
`tetra.materialization-kernel-cell-producer-result-set.v3`.

### 13.9 Closed request schema

`KernelCellRequestV3` has exactly:

```text
schema:KernelCellRequestV3
ordinal:u8
cell:cell
expected_landlock_abi:8|9|10
tag:v7.0|v7.1|v7.2-rc3
commit:h40
tree:h40
source_binding_id:h64
config_abi:TETRA-LANDLOCK-KERNEL-CONFIG-V2
disk_uuid:uuid
directory_hash_seed:uuid
request_row_id:h64
```

There are exactly three rows in section 1 cell order and values come from
sections 2, 6 and 9.

`HostClassRequestV3` has exactly:

```text
schema:HostClassRequestV3
ordinal:u8
host_class:host_class
host_profile_id:h64
request_row_id:h64
```

There are exactly two rows, Intel then AMD.

`CapacityRequestV3` has exactly:

```text
schema:CapacityRequestV3
wall_seconds:1800
resident_bytes_per_qemu:1879048192
guest_memory_bytes:1610612736
pids:64
open_fds:128
cpu_percent:200
scratch_reservation:8589934592
output_reservation:8589934592
quarantine_limit:2
quarantine_age_ns:86400000000000
owner_archive_limit:64
owner_archive_bytes:1048576
capacity_id:h64
```

`MaterializationKernelCellProducerRequestV3` has exactly:

```text
schema
decision_id
decision_sha256
p316_sha256
source_audit_sha256
accepted_toolchain_capsule
producer_exec_binding
admission_launcher_receipt
cells
host_classes
guest_payload_manifest
capacity
requested_result_schema
request_id
```

Its types and cardinalities are:

```text
schema=MaterializationKernelCellProducerRequestV3
decision_id=P333-LANDLOCK-KERNEL-CONFIG-IMAGE-PRODUCER-V3
decision_sha256=h64
p316_sha256=the exact section 2 P316 digest
source_audit_sha256=the exact section 2 source-audit digest
accepted_toolchain_capsule=AcceptedNativeToolchainCapsuleBindingV3
producer_exec_binding=ProducerExecutableBindingV3
admission_launcher_receipt=HostAdmissionLauncherReceiptV3
cells=exact_array<KernelCellRequestV3,3>
host_classes=exact_array<HostClassRequestV3,2>
guest_payload_manifest=P316GuestPayloadManifestV3
capacity=CapacityRequestV3
requested_result_schema=MaterializationKernelCellProducerResultSetV3
request_id=h64
```

The executable embeds a byte-identical copy of
`accepted_toolchain_capsule`. The P316 guest payload manifest binds the
separate coordinator, constructor, Rust target, Go target, both comparators,
role manifest and all 120 role objects. The request domain is
`tetra.materialization-kernel-cell-producer-request.v3`.

### 13.10 Identity domain table

Every identity uses the section 5 default preimage unless the exact row says
`CUSTOM`. The schema label, identity key and domain are:

```text
ArtifactFileV2 binding_id tetra.artifact-file.v2
ArtifactManifestRowV2 row_id tetra.artifact-manifest-row.v2
OrderedArtifactManifestV2 manifest_id tetra.artifact-manifest.v2
ReplayReceiptV2 receipt_id tetra.replay-receipt.v2
BuildEnvironmentRowV3 row_id tetra.build-environment-row.v3
DeterministicBuildManifestV3 build_manifest_id
tetra.deterministic-build-manifest.v3
ReadTraceRowV3 row_id tetra.read-trace-row.v3
ReadTraceV3 trace_id tetra.read-trace.v3
KernelSourceBindingV2 binding_id tetra.kernel-source-binding.v2
KernelSourceSetV2 set_id tetra.kernel-source-set.v2
ToolSourceV2 tool_source_id tetra.tool-source.v2
ToolchainBindingV3 binding_id tetra.toolchain-binding.v3
KernelConfigBindingV2 binding_id tetra.kernel-config-binding.v2
KernelArtifactRowV2 row_id tetra.kernel-artifact-row.v2
KernelArtifactBindingV2 binding_id tetra.kernel-artifact-binding.v2
InitramfsEntryV3 entry_id tetra.initramfs-entry.v3
GuestImmutableArtifactV3 artifact_id tetra.guest-immutable-artifact.v3
GuestExecutableRowV3 row_id tetra.guest-executable-row.v3
GuestRoleRowV3 row_id tetra.guest-role-row.v3
GuestSourceFdRowV3 row_id tetra.guest-source-fd-row.v3
P316GuestPayloadManifestV3 manifest_id tetra.p316-guest-payload.v3
InitramfsManifestV3 manifest_id tetra.initramfs-newc-manifest.v3
InitramfsBindingV3 binding_id tetra.initramfs-binding.v3
Ext4RecipeV2 recipe_id tetra.ext4-recipe.v2
Ext4SeedBindingV2 binding_id tetra.ext4-seed-binding.v2
WritableDiskBindingV2 binding_id tetra.writable-disk-binding.v2
FsVerityRowV2 row_id tetra.fsverity-row.v2
FsVerityManifestV2 manifest_id tetra.fsverity-manifest.v2
QemuResourceRowV2 row_id tetra.qemu-resource-row.v2
QemuResourceManifestV2 manifest_id tetra.qemu-resource-manifest.v2
QemuRuntimeBindingV2 binding_id tetra.qemu-runtime-binding.v2
HostObservationRowV2 row_id tetra.host-observation-row.v2
HostKvmProfileV2 profile_id tetra.host-kvm-profile.v2
AcceptedNativeToolchainCapsuleBindingV3 binding_id
tetra.accepted-native-toolchain-capsule.v3
ImmutableExecutableArtifactV3 artifact_id
tetra.immutable-producer-executable.v3
ProducerExecutableBindingV3 binding_id tetra.producer-executable-binding.v3
ProducerExecIdentityReceiptV1 receipt_id tetra.producer-exec-receipt.v1
HostAdmissionAnchorV3 anchor_id tetra.host-admission-anchor.v3
DescriptorDirectoryIdentityV3 identity_id
tetra.descriptor-directory-identity.v3
HostAdmissionLauncherReceiptV3 receipt_id
tetra.host-admission-launcher-receipt.v3
HostLeaseOwnerV2 owner_id tetra.host-lease-owner.v2
HostLeaseOwnerTerminalV2 terminal_id tetra.host-lease-owner-terminal.v2
HostLeaseOwnerRetentionAccumulatorV1 accumulator_id
tetra.host-lease-owner-retention.v1
HostWorkJournalEntryV2 entry_id tetra.host-work-journal-entry.v2
QuarantineReceiptV2 receipt_id tetra.quarantine-receipt.v2
ReadyPayloadV2 ready_id tetra.ready-payload.v2
RequestPayloadV2 request_frame_id tetra.request-payload.v2
ResultPayloadV2 result_frame_id tetra.result-payload.v2
ShutdownRequestPayloadV2 shutdown_request_id CUSTOM
tetra.shutdown-request.v2
ShutdownAckPayloadV2 shutdown_ack_id CUSTOM tetra.shutdown-ack.v2
BootFrameReceiptV3 receipt_id tetra.boot-frame-receipt.v3
BootProtocolBindingV3 binding_id tetra.boot-protocol-binding.v3
TimingV2 timing_id tetra.timing.v2
CleanupReceiptV3 receipt_id tetra.cleanup-receipt.v3
AdmissionReceiptV3 receipt_id tetra.admission-receipt.v3
AggregateBindingRowV3 row_id tetra.aggregate-binding-row.v3
AggregateBindingSetV3 set_id tetra.aggregate-binding-set.v3
KernelCellRequestV3 request_row_id tetra.kernel-cell-request-row.v3
HostClassRequestV3 request_row_id tetra.host-class-request-row.v3
CapacityRequestV3 capacity_id tetra.capacity-request.v3
MaterializationKernelCellProducerResultV3 producer_result_id
tetra.materialization-kernel-cell-producer-result.v3
MaterializationKernelCellProducerResultSetV3 result_set_id
tetra.materialization-kernel-cell-producer-result-set.v3
MaterializationKernelCellProducerRequestV3 request_id
tetra.materialization-kernel-cell-producer-request.v3
ConsumerEndpointRowV2 row_id tetra.consumer-endpoint-row.v2
ConsumerEndpointManifestV2 manifest_id tetra.consumer-endpoint-manifest.v2
P316KernelProducerBindingV2 binding_id
tetra.p316-kernel-producer-binding.v2
ArchitectureAcceptanceKernelBindingV2 binding_id
tetra.architecture-acceptance-kernel-binding.v2
KernelCellV2 kernel_cell_id tetra.kernel-cell.v2
G04KernelCellBindingV2 binding_id tetra.g04-kernel-cell-binding.v2
G06KernelCellBindingV2 binding_id tetra.g06-kernel-cell-binding.v2
PublishedDirectoryRowV2 row_id tetra.published-directory-row.v2
PublishedFileRowV2 row_id tetra.published-file-row.v2
PublishedTreeManifestV2 manifest_id tetra.published-tree-manifest.v2
```

The two shutdown custom preimages are printed completely in section 11.
No domain is reused by another object kind. Every identity-bearing nested
object in a request, five-frame exchange, journal, result, published tree or
consumer endpoint appears in this table. Domain absence rejects construction.

### 13.11 Complete independent V3 constructibility fixture

Two independent engines are frozen:

```text
engine_a=tetra-p333-schema-rust-v3
engine_b=tetra-p333-schema-go-v3
purpose=SCHEMA_CONSTRUCTION_ONLY
identity_schema_count=73
qualification_rows=6
happy_frames=5
```

They share only this record's bytes. They share no parser, canonicalizer, ID
code, frame constructor, newc implementation, fixture generator or schema
implementation.

For RFC 6901 pointer `P`, the scalar seed is:

```text
S=SHA256(
  "tetra.p333.schema-fixture-field.v3" || U8(0) ||
  U64BE(len(ASCII(P))) || ASCII(P)
)
```

The exact type mapping is:

```text
h64=lowercase hex S
h40=first 40 lowercase hex characters of S
uuid=first 16 S bytes with RFC-4122 version 4 and variant 1 bits
token="v-" plus first 16 lowercase hex characters of S
relpath="v/" plus first 16 lowercase hex characters of S
optional_relpath=relpath except an explicitly absent lifecycle field is ""
u8,u16,u32,u53=1 plus unsigned first eight S bytes modulo type maximum
bool=true
enum=first printed member unless a field has an exact fixed value
mode=the exact field mode
identity=recomputed inside-out from the section 13.10 domain
```

Fixed counts and ordinals override scalar derivation. Arrays use the complete
declared exact count; bounded nonempty arrays use their minimum. Overrides
are 138 initramfs rows, 120 roles, 128 source FDs, 12 endpoints, three cells,
two hosts, six results, five frames, 97 base rows, two overlay rows and 99
merged rows. Role and archive paths use section 8 exact bytes.

The complete canonical fixture bytes are UTF-8 decoded from these lowercase
hex chunks, concatenated without LF:

```text
7b2263617264696e616c6974696573223a7b22636f6e73756d65725f656e64706f696e74
73223a31322c226672616d6573223a352c2267756573745f65786563757461626c657322
3a382c22696e697472616d66735f656e7472696573223a3133382c226b65726e656c5f63
656c6c73223a332c227175616c696669636174696f6e5f726573756c7473223a362c2272
6f6c655f6f626a65637473223a3132302c22736f757263655f666473223a3132387d2c22
636f6e74726f6c5f73747265616d5f736861323536223a22646434613038306533656335
333966623064613138363962306339336633383137363338316639353439623761613565
36653437373439663763326535306463222c226465636973696f6e5f6964223a22503333
332d4c414e444c4f434b2d4b45524e454c2d434f4e4649472d494d4147452d50524f4455
4345522d5633222c226672616d655f736861323536223a5b226666666430356237613064
633162343165373032666131346634623463393831663935356432323862343564366163
3835326533363365656335366237653135222c2264636264633337386564616161333230
393066336336626233636266313866326364386238316261656663353139323631353364
636331306266316631366138222c22663032663331386163663039383762326138633539
616339653934636162393234303939656231393030363931353731346262363066313031
66653064653662222c226239373437366431333733663732326239303033353930653164
303762663963356465386165393633396264313462313939363064663737346233313861
6232222c2235633635663237653836373165383364343764623365353563636636303161
373966663665643566333661343232353932303639663035616133363832636439225d2c
226964656e746974795f736368656d6173223a5b22417274696661637446696c65563222
2c2241727469666163744d616e6966657374526f775632222c224f726465726564417274
69666163744d616e69666573745632222c225265706c6179526563656970745632222c22
4275696c64456e7669726f6e6d656e74526f775633222c2244657465726d696e69737469
634275696c644d616e69666573745633222c22526561645472616365526f775633222c22
5265616454726163655633222c224b65726e656c536f7572636542696e64696e67563222
2c224b65726e656c536f757263655365745632222c22546f6f6c536f757263655632222c
22546f6f6c636861696e42696e64696e675633222c224b65726e656c436f6e6669674269
6e64696e675632222c224b65726e656c4172746966616374526f775632222c224b65726e
656c417274696661637442696e64696e675632222c22496e697472616d6673456e747279
5633222c224775657374496d6d757461626c6541727469666163745633222c2247756573
7445786563757461626c65526f775633222c224775657374526f6c65526f775633222c22
4775657374536f757263654664526f775633222c225033313647756573745061796c6f61
644d616e69666573745633222c22496e697472616d66734d616e69666573745633222c22
496e697472616d667342696e64696e675633222c22457874345265636970655632222c22
457874345365656442696e64696e675632222c225772697461626c654469736b42696e64
696e675632222c224673566572697479526f775632222c2246735665726974794d616e69
666573745632222c2251656d755265736f75726365526f775632222c2251656d75526573
6f757263654d616e69666573745632222c2251656d7552756e74696d6542696e64696e67
5632222c22486f73744f62736572766174696f6e526f775632222c22486f73744b766d50
726f66696c655632222c2241636365707465644e6174697665546f6f6c636861696e4361
7073756c6542696e64696e675633222c22496d6d757461626c6545786563757461626c65
41727469666163745633222c2250726f647563657245786563757461626c6542696e6469
6e675633222c2250726f6475636572457865634964656e74697479526563656970745631
222c22486f737441646d697373696f6e416e63686f725633222c2244657363726970746f
724469726563746f72794964656e746974795633222c22486f737441646d697373696f6e
4c61756e63686572526563656970745633222c22486f73744c656173654f776e65725632
222c22486f73744c656173654f776e65725465726d696e616c5632222c22486f73744c65
6173654f776e6572526574656e74696f6e416363756d756c61746f725631222c22486f73
74576f726b4a6f75726e616c456e7472795632222c2251756172616e74696e6552656365
6970745632222c2252656164795061796c6f61645632222c22526571756573745061796c
6f61645632222c22526573756c745061796c6f61645632222c2253687574646f776e5265
71756573745061796c6f61645632222c2253687574646f776e41636b5061796c6f616456
32222c22426f6f744672616d65526563656970745633222c22426f6f7450726f746f636f
6c42696e64696e675633222c2254696d696e675632222c22436c65616e75705265636569
70745633222c2241646d697373696f6e526563656970745633222c224167677265676174
6542696e64696e67526f775633222c2241676772656761746542696e64696e6753657456
33222c224b65726e656c43656c6c526571756573745633222c22486f7374436c61737352
6571756573745633222c224361706163697479526571756573745633222c224d61746572
69616c697a6174696f6e4b65726e656c43656c6c50726f6475636572526573756c745633
222c224d6174657269616c697a6174696f6e4b65726e656c43656c6c50726f6475636572
526573756c745365745633222c224d6174657269616c697a6174696f6e4b65726e656c43
656c6c50726f6475636572526571756573745633222c22436f6e73756d6572456e64706f
696e74526f775632222c22436f6e73756d6572456e64706f696e744d616e696665737456
32222c22503331364b65726e656c50726f647563657242696e64696e675632222c224172
63686974656374757265416363657074616e63654b65726e656c42696e64696e67563222
2c224b65726e656c43656c6c5632222c224730344b65726e656c43656c6c42696e64696e
675632222c224730364b65726e656c43656c6c42696e64696e675632222c225075626c69
736865644469726563746f7279526f775632222c225075626c697368656446696c65526f
775632222c225075626c6973686564547265654d616e69666573745632225d2c22706179
6c6f616473223a5b7b22626f6f745f6e6f6e6365223a2230303030303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
303030303030303030303030303030222c22627a696d6167655f736861323536223a2230
303030303030303030303030303030303030303030303030303030303030303030303030
303030303030303030303030303030303030303030303030303030222c2263656c6c223a
224c4c2d4b38222c22636f6e6669675f62797465735f736861323536223a223030303030
303030303030303030303030303030303030303030303030303030303030303030303030
3030303030303030303030303030303030303030303030222c22646972656374696f6e22
3a2267756573745f746f5f686f7374222c226469736b5f75756964223a22303030303030
30302d303030302d343030302d383030302d303030303030303030303030222c22696e69
7472616d66735f736861323536223a223030303030303030303030303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
3030303030303030222c226b65726e656c5f72656c65617365223a22372e302e302d7465
7472612d6c6c2d6b382d7632222c226c616e646c6f636b5f616269223a382c2272656164
795f6964223a226538303830326431653733353963326637313165643163316663646638
303239323865366135626636633765626135636464633635666637623566613735646622
2c22736368656d61223a2252656164795061796c6f61645632222c2273657175656e6365
223a312c2274797065223a225245414459227d2c7b2263656c6c223a224c4c2d4b38222c
22646561646c696e655f626f6f7474696d655f6e73223a31303030303030303030302c22
646972656374696f6e223a22686f73745f746f5f6775657374222c226578706563746564
5f6572726174615f7365745f6964223a2230303030303030303030303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
303030303030303030222c2265787065637465645f6c616e646c6f636b5f616269223a38
2c22696e7075745f6d616e69666573745f6964223a223030303030303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
3030303030303030303030303030222c226f7065726174696f6e5f7365745f6964223a22
303030303030303030303030303030303030303030303030303030303030303030303030
30303030303030303030303030303030303030303030303030303030222c227265717565
73745f6672616d655f6964223a2266623663666138643837633765616130613837306338
376139353761656636663430656665646336313233353064316463623732626166363931
313636346431222c22726571756573745f6964223a223030303030303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
3030303030303030303030303030222c22736368656d61223a2252657175657374506179
6c6f61645632222c2273657175656e6365223a312c2274797065223a2252455155455354
227d2c7b226265686176696f725f726573756c745f6964223a2230303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
303030303030303030303030303030303030222c2263656c6c223a224c4c2d4b38222c22
646972656374696f6e223a2267756573745f746f5f686f7374222c226572726174615f73
65745f6964223a2230303030303030303030303030303030303030303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
222c226c616e646c6f636b5f616269223a382c22726571756573745f6964223a22303030
303030303030303030303030303030303030303030303030303030303030303030303030
30303030303030303030303030303030303030303030303030222c22726573756c745f66
72616d655f6964223a223164646661303466303832373830333131303562343263633065
373061383836646437343664663661353964653338666665316633383732666336333834
3534222c22736368656d61223a22526573756c745061796c6f61645632222c2273657175
656e6365223a322c2273657269616c5f736861323536223a223030303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
3030303030303030303030303030303030222c22737461747573223a2253554343455353
222c2274797065223a22524553554c54222c227665726974795f6d616e69666573745f69
64223a223030303030303030303030303030303030303030303030303030303030303030
3030303030303030303030303030303030303030303030303030303030303030227d2c7b
2263656c6c223a224c4c2d4b38222c22646561646c696e655f626f6f7474696d655f6e73
223a32303030303030303030302c22646972656374696f6e223a22686f73745f746f5f67
75657374222c2266696e616c5f73796e635f6964223a2230303030303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
303030303030303030303030303030222c227068617365223a22524551554553545f504f
574552444f574e222c22726571756573745f6964223a2230303030303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
303030303030303030303030303030222c22736368656d61223a2253687574646f776e52
6571756573745061796c6f61645632222c2273657175656e6365223a322c227368757464
6f776e5f726571756573745f6964223a2234306564663438663265346630303564366162
376166326638373363633833363031656335303336366332313361663933386261353839
343761306566393139222c2274797065223a2253485554444f574e5f5245515545535422
7d2c7b2263656c6c223a224c4c2d4b38222c22646972656374696f6e223a226775657374
5f746f5f686f7374222c2266696e616c5f73796e635f6964223a22303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
30303030303030303030303030303030303030222c2267756573745f626f6f7474696d65
5f6e73223a31393030303030303030302c227068617365223a2252454144595f544f5f50
4f574552444f574e222c22726571756573745f6964223a22303030303030303030303030
303030303030303030303030303030303030303030303030303030303030303030303030
30303030303030303030303030303030222c22736368656d61223a2253687574646f776e
41636b5061796c6f61645632222c2273657175656e6365223a332c2273687574646f776e
5f61636b5f6964223a226136363765373335356635663862666666363761393838356364
363539393334643837376163386361373339663262313436626230646438636532376631
3432222c2273687574646f776e5f726571756573745f6964223a22343065646634386632
653466303035643661623761663266383733636338333630316563353033363663323133
61663933386261353839343761306566393139222c22737461747573223a225348555444
4f574e5f5245414459222c2274797065223a2253485554444f574e5f41434b227d5d2c22
7363616c61725f72756c65223a22503333332d524643363930312d5343414c41522d5633
222c22736368656d61223a2250333333436f6e7374727563746962696c69747946697874
7572655631227d
```

The frozen identities are:

```text
fixture_bytes=5407
fixture_sha256=e24f178a489c7c70d058ac69bb5a9765fa1c9b5e5d61b87ce7207a35fed27c64
control_stream_sha256=dd4a080e3ec539fb0da1869b0c93f38176381f9549b7aa5e6e47749f7c2e50dc
frame_01_sha256=fffd05b7a0dc1b41e702fa14f4b4c981f955d228b45d6ac852e363eec56b7e15
frame_02_sha256=dcbdc378edaaa32090f3c6bb3cbf18f2cd8b81baefc51926153dcc10bf1f16a8
frame_03_sha256=f02f318acf0987b2a8c59ac9e94cab924099eb19006915714bb60f101fe0de6b
frame_04_sha256=b97476d1373f722b9003590e1d07bf9c5de8ae9639bd14b19960df774b318ab2
frame_05_sha256=5c65f27e8671e83d47db3e55ccf601a79ff6ed5f36a422592069f05aa3682cd9
```

The fixture contains the complete ordered identity-schema registry, exact
cardinalities, five complete payload objects, every payload ID, five raw frame
digests and the control-stream digest. Engine A and engine B must independently:

1. reconstruct the 5407 fixture bytes from schema values, not copy output;
2. reproduce the fixture and all six printed digests;
3. construct one accepting instance of every registry schema;
4. construct the complete request, executable binding, owner, journal zero,
   six-row result set, 138-row initramfs and 12 endpoints;
5. construct the five 4,096-byte frames and exact stream bytes;
6. recompute every nested identity inside-out; and
7. emit byte-identical JCS objects, frames, newc manifest and fixture.

A missing schema, pointer ambiguity, different scalar, unrecognized enum, wrong
count, stale domain, `RESOURCE` or `READ_TRACE` omission, collapsed P316
role, fixture-digest mismatch or engine inequality is
`SCHEMA_FIXTURE_NONAUTHORITATIVE`. Fixture bytes remain diagnostic and
cannot satisfy qualification or a consumer evidence endpoint.

## 14. Future descriptor-bound evidence producer

The producer has no executable pathname authority. The trusted launcher opens
the typed executable under its immutable source root, verifies the complete
`ProducerExecutableBindingV3`, performs two equal quiet reads, records the
mount/device/inode/generation/file-handle/build/fs-verity identity, and maps
that open description to FD 13.

Open-time flags are `O_RDONLY|O_CLOEXEC`. Immediately before exec the
launcher clears `FD_CLOEXEC` only on FD 13 so the producer can re-attest its
own open description at entry. The exact launch operation is:

```text
argv[0]=tetra-materialization-kernel-cell-producer-v3
execveat(13, "", argv, envp, AT_EMPTY_PATH)
```

The namespace path may be logged as a diagnostic token but is never passed to
`open`, `execve`, a shell or a resolver. Producer entry performs two more
quiet reads through FD 13, verifies every identity field, constructs
`ProducerExecIdentityReceiptV1`, then closes FD 13 before any child exists.
A pre-open path replacement fails launcher identity checks. A rename, unlink
or path replacement after open cannot change the executed or re-read inode.

The remaining exact argv is:

```text
--request-fd=3
--kernel-source-set-fd=4
--toolchain-root-fd=5
--payload-root-fd=6
--scratch-root-fd=7
--result-root-fd=8
--host-profile-set-fd=9
--admission-lock-fd=10
--host-boot-id-fd=11
--cgroup-root-fd=12
--producer-executable-fd=13
--journal-directory-fd=14
--leases-directory-fd=15
--quarantine-directory-fd=16
```

The descriptor table at producer entry is exactly:

```text
0   R      /dev/null
1   W      bounded result-ID stdout
2   W      bounded diagnostic stderr
3   R      MaterializationKernelCellProducerRequestV3
4   O_PATH immutable kernel source set
5   O_PATH accepted native toolchain root
6   O_PATH immutable payload root
7   O_PATH bounded scratch root
8   O_PATH result publication root
9   R      immutable host profile set
10  RW     pre-opened immutable singleton lock inode
11  R      current boot-ID bytes
12  O_PATH delegated cgroup-v2 recovery root
13  R      exact producer executable open description
14  O_PATH canonical journal-v2 directory
15  O_PATH canonical leases-v2 directory
16  O_PATH canonical quarantine-v2 directory
```

No other descriptor is open. After entry attestation, FD 13 closes. Lock FD 10
never reaches a child. The launcher uses `env -i`,
`HOME=/nonexistent`, `LANG=C`, `LC_ALL=C`, `TZ=UTC`,
`SOURCE_DATE_EPOCH=1783987200` and umask 0077.

The request contains the complete accepted-toolchain capsule, executable
binding and admission launcher receipt. Their exact bytes must equal the
copies nested in build manifests, result set and all six results. Authority
path, digest, review-set or semantic-ID substitution rejects before work.

The producer publishes one request directory with
`renameat2(RENAME_NOREPLACE)`, then fsyncs the result parent. stdout is only
the lowercase V3 `result_set_id` plus LF. stderr is empty on acceptance.

### 14.1 Closed published-tree schemas

`PublishedDirectoryRowV2` has exactly:

```text
schema:PublishedDirectoryRowV2
ordinal:u16
path:newc_path
mode:0555
child_count:u16
row_id:h64
```

Only the root row uses `.`; every other directory path is `relpath`.
`PublishedFileRowV2` has exactly:

```text
schema:PublishedFileRowV2
ordinal:u16
path:relpath
artifact:ArtifactFileV2
row_id:h64
```

`PublishedTreeManifestV2` has exactly:

```text
schema:PublishedTreeManifestV2
directory_count:u16
directories:exact_array<PublishedDirectoryRowV2,39>
file_count:u16
files:exact_array<PublishedFileRowV2,87>
self_path:tree-manifest.jcs
manifest_id:h64
```

Directory count is 39 and file count is 87. The manifest itself is the 88th
regular file. `self_path` names it, and `manifest_id` authenticates all its
non-ID bytes by the default preimage. This avoids a self-hash cycle while
naming every regular file exactly once.

Directories sort by raw path, parents first. File rows sort by raw path.
Their exact path expansion is:

```text
producer-result-set.jcs                                      1
producer-result-set.sha256                                   1
request.jcs                                                  1
admission-receipt.jcs                                        1
cleanup-receipt.jcs                                          1
tree-manifest.jcs                                            1 self
provenance/source-set.jcs                                    1
provenance/toolchain.jcs                                     1
provenance/host-profile-set.jcs                              1
artifacts/kernel/{cell}/.config                              3
artifacts/kernel/{cell}/bzImage                              3
artifacts/kernel/{cell}/vmlinux                              3
artifacts/kernel/{cell}/System.map                           3
artifacts/kernel/{cell}/kernel.release                       3
artifacts/kernel/{cell}/manifest.jcs                         3
artifacts/initramfs/{cell}/initramfs.cpio                    3
artifacts/initramfs/{cell}/manifest.jcs                      3
artifacts/ext4-seed/{cell}/seed.ext4                         3
artifacts/ext4-seed/{cell}/manifest.jcs                      3
artifacts/qemu/qemu-system-x86_64                            1
artifacts/qemu/bios-256k.bin                                 1
artifacts/qemu/kvmvapic.bin                                  1
artifacts/qemu/linuxboot_dma.bin                             1
artifacts/qemu/runtime-manifest.jcs                          1
artifacts/qemu/read-trace.jcs                                1
evidence/six-run/{cell}/{host}/producer-result.jcs           6
evidence/six-run/{cell}/{host}/boot-frames.bin               6
evidence/six-run/{cell}/{host}/qmp.jcs                       6
evidence/six-run/{cell}/{host}/fsverity-manifest.jcs         6
evidence/six-run/{cell}/{host}/final-e2fsck.jcs              6
logs/bounded/{cell}/{host}/serial.log                        6
logs/bounded/{cell}/{host}/diagnostic.log                    6
equality/consumer-endpoints.jcs                              1
```

`{cell}` expands in LL-K8, LL-K9, LL-K10 order. `{host}` expands Intel then
AMD. The counts sum to 88. Parent-directory expansion yields exactly 39
directories, including `.`. No other path or empty directory is allowed.

The manifest domains are:

```text
PublishedDirectoryRowV2 row_id tetra.published-directory-row.v2
PublishedFileRowV2 row_id tetra.published-file-row.v2
PublishedTreeManifestV2 manifest_id tetra.published-tree-manifest.v2
```

## 15. Typed consumer equality endpoints

The absent legacy consumer fields are represented by complete prospective
endpoint objects. This record does not edit their canonical consumers.

`P316KernelProducerBindingV2` has exactly:

```text
schema:P316KernelProducerBindingV2
p316_sha256:h64
kernel_cell_producer_decision_id:token
kernel_cell_source_set_id:h64
kernel_config_set_id:h64
kernel_image_set_id:h64
initramfs_id:h64
ext4_seed_id:h64
qemu_runtime_id:h64
kernel_cell_result_set_id:h64
binding_id:h64
```

`p316_sha256` equals section 2. The decision ID is
`P333-LANDLOCK-KERNEL-CONFIG-IMAGE-PRODUCER-V3`.

`ArchitectureAcceptanceKernelBindingV2` has exactly:

```text
schema:ArchitectureAcceptanceKernelBindingV2
architecture_acceptance_id:h64
kernel_cell_result_set_id:h64
binding_id:h64
```

`KernelCellV2` has exactly:

```text
schema:KernelCellV2
cell:cell
host_class:host_class
producer_result_id:h64
kernel_cell_id:h64
```

Exactly six `KernelCellV2` objects exist in section 1 order.

`G04KernelCellBindingV2` and `G06KernelCellBindingV2` each have:

```text
schema:G04KernelCellBindingV2|G06KernelCellBindingV2
gate_id:G04|G06
kernel_cell_result_set_id:h64
binding_id:h64
```

The schema and gate must match. Their five domains are in section 13.10.

`ConsumerEndpointRowV2` has exactly:

```text
schema:ConsumerEndpointRowV2
ordinal:u8
consumer_schema:P316KernelProducerBindingV2|
  ArchitectureAcceptanceKernelBindingV2|KernelCellV2|
  G04KernelCellBindingV2|G06KernelCellBindingV2
consumer_field:closed endpoint field enum below
producer_field:closed result-set field path enum below
cardinality:1|6
value_kind:DECISION_ID|BINDING_ID|SET_ID|RESULT_ID
row_id:h64
```

The `consumer_field` enum is exactly:

```text
kernel_cell_producer_decision_id
kernel_cell_source_set_id
kernel_config_set_id
kernel_image_set_id
initramfs_id
ext4_seed_id
qemu_runtime_id
kernel_cell_result_set_id
producer_result_id
```

The `producer_field` enum is exactly:

```text
result_set.decision_id
result_set.source_set.set_id
result_set.kernel_config_set.set_id
result_set.kernel_image_set.set_id
result_set.initramfs_set.set_id
result_set.ext4_seed_set.set_id
result_set.qemu_runtime_binding_id
result_set.result_set_id
result_set.results[cell,host_class].producer_result_id
```

`ConsumerEndpointManifestV2` has exactly:

```text
schema:ConsumerEndpointManifestV2
row_count:12
rows:exact_array<ConsumerEndpointRowV2,12>
manifest_id:h64
```

The row and manifest domains are in section 13.10. No endpoint string outside
the two closed enums parses.

The twelve exact rows are:

```text
01 P316KernelProducerBindingV2
   kernel_cell_producer_decision_id
   =result_set.decision_id
   cardinality=1 value=DECISION_ID
02 P316KernelProducerBindingV2.kernel_cell_source_set_id
   =result_set.source_set.set_id
   cardinality=1 value=SET_ID
03 P316KernelProducerBindingV2.kernel_config_set_id
   =result_set.kernel_config_set.set_id
   cardinality=1 value=SET_ID
04 P316KernelProducerBindingV2.kernel_image_set_id
   =result_set.kernel_image_set.set_id
   cardinality=1 value=SET_ID
05 P316KernelProducerBindingV2.initramfs_id
   =result_set.initramfs_set.set_id
   cardinality=1 value=SET_ID
06 P316KernelProducerBindingV2.ext4_seed_id
   =result_set.ext4_seed_set.set_id
   cardinality=1 value=SET_ID
07 P316KernelProducerBindingV2.qemu_runtime_id
   =result_set.qemu_runtime_binding_id
   cardinality=1 value=BINDING_ID
08 P316KernelProducerBindingV2.kernel_cell_result_set_id
   =result_set.result_set_id
   cardinality=1 value=RESULT_ID
09 ArchitectureAcceptanceKernelBindingV2.kernel_cell_result_set_id
   =result_set.result_set_id
   cardinality=1 value=RESULT_ID
10 KernelCellV2.producer_result_id
   =result_set.results[cell,host_class].producer_result_id
   cardinality=6 value=RESULT_ID
11 G04KernelCellBindingV2.kernel_cell_result_set_id
   =result_set.result_set_id
   cardinality=1 value=RESULT_ID
12 G06KernelCellBindingV2.kernel_cell_result_set_id
   =result_set.result_set_id
   cardinality=1 value=RESULT_ID
```

Each endpoint object is validated independently, then all 12 equalities are
compared as typed bytes. Parsing-compatible but unequal IDs reject with
`EQUALITY_ENDPOINT_MISMATCH`.

## 16. Ownership, resource limits and failure enum

One dedicated unprivileged UID owns one complete request. The host launcher
uses private mount, PID, user, IPC, UTS, cgroup and network namespaces, no
network, no supplementary groups and `no_new_privs`. Only QEMU receives
`/dev/kvm`. Cells and hosts run sequentially under the one section 12 lease.

Exact bounds are:

```text
wall time per six-run request       1800 seconds
resident memory per QEMU        1879048192 bytes
QEMU guest memory               1610612736 bytes
pids                                      64
open FDs                                  128
CPU quota                           200 percent
scratch reservation              8589934592 bytes
accepted output reservation       8589934592 bytes
retained failed instances                   2
failed-instance age        86400000000000 nanoseconds
```

Preflight runs only after startup recovery. `statvfs`, project quota and
cgroup v2 must prove both reservations plus current usage. Exact controllers
are `memory.max`, `pids.max` and `cpu.max`. Crossing a bound returns
`CAPACITY_EXCEEDED` without retry or widening.

Temporary names are request ID plus a monotonic ordinal. Creation uses O_EXCL.
Publication uses `RENAME_NOREPLACE` and parent fsync. An existing final name
returns `OUTPUT_COLLISION` even if bytes agree.

### 16.1 Closed failure codes

`failure_code` is exactly this 49-value enum:

```text
01 INPUT_STALE
02 INPUT_SUBSTITUTED
03 INPUT_TRUNCATED
04 SOURCE_SIGNATURE_INVALID
05 SOURCE_TREE_MISMATCH
06 TOOLCHAIN_CLOSURE_MISMATCH
07 CONFIG_UNRECOGNIZED_SYMBOL
08 CONFIG_DEPENDENCY_DROP
09 CONFIG_REPLAY_MISMATCH
10 KERNEL_BUILD_MISMATCH
11 INITRAMFS_FORMAT_INVALID
12 INITRAMFS_REPLAY_MISMATCH
13 EXT4_LAYOUT_MISMATCH
14 EXT4_SEED_NONDETERMINISTIC
15 DISK_REUSE_DETECTED
16 FSVERITY_ORDER_INVALID
17 FSVERITY_DESCRIPTOR_MISMATCH
18 QEMU_RUNTIME_MISMATCH
19 QEMU_KVM_UNAVAILABLE
20 QEMU_FIRMWARE_MISMATCH
21 QEMU_TOPOLOGY_MISMATCH
22 QMP_PROTOCOL_INVALID
23 BOOT_TIMEOUT
24 BOOT_PROTOCOL_INVALID
25 LANDLOCK_ABI_MISMATCH
26 ERRATA_SET_MISMATCH
27 BEHAVIOR_MISMATCH
28 SHUTDOWN_UNCLEAN
29 CAPACITY_EXCEEDED
30 OUTPUT_COLLISION
31 CRASHED
32 INTERNAL_INVARIANT
33 SHUTDOWN_REQUEST_MISSING
34 SHUTDOWN_DIRECTION_INVALID
35 SHUTDOWN_ACK_MISSING
36 SHUTDOWN_ACK_LOST
37 SHUTDOWN_ACK_TIMEOUT
38 SHUTDOWN_ACK_INVALID
39 SHUTDOWN_STOP_TIMEOUT
40 SHUTDOWN_EXIT_TIMEOUT
41 ADMISSION_BUSY
42 ADMISSION_ROOT_MISMATCH
43 JOURNAL_INVALID
44 RECOVERY_AMBIGUOUS
45 RECOVERY_WRITER_LIVE
46 QUARANTINE_CAPACITY
47 SCHEMA_INVALID
48 SCHEMA_FIXTURE_NONAUTHORITATIVE
49 EQUALITY_ENDPOINT_MISMATCH
```

`failure_phase` is exactly:

```text
INPUT SOURCE TOOLCHAIN CONFIG KERNEL_BUILD INITRAMFS EXT4_SEED DISK_COPY
GUEST_FSVERITY QEMU_LAUNCH QMP BOOT BEHAVIOR SHUTDOWN_REQUEST
SHUTDOWN_ACK QEMU_EXIT ADMISSION RECOVERY QUARANTINE SCHEMA_CONSTRUCTION
PUBLICATION CLEANUP INTERNAL
```

Codes 33 through 40 map to the phase named by request, ack or exit. Codes 41
and 42 map to ADMISSION. Codes 43 through 45 map to RECOVERY. Code 46 maps to
QUARANTINE. Codes 47 and 48 map to SCHEMA_CONSTRUCTION. Code 49 maps to
PUBLICATION. Codes 1 through 32 retain the phase named by their subsystem;
`CRASHED` uses CLEANUP and `INTERNAL_INVARIANT` uses INTERNAL.

Only `ACCEPTED` with `FailureNoneV2` is consumer input. errno, signal and text
are diagnostic and cannot change a code.

## 17. Positive probes and negative mutations

The future evidence suite contains these mandatory positive probes:

```text
PV01 two config roots retain all 99 rows and emit equal full configs
PV02 two kernel roots emit equal complete kernel artifact sets
PV03 two newc writers and two parsers agree on every archive byte
PV04 two ext4 seed roots agree for all three corrected identities
PV05 each output completes the exact fs-verity lifecycle
PV06 QEMU 11.0.2 KVM boots all six rows with three resource reads
PV07 READY, REQUEST, RESULT, shutdown request and ack replay by bytes
PV08 every disk begins at its cell seed digest and is never reused
PV09 six results recompute one result-set ID and all 12 equality edges
PV10 Rust and Go schema engines emit one equal six-row fixture
PV11 a second concurrent launch fails before allocation
PV12 every journal crash cut recovers with no live writer or partial result
PV13 quarantine remains at most two across same-boot and reboot replay
PV14 FD 13 executes and re-attests one inode before and after a path rename
PV15 two newc engines reproduce all 138 P316-capable archive rows
PV16 Rust and Go reproduce fixture, five frames and every nested V3 identity
PV17 concurrent, recreate and inode-swap lock probes admit one owner
PV18 every owner publish cut has one exact recovery classification
```

Each negative mutation changes only its stated fact and has a fresh control:

```text
NV01 add CONFIG_TETRA_GHOST -> CONFIG_UNRECOGNIZED_SYMBOL
NV02 force CONFIG_SECURITY_LANDLOCK=n -> CONFIG_DEPENDENCY_DROP
NV03 truncate the final .config LF -> CONFIG_REPLAY_MISMATCH
NV04 swap LL-K8 and LL-K9 config -> INPUT_SUBSTITUTED
NV05 gzip newc bytes -> INITRAMFS_FORMAT_INVALID
NV06 reorder init and bin entries -> INITRAMFS_REPLAY_MISMATCH
NV07 append a byte after the terminal boundary -> INITRAMFS_FORMAT_INVALID
NV08 change an ext4 UUID bit -> EXT4_LAYOUT_MISMATCH
NV09 enable lazy inode initialization -> EXT4_SEED_NONDETERMINISTIC
NV10 boot the immutable seed -> DISK_REUSE_DETECTED
NV11 chmod before enabling fs-verity -> FSVERITY_ORDER_INVALID
NV12 use raw SHA-256 as measured digest -> FSVERITY_DESCRIPTOR_MISMATCH
NV13 retain one writable FD at enable -> FSVERITY_ORDER_INVALID
NV14 change bios-256k.bin one bit -> QEMU_FIRMWARE_MISMATCH
NV15 choose pc-q35-10.2 -> QEMU_TOPOLOGY_MISMATCH
NV16 allow TCG fallback -> QEMU_KVM_UNAVAILABLE
NV17 add an implicit NIC -> QEMU_TOPOLOGY_MISMATCH
NV18 truncate READY to 4095 bytes -> BOOT_PROTOCOL_INVALID
NV19 change READY sequence -> BOOT_PROTOCOL_INVALID
NV20 delay READY past 30 seconds -> BOOT_TIMEOUT
NV21 report ABI 9 for LL-K8 -> LANDLOCK_ABI_MISMATCH
NV22 substitute AMD profile for Intel -> INPUT_SUBSTITUTED
NV23 reuse a prior work disk -> DISK_REUSE_DETECTED
NV24 alter the P316 request digest -> INPUT_STALE
NV25 publish to an existing final name -> OUTPUT_COLLISION
NV26 kill QEMU after disk write -> CRASHED and nonreusable quarantine
NV27 remove each of six dependency rows -> CONFIG_DEPENDENCY_DROP
NV28 force CONFIG_DEBUG_KERNEL=n -> CONFIG_DEPENDENCY_DROP
NV29 restore CONFIG_X86_X32 -> CONFIG_UNRECOGNIZED_SYMBOL
NV30 change kvmvapic.bin one bit -> QEMU_FIRMWARE_MISMATCH
NV31 omit kvmvapic.bin -> QEMU_FIRMWARE_MISMATCH
NV32 omit shutdown request -> SHUTDOWN_REQUEST_MISSING
NV33 reverse shutdown frame direction -> SHUTDOWN_DIRECTION_INVALID
NV34 omit the complete ack -> SHUTDOWN_ACK_MISSING
NV35 send a partial ack then EOF -> SHUTDOWN_ACK_LOST
NV36 delay every ack byte to deadline -> SHUTDOWN_ACK_TIMEOUT
NV37 mutate ack phase, status or ID -> SHUTDOWN_ACK_INVALID
NV38 encode a newc mode as an integer -> SCHEMA_INVALID
NV39 delete one key from each nested schema -> SCHEMA_INVALID
NV40 mutate each equality endpoint -> EQUALITY_ENDPOINT_MISMATCH
NV41 start a second request under the lease -> ADMISSION_BUSY
NV42 kill after every journal state -> CRASHED and bounded recovery
NV43 require a third unsafe quarantine -> QUARANTINE_CAPACITY
NV44 break one journal hash-chain link -> JOURNAL_INVALID
NV45 replace producer path before trusted open -> INPUT_SUBSTITUTED
NV46 execute diagnostic path instead of FD 13 -> INPUT_SUBSTITUTED
NV47 omit a P316 executable or role object -> INITRAMFS_REPLAY_MISMATCH
NV48 collapse coordinator, constructor or target into runner -> SCHEMA_INVALID
NV49 remove RESOURCE or READ_TRACE from kind -> SCHEMA_INVALID
NV50 change a payload domain or identity preimage -> SCHEMA_INVALID
NV51 flip one decoded fixture byte -> SCHEMA_FIXTURE_NONAUTHORITATIVE
NV52 make Rust and Go disagree on a frame -> SCHEMA_FIXTURE_NONAUTHORITATIVE
NV53 open or create a lock by pathname -> ADMISSION_ROOT_MISMATCH
NV54 unlink and recreate the lock pathname -> ADMISSION_ROOT_MISMATCH
NV55 substitute the pre-opened lock inode -> ADMISSION_ROOT_MISMATCH
NV56 create journal zero before owner fsync -> JOURNAL_INVALID
NV57 remove the owner for a journal -> RECOVERY_AMBIGUOUS
NV58 corrupt owner bytes or owner ID -> RECOVERY_AMBIGUOUS
NV59 bind one journal to another owner -> RECOVERY_AMBIGUOUS
NV60 crash at each owner publication cut -> exact section 12.5 replay class
```

NV27 expands to six one-row mutations. NV37 expands to three one-field
mutations. NV39 expands once per schema in section 13. NV40 expands to 12
one-edge mutations. NV42 expands to every state in section 12.3 before its
next durable transition. NV47 expands over eight executable roles, the role
manifest and 120 role objects. NV50 expands over every section 13.10 domain.
NV60 expands over all eight owner crash cuts. A post-open rename is a PV14
success: inode, artifact digest and receipt stay equal after path change.

Every mutation compares exact failure code and phase, no accepted result, no
reusable work disk, terminal journal state and cleanup receipt. Diagnostic
fixtures never satisfy a positive probe.

## 18. Five P329 P1 dispositions

### P329-R1-P1-01 producer executable ambient path authority

Disposition: `CLOSED_IN_P333_DECISION_LAYER`.

Sections 13.5.1 and 14 freeze one typed immutable producer executable, the
complete source/build/accepted-toolchain/fs-verity/mount/device/inode identity,
fixed FD 13 and `execveat(AT_EMPTY_PATH)`. The namespace path is diagnostic.
Pre-open substitution rejects; post-open rename, unlink or replacement cannot
change the executed inode. PV14, NV45 and NV46 are the direct checks.

### P329-R1-P1-02 initramfs cannot execute P316

Disposition: `CLOSED_IN_P333_DECISION_LAYER`.

Sections 8 and 13.3 freeze distinct coordinator, constructor, Rust target,
Go target, comparator A, comparator B, runner, init, role manifest and 120 role
objects. They freeze archive rows, two disjoint newc engines, two parsers,
source FDs 192..319 and child FDs 127, 125 and 3..123. No role may collapse
into the runner or ambient source. PV15, NV47 and NV48 are direct checks.

### P329-R1-P1-03 schema and identity graph underdetermined

Disposition: `CLOSED_IN_P333_DECISION_LAYER`.

Sections 5 and 13 close every scalar, nested schema, type, order, domain and
preimage. `OrderedArtifactManifestV2.kind` includes `RESOURCE` and
`READ_TRACE`. Section 13.11 publishes complete fixture bytes, one digest,
five frame digests and a complete independent construction procedure.
PV16, NV49 through NV52 are direct checks.

### P329-R1-P1-04 pathname replacement defeats the OFD lock

Disposition: `CLOSED_IN_P333_DECISION_LAYER`.

Section 12.1 freezes a trusted-launcher-opened immutable FD 10, canonical
mount/device/inode/generation/file-handle identity and one-byte OFD range.
Lock parent is nonwritable; journal creation uses distinct FD 14. No
`O_CREAT`, path reopen or producer-selected root exists. Unlink, recreate
and inode substitution fail before allocation. PV17 and NV53 through NV55
are direct checks.

### P329-R1-P1-05 durable owner classification unreplayable

Disposition: `CLOSED_IN_P333_DECISION_LAYER`.

Sections 12.2 through 12.6 freeze exact `HostLeaseOwnerV2` bytes, path,
preimage, publish/readback/fsync order, owner-before-journal invariant, crash
cuts, same/prior/corrupt classification, terminal archive and bounded
retention. Every journal entry binds owner ID and raw digest. Missing, corrupt
or substituted owner bytes prohibit allocation. PV18 and NV56 through NV60
are direct checks.

All five literal P329 finding IDs are closed at the decision layer. Open P0
is zero and open P1 is zero subject to the required targeted nonauthor
recheck. Actual builds, guest execution, KVM evidence and canonical
integration remain outside this record.

## 19. Twelve legacy item dispositions

Each legacy item has one explicit disposition:

```text
01 source tag, commit and tree
   CLOSED_IN_P333 by sections 2 and 13.2
02 config rows, argv, environment, tools and replay
   CLOSED_IN_P333 by sections 6, 7 and 13.3
03 unrecognized, dependency, prompt and salt policy
   CLOSED_IN_P333 by sections 6.1, 6.2 and 17
04 compiler, host closure and kernel outputs
   CLOSED_IN_P333 by sections 2.2, 7 and 13.2
05 reproducibility variables and paths
   CLOSED_IN_P333 by sections 5 through 7
06 deterministic uncompressed newc
   CLOSED_IN_P333 by sections 8 and 13.3
07 ext4, fs-verity, crash and ownership
   CLOSED_IN_P333 by sections 9, 12 and 13.4
08 QEMU, KVM, CPU, devices and timeout
   CLOSED_IN_P333 by sections 10, 11 and 13.5
09 boot, init, ABI, errata and logs
   CLOSED_IN_P333 by sections 9, 11 and 13.6
10 schemas, producer, replay and evidence
   CLOSED_IN_P333 by sections 13 through 15
11 bounds, lifecycle and compatibility
   CLOSED_IN_P333 by sections 12, 16 and 20
12 positive and negative vectors
   CLOSED_IN_P333 by section 17
```

The legacy firmware-absence request remains amended. Direct kernel boot reads
three declared firmware/ROM resources. Ambient firmware is not compatible.

G1-MAT-01's producer portion is closed only at this decision layer. The gate
itself remains unfulfilled until accepted nonauthor review, implementation,
corrected ADR integration and real six-run evidence exist.

## 20. Compatibility, invalidation and migration

P322, P325 and every V1/V2 authority object remain immutable history. There
is no alias or restamp from a prior decision ID, incomplete V2 request,
pathname-selected executable, ten-entry initramfs, path-created lock, owner
memo, old fixture or old result set into P333 V3.

The corrected Materialization ADR must equality-bind:

```text
the exact P316 digest from section 2
this decision's final current-byte digest
one accepted targeted nonauthor P333 review ID and raw digest
one complete AcceptedNativeToolchainCapsuleBindingV3
the prospective six-row V3 result_set_id
the complete 12-row consumer endpoint manifest
the ProducerExecutableBindingV3 and admission launcher binding
```

The accepted-toolchain object is authoritative only after the P330 successor
and its independent acceptance are final. P318 remains diagnostic history.
Current P316 is not rewritten. Corrected V3 consumers supply the absent
executable, role, owner and endpoint fields under sections 8, 12, 13 and 15.

Architecture acceptance, Materialization schemas/profiles, kernel cells,
launcher, G04/G06 evidence, qualification and publication advance together.
P219, P224 and P245 consume one identical accepted authority set. No old
result is restamped, rebound or accepted by parsing compatibility.

Any change in this list requires a versioned successor and invalidates every
dependent result:

```text
source tag, commit, tree, signature or normalized archive
accepted-toolchain contract bytes, review set, schema or source set
producer executable source, build, digest, build ID, fs-verity or fixed FD
config row, overlay, normalized postcondition or Kconfig command
kernel compiler, build environment, command, output or validator
newc entry, role, FD map, mode, header, padding, payload or parser
ext4 value, feature, option, copy rule or fs-verity order
QEMU source, option ROM, firmware, machine, CPU, device, argv or FD
host profile, protocol frame, sequence, deadline or failure mapping
schema key, type, count, domain, preimage, fixture or equality endpoint
lock identity/range, owner bytes, journal state, crash action or retention
resource bound, publication rule, review subject or decision digest
```

Invalidation is transitive through typed IDs. Historical immutable CAS bytes
may remain evidence only for their exact historical authority.

The currently invalidated consumers are:

```text
current Materialization ADR kernel-producer completeness claim
ArchitectureAcceptanceV1 and successors using P322 or P325 authority
Materialization object, profile, request, result and kernel-cell schemas
kernel-cell launcher and six-run qualification
G04 and G06 kernel-cell result-set claims
publication and release bindings
P219, P224 and P245 descendants
roadmap, ledger or state projections claiming G1-MAT-01 complete
```

Migration constructs new V3 objects from source bytes. It never mutates a V2
object in place. Canonical integration may begin only after the targeted
P333 recheck accepts exact final bytes; real build and KVM gates remain future
evidence producers, not current blockers or current claims.

## 21. Review slots, change control and nonclaims

The review slots are:

```text
author=/root/g2_a8_v7_repair_author
targeted_nonauthor_recheck=REQUIRED_AFTER_FINAL_BYTE_FREEZE
integration_owner=/root
repair=ROOT_TARGETED_PATCH_ONLY_FOR_ADMITTED_P0_OR_P1
final_red_team=DOWNSTREAM_INTEGRATED_ROADMAP_GATE
```

The targeted reviewer must reproduce the six packet/input digests in section
2, final P333 digest, source identities, matrix totals, 97/2/99 config counts,
all six ext4 values, three QEMU resources, 138 initramfs rows, eight P316
executable roles, 120 role objects, five frame digests, 49 failure codes,
39 directories, 88 files, 12 equality rows, five literal P329 dispositions
and 12 legacy dispositions.

It must also execute the pre-open/post-open executable probes, newc engine
equality, fixture reconstruction, immutable-lock substitution probes and every
owner crash cut. Only an admitted current-byte P0 or P1 can require a targeted
patch or successor. Style, novelty or an unproven alternative cannot reopen
the frozen family.

The exact `nonclaim` enum and result order are:

```text
HISTORICAL_CAUSE_UNPROVEN
NO_PUBLISHER_AUTHENTICITY
NO_METADATA_IMMUTABILITY
SHARED_HOST_TRUST
BOUNDED_CAPACITY
QUALIFIED_HOSTS_ONLY
NO_INSTANCE_EVIDENCE
NO_CANONICAL_INTEGRATION
```

Residual P2 risks and nonclaims are:

1. Existing evidence does not prove the prior host filesystem failure cause.
2. fs-verity integrity is not publisher authenticity.
3. fs-verity does not make pathnames or ext4 metadata immutable.
4. Host and guest checks share host kernel, firmware and hardware trust.
5. Bounded storage may reject valid work under pressure.
6. Intel and AMD do not prove other CPU or microcode portability.
7. This record creates no image, binary, host profile or six-run evidence.
8. This record edits no canonical ADR, renderer, roadmap, ledger or state.

No residual item delegates a technical choice to an implementer. No agent
review is represented as an external-person attestation or legal approval.

## 22. Author acceptance statement

The packet is solved directly at the requested final consolidated-decision
layer. No alternate VM family, defconfig, ambient firmware, pathname-selected
executable, automatic pin, mock image, wrapper or report-only substitute
enters the delivery path.

Structured author result:

```text
VERDICT=ACCEPTABLE
STATUS=DECIDED_PROPOSAL_PENDING_TARGETED_NONAUTHOR_RECHECK
OPEN_P0_DECISION_LAYER=0
OPEN_P1_DECISION_LAYER=0
P329_P1_DISPOSITIONS_CLOSED=5
LEGACY_DISPOSITIONS=12
ACTUAL_IMAGE_BUILD=false
ACTUAL_KERNEL_OR_QEMU_EXECUTION=false
ACTUAL_KVM_QUALIFICATION=false
CANONICAL_INTEGRATION_AUTHORIZED=false
```

The handoff binds final digest, bytes, LF count, maximum physical line, mode,
two quiet reads, forbidden-token scan, fixture and frame digests,
matrix/count arithmetic and scoped diff checks. A file cannot contain its own
final digest without changing it.

## Appendix B — exact P338 override bytes

# P338 P333 kernel producer V4 targeted repair

Decision ID:
`P338-P333-KERNEL-PRODUCER-V4-TARGETED-REPAIR`.

Status: `DECIDED_PROPOSAL_PENDING_TARGETED_NONAUTHOR_RECHECK`.

Author verdict: `ACCEPTABLE`.

Author: `/root/g2_p338_p333_repair_author`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

## 1. Finite normative effect

This is the complete targeted successor override for exactly
`P337-R1-P1-01` and `P337-R1-P1-02`. Its immutable causal inputs are:

```text
P333_SUBJECT=
689a55390b478b329f7700d5951c997db5c899c5a51bce992d3b4671241e1935
P337_RESULT=
c3168578258e87d60077f5748099be719c1680dfc4a0a01cb43cf415f8c01614
```

P333 and P337 were read completely. The section 6 releases and section 9
ext4 identities were read from the exact P333 subject bytes above.

The contradiction ledger is diagnostic workflow state, never a causal
product input. Its packet-start snapshot was
`8aa21e0e94c62df9ffd6528b0654c601950bcd22c50dbfd7d398182833329ec4`;
later disjoint A8 and Toolchain refinements produced current digest
`c7afeb8686e4ff990b3e722c888345129fb0380fcaf477acecf46a8036cc6b3e`.
That diagnostic drift changes neither P333 nor P337 and does not invalidate
this targeted successor.

This record replaces only these two P333 regions:

1. the complete section 13.11 constructibility-fixture constructor, fixture
   bytes, payload identities, frame digests and stream digest; and
2. the section 12.4 through 12.6 branch for the crash after final owner
   publication and FD 15 fsync but before journal creation.

Sections 2 and 3 below are the complete normative replacement text. Every
other byte of P333 remains normative through the exact `P333_SUBJECT` digest.
In particular, this override preserves every accepted FD13, P316, schema,
domain, lock, bound, failure, endpoint, migration and nonclaim decision. It
does not rename a V3 schema, widen a field, add a sentinel, alter a consumer,
or select another producer family.

The fixture still constructs the P333 V3 schema graph. The V4 label identifies
this targeted decision successor; it does not restamp or alias an old object.
Canonical integration still requires an accepted targeted nonauthor recheck
of these exact successor bytes.

## 2. Complete constructibility-fixture replacement

### 2.1 Engines, scalar seed and identity order

The two independent engines remain:

```text
engine_a=tetra-p333-schema-rust-v3
engine_b=tetra-p333-schema-go-v3
purpose=SCHEMA_CONSTRUCTION_ONLY
identity_schema_count=73
qualification_rows=6
happy_frames=5
```

They share only the normative P333-plus-P338 bytes. They share no parser,
canonicalizer, ID code, frame constructor, newc implementation, fixture
generator or schema implementation.

For every RFC 6901 scalar pointer `P`, compute:

```text
PB=ASCII(P)
S=SHA256(
  ASCII("tetra.p333.schema-fixture-field.v3") || U8(0) ||
  U64BE(len(PB)) || PB
)
```

No JSON escaping, URI decoding or Unicode normalization changes `PB`. Array
indices are unpadded decimal. Object member names are the exact schema keys.
The scalar mapping is:

```text
h64=lowercase hex S
h40=first 40 lowercase hex characters of S
uuid=first 16 S bytes, then set RFC-4122 version 4 and variant 1 bits
token="v-" plus first 16 lowercase hex characters of S
relpath="v/" plus first 16 lowercase hex characters of S
optional_relpath=relpath unless the lifecycle field is explicitly absent
u8=1 plus unsigned first eight S bytes modulo 255
u16=1 plus unsigned first eight S bytes modulo 65535
u32=1 plus unsigned first eight S bytes modulo 4294967295
u53=1 plus unsigned first eight S bytes modulo 9007199254740991
bool=true
enum=first printed member unless this section fixes a production value
mode=the exact schema field mode
identity=recomputed inside-out; never seeded and never copied from input
```

The unsigned scalar is the big-endian integer represented by the first eight
bytes of `S`. Fixed counts, ordinals and production values override seed
mapping only where the pointer registry below says `FIXED` or `SELECT`.
`COPY` is an explicit equality edge and never a second identity derivation.
`IDENTITY` is computed after all nonidentity fields and nested identities.
`DERIVED` is computed from the exact payload or frame bytes.

The default P333 section 5 identity formula remains:

```text
body=JCS(the complete object with only its identity key removed)
id=SHA256(ASCII(domain) || U8(0) || U64BE(len(body)) || body)
```

The two shutdown IDs use the identical byte formula with their custom P333
domains. All five payload objects are complete before their IDs are inserted.

### 2.2 Exhaustive RFC 6901 pointer registry

This registry enumerates every scalar in fixture metadata and the five
payloads. There are exactly 150 rows: 90 metadata rows and 60 payload rows.

```text
/schema FIXED P333ConstructibilityFixtureV1
/decision_id FIXED P333-LANDLOCK-KERNEL-CONFIG-IMAGE-PRODUCER-V3
/scalar_rule FIXED P333-RFC6901-SCALAR-V3
/cardinalities/consumer_endpoints FIXED 12
/cardinalities/frames FIXED 5
/cardinalities/guest_executables FIXED 8
/cardinalities/initramfs_entries FIXED 138
/cardinalities/kernel_cells FIXED 3
/cardinalities/qualification_results FIXED 6
/cardinalities/role_objects FIXED 120
/cardinalities/source_fds FIXED 128
/identity_schemas/0 FIXED ArtifactFileV2
/identity_schemas/1 FIXED ArtifactManifestRowV2
/identity_schemas/2 FIXED OrderedArtifactManifestV2
/identity_schemas/3 FIXED ReplayReceiptV2
/identity_schemas/4 FIXED BuildEnvironmentRowV3
/identity_schemas/5 FIXED DeterministicBuildManifestV3
/identity_schemas/6 FIXED ReadTraceRowV3
/identity_schemas/7 FIXED ReadTraceV3
/identity_schemas/8 FIXED KernelSourceBindingV2
/identity_schemas/9 FIXED KernelSourceSetV2
/identity_schemas/10 FIXED ToolSourceV2
/identity_schemas/11 FIXED ToolchainBindingV3
/identity_schemas/12 FIXED KernelConfigBindingV2
/identity_schemas/13 FIXED KernelArtifactRowV2
/identity_schemas/14 FIXED KernelArtifactBindingV2
/identity_schemas/15 FIXED InitramfsEntryV3
/identity_schemas/16 FIXED GuestImmutableArtifactV3
/identity_schemas/17 FIXED GuestExecutableRowV3
/identity_schemas/18 FIXED GuestRoleRowV3
/identity_schemas/19 FIXED GuestSourceFdRowV3
/identity_schemas/20 FIXED P316GuestPayloadManifestV3
/identity_schemas/21 FIXED InitramfsManifestV3
/identity_schemas/22 FIXED InitramfsBindingV3
/identity_schemas/23 FIXED Ext4RecipeV2
/identity_schemas/24 FIXED Ext4SeedBindingV2
/identity_schemas/25 FIXED WritableDiskBindingV2
/identity_schemas/26 FIXED FsVerityRowV2
/identity_schemas/27 FIXED FsVerityManifestV2
/identity_schemas/28 FIXED QemuResourceRowV2
/identity_schemas/29 FIXED QemuResourceManifestV2
/identity_schemas/30 FIXED QemuRuntimeBindingV2
/identity_schemas/31 FIXED HostObservationRowV2
/identity_schemas/32 FIXED HostKvmProfileV2
/identity_schemas/33 FIXED AcceptedNativeToolchainCapsuleBindingV3
/identity_schemas/34 FIXED ImmutableExecutableArtifactV3
/identity_schemas/35 FIXED ProducerExecutableBindingV3
/identity_schemas/36 FIXED ProducerExecIdentityReceiptV1
/identity_schemas/37 FIXED HostAdmissionAnchorV3
/identity_schemas/38 FIXED DescriptorDirectoryIdentityV3
/identity_schemas/39 FIXED HostAdmissionLauncherReceiptV3
/identity_schemas/40 FIXED HostLeaseOwnerV2
/identity_schemas/41 FIXED HostLeaseOwnerTerminalV2
/identity_schemas/42 FIXED HostLeaseOwnerRetentionAccumulatorV1
/identity_schemas/43 FIXED HostWorkJournalEntryV2
/identity_schemas/44 FIXED QuarantineReceiptV2
/identity_schemas/45 FIXED ReadyPayloadV2
/identity_schemas/46 FIXED RequestPayloadV2
/identity_schemas/47 FIXED ResultPayloadV2
/identity_schemas/48 FIXED ShutdownRequestPayloadV2
/identity_schemas/49 FIXED ShutdownAckPayloadV2
/identity_schemas/50 FIXED BootFrameReceiptV3
/identity_schemas/51 FIXED BootProtocolBindingV3
/identity_schemas/52 FIXED TimingV2
/identity_schemas/53 FIXED CleanupReceiptV3
/identity_schemas/54 FIXED AdmissionReceiptV3
/identity_schemas/55 FIXED AggregateBindingRowV3
/identity_schemas/56 FIXED AggregateBindingSetV3
/identity_schemas/57 FIXED KernelCellRequestV3
/identity_schemas/58 FIXED HostClassRequestV3
/identity_schemas/59 FIXED CapacityRequestV3
/identity_schemas/60 FIXED MaterializationKernelCellProducerResultV3
/identity_schemas/61 FIXED MaterializationKernelCellProducerResultSetV3
/identity_schemas/62 FIXED MaterializationKernelCellProducerRequestV3
/identity_schemas/63 FIXED ConsumerEndpointRowV2
/identity_schemas/64 FIXED ConsumerEndpointManifestV2
/identity_schemas/65 FIXED P316KernelProducerBindingV2
/identity_schemas/66 FIXED ArchitectureAcceptanceKernelBindingV2
/identity_schemas/67 FIXED KernelCellV2
/identity_schemas/68 FIXED G04KernelCellBindingV2
/identity_schemas/69 FIXED G06KernelCellBindingV2
/identity_schemas/70 FIXED PublishedDirectoryRowV2
/identity_schemas/71 FIXED PublishedFileRowV2
/identity_schemas/72 FIXED PublishedTreeManifestV2
/frame_sha256/0 DERIVED FRAME_01
/frame_sha256/1 DERIVED FRAME_02
/frame_sha256/2 DERIVED FRAME_03
/frame_sha256/3 DERIVED FRAME_04
/frame_sha256/4 DERIVED FRAME_05
/control_stream_sha256 DERIVED CONTROL_STREAM
/payloads/0/boot_nonce SEED h64
/payloads/0/bzimage_sha256 SEED h64
/payloads/0/cell FIXED LL-K8
/payloads/0/config_bytes_sha256 SEED h64
/payloads/0/direction FIXED guest_to_host
/payloads/0/disk_uuid SELECT cell.disk_uuid
/payloads/0/initramfs_sha256 SEED h64
/payloads/0/kernel_release SELECT cell.kernel_release
/payloads/0/landlock_abi SELECT cell.landlock_abi
/payloads/0/ready_id IDENTITY tetra.ready-payload.v2
/payloads/0/schema FIXED ReadyPayloadV2
/payloads/0/sequence FIXED 1
/payloads/0/type FIXED READY
/payloads/1/cell FIXED LL-K8
/payloads/1/deadline_boottime_ns FIXED 10000000000
/payloads/1/direction FIXED host_to_guest
/payloads/1/expected_errata_set_id SEED h64
/payloads/1/expected_landlock_abi SELECT cell.landlock_abi
/payloads/1/input_manifest_id SEED h64
/payloads/1/operation_set_id SEED h64
/payloads/1/request_frame_id IDENTITY tetra.request-payload.v2
/payloads/1/request_id SEED h64
/payloads/1/schema FIXED RequestPayloadV2
/payloads/1/sequence FIXED 1
/payloads/1/type FIXED REQUEST
/payloads/2/behavior_result_id SEED h64
/payloads/2/cell FIXED LL-K8
/payloads/2/direction FIXED guest_to_host
/payloads/2/errata_set_id COPY /payloads/1/expected_errata_set_id
/payloads/2/landlock_abi SELECT cell.landlock_abi
/payloads/2/request_id COPY /payloads/1/request_id
/payloads/2/result_frame_id IDENTITY tetra.result-payload.v2
/payloads/2/schema FIXED ResultPayloadV2
/payloads/2/sequence FIXED 2
/payloads/2/serial_sha256 SEED h64
/payloads/2/status FIXED SUCCESS
/payloads/2/type FIXED RESULT
/payloads/2/verity_manifest_id SEED h64
/payloads/3/cell FIXED LL-K8
/payloads/3/deadline_boottime_ns FIXED 20000000000
/payloads/3/direction FIXED host_to_guest
/payloads/3/final_sync_id SEED h64
/payloads/3/phase FIXED REQUEST_POWERDOWN
/payloads/3/request_id COPY /payloads/1/request_id
/payloads/3/schema FIXED ShutdownRequestPayloadV2
/payloads/3/sequence FIXED 2
/payloads/3/shutdown_request_id IDENTITY tetra.shutdown-request.v2
/payloads/3/type FIXED SHUTDOWN_REQUEST
/payloads/4/cell FIXED LL-K8
/payloads/4/direction FIXED guest_to_host
/payloads/4/final_sync_id COPY /payloads/3/final_sync_id
/payloads/4/guest_boottime_ns FIXED 19000000000
/payloads/4/phase FIXED READY_TO_POWERDOWN
/payloads/4/request_id COPY /payloads/1/request_id
/payloads/4/schema FIXED ShutdownAckPayloadV2
/payloads/4/sequence FIXED 3
/payloads/4/shutdown_ack_id IDENTITY tetra.shutdown-ack.v2
/payloads/4/shutdown_request_id COPY /payloads/3/shutdown_request_id
/payloads/4/status FIXED SHUTDOWN_READY
/payloads/4/type FIXED SHUTDOWN_ACK
```

### 2.3 Complete production-fixed overrides and equality edges

The cell selector is closed over all three P333 section 6 and section 9 rows:

```text
cell landlock_abi kernel_release disk_uuid
LL-K8 8 7.0.0-tetra-ll-k8-v1 68e0a06e-b72f-4243-8331-3287b89ba946
LL-K9 9 7.1.0-tetra-ll-k9-v1 7c2af8dc-d6c2-4c5d-8f52-11282b186392
LL-K10 10 7.2.0-rc3-tetra-ll-k10-v1 6018bf6d-bcaf-415e-87b1-4df01eb191ac
```

The canonical five-frame fixture selects `LL-K8`. Therefore all five `cell`
pointers are `LL-K8`; READY and RESULT ABI pointers and the REQUEST expected
ABI pointer are eight. `/payloads/0/kernel_release` and
`/payloads/0/disk_uuid` select the LL-K8 row. Independent accepting instances
for LL-K9 and LL-K10 must select their exact rows; no seed result may replace
any of the three releases, UUIDs or ABIs.

Every remaining production-fixed payload scalar is already literal in the
pointer registry. The complete set is:

```text
schema: ReadyPayloadV2, RequestPayloadV2, ResultPayloadV2,
  ShutdownRequestPayloadV2, ShutdownAckPayloadV2
direction: guest_to_host, host_to_guest, guest_to_host,
  host_to_guest, guest_to_host
type: READY, REQUEST, RESULT, SHUTDOWN_REQUEST, SHUTDOWN_ACK
sequence: 1, 1, 2, 2, 3
result status: SUCCESS
shutdown request phase: REQUEST_POWERDOWN
shutdown ack phase: READY_TO_POWERDOWN
shutdown ack status: SHUTDOWN_READY
request deadline_boottime_ns: 10000000000
shutdown deadline_boottime_ns: 20000000000
shutdown guest_boottime_ns: 19000000000
```

For the fixture timeline, the shutdown request is transmitted at absolute
`CLOCK_BOOTTIME=10000000000`; its deadline is exactly 10,000,000,000 ns later.
The acknowledgment value is after transmission and no later than the deadline.
These are fixture values, not evidence of a real boot.

The complete cross-payload equality set is:

```text
/payloads/2/errata_set_id
  = /payloads/1/expected_errata_set_id
/payloads/2/request_id
  = /payloads/1/request_id
/payloads/3/request_id
  = /payloads/1/request_id
/payloads/4/request_id
  = /payloads/1/request_id
/payloads/4/final_sync_id
  = /payloads/3/final_sync_id
/payloads/4/shutdown_request_id
  = /payloads/3/shutdown_request_id
```

An equality copy occurs only after its source scalar or identity is final.
No `ready_id`, `request_frame_id`, `result_frame_id`,
`shutdown_request_id` or `shutdown_ack_id` is overridden. Those five values
are always recomputed from the completed object.

The metadata fixed values are exactly the 3 root rows, 8 cardinality rows and
73 registry rows in section 2.2. The five frame digests and stream digest are
derived outputs, not fixed overrides. This exhausts every fixture scalar:

```text
metadata_fixed=84
metadata_derived=6
payload_fixed_or_selected=37
payload_seeded=12
payload_identity=5
payload_copy=6
total_scalar_pointers=150
```

### 2.4 Seed replay and P337 counterexample closure

The twelve nonfixed payload scalars generated by `SEED h64` are:

```text
/payloads/0/boot_nonce
68b760ee68d4f861057def7408117c7f8ec20201b6e23408907e896ca1f96278
/payloads/0/bzimage_sha256
a66fb897e3e084fdfd8ce9efd8ca5b1f36119447acd9e25212c087f8dd9ce436
/payloads/0/config_bytes_sha256
53d51fc3d0f7c5f24e9daa1e56339b56dfce1d2a4b3a82ab9a0fe5883bb6f697
/payloads/0/initramfs_sha256
11e97dd3325d525e1238cdc30911898ae4b4b303de4d1ca776a0576f9f34a610
/payloads/1/expected_errata_set_id
eaff04edad026f5b798a6c05ea8002e5d06f6389b1a37b23757e4b338ed70cd5
/payloads/1/input_manifest_id
9b6b9b120e4d55687828c6600815ff0356502676fde25dc4ded4577251430834
/payloads/1/operation_set_id
e4b4cee6337c5aaafec45daa957f92193d05ab47f04cbec2d0b3bd69cad4e78b
/payloads/1/request_id
e6776ccd6404afac82c673a1371a84d8413b6aa03fa2823fed181a1ce9896560
/payloads/2/behavior_result_id
bc9cf7cbd3dd42f420ab48d9c4a6c6b144c9de9574c7f8176bf6990518930272
/payloads/2/serial_sha256
fcacd04e29e88b59dfe174808e65b057e187db8bd6cde6fd5896a8bbbb4d2d77
/payloads/2/verity_manifest_id
400b2f34719d0611dd8d09812d24b6e0bf7b5bd42227f66414f89f83933ea332
/payloads/3/final_sync_id
dbd53033830f157560abff1e778de796f199c70c7a08f8055883b0b268f8b7fa
```

At `/payloads/0/disk_uuid`, the declared UUID seed mapping independently
produces this exact P337 counterexample candidate:

```text
0fcd5359-c58b-4cea-af2a-1a6f486b7a6d
```

The candidate is not the production disk identity. The explicit LL-K8
selector replaces it with the frozen P333 section 9 value:

```text
68e0a06e-b72f-4243-8331-3287b89ba946
```

Likewise, token seed mapping is not applied to
`/payloads/0/kernel_release`; the explicit production selector yields exactly
`7.0.0-tetra-ll-k8-v1`. Thus the required P337 values `a66fb897...`,
`0fcd5359...` and frozen `7.0.0-tetra-ll-k8-v1` are all accounted for at
their exact applicable pointers without a hidden override.

### 2.5 Nested identities and frame construction

Inside-out recomputation yields:

```text
/payloads/0/ready_id
31ff7a48b86e80a7696025f1e5bcedd7e74f38c25bdc7adb4498b17a58299a2e
/payloads/1/request_frame_id
d65d61aa00b9ee0552cc753d6e9a1053a1bf70da9e879d0e60726a68ad2c9df1
/payloads/2/result_frame_id
d83b59115bcd80c721cc54778eb4c6972dfde0155139e5ded0f60e11cadfc41c
/payloads/3/shutdown_request_id
c0b7b1d354c543db2425c4caac9a54ee7afa871aa451eb54bdc3eb0d24c27c1d
/payloads/4/shutdown_ack_id
e26647c4b644716aebc7bb8f1e36204d071f17698480a728f5fe9d7d38353a2d
```

For payload ordinal `i`, encode the complete object as strict RFC 8785 JCS
without LF. Construct one zero-initialized 4096-byte frame. Set bytes 0..7 to
`54 4d 41 54 56 32 00 00`. Write little-endian version two at bytes 8..9,
the numeric type at 10..11, zero flags at 12..15, the fixed
direction-local sequence at 16..23, JCS length at 24..27, zero reserved bytes
at 28..31, raw SHA-256 of JCS at 32..63, and JCS at byte 64. The remaining
bytes stay zero. Concatenate frames in READY, REQUEST, RESULT,
SHUTDOWN_REQUEST, SHUTDOWN_ACK order with no separator.

```text
READY=1
REQUEST=2
RESULT=3
SHUTDOWN_REQUEST=4
SHUTDOWN_ACK=5
```

The exact intermediate replay values are:

```text
frame payload_bytes payload_sha256
01 623
480d56cfcc39cd36a3df1822af29848dd7c777775a96b949d3e22a1c1f9d6657
02 594
f8ef298406a47fdb541498a2db048282015bd4d0481b40a7cd0489d972b16c08
03 643
152fa6d88cde2b3c7d5a18be29581073fc04a0e2bb5fe391d0bc98445420066c
04 434
fc009172ea7e856f4aa4cd3c51ccbaebd7a3c13400f7fbcd0c6bd7fe46409ee9
05 535
0af3b7946af794261f5fd4ceee744144c4c17354d80718ac1caaf61eb1f7e0ca
```

### 2.6 Canonical fixture bytes

Construct the fixture object from the exact metadata registry and the five
completed payload objects. Insert the five frame digests and stream digest,
then serialize the entire fixture once as strict JCS without LF. The complete
fixture bytes are UTF-8 decoded from these lowercase hex chunks concatenated
without a byte between lines:

```text
7b2263617264696e616c6974696573223a7b22636f6e73756d65725f656e64706f696e747322
3a31322c226672616d6573223a352c2267756573745f65786563757461626c6573223a382c22
696e697472616d66735f656e7472696573223a3133382c226b65726e656c5f63656c6c73223a
332c227175616c696669636174696f6e5f726573756c7473223a362c22726f6c655f6f626a65
637473223a3132302c22736f757263655f666473223a3132387d2c22636f6e74726f6c5f7374
7265616d5f736861323536223a22333431373634336631313766393537373739306163643863
6365313330383738616332326666323763613563653630653834363138626161396437646364
6665222c226465636973696f6e5f6964223a22503333332d4c414e444c4f434b2d4b45524e45
4c2d434f4e4649472d494d4147452d50524f44554345522d5633222c226672616d655f736861
323536223a5b2238356162373835656662346135653531383138343466313937376461643965
373266303134643838383561353564396164643134366438613762363762353964222c223361
6234656130333337313865366562633834313138623631323433343230613930356432383433
313934343635303132383131393736643161313637373032222c226665393333306632343538
3930633436613664636464653736316236666561336563376137356330393663376365613234
613539633961343562633334306437222c223262623366653137633734353635333366643064
3737306536646464613337643935393130396263643833386664633262323331326432616531
646666373739222c223139613739316131623438363030393366326131663736356566343535
3239376534336137353363303833363466353334333335623232633762346537663530225d2c
226964656e746974795f736368656d6173223a5b22417274696661637446696c655632222c22
41727469666163744d616e6966657374526f775632222c224f72646572656441727469666163
744d616e69666573745632222c225265706c6179526563656970745632222c224275696c6445
6e7669726f6e6d656e74526f775633222c2244657465726d696e69737469634275696c644d61
6e69666573745633222c22526561645472616365526f775633222c2252656164547261636556
33222c224b65726e656c536f7572636542696e64696e675632222c224b65726e656c536f7572
63655365745632222c22546f6f6c536f757263655632222c22546f6f6c636861696e42696e64
696e675633222c224b65726e656c436f6e66696742696e64696e675632222c224b65726e656c
4172746966616374526f775632222c224b65726e656c417274696661637442696e64696e6756
32222c22496e697472616d6673456e7472795633222c224775657374496d6d757461626c6541
727469666163745633222c22477565737445786563757461626c65526f775633222c22477565
7374526f6c65526f775633222c224775657374536f757263654664526f775633222c22503331
3647756573745061796c6f61644d616e69666573745633222c22496e697472616d66734d616e
69666573745633222c22496e697472616d667342696e64696e675633222c2245787434526563
6970655632222c22457874345365656442696e64696e675632222c225772697461626c654469
736b42696e64696e675632222c224673566572697479526f775632222c224673566572697479
4d616e69666573745632222c2251656d755265736f75726365526f775632222c2251656d7552
65736f757263654d616e69666573745632222c2251656d7552756e74696d6542696e64696e67
5632222c22486f73744f62736572766174696f6e526f775632222c22486f73744b766d50726f
66696c655632222c2241636365707465644e6174697665546f6f6c636861696e43617073756c
6542696e64696e675633222c22496d6d757461626c6545786563757461626c65417274696661
63745633222c2250726f647563657245786563757461626c6542696e64696e675633222c2250
726f6475636572457865634964656e74697479526563656970745631222c22486f737441646d
697373696f6e416e63686f725633222c2244657363726970746f724469726563746f72794964
656e746974795633222c22486f737441646d697373696f6e4c61756e63686572526563656970
745633222c22486f73744c656173654f776e65725632222c22486f73744c656173654f776e65
725465726d696e616c5632222c22486f73744c656173654f776e6572526574656e74696f6e41
6363756d756c61746f725631222c22486f7374576f726b4a6f75726e616c456e747279563222
2c2251756172616e74696e65526563656970745632222c2252656164795061796c6f61645632
222c22526571756573745061796c6f61645632222c22526573756c745061796c6f6164563222
2c2253687574646f776e526571756573745061796c6f61645632222c2253687574646f776e41
636b5061796c6f61645632222c22426f6f744672616d65526563656970745633222c22426f6f
7450726f746f636f6c42696e64696e675633222c2254696d696e675632222c22436c65616e75
70526563656970745633222c2241646d697373696f6e526563656970745633222c2241676772
656761746542696e64696e67526f775633222c2241676772656761746542696e64696e675365
745633222c224b65726e656c43656c6c526571756573745633222c22486f7374436c61737352
6571756573745633222c224361706163697479526571756573745633222c224d617465726961
6c697a6174696f6e4b65726e656c43656c6c50726f6475636572526573756c745633222c224d
6174657269616c697a6174696f6e4b65726e656c43656c6c50726f6475636572526573756c74
5365745633222c224d6174657269616c697a6174696f6e4b65726e656c43656c6c50726f6475
636572526571756573745633222c22436f6e73756d6572456e64706f696e74526f775632222c
22436f6e73756d6572456e64706f696e744d616e69666573745632222c22503331364b65726e
656c50726f647563657242696e64696e675632222c2241726368697465637475726541636365
7074616e63654b65726e656c42696e64696e675632222c224b65726e656c43656c6c5632222c
224730344b65726e656c43656c6c42696e64696e675632222c224730364b65726e656c43656c
6c42696e64696e675632222c225075626c69736865644469726563746f7279526f775632222c
225075626c697368656446696c65526f775632222c225075626c6973686564547265654d616e
69666573745632225d2c227061796c6f616473223a5b7b22626f6f745f6e6f6e6365223a2236
3862373630656536386434663836313035376465663734303831313763376638656332303230
31623665323334303839303765383936636131663936323738222c22627a696d6167655f7368
61323536223a2261363666623839376533653038346664666438636539656664386361356231
663336313139343437616364396532353231326330383766386464396365343336222c226365
6c6c223a224c4c2d4b38222c22636f6e6669675f62797465735f736861323536223a22353364
3531666333643066376335663234653964616131653536333339623536646663653164326134
6233613832616239613066653538383362623666363937222c22646972656374696f6e223a22
67756573745f746f5f686f7374222c226469736b5f75756964223a2236386530613036652d62
3732662d343234332d383333312d333238376238396261393436222c22696e697472616d6673
5f736861323536223a2231316539376464333332356435323565313233386364633330393131
383938616534623462333033646534643163613737366130353736663966333461363130222c
226b65726e656c5f72656c65617365223a22372e302e302d74657472612d6c6c2d6b382d7631
222c226c616e646c6f636b5f616269223a382c2272656164795f6964223a2233316666376134
3862383665383061373639363032356631653562636564643765373466333863323562646337
61646234343938623137613538323939613265222c22736368656d61223a2252656164795061
796c6f61645632222c2273657175656e6365223a312c2274797065223a225245414459227d2c
7b2263656c6c223a224c4c2d4b38222c22646561646c696e655f626f6f7474696d655f6e7322
3a31303030303030303030302c22646972656374696f6e223a22686f73745f746f5f67756573
74222c2265787065637465645f6572726174615f7365745f6964223a22656166663034656461
6430323666356237393861366330356561383030326535643036663633383962316133376232
3337353765346233333865643730636435222c2265787065637465645f6c616e646c6f636b5f
616269223a382c22696e7075745f6d616e69666573745f6964223a2239623662396231323065
3464353536383738323863363630303831356666303335363530323637366664653235646334
64656434353737323531343330383334222c226f7065726174696f6e5f7365745f6964223a22
6534623463656536333337633561616166656334356461613935376639323139336430356162
3437663034636265633264306233626436396361643465373862222c22726571756573745f66
72616d655f6964223a2264363564363161613030623965653035353263633735336436653961
313035336131626637306461396538373964306536303732366136386164326339646631222c
22726571756573745f6964223a22653637373663636436343034616661633832633637336131
3337316138346438343133623661613033666132383233666564313831613163653938393635
3630222c22736368656d61223a22526571756573745061796c6f61645632222c227365717565
6e6365223a312c2274797065223a2252455155455354227d2c7b226265686176696f725f7265
73756c745f6964223a2262633963663763626433646434326634323061623438643963346136
633662313434633964653935373463376638313736626636393930353138393330323732222c
2263656c6c223a224c4c2d4b38222c22646972656374696f6e223a2267756573745f746f5f68
6f7374222c226572726174615f7365745f6964223a2265616666303465646164303236663562
3739386136633035656138303032653564303666363338396231613337623233373537653462
33333865643730636435222c226c616e646c6f636b5f616269223a382c22726571756573745f
6964223a22653637373663636436343034616661633832633637336131333731613834643834
31336236616130336661323832336665643138316131636539383936353630222c2272657375
6c745f6672616d655f6964223a22643833623539313135626364383063373231636335343737
3865623463363937326466646530313535313339653564656430663630653131636164666334
3163222c22736368656d61223a22526573756c745061796c6f61645632222c2273657175656e
6365223a322c2273657269616c5f736861323536223a22666361636430346532396538386235
3964666531373438303865363562303537653138376462386264366364653666643538393661
3862626262346432643737222c22737461747573223a2253554343455353222c227479706522
3a22524553554c54222c227665726974795f6d616e69666573745f6964223a22343030623266
3334373139643036313164643864303938313264323462366530626637623562643432323237
6636363431346638396638333933336561333332227d2c7b2263656c6c223a224c4c2d4b3822
2c22646561646c696e655f626f6f7474696d655f6e73223a32303030303030303030302c2264
6972656374696f6e223a22686f73745f746f5f6775657374222c2266696e616c5f73796e635f
6964223a22646264353330333338333066313537353630616266663165373738646537393666
31393963373063376130386638303535383833623062323638663862376661222c2270686173
65223a22524551554553545f504f574552444f574e222c22726571756573745f6964223a2265
3637373663636436343034616661633832633637336131333731613834643834313362366161
30336661323832336665643138316131636539383936353630222c22736368656d61223a2253
687574646f776e526571756573745061796c6f61645632222c2273657175656e6365223a322c
2273687574646f776e5f726571756573745f6964223a22633062376231643335346335343364
6232343235633463616163396135346565376166613837316161343531656235346264633365
6230643234633237633164222c2274797065223a2253485554444f574e5f5245515545535422
7d2c7b2263656c6c223a224c4c2d4b38222c22646972656374696f6e223a2267756573745f74
6f5f686f7374222c2266696e616c5f73796e635f6964223a2264626435333033333833306631
3537353630616266663165373738646537393666313939633730633761303866383035353838
33623062323638663862376661222c2267756573745f626f6f7474696d655f6e73223a313930
30303030303030302c227068617365223a2252454144595f544f5f504f574552444f574e222c
22726571756573745f6964223a22653637373663636436343034616661633832633637336131
3337316138346438343133623661613033666132383233666564313831613163653938393635
3630222c22736368656d61223a2253687574646f776e41636b5061796c6f61645632222c2273
657175656e6365223a332c2273687574646f776e5f61636b5f6964223a226532363634376334
6236343437313661656263376262386631653336323034643037316631373639383438306137
323866356665396437643338333533613264222c2273687574646f776e5f726571756573745f
6964223a22633062376231643335346335343364623234323563346361616339613534656537
61666138373161613435316562353462646333656230643234633237633164222c2273746174
7573223a2253485554444f574e5f5245414459222c2274797065223a2253485554444f574e5f
41434b227d5d2c227363616c61725f72756c65223a22503333332d524643363930312d534341
4c41522d5633222c22736368656d61223a2250333333436f6e7374727563746962696c697479
466978747572655631227d
```

The regenerated fixture and wire identities are:

```text
fixture_bytes=5407
fixture_sha256=
0e754980daeb8243c6f6a46205746e3e41ac2a07ebb3bd599353168ba1f3ba04
frame_01_sha256=
85ab785efb4a5e5181844f1977dad9e72f014d8885a55d9add146d8a7b67b59d
frame_02_sha256=
3ab4ea033718e6ebc84118b61243420a905d2843194465012811976d1a167702
frame_03_sha256=
fe9330f245890c46a6dcdde761b6fea3ec7a75c096c7cea24a59c9a45bc340d7
frame_04_sha256=
2bb3fe17c7456533fd0d770e6ddda37d959109bcd838fdc2b2312d2ae1dff779
frame_05_sha256=
19a791a1b4860093f2a1f765ef455297e43a753c08364f534335b22c7b4e7f50
control_stream_bytes=20480
control_stream_sha256=
3417643f117f9577790acd8cce130878ac22ff27ca5ce60e84618baa9d7dcdfe
```

### 2.7 Independent-constructor acceptance

Rust and Go must each start from the pointer registry, seed formula, fixed
selector table and equality edges. Neither may read the fixture hex or any
printed output digest as an input. Each engine must independently:

1. derive all twelve seeded payload values and the UUID candidate;
2. apply every fixed value and cell selector, with no unlisted override;
3. apply the six equality edges and recompute the five IDs inside-out;
4. emit the five exact payload lengths and payload digests in section 2.5;
5. emit five 4096-byte frames, the 20480-byte stream and all six wire digests;
6. construct the exact 73-schema registry and all P333 cardinalities;
7. emit the 5407 JCS fixture bytes and exact fixture digest; and
8. construct the complete request, owner, journal zero, six results,
   138 initramfs rows, 120 role objects, 128 source FDs and 12 endpoints.

The engines then compare JCS bytes, every payload ID, every frame byte, exact
EOF and every digest. Copying the hex fixture, accepting digest-only equality,
using all-zero stand-ins, applying `0fcd5359...` as the production disk UUID,
or producing `7.0.0-tetra-ll-k8-v2` returns
`SCHEMA_FIXTURE_NONAUTHORITATIVE`.

## 3. Complete owner-only crash-recovery replacement

### 3.1 Admission classification and prohibition boundary

This branch applies only to the cut after the exact final `HostLeaseOwnerV2`
leaf and FD 15 fsync are durable and before `run-<request_id>` is created.
The restarting producer first acquires and continuously holds the same
immutable FD 10 OFD write lease. It validates FD 10 and FDs 11, 14 and 15
against the launcher receipt before classifying any byte.

Let `O` be the sole final live owner object under FD 15. The producer performs
two quiet reads, recomputes `O.owner_id`, raw SHA-256 and every lock,
directory, boot, request, run, launcher and executable binding. It enumerates
FD 14 and proves that both the live journal `run-<O.request_id>` and its
terminal archive are absent. A second live owner, a journal bound to another
owner, different owner bytes, a bad final leaf, an undeclared temporary leaf or
an archive collision is `RECOVERY_AMBIGUOUS`; no work, capacity reservation,
disk, cgroup, staging path or new owner may then be created.

The exact classification is `STALE_SAME_BOOT` or `STALE_PRIOR_BOOT` from
P333 section 12.4, plus the disposition reason `OWNER_NO_JOURNAL`. Even when
the new invocation's request bytes equal `O`, this cut never resumes or
reuses `O`. It first terminates and archives `O` through the real owner-bound
journal below.

### 3.2 Original owner-bound recovery journal

Under FD 14, create exactly `run-<O.request_id>` with `mkdirat`, mode 0700.
Creation is descriptor-relative and no-replace. Open and validate the new
directory without symlink, magic-link, mount or inode substitution, then
fsync the directory and FD 14. An exact crash-replay directory is accepted
only under section 3.5; any unrelated collision rejects.

Let:

```text
Z=0000000000000000000000000000000000000000000000000000000000000000
H=SHA256(the exact final JCS bytes of O)
```

Append exactly three `HostWorkJournalEntryV2` objects. Their common fields are:

```text
schema=HostWorkJournalEntryV2
request_id=O.request_id
run_id=O.run_id
owner_id=O.owner_id
owner_object_sha256=H
cell=NONE
host_class=NONE
work_relpath=""
cgroup_relpath=""
disk_instance_id=Z
staging_manifest_id=Z
final_relpath=""
```

Their differing fields are:

```text
name ordinal state         previous_entry_id
E0   0       LEASED        Z
E1   1       ABORT_INTENT  E0.entry_id
E2   2       ABORTED       E1.entry_id
```

For each entry, `created_boottime_ns` is the actual nondecreasing
`CLOCK_BOOTTIME` sample taken before constructing that entry. Once any exact
entry leaf exists, replay retains that sample and every byte; it never
resamples or rewrites it. `entry_id` uses the unchanged domain
`tetra.host-work-journal-entry.v2` and the default P333 identity formula.

The exact filenames are:

```text
00000000000000000000.jcs
00000000000000000001.jcs
00000000000000000002.jcs
```

Each append uses a 0600 regular leaf, `O_WRONLY|O_CREAT|O_EXCL|O_CLOEXEC`,
complete strict JCS, `fdatasync`, close and journal-directory fsync before the
next step. `E0` becomes durable first. `E1` is the durable recovery intent.
Its recovery effect is exactly the proof that all six pre-work fields are
empty, no cgroup or disk exists and no allocation occurred; the effect is
idempotent and creates or removes nothing. Only then is `E2` appended and
made durable.

No sentinel owner, journal or terminal ID is permitted. No field becomes
nullable. No `cell`, host, path, disk, staging or final identity is invented.

### 3.3 Journal and owner terminal archive

After `E2` and the live journal directory are durable, re-read the complete
three-entry chain twice and recompute every ID. The real terminal journal
identity is exactly `E2.entry_id`, and its verified terminal ordinal is two.

Open the fixed journal `archive` child beneath FD 14 with the unchanged P333
descriptor-rooted constraints. The exact terminal archive leaf for this
branch is `<E2.entry_id>`. Move `run-<O.request_id>` there with
`renameat2(RENAME_NOREPLACE)`, then fsync the archive directory and FD 14.
For this three-entry owner-only chain, `journal_archive_id` is exactly
`E2.entry_id`; it is not a new schema or a caller-selected digest.

Only after those fsyncs construct this ordinary existing object:

```text
schema=HostLeaseOwnerTerminalV2
owner_id=O.owner_id
owner_raw_sha256=H
journal_terminal_id=E2.entry_id
final_state=ABORTED
reason=OWNER_NO_JOURNAL
completion_boot_id=the exact current FD 11 boot UUID
completion_boottime_ns=the actual nondecreasing CLOCK_BOOTTIME sample
terminal_id=recomputed with tetra.host-lease-owner-terminal.v2
```

Under fixed `leases-v2/archive`, the terminal temp is exactly
`.terminal-<terminal_id>.tmp`, its final leaf is exactly
`<O.owner_id>.terminal.jcs`, and the archived owner leaf is exactly
`<O.owner_id>.jcs`. Create the 0600 terminal temp with
`O_WRONLY|O_CREAT|O_EXCL|O_CLOEXEC`, write all JCS bytes, call `fdatasync`,
close, open read-only and require two equal reads. Rename it to the terminal
final leaf with `RENAME_NOREPLACE` and fsync the owner archive. Then move the
exact live owner into the archived owner leaf with `RENAME_NOREPLACE`; fsync
the live leases directory, owner archive and all affected parents. A partial
terminal temp is removed and its parent fsynced before reconstruction; an
exact complete temp completes the rename. A final-name collision is
idempotent only when two quiet reads equal the expected owner or terminal
bytes and the expected inode; otherwise it is `RECOVERY_AMBIGUOUS`.

Apply the unchanged 64-object, 1,048,576-byte owner-retention bound. If this
archive would exceed a bound, complete the alternating checkpoint,
generation-selector and parent-fsync transaction before evicting the oldest
eligible terminal owner. This branch never deletes `O` instead of archiving
it, retains it indefinitely, or evicts it before its terminal journal archive
is durable.

### 3.4 Exactly one later owner

Only after the journal archive, terminal object, owner archive, all parent
fsyncs and any required retention checkpoint are durable may normal admission
construct a new `HostLeaseOwnerV2`. It uses a fresh `created_boottime_ns` and
therefore recomputes fresh owner bytes and `owner_id`; reusing `O` is invalid.

The producer still holds FD 10. It re-enumerates live owner and journal roots,
then runs the unchanged P333 owner publication transaction exactly once. A
crash before that transaction leaves zero live owners and restarts normal
publication. A crash within it uses the existing P333 owner cuts. A final
collision accepts only exact replay bytes. Thus no restart can expose two live
owners, and no capacity reservation or allocation occurs before the new
owner's own ordinal-zero journal entry is durable.

### 3.5 Exhaustive new crash sub-cuts

Restart always reacquires and validates FD 10 before these actions. It
enumerates the live journal, journal archive, live owner, terminal object and
owner archive in raw ASCII order. The first matching row below is mandatory:

```text
C00 after owner fsync, before recovery journal mkdir
  classify O; create and parent-fsync run-<O.request_id>
C01 after mkdir, before new journal or FD 14 fsync
  validate the exact empty directory; fsync it and FD 14
C02 after journal-parent fsync, before E0 creation
  append E0
C03 during E0 write, before E0 fdatasync
  apply the exact uncommitted-tail rule below; append E0
C04 after E0 fdatasync, before journal-directory fsync
  validate E0; repeat fdatasync and fsync the journal directory
C05 after durable E0, before E1 creation
  append E1
C06 during E1 write, before E1 fdatasync
  apply the exact uncommitted-tail rule below; append E1
C07 after E1 fdatasync, before journal-directory fsync
  validate E0 and E1; repeat fdatasync and fsync the directory
C08 after durable E1, before or during its empty-work effect
  repeat the no-object proof; append E2
C09 during E2 write, before E2 fdatasync
  apply the exact uncommitted-tail rule below; append E2
C10 after E2 fdatasync, before journal-directory fsync
  validate E0 through E2; repeat fdatasync and fsync the directory
C11 after durable E2, before journal archive rename
  validate twice; perform the no-replace archive move and fsyncs
C12 after journal archive rename, before either parent fsync
  require live absence and exact archive bytes; fsync archive and FD 14
C13 after journal archive fsync, before owner-terminal construction
  construct HostLeaseOwnerTerminalV2 from O and E2
C14 during terminal-object publication
  use the unchanged exact-temp/no-replace replay; retain exact final bytes
C15 after terminal fsync, before owner archive move
  validate terminal and E2; archive O
C16 after owner move, before live/archive parent fsyncs
  require live absence and exact archived owner; fsync all parents
C17 after owner archive fsync, before retention checkpoint
  execute the unchanged bounded retention transaction
C18 during accumulator checkpoint or eligible-owner eviction
  resume the unchanged alternating-checkpoint replay before any new owner
C19 after retention durability, before new owner publication
  re-enumerate; publish exactly one fresh owner by the normal transaction
C20 during new owner publication or its journal zero
  use the unchanged P333 owner and ordinal-zero replay cuts
```

The uncommitted-tail rule is confined to `E0`, `E1` or `E2` in this newly
created owner-only recovery journal. The directory must contain an exact
valid prefix chain and at most one next-ordinal 0600 regular leaf, with no
higher ordinal, work object, effect, archive or other name. If that leaf is
complete and byte-valid, replay repeats `fdatasync` and the directory fsync.
If it is a strict byte prefix of a possible canonical next entry with all
completed fields equal to section 3.2, it is an uncommitted tail: unlink it,
fsync the directory and reconstruct the entry. Any other bytes, type, mode,
name, owner or chain are `JOURNAL_INVALID` and prohibit allocation. No
committed entry is truncated, rewritten or deleted.

At C12 and C16, live-and-archive dual presence, dual absence after a proven
rename, wrong inode or unequal quiet reads are `RECOVERY_AMBIGUOUS`. At C14,
an absent final terminal permits reconstruction; an exact final terminal
retains its original completion time and ID; unequal bytes reject. At C19,
a crash before first new-owner bytes simply repeats publication. At C20,
no P338-specific action weakens the original P333 replay table.

These cuts are idempotent. Repeated crashes monotonically advance from live
owner only, through the three-entry terminal journal, journal archive,
terminal owner archive and bounded retention, to zero old live owners and at
most one fresh live owner. Allocation is forbidden at every row before the
fresh owner's own durable journal zero.

## 4. P337 dispositions

### P337-R1-P1-01 canonical fixture contradicts its constructor

Disposition: `CLOSED_IN_P338`.

Evidence: sections 2.1 through 2.7 enumerate all 150 scalar pointers, derive
all nonfixed scalars, expose the `0fcd5359...` UUID seed candidate, select the
frozen LL-K8 UUID and release, recompute five payload IDs, encode five exact
frames and publish the fixture, frame and stream digests. No zero placeholder
or undeclared stand-in remains.

Recheck: independent Rust and Go implementations must derive, without reading
the fixture hex, the twelve seeded values, selector outputs, equality edges,
five payload IDs, payload lengths, exact 4096-byte frames, 20480-byte stream,
73-schema registry, 5407 fixture bytes and every printed digest. A copied
output or one differing byte is not acceptance.

### P337-R1-P1-02 OWNER_NO_JOURNAL cannot enter the archive

Disposition: `CLOSED_IN_P338`.

Evidence: sections 3.1 through 3.5 construct the original owner-bound journal,
durably append `LEASED`, `ABORT_INTENT` and `ABORTED`, archive the real terminal
chain, set `journal_terminal_id=E2.entry_id`, construct reason
`OWNER_NO_JOURNAL`, archive the owner, complete bounded retention and only
then admit one fresh owner.

Recheck: inject C00 through C20, including each entry tail and each parent
fsync cut. Every restart must preserve exact IDs and chain bytes, reach terminal
`ABORTED`, archive journal then owner, retain the existing schemas, perform no
early allocation, reuse no old owner and expose exactly one later owner.

## 5. Preservation, nonclaims and handoff

This repair changes no schema key, scalar width, identity domain, request or
result cardinality, P316 role, FD map, Landlock config, ext4 recipe, QEMU
closure, lock identity, capacity limit, quarantine rule, failure enum,
publication endpoint, migration rule or nonclaim. The original task is solved
directly at the decision layer; no mock, sentinel, nullable widening, owner
deletion, wrapper or provisional substitute enters the normative path.

This record creates no kernel, initramfs, ext4 seed, QEMU binary, KVM boot,
host profile, implementation or canonical integration. Those unchanged P333
nonclaims are not blockers to this targeted decision repair.

Structured author result:

```text
VERDICT=ACCEPTABLE
STATUS=DECIDED_PROPOSAL_PENDING_TARGETED_NONAUTHOR_RECHECK
OPEN_P0_DECISION_LAYER=0
OPEN_P1_DECISION_LAYER=0
P337_P1_DISPOSITIONS_CLOSED=2
FIXTURE_BYTES=5407
CONTROL_STREAM_BYTES=20480
ACTUAL_IMAGE_BUILD=false
ACTUAL_KERNEL_OR_QEMU_EXECUTION=false
ACTUAL_KVM_QUALIFICATION=false
CANONICAL_INTEGRATION_AUTHORIZED=false
```

The handoff supplies the exact current-byte successor digest, byte and LF
counts, maximum physical line, mode, two quiet-read digests, forbidden-token
scan, fixture replay, frame and stream replay and scoped diff checks. This
file does not contain its own final digest because doing so would change it.

