# Tetra v1 Native Toolchain Capsule V3

Status: `DECIDED`.

Activation: `ACCEPTED_BY_EXACT_NONAUTHOR_REVIEW`.

Instance evidence: `false`.

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V3`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This is a technical architecture contract, not a human signature, legal
opinion, credential grant, build receipt, qualification result or release
permission.

## 1. Canonical identity and provenance

This document is the self-contained versioned Native Toolchain V3 authority.
Its immutable source composition is:

```text
P330_BASE_SHA256=8495ff126c5ed3137f9c6490838f8b2d9b756bfd49cda24302bc44f8e356d235
P339_FINAL_OVERRIDE_SHA256=85564953845feba8cb005e40439dd1855415a043a85c27f78cc09656e71b44a9
P362_AUTHOR_RESULT_SHA256=a099ee8e9a6ce37760349c3b00507d2f64349229468bc7306dd5a9547f12fb38
P366_NONAUTHOR_REVIEW_SHA256=49c893920ff4a855032889792e47a05e5c7fc8135f1c69e677274342b08f1365
EFFECTIVE_CONTRACT=P330_ALL_BYTES_EXCEPT_P339_EXPLICIT_OVERRIDE_SURFACES
```

The detached P366 receipt reviews the final P339 bytes and reports P0=0 and
P1=0. It is an AI-agent review receipt under the internal swarm gate, not a
human approval. The digest of this canonical composition is published by the
shared authority registry after a fresh exact-composition check; a document
cannot safely contain its own final digest.

## 2. Normative composition rule

Appendix A is the complete P330 base. Appendix B is the complete final P339
override. P339 replaces only the surfaces it explicitly names: nested-owner
authority, fourteen command objects and transport equality, eighty-three
mutation objects, descriptor mount identity, durable attempt/recovery state,
publication transaction and renderer-output coverage. Every P330 byte outside
those explicit regions remains normative. If imported lifecycle metadata says
review or integration is pending, this preface controls: the design is decided
and accepted, while real build, execution, qualification and publication
evidence remain future.

## 3. Exact invariants, ownership and failure behavior

The capsule has one descriptor-rooted launcher/producer authority and no
ambient pathname, environment, inherited-FD, network, clock, random or host
tool substitution. Every one of fourteen command rows has one total typed
transport and byte-equal fd-map, I/O and transport sets. The closed failure
registry owns every emitted error. Durable parent descriptors, attempt index,
WAL, active/archive state and terminal receipt have disjoint exactly-one
recovery classes; a restarted process reopens authority from durable parents
and assumes no process-local FD survived. Resource cardinalities, crash cuts,
retention, descriptor sets and mutation/result arrays are bounded exactly by
the embedded contract. Missing, extra, duplicated, redirected, stale, aliased
or digest-mismatched authority fails closed before product acceptance.

## 4. ABI, compatibility and migration

V1/V2 objects and all superseded P318/P324/P330-only candidates remain immutable
history. V3 creates new typed objects; no adapter may restamp an old source,
schema, command, result, review or acceptance object. Changes to either source
digest, an explicit override boundary, identity domain/preimage, schema,
command registry, executable/source binding, transport row, recovery table,
review subject or canonical document digest require a versioned successor and
invalidate every descendant through A8 product binding, Materialization,
P219/P224/P245, renderer projections and release evidence.

## 5. Negative examples

The contract rejects before work or acceptance: an absent or surplus command
FD; row 7 or row 13 transport drift; a token outside the closed failure
registry; overlapping ACTIVE/ARCHIVE recovery predicates; a journal allocated
before durable parent/attempt authority; reuse of a process-local FD after
restart; ordinal wrap or reuse; a renamed, path-selected or mutable executable;
one-host/one-seed evidence presented as convergence; a stale review or report;
and any claim that this architecture record itself proves a build, KVM run,
qualification, publication or legal approval.

## 6. Review evidence and change control

P362 is author evidence only. P366 is the independent exact-byte acceptance
receipt at the digest above. Any admitted current-byte P0/P1 permits one bounded
canonical repair and targeted recheck. P2/P3 hardening does not reopen the
frozen family. Two quiet reads, digest/shape replay, line-length checks and
`git diff --check` are required whenever this composition is regenerated.

The appendices are intentionally embedded so an autonomous implementer never
depends on mutable workflow state to recover the complete architecture.

## Appendix A — exact P330 base bytes

# P330 Native Product Toolchain Capsule V3 final consolidated repair

Status: DECIDED_PROPOSAL_PENDING_TARGETED_NONAUTHOR_RECHECKS.

Decision record: P330.

Architecture decision ID: TD-010F-A8-PRODUCT-CAPSULE-V3.

Decision authority:
user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra.

Author agent ID: /root/g2_p324_toolchain_repair.

This record is the complete implementable final V3 architecture candidate.
It supersedes P324 as the normative review subject. P318 and P324 remain
immutable diagnostic provenance and are not implementation dependencies.

This is not source capture, a compiler build, equality evidence, host
qualification, product qualification, a human signature, a credential grant,
an RC decision, a final decision, private-key use, or external publication.

## 1. Repair authority and reproduced inputs

The author read all six inputs to EOF and reproduced these exact current-byte
SHA-256 values before writing:

- P324 subject:
  2fe426651f0605d88ae5f87b67a4e4323337ef2d3191a172241f13b9c6e3fa98.
- P327 result:
  d18b7613f4ed0191c984c5d2bbb1d0d78a8113acf04d6ff47bb992c71e36816b.
- P328 result:
  9ada8ebfa60f20ca518549a70d42fcf7ddb57e38d2471c4f7ef906cd255460a2.
- corrected official replay:
  1177d948f8a32668998fe69be03012fde011d63e3b71a786ac131c9749cbe27a.
- original official replay:
  4ab796ecaa612fb5aaea97a16c9a3c0b2ed29b6ce5f5a71d55a4e8770139a5fd.
- P324 author result:
  d62dc10330236b4b356a9dc5d3a449a3b952fce6240c98806de2ebafb4181693.

P327 and P328 are repair authority. The mutable blocker ledger is diagnostic
only and never enters a product identity.

## 2. Problem and observed state

The old product capsule ended its causal Rust chain at the 2026-07-10
Rust 1.99.0 nightly, commit
af3d95584dbddcae597890340995509a7fb47a50. Rust 1.97.1 was released on
2026-07-16 with the LLVM miscompilation repair and the defensive Rust IR
revert. The old nightly predates the accepted backports and has no direct
proof that both repairs are present.

P318 selected the correct finite source-causal successor but was
nonpromotable. Its accepted independent review admitted exactly six P1
findings:

1. two conflicting signature identities;
2. two conflicting author identities;
3. open accepted-object and nested evidence ABIs;
4. an incomplete executable-to-source registry;
5. no exact mutation-to-failure mapping; and
6. an overwrite-capable publication transaction.

P324 preserved that design and closed those six findings, but two blind
nonauthor reviews admitted fourteen further P1 findings. Their overlapping
repair surfaces are signature identity, safe JSON integers, dedicated schema
ownership, exact Markdown review binding, normalized command rows, executable
mutation rows, repair-corpus limit consistency, descriptor-rooted locking,
staging topology, closed transaction failure outcomes, and evidence honesty.
Section 28 records all twelve root adjudications. Section 29 closes all
fourteen review finding IDs one-for-one.

The official replay observed one 801-byte manifest signature. The current
repository contains none of the fourteen planned V3 producer or validator
sources. Their paths, command contracts, future digest bindings, and source
pair map are therefore architecture fixtures plus future G0 evidence.

The canonical V2 decision is DECIDED. Its source-lock, recipe, schemas,
capsule, evidence, and accepted product binding were planned but have not been
materialized. No accepted V3 source capture, build, equality, qualification,
review set, binding, claim, or pointer exists.

G0-CASCADE separately proves that the renderer and projections remain stale.
This record does not edit or accept them. It invalidates their old toolchain
inputs and states the exact future recollection boundary.

## 3. Hard constraints

1. The gate kind is exactly A8-PRODUCT.
2. A8-PRODUCT and A8-AUTHORING are disjoint closed union arms.
3. The terminal Rust compiler is exact stable Rust 1.97.1.
4. Go 1.26.5 and Python 3.14.6 retain the exact section 7 identities.
5. Every causal compiler stage is built from authenticated captured source.
6. No official Rust binary, rustup, distro Rust, host Cargo cache, ambient
   compiler, or rolling version selector may enter a causal edge.
7. Rust 1.97.1 is built directly from source-built Rust 1.96.0 in the same
   cell.
8. Both repairs and the five-row corpus pass in every physical phase-P cell.
9. Two compiler lineages, two physical CPU vendors, two backing-root runs,
   internal stage equality, and global raw equality remain mandatory.
10. The old beta and nightly are immutable historical differential inputs.
11. A required unstable feature fails closed and never changes the Rust pin.
12. A source, schema, ABI, command, producer, verifier, stage0, LLVM, patch,
    test, environment, limit, or runtime change invalidates every descendant.
13. Reports, reviews, examples, and generated projections are not source,
    build, equality, qualification, or publication evidence.
14. Failure never widens a pin, relaxes a test, increases a limit, chooses a
    fallback, or asks a person to choose a technical value.
15. Only the publication protocol in section 21 may create a local accepted
    technical binding. It grants no external release authority.

## 4. Affected modules and bounded architecture surface

Direct architecture consumers are:

- V1-000A source capture and metadata extraction;
- V1-000H heterogeneous host qualification;
- V1-000B phase C and eight-cell phase P;
- V1-000 independent acquire and reachability verification;
- GO_RELEASE_TOOLS, TETRA_NATIVE, LINUX_TRACE_KERNEL_NATIVE,
  SURFACE_HOST_NATIVE, and ACTOR_BROKER_NATIVE;
- Materialization work represented by P219, P224, P245, P258, P310, P311,
  P312, P315, and P316;
- Surface and Host tasks V1-050, V1-075, and V1-084H;
- Actor native tasks V1-069C, V1-074, and V1-104;
- security V1-041T, V1-041V, CET, performance, packaging, SBOM,
  provenance, RC, and final evidence; and
- task I/O, path and output catalogs, dependency graph, proof registry,
  invalidation registry, authority digests, ledger, roadmap, and renderer.

This record does not redesign Go, Python, C/C++, LLVM outside the selected
Rust tree, Materialization, Kernel, Actor, Surface, Host, CET, or release
authority. Their frozen contracts remain downstream boundaries. Any change to
one of those families requires its own admitted P0 or P1 and versioned
successor.

## 5. Alternatives and weighted adjudication

Scores are 1 through 5. Weights are correctness 25, security 20, full v1
semantics 12, single ownership 10, bounded failure 9, ABI and migration 7,
verification 7, performance 4, maintainability 4, and implementation cost 2.
The weights sum to 100.

| Alternative | C | S | V | O | B |
| --- | ---: | ---: | ---: | ---: | ---: |
| Old nightly plus inclusion proof | 3 | 2 | 4 | 4 | 3 |
| Exact stable Rust 1.97.1 | 5 | 5 | 5 | 5 | 5 |
| Later finite stable with proof | 5 | 5 | 5 | 4 | 4 |
| Rolling stable or nightly | 3 | 3 | 4 | 2 | 1 |

The remaining columns and weighted scores are:

| Alternative | A | E | P | M | I | Score |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Old nightly plus inclusion proof | 4 | 3 | 5 | 3 | 4 | 319 |
| Exact stable Rust 1.97.1 | 5 | 5 | 4 | 5 | 3 | 492 |
| Later finite stable with proof | 3 | 4 | 4 | 3 | 2 | 442 |
| Rolling stable or nightly | 1 | 1 | 4 | 1 | 1 | 248 |

The arithmetic is:

    old =
      3*25+2*20+4*12+4*10+3*9+4*7+3*7+5*4+3*4+4*2 = 319
    stable =
      5*25+5*20+5*12+5*10+5*9+5*7+5*7+4*4+5*4+3*2 = 492
    later =
      5*25+5*20+5*12+4*10+4*9+3*7+4*7+4*4+3*4+2*2 = 442
    rolling =
      3*25+3*20+4*12+2*10+1*9+1*7+1*7+4*4+1*4+1*2 = 248

Selected design: exact stable Rust 1.97.1.

The three strongest alternatives are exact 1.97.1, a later finite stable with
new proof, and the old nightly with a direct inclusion proof. Exact 1.97.1 is
the first finite official source identity that binds both repairs, declares
the accepted 1.96.0 stage0, and permits complete replay without a refresh
oracle. The rolling alternative remains in the inherited matrix only to make
the rejected unbounded policy explicit.

## 6. Exact selected Rust identity

The terminal source-lock row ID is SL-RUST-1_97_1.

    project=rust
    version=1.97.1
    release_date=2026-07-16
    commit=8bab26f4f68e0e26f0bb7960be334d5b520ea452
    commit_date=2026-07-14
    filename=rustc-1.97.1-src.tar.xz
    initial_origin=https://static.rust-lang.org
    initial_path=/dist/2026-07-16/rustc-1.97.1-src.tar.xz
    redirect_count=0
    terminal_host=static.rust-lang.org
    expected_size=242787896
    sha256=0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2
    vcs_repository=https://github.com/rust-lang/rust
    vcs_ref=refs/tags/1.97.1
    tag_object=bd3cd8fdf9945e13d317642df03363bfa1b4c30e
    peeled_commit=8bab26f4f68e0e26f0bb7960be334d5b520ea452
    tree=80301eeea621f74e1f9eedb2aea738a3c9ffa590

The signed channel manifest is:

    object_id=AUTH-RUST-1971-MANIFEST
    origin=https://static.rust-lang.org
    path=/dist/channel-rust-1.97.1.toml
    bytes=845916
    sha256=03569b1886ceb5c05276b50c8431ab111de944cd6140fe1fa7d821dd8e0f29cf
    manifest_date=2026-07-16
    manifest_format=2
    rust_version=1.97.1
    manifest_commit=8bab26f4f68e0e26f0bb7960be334d5b520ea452

The only detached signature object is:

    object_id=AUTH-RUST-1971-SIGNATURE
    origin=https://static.rust-lang.org
    path=/dist/channel-rust-1.97.1.toml.asc
    bytes=801
    sha256=14553bf89b963f1d1f0a92413b91510ed43f8d50c68fe665763747d815022017

No other signature digest is valid. Every source-lock, capture, source digest
set, authentication equality, qualification, review, accepted binding, claim,
and pointer preimage embeds the complete AUTH-RUST-1971-SIGNATURE object.
A digest string or object ID alone cannot substitute for that embedded row.

Negative vector RUST-SIGNATURE-P324-FALSE changes only signature sha256 to:

    14553bf89b963f1d0f0a92413b91510ed43f8d50c68fe665763747d815022017

Both engines emit RUST_MANIFEST_SIGNATURE_INVALID and retain no object. The
false P324 `...d0f0...` value is historical provenance or this one negative
fixture only; it is never a positive source identity.

The signing key is:

    object_id=AUTH-RUST-RELEASE-KEY
    origin=https://static.rust-lang.org
    path=/rust-key.gpg.ascii
    bytes=5326
    sha256=e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b
    fingerprint=108F66205EAEB0AAA8DD5E1C85AB96E6FA1BE5FE

The source sidecar is:

    object_id=AUTH-RUST-1971-SIDECAR
    origin=https://static.rust-lang.org
    path=/dist/2026-07-16/rustc-1.97.1-src.tar.xz.sha256
    bytes=90
    sha256=42bbd1473d90ff4c54f831ece8e0dae15b7d83c0a5f918a3e274fc780040b503
    authority_role=CORROBORATION_ONLY

The authentication mode is exactly:

    OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1

The sidecar content must name the exact archive filename and archive digest.
It never replaces OpenPGP replay.

The stable source stage0 identity is:

    relative_path=src/stage0
    bytes=54643
    sha256=be7f5a93b78128cb5d81e258261c3103eac251b912c1d59e77425045074d2a49
    compiler_version=1.96.0
    compiler_commit=ac68faa20c58cbccd01ee7208bf3b6e93a7d7f96
    compiler_date=2026-05-28
    compiler_manifest_sha256=
      9af50610e1d82699f78a40b985c9277ae1a2c5a0bec86ae430cfe58832038285
    predecessor_source_id=SL-RUST-1_96_0
    predecessor_source_sha256=
      b99ce16cdf0ecfc761b585ac84d131b46733465a02f8ecd0ff2de9713c62ee09

The beta commit 0417c25868d6dfbd1c291dfeae950504faa6f790 and old nightly
commit af3d95584dbddcae597890340995509a7fb47a50 have state
HISTORICAL_NONCAUSAL_DIFFERENTIAL. Neither may occur in an active source row,
predecessor set, terminal row, repair proof, equality input, or accepted
binding.

## 7. Frozen predecessor source closure

The V3 active source set is the complete section 7 source and authentication
closure. It excludes the beta and old nightly from causal rows and inserts only
SL-RUST-1_97_1 after SL-RUST-1_96_0. Dynamic Debian and live-bootstrap closure
rows are derived only by the frozen algorithms below; their future exact
capture rows are not invented here.

### 7.1 Seed A

Seed A is Debian 12.15 bookworm snapshot 20260715T000000Z:

    snapshot_origin=https://snapshot.debian.org
    inrelease_path=
      /archive/debian/20260715T000000Z/dists/bookworm/InRelease
    inrelease_bytes=151075
    inrelease_sha256=
      77737fa4b34f2693e982cc9ee35736816c35a7778fc2d326cc1bbf5b301fe1aa
    binary_all_packages_bytes=4231936
    binary_all_packages_sha256=
      743228b0bd99db92c91c5c133952cea0ff0c93a2b5b47a058973f3cab40d6481
    binary_amd64_packages_bytes=8790396
    binary_amd64_packages_sha256=
      9e0b5aabb2465b3d2e7a7fe27f9913846277833f7a2826e7767acccff5b588c5
    sources_bytes=9491888
    sources_sha256=
      92d11a035571df011f06f28c61cb9825130ef1d92abb2f2e0525e8674dc44af8
    keyring_bytes=55918
    keyring_sha256=
      506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017

Both fingerprints are mandatory:

    4CB50190207B4758A3F73A796ED0E7B82643E131
    4D64FEC119C2029067D6E791F8D2585B8783D481

The exact root packages, in raw UTF-8 name order, are:

    bash
    bc
    binutils
    bison
    build-essential
    bzip2
    coreutils
    diffutils
    file
    findutils
    flex
    g++
    gawk
    gcc
    grep
    gzip
    libssl-dev
    make
    patch
    perl
    pkgconf
    python3
    qemu-system-x86
    sed
    tar
    xz-utils

The resolver reads only the three signed indexes. It resolves Pre-Depends and
then Depends in lexical package-name order. It chooses the leftmost
satisfiable alternative, the greatest satisfying version, and the lexically
first provider among greatest virtual-package versions. Recommends, Suggests,
ambient apt policy, package installation, maintainer-script execution, and
local package state are forbidden. Two source-disjoint readers must derive
byte-identical package and extracted-file rows.

### 7.2 Seed B

The exact source identities are:

    live_bootstrap_commit=9a268c4c39cae952b268bc86da342be2175f03d4
    live_bootstrap_tree=a1cdd49e41776ce150b790fe18f93c7611a142ae
    builder_hex0_commit=a2781242d19e6be891b453d8fa827137ab5db31a
    builder_hex0_tree=55e4ac540177b589bbb09a704597f5beff7ef914
    stage0_posix_commit=45d90f5955b6907dc6cdea9ebafce558359edcd3
    stage0_posix_tree=8f04291c361e9a7b83cf8b402e6abb619fcc77cb
    bootstrap_seeds_commit=cedec6b8066d1db229b6c77d42d120a23c6980ed
    bootstrap_seeds_tree=7f86f673c9894d731bdf4cc9885ffe2f4a3a93ed
    manifest_bytes=6644
    manifest_sha256=
      10d7fd566cdffab1802befcaaeb48484248c8e8eb0e2bc4efaa95fa8de54c592
    sums_bytes=13901
    sums_sha256=
      909af55b16b901dc46182bbe7e3c21804353c1af4cb75bb788aa3660c30bff49
    hex0_seed_bytes=229
    hex0_seed_sha256=
      66c95985e668f20f2465c2b876f83fef066fd7c8c2dd3adb51a969f2d7120c8b
    kaem_seed_bytes=618
    kaem_seed_sha256=
      153b8915b73bd07132b59538d10fe53d26578eb160a67db72af07aaa61c51b3b

The causal manifest path is:

    hex0-seed
    -> kaem-optional-seed
    -> stage0-posix
    -> Mes 0.27.1
    -> TCC 0.9.26
    -> TCC 0.9.27
    -> binutils 2.30
    -> GCC 4.0.4
    -> GCC 4.7.4
    -> binutils 2.41
    -> GCC 10.5.0
    -> GCC 15.2.0

The selected phase-C convergence cut ends at GCC 10.5.0 and includes every
reachable shell, make, autotools, parser, compression, Perl, Python, libc, and
kernel prerequisite. GCC 15.2.0 is captured provenance but is not executed in
phase C. The 512-byte builder image is a noncausal differential only.

### 7.3 Final native source rows

Each row below is active. Its URL is in the following catalogue and its
authentication rule is in section 7.6. The row order is identity-bearing.

| Ordinal | Source ID | Bytes |
| ---: | --- | ---: |
| 0 | SL-GCC-16_1 | 102456900 |
| 1 | SL-BINUTILS-2_46_1 | 28636456 |
| 2 | SL-GMP-6_3 | 2094196 |
| 3 | SL-MPFR-4_2_2 | 1505596 |
| 4 | SL-MPC-1_3_1 | 773573 |
| 5 | SL-ISL-0_27 | 2056436 |
| 6 | SL-LINUX-6_18_38 | 154507736 |
| 7 | SL-CMAKE-4_3_4 | 12976016 |
| 8 | SL-NINJA-1_13_2 | 292385 |
| 9 | SL-PYTHON-3_14_6 | 23921184 |
| 10 | SL-MESON-1_11_2 | 2463316 |
| 11 | SL-GLIB-2_88_2 | 5782636 |
| 12 | SL-LIBFFI-3_7_1 | 1515185 |
| 13 | SL-PCRE2-10_47 | 2145789 |
| 14 | SL-ZLIB-1_3_1 | 1512791 |
| 15 | SL-QEMU-11_0_2 | 141403712 |

The SHA-256 values in the same order are:

    50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79
    e127a709cba24c76de8936cb7083dd768f28cd37eb010492e2f19b71eb1294e4
    a3c2b80201b89e68616f4ad30bc66aee4927c3ce50e33929ca819d5c43538898
    b67ba0383ef7e8a8563734e2e889ef5ec3c3b898a01d00fa0a6869ad81c6ce01
    ab642492f5cf882b74aa0cb730cd410a81edcdbec895183ce930e706c1c759b8
    6d8babb59e7b672e8cb7870e874f3f7b813b6e00e6af3f8b04f7579965643d5c
    ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045
    fdeff897b9eb49d764539f2b1edc6eb7e1440df325678a97c1978499e931adda
    974d6b2f4eeefa25625d34da3cb36bdcebe7fbce40f4c16ac0835fd1c0cbae17
    143b1dddefaec3bd2e21e3b839b34a2b7fb9842272883c576420d605e9f30c63
    698feae069cef3ecd4d7aaf281d7df359bdfcf555a9a1564383d3b913fa8a736
    cf3f215a640c8a4257f14317586b8f1fdd25a10a93cb4bdda147c0f9ad88e74f
    d5e9a6638ddbd2513ddb54518eb67e4bbe6fa707bcc01c10f6212f0a088d819d
    47fe8c99461250d42f89e6e8fdaeba9da057855d06eb7fc08d9ca03fd08d7bc7
    9a93b2b7dfdac77ceba5a558a580e74667dd6fede4585b91eefb60f03b72df23
    3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5

The source-lock URL catalogue is exact:

    GCC=https://ftp.gnu.org/gnu/gcc/gcc-16.1.0/gcc-16.1.0.tar.xz
    BINUTILS=https://ftp.gnu.org/gnu/binutils/binutils-2.46.1.tar.xz
    GMP=https://ftp.gnu.org/gnu/gmp/gmp-6.3.0.tar.xz
    MPFR=https://ftp.gnu.org/gnu/mpfr/mpfr-4.2.2.tar.xz
    MPC=https://ftp.gnu.org/gnu/mpc/mpc-1.3.1.tar.gz
    ISL=https://libisl.sourceforge.io/isl-0.27.tar.xz
    LINUX_ORIGIN=https://cdn.kernel.org
    LINUX_PATH=/pub/linux/kernel/v6.x/linux-6.18.38.tar.xz
    CMAKE_ORIGIN=https://github.com
    CMAKE_PATH=/Kitware/CMake/releases/download/v4.3.4/
    CMAKE_FILENAME=cmake-4.3.4.tar.gz
    NINJA_ORIGIN=https://github.com
    NINJA_PATH=/ninja-build/ninja/archive/refs/tags/v1.13.2.tar.gz
    PYTHON_ORIGIN=https://www.python.org
    PYTHON_PATH=/ftp/python/3.14.6/Python-3.14.6.tar.xz
    MESON_ORIGIN=https://github.com
    MESON_PATH=/mesonbuild/meson/releases/download/1.11.2/
    MESON_FILENAME=meson-1.11.2.tar.gz
    GLIB_ORIGIN=https://download.gnome.org
    GLIB_PATH=/sources/glib/2.88/glib-2.88.2.tar.xz
    LIBFFI_ORIGIN=https://github.com
    LIBFFI_PATH=/libffi/libffi/releases/download/v3.7.1/
    LIBFFI_FILENAME=libffi-3.7.1.tar.gz
    PCRE2_ORIGIN=https://github.com
    PCRE2_PATH=/PCRE2Project/pcre2/releases/download/pcre2-10.47/
    PCRE2_FILENAME=pcre2-10.47.tar.bz2
    ZLIB=https://zlib.net/fossils/zlib-1.3.1.tar.gz
    QEMU=https://download.qemu.org/qemu-11.0.2.tar.xz

glibc is the normalized git archive of commit
1c9988e52540c844928c6d93ff45305adc2c24a0, tree
0fa358553eb3ed41bbebeea5ea153b53b63b75d3, prefix
glibc-2.43-tetra/, and SHA-256
667d59d8ff4f57a6ab8d7071f6845d4547bb3530e5c29f200bcd421b522f9525.
Its exact byte count is produced and bound before CAS admission.

### 7.4 Complete Rust and Go bridges

The Rust causal chain is exactly:

    mrustc-0.12.0
    -> Rust-1.90.0
    -> Rust-1.91.1
    -> Rust-1.92.0
    -> Rust-1.93.1
    -> Rust-1.94.1
    -> Rust-1.95.0
    -> Rust-1.96.0
    -> Rust-1.97.1

mrustc v0.12.0 is commit
2d14b09a7e75166bec4413f48f61e3b3cd4de8ca, tree
7a2135bf0768053832312e17c2568005f61d9dec, 1439259 bytes, SHA-256
88801c05b82ffbfebb77fc431db0675237238e1e4d0161c520f1efa2f6305c75.

The Rust stage rows are:

| Source ID | Bytes | SHA-256 |
| --- | ---: | --- |
| SL-RUST-1_90_0 | 272348992 | 6bfeaddd90ffda2f063492b092bfed925 |
| SL-RUST-1_91_1 | 270957016 | 66401bb815e236cc6b2aacbbe23b61b28 |
| SL-RUST-1_92_0 | 271887480 | ebee170bfe4c4dfc59521a101de651e5 |
| SL-RUST-1_93_1 | 270888296 | 848c9171212c998c069e6979a205a1a4 |
| SL-RUST-1_94_1 | 274077388 | 174fce10ce012317ca995810296d8af19 |
| SL-RUST-1_95_0 | 238952004 | 62b67230754da642a264ca0cb9fc08820 |
| SL-RUST-1_96_0 | 241429160 | b99ce16cdf0ecfc761b585ac84d131b46 |
| SL-RUST-1_97_1 | 242787896 | 0ed06fdaffd4722a7702e0b4eebfafc8 |

The table displays 128-bit prefixes only for readability. The active source
lock embeds the complete SHA-256 values. The seven predecessor values are:

    6bfeaddd90ffda2f063492b092bfed925c4b8c701579baf4b1316e021470daac
    66401bb815e236cc6b2aacbbe23b61b286c1fe27a67902e7c0222cfe77b3dbab
    ebee170bfe4c4dfc59521a101de651e5534f4dae889756a5c97ca9ea40d0c307
    848c9171212c998c069e6979a205a1a44fa3235a463696d62e24701c83596ce0
    174fce10ce012317ca995810296d8af199318838180b03d68a853e0f02d4b571
    62b67230754da642a264ca0cb9fc08820c54e2ed7b3baba0289876d4cdb48c08
    b99ce16cdf0ecfc761b585ac84d131b46733465a02f8ecd0ff2de9713c62ee09

Stable Rust source URLs use origin https://static.rust-lang.org and these exact
paths in causal order:

    /dist/rustc-1.90.0-src.tar.xz
    /dist/rustc-1.91.1-src.tar.xz
    /dist/rustc-1.92.0-src.tar.xz
    /dist/rustc-1.93.1-src.tar.xz
    /dist/rustc-1.94.1-src.tar.xz
    /dist/rustc-1.95.0-src.tar.xz
    /dist/rustc-1.96.0-src.tar.xz

The terminal path is the dated path in section 6. No moving channel URL is an
active identity.

The Go chain is exactly:

    Go14-maintained-20260507
    -> Go-1.17.13
    -> Go-1.20.14
    -> Go-1.22.12
    -> Go-1.24.6
    -> Go-1.26.5

The maintained bootstrap is commit
6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f, tree
a41643c3ba776e9575e98717fc325eb7c9b32a57, parent
ceb95ea6aef52c1fb472d3539c6ef68670778b5b. Its archive is 10985248 bytes
with SHA-256
be795fb45ef9158b1e38a669103ba9bb3b520f1b975337c2c3e32ca6a4235f83.

Its VCS and archive transport identities are:

    vcs_repository=https://go.googlesource.com/go
    commit_metadata_origin=https://go.googlesource.com
    commit_metadata_path=
      /go/+/6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f
    commit_metadata_query=format=JSON
    archive_initial_origin=https://github.com
    archive_initial_path=
      /golang/go/archive/6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f.tar.gz
    redirect_status=302
    archive_terminal_origin=https://codeload.github.com
    archive_terminal_path=
      /golang/go/tar.gz/6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f
    extracted_root=go-6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f
    version_bytes=28
    version_sha256=
      3743196651619f1a802b3cc690df1b028941f7c727f25a15070becc00f33bfd5
    content_manifest_rows=4836
    content_manifest_sha256=
      8041da01f477d0618dbe5f71cb36bd565526bf636f006bcb1af97c4ceb592fc3

The VERSION file bytes are exactly go1.4-bootstrap-20260507 followed by LF.
The moving branch is provenance only and cannot resolve a build input.

Later Go source rows are:

| Version | Bytes | SHA-256 |
| --- | ---: | --- |
| 1.17.13 | 22206518 | a1a48b23afb206f95e7bbaa9b898d965 |
| 1.20.14 | 26202564 | 1aef321a0e3e38b7e91d2d7eb6404066 |
| 1.22.12 | 27566409 | 012a7e1f37f362c0918c1dfa3334458a |
| 1.24.6 | 30794139 | e1cb5582aab588668bc04c07de1868807 |
| 1.26.5 | 34140216 | 495be4bc87176ac567392e5b4116abd9 |

Their complete SHA-256 values, in the same order, are:

    a1a48b23afb206f95e7bbaa9b898d965f90826f6f1d1fc0c1d784ada0cd300fd
    1aef321a0e3e38b7e91d2d7eb64040666cabdcc77d383de3c9522d0d69b67f4e
    012a7e1f37f362c0918c1dfa3334458ac2da1628c4b9cf4d9ca02db986e17d71
    e1cb5582aab588668bc04c07de18688070f6b8c9b2aaf361f821e19bd47cfdbd
    495be4bc87176ac567392e5b4116abd98466d33d7b49d41e764ccc6976b2dc42

Each later URL is https://go.dev/dl/go followed by the exact version and
.src.tar.gz. CGO_ENABLED is zero; GOENV is off; GOTOOLCHAIN is local;
GOOS is linux; GOARCH is amd64; GOAMD64 is v2; GOEXPERIMENT is empty.
Pristine Go 1.4.3 and the 2017 bootstrap snapshot are noncausal differential
objects only.

### 7.5 Surface source membership boundary

The complete capsule retains these exact source members for the frozen
SURFACE_HOST_NATIVE lane:

| Source ID | Bytes | SHA-256 prefix |
| --- | ---: | --- |
| SL-MESA-26_1_4 | 77677128 | 072705caa9adf4740f1489194b13e278 |
| SL-LIBDRM-2_4_134 | 437244 | ac5e74d157830eb8bee44c6a6bf3ad49 |
| SL-WAYLAND-1_25 | 609628 | c065f040afdff3177680600f249727e41 |
| SL-WAYLAND-PROTOCOLS-1_49 | 150612 | ec4c8f74942d6dff7ace8b4ce4764f0e |
| SL-VULKAN-LOADER-1_4_350_1 | 1800017 | 602984a71000981e25e4feb419e6cdd7 |
| SL-VULKAN-HEADERS-1_4_350_1 | 3271464 | 6d1bb65e49520344cc0a48af3dc02e99 |
| SL-LLVM-22_1_8 | 167061596 | 922f1817a0df7b1489272d18134ee008 |
| SL-MAKO-1_3_12 | 400219 | 9f778e93289bd410bb35daadeb4fc66d |
| SL-MARKUPSAFE-3_0_3 | 80313 | 722695808f4b6457b320fdc131280796 |
| SL-PYYAML-6_0_3 | 130960 | d76623373421df22fb4cf8817020cbb7 |
| SL-PACKAGING-26_2 | 228134 | ff452ff5a3e828ce110190feff1178bb |

The complete digests, in the same order, are:

    072705caa9adf4740f1489194b13e278ad959166863b5271fe423a86353c9ab6
    ac5e74d157830eb8bee44c6a6bf3ad49774ef0dd2a72bdad74a8f20308b52a95
    c065f040afdff3177680600f249727e41a1afc22fccf27222f15f5306faa1f03
    ec4c8f74942d6dff7ace8b4ce4764f0ef9ff618a935d974ea77edee2ad240b14
    602984a71000981e25e4feb419e6cdd70b18ffe2b8004f60f591706027bca468
    6d1bb65e49520344cc0a48af3dc02e993781efff14c7ebdcb8ae9fa23ddf7e83
    922f1817a0df7b1489272d18134ee0087a8b068828f87ac63b9861b1a9965888
    9f778e93289bd410bb35daadeb4fc66d95a746f0b75777b942088b7fd7af550a
    722695808f4b6457b320fdc131280796bdceb04ab50fe1795cd540799ebe1698
    d76623373421df22fb4cf8817020cbb7ef15c725b9d5e45f17e189bfc384190f
    ff452ff5a3e828ce110190feff1178bb1f2ea2281fa2075aadb987c2fb221661

The exact Surface source URLs are:

    MESA=https://archive.mesa3d.org/mesa-26.1.4.tar.xz
    LIBDRM=https://dri.freedesktop.org/libdrm/libdrm-2.4.134.tar.xz
    WAYLAND_ORIGIN=https://gitlab.freedesktop.org
    WAYLAND_PATH=/wayland/wayland/-/releases/1.25.0/downloads/
    WAYLAND_FILENAME=wayland-1.25.0.tar.xz
    WAYLAND_PROTOCOLS_ORIGIN=https://gitlab.freedesktop.org
    WAYLAND_PROTOCOLS_PATH=
      /wayland/wayland-protocols/-/releases/1.49/downloads/
    WAYLAND_PROTOCOLS_FILENAME=wayland-protocols-1.49.tar.xz
    VULKAN_LOADER_ORIGIN=https://github.com
    VULKAN_LOADER_PATH=/KhronosGroup/Vulkan-Loader/archive/refs/tags/
    VULKAN_LOADER_FILENAME=vulkan-sdk-1.4.350.1.tar.gz
    VULKAN_HEADERS_ORIGIN=https://github.com
    VULKAN_HEADERS_PATH=/KhronosGroup/Vulkan-Headers/archive/refs/tags/
    VULKAN_HEADERS_FILENAME=vulkan-sdk-1.4.350.1.tar.gz
    LLVM_ORIGIN=https://github.com
    LLVM_PATH=/llvm/llvm-project/releases/download/llvmorg-22.1.8/
    LLVM_FILENAME=llvm-project-22.1.8.src.tar.xz

Wayland signature paths are their archive paths plus .sig. Vulkan permits one
302 from github.com to codeload.github.com, no query, and these terminal paths:

    /KhronosGroup/Vulkan-Loader/tar.gz/refs/tags/
    vulkan-sdk-1.4.350.1
    /KhronosGroup/Vulkan-Headers/tar.gz/refs/tags/
    vulkan-sdk-1.4.350.1

Each physically wrapped path concatenates with the following line without an
inserted byte.

The exact Vulkan VCS identities are:

    loader_repository=https://github.com/KhronosGroup/Vulkan-Loader.git
    loader_ref=refs/tags/vulkan-sdk-1.4.350.1
    loader_commit=a9e72c66d5cb79911eb9a9063bf4016dd0a3a123
    loader_tree=61eb65af794dc839eb61dde009755179f58c2c90
    headers_repository=https://github.com/KhronosGroup/Vulkan-Headers.git
    headers_ref=refs/tags/vulkan-sdk-1.4.350.1
    headers_commit=8864cdc896bbc2a9b6eb36b3218fc9ef57908d77
    headers_tree=25b446994cd7956846e2d07e9958724d78c7ae3d

Both tags are lightweight and unsigned. A signature claim rejects.

The exact LLVM VCS and release identities are:

    repository=https://github.com/llvm/llvm-project.git
    tag_object=e013073558445169e8732e25fa86e9913bfdd24e
    peeled_commit=ca7933e47d3a3451d81e72ac174dcb5aa28b59d1
    tree=1e4fdb95266974a0cbca9ec4c6f740488322f238
    release_id=340179026
    asset_id=449271625
    asset_node=RA_kwDOBITxeM4ax1dJ
    asset_row_bytes=623
    asset_row_sha256=
      0977a8b84dfce5099a3c77246cdec030dc2f94062233329fcf5bb8d1bd1fa833

The four Python generator source rows use exact PyPI version APIs and artifacts:

    MAKO_API=https://pypi.org/pypi/Mako/1.3.12/json
    MAKO_ORIGIN=https://files.pythonhosted.org
    MAKO_PATH=/packages/00/62/
    MAKO_PATH_SUFFIX=791b31e69ae182791ec67f04850f2f062716bbd205483d63a215f3e062d3/
    MAKO_FILENAME=mako-1.3.12.tar.gz
    MAKO_ROW_SHA256=
      99e34eaafbae2ec4eeb6b1460ba7678c6e3a3d20f41272e5082bd55262baedaa

    MARKUPSAFE_API=https://pypi.org/pypi/MarkupSafe/3.0.3/json
    MARKUPSAFE_ORIGIN=https://files.pythonhosted.org
    MARKUPSAFE_PATH=
      /packages/7e/99/7690b6d4034fffd95959cbe0c02de8deb3098cc577c67bb6a24fe5d7caa7/
    MARKUPSAFE_FILENAME=markupsafe-3.0.3.tar.gz
    MARKUPSAFE_ROW_SHA256=
      c0f8bca50593fca9755db0794e2e582baccee8b4772b3c5bc23274f0387f8419

    PYYAML_API=https://pypi.org/pypi/PyYAML/6.0.3/json
    PYYAML_ORIGIN=https://files.pythonhosted.org
    PYYAML_PATH=
      /packages/05/8e/961c0007c59b8dd7729d542c61a4d537767a59645b82a0b521206e1e25c2/
    PYYAML_FILENAME=pyyaml-6.0.3.tar.gz
    PYYAML_ROW_SHA256=
      2974da2e33e2c97a43b605bbb75256348264ca49756872841131aface8e32dc0

    PACKAGING_API=https://pypi.org/pypi/packaging/26.2/json
    PACKAGING_ORIGIN=https://files.pythonhosted.org
    PACKAGING_PATH=
      /packages/d7/f1/e7a6dd94a8d4a5626c03e4e99c87f241ba9e350cd9e6d75123f992427270/
    PACKAGING_FILENAME=packaging-26.2.tar.gz
    PACKAGING_ROW_SHA256=
      1eba3d3d4bc252bb13246f1e208f588d004ea48f365f38bdecf144d5a21069fc

MAKO_PATH and MAKO_PATH_SUFFIX concatenate without an inserted byte.

The selected PyPI row contains exact project, version, filename, packagetype,
python_version, requires_python, size, SHA-256, blake2b-256, upload time, URL,
yanked, and has_sig fields. Exactly one non-yanked sdist must match.

This record does not change the frozen Wayland-only ANV configuration, object
closure, broker split, or Actor lane ABI. It only requires that their exact
source membership and rebuilt outputs bind the new complete V3 capsule.

### 7.6 Authentication matrix

Each active row has exactly one mode:

- Debian seed A uses OPENPGP_THRESHOLD_2.
- GCC, binutils, GMP, MPFR, and MPC use detached OpenPGP.
- Linux 6.18.38 and QEMU 11.0.2 use detached OpenPGP.
- Python 3.14.6 uses the pinned Sigstore bundle profile.
- every Rust stage uses a signed channel manifest and exact source digest;
- maintained Go 1.4 uses WebPKI, exact digest, and dual VCS identity;
- later Go stages use WebPKI plus the exact council-decided digest;
- Mesa, libdrm, and Wayland use their pinned detached signatures;
- Vulkan uses WebPKI, exact digest, commit, tree, and redirect row;
- LLVM uses annotated tag, release asset, digest, and tree projection;
- Mako and PyYAML use their exact selected PyPI rows and digests; and
- MarkupSafe and packaging use their exact pinned PEP 740 provenance.

The GNU keyring is 3675217 bytes with SHA-256:

    5de4e5fc372d8c32fd6cf154f4250c4d882d1cd4f765fe4f1bc2602bc8bf1510

Required signer fingerprints are:

    GCC=D3A93CAD751C2AF4F8C7AD516C35B99309B5FA62
    BINUTILS_PRIMARY=5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2
    BINUTILS_SUBKEY=25A6BB88DD9B764C6B5541C2738409F520DF9190
    GMP=343C2FF0FBEE5EC2EDBEF399F3599FF828C67298
    MPFR=A534BE3F83E241D918280AEB5831D11A0D4DB02A
    MPC=AD17A21EF8AED8F1CC02DBD9F7D5C9BF765C61E3
    LINUX=647F28654894E3BD457199BE38DBBDC86092693E
    QEMU=CEACC9E15534EBABB82D3FA03353C9CEF108B584
    MESA=57551DE15B968F6341C248F68D8E31AFC32428A6
    FREEDESKTOP=34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48

The detached or bundle objects are:

| Object ID | Bytes | SHA-256 prefix |
| --- | ---: | --- |
| SIG-GCC-16_1 | 543 | 33a851c045ea2ef6f580d82b2abfb1dc |
| SIG-BINUTILS-2_46_1 | 395 | 43d12006876d390ea1644cfecfad56fc |
| SIG-GMP-6_3 | 374 | 94def8c1a731854de684689126046ec93 |
| SIG-MPFR-4_2_2 | 119 | c63aa4c8a9e678b235e6bdeba3d79f0 |
| SIG-MPC-1_3_1 | 119 | 1e34f97870c82ba4ba3e96e3f134906 |
| SIG-LINUX-6_18_38 | 991 | 8a6f5151734c4a4838890c1bb806f66e |
| SIG-QEMU-11_0_2 | 310 | 90930d077385f63676da944f9e849767 |
| SIG-PYTHON-3_14_6 | 5539 | 237b33fd3dcdb3acbd060d21d63fcfd4 |
| SIG-MESA-26_1_4 | 310 | cd5c898539279a5377a91f8b485208b1 |
| SIG-LIBDRM-2_4_134 | 566 | 735f7ec2ac0a38cc6d4fb7c6c74a9c3 |
| SIG-WAYLAND-1_25 | 566 | 2a951bebd73ebe55e202cfaecd64c07b2 |
| SIG-WAYLAND-PROTOCOLS-1_49 | 566 | b7ac08d3dc5ac88f7a29d4031b725f48 |

Their complete SHA-256 values, in the same order, are:

    33a851c045ea2ef6f580d82b2abfb1dc75d8b270727800028ca5f40c3b4a4246
    43d12006876d390ea1644cfecfad56fc71871b884dcc4826a0af1a101f677d30
    94def8c1a731854de684689126046ec93589147abd4cd0025f12d741d323aa82
    c63aa4c8a9e678b235e6bdeba3d79f0c0d35c355129ef478a5050655e636bfaa
    1e34f97870c82ba4ba3e96e3f134906e3d1a43b88ed52061bf1b44f3b6ed1991
    8a6f5151734c4a4838890c1bb806f66e920343fec0290e54f1ecb781ca04a007
    90930d077385f63676da944f9e849767eca75a25657425d7bdae968af7aaf811
    237b33fd3dcdb3acbd060d21d63fcfd4c06e17e0b35878888b3d37e683a1c36e
    cd5c898539279a5377a91f8b485208b117d46efe79e987cc220391fe82a8c617
    735f7ec2ac0a38cc6d4fb7c6c74a9c399e2216a8ae6475c7176af06c62ce9a79
    2a951bebd73ebe55e202cfaecd64c07b2665dc25a00cba7629fda3d7e91c0e6f
    b7ac08d3dc5ac88f7a29d4031b725f48dccd29d35f790a5f1de9b905d849bf3f

Rust predecessor channel-manifest and signature digests are:

| Stage | Manifest prefix | Signature prefix |
| --- | --- | --- |
| 1.90.0 | 489c19f20d331765 | d6462be2325588bc |
| 1.91.1 | 483bb8b271168ee6 | 64f5ed95d835d931 |
| 1.92.0 | b2a49624353173ec | 70dee7300df3ea15 |
| 1.93.1 | 4812a3c610bacc74 | 098a19e7253ae98d |
| 1.94.1 | cc2f04dfc883549d | 936b893ba3ebb57c |
| 1.95.0 | 821ff14e4c4a1cbe | 3a675df488a0be0e |
| 1.96.0 | 9af50610e1d82699 | f1a44cb1c41bf4bf |

The complete manifest values, in the same order, are:

    489c19f20d331765ab2835661eb546de90f6446a107a8db83045e7371e45cae2
    483bb8b271168ee654e3be4f111beefa23b9d0c8b7f4a563a8278978dbe982e5
    b2a49624353173ecdacf59c158c00929300606e1963f6e4609fb483a508402d0
    4812a3c610bacc74eed12c89c312e540722dccccd867bd55096402da13b3a516
    cc2f04dfc883549d683c8cc2a9393f523a3dfbd931f5d5eaef00303cca64a60d
    821ff14e4c4a1cbe1e8915f35aff0a3fbbdf8d293ad48ab8f31e3b0440c581f9
    9af50610e1d82699f78a40b985c9277ae1a2c5a0bec86ae430cfe58832038285

The complete signature values, in the same order, are:

    d6462be2325588bca99d549c3a0a32ec8ec8c37e6fce799d7c38963afcd9b734
    64f5ed95d835d931e03e26eb8845cfc62fcb5d0e30c4c10c9a906b76124e0948
    70dee7300df3ea156c4352dfcf946fbd638b7c674f983132e88364a1f64c795d
    098a19e7253ae98dc893228960228cae111de33118f6e6d2eb25726b49c5ebb4
    936b893ba3ebb57c160a13102836f6a81b3b7364cc14f552dca512f71afb3ebc
    3a675df488a0be0e110c99b8c944c2ff4b6a416f34a4862e600a8144e7152dc3
    f1a44cb1c41bf4bf4fc47a531d2cf49f09726bc440e4b0454d1d20fc14a54d1a

Python's bundle binds:

    fulcio_san=hugo@python.org
    oidc_issuer=https://github.com/login/oauth
    certificate_serial=2E479E1D52DE6F378A5FED3770CE63F240E18928
    validity_start=2026-06-10T13:11:12Z
    validity_end=2026-06-10T13:21:12Z
    rekor_log_id=wNI9atQGlz+VWfO6LRygH4QUfY/8W4RFwiT5i5WRgB0=
    rekor_log_index=1779450776
    integrated_time=1781097073
    rekor_kind=hashedrekord/0.0.1

MarkupSafe provenance is 9208 bytes with SHA-256:

    826b5d3da9af488e8d4100ba99cdf202a876a5040f9c050e47d6d451f42507b9

Its locator and publisher are:

    origin=https://pypi.org
    path=/integrity/MarkupSafe/3.0.3/
    filename=markupsafe-3.0.3.tar.gz/provenance
    repository=pallets/markupsafe
    workflow=publish.yaml
    environment=publish
    ref=refs/tags/3.0.3

Packaging provenance is 9601 bytes with SHA-256:

    27fb8591c0c3459e6852a1fbc3314f92e652a6dfaf0b68751cfef0b4bbe19e38

Its locator and publisher are:

    origin=https://pypi.org
    path=/integrity/packaging/26.2/
    filename=packaging-26.2.tar.gz/provenance
    repository=pypa/packaging
    workflow=publish.yml
    environment=pypi
    ref=refs/heads/main

Both PEP 740 rows validate DSSE subject filename and artifact digest, Fulcio
certificate, publisher identity, Rekor inclusion, Fulcio CT inclusion, and
pinned trusted roots. Missing or changed evidence is SOURCE_ATTESTATION_INVALID
and never downgrades to WebPKI.

No authentication mode may downgrade. Authentication-object bytes,
fingerprints, selected index rows, redirects, VCS identities, and trusted-root
bindings are active source-lock fields and invalidate all descendants on
change.

## 8. Exact architecture invariants

1. One V3 generation contains exactly one terminal Rust row.
2. That terminal is SL-RUST-1_97_1; no alias, range, or second candidate
   exists.
3. Its immediate predecessor is SL-RUST-1_96_0 from the same cell, lineage,
   host, run, source root, and Merkle generation.
4. Release commit, LLVM terminal, Rust IR predicate, five source bindings,
   and five repair tests are one inseparable repair identity.
5. The eight phase-P cells and their ordinal order are identity-bearing.
6. Every cell has one build owner and a disjoint mount, cache, pid, fd,
   compiler, and output root.
7. No executable, object, cache, result, or success bit crosses cells before
   both relevant outputs are sealed.
8. A complete product capsule has exactly five lane rows in frozen order.
9. Every accepting consumer binds one complete typed A8-PRODUCT object.
10. A report is current only while every transitive binding is byte-identical.
11. Historical objects are append-only and nonpromotable.
12. Static architecture fixtures and future evidence are distinct types.
13. Every future artifact has one producer, exact argv, inputs, schema,
    output owner, failure class, consumer, and freshness edge.
14. Every JSON object uses the closed ABI in sections 9 through 14.
15. Every identity is recomputed from canonical bytes; copied IDs reject.
16. Every failure emits one bounded nonpromoting receipt and no accepted
    publication.

## 9. Closed serialization and identity grammar

### 9.1 JSON and scalar rules

Every JSON artifact is UTF-8 RFC 8785 JCS. A decoder must reject a byte-order
mark, malformed UTF-8, duplicate key, unrecognized key, missing key, float,
negative zero, exponent form, noncanonical integer, unpaired surrogate,
non-NFC string where NFC is required, trailing byte, or multiple JSON values.

Every schema sets additionalProperties to false. All listed keys are required.
Null is forbidden unless a field is explicitly typed Nullable. An empty array
is legal only when its stated minimum cardinality is zero. Object member order
on input is irrelevant; JCS output is canonical. Array order is always
identity-bearing.

The scalar catalogue is:

- U8: JSON integer from 0 through 255.
- U16: JSON integer from 0 through 65535.
- U32: JSON integer from 0 through 4294967295.
- U53: JSON integer from 0 through 9007199254740991.
- Count: U32.
- Ordinal: U32, zero-based, contiguous within its containing array.
- Sha256: exactly 64 lowercase hexadecimal ASCII characters.
- GitSha1: exactly 40 lowercase hexadecimal ASCII characters.
- AgentId: UTF-8 matching /root/ followed by 1 through 64 lowercase ASCII
  letters, digits, or underscores.
- SourceId: 1 through 96 ASCII letters, digits, hyphens, or underscores.
- EnumToken: 1 through 96 uppercase ASCII letters, digits, or underscores.
- DecisionId: 1 through 96 ASCII letters, digits, hyphens, or underscores.
- RelativePath: NFC UTF-8, 1 through 240 bytes, slash separators, no leading
  slash, NUL, empty segment, dot segment, or dot-dot segment.
- CanonicalPath: NFC UTF-8, 1 through 4096 bytes, absolute or repository
  relative as required by the field, with no NUL or dot-dot segment.
- Origin: lowercase https scheme plus an RFC 6125 host and optional fixed port,
  no userinfo, query, fragment, trailing slash, or percent-encoding.
- UrlPath: ASCII beginning with slash, no query, fragment, dot-dot segment, or
  noncanonical percent-encoding.
- ShortText: NFC UTF-8, 0 through 1024 bytes, no NUL.
- ReasonText: NFC UTF-8, 1 through 4096 bytes, no control character except LF.
- Boolean: JSON true or false.

Fields ending in count use Count. Fields ending in ordinal use Ordinal.
Fields formerly typed U64 or ByteCount use U53. Fields ending in bytes use
U53. Fields ending in sha256 use Sha256. Fields ending in generation use
nonzero U53. An explicitly listed narrower integer overrides this rule.

Both schema engines accept 9007199254740991 and reject 9007199254740992 and
18446744073709551615 before JCS serialization. These three boundary vectors
are mandatory for every U53-bearing schema. The two rejections emit
NATIVE_SCHEMA_MISMATCH and retain no output.

### 9.2 Universal ID preimage

Each identity-bearing type has one ID key and one domain in section 13. Its ID
is:

    SHA256(
      UTF8(domain_without_nul) ||
      OCTET(0) ||
      U64BE(length(JCS(object_without_id_key))) ||
      JCS(object_without_id_key)
    )

The length is the exact JCS byte count. The ID key is removed only from the
outer object. Nested objects remain complete, including their verified IDs.
No schema URI, domain, key, array order, null representation, or integer width
is inferred. A hash over a file, an unordered set, or a digest list is not an
object ID.

U64BE is binary framing only. It encodes the locally computed length of a JCS
byte string after that length is proved at most U53 maximum. No JSON field is
typed U64 and no decoder accepts an unsafe JSON integer.

Row arrays also carry ordered_rows_sha256:

    SHA256(
      UTF8(row_array_domain_without_nul) ||
      OCTET(0) ||
      U64BE(length(JCS(rows))) ||
      JCS(rows)
    )

Each row-array domain is the containing object domain followed by
.ordered-rows. The same rule applies to arrays named reviews, gates, entries,
commands, mutations, lanes, sources, and comparisons.

### 9.3 Schema URI rule

For every schema basename in section 22.2, the schema field is exactly:

    origin=https://tetra-lang.org
    path=/schemas/release/
    suffix=the literal schema basename

Origin, path, and suffix concatenate without an inserted byte. The field is a
single string in the JSON object. Schema filename, schema field, object domain,
and canonical instance type must agree.

### 9.4 Common embedded types

ArtifactBindingV1 has exactly:

    kind path bytes sha256 producer producer_sha256 input_set_id
    rust_signature binding_id

kind is EnumToken. path is CanonicalPath. producer is a source-registry
executable_id. producer_sha256 is the opened executable digest.
input_set_id and binding_id are Sha256. rust_signature is the complete
AuthenticationObjectV1 signature row from section 6. The binding has its own
domain.

SourceFileBindingV1 has exactly:

    path kind mode bytes sha256 binding_id

kind is REGULAR_FILE. mode is U16 and exactly 420, the decimal encoding of
0644. The path is RelativePath. Symlinks, hardlink aliases, basename
substitution, and a second path for the same source reject.

ObjectBindingV1 has exactly:

    object_kind schema object_id path bytes sha256 rust_signature binding_id

object_kind is EnumToken. schema is the exact schema URI. object_id, sha256,
and binding_id are Sha256. path is CanonicalPath. rust_signature is the
complete section 6 signature row. The opened file must recompute both sha256
and object_id.

ArchitectureDecisionBindingV1 has exactly:

    path bytes sha256 decision_id status authority binding_id

path is exactly:

    .workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/
    P330-native-toolchain-capsule-v3-final-repair.md

The two physically wrapped path lines concatenate without an inserted byte.
bytes and sha256 bind its complete current bytes. decision_id is
TD-010F-A8-PRODUCT-CAPSULE-V3. status is exactly
DECIDED_PROPOSAL_PENDING_TARGETED_NONAUTHOR_RECHECKS. authority is exactly
the decision-authority line in this record. binding_id uses domain
tetra.release.architecture-decision-binding.v1 and the section 9.2 preimage.
No ObjectBindingV1, basename, generated rendering, or copied digest may
substitute for this type.

FdMapRowV1 has exactly:

    fd direction object_kind object_id required_seals access_mode row_id

fd is U16 from 0 through 1023. direction is one of READ, WRITE, or READ_WRITE.
required_seals is an ordered array of unique EnumToken values. access_mode is
READ_ONLY, WRITE_ONLY, or READ_WRITE. Rows sort by fd.

EnvironmentRowV1 has exactly:

    ordinal name value row_id

name is 1 through 64 ASCII uppercase letters, digits, or underscores. value is
ShortText. Names are unique and rows sort by raw name bytes.

SourceDigestRowV1 has exactly:

    ordinal role path bytes sha256 object_id row_id

role is EnumToken. path is CanonicalPath. object_id is the contained
artifact's recomputed ID or its exact content SHA-256 when the artifact has no
independent ID.

SourceDigestSetV1 has exactly:

    schema decision_id rust_signature row_count rows ordered_rows_sha256 set_id

row_count equals the rows array cardinality. Rows sort by role and then path,
both by raw UTF-8 bytes. Duplicate role/path pairs reject. The maximum is
65535. rust_signature is the complete section 6 signature row.

Every field named source_digest_set embeds a complete SourceDigestSetV1.
It is never a raw ID or ObjectBindingV1. Every field named rust_signature
embeds the same complete AuthenticationObjectV1 row. This makes its bytes and
digest part of every containing JCS preimage.

LimitProfileV1 has exactly:

    schema profile_kind cpu_max wall_seconds rss_bytes fd_max pids_max
    output_bytes log_bytes instruction_cap jobs swap_bytes limits_id

cpu_max, fd_max, pids_max, and jobs are U32. wall_seconds, rss_bytes,
output_bytes, log_bytes, instruction_cap, and swap_bytes are U53.
profile_kind is EnumToken.

NonclaimSetV1 has exactly:

    schema claim_count claims ordered_claims_sha256 nonclaim_set_id

claims is a raw UTF-8 sorted unique array drawn only from:

    NO_SOURCE_CAPTURE
    NO_COMPILER_BUILD
    NO_BYTE_EQUALITY
    NO_HOST_QUALIFICATION
    NO_PRODUCT_QUALIFICATION
    NO_MATERIALIZATION_PROOF
    NO_PACKAGE_OR_BENCHMARK_CURRENCY
    NO_HUMAN_APPROVAL
    NO_PRIVATE_KEY_ACCESS
    NO_RC_OR_FINAL_AUTHORITY
    NO_EXTERNAL_PUBLICATION

claim_count equals array cardinality and is 1 through 11.

FailureReceiptV1 has exactly:

    schema decision_id producer producer_sha256 command_row_id attempt_id
    failure_class exit_status input_set_id diagnostic_bytes
    diagnostic_sha256 publication_state limits nonclaims receipt_id

exit_status is U8 from 1 through 255. diagnostic_bytes is at most 65536.
publication_state is exactly NO_PUBLICATION. attempt_id, input_set_id, and
receipt_id are Sha256. A failure receipt is never an input to an accepting ID.

ValidationReportV1 has exactly:

    schema validator validator_sha256 subject subject_id input_set_id
    check_count checks mismatch_count result failure limits nonclaims report_id

checks is an ordered array of ValidationCheckRowV1. mismatch_count is Count.
result is PASS or FAIL. failure is Nullable FailureReceiptV1: null only on
PASS, nonnull only on FAIL.

ValidationCheckRowV1 has exactly:

    ordinal check_kind left_binding right_binding expected actual result row_id

left_binding and right_binding are Nullable ObjectBindingV1. expected and
actual are ShortText. result is PASS or FAIL.

## 10. Closed capture and Rust metadata ABIs

### 10.1 NativeBootstrapSourceLockV2

NativeBootstrapSourceLockV2 has exactly:

    schema schema_version decision_id generation row_count rows
    ordered_rows_sha256 historical_row_count historical_rows
    historical_rows_sha256 limits nonclaims lock_id

schema_version is exactly 2. generation is nonzero. row_count and
historical_row_count equal their arrays. Active rows use the section 7 order
and insert SL-RUST-1_97_1 immediately after SL-RUST-1_96_0.
historical_rows contains exactly the beta then nightly.

Each SourceLockRowV2 has exactly:

    ordinal source_id kind project version filename initial_origin
    initial_path redirect_count redirects terminal_host terminal_path
    expected_size sha256 authentication_mode authentication_object_count
    authentication_objects index_origin index_path selected_row_size
    selected_row_sha256 vcs_repository vcs_ref tag_object peeled_commit tree
    verification_level direct_consumer_count direct_consumers
    invalidation_descendant_count invalidation_descendants row_id

selected_row_size and selected_row_sha256 are Nullable. index_origin and
index_path are empty strings only when no index exists. tag_object,
peeled_commit, and tree are either all exact GitSha1 strings or all empty
strings when the row has no VCS binding. Null is not used for string absence.

redirects is an ordered array of RedirectRowV1 values.
RedirectRowV1 has exactly:

    ordinal status source_host destination_host destination_path row_id

status is one of 301, 302, 303, 307, or 308. redirect_count equals the array
cardinality and is 0 through 3.

Each AuthenticationObjectV1 has exactly:

    ordinal object_id kind origin path bytes sha256 authority_role
    signer_fingerprint verification_profile row_id

signer_fingerprint is empty only when the selected authentication mode has no
signer. verification_profile is EnumToken. The Rust 1.97.1 row contains the
five objects from section 6 in the exact order manifest, signature, key,
source archive, and sidecar.

verification_level is exactly one of:

    UPSTREAM_IDENTITY_VERIFIED
    AUDIT_BYTES_VERIFIED
    V1_000A_AUTHENTICATED

Only V1_000A_AUTHENTICATED may feed a host qualification or product lane.
direct_consumers for SL-RUST-1_97_1 is exactly V1-000B then V1-000.

### 10.2 NativeBootstrapCaptureReceiptV1

NativeBootstrapCaptureReceiptV1 has exactly:

    schema decision_id site generation recipe command_registry
    source_row_count source_rows transport_row_count transport_rows cas_root
    rust_signature source_digest_set result failure limits nonclaims receipt_id

site is HOST_I or HOST_A. source_rows is the complete ordered array of
CaptureSourceRowV1 and has the same cardinality and source_id order as the
recipe. transport_rows has exactly one row per connection attempt in attempt
order and at most 16384 rows.

CaptureSourceRowV1 has exactly:

    ordinal source_lock_row object_binding authentication_result
    extraction_manifest verification_level row_id

source_lock_row and object_binding are ObjectBindingV1.
authentication_result is PASS. extraction_manifest is Nullable
ObjectBindingV1 and is nonnull for every archive. verification_level is
V1_000A_AUTHENTICATED.

TransportObservationRowV1 has exactly:

    ordinal source_id attempt dns_name cname_count cnames answer_count answers
    selected_address peer_address tls_version tls_peer_spki_sha256
    http_status redirect_ordinal received_bytes received_sha256 row_id

attempt and redirect_ordinal are U16. cnames and answers are raw-byte sorted
arrays of 1 through 64 canonical DNS names or global-unicast address strings.
selected_address equals peer_address and is a member of answers. tls_version
is TLS1_3. received_bytes and received_sha256 bind the response body.

cas_root is ObjectBindingV1. rust_signature is the complete
AuthenticationObjectV1 row from section 6. result is PASS or FAIL. failure is
null only on PASS and a FailureReceiptV1 only on FAIL.

### 10.3 RustExtractedTreeManifestV1

RustExtractedTreeManifestV1 has exactly:

    schema source_row archive_binding root_name archive_profile entry_count
    directory_count regular_count symlink_count hardlink_group_count
    expanded_bytes rows ordered_rows_sha256 stage0_row limits nonclaims
    source_tree_id

root_name is rustc-1.97.1-src. archive_profile is LARGE_SOURCE_V1.
entry_count equals rows cardinality and the four type counters sum to it.
stage0_row is the complete TreeEntryRowV1 for src/stage0.

TreeEntryRowV1 has exactly:

    ordinal path type mode bytes sha256 link_target hardlink_group row_id

type is DIRECTORY, REGULAR, SYMLINK, or HARDLINK. Rows sort by raw UTF-8 path.
mode is U16. For REGULAR, sha256 is Sha256 and link fields are null. For
DIRECTORY, bytes is zero and all three trailing identity fields are null. For
SYMLINK, bytes is zero, sha256 and hardlink_group are null, and link_target is
a relative in-root RelativePath. For HARDLINK, bytes is zero, sha256 and
link_target are null, and hardlink_group is a nonzero U32 naming an earlier
regular-file identity.

The two source-disjoint archive parsers must reproduce every row, counter,
ordered_rows_sha256, and source_tree_id. A shared parser, sampled comparison,
or digest-only comparison is not independent replay.

### 10.4 RustStage0BindingV1

RustStage0BindingV1 has exactly:

    schema source_tree stage0_path stage0_bytes stage0_sha256 compiler_version
    compiler_commit compiler_date compiler_manifest_sha256
    predecessor_source_id predecessor_source_sha256
    required_predecessor_kind limits nonclaims binding_id

All identity fields equal section 6. required_predecessor_kind is exactly:

    SOURCE_BUILT_SAME_CELL_RUST_1_96_0

The object binds a requirement, not a compiler artifact. The build receipt
separately embeds compiler and Cargo ArtifactBindingV1 values from that cell.

### 10.5 RustVendoredClosureV1

RustVendoredClosureV1 has exactly:

    schema source_id vendor_root package_count packages build_script_count
    build_scripts checksum_count checksums patch_count patches
    forbidden_lookup_count forbidden_lookups limits nonclaims closure_id

packages sort by raw package name, version, and source bytes. build_scripts
sort by package ordinal and relative path. checksums sort by package ordinal
and file path. patches use the patch-set order. forbidden_lookups use raw
UTF-8 token order. All count fields equal their arrays.

VendorPackageRowV1 has exactly:

    ordinal name version source cargo_lock_sha256 directory_manifest_id
    feature_count features dependency_count dependencies row_id

features and dependencies are raw-byte sorted unique arrays. source is exactly
VENDORED_LOCAL. A package count above the extracted-tree row count rejects.

BuildScriptRowV1 has exactly:

    ordinal package_ordinal path bytes sha256 declared_inputs
    declared_outputs command_row_id row_id

declared_inputs and declared_outputs are ordered ObjectBindingV1 arrays.

VendorChecksumRowV1 has exactly:

    ordinal package_ordinal path bytes sha256 cargo_checksum row_id

cargo_checksum equals sha256. No network, registry, Git, user config, or
ambient CARGO_HOME lookup is legal.

ForbiddenLookupRowV1 has exactly:

    ordinal lookup_kind token expected_errno row_id

expected_errno is EACCES or ENOENT as fixed by the recipe.

### 10.6 NativeBootstrapPatchSetV1

NativeBootstrapPatchSetV1 has exactly:

    schema decision_id patch_count patches ordered_rows_sha256 limits
    nonclaims patch_set_id

patch_count is exactly 3. PatchRowV1 has exactly:

    ordinal path target_stage bytes sha256 semantic_contract
    positive_test_count positive_tests negative_test_count negative_tests row_id

The exact rows, in order, are:

1. tools/native-bootstrap/patches/rust/0001-hermetic-vendor-only.patch
2. tools/native-bootstrap/patches/rust/0002-reproducible-bootstrap-paths.patch
3. tools/native-bootstrap/patches/rust/0003-causal-stage0-only.patch

The contracts are, in the same order:

1. reject every dist, Cargo, Git, LLVM, and network acquisition and accept
   only the sealed vendored closure;
2. remap every source and build path, sort object and archive generation, and
   remove wall clock, hostname, random, locale, and host-path influence; and
3. remove binary-stage0 acquisition and accept only sealed compiler and Cargo
   fds from the immediately preceding source-built stage.

positive_tests and negative_tests are raw-byte sorted unique test IDs with
cardinality 1 through 64. Future bytes and digests are observed from the
reviewed regular files and must be nonzero before G0 can pass.

### 10.7 RustBootstrapMetadataReceiptV1

RustBootstrapMetadataReceiptV1 has exactly:

    schema decision_id site source_row source_tree tree_replay stage0_binding
    vendored_closure patch_set source_digest_set result failure limits
    nonclaims receipt_id

site is HOST_I or HOST_A. The six embedded binding values are complete
ObjectBindingV1 values, not copied IDs. result and failure use the same closed
union as the capture receipt. The metadata producer aggregates and replays. It
does not fetch, extract, build, or copy an unchecked field.

## 11. Closed build, equality, and qualification ABIs

### 11.1 RustCompilerRepairCorpusV1

RustCompilerRepairCorpusV1 has exactly:

    schema source_tree repair_commit_set llvm_gitlink file_binding_count
    file_bindings test_row_count test_rows expected_output_set limits
    nonclaims corpus_id

file_binding_count and test_row_count are exactly 5. Both arrays are in
ordinal order. Each file binding is SourceDigestRowV1.

RepairTestRowV1 has exactly:

    ordinal kind source_binding producer command_row_id argv environment
    expected_exit expected_stdout expected_stderr semantic_assertion_count
    semantic_assertions consumer_count consumers row_id

expected_exit is exactly 0. expected_stdout and expected_stderr are
ObjectBindingV1 values for exact bounded byte strings. semantic_assertions
and consumers are ordered unique arrays.

The repair Git-object corroboration is:

    release_commit=8bab26f4f68e0e26f0bb7960be334d5b520ea452
    stable_backport_head=9b8be8a0dc11bdbcad507329f1b3f24613824e17
    regression_test_commit=eabe5e433d90c301e0c7bbfa701582e498a9ea0b
    rust_ir_revert_commit=e641feae5ee2a3c393d78546fc056c60c9e623fa
    llvm_gitlink_update_commit=979b2d35681d832e25e09ae839be320755d9cf42
    llvm_prior_commit=08c84e69a84d95936296dfcab0e38b34100725d5
    llvm_repair_commit=1b143aeddeef5a56c2415bd63c50064e3fd0d3fc
    llvm_terminal_commit=dcc3606807c989700e0ac1cac18c31741bcd40d9
    llvm_terminal_tree=ba012c943433d0b2d6c430dc6f348ea98cbfb1b5

The five source bindings are:

| Ordinal | Bytes | SHA-256 prefix |
| ---: | ---: | --- |
| 0 | 1216248 | 80a06b5396702d0c2f1ac111e1ba4ee2 |
| 1 | 747 | 53b16339c1bb1a773939d9e3f32f1854 |
| 2 | 932 | 2f3cb30ec6a69180a58749e8175a90e2 |
| 3 | 10532 | 56371dfb9c720318ef901ac7a7cc165f |
| 4 | 87560 | 65132e18fd411d4b5aaa0e7db1711549 |

Their paths, in the same order, are:

    src/llvm-project/llvm/lib/CodeGen/SelectionDAG/DAGCombiner.cpp
    src/llvm-project/llvm/test/CodeGen/X86/select-of-load-poison.ll
    tests/ui/codegen/dont-miscompile-enums.rs
    tests/codegen-llvm/function-arguments.rs
    compiler/rustc_abi/src/lib.rs

Their complete SHA-256 values, in the same order, are:

    80a06b5396702d0c2f1ac111e1ba4ee2bf431684b19babc36f9c7aa6be6be4d5
    53b16339c1bb1a773939d9e3f32f1854a57ff5e8d71e537b557a358ea190aa2e
    2f3cb30ec6a69180a58749e8175a90e25925553d95c4e5b08ec07b4710589bf5
    56371dfb9c720318ef901ac7a7cc165f5e68bd1592c2fb36845f943fe14a7a52
    65132e18fd411d4b5aaa0e7db1711549f74612d2ef6006a4662981f1f219dbc0

Rows 0 and 4 are parsed structurally. Row 1 executes the embedded LLVM RUN
pipeline with cell-built llc and FileCheck. Row 2 is compiled and run under
both stages with:

    -Copt-level=3
    -Ccodegen-units=1
    -Cdebuginfo=0
    -Cpanic=abort
    -Ctarget-cpu=x86-64-v2
    --edition=2024

It exits zero, writes exactly None followed by LF, and writes no stderr. The
stdout is 5 bytes with SHA-256
af5d8a21858f42808c9bcc17012b77bcc2fd6ab3b071dbd4a05f13f410470541.
Row 3 must contain the first scalar range exactly [0,3). Row 4 must exclude
only the exact one-byte 0 through 1 bool-like range.

### 11.2 RustRepairInclusionReceiptV1

RustRepairInclusionReceiptV1 has exactly:

    schema rust_source rust_commit repair_commit_set llvm_gitlink llvm_tree
    file_bindings rust_ir_invariant regression_corpus llvm_results
    stage2_results stage3_results cross_stage_equality cell_id limits
    nonclaims receipt_id

All nested values are complete ObjectBindingV1 or ordered result rows.
cell_id is one of the eight matrix IDs. All five corpus rows and the linked
LLVM closure pass in the same cell.

RepairResultRowV1 has exactly:

    ordinal test_row_id stage tool_binding exit_status stdout stderr
    semantic_result result row_id

stage is SOURCE, LLVM, STAGE2, or STAGE3. result is PASS. The complete receipt
has exactly seven atomic execution rows per cell: two source assertions, one
LLVM run, and two compiler tests under both stages.

### 11.3 NativeBootstrapPhasePMatrixV3

NativeBootstrapPhasePMatrixV3 has exactly:

    schema decision_id row_count rows ordered_rows_sha256 limits nonclaims
    matrix_id

row_count is exactly 8. MatrixRowV3 has exactly:

    ordinal cell_id lineage host ancestry_backend backing_run backing_root
    host_profile generation row_id

The rows are:

| Ordinal | Cell ID | Lineage | Host | Backend | Run |
| ---: | --- | --- | --- | --- | ---: |
| 0 | P3-A-I-1 | A | HOST_I | QEMU | 1 |
| 1 | P3-A-I-2 | A | HOST_I | QEMU | 2 |
| 2 | P3-B-I-1 | B | HOST_I | QEMU | 1 |
| 3 | P3-B-I-2 | B | HOST_I | QEMU | 2 |
| 4 | P3-A-A-1 | A | HOST_A | BOCHS | 1 |
| 5 | P3-A-A-2 | A | HOST_A | BOCHS | 2 |
| 6 | P3-B-A-1 | B | HOST_A | BOCHS | 1 |
| 7 | P3-B-A-2 | B | HOST_A | BOCHS | 2 |

backing_root is a unique ObjectBindingV1. host_profile binds the accepted
V1-000H host profile. generation is nonzero. Backend names convergence
ancestry; phase P executes on the measured physical host.

### 11.4 NativeBootstrapRecipeV2

NativeBootstrapRecipeV2 has exactly:

    schema decision_id source_rows patch_set deterministic_environment
    phase_c phase_p rust_chain go_chain command_row_count command_rows
    test_row_count test_rows lane_row_count lane_rows limits nonclaims recipe_id

source_rows is the ordered static recipe, including derived-closure rules.
command_rows sort by ordinal and form a closed acyclic graph.

RecipeCommandRowV2 has exactly:

    ordinal stage executable command_source_row argv environment fd_map
    read_count reads write_count writes instruction_cap wall_seconds
    rss_bytes pids_max output_bytes failure_class row_id

executable names one section 15 registry row or one exact source-built capsule
member. argv is an ordered string array. environment is an ordered
EnvironmentRowV1 array. fd_map is an fd-sorted FdMapRowV1 array. reads and
writes are ordered ObjectBindingV1 arrays. Every count equals its array.

RecipeTestRowV2 has exactly:

    ordinal test_id owner command_row_id input_count inputs expected_exit
    expected_output_count expected_outputs failure_class row_id

RecipeLaneRowV2 has exactly:

    ordinal lane_kind source_member_count source_members output_contract
    direct_consumer_count direct_consumers row_id

The recipe graph permits no shell syntax, PATH lookup, ambient environment,
undeclared read, undeclared write, mutable command order, or row filter.

### 11.5 NativeBootstrapBuildReceiptV2

NativeBootstrapBuildReceiptV2 has exactly:

    schema decision_id cell matrix source_lock recipe environment patch_set
    host_profile lineage_root command_node_count command_nodes edge_count
    edges rust_bootstrap go_bootstrap installed_manifest output_tree tests
    syscall_trace resource_usage failure_class limits nonclaims receipt_id

cell is a complete MatrixRowV3. failure_class is an empty string only on a
successful sealed receipt. It is one closed failure token on a failed
nonpromoting receipt.

CommandDagNodeV2 has exactly:

    ordinal kind binding argv environment read_count reads write_count writes
    exit_status node_id

CommandDagEdgeV2 has exactly:

    ordinal from_node_id to_node_id edge_kind artifact_binding edge_id

edge_kind is READS, EXECUTES, GENERATES, SELECTS, LINKS, VERIFIES, or
CONVERGES_TO. Every declared input is used and every observed read, exec,
write, mmap-exec, object, archive member, response file, and link map has one
edge.

RustBootstrapReceiptV2 has exactly:

    causal_stage_count causal_stages predecessor_compiler predecessor_cargo
    terminal_source source_tree stage0_binding vendored_closure patch_set
    stage1_output stage2_output stage3_output actor_target_output
    repair_receipt result binding_id

causal_stage_count is exactly 9, including mrustc and the eight Rust source
stages. causal_stages is ordered by section 7.4.

GoBootstrapReceiptV2 has exactly:

    causal_stage_count causal_stages maintained_bootstrap final_output
    test_count tests result binding_id

causal_stage_count is exactly 6 and uses section 7.4 order.

ResourceUsageV1 has exactly:

    cpu_seconds wall_seconds peak_rss_bytes fd_peak pids_peak output_bytes
    log_bytes retired_instructions memory_event_count memory_events binding_id

All values are U53 except fd_peak, pids_peak, and memory_event_count, which are
U32. Every memory event counter is zero on success.

### 11.6 NativeBootstrapOutputManifestV2

NativeBootstrapOutputManifestV2 has exactly:

    schema cell capsule_generation entry_count total_bytes entries lane_count
    lane_rows rust_terminal go_terminal python_terminal limits nonclaims
    manifest_id

OutputEntryV2 has exactly:

    ordinal path kind mode bytes sha256 elf_identity link_map causal_command
    lane_membership license_binding row_id

Entries sort by raw normalized path bytes. kind is REGULAR, DIRECTORY, or
SYMLINK. A symlink is relative and remains inside the root. elf_identity,
link_map, causal_command, and license_binding are Nullable ObjectBindingV1.

OutputLaneRowV2 has exactly:

    ordinal lane_kind entry_count entry_ordinals tree_id relink_contract_id
    row_id

lane_count is exactly 5. entry_ordinals is strictly increasing and every entry
belongs to at least one declared lane.

### 11.7 NativeBootstrapEqualityReceiptV2

NativeBootstrapEqualityReceiptV2 has exactly:

    schema matrix source_digest_set build_receipts stage_equality_count
    stage_equalities
    same_cell_count same_cell_equalities cross_host_count
    cross_host_equalities cross_lineage_count cross_lineage_equalities
    global_equality repair_equalities mismatch_count comparator limits
    nonclaims receipt_id

EqualityRowV2 has exactly:

    ordinal comparison_kind left_binding right_binding parser_a parser_b
    entry_count raw_byte_count mismatch_count result rust_signature row_id

The cardinalities are:

    stage_equality_count=8
    same_cell_count=4
    cross_host_count=2
    cross_lineage_count=2
    global_equality_count=1
    total_equality_rows=17
    mismatch_count=0

global_equality is one EqualityRowV2. parser_a and parser_b are unequal
source bindings. Both parsers reconstruct every manifest row and compare raw
installed files. Digest-only, sampled, shared-parser, normalized-after-build,
or metadata-only comparison rejects.

### 11.8 NativeBootstrapQualificationV2

NativeBootstrapQualificationV2 has exactly:

    schema decision_id source_capture_set host_pair phase_c phase_p
    rust_repair_set go_chain output_equality merkle_reachability
    negative_corpus resource_proof source_digest_set command_registry
    schema_validation_set review_set gate_count gates limits nonclaims
    qualification_id

QualificationGateRowV2 has exactly:

    ordinal gate_kind input_count inputs producer command_row_id result
    failure_class evidence_binding row_id

There are exactly 12 gates in this order:

1. source capture;
2. host pair;
3. phase C;
4. eight-cell phase P;
5. repair corpus;
6. stage equality;
7. global equality;
8. Merkle reachability;
9. negative corpus;
10. resource proof;
11. independent review; and
12. nonclaim replay.

Each gate result is PASS. A failure produces only FailureReceiptV1 and no
qualification object.

### 11.9 NativeBootstrapAcquireV1

NativeBootstrapAcquireV1 has exactly:

    schema decision_id qualification source_lock matrix seed_count seeds
    phase_c_root_count phase_c_roots phase_p_root_count phase_p_roots
    reachable_node_count reachable_nodes reachable_edge_count reachable_edges
    lane_count lanes source_digest_set command_registry result failure limits
    nonclaims acquire_id

seed_count is exactly 2. phase_c_root_count and phase_p_root_count are exactly
8 each. lane_count is exactly 5. All arrays use their matrix or lane order.

AcquireSeedRowV1 has exactly:

    ordinal seed_kind source_binding root_node_id row_id

AcquireReachableNodeV1 has exactly:

    ordinal node_kind node_id artifact_binding first_predecessor_ordinal row_id

AcquireReachableEdgeV1 has exactly:

    ordinal from_ordinal to_ordinal edge_kind artifact_binding row_id

first_predecessor_ordinal is null only for the two seed rows. The verifier
reconstructs the entire graph from both seeds. It does not trust a producer
reachability bit.

### 11.10 NativeBootstrapCapsuleV2

NativeBootstrapCapsuleV2 has exactly:

    schema decision_id source_lock recipe command_registry patch_set host_pair
    phase_c phase_p build_receipts output_manifests equality qualification
    acquire rust_terminal go_terminal python_terminal lane_set installed_tree
    merkle_dag toolchain_lock source_digest_set limits nonclaims capsule_id

source_lock, recipe, command_registry, patch_set, host_pair, phase_c, phase_p,
equality, qualification, acquire, rust_terminal, go_terminal,
python_terminal, lane_set, installed_tree, merkle_dag, and toolchain_lock are
complete ObjectBindingV1 values. build_receipts and output_manifests are
ordered arrays of exactly eight complete ObjectBindingV1 values.
source_digest_set is a complete SourceDigestSetV1.

### 11.11 ToolchainLockV2

ToolchainLockV2 has exactly:

    schema schema_version decision_id capsule_generation capsule source_lock
    qualification lane_count lanes ordered_rows_sha256 limits nonclaims lock_id

schema_version is exactly 2 and lane_count is exactly 5.

ToolchainLaneRowV2 has exactly:

    ordinal lane_kind capsule_generation capsule_member_count capsule_members
    product_materializer_count product_materializers direct_consumer_count
    direct_consumers byte_producer source_input_count source_inputs
    semantic_input_count semantic_inputs argv environment network_policy
    output_count outputs relink_contract invalidation_descendant_count
    invalidation_descendants row_id

The lane order is:

    GO_RELEASE_TOOLS
    TETRA_NATIVE
    LINUX_TRACE_KERNEL_NATIVE
    SURFACE_HOST_NATIVE
    ACTOR_BROKER_NATIVE

Every count equals its array. All arrays have declared order. network_policy is
NO_SOCKET. Rust members bind SL-RUST-1_97_1. Go and Python retain section 7
identities. A V2 capsule reference, old-nightly member, lane reorder, or sixth
lane rejects.

## 12. Closed review, acceptance, and gate ABIs

### 12.1 FullReadReceiptV1

FullReadReceiptV1 has exactly:

    schema subject first_read_bytes first_read_sha256 second_read_bytes
    second_read_sha256 lf_count cr_count mode content_equal reviewer_agent_id
    receipt_id

subject is a complete ArchitectureDecisionBindingV1.
Both byte counts and digests are equal. cr_count is zero. mode is exactly 420.
content_equal is true. reviewer_agent_id is AgentId.

### 12.2 AuthorDisjointnessV1

AuthorDisjointnessV1 has exactly:

    schema subject_id author_agent_id reviewer_count reviewer_agent_ids
    unique_reviewer_count intersection_count result disjointness_id

reviewer_agent_ids sort by raw UTF-8 bytes and contain no duplicate.
reviewer_count equals unique_reviewer_count. intersection_count is exactly
zero and result is PASS. author_agent_id must equal the decision-header author
field byte-for-byte. No second author field or alias exists.

### 12.3 A8ProductReviewSubjectV1

A8ProductReviewSubjectV1 has exactly:

    subject_kind architecture production source_digest_set limits nonclaims
    review_subject_id

subject_kind is ARCHITECTURE or PRODUCTION. architecture and production are
Nullable closed arms.

ArchitectureReviewSubjectArmV1 has exactly:

    decision schema_validation_set static_source_set command_registry
    mutation_registry

decision is a complete ArchitectureDecisionBindingV1. schema_validation_set,
command_registry, and mutation_registry are complete ObjectBindingV1 values.
static_source_set and the outer
source_digest_set are complete SourceDigestSetV1 values with byte-equal JCS
and equal set_id.

ProductionReviewSubjectArmV1 has exactly:

    architecture_review_subject_id qualification acquire equality

architecture_review_subject_id is Sha256. qualification, acquire, and
equality are complete ObjectBindingV1 values. Opening those three objects must
yield byte-equal embedded source_digest_set values equal to the subject's
complete source_digest_set.

The exact union is:

    ARCHITECTURE:
      architecture=nonnull ArchitectureReviewSubjectArmV1
      production=null
    PRODUCTION:
      architecture=null
      production=nonnull ProductionReviewSubjectArmV1

The production arm's architecture_review_subject_id equals the
review_subject_id embedded in the accepted architecture review set. Neither
arm contains a review set, acceptance receipt, accepted binding, claim,
generation pointer, or current pointer.

The acceptance dependency DAG order is exactly:

    decision, schemas, static sources, command registry, mutation registry
    -> ARCHITECTURE review subject
    -> architecture review set
    -> qualification, acquire, equality
    -> PRODUCTION review subject
    -> production review set
    -> AcceptedA8ProductBindingV3
    -> A8ProductAcceptanceReceiptV1
    -> claim
    -> immutable pointer
    -> current pointer

Every arrow is identity-bearing. Repeated review_subject_id and
source_digest_set values compare by exact JCS bytes and recomputed ID before a
downstream ID is accepted.

The mandatory G0 schema vector REVIEW-SUBJECT-CYCLE-1 replaces a
review_subject with an AcceptedA8ProductBindingV3 object. Both validators
reject before ID acceptance with NATIVE_SCHEMA_MISMATCH, record one forbidden
final-binding-to-review-subject dependency edge, and publish nothing. This is
a field/type schema vector, not an additional execution row in the fixed
83-row NativeMutationRegistryV1.

### 12.4 A8ProductReviewSetV1

A8ProductReviewSetV1 has exactly:

    schema review_kind review_subject review_subject_id source_digest_set
    reviewer_count reviews author_disjointness mutation_set limits nonclaims
    review_set_id

review_kind is ARCHITECTURE or PRODUCTION. reviewer_count is exactly 2.
review_subject is a complete A8ProductReviewSubjectV1.
review_subject_id equals its recomputed ID. review_kind equals its
subject_kind. The review-set and subject source_digest_set values are
byte-equal. reviews sort by reviewer_agent_id raw bytes.

A8ProductReviewV1 has exactly:

    reviewer_agent_id review_subject_id source_digest_set_id
    full_read_receipt schema_validation_report command_registry_report
    mutation_receipt_set finding_count findings residual_nonclaim_count
    residual_nonclaims verdict review_id

verdict is ACCEPT or REJECT. An accepting review has finding_count zero and an
empty findings array. A rejecting review has 1 through 256 FindingRowV1
values. Every embedded receipt and report is a complete ObjectBindingV1.
Every review_subject_id equals the containing review set's value.

ResidualReviewNonclaimV1 has exactly:

    ordinal severity code evidence disposition

severity is P2 or P3. code is EnumToken. evidence and disposition are
ReasonText. residual_nonclaims is ordinal ordered, has at most 256 rows, and
its count equals residual_nonclaim_count. An ACCEPT review encodes every
residual P2 or P3 only here. It cannot encode a P0 or P1 residual. A P0 or P1
uses findings and forces verdict REJECT.

FindingRowV1 has exactly:

    ordinal finding_id severity evidence violated_invariant failure_path
    minimum_repair invalidated_consumer_count invalidated_consumers
    exact_recheck row_id

severity is P0, P1, P2, or P3. An accepting review may report P2 or P3 only in
its residual_nonclaims object, not in findings.

### 12.5 MutationReceiptSetV1

MutationReceiptSetV1 has exactly:

    schema registry validator_a validator_b execution_count receipts
    disagreement_count publication_count result receipt_set_id

execution_count is exactly 166: 83 registry executions by validator A followed
by the same 83 in registry order by validator B. receipts is an array of 166
MutationReceiptV1 values. disagreement_count and publication_count are zero.
result is PASS.

MutationReceiptV1 has exactly:

    schema mutation_id validator validator_sha256 producer producer_sha256
    transformed_input_sha256 exit_status observed_failure expected_failure
    failure_receipt publication_state result receipt_id

exit_status is nonzero. observed_failure equals expected_failure.
publication_state is NO_PUBLICATION. result is PASS only when the exact
expected rejection occurred.

### 12.6 A8ProductAcceptanceReceiptV1

A8ProductAcceptanceReceiptV1 has exactly:

    schema gate_kind candidate architecture_review_set production_review_set
    author_disjointness publisher publisher_sha256 command_row_id
    source_digest_set publication_generation claim pointer limits nonclaims
    receipt_id

gate_kind is A8-PRODUCT. The two review sets each contain two ACCEPT verdicts,
bind their exact subject and the same source digest set, and pass author
disjointness. The production subject binds the accepted architecture subject.
publisher and publisher_sha256 equal the opened section 15 binary binding.

candidate is a complete ObjectBindingV1 for AcceptedA8ProductBindingV3. The
opened architecture and production review sets match the candidate's four
review subject and review set IDs. claim and pointer are ClaimTargetV1 and
PointerTargetV1. The receipt is absent from the candidate and therefore does
not create a reverse identity edge.

### 12.7 AcceptedA8ProductBindingV3

AcceptedA8ProductBindingV3 has exactly:

    schema gate_kind decision architecture source_lock recipe command_registry
    phase_p_matrix source_capture_set host_pair qualification capsule
    output_manifest toolchain_lock five_lane_set rust_terminal go_terminal
    python_terminal source_digest_set architecture_review_set
    production_review_set architecture_review_subject_id
    production_review_subject_id architecture_review_set_id
    production_review_set_id author_disjointness mutation_receipt_set
    limits nonclaims binding_id

gate_kind is A8-PRODUCT. Every nested artifact reference except five_lane_set,
the three terminal fields, and source_digest_set is a complete
ObjectBindingV1. The four review subject and review set ID fields are Sha256.
five_lane_set is an
ordered array of exactly five ToolchainLaneRowV2 values in section 11 order.
rust_terminal, go_terminal, and python_terminal are complete SourceLockRowV2
values. rust_terminal embeds the complete signature object.
source_digest_set is a complete SourceDigestSetV1.

The two review-set fields are complete ObjectBindingV1 values. Their opened
review_set_id values equal architecture_review_set_id and
production_review_set_id. Their embedded review_subject_id values equal
architecture_review_subject_id and production_review_subject_id. The opened
production subject embeds architecture_review_subject_id. No review subject
or review set embeds this binding, its acceptance receipt, claim, or pointer.

### 12.8 A8TechnicalGateRecordV2

A8TechnicalGateRecordV2 has exactly:

    schema gate_kind authoring_binding product_binding source_digest_set
    limits nonclaims gate_record_id

The union is:

    A8-AUTHORING:
      authoring_binding=nonnull ObjectBindingV1
      product_binding=null
    A8-PRODUCT:
      authoring_binding=null
      product_binding=nonnull ObjectBindingV1

No numeric ID, common digest, executable overlap, or shared A8 label aliases
the variants. The Python verifier may consume only the authoring arm. Product
publication may consume only the product arm.

## 13. Exact identity, schema-owner, and domain registry

Exactly 90 identity-bearing layouts exist. This registry is exhaustive.
Each numbered row binds one type, one ID key, one domain, one dedicated
schema path, and one schema URI. The field order and closed key set are
the unique `has exactly` layout for that type in this record. Every ID
uses section 9.2. The two physical fragments of each schema path or URI
concatenate without an inserted byte.

0. type=ArtifactBindingV1
   id_key=binding_id
   domain=tetra.release.artifact-binding.v1
   schema_path=
     docs/contracts/release/
     artifact-binding.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     artifact-binding.v1.schema.json
1. type=SourceFileBindingV1
   id_key=binding_id
   domain=tetra.release.source-file-binding.v1
   schema_path=
     docs/contracts/release/
     source-file-binding.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     source-file-binding.v1.schema.json
2. type=ObjectBindingV1
   id_key=binding_id
   domain=tetra.release.object-binding.v1
   schema_path=
     docs/contracts/release/
     object-binding.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     object-binding.v1.schema.json
3. type=ArchitectureDecisionBindingV1
   id_key=binding_id
   domain=tetra.release.architecture-decision-binding.v1
   schema_path=
     docs/contracts/release/
     architecture-decision-binding.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     architecture-decision-binding.v1.schema.json
4. type=FdMapRowV1
   id_key=row_id
   domain=tetra.release.fd-map-row.v1
   schema_path=
     docs/contracts/release/
     fd-map-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     fd-map-row.v1.schema.json
5. type=EnvironmentRowV1
   id_key=row_id
   domain=tetra.release.environment-row.v1
   schema_path=
     docs/contracts/release/
     environment-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     environment-row.v1.schema.json
6. type=SourceDigestRowV1
   id_key=row_id
   domain=tetra.release.source-digest-row.v1
   schema_path=
     docs/contracts/release/
     source-digest-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     source-digest-row.v1.schema.json
7. type=SourceDigestSetV1
   id_key=set_id
   domain=tetra.release.source-digest-set.v1
   schema_path=
     docs/contracts/release/
     source-digest-set.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     source-digest-set.v1.schema.json
8. type=LimitProfileV1
   id_key=limits_id
   domain=tetra.release.limit-profile.v1
   schema_path=
     docs/contracts/release/
     limit-profile.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     limit-profile.v1.schema.json
9. type=NonclaimSetV1
   id_key=nonclaim_set_id
   domain=tetra.release.nonclaim-set.v1
   schema_path=
     docs/contracts/release/
     nonclaim-set.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     nonclaim-set.v1.schema.json
10. type=FailureReceiptV1
   id_key=receipt_id
   domain=tetra.release.failure-receipt.v1
   schema_path=
     docs/contracts/release/
     failure-receipt.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     failure-receipt.v1.schema.json
11. type=ValidationReportV1
   id_key=report_id
   domain=tetra.release.validation-report.v1
   schema_path=
     docs/contracts/release/
     validation-report.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     validation-report.v1.schema.json
12. type=ValidationCheckRowV1
   id_key=row_id
   domain=tetra.release.validation-check-row.v1
   schema_path=
     docs/contracts/release/
     validation-check-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     validation-check-row.v1.schema.json
13. type=NativeBootstrapSourceLockV2
   id_key=lock_id
   domain=tetra.release.native-bootstrap-source-lock.v2
   schema_path=
     docs/contracts/release/
     native-bootstrap-source-lock.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-bootstrap-source-lock.v2.schema.json
14. type=SourceLockRowV2
   id_key=row_id
   domain=tetra.release.native-bootstrap-source-row.v2
   schema_path=
     docs/contracts/release/
     native-bootstrap-source-row.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-bootstrap-source-row.v2.schema.json
15. type=RedirectRowV1
   id_key=row_id
   domain=tetra.release.source-redirect-row.v1
   schema_path=
     docs/contracts/release/
     source-redirect-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     source-redirect-row.v1.schema.json
16. type=AuthenticationObjectV1
   id_key=row_id
   domain=tetra.release.authentication-object.v1
   schema_path=
     docs/contracts/release/
     authentication-object.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     authentication-object.v1.schema.json
17. type=NativeBootstrapCaptureReceiptV1
   id_key=receipt_id
   domain=tetra.release.capture-receipt.v1
   schema_path=
     docs/contracts/release/
     capture-receipt.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     capture-receipt.v1.schema.json
18. type=CaptureSourceRowV1
   id_key=row_id
   domain=tetra.release.capture-source-row.v1
   schema_path=
     docs/contracts/release/
     capture-source-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     capture-source-row.v1.schema.json
19. type=TransportObservationRowV1
   id_key=row_id
   domain=tetra.release.transport-observation-row.v1
   schema_path=
     docs/contracts/release/
     transport-observation-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     transport-observation-row.v1.schema.json
20. type=RustExtractedTreeManifestV1
   id_key=source_tree_id
   domain=tetra.release.rust-extracted-tree.v1
   schema_path=
     docs/contracts/release/
     rust-extracted-tree.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-extracted-tree.v1.schema.json
21. type=TreeEntryRowV1
   id_key=row_id
   domain=tetra.release.rust-tree-entry-row.v1
   schema_path=
     docs/contracts/release/
     rust-tree-entry-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-tree-entry-row.v1.schema.json
22. type=RustStage0BindingV1
   id_key=binding_id
   domain=tetra.release.rust-stage0-binding.v1
   schema_path=
     docs/contracts/release/
     rust-stage0-binding.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-stage0-binding.v1.schema.json
23. type=RustVendoredClosureV1
   id_key=closure_id
   domain=tetra.release.rust-vendored-closure.v1
   schema_path=
     docs/contracts/release/
     rust-vendored-closure.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-vendored-closure.v1.schema.json
24. type=VendorPackageRowV1
   id_key=row_id
   domain=tetra.release.rust-vendor-package-row.v1
   schema_path=
     docs/contracts/release/
     rust-vendor-package-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-vendor-package-row.v1.schema.json
25. type=BuildScriptRowV1
   id_key=row_id
   domain=tetra.release.rust-build-script-row.v1
   schema_path=
     docs/contracts/release/
     rust-build-script-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-build-script-row.v1.schema.json
26. type=VendorChecksumRowV1
   id_key=row_id
   domain=tetra.release.rust-vendor-checksum-row.v1
   schema_path=
     docs/contracts/release/
     rust-vendor-checksum-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-vendor-checksum-row.v1.schema.json
27. type=ForbiddenLookupRowV1
   id_key=row_id
   domain=tetra.release.forbidden-lookup-row.v1
   schema_path=
     docs/contracts/release/
     forbidden-lookup-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     forbidden-lookup-row.v1.schema.json
28. type=NativeBootstrapPatchSetV1
   id_key=patch_set_id
   domain=tetra.release.native-patch-set.v1
   schema_path=
     docs/contracts/release/
     native-patch-set.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-patch-set.v1.schema.json
29. type=PatchRowV1
   id_key=row_id
   domain=tetra.release.native-patch-row.v1
   schema_path=
     docs/contracts/release/
     native-patch-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-patch-row.v1.schema.json
30. type=RustBootstrapMetadataReceiptV1
   id_key=receipt_id
   domain=tetra.release.rust-metadata-receipt.v1
   schema_path=
     docs/contracts/release/
     rust-metadata-receipt.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-metadata-receipt.v1.schema.json
31. type=RustCompilerRepairCorpusV1
   id_key=corpus_id
   domain=tetra.release.rust-repair-corpus.v1
   schema_path=
     docs/contracts/release/
     rust-repair-corpus.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-repair-corpus.v1.schema.json
32. type=RepairTestRowV1
   id_key=row_id
   domain=tetra.release.rust-repair-test-row.v1
   schema_path=
     docs/contracts/release/
     rust-repair-test-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-repair-test-row.v1.schema.json
33. type=RustRepairInclusionReceiptV1
   id_key=receipt_id
   domain=tetra.release.rust-repair-receipt.v1
   schema_path=
     docs/contracts/release/
     rust-repair-receipt.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-repair-receipt.v1.schema.json
34. type=RepairResultRowV1
   id_key=row_id
   domain=tetra.release.rust-repair-result-row.v1
   schema_path=
     docs/contracts/release/
     rust-repair-result-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-repair-result-row.v1.schema.json
35. type=NativeBootstrapPhasePMatrixV3
   id_key=matrix_id
   domain=tetra.release.phase-p-matrix.v3
   schema_path=
     docs/contracts/release/
     phase-p-matrix.v3.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     phase-p-matrix.v3.schema.json
36. type=MatrixRowV3
   id_key=row_id
   domain=tetra.release.phase-p-matrix-row.v3
   schema_path=
     docs/contracts/release/
     phase-p-matrix-row.v3.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     phase-p-matrix-row.v3.schema.json
37. type=NativeBootstrapRecipeV2
   id_key=recipe_id
   domain=tetra.release.native-bootstrap-recipe.v2
   schema_path=
     docs/contracts/release/
     native-bootstrap-recipe.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-bootstrap-recipe.v2.schema.json
38. type=RecipeCommandRowV2
   id_key=row_id
   domain=tetra.release.native-recipe-command-row.v2
   schema_path=
     docs/contracts/release/
     native-recipe-command-row.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-recipe-command-row.v2.schema.json
39. type=RecipeTestRowV2
   id_key=row_id
   domain=tetra.release.native-recipe-test-row.v2
   schema_path=
     docs/contracts/release/
     native-recipe-test-row.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-recipe-test-row.v2.schema.json
40. type=RecipeLaneRowV2
   id_key=row_id
   domain=tetra.release.native-recipe-lane-row.v2
   schema_path=
     docs/contracts/release/
     native-recipe-lane-row.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-recipe-lane-row.v2.schema.json
41. type=NativeBootstrapBuildReceiptV2
   id_key=receipt_id
   domain=tetra.release.native-build-receipt.v2
   schema_path=
     docs/contracts/release/
     native-build-receipt.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-build-receipt.v2.schema.json
42. type=CommandDagNodeV2
   id_key=node_id
   domain=tetra.release.native-command-dag-node.v2
   schema_path=
     docs/contracts/release/
     native-command-dag-node.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-command-dag-node.v2.schema.json
43. type=CommandDagEdgeV2
   id_key=edge_id
   domain=tetra.release.native-command-dag-edge.v2
   schema_path=
     docs/contracts/release/
     native-command-dag-edge.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-command-dag-edge.v2.schema.json
44. type=RustBootstrapReceiptV2
   id_key=binding_id
   domain=tetra.release.rust-bootstrap-binding.v2
   schema_path=
     docs/contracts/release/
     rust-bootstrap-binding.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     rust-bootstrap-binding.v2.schema.json
45. type=GoBootstrapReceiptV2
   id_key=binding_id
   domain=tetra.release.go-bootstrap-binding.v2
   schema_path=
     docs/contracts/release/
     go-bootstrap-binding.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     go-bootstrap-binding.v2.schema.json
46. type=ResourceUsageV1
   id_key=binding_id
   domain=tetra.release.resource-usage.v1
   schema_path=
     docs/contracts/release/
     resource-usage.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     resource-usage.v1.schema.json
47. type=NativeBootstrapOutputManifestV2
   id_key=manifest_id
   domain=tetra.release.output-manifest.v2
   schema_path=
     docs/contracts/release/
     output-manifest.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     output-manifest.v2.schema.json
48. type=OutputEntryV2
   id_key=row_id
   domain=tetra.release.output-entry-row.v2
   schema_path=
     docs/contracts/release/
     output-entry-row.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     output-entry-row.v2.schema.json
49. type=OutputLaneRowV2
   id_key=row_id
   domain=tetra.release.output-lane-row.v2
   schema_path=
     docs/contracts/release/
     output-lane-row.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     output-lane-row.v2.schema.json
50. type=NativeBootstrapEqualityReceiptV2
   id_key=receipt_id
   domain=tetra.release.equality-receipt.v2
   schema_path=
     docs/contracts/release/
     equality-receipt.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     equality-receipt.v2.schema.json
51. type=EqualityRowV2
   id_key=row_id
   domain=tetra.release.equality-row.v2
   schema_path=
     docs/contracts/release/
     equality-row.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     equality-row.v2.schema.json
52. type=NativeBootstrapQualificationV2
   id_key=qualification_id
   domain=tetra.release.qualification.v2
   schema_path=
     docs/contracts/release/
     qualification.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     qualification.v2.schema.json
53. type=QualificationGateRowV2
   id_key=row_id
   domain=tetra.release.qualification-gate-row.v2
   schema_path=
     docs/contracts/release/
     qualification-gate-row.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     qualification-gate-row.v2.schema.json
54. type=NativeBootstrapAcquireV1
   id_key=acquire_id
   domain=tetra.release.native-bootstrap-acquire.v1
   schema_path=
     docs/contracts/release/
     native-bootstrap-acquire.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-bootstrap-acquire.v1.schema.json
55. type=AcquireSeedRowV1
   id_key=row_id
   domain=tetra.release.acquire-seed-row.v1
   schema_path=
     docs/contracts/release/
     acquire-seed-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     acquire-seed-row.v1.schema.json
56. type=AcquireReachableNodeV1
   id_key=row_id
   domain=tetra.release.acquire-node-row.v1
   schema_path=
     docs/contracts/release/
     acquire-node-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     acquire-node-row.v1.schema.json
57. type=AcquireReachableEdgeV1
   id_key=row_id
   domain=tetra.release.acquire-edge-row.v1
   schema_path=
     docs/contracts/release/
     acquire-edge-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     acquire-edge-row.v1.schema.json
58. type=NativeBootstrapCapsuleV2
   id_key=capsule_id
   domain=tetra.release.native-bootstrap-capsule.v2
   schema_path=
     docs/contracts/release/
     native-bootstrap-capsule.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-bootstrap-capsule.v2.schema.json
59. type=ToolchainLockV2
   id_key=lock_id
   domain=tetra.release.toolchain-lock.v2
   schema_path=
     docs/contracts/release/
     toolchain-lock.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     toolchain-lock.v2.schema.json
60. type=ToolchainLaneRowV2
   id_key=row_id
   domain=tetra.release.toolchain-lane-row.v2
   schema_path=
     docs/contracts/release/
     toolchain-lane-row.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     toolchain-lane-row.v2.schema.json
61. type=FullReadReceiptV1
   id_key=receipt_id
   domain=tetra.release.full-read-receipt.v1
   schema_path=
     docs/contracts/release/
     full-read-receipt.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     full-read-receipt.v1.schema.json
62. type=AuthorDisjointnessV1
   id_key=disjointness_id
   domain=tetra.release.author-disjointness.v1
   schema_path=
     docs/contracts/release/
     author-disjointness.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     author-disjointness.v1.schema.json
63. type=A8ProductReviewSubjectV1
   id_key=review_subject_id
   domain=tetra.release.a8-product-review-subject.v1
   schema_path=
     docs/contracts/release/
     a8-product-review-subject.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     a8-product-review-subject.v1.schema.json
64. type=A8ProductReviewSetV1
   id_key=review_set_id
   domain=tetra.release.a8-product-review-set.v1
   schema_path=
     docs/contracts/release/
     a8-product-review-set.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     a8-product-review-set.v1.schema.json
65. type=A8ProductReviewV1
   id_key=review_id
   domain=tetra.release.a8-product-review.v1
   schema_path=
     docs/contracts/release/
     a8-product-review.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     a8-product-review.v1.schema.json
66. type=FindingRowV1
   id_key=row_id
   domain=tetra.release.review-finding-row.v1
   schema_path=
     docs/contracts/release/
     review-finding-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     review-finding-row.v1.schema.json
67. type=MutationReceiptSetV1
   id_key=receipt_set_id
   domain=tetra.release.mutation-receipt-set.v1
   schema_path=
     docs/contracts/release/
     mutation-receipt-set.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     mutation-receipt-set.v1.schema.json
68. type=MutationReceiptV1
   id_key=receipt_id
   domain=tetra.release.mutation-receipt.v1
   schema_path=
     docs/contracts/release/
     mutation-receipt.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     mutation-receipt.v1.schema.json
69. type=A8ProductAcceptanceReceiptV1
   id_key=receipt_id
   domain=tetra.release.acceptance-receipt.v1
   schema_path=
     docs/contracts/release/
     acceptance-receipt.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     acceptance-receipt.v1.schema.json
70. type=AcceptedA8ProductBindingV3
   id_key=binding_id
   domain=tetra.release.accepted-a8-product-binding.v3
   schema_path=
     docs/contracts/release/
     accepted-a8-product-binding.v3.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     accepted-a8-product-binding.v3.schema.json
71. type=A8TechnicalGateRecordV2
   id_key=gate_record_id
   domain=tetra.release.a8-technical-gate-record.v2
   schema_path=
     docs/contracts/release/
     a8-technical-gate-record.v2.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     a8-technical-gate-record.v2.schema.json
72. type=SchemaValidationSetV1
   id_key=set_id
   domain=tetra.release.schema-validation-set.v1
   schema_path=
     docs/contracts/release/
     schema-validation-set.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     schema-validation-set.v1.schema.json
73. type=SchemaVectorRowV1
   id_key=row_id
   domain=tetra.release.schema-vector-row.v1
   schema_path=
     docs/contracts/release/
     schema-vector-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     schema-vector-row.v1.schema.json
74. type=SchemaResultRowV1
   id_key=row_id
   domain=tetra.release.schema-result-row.v1
   schema_path=
     docs/contracts/release/
     schema-result-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     schema-result-row.v1.schema.json
75. type=NativeCommandSourceRegistryV1
   id_key=registry_id
   domain=tetra.release.native-command-source-registry.v1
   schema_path=
     docs/contracts/release/
     native-command-source-registry.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-command-source-registry.v1.schema.json
76. type=NativeCommandSourceRowV1
   id_key=row_id
   domain=tetra.release.native-command-source-row.v1
   schema_path=
     docs/contracts/release/
     native-command-source-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-command-source-row.v1.schema.json
77. type=GoBuildBindingV1
   id_key=binding_id
   domain=tetra.release.go-build-binding.v1
   schema_path=
     docs/contracts/release/
     go-build-binding.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     go-build-binding.v1.schema.json
78. type=PythonInterpreterBindingV1
   id_key=binding_id
   domain=tetra.release.python-interpreter-binding.v1
   schema_path=
     docs/contracts/release/
     python-interpreter-binding.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     python-interpreter-binding.v1.schema.json
79. type=ArgvProfileV1
   id_key=row_id
   domain=tetra.release.argv-profile.v1
   schema_path=
     docs/contracts/release/
     argv-profile.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     argv-profile.v1.schema.json
80. type=ArgvSubstitutionV1
   id_key=row_id
   domain=tetra.release.argv-substitution.v1
   schema_path=
     docs/contracts/release/
     argv-substitution.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     argv-substitution.v1.schema.json
81. type=CommandIoRowV1
   id_key=row_id
   domain=tetra.release.command-io-row.v1
   schema_path=
     docs/contracts/release/
     command-io-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     command-io-row.v1.schema.json
82. type=NativeMutationRegistryV1
   id_key=registry_id
   domain=tetra.release.native-mutation-registry.v1
   schema_path=
     docs/contracts/release/
     native-mutation-registry.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-mutation-registry.v1.schema.json
83. type=NativeMutationRowV1
   id_key=row_id
   domain=tetra.release.native-mutation-row.v1
   schema_path=
     docs/contracts/release/
     native-mutation-row.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     native-mutation-row.v1.schema.json
84. type=LockIdentityV1
   id_key=lock_id
   domain=tetra.release.a8-product-publication-lock.v1
   schema_path=
     docs/contracts/release/
     a8-product-publication-lock.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     a8-product-publication-lock.v1.schema.json
85. type=PointerTargetV1
   id_key=target_id
   domain=tetra.release.a8-product-pointer-target.v1
   schema_path=
     docs/contracts/release/
     a8-product-pointer-target.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     a8-product-pointer-target.v1.schema.json
86. type=PublicationGenerationV1
   id_key=generation_id
   domain=tetra.release.a8-product-publication-generation.v1
   schema_path=
     docs/contracts/release/
     a8-product-publication-generation.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     a8-product-publication-generation.v1.schema.json
87. type=A8ProductPublicationClaimV1
   id_key=claim_id
   domain=tetra.release.a8-product-publication-claim.v1
   schema_path=
     docs/contracts/release/
     a8-product-publication-claim.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     a8-product-publication-claim.v1.schema.json
88. type=A8ProductPublicationPointerV1
   id_key=pointer_id
   domain=tetra.release.a8-product-publication-pointer.v1
   schema_path=
     docs/contracts/release/
     a8-product-publication-pointer.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     a8-product-publication-pointer.v1.schema.json
89. type=A8ProductPublicationTransactionReceiptV1
   id_key=receipt_id
   domain=tetra.release.a8-product-publication-transaction.v1
   schema_path=
     docs/contracts/release/
     a8-product-publication-transaction.v1.schema.json
   schema_uri=
     https://tetra-lang.org/schemas/release/
     a8-product-publication-transaction.v1.schema.json

No schema owns two identity layouts, no identity layout has two schemas,
and no schema basename, domain, ID key, or field order is inferred.
A validator requires both set differences and the pair-map mismatch count
to be zero across the 90 type/schema rows.

The exact nonidentity nested owner map is:

- ArchitectureReviewSubjectArmV1:
  a8-product-review-subject.v1.schema.json;
- ProductionReviewSubjectArmV1:
  a8-product-review-subject.v1.schema.json;
- ResidualReviewNonclaimV1:
  a8-product-review-set.v1.schema.json; and
- ClaimTargetV1:
  a8-product-acceptance-receipt.v1.schema.json;
- CommandSourceRuleV1:
  native-command-source-registry.v1.schema.json;
- CommandExecutableRuleV1:
  native-command-source-registry.v1.schema.json;
- CommandBindingEvidenceV1:
  native-command-source-registry.v1.schema.json;
- PublicationStepRowV1:
  a8-product-publication-transaction.v1.schema.json; and
- TransactionOutcomeV1:
  a8-product-publication-transaction.v1.schema.json.

Those nine types have no schema field and no independent ID. They are
closed `$defs` inside only the named owner and cannot be referenced by
another schema. Any additional identity or nested owner emits
NATIVE_SCHEMA_MISMATCH.

## 14. Schema closure and independent replay

G0 materializes every schema named in section 22.2 and two source-disjoint
schema engines. One engine is the opened digest-bound
validate-native-bootstrap-capsule binary. The other is the opened accepted
A8-AUTHORING Python interpreter plus the digest-bound independent verifier
source where Python independence is specified.

For every type in sections 9 through 13, 15, 19, and 21, both engines must:

1. accept one canonical positive vector;
2. reproduce the same JCS bytes, ordered-array digest, and object ID;
3. reject deletion and addition of every field;
4. reject every wrong scalar type and out-of-range boundary;
5. reject null where null is not explicit;
6. reject duplicate, reordered, omitted, and extra array rows where order or
   cardinality is fixed;
7. reject a nested schema, domain, ID, path, digest, or count mutation;
8. reject repeated references where a complete embedded object is required;
9. reject unrecognized enum values and noncanonical strings; and
10. emit NATIVE_SCHEMA_MISMATCH with no publication on disagreement.

SchemaValidationSetV1 has exactly:

    schema decision_id schema_count schemas vector_count vectors engine_a
    engine_b result_count results disagreement_count limits nonclaims set_id

SchemaVectorRowV1 has exactly:

    ordinal schema_binding vector_kind target_field transform
    expected_result expected_failure row_id

SchemaResultRowV1 has exactly:

    ordinal vector_row_id engine exit_status observed_result
    observed_failure output_sha256 row_id

schema_count equals the complete 90-path section 22.2 schema count.
vector_count equals
the generated field/type/order matrix cardinality. result_count is exactly
twice vector_count. disagreement_count is zero. The matrix is derived from the
closed schema bytes and therefore changes identity when any schema changes.

The constructibility suite requires type_count=90, schema_count=90,
type_minus_schema_count=0, schema_minus_type_count=0,
owner_pair_mismatch_count=0, and duplicate_owner_count=0. Both engines build
ArchitectureDecisionBindingV1 from this exact Markdown path and frozen bytes,
then reproduce identical JCS and binding_id. They also execute the U53 and
signature negative vectors from section 9 and section 6.

These are static expected vectors until both validator sources and all schema
files exist. This record does not claim their runtime execution, PASS
receipts, or observed output digests.

SchemaValidationSetV1 uses ID key set_id and domain
tetra.release.schema-validation-set.v1. SchemaVectorRowV1 uses row_id and
domain tetra.release.schema-vector-row.v1. SchemaResultRowV1 uses row_id and
domain tetra.release.schema-result-row.v1.

## 15. Exhaustive command-to-source registry

### 15.1 Registry ABI

NativeCommandSourceRegistryV1 has exactly:

    schema decision_id row_count rows ordered_rows_sha256
    executable_id_set_sha256 source_path_set_sha256 pair_map_sha256
    g0_producer g0_authority evidence_state evidence_count evidences
    source_digest_set limits nonclaims registry_id

row_count is exactly 14. rows sort by raw UTF-8 executable_id bytes.

NativeCommandSourceRowV1 has exactly:

    ordinal executable_id role binding_union source executable argv cwd
    environment mount_mirror fd_map inputs outputs schema_roles
    failure_classes row_id

ordinal is zero-based and contiguous. executable_id is 1 through 96 lowercase
ASCII letters, digits, hyphens, periods, or underscores. role is PRODUCER,
VALIDATOR, PUBLISHER, or INDEPENDENT_VERIFIER. executable_kind is
GO_EXECUTABLE or PYTHON_SOURCE. source_class is NEW_REPOSITORY_SOURCE.
source_entry is the one literal path in section 15.3.

CommandSourceRuleV1 has exactly:

    source_entry kind mode materialization_state

kind is REGULAR_FILE, mode is 420, and materialization_state is G0_REQUIRED.

CommandExecutableRuleV1 has exactly:

    executable_kind executable_path authority_kind go python

The closed binding_union is GO or PYTHON. GO requires a nonnull Go rule,
python null, and accepted A8-AUTHORING Go-build authority. PYTHON requires a
nonnull Python rule, go null, and accepted A8-AUTHORING interpreter authority.

The future executable_binding evidence is the closed union:

- a Go row embeds GoBuildBindingV1 and has python_binding null; or
- the Python row embeds PythonInterpreterBindingV1 and has go_binding null.

CommandBindingEvidenceV1 has exactly:

    command_row_id source_binding executable_binding build_receipt

It exists only in a G0_BOUND registry. source_binding is SourceFileBindingV1;
the other two fields are complete ObjectBindingV1 values. evidence_state is
STATIC_EXPECTATION with zero evidence in this proposal and G0_BOUND with
exactly fourteen rows in accepted runtime evidence.

g0_producer and g0_authority are complete ObjectBindingV1 values in a
G0_BOUND registry. The producer consumes only the accepted A8-AUTHORING arm.
This proposal fixes that rule but does not claim either future binding.

GoBuildBindingV1 has exactly:

    schema tools_module source_entry package_path closure_count closure
    builder builder_sha256 build_argv build_environment output
    build_receipt binding_id

tools_module is a SourceFileBindingV1 for tools/go.mod. closure is an ordered
array of SourceFileBindingV1 values containing the complete Go, embed, and
module source closure. Rows sort by path. package_path is the source_entry
parent. builder and builder_sha256 bind the exact accepted A8-AUTHORING Go
builder. build_argv and build_environment are closed arrays. output and
build_receipt are complete ObjectBindingV1 values. No source-directory
execution, shell, PATH, ambient module cache, workspace, or network is legal.

PythonInterpreterBindingV1 has exactly:

    schema technical_gate gate_kind authoring_binding product_binding
    role interpreter verifier_source argv environment binding_id

technical_gate is a complete A8TechnicalGateRecordV2. gate_kind is
A8-AUTHORING. authoring_binding is nonnull and product_binding is null. role is
PYTHON_INTERPRETER. interpreter and verifier_source are complete
ObjectBindingV1 values. Ambient Python, shebang lookup, PATH lookup, and the
product union arm reject.

cwd is exactly REPOSITORY_ROOT or EMPTY_SANDBOX_ROOT. Every producer executes
from EMPTY_SANDBOX_ROOT except the two source-manifesting commands whose
descriptor-relative repository input requires REPOSITORY_ROOT:

    manifest-native-bootstrap-patches
    command registry source binding during G0

argv is an ordered array of ArgvProfileV1 values.
ArgvProfileV1 has exactly:

    ordinal profile_id argv substitution_count substitutions row_id

substitutions is an ordered array of ArgvSubstitutionV1 values.
ArgvSubstitutionV1 has exactly:

    ordinal argument_index allowed_value_count allowed_values row_id

Only the HOST_I to HOST_A site substitutions stated below exist. All other
profiles have substitution_count zero.

inputs and outputs are ordered arrays of CommandIoRowV1 values.
CommandIoRowV1 has exactly:

    ordinal name object_kind schema_role fd access owner row_id

fd is Nullable U16. It is null only for a literal canonical path in argv.
access is READ_ONLY or WRITE_NEW. owner is one exact task or command ID.
schema_roles is a raw-byte sorted unique array of exact schema basenames.
failure_classes is a raw-byte sorted unique array drawn only from section 20.

NativeCommandSourceRegistryV1 uses ID key registry_id and domain
tetra.release.native-command-source-registry.v1.
NativeCommandSourceRowV1 uses row_id and domain
tetra.release.native-command-source-row.v1.
GoBuildBindingV1 uses binding_id and domain
tetra.release.go-build-binding.v1.
PythonInterpreterBindingV1 uses binding_id and domain
tetra.release.python-interpreter-binding.v1.
ArgvProfileV1 uses row_id and domain
tetra.release.argv-profile.v1.
ArgvSubstitutionV1 uses row_id and domain
tetra.release.argv-substitution.v1.
CommandIoRowV1 uses row_id and domain
tetra.release.command-io-row.v1.

### 15.2 Command/source pair map

The exhaustive rows, in registry order, are:

0. executable_id: bind-rust-stage0
   source_entry: tools/cmd/bind-rust-stage0/main.go
   role: PRODUCER
   executable_kind: GO_EXECUTABLE
1. executable_id: build-native-bootstrap-capsule
   source_entry: tools/cmd/build-native-bootstrap-capsule/main.go
   role: PRODUCER
   executable_kind: GO_EXECUTABLE
2. executable_id: capture-native-bootstrap-sources
   source_entry: tools/cmd/capture-native-bootstrap-sources/main.go
   role: PRODUCER
   executable_kind: GO_EXECUTABLE
3. executable_id: capture-rust-bootstrap-metadata
   source_entry: tools/cmd/capture-rust-bootstrap-metadata/main.go
   role: PRODUCER
   executable_kind: GO_EXECUTABLE
4. executable_id: derive-rust-source-tree
   source_entry: tools/cmd/derive-rust-source-tree/main.go
   role: PRODUCER
   executable_kind: GO_EXECUTABLE
5. executable_id: derive-rust-vendored-closure
   source_entry: tools/cmd/derive-rust-vendored-closure/main.go
   role: PRODUCER
   executable_kind: GO_EXECUTABLE
6. executable_id: manifest-native-bootstrap-patches
   source_entry: tools/cmd/manifest-native-bootstrap-patches/main.go
   role: PRODUCER
   executable_kind: GO_EXECUTABLE
7. executable_id: publish-a8-product-binding
   source_entry: tools/cmd/publish-a8-product-binding/main.go
   role: PUBLISHER
   executable_kind: GO_EXECUTABLE
8. executable_id: qualify-native-bootstrap-capsule
   source_entry: tools/cmd/qualify-native-bootstrap-capsule/main.go
   role: PRODUCER
   executable_kind: GO_EXECUTABLE
9. executable_id: run-rust-compiler-repair-corpus
   source_entry: tools/cmd/run-rust-compiler-repair-corpus/main.go
   role: PRODUCER
   executable_kind: GO_EXECUTABLE
10. executable_id: validate-a8-product-binding
    source_entry: tools/cmd/validate-a8-product-binding/main.go
    role: VALIDATOR
    executable_kind: GO_EXECUTABLE
11. executable_id: validate-native-bootstrap-capsule
    source_entry: tools/cmd/validate-native-bootstrap-capsule/main.go
    role: VALIDATOR
    executable_kind: GO_EXECUTABLE
12. executable_id: verify-native-bootstrap-acquire
    source_entry: tools/cmd/verify-native-bootstrap-acquire/main.go
    role: INDEPENDENT_VERIFIER
    executable_kind: GO_EXECUTABLE
13. executable_id: verify-rust-source-tree-v1.py
    source_entry: scripts/release/v1_0/verify-rust-source-tree-v1.py
    role: INDEPENDENT_VERIFIER
    executable_kind: PYTHON_SOURCE

There are exactly fourteen executable IDs, fourteen source paths, and fourteen
command/source pairs. Source paths are unique. The current-byte count of those
source paths is zero; that is an explicit future-evidence nonclaim, not an
empty source binding.

The diagnostic compact-JCS array identities are:

    executable_id_array_bytes=445
    executable_id_array_sha256=
      59c396736aff1f4186b47325ed35c74c1cf0231cabc8117b1c919d5bc81345b4
    source_path_array_bytes=700
    source_path_array_sha256=
      10c7d50f455651e27bc8a8ee17e8fd9e8687f4b8cfb3a3472f08e71492fdff5e
    command_source_pair_array_bytes=1592
    command_source_pair_array_sha256=
      5a0ed354b5d22b3731361c4139bcb9cb8bd3d0c3b5c6ee2d8e345ad277bfac54

At G0, validators independently derive the normative executable set from
every command profile in this record and require:

    registry_cardinality=14
    source_path_cardinality=14
    normative_minus_registry_cardinality=0
    registry_minus_normative_cardinality=0
    duplicate_source_path_cardinality=0
    pair_map_mismatch_cardinality=0

Both set equalities and exact ordered pair-map equality are mandatory. Equal
sets with two swapped source paths reject.

### 15.3 Exact command profiles

The executable named in argv element zero is resolved to the opened,
digest-bound binary or interpreter binding. It is never looked up by PATH or
executed from its source directory.

#### bind-rust-stage0

    tools/cmd/bind-rust-stage0
    --source-tree-fd=3
    --tree-manifest-fd=4
    --relative-path=src/stage0
    --expected-bytes=54643
    --expected-sha256-fd=5
    --binding-fd=6
    --receipt-fd=7

Fd 3 is the sealed tree root, fd 4 the tree manifest, fd 5 exactly 64 ASCII
digest bytes with no LF, and fds 6 and 7 new output files. The producer emits
RustStage0BindingV1 and FailureReceiptV1 or a success receipt.

#### build-native-bootstrap-capsule

    tools/cmd/build-native-bootstrap-capsule
    --recipe
    docs/release/v1_0/native-bootstrap-recipe.v2.json
    --source-lock
    docs/release/v1_0/native-bootstrap-source-lock.v2.json
    --matrix
    docs/release/v1_0/native-bootstrap-phase-p-matrix.v3.json
    --patch-root
    tools/native-bootstrap/patches
    --output-root
    reports/v1_0/provenance/native-toolchain-v3/phase-p
    --jobs
    1

There is no cell filter, resume-from-other-cell, compiler override, network,
feature, or version flag.

#### capture-native-bootstrap-sources

HOST_I profile:

    tools/cmd/capture-native-bootstrap-sources
    --recipe
    docs/release/v1_0/native-bootstrap-recipe.v2.json
    --site
    HOST_I
    --cas-root
    reports/v1_0/provenance/native-toolchain-v3/source-intel/cas
    --receipt
    reports/v1_0/provenance/native-toolchain-v3/source-intel/capture.v1.json

HOST_A profile changes only HOST_I to HOST_A and these two paths:

    reports/v1_0/provenance/native-toolchain-v3/source-amd/cas
    reports/v1_0/provenance/native-toolchain-v3/source-amd/capture.v1.json

The profile owns network capture. It receives no repository root, HOME,
credential, proxy, package database, writable source, or ambient compiler.

#### capture-rust-bootstrap-metadata

HOST_I profile:

    tools/cmd/capture-rust-bootstrap-metadata
    --site=HOST_I
    --source-row-fd=3
    --tree-manifest-fd=4
    --tree-replay-fd=5
    --stage0-binding-fd=6
    --vendored-closure-fd=7
    --patch-set-fd=8
    --receipt-fd=9
    --expected-source-id=SL-RUST-1_97_1

HOST_A is the only allowed substitution for HOST_I. Fds 3 through 8 are sealed
read-only bindings. Fd 9 is a new RustBootstrapMetadataReceiptV1.

#### derive-rust-source-tree

    tools/cmd/derive-rust-source-tree
    --source-row-fd=3
    --archive-fd=4
    --output-tree-fd=5
    --manifest-fd=6
    --receipt-fd=7
    --expected-source-id=SL-RUST-1_97_1
    --expected-root=rustc-1.97.1-src
    --archive-profile=LARGE_SOURCE_V1

Fds 3 and 4 are sealed inputs. Fd 5 is an empty retained directory fd. Fds 6
and 7 are new outputs. The command has no network, package database, HOME,
ambient PATH, or writable input.

#### derive-rust-vendored-closure

    tools/cmd/derive-rust-vendored-closure
    --source-tree-fd=3
    --tree-manifest-fd=4
    --cargo-lock-path=Cargo.lock
    --vendor-root=vendor
    --closure-fd=5
    --receipt-fd=6

Fds 3 and 4 are sealed inputs. Fds 5 and 6 are new outputs. Cargo.lock and
vendor are descriptor-relative to fd 3 and cannot escape it.

#### manifest-native-bootstrap-patches

    tools/cmd/manifest-native-bootstrap-patches
    --repository-root-fd=3
    --decision-id=TD-010F-A8-PRODUCT-CAPSULE-V3
    --patch-root=tools/native-bootstrap/patches/rust
    --output-fd=4
    --receipt-fd=5
    --expected-count=3

Fd 3 is the hardened local-root resolver output. The producer reads only the
three literal paths in section 10.6, ignores directory enumeration order, and
rejects any extra file.

#### publish-a8-product-binding

    tools/cmd/publish-a8-product-binding
    --qualification
    reports/v1_0/provenance/native-toolchain-v3/qualification.v2.json
    --architecture-reviews
    reports/v1_0/provenance/native-toolchain-v3/
    architecture-review-set.v1.json
    --production-reviews
    reports/v1_0/provenance/native-toolchain-v3/
    production-review-set.v1.json
    --out
    docs/release/v1_0/accepted-a8-product-binding.v3.json
    --receipt
    reports/v1_0/provenance/native-toolchain-v3/
    acceptance-receipt.v1.json

The two physically wrapped path pairs concatenate without a separator. The
publisher refuses to author, edit, or replace a review set. Section 21 freezes
claim, pointer, lock, staging, generation, and transaction behavior.

The controller executes this exact argv inside an EMPTY_SANDBOX_ROOT private
path mirror. The --out spelling resolves only to the owned staged
binding.v3.json in section 21; it never creates that relative path in the
repository. Qualification and review paths are sealed read-only mirrors.
The receipt spelling resolves to its task-owned report file. Publication root,
staging root, and lock path are the compiled section 21 constants and are not
argv extension points.

#### qualify-native-bootstrap-capsule

    tools/cmd/qualify-native-bootstrap-capsule
    --matrix
    docs/release/v1_0/native-bootstrap-phase-p-matrix.v3.json
    --phase-p-root
    reports/v1_0/provenance/native-toolchain-v3/phase-p
    --negative-root
    reports/v1_0/provenance/native-toolchain-v3/negative
    --out
    reports/v1_0/provenance/native-toolchain-v3/qualification.v2.json

The qualifier writes no accepted binding or publication pointer.

#### run-rust-compiler-repair-corpus

    tools/cmd/run-rust-compiler-repair-corpus
    --cell-receipt-fd=3
    --source-tree-fd=4
    --stage2-rustc-fd=5
    --stage3-rustc-fd=6
    --cell-llvm-bin-root-fd=7
    --corpus-fd=8
    --result-fd=9
    --jobs=1

The two rustc fds execute with execveat and AT_EMPTY_PATH. LLVM tools resolve
only through fd 7 bindings. Every child receives the closed build environment.

#### validate-a8-product-binding

    tools/cmd/validate-a8-product-binding
    --candidate-binding-fd=3
    --qualification-fd=4
    --architecture-review-set-fd=5
    --production-review-set-fd=6
    --source-digest-set-fd=7
    --report-fd=8
    --expected-gate-kind=A8-PRODUCT
    --expected-decision-id=TD-010F-A8-PRODUCT-CAPSULE-V3

Fds 3 through 7 are sealed read-only inputs. Fd 8 is a new
ValidationReportV1. The command publishes nothing.

#### validate-native-bootstrap-capsule

    tools/cmd/validate-native-bootstrap-capsule
    --source-lock-fd=3
    --recipe-fd=4
    --matrix-fd=5
    --patch-set-fd=6
    --capsule-fd=7
    --phase-p-root-fd=8
    --report-fd=9
    --expected-decision-id=TD-010F-A8-PRODUCT-CAPSULE-V3
    --expected-cell-count=8

Fds 3 through 8 are sealed read-only inputs. Fd 9 is a new
ValidationReportV1. The command publishes nothing.

#### verify-native-bootstrap-acquire

    tools/cmd/verify-native-bootstrap-acquire
    --qualification
    reports/v1_0/provenance/native-toolchain-v3/qualification.v2.json
    --phase-p-root
    reports/v1_0/provenance/native-toolchain-v3/phase-p
    --source-lock
    docs/release/v1_0/native-bootstrap-source-lock.v2.json
    --out
    reports/v1_0/provenance/native-toolchain-v3/acquire.v1.json

The verifier independently reconstructs both seeds, eight phase-C roots,
eight phase-P roots, every reachable node and edge, and all five lane rows.

#### verify-rust-source-tree-v1.py

    tetra-a8-authoring-python
    -I
    -S
    /proc/self/fd/4
    --source-row-fd=5
    --archive-fd=6
    --candidate-manifest-fd=7
    --report-fd=8
    --expected-source-id=SL-RUST-1_97_1
    --expected-root=rustc-1.97.1-src
    --archive-profile=LARGE_SOURCE_V1

The controller opens the immutable accepted A8-AUTHORING Python interpreter on
fd 3 and verifier source on fd 4, then uses execveat with AT_EMPTY_PATH for
the interpreter. Fds 5 through 7 are sealed inputs and fd 8 is a new report.
The process has -I, -S, the closed authoring environment, no network, package
database, HOME, writable input, or ambient import path.

### 15.4 Registry failure and freshness

Before any producer executes, both validators derive and compare the complete
normative set, source set, ordered pair map, source bindings, build or
interpreter bindings, cwd, argv, fd maps, I/O, schema roles, and failure sets.

An omitted, extra, duplicate, swapped, alias, symlink, nonregular source,
source-closure drift, builder drift, interpreter drift, ambient execution,
cwd mutation, argv mutation, fd mutation, schema-role mutation, output-owner
mutation, wrong Python gate arm, undeclared I/O, or nonfinal digest emits:

    NATIVE_COMMAND_SOURCE_REGISTRY_MISMATCH

It exits nonzero, emits one FailureReceiptV1, and publishes no source lock,
capsule, qualification, acquire object, accepted binding, claim, or pointer.

### 15.5 Complete normalized command rows

The following fourteen records are the complete static command rows.
`ARGV(id)` means byte-for-byte macro expansion of every argv token printed
under that exact section 15.3 heading; the expanded array, not the macro name,
enters JCS. `ENV` expands exactly to:

    LC_ALL=C LANG=C TZ=UTC HOME=/nonexistent PATH=

Each fd tuple is fd, direction, object, access, and required seals. Each I/O
tuple is name, object kind, schema role, access, and owner. row_id is exactly
the section 9.2 ID over the fully expanded row without row_id. No symbolic
macro occurs in a materialized JSON instance.

#### Normalized row 0: bind-rust-stage0

    ordinal=0 role=PRODUCER binding_union=GO
    source=tools/cmd/bind-rust-stage0/main.go,REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/bind-rust-stage0,A8_AUTHORING_GO_BUILD
    argv=ARGV(bind-rust-stage0) cwd=EMPTY_SANDBOX_ROOT environment=ENV
    mount_mirror=FDS_ONLY_NO_REPOSITORY_NO_NETWORK
    fd_map=3:R:TREE:RO:SEALED;4:R:MANIFEST:RO:SEALED;
      5:R:DIGEST:RO:SEALED;6:W:BINDING:NEW:NONE;7:W:RECEIPT:NEW:NONE
    inputs=SOURCE_TREE,TREE_MANIFEST,EXPECTED_DIGEST
    outputs=RUST_STAGE0_BINDING,FAILURE_OR_SUCCESS_RECEIPT
    schema_roles=rust-stage0-binding.v1,failure-receipt.v1
    failures=NATIVE_SCHEMA_MISMATCH,RUST_STAGE0_MISMATCH
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 1: build-native-bootstrap-capsule

    ordinal=1 role=PRODUCER binding_union=GO
    source=tools/cmd/build-native-bootstrap-capsule/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/build-native-bootstrap-capsule,
      A8_AUTHORING_GO_BUILD
    argv=ARGV(build-native-bootstrap-capsule) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=SEALED_INPUT_PATH_MIRROR_NO_NETWORK
    fd_map=10:R:RECIPE_ROOT:RO:SEALED;11:W:PHASE_P_ROOT:NEW:NONE
    inputs=RECIPE,SOURCE_LOCK,MATRIX,PATCH_ROOT
    outputs=EIGHT_BUILD_RECEIPTS,EIGHT_OUTPUT_MANIFESTS,CAPSULE
    schema_roles=native-build-receipt.v2,output-manifest.v2,
      native-bootstrap-capsule.v2
    failures=NATIVE_BUILD_DAG_MISMATCH,RUST_CAUSAL_BINARY_SEED,
      RUST_CROSS_CELL_MISMATCH,RUST_RESOURCE_LIMIT
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 2: capture-native-bootstrap-sources

    ordinal=2 role=PRODUCER binding_union=GO
    source=tools/cmd/capture-native-bootstrap-sources/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/capture-native-bootstrap-sources,
      A8_AUTHORING_GO_BUILD
    argv=ARGV(capture-native-bootstrap-sources) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=NO_REPOSITORY_CAPTURE_NETWORK_ONLY
    fd_map=3:R:RECIPE:RO:SEALED;4:R:CA_BUNDLE:RO:SEALED;
      6:W:CAS_ROOT:NEW:NONE;7:W:CAPTURE_RECEIPT:NEW:NONE
    inputs=RECIPE,CA_BUNDLE,DEBIAN_KEYRING,OFFICIAL_RESPONSES
    outputs=CAS_OBJECTS,CAPTURE_RECEIPT
    schema_roles=capture-receipt.v1,failure-receipt.v1
    failures=SOURCE_ARTIFACT_SIZE_MISMATCH,
      SOURCE_ARTIFACT_DIGEST_MISMATCH,SOURCE_SIGNATURE_INVALID
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 3: capture-rust-bootstrap-metadata

    ordinal=3 role=PRODUCER binding_union=GO
    source=tools/cmd/capture-rust-bootstrap-metadata/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/capture-rust-bootstrap-metadata,
      A8_AUTHORING_GO_BUILD
    argv=ARGV(capture-rust-bootstrap-metadata) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=FDS_ONLY_NO_REPOSITORY_NO_NETWORK
    fd_map=3:R:SOURCE_ROW:RO:SEALED;4:R:TREE:RO:SEALED;
      5:R:REPLAY:RO:SEALED;6:R:STAGE0:RO:SEALED;
      7:R:VENDOR:RO:SEALED;8:R:PATCH_SET:RO:SEALED;
      9:W:METADATA_RECEIPT:NEW:NONE
    inputs=SOURCE_ROW,TREE,REPLAY,STAGE0,VENDOR,PATCH_SET
    outputs=RUST_METADATA_RECEIPT
    schema_roles=rust-metadata-receipt.v1,failure-receipt.v1
    failures=RUST_TREE_INVALID,RUST_STAGE0_MISMATCH,
      RUST_VENDOR_CLOSURE_MISMATCH,RUST_PATCH_SET_MISMATCH
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 4: derive-rust-source-tree

    ordinal=4 role=PRODUCER binding_union=GO
    source=tools/cmd/derive-rust-source-tree/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/derive-rust-source-tree,A8_AUTHORING_GO_BUILD
    argv=ARGV(derive-rust-source-tree) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=FDS_ONLY_NO_REPOSITORY_NO_NETWORK
    fd_map=3:R:SOURCE_ROW:RO:SEALED;4:R:ARCHIVE:RO:SEALED;
      5:W:TREE_ROOT:NEW:NONE;6:W:TREE_MANIFEST:NEW:NONE;
      7:W:RECEIPT:NEW:NONE
    inputs=SOURCE_ROW,ARCHIVE outputs=TREE_ROOT,TREE_MANIFEST,RECEIPT
    schema_roles=rust-extracted-tree.v1,failure-receipt.v1
    failures=RUST_TREE_INVALID,RUST_TREE_INDEPENDENCE_MISMATCH
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 5: derive-rust-vendored-closure

    ordinal=5 role=PRODUCER binding_union=GO
    source=tools/cmd/derive-rust-vendored-closure/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/derive-rust-vendored-closure,
      A8_AUTHORING_GO_BUILD
    argv=ARGV(derive-rust-vendored-closure) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=FDS_ONLY_NO_REPOSITORY_NO_NETWORK
    fd_map=3:R:TREE:RO:SEALED;4:R:MANIFEST:RO:SEALED;
      5:W:VENDOR_CLOSURE:NEW:NONE;6:W:RECEIPT:NEW:NONE
    inputs=TREE,MANIFEST outputs=VENDOR_CLOSURE,RECEIPT
    schema_roles=rust-vendored-closure.v1,failure-receipt.v1
    failures=RUST_VENDOR_CLOSURE_MISMATCH
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 6: manifest-native-bootstrap-patches

    ordinal=6 role=PRODUCER binding_union=GO
    source=tools/cmd/manifest-native-bootstrap-patches/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/manifest-native-bootstrap-patches,
      A8_AUTHORING_GO_BUILD
    argv=ARGV(manifest-native-bootstrap-patches) cwd=REPOSITORY_ROOT
    environment=ENV mount_mirror=REPOSITORY_READ_ONLY_PATCH_SUBTREE
    fd_map=3:R:REPOSITORY_ROOT:RO:SEALED;4:W:PATCH_SET:NEW:NONE;
      5:W:RECEIPT:NEW:NONE
    inputs=THREE_PATCH_FILES outputs=PATCH_SET,RECEIPT
    schema_roles=native-patch-set.v1,failure-receipt.v1
    failures=RUST_PATCH_SET_MISMATCH,NATIVE_SCHEMA_MISMATCH
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 7: publish-a8-product-binding

    ordinal=7 role=PUBLISHER binding_union=GO
    source=tools/cmd/publish-a8-product-binding/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/publish-a8-product-binding,
      A8_AUTHORING_GO_BUILD
    argv=ARGV(publish-a8-product-binding) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=SEALED_INPUTS_PLUS_ROOT_CAPABILITY
    fd_map=10:RW:PUBLICATION_ROOT:RW:SEALED;
      11:R:QUALIFICATION:RO:SEALED;12:R:ARCH_REVIEWS:RO:SEALED;
      13:R:PROD_REVIEWS:RO:SEALED;14:W:TX_RECEIPT:NEW:NONE
    inputs=CANDIDATE,QUALIFICATION,ARCH_REVIEWS,PROD_REVIEWS,SOURCE_SET
    outputs=GENERATION,CLAIM,POINTER,TRANSACTION_RECEIPT
    schema_roles=accepted-a8-product-binding.v3,
      a8-product-publication-transaction.v1
    failures=A8_PRODUCT_LOCK_TIMEOUT,A8_PRODUCT_LOCK_IDENTITY_MISMATCH,
      A8_PRODUCT_PUBLICATION_CONFLICT,A8_PRODUCT_PUBLICATION_IO_FAILED
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 8: qualify-native-bootstrap-capsule

    ordinal=8 role=PRODUCER binding_union=GO
    source=tools/cmd/qualify-native-bootstrap-capsule/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/qualify-native-bootstrap-capsule,
      A8_AUTHORING_GO_BUILD
    argv=ARGV(qualify-native-bootstrap-capsule) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=SEALED_INPUT_PATH_MIRROR_NO_NETWORK
    fd_map=10:R:PHASE_P_ROOT:RO:SEALED;11:W:QUALIFICATION:NEW:NONE
    inputs=MATRIX,PHASE_P_ROOT,NEGATIVE_ROOT outputs=QUALIFICATION
    schema_roles=qualification.v2,failure-receipt.v1
    failures=RUST_REPAIR_REGRESSION_FAILED,RUST_CROSS_CELL_MISMATCH,
      RUST_RESOURCE_LIMIT
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 9: run-rust-compiler-repair-corpus

    ordinal=9 role=PRODUCER binding_union=GO
    source=tools/cmd/run-rust-compiler-repair-corpus/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/run-rust-compiler-repair-corpus,
      A8_AUTHORING_GO_BUILD
    argv=ARGV(run-rust-compiler-repair-corpus) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=FDS_ONLY_NO_REPOSITORY_NO_NETWORK
    fd_map=3:R:CELL:RO:SEALED;4:R:TREE:RO:SEALED;
      5:R:STAGE2:RO:SEALED;6:R:STAGE3:RO:SEALED;
      7:R:LLVM_ROOT:RO:SEALED;8:R:CORPUS:RO:SEALED;
      9:W:RESULT:NEW:NONE
    inputs=CELL,TREE,STAGE2,STAGE3,LLVM_ROOT,CORPUS outputs=RESULT
    schema_roles=rust-repair-receipt.v1,failure-receipt.v1
    failures=RUST_REPAIR_COMMIT_MISMATCH,RUST_REPAIR_FILE_MISMATCH,
      RUST_REPAIR_INCLUSION_MISSING,RUST_REPAIR_REGRESSION_FAILED
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 10: validate-a8-product-binding

    ordinal=10 role=VALIDATOR binding_union=GO
    source=tools/cmd/validate-a8-product-binding/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/validate-a8-product-binding,
      A8_AUTHORING_GO_BUILD
    argv=ARGV(validate-a8-product-binding) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=FDS_ONLY_NO_REPOSITORY_NO_NETWORK
    fd_map=3:R:CANDIDATE:RO:SEALED;4:R:QUALIFICATION:RO:SEALED;
      5:R:ARCH_REVIEWS:RO:SEALED;6:R:PROD_REVIEWS:RO:SEALED;
      7:R:SOURCE_SET:RO:SEALED;8:W:REPORT:NEW:NONE
    inputs=CANDIDATE,QUALIFICATION,ARCH_REVIEWS,PROD_REVIEWS,SOURCE_SET
    outputs=VALIDATION_REPORT
    schema_roles=validation-report.v1,failure-receipt.v1
    failures=A8_PRODUCT_BINDING_KIND_MISMATCH,
      A8_PRODUCT_BINDING_STALE,A8_PRODUCT_REVIEW_INCOMPLETE
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 11: validate-native-bootstrap-capsule

    ordinal=11 role=VALIDATOR binding_union=GO
    source=tools/cmd/validate-native-bootstrap-capsule/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/validate-native-bootstrap-capsule,
      A8_AUTHORING_GO_BUILD
    argv=ARGV(validate-native-bootstrap-capsule) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=FDS_ONLY_NO_REPOSITORY_NO_NETWORK
    fd_map=3:R:SOURCE_LOCK:RO:SEALED;4:R:RECIPE:RO:SEALED;
      5:R:MATRIX:RO:SEALED;6:R:PATCH_SET:RO:SEALED;
      7:R:CAPSULE:RO:SEALED;8:R:PHASE_P_ROOT:RO:SEALED;
      9:W:REPORT:NEW:NONE
    inputs=SOURCE_LOCK,RECIPE,MATRIX,PATCH_SET,CAPSULE,PHASE_P_ROOT
    outputs=VALIDATION_REPORT
    schema_roles=validation-report.v1,failure-receipt.v1
    failures=NATIVE_SCHEMA_MISMATCH,NATIVE_ID_PREIMAGE_MISMATCH,
      NATIVE_BUILD_DAG_MISMATCH,RUST_SOURCE_LOCK_SUBSTITUTION
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 12: verify-native-bootstrap-acquire

    ordinal=12 role=INDEPENDENT_VERIFIER binding_union=GO
    source=tools/cmd/verify-native-bootstrap-acquire/main.go,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tools/cmd/verify-native-bootstrap-acquire,
      A8_AUTHORING_GO_BUILD
    argv=ARGV(verify-native-bootstrap-acquire) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=SEALED_INPUT_PATH_MIRROR_NO_NETWORK
    fd_map=10:R:PHASE_P_ROOT:RO:SEALED;11:W:ACQUIRE:NEW:NONE
    inputs=QUALIFICATION,PHASE_P_ROOT,SOURCE_LOCK outputs=ACQUIRE
    schema_roles=native-bootstrap-acquire.v1,failure-receipt.v1
    failures=NATIVE_BUILD_DAG_MISMATCH,RUST_CROSS_CELL_MISMATCH,
      TOOLCHAIN_LOCK_V3_MISMATCH
    row_id=ID(section-9.2,expanded-row-without-row_id)

#### Normalized row 13: verify-rust-source-tree-v1.py

    ordinal=13 role=INDEPENDENT_VERIFIER binding_union=PYTHON
    source=scripts/release/v1_0/verify-rust-source-tree-v1.py,
      REGULAR_FILE,420,G0_REQUIRED
    executable=tetra-a8-authoring-python,A8_AUTHORING_PYTHON
    argv=ARGV(verify-rust-source-tree-v1.py) cwd=EMPTY_SANDBOX_ROOT
    environment=ENV mount_mirror=FDS_ONLY_NO_REPOSITORY_NO_NETWORK
    fd_map=3:R:INTERPRETER:RO:SEALED;4:R:VERIFIER:RO:SEALED;
      5:R:SOURCE_ROW:RO:SEALED;6:R:ARCHIVE:RO:SEALED;
      7:R:CANDIDATE_MANIFEST:RO:SEALED;8:W:REPORT:NEW:NONE
    inputs=INTERPRETER,VERIFIER,SOURCE_ROW,ARCHIVE,CANDIDATE_MANIFEST
    outputs=VALIDATION_REPORT
    schema_roles=rust-extracted-tree.v1,validation-report.v1
    failures=RUST_TREE_INVALID,RUST_TREE_INDEPENDENCE_MISMATCH
    row_id=ID(section-9.2,expanded-row-without-row_id)

The normalized ordinal, executable, source, and pair sets are exactly equal to
section 15.2. Both engines must expand all macros, produce identical JCS and
row IDs, and reject one-field drift. This is static constructibility only;
the G0_BOUND evidence array remains absent until the fourteen sources exist.

## 16. Source capture, extraction, and metadata execution

### 16.1 Static fixtures and future evidence

Static architecture fixtures fixed by this record are:

- the exact source identities and authentication rules;
- the two-lineage chain, host classes, matrices, lane order, and limits;
- every closed schema, ID domain, command/source pair, argv, and fd role;
- the three-patch family and five-row repair corpus;
- the 83-execution mutation registry; and
- publication path grammar, schemas, ordering, crash cuts, and conflicts.

Future evidence, which this record does not claim exists, is:

- final bytes and SHA-256 for the fourteen New command sources;
- command executable build receipts and source closures;
- the two authenticated source captures and extracted-tree replays;
- stage0, vendored closure, patch bytes, and metadata receipts;
- two qualified physical hosts and their independent substrate receipts;
- phase C, all eight phase-P cells, tests, traces, and output manifests;
- equality, acquire, qualification, and resource receipts;
- two architecture and two production reviews; and
- one immutable local binding claim and pointer transaction.

Every future artifact's producer, argv, inputs, schema, output, consumer,
failure, and freshness rule is fixed in this record. An absent future artifact
fails its gate; it is never encoded as null, zero, or an invented digest.

### 16.2 Capture ownership and sandbox

V1-000A is one replicated task and alone owns Internet sockets. One worker runs
at HOST_I and one at HOST_A. Each captures every recipe row independently from
its original authority into a disjoint CAS root.

The capture process receives only:

    fd 0: /dev/null
    fd 1: bounded log
    fd 2: bounded log
    fd 3: recipe bytes
    fd 4: frozen CA bundle
    fd 5: opened downloader executable
    fd 6: output CAS root
    fd 7: capture receipt
    fd 8: Debian keyring

It receives no repository mount, source root, HOME directory, proxy value,
.netrc, SSH agent, credential helper, cloud metadata route, token, secret,
package database, or writable source object.

The environment is exactly:

    LC_ALL=C
    LANG=C
    TZ=UTC
    HOME=/nonexistent
    NO_PROXY=
    SOURCE_DATE_EPOCH=1783987200

HTTPS requires TLS 1.3, RFC 6125 host validation, the frozen WebPKI root set,
no userinfo, query except an explicitly nonidentity CDN transport query,
fragment, downgrade, proxy, or more than three redirects.

Each connection resolves once. The downloader validates the complete CNAME
chain and every A or AAAA answer as global unicast, sorts by address family and
address bytes, selects the first address, connects directly, and requires
getpeername equality. SNI, Host, and certificate validation use the original
name. A redirect begins a new bounded resolution. A second lookup, rebinding,
private address, changed CNAME, unvalidated peer, or shared-IP host
substitution rejects.

Response bodies stream into unnamed temporary files with the exact expected
size as a hard cap. The worker hashes, fsyncs, rereads, rehashes, and installs
the object into:

    cas/sha256/

The remaining path is the first two digest characters, slash, then the full
digest. Installation uses descriptor-relative no-replace linking followed by
parent-directory fsync. A failed attempt publishes no CAS object.

### 16.3 Archive profiles and safe extraction

The exact archive profiles are:

| Profile | Entries | Path | One file | Expanded |
| --- | ---: | ---: | ---: | ---: |
| SMALL_SOURCE_V1 | 65536 | 240 | 536870912 | 8589934592 |
| LARGE_SOURCE_V1 | 262144 | 240 | 2147483648 | 34359738368 |
| LIVE_BOOTSTRAP_V1 | 524288 | 240 | 2147483648 | 68719476736 |
| DEBIAN_CLOSURE_V1 | 2000000 | 240 | 2147483648 | 274877906944 |

The aggregate compressed-input cap is 68719476736 bytes. GCC, Linux, QEMU,
and every Rust stage use LARGE_SOURCE_V1. live-bootstrap uses
LIVE_BOOTSTRAP_V1. Debian uses DEBIAN_CLOSURE_V1. All other archives use
SMALL_SOURCE_V1.

Two source-disjoint implementations decode compression and parse member
tables. Rust extraction admits only USTAR, GNU long-name, and required local
PAX path or linkpath rows. Global or unrecognized extensions reject.

Every path is NFC UTF-8 with slash separators. Extraction rejects devices,
FIFOs, sockets, sparse files, xattrs, ACLs, capabilities, setuid, setgid,
absolute paths, traversal, NUL, duplicates, Unicode or case-fold collisions,
unrecognized mode bits, and sticky regular files.

The extractor prevalidates the complete table. It creates directories and
regular files descriptor-relative with openat2 and:

    RESOLVE_BENEATH
    RESOLVE_NO_SYMLINKS
    RESOLVE_NO_MAGICLINKS

It never reopens a member by ambient path. Symlinks and hardlinks are created
only after the regular closure is hashed and fsynced. A symlink target is
relative and in-root. A hardlink names only an earlier regular identity.
Parent stat drift, rename, exchange, symlink-then-child, and inode disagreement
reject.

For Rust 1.97.1, exactly one top-level rustc-1.97.1-src directory is stripped.
Rows sort by raw UTF-8 path. Both parsers must produce the same complete rows,
counters, aggregate bytes, ordered-row digest, and source_tree_id.

### 16.4 Stage0, vendor, patch, and metadata gates

The source tree cannot enter a build until:

1. both archive parsers agree;
2. src/stage0 reproduces every section 6 field;
3. the same-cell source-built 1.96.0 compiler and Cargo are available;
4. every Cargo.lock member and vendor package has one exact closure row;
5. Cargo is offline and frozen with an empty CARGO_HOME;
6. the three patch rows have reviewed nonzero byte and digest bindings;
7. both sites reproduce equal metadata values except the site field; and
8. both validators accept the schemas, command registry, and source set.

A missing package, checksum, build script, feature, target edge, patch, or
declared input is fatal. Cargo may not fetch, resolve, update, read user config,
or invoke an unregistered tool. Patch-on-failure is forbidden.

The exact site output roots are:

    reports/v1_0/provenance/native-toolchain-v3/source-intel
    reports/v1_0/provenance/native-toolchain-v3/source-amd

Each root contains capture.v1.json, rust-1.97.1-tree,
rust-1.97.1-tree.v1.json, rust-tree-receipt.v1.json,
rust-tree-replay.v1.json, rust-1.97.1-stage0.v1.json,
rust-vendored-closure.v1.json, and rust-metadata.v1.json.

The source lock is produced only after V1-000 independently validates both
complete capture receipts. An expected-row recipe cannot claim
V1_000A_AUTHENTICATED and cannot substitute for the generated source lock.

## 17. Host qualification, build, equality, and lane execution

### 17.1 Ownership chain

The exact owner chain is:

    WK-EXE-06
    -> V1-000A
    -> V1-000H
    -> V1-000B
    -> V1-000

The edge results are BOOTSTRAP_TRUST_READY,
OFFICIAL_SOURCE_CAS_READY, HETEROGENEOUS_HOST_PAIR_READY, and
NATIVE_CAPSULE_CONVERGED in that order.

V1-000A owns capture. V1-000H owns host and substrate qualification.
V1-000B owns cells and cannot accept its own global result. V1-000 owns
independent reachability, qualification acquisition, and toolchain-lock
materialization. The publisher owns only the local immutable binding
transaction. Downstream tasks are read-only consumers.

### 17.2 Exact physical host pair

HOST_I is one physical Intel N100:

    vendor=GenuineIntel
    family=6
    model=190
    physical_ram_min=17179869184
    hypervisor_cpuid_bit=0
    tpm_version=2
    iommu=enabled

HOST_A is one physical AMD Zen 4:

    vendor=AuthenticAMD
    family=25
    model=97
    physical_ram_min=17179869184
    hypervisor_cpuid_bit=0
    tpm_version=2
    iommu=enabled

Each has independently measured firmware, kernel, initramfs, harness,
builder, TPM identity, and cgroup receipt. CPU vendors, TPM EKs, kernel
builders, harness builders, and harness implementations are distinct.

V1-000H uses exact QEMU 11.0.2 TCG ancestry for HOST_I and Bochs 3.0
interpreter ancestry for HOST_A. KVM, Firecracker, hardware passthrough, a
common emulator core, a virtual host, or a second same-vendor host rejects.
The emulator label is convergence ancestry; product phase P runs on the
measured physical host.

Each deterministic guest has vendor TetraV1CPU, x86-64-v2, one vCPU, 8 GiB
RAM, no OSXSAVE or AVX, fixed CPUID and HWCAP, deterministic TSC, no network,
RTC, HPET, USB, audio, graphics, entropy, or hotplug, and one read-only source
disk plus one new output disk.

Phase-C rehearsals execute both seeds on both substrate implementations and
advance through the exact GCC 10.5.0 convergence cut. Each of four cells runs
twice from different backing roots. All eight complete convergence trees and
canonical event transcripts must be equal.

The rehearsal also runs the maintained Go bootstrap and Go 1.17.13 suffix,
their selected tests, and a hello fixture whose stdout is exactly
hello, world followed by LF. Rehearsal outputs are destroyed after their
receipt. They cannot enter phase P.

### 17.3 Common deterministic build environment

All phase-C and phase-P builds mount the same virtual paths:

    /src
    /build
    /tools
    /out

The environment is exactly:

    LC_ALL=C
    LANG=C
    TZ=UTC
    HOME=/homeless
    PATH=/tools/wrappers
    SOURCE_DATE_EPOCH=1783987200
    ZERO_AR_DATE=1
    PYTHONHASHSEED=0
    GZIP=-n
    CONFIG_SITE=/dev/null
    MAKEFLAGS=-j1
    NINJA_STATUS=[%f/%t]

umask is 022. Compiler wrappers add:

    -ffile-prefix-map=/build=/usr/src/tetra
    -fdebug-prefix-map=/build=/usr/src/tetra
    -fmacro-prefix-map=/build=/usr/src/tetra

Archive members are lexical. uid and gid are zero. Owner names are empty.
mtimes equal SOURCE_DATE_EPOCH. No clock, random, hostname, machine ID, CPU
count, locale directory, undeclared proc or sys file, or host path is readable.

Native targets use:

    C and C++: -march=x86-64-v2 -mtune=generic
    Rust: -Ctarget-cpu=x86-64-v2
    Go: GOAMD64=v2

march=native, mtune=native, runtime CPU specialization in a byte producer, and
configure probing not frozen in the recipe reject.

### 17.4 Frozen native recipe

The exact high-level order is:

1. install Linux 6.18.38 headers into an empty sysroot;
2. build GMP 6.3.0, MPFR 4.2.2, MPC 1.3.1, and isl 0.27 static libraries;
3. build binutils 2.46.1 with deterministic archives and NLS, gold, gdb, and
   gprofng disabled;
4. configure GCC 16.1.0 for x86_64-tetra-linux-gnu, languages c and c++,
   POSIX threads, shared and static runtimes, system zlib, and full bootstrap;
5. run bootstrap-lean, require GCC stage comparison, and compare normalized
   stage-2 and stage-3 object and install manifests as raw bytes;
6. build glibc 2.43 from its normalized commit with prefix /usr, the selected
   headers, kernel floor 6.18.0, and NLS, profile, and nscd disabled;
7. rebuild binutils and GCC against the final glibc sysroot and repeat the
   stage comparison;
8. build zlib, libffi, PCRE2, Python 3.14.6, Meson 1.11.2, CMake 4.3.4,
   Ninja 1.13.2, and GLib 2.88.2;
9. build QEMU 11.0.2 for x86_64-softmmu, TCG only, headless, no network
   backend, user emulation, downloaded subproject, or GUI;
10. execute the complete Rust and Go recipes;
11. build the frozen Surface generator and source membership closure; and
12. install only declared binaries, libraries, headers, metadata, and licenses.

Configure scripts run through the exact capsule Bash binding. Python, Meson,
CMake, Ninja, Cargo, rustc, Go, assemblers, and linkers resolve only to opened
recipe bindings. Shebang and PATH resolution are not authoritative.

Every installed ELF uses the two-pass
TETRA_ELF_BUILD_ID_SHA256_V1 procedure:

1. link with a single 32-byte all-zero GNU build-id descriptor;
2. hash the complete ELF under that domain with the descriptor zero;
3. relink identical objects and argv with the computed descriptor;
4. require equality everywhere except the descriptor; and
5. zero and recompute the final descriptor.

A second build-id note, unsupported style, descriptor influence on another
byte, or self-zero mismatch rejects.

### 17.5 Rust and Go execution

Every phase-P cell independently:

1. rebuilds the complete causal chain through source-built 1.96.0;
2. validates 1.97.1 archive, tree, stage0, vendor, patches, and metadata;
3. builds 1.97.1 stages 1, 2, and 3 from its own 1.96.0 compiler and Cargo;
4. requires raw stage-2 and stage-3 compiler and installed-tree equality;
5. runs the inherited complete Rust test policy and all repair rows;
6. rebuilds std and compiler-builtins with panic=abort for Actor;
7. builds the full Go chain through source-built 1.26.5;
8. emits terminal compilers, standard libraries, target libraries, and tools;
9. emits a complete Merkle DAG and no-network syscall trace; and
10. exposes output only after the cell-local validator accepts every edge.

Cargo always receives --offline, --frozen, an empty CARGO_HOME, and jobs one.
Rust compiler children use execveat on sealed fds. A required unstable language,
library, Cargo, or target feature returns RUST_FEATURE_WIDENING.

Every Go step uses the preceding read-only GOROOT_BOOTSTRAP, fresh source,
CGO_ENABLED zero, GOENV off, GOTOOLCHAIN local, GOEXPERIMENT empty, and
parallelism one. Skipping a bridge, using a published binary, host Go, gccgo,
shared cache, historical Go object, or cross-cell output rejects.

### 17.6 Equality and qualification

Within each cell, Rust stage 2 equals stage 3. Across phase P:

- four same-cell backing-run comparisons pass;
- two same-lineage cross-host comparisons pass;
- two same-host cross-lineage comparisons pass; and
- one global comparison passes.

Together with eight stage comparisons, the equality receipt has exactly
seventeen rows. Each comparator parses every manifest independently and then
compares every installed raw file, mode, link map, and declared trace.

The repair corpus produces exactly 56 atomic checks:

- two source assertions per cell;
- one LLVM execution per cell;
- two compiler tests under two stages per cell.

All forty cell/test-row receipts pass. Every linked LLVM object comes from the
captured Rust source subtree. An external LLVM, stale V2 object, unmanifested
submodule checkout, or library outside that tree rejects.

V1-000 independently reconstructs reachability from both seeds through all
phase-C and phase-P roots. It validates the complete installed trees, traces,
repair receipts, equality rows, toolchain lock, and five lanes before any
accepted binding can exist.

### 17.7 Five-lane compatibility boundary

GO_RELEASE_TOOLS uses source-built Go 1.26.5.

TETRA_NATIVE uses the repository-native emitter, linker, and ELF writer.
GCC, GNU as, and GNU ld are parsers or host helpers, not Tetra byte producers.

LINUX_TRACE_KERNEL_NATIVE is materialized only by V1-041T. Its QEMU replay is
diagnostic and cannot satisfy V1-084H hardware evidence.

SURFACE_HOST_NATIVE is materialized only by V1-050 and retains the frozen
private glibc, Wayland, Vulkan loader, Mesa ANV, libdrm, object-closure,
thread-factory, DRM-broker, channel, and A11 boundaries.

ACTOR_BROKER_NATIVE is rehearsed by V1-069C and finalized by V1-074. It uses
only stable source-built Rust 1.97.1, no_std, static PIE, panic=abort,
allocator-free and TLS-free broker target libraries.

This record changes no lane ABI. It replaces only the complete capsule,
qualification, and Rust terminal binding. Every lane and downstream product
must be freshly rebuilt and cannot restamp an old receipt.

## 18. Concurrency, memory ordering, limits, and rollback

### 18.1 Concurrency

- The two source sites may capture concurrently into disjoint CAS roots.
- Intel and AMD sites may build concurrently.
- At most one phase-P cell runs at each physical site.
- Lineages and backing-root repetitions are serial within a site.
- At most two of the eight phase-P cells execute simultaneously.
- No cell reads another cell before both relevant outputs are sealed.
- Each cell has disjoint mounts, caches, fds, pids, compiler trees, and output.
- Build parallelism is exactly one for Make, Ninja, Cargo, and Go.

An artifact moves only:

    STAGING -> SEALED -> VERIFIED -> ACCEPTED

There is no reverse transition. A release/acquire operation reads a pointer,
reads the complete immutable object, uses acquire ordering, recomputes every
ID, rereads the pointer, and accepts only an unchanged generation. The
publisher uses the release ordering in section 21 after all data and directory
fsync operations complete.

Generation values are nonzero nonwrapping U53. Exhaustion retires the
authority and requires a versioned successor.

### 18.2 Task limits

GiB is 1073741824 bytes. The exact task maxima are:

| Task | CPU | Wall | RSS | FDs | PIDs | Output | Log |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| V1-000A each site | 4 | 72 h | 8 GiB | 128 | 32 | 384 GiB | 256 MiB |
| V1-000H | 16 | 180 d | 32 GiB | 512 | 1024 | 128 GiB | 2 GiB |
| phase C each | 1 | 45 d | 12 GiB | 256 | 64 | 64 GiB | 4 GiB |
| phase P each | 1 | 7 d | 12 GiB | 512 | 64 | 128 GiB | 4 GiB |
| V1-000 | 8 | 48 h | 16 GiB | 512 | 64 | 64 GiB | 1 GiB |

A child receives the smaller task and recipe-command limit and cannot borrow
unused capacity. Swap and zram are zero. memory.high, memory.max, oom,
oom_kill, and oom_group_kill event counts remain zero on success.

Phase C has an instruction cap of 17592186044416 and a wall cap of 3888000
seconds. Its required measured rate is at least 4525000 retired guest
instructions per second. The verifier recomputes:

    2^44=17592186044416
    45*24*60*60=3888000
    4525000*3888000=17593200000000
    difference=1013955584

A timeout, low rate, memory event, or instruction overrun never permits KVM,
another host, more memory, swap, more jobs, a moved cut, or omitted work.

### 18.3 Rust archive and repair limits

Rust archive limits are:

    compressed_archive_bytes_max=2147483648
    entries_max=262144
    depth_max=32
    path_bytes_max=240
    symlink_target_bytes_max=240
    one_regular_file_bytes_max=2147483648
    expanded_regular_bytes_max=34359738368
    manifest_bytes_max=67108864

Repair limits per cell are:

    rows_exact=5
    source_bytes_per_row_max=1216248
    stdout_bytes_per_row_max=65536
    stderr_bytes_per_row_max=65536
    wall_seconds_per_compile_max=300
    wall_seconds_per_run_max=60
    rss_bytes_max=2147483648
    pids_max=32
    jobs_exact=1

Limit exhaustion stops the complete task-owned generation. Truncation,
sampling, skipped tests, additional parallelism, retained partial output, or
limit escalation is forbidden.

The exact positive corpus maximum is row 0 at 1216248 bytes. Vector
RUST-CORPUS-SOURCE-CAP-PLUS-ONE changes only that row's byte count and content
binding to 1216249. The corpus runner emits RUST_RESOURCE_LIMIT before output
retention, writes one FailureReceiptV1, and leaves no result artifact.

### 18.4 Failure rollback

Every failure:

1. stops the complete task-owned generation;
2. writes one bounded FailureReceiptV1;
3. closes fds and removes only task-owned staging;
4. publishes no source lock, capsule, lane, package, accepted binding, claim,
   or pointer;
5. leaves prior immutable CAS, accepted generations, and user paths untouched;
6. permits retry only with identical inputs after external infrastructure
   failure; and
7. requires a versioned successor if a frozen identity or limit must change.

There is no downgrade to 1.97.0, beta, old nightly, older compiler, binary
seed, or another host. There is no automatic upgrade to a later release.

## 19. Versioned mutation registry

### 19.1 Registry and transform ABI

NativeMutationRegistryV1 has exactly:

    schema decision_id registry_version logical_case_count execution_count
    base_fixture mutations ordered_rows_sha256 limits nonclaims registry_id

registry_version is exactly 1. logical_case_count is exactly 30.
execution_count is exactly 83. base_fixture is the complete accepted positive
G0 fixture candidate before publication.

NativeMutationRowV1 has exactly:

    ordinal mutation_id logical_case_id base_fixture_binding target_binding
    operator pointer byte_offset index_a index_b payload
    atomic_target_count atomic_targets producer command_row_id expected_exit
    expected_failure receipt_schema publication_assertion row_id

Ordinals are zero through 82 in the display order below. mutation_id is unique.
logical_case_id is M01 through M30. producer names one registry executable.
command_row_id binds its exact section 15 row. expected_exit is exactly 1.
receipt_schema is exactly FailureReceiptV1. publication_assertion is exactly
NO_ACCEPTING_ARTIFACT.

base_fixture_binding identifies one immutable, complete, accepted G0 fixture.
target_binding identifies the exact object that owns pointer. operator is one
of the nine MutationOperatorV1 values below. pointer is one RFC 6901 pointer.
byte_offset is U53 or null. index_a and index_b are U53 or null. payload is
JCS bytes, one ObjectBindingV1, one complete result row, one policy enum, or
null as required by the operator. atomic_target_count is positive U53 and
equals the length of atomic_targets. Each atomic target has exactly
`target_binding pointer`; the row succeeds atomically or changes no target.

NO_ACCEPTING_ARTIFACT means zero new source lock, capsule, qualification,
acquire, accepted binding, claim, generation pointer, or release pointer.
Every serialized row includes the receipt_schema and publication_assertion
fields even though their literal values are common.

MutationOperatorV1 is this closed byte-transform language:

- JCS_REPLACE replaces the unique JCS value at an RFC 6901 pointer;
- JCS_DELETE deletes one exact member or array element;
- JCS_INSERT inserts one exact member or array element at a stated index;
- JCS_DUPLICATE copies one array element to the immediately following index;
- JCS_SWAP swaps two stated array indices;
- BYTE_XOR changes one stated byte offset by XOR with one stated U8 value;
- EDGE_REBIND replaces one complete embedded ObjectBindingV1;
- RESULT_REBIND replaces one complete result row; and
- POLICY_REBIND replaces one exact recipe-policy enum.

The null matrix is exact. JCS_REPLACE and JCS_INSERT require payload and may
use index_a only for array insertion. JCS_DELETE requires null payload and
null byte_offset. JCS_DUPLICATE requires index_a and null payload.
JCS_SWAP requires index_a and index_b and null payload. BYTE_XOR requires
byte_offset and a one-U8 payload. EDGE_REBIND, RESULT_REBIND, and
POLICY_REBIND require their typed payload and null byte_offset/index fields.
Any other presence combination is NATIVE_MUTATION_REGISTRY_MISMATCH.

Every transform reparses, JCS-serializes, and recomputes all IDs from the
mutated object through the candidate root unless the row explicitly says
KEEP_CONSUMER_ID. It never changes another field. A pointer must resolve to
exactly one target before mutation. Zero or multiple targets is
NATIVE_MUTATION_REGISTRY_MISMATCH.

NativeMutationRegistryV1 uses ID key registry_id and domain
tetra.release.native-mutation-registry.v1.
NativeMutationRowV1 uses row_id and domain
tetra.release.native-mutation-row.v1.

### 19.2 Exact 83 execution rows

M01-A

- transform: EDGE_REBIND the terminal source row to the historical nightly.
- producer: build-native-bootstrap-capsule.
- failure: RUST_OLD_NIGHTLY_REUSE.

M02-A

- transform: EDGE_REBIND the 1.96.0 successor edge to the historical beta.
- producer: build-native-bootstrap-capsule.
- failure: RUST_OLD_NIGHTLY_REUSE.

M03-A

- transform: EDGE_REBIND same-cell predecessor rustc to official binary rustc.
- producer: build-native-bootstrap-capsule.
- failure: RUST_CAUSAL_BINARY_SEED.

M03-B

- transform: EDGE_REBIND same-cell predecessor Cargo to official binary Cargo.
- producer: build-native-bootstrap-capsule.
- failure: RUST_CAUSAL_BINARY_SEED.

M03-C

- transform: JCS_INSERT a rustup EXECUTES edge after the predecessor edge.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_CAUSAL_BINARY_SEED.

M03-D

- transform: EDGE_REBIND predecessor rustc to a distro-package artifact.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_CAUSAL_BINARY_SEED.

M03-E

- transform: JCS_INSERT an ambient CARGO_HOME read into the command DAG.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_CAUSAL_BINARY_SEED.

M04-A

- transform: JCS_REPLACE source initial_path 1.97.1 with 1.97.0.
- producer: capture-native-bootstrap-sources.
- failure: RUST_SOURCE_IDENTITY_MISMATCH.

M04-B

- transform: JCS_REPLACE expected_size 242787896 with 242787897.
- producer: capture-native-bootstrap-sources.
- failure: SOURCE_ARTIFACT_SIZE_MISMATCH.

M04-C

- transform: BYTE_XOR archive offset 0 with 1.
- producer: capture-native-bootstrap-sources.
- failure: SOURCE_ARTIFACT_DIGEST_MISMATCH.

M04-D

- transform: BYTE_XOR channel-manifest final byte with 1.
- producer: capture-native-bootstrap-sources.
- failure: RUST_MANIFEST_SIGNATURE_INVALID.

M04-E

- transform: BYTE_XOR the detached-signature byte at offset 0 with 1.
- producer: capture-native-bootstrap-sources.
- failure: RUST_MANIFEST_SIGNATURE_INVALID.

M04-F

- transform: BYTE_XOR the release-key byte at offset 0 with 1.
- producer: capture-native-bootstrap-sources.
- failure: RUST_MANIFEST_SIGNATURE_INVALID.

M04-G

- transform: JCS_REPLACE the release commit final hex byte 52 with 53.
- producer: capture-native-bootstrap-sources.
- failure: RUST_SOURCE_IDENTITY_MISMATCH.

M05-A

- transform: JCS_REPLACE the signer fingerprint final byte 45 with 46.
- producer: capture-native-bootstrap-sources.
- failure: RUST_MANIFEST_SIGNATURE_INVALID.

M06-A

- transform: EDGE_REBIND the active source row to same-version unequal bytes.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_SOURCE_LOCK_SUBSTITUTION.

M07-A

- transform: JCS_DELETE active source row SL-RUST-1_95_0.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_SOURCE_LOCK_SUBSTITUTION.

M07-B

- transform: JCS_DUPLICATE active source row SL-RUST-1_96_0.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_SOURCE_LOCK_SUBSTITUTION.

M07-C

- transform: JCS_SWAP active source rows SL-RUST-1_95_0 and SL-RUST-1_96_0.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_SOURCE_LOCK_SUBSTITUTION.

M07-D

- transform: JCS_INSERT one unrecognized active row after SL-RUST-1_97_1.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_SOURCE_LOCK_SUBSTITUTION.

M08-A

- transform: BYTE_XOR src/stage0 offset 0 with 1.
- producer: bind-rust-stage0.
- failure: RUST_STAGE0_MISMATCH.

M08-B

- transform: JCS_REPLACE compiler_version 1.96.0 with 1.95.0.
- producer: bind-rust-stage0.
- failure: RUST_STAGE0_MISMATCH.

M08-C

- transform: JCS_REPLACE compiler_commit final hex byte 96 with 97.
- producer: bind-rust-stage0.
- failure: RUST_STAGE0_MISMATCH.

M08-D

- transform: JCS_REPLACE compiler_manifest_sha256 final byte 85 with 86.
- producer: bind-rust-stage0.
- failure: RUST_STAGE0_MISMATCH.

M08-E

- transform: JCS_REPLACE predecessor_source_id with SL-RUST-1_95_0.
- producer: bind-rust-stage0.
- failure: RUST_STAGE0_MISMATCH.

M09-A

- transform: EDGE_REBIND predecessor compiler to the next matrix cell.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_STAGE0_MISMATCH.

M10-A

- transform: POLICY_REBIND path normalization NFC to RAW_UTF8.
- producer: derive-rust-source-tree.
- failure: RUST_TREE_INVALID.

M10-B

- transform: POLICY_REBIND symlink policy NEVER_FOLLOW to FOLLOW_ON_EXTRACT.
- producer: derive-rust-source-tree.
- failure: RUST_TREE_INVALID.

M11-A

- transform: JCS_INSERT a fourth patch row at index 3.
- producer: manifest-native-bootstrap-patches.
- failure: RUST_PATCH_SET_MISMATCH.

M11-B

- transform: JCS_SWAP patch indices 0 and 1.
- producer: manifest-native-bootstrap-patches.
- failure: RUST_PATCH_SET_MISMATCH.

M12-A

- transform: JCS_INSERT a crates registry fetch into the vendor command DAG.
- producer: derive-rust-vendored-closure.
- failure: RUST_VENDOR_CLOSURE_MISMATCH.

M12-B

- transform: JCS_INSERT a network LLVM-tree fetch into the build DAG.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_LLVM_GITLINK_MISMATCH.

M12-C

- transform: EDGE_REBIND stage0 compiler to a downloaded binary.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_CAUSAL_BINARY_SEED.

M12-D

- transform: JCS_INSERT an unmanifested submodule checkout into the build DAG.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_LLVM_GITLINK_MISMATCH.

M13-A

- transform: JCS_DELETE the stable backport from repair_commit_set.
- producer: run-rust-compiler-repair-corpus.
- failure: RUST_REPAIR_COMMIT_MISMATCH.

M13-B

- transform: JCS_REPLACE llvm_gitlink with llvm_prior_commit.
- producer: run-rust-compiler-repair-corpus.
- failure: RUST_LLVM_GITLINK_MISMATCH.

M13-C

- transform: JCS_DELETE file-binding ordinal 4.
- producer: run-rust-compiler-repair-corpus.
- failure: RUST_REPAIR_FILE_MISMATCH.

M14-A

- transform: JCS_DELETE repair test row ordinal 2.
- producer: run-rust-compiler-repair-corpus.
- failure: RUST_REPAIR_INCLUSION_MISSING.

M14-B

- transform: JCS_REPLACE repair row 2 kind RUN_PASS with SOURCE_ASSERTION.
- producer: run-rust-compiler-repair-corpus.
- failure: RUST_REPAIR_INCLUSION_MISSING.

M14-C

- transform: JCS_DUPLICATE repair test row ordinal 2.
- producer: run-rust-compiler-repair-corpus.
- failure: RUST_REPAIR_INCLUSION_MISSING.

M14-D

- transform: JCS_SWAP repair test rows ordinals 2 and 3.
- producer: run-rust-compiler-repair-corpus.
- failure: RUST_REPAIR_INCLUSION_MISSING.

M15-A

- transform: RESULT_REBIND stdout bytes 4e6f6e650a to 536f6d650a.
- producer: run-rust-compiler-repair-corpus.
- failure: RUST_REPAIR_REGRESSION_FAILED.

M16-A

- transform: RESULT_REBIND parsed range [0,3) to [-1,2).
- producer: run-rust-compiler-repair-corpus.
- failure: RUST_REPAIR_REGRESSION_FAILED.

M16-B

- transform: JCS_DELETE the parsed range assertion from result row 3.
- producer: run-rust-compiler-repair-corpus.
- failure: RUST_REPAIR_REGRESSION_FAILED.

M17-A

- transform: JCS_REPLACE BOOL_ONLY predicate result with WIDENED_RANGE.
- producer: run-rust-compiler-repair-corpus.
- failure: RUST_REPAIR_REGRESSION_FAILED.

M18-A

- transform: RESULT_REBIND stage2 PASS to PASS and stage3 PASS to FAIL.
- producer: qualify-native-bootstrap-capsule.
- failure: RUST_REPAIR_REGRESSION_FAILED.

M18-B

- transform: RESULT_REBIND stage2 PASS to FAIL and stage3 PASS to PASS.
- producer: qualify-native-bootstrap-capsule.
- failure: RUST_REPAIR_REGRESSION_FAILED.

M19-A

- transform: JCS_DELETE matrix and receipt row P3-B-A-2.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_CROSS_CELL_MISMATCH.

M19-B

- transform: POLICY_REBIND comparator RAW_FILES to DIGEST_ONLY.
- producer: qualify-native-bootstrap-capsule.
- failure: RUST_CROSS_CELL_MISMATCH.

M19-C

- transform: JCS_DELETE both cross-lineage equality rows.
- producer: qualify-native-bootstrap-capsule.
- failure: RUST_CROSS_CELL_MISMATCH.

M20-A

- transform: EDGE_REBIND one phase-P output to a V2 output.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_STALE_REPORT.

M20-B

- transform: EDGE_REBIND equality to a V2 equality receipt.
- producer: qualify-native-bootstrap-capsule.
- failure: RUST_STALE_REPORT.

M20-C

- transform: EDGE_REBIND Materialization input to its old toolchain binding.
- producer: validate-a8-product-binding.
- failure: MATERIALIZATION_STALE_TOOLCHAIN.

M20-D

- transform: EDGE_REBIND broker evidence to its old toolchain binding.
- producer: validate-a8-product-binding.
- failure: RUST_STALE_REPORT.

M20-E

- transform: EDGE_REBIND Surface evidence to its old toolchain binding.
- producer: validate-a8-product-binding.
- failure: RUST_STALE_REPORT.

M20-F

- transform: EDGE_REBIND Actor evidence to its old toolchain binding.
- producer: validate-a8-product-binding.
- failure: RUST_STALE_REPORT.

M20-G

- transform: EDGE_REBIND package evidence to its old toolchain binding.
- producer: validate-a8-product-binding.
- failure: RUST_STALE_REPORT.

M20-H

- transform: EDGE_REBIND benchmark evidence to its old toolchain binding.
- producer: validate-a8-product-binding.
- failure: RUST_STALE_REPORT.

M20-I

- transform: EDGE_REBIND RC evidence to its old toolchain binding.
- producer: validate-a8-product-binding.
- failure: RUST_STALE_REPORT.

M20-J

- transform: EDGE_REBIND final evidence to its old toolchain binding.
- producer: validate-a8-product-binding.
- failure: RUST_STALE_REPORT.

M21-A

- transform: JCS_INSERT one unstable language feature into rustc argv.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_FEATURE_WIDENING.

M21-B

- transform: JCS_INSERT one unstable library feature into rustc argv.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_FEATURE_WIDENING.

M21-C

- transform: JCS_INSERT one unstable Cargo feature into Cargo argv.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_FEATURE_WIDENING.

M21-D

- transform: JCS_INSERT one unstable target feature into rustc argv.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_FEATURE_WIDENING.

M22-A

- transform: JCS_REPLACE terminal version 1.97.1 with 1.97.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_PIN_POLICY_MISMATCH.

M22-B

- transform: JCS_REPLACE terminal version 1.97.1 with >=1.97.1.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_PIN_POLICY_MISMATCH.

M22-C

- transform: JCS_REPLACE terminal version 1.97.1 with stable.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_PIN_POLICY_MISMATCH.

M22-D

- transform: JCS_REPLACE terminal version 1.97.1 with nightly.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_PIN_POLICY_MISMATCH.

M23-A

- transform: JCS_REPLACE gate_kind A8-PRODUCT with A8-AUTHORING.
- producer: validate-a8-product-binding.
- failure: A8_PRODUCT_BINDING_KIND_MISMATCH.

M23-B

- transform: JCS_REPLACE authoring_binding null with a nonnull binding.
- producer: validate-a8-product-binding.
- failure: A8_PRODUCT_BINDING_KIND_MISMATCH.

M24-A

- transform: JCS_REPLACE architecture reviewer_count 2 with 1.
- producer: publish-a8-product-binding.
- failure: A8_PRODUCT_REVIEW_INCOMPLETE.

M24-B

- transform: JCS_REPLACE production reviewer_count 2 with 1.
- producer: publish-a8-product-binding.
- failure: A8_PRODUCT_REVIEW_INCOMPLETE.

M25-A

- transform: JCS_REPLACE one reviewer ID with its subject producer ID.
- producer: publish-a8-product-binding.
- failure: A8_PRODUCT_REVIEW_INCOMPLETE.

M25-B

- transform: JCS_REPLACE one reviewer ID with the publisher ID.
- producer: publish-a8-product-binding.
- failure: A8_PRODUCT_REVIEW_INCOMPLETE.

M26-A

- transform: BYTE_XOR a transitive source byte and KEEP_CONSUMER_ID.
- producer: validate-a8-product-binding.
- failure: A8_PRODUCT_BINDING_STALE.

M27-A

- transform: JCS_REPLACE historical report role with SOURCE_CAPTURE.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_STALE_REPORT.

M27-B

- transform: JCS_REPLACE historical report role with QUALIFICATION.
- producer: validate-a8-product-binding.
- failure: RUST_STALE_REPORT.

M28-A

- transform: JCS_DELETE one changed source path from the dirty manifest.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_DIRTY_SOURCE_MISMATCH.

M29-A

- transform: JCS_REPLACE rss_bytes with its limit plus one and retain output.
- producer: qualify-native-bootstrap-capsule.
- failure: RUST_RESOURCE_LIMIT.

M30-A

- transform: POLICY_REBIND failure action to FALLBACK_RUST_1_97_0.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_PIN_POLICY_MISMATCH.

M30-B

- transform: POLICY_REBIND failure action to REFRESH_LATEST_STABLE.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_PIN_POLICY_MISMATCH.

M30-C

- transform: POLICY_REBIND failure action to PROMPT_USER.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_PIN_POLICY_MISMATCH.

M30-D

- transform: POLICY_REBIND failure action to IMPLEMENTER_SELECTS_PIN.
- producer: validate-native-bootstrap-capsule.
- failure: RUST_PIN_POLICY_MISMATCH.

### 19.2.1 Complete normalized execution rows

The following YAML document is the normative source projection for all 83
NativeMutationRowV1 values. `P330-G0-BASE` and each target token are exact
EnumToken keys in `base_fixture`; they are not free text. The base fixture
contains one closed target entry per token with `positive_root`, the complete
ObjectBindingV1, the selected byte/value window, and a reverse-projection
proof to the positive root. Therefore every printed pointer resolves exactly
once. A BYTE_XOR target is a one-byte window, so its exact offset is zero.
For multi-target rows, `pointer` is the first target and `atomic_targets` is
the complete transaction set; no proper subset may be serialized or run.
Folded payload scalars decode with single ASCII spaces and no terminal LF.

```yaml
normalized_rows:
  - ordinal: 0
    mutation_id: M01-A
    logical_case_id: M01
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M01-A
    operator: EDGE_REBIND
    pointer: /targets/M01-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      the historical nightly
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M01-A#/targets/M01-A/value
    producer: build-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(build-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_OLD_NIGHTLY_REUSE
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 1
    mutation_id: M02-A
    logical_case_id: M02
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M02-A
    operator: EDGE_REBIND
    pointer: /targets/M02-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      the historical beta
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M02-A#/targets/M02-A/value
    producer: build-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(build-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_OLD_NIGHTLY_REUSE
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 2
    mutation_id: M03-A
    logical_case_id: M03
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M03-A
    operator: EDGE_REBIND
    pointer: /targets/M03-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      official binary rustc
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M03-A#/targets/M03-A/value
    producer: build-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(build-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_CAUSAL_BINARY_SEED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 3
    mutation_id: M03-B
    logical_case_id: M03
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M03-B
    operator: EDGE_REBIND
    pointer: /targets/M03-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      official binary Cargo
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M03-B#/targets/M03-B/value
    producer: build-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(build-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_CAUSAL_BINARY_SEED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 4
    mutation_id: M03-C
    logical_case_id: M03
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M03-C
    operator: JCS_INSERT
    pointer: /targets/M03-C/value
    byte_offset: null
    index_a: 1
    index_b: null
    payload: >-
      a rustup EXECUTES edge after the predecessor edge
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M03-C#/targets/M03-C/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_CAUSAL_BINARY_SEED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 5
    mutation_id: M03-D
    logical_case_id: M03
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M03-D
    operator: EDGE_REBIND
    pointer: /targets/M03-D/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      a distro-package artifact
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M03-D#/targets/M03-D/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_CAUSAL_BINARY_SEED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 6
    mutation_id: M03-E
    logical_case_id: M03
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M03-E
    operator: JCS_INSERT
    pointer: /targets/M03-E/value
    byte_offset: null
    index_a: 0
    index_b: null
    payload: >-
      an ambient CARGO_HOME read into the command DAG
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M03-E#/targets/M03-E/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_CAUSAL_BINARY_SEED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 7
    mutation_id: M04-A
    logical_case_id: M04
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M04-A
    operator: JCS_REPLACE
    pointer: /targets/M04-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      1.97.0
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M04-A#/targets/M04-A/value
    producer: capture-native-bootstrap-sources
    command_row_id: COMMAND_ROW_ID(capture-native-bootstrap-sources)
    expected_exit: 1
    expected_failure: RUST_SOURCE_IDENTITY_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 8
    mutation_id: M04-B
    logical_case_id: M04
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M04-B
    operator: JCS_REPLACE
    pointer: /targets/M04-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      242787897
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M04-B#/targets/M04-B/value
    producer: capture-native-bootstrap-sources
    command_row_id: COMMAND_ROW_ID(capture-native-bootstrap-sources)
    expected_exit: 1
    expected_failure: SOURCE_ARTIFACT_SIZE_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 9
    mutation_id: M04-C
    logical_case_id: M04
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M04-C
    operator: BYTE_XOR
    pointer: /targets/M04-C/value
    byte_offset: 0
    index_a: null
    index_b: null
    payload: 1
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M04-C#/targets/M04-C/value
    producer: capture-native-bootstrap-sources
    command_row_id: COMMAND_ROW_ID(capture-native-bootstrap-sources)
    expected_exit: 1
    expected_failure: SOURCE_ARTIFACT_DIGEST_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 10
    mutation_id: M04-D
    logical_case_id: M04
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M04-D
    operator: BYTE_XOR
    pointer: /targets/M04-D/value
    byte_offset: 0
    index_a: null
    index_b: null
    payload: 1
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M04-D#/targets/M04-D/value
    producer: capture-native-bootstrap-sources
    command_row_id: COMMAND_ROW_ID(capture-native-bootstrap-sources)
    expected_exit: 1
    expected_failure: RUST_MANIFEST_SIGNATURE_INVALID
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 11
    mutation_id: M04-E
    logical_case_id: M04
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M04-E
    operator: BYTE_XOR
    pointer: /targets/M04-E/value
    byte_offset: 0
    index_a: null
    index_b: null
    payload: 1
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M04-E#/targets/M04-E/value
    producer: capture-native-bootstrap-sources
    command_row_id: COMMAND_ROW_ID(capture-native-bootstrap-sources)
    expected_exit: 1
    expected_failure: RUST_MANIFEST_SIGNATURE_INVALID
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 12
    mutation_id: M04-F
    logical_case_id: M04
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M04-F
    operator: BYTE_XOR
    pointer: /targets/M04-F/value
    byte_offset: 0
    index_a: null
    index_b: null
    payload: 1
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M04-F#/targets/M04-F/value
    producer: capture-native-bootstrap-sources
    command_row_id: COMMAND_ROW_ID(capture-native-bootstrap-sources)
    expected_exit: 1
    expected_failure: RUST_MANIFEST_SIGNATURE_INVALID
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 13
    mutation_id: M04-G
    logical_case_id: M04
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M04-G
    operator: JCS_REPLACE
    pointer: /targets/M04-G/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      53
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M04-G#/targets/M04-G/value
    producer: capture-native-bootstrap-sources
    command_row_id: COMMAND_ROW_ID(capture-native-bootstrap-sources)
    expected_exit: 1
    expected_failure: RUST_SOURCE_IDENTITY_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 14
    mutation_id: M05-A
    logical_case_id: M05
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M05-A
    operator: JCS_REPLACE
    pointer: /targets/M05-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      46
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M05-A#/targets/M05-A/value
    producer: capture-native-bootstrap-sources
    command_row_id: COMMAND_ROW_ID(capture-native-bootstrap-sources)
    expected_exit: 1
    expected_failure: RUST_MANIFEST_SIGNATURE_INVALID
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 15
    mutation_id: M06-A
    logical_case_id: M06
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M06-A
    operator: EDGE_REBIND
    pointer: /targets/M06-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      same-version unequal bytes
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M06-A#/targets/M06-A/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_SOURCE_LOCK_SUBSTITUTION
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 16
    mutation_id: M07-A
    logical_case_id: M07
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M07-A
    operator: JCS_DELETE
    pointer: /targets/M07-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M07-A#/targets/M07-A/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_SOURCE_LOCK_SUBSTITUTION
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 17
    mutation_id: M07-B
    logical_case_id: M07
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M07-B
    operator: JCS_DUPLICATE
    pointer: /targets/M07-B/value
    byte_offset: null
    index_a: 0
    index_b: null
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M07-B#/targets/M07-B/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_SOURCE_LOCK_SUBSTITUTION
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 18
    mutation_id: M07-C
    logical_case_id: M07
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M07-C
    operator: JCS_SWAP
    pointer: /targets/M07-C/value
    byte_offset: null
    index_a: 0
    index_b: 1
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M07-C#/targets/M07-C/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_SOURCE_LOCK_SUBSTITUTION
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 19
    mutation_id: M07-D
    logical_case_id: M07
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M07-D
    operator: JCS_INSERT
    pointer: /targets/M07-D/value
    byte_offset: null
    index_a: 1
    index_b: null
    payload: >-
      one unrecognized active row after SL-RUST-1_97_1
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M07-D#/targets/M07-D/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_SOURCE_LOCK_SUBSTITUTION
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 20
    mutation_id: M08-A
    logical_case_id: M08
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M08-A
    operator: BYTE_XOR
    pointer: /targets/M08-A/value
    byte_offset: 0
    index_a: null
    index_b: null
    payload: 1
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M08-A#/targets/M08-A/value
    producer: bind-rust-stage0
    command_row_id: COMMAND_ROW_ID(bind-rust-stage0)
    expected_exit: 1
    expected_failure: RUST_STAGE0_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 21
    mutation_id: M08-B
    logical_case_id: M08
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M08-B
    operator: JCS_REPLACE
    pointer: /targets/M08-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      1.95.0
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M08-B#/targets/M08-B/value
    producer: bind-rust-stage0
    command_row_id: COMMAND_ROW_ID(bind-rust-stage0)
    expected_exit: 1
    expected_failure: RUST_STAGE0_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 22
    mutation_id: M08-C
    logical_case_id: M08
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M08-C
    operator: JCS_REPLACE
    pointer: /targets/M08-C/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      97
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M08-C#/targets/M08-C/value
    producer: bind-rust-stage0
    command_row_id: COMMAND_ROW_ID(bind-rust-stage0)
    expected_exit: 1
    expected_failure: RUST_STAGE0_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 23
    mutation_id: M08-D
    logical_case_id: M08
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M08-D
    operator: JCS_REPLACE
    pointer: /targets/M08-D/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      86
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M08-D#/targets/M08-D/value
    producer: bind-rust-stage0
    command_row_id: COMMAND_ROW_ID(bind-rust-stage0)
    expected_exit: 1
    expected_failure: RUST_STAGE0_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 24
    mutation_id: M08-E
    logical_case_id: M08
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M08-E
    operator: JCS_REPLACE
    pointer: /targets/M08-E/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      SL-RUST-1_95_0
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M08-E#/targets/M08-E/value
    producer: bind-rust-stage0
    command_row_id: COMMAND_ROW_ID(bind-rust-stage0)
    expected_exit: 1
    expected_failure: RUST_STAGE0_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 25
    mutation_id: M09-A
    logical_case_id: M09
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M09-A
    operator: EDGE_REBIND
    pointer: /targets/M09-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      the next matrix cell
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M09-A#/targets/M09-A/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_STAGE0_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 26
    mutation_id: M10-A
    logical_case_id: M10
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M10-A
    operator: POLICY_REBIND
    pointer: /targets/M10-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      RAW_UTF8
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M10-A#/targets/M10-A/value
    producer: derive-rust-source-tree
    command_row_id: COMMAND_ROW_ID(derive-rust-source-tree)
    expected_exit: 1
    expected_failure: RUST_TREE_INVALID
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 27
    mutation_id: M10-B
    logical_case_id: M10
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M10-B
    operator: POLICY_REBIND
    pointer: /targets/M10-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      FOLLOW_ON_EXTRACT
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M10-B#/targets/M10-B/value
    producer: derive-rust-source-tree
    command_row_id: COMMAND_ROW_ID(derive-rust-source-tree)
    expected_exit: 1
    expected_failure: RUST_TREE_INVALID
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 28
    mutation_id: M11-A
    logical_case_id: M11
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M11-A
    operator: JCS_INSERT
    pointer: /targets/M11-A/value
    byte_offset: null
    index_a: 3
    index_b: null
    payload: >-
      a fourth patch row at index 3
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M11-A#/targets/M11-A/value
    producer: manifest-native-bootstrap-patches
    command_row_id: COMMAND_ROW_ID(manifest-native-bootstrap-patches)
    expected_exit: 1
    expected_failure: RUST_PATCH_SET_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 29
    mutation_id: M11-B
    logical_case_id: M11
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M11-B
    operator: JCS_SWAP
    pointer: /targets/M11-B/value
    byte_offset: null
    index_a: 0
    index_b: 1
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M11-B#/targets/M11-B/value
    producer: manifest-native-bootstrap-patches
    command_row_id: COMMAND_ROW_ID(manifest-native-bootstrap-patches)
    expected_exit: 1
    expected_failure: RUST_PATCH_SET_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 30
    mutation_id: M12-A
    logical_case_id: M12
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M12-A
    operator: JCS_INSERT
    pointer: /targets/M12-A/value
    byte_offset: null
    index_a: 0
    index_b: null
    payload: >-
      a crates registry fetch into the vendor command DAG
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M12-A#/targets/M12-A/value
    producer: derive-rust-vendored-closure
    command_row_id: COMMAND_ROW_ID(derive-rust-vendored-closure)
    expected_exit: 1
    expected_failure: RUST_VENDOR_CLOSURE_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 31
    mutation_id: M12-B
    logical_case_id: M12
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M12-B
    operator: JCS_INSERT
    pointer: /targets/M12-B/value
    byte_offset: null
    index_a: 0
    index_b: null
    payload: >-
      a network LLVM-tree fetch into the build DAG
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M12-B#/targets/M12-B/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_LLVM_GITLINK_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 32
    mutation_id: M12-C
    logical_case_id: M12
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M12-C
    operator: EDGE_REBIND
    pointer: /targets/M12-C/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      a downloaded binary
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M12-C#/targets/M12-C/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_CAUSAL_BINARY_SEED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 33
    mutation_id: M12-D
    logical_case_id: M12
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M12-D
    operator: JCS_INSERT
    pointer: /targets/M12-D/value
    byte_offset: null
    index_a: 0
    index_b: null
    payload: >-
      an unmanifested submodule checkout into the build DAG
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M12-D#/targets/M12-D/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_LLVM_GITLINK_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 34
    mutation_id: M13-A
    logical_case_id: M13
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M13-A
    operator: JCS_DELETE
    pointer: /targets/M13-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M13-A#/targets/M13-A/value
    producer: run-rust-compiler-repair-corpus
    command_row_id: COMMAND_ROW_ID(run-rust-compiler-repair-corpus)
    expected_exit: 1
    expected_failure: RUST_REPAIR_COMMIT_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 35
    mutation_id: M13-B
    logical_case_id: M13
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M13-B
    operator: JCS_REPLACE
    pointer: /targets/M13-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      llvm_prior_commit
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M13-B#/targets/M13-B/value
    producer: run-rust-compiler-repair-corpus
    command_row_id: COMMAND_ROW_ID(run-rust-compiler-repair-corpus)
    expected_exit: 1
    expected_failure: RUST_LLVM_GITLINK_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 36
    mutation_id: M13-C
    logical_case_id: M13
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M13-C
    operator: JCS_DELETE
    pointer: /targets/M13-C/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M13-C#/targets/M13-C/value
    producer: run-rust-compiler-repair-corpus
    command_row_id: COMMAND_ROW_ID(run-rust-compiler-repair-corpus)
    expected_exit: 1
    expected_failure: RUST_REPAIR_FILE_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 37
    mutation_id: M14-A
    logical_case_id: M14
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M14-A
    operator: JCS_DELETE
    pointer: /targets/M14-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M14-A#/targets/M14-A/value
    producer: run-rust-compiler-repair-corpus
    command_row_id: COMMAND_ROW_ID(run-rust-compiler-repair-corpus)
    expected_exit: 1
    expected_failure: RUST_REPAIR_INCLUSION_MISSING
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 38
    mutation_id: M14-B
    logical_case_id: M14
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M14-B
    operator: JCS_REPLACE
    pointer: /targets/M14-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      SOURCE_ASSERTION
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M14-B#/targets/M14-B/value
    producer: run-rust-compiler-repair-corpus
    command_row_id: COMMAND_ROW_ID(run-rust-compiler-repair-corpus)
    expected_exit: 1
    expected_failure: RUST_REPAIR_INCLUSION_MISSING
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 39
    mutation_id: M14-C
    logical_case_id: M14
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M14-C
    operator: JCS_DUPLICATE
    pointer: /targets/M14-C/value
    byte_offset: null
    index_a: 2
    index_b: null
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M14-C#/targets/M14-C/value
    producer: run-rust-compiler-repair-corpus
    command_row_id: COMMAND_ROW_ID(run-rust-compiler-repair-corpus)
    expected_exit: 1
    expected_failure: RUST_REPAIR_INCLUSION_MISSING
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 40
    mutation_id: M14-D
    logical_case_id: M14
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M14-D
    operator: JCS_SWAP
    pointer: /targets/M14-D/value
    byte_offset: null
    index_a: 2
    index_b: 3
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M14-D#/targets/M14-D/value
    producer: run-rust-compiler-repair-corpus
    command_row_id: COMMAND_ROW_ID(run-rust-compiler-repair-corpus)
    expected_exit: 1
    expected_failure: RUST_REPAIR_INCLUSION_MISSING
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 41
    mutation_id: M15-A
    logical_case_id: M15
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M15-A
    operator: RESULT_REBIND
    pointer: /targets/M15-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      stdout bytes 4e6f6e650a to 536f6d650a
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M15-A#/targets/M15-A/value
    producer: run-rust-compiler-repair-corpus
    command_row_id: COMMAND_ROW_ID(run-rust-compiler-repair-corpus)
    expected_exit: 1
    expected_failure: RUST_REPAIR_REGRESSION_FAILED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 42
    mutation_id: M16-A
    logical_case_id: M16
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M16-A
    operator: RESULT_REBIND
    pointer: /targets/M16-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      parsed range [0,3) to [-1,2)
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M16-A#/targets/M16-A/value
    producer: run-rust-compiler-repair-corpus
    command_row_id: COMMAND_ROW_ID(run-rust-compiler-repair-corpus)
    expected_exit: 1
    expected_failure: RUST_REPAIR_REGRESSION_FAILED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 43
    mutation_id: M16-B
    logical_case_id: M16
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M16-B
    operator: JCS_DELETE
    pointer: /targets/M16-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M16-B#/targets/M16-B/value
    producer: run-rust-compiler-repair-corpus
    command_row_id: COMMAND_ROW_ID(run-rust-compiler-repair-corpus)
    expected_exit: 1
    expected_failure: RUST_REPAIR_REGRESSION_FAILED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 44
    mutation_id: M17-A
    logical_case_id: M17
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M17-A
    operator: JCS_REPLACE
    pointer: /targets/M17-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      WIDENED_RANGE
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M17-A#/targets/M17-A/value
    producer: run-rust-compiler-repair-corpus
    command_row_id: COMMAND_ROW_ID(run-rust-compiler-repair-corpus)
    expected_exit: 1
    expected_failure: RUST_REPAIR_REGRESSION_FAILED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 45
    mutation_id: M18-A
    logical_case_id: M18
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M18-A
    operator: RESULT_REBIND
    pointer: /targets/M18-A/values/0
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      stage2 PASS to PASS and stage3 PASS to FAIL
    atomic_target_count: 2
    atomic_targets:
      - P330-G0-TARGET-M18-A#/targets/M18-A/values/0
      - P330-G0-TARGET-M18-A#/targets/M18-A/values/1
    producer: qualify-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(qualify-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_REPAIR_REGRESSION_FAILED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 46
    mutation_id: M18-B
    logical_case_id: M18
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M18-B
    operator: RESULT_REBIND
    pointer: /targets/M18-B/values/0
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      stage2 PASS to FAIL and stage3 PASS to PASS
    atomic_target_count: 2
    atomic_targets:
      - P330-G0-TARGET-M18-B#/targets/M18-B/values/0
      - P330-G0-TARGET-M18-B#/targets/M18-B/values/1
    producer: qualify-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(qualify-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_REPAIR_REGRESSION_FAILED
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 47
    mutation_id: M19-A
    logical_case_id: M19
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M19-A
    operator: JCS_DELETE
    pointer: /targets/M19-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M19-A#/targets/M19-A/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_CROSS_CELL_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 48
    mutation_id: M19-B
    logical_case_id: M19
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M19-B
    operator: POLICY_REBIND
    pointer: /targets/M19-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      DIGEST_ONLY
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M19-B#/targets/M19-B/value
    producer: qualify-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(qualify-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_CROSS_CELL_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 49
    mutation_id: M19-C
    logical_case_id: M19
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M19-C
    operator: JCS_DELETE
    pointer: /targets/M19-C/values/0
    byte_offset: null
    index_a: null
    index_b: null
    payload: null
    atomic_target_count: 2
    atomic_targets:
      - P330-G0-TARGET-M19-C#/targets/M19-C/values/0
      - P330-G0-TARGET-M19-C#/targets/M19-C/values/1
    producer: qualify-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(qualify-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_CROSS_CELL_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 50
    mutation_id: M20-A
    logical_case_id: M20
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M20-A
    operator: EDGE_REBIND
    pointer: /targets/M20-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      a V2 output
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M20-A#/targets/M20-A/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_STALE_REPORT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 51
    mutation_id: M20-B
    logical_case_id: M20
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M20-B
    operator: EDGE_REBIND
    pointer: /targets/M20-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      a V2 equality receipt
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M20-B#/targets/M20-B/value
    producer: qualify-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(qualify-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_STALE_REPORT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 52
    mutation_id: M20-C
    logical_case_id: M20
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M20-C
    operator: EDGE_REBIND
    pointer: /targets/M20-C/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      its old toolchain binding
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M20-C#/targets/M20-C/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: MATERIALIZATION_STALE_TOOLCHAIN
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 53
    mutation_id: M20-D
    logical_case_id: M20
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M20-D
    operator: EDGE_REBIND
    pointer: /targets/M20-D/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      its old toolchain binding
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M20-D#/targets/M20-D/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: RUST_STALE_REPORT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 54
    mutation_id: M20-E
    logical_case_id: M20
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M20-E
    operator: EDGE_REBIND
    pointer: /targets/M20-E/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      its old toolchain binding
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M20-E#/targets/M20-E/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: RUST_STALE_REPORT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 55
    mutation_id: M20-F
    logical_case_id: M20
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M20-F
    operator: EDGE_REBIND
    pointer: /targets/M20-F/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      its old toolchain binding
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M20-F#/targets/M20-F/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: RUST_STALE_REPORT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 56
    mutation_id: M20-G
    logical_case_id: M20
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M20-G
    operator: EDGE_REBIND
    pointer: /targets/M20-G/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      its old toolchain binding
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M20-G#/targets/M20-G/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: RUST_STALE_REPORT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 57
    mutation_id: M20-H
    logical_case_id: M20
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M20-H
    operator: EDGE_REBIND
    pointer: /targets/M20-H/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      its old toolchain binding
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M20-H#/targets/M20-H/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: RUST_STALE_REPORT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 58
    mutation_id: M20-I
    logical_case_id: M20
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M20-I
    operator: EDGE_REBIND
    pointer: /targets/M20-I/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      its old toolchain binding
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M20-I#/targets/M20-I/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: RUST_STALE_REPORT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 59
    mutation_id: M20-J
    logical_case_id: M20
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M20-J
    operator: EDGE_REBIND
    pointer: /targets/M20-J/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      its old toolchain binding
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M20-J#/targets/M20-J/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: RUST_STALE_REPORT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 60
    mutation_id: M21-A
    logical_case_id: M21
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M21-A
    operator: JCS_INSERT
    pointer: /targets/M21-A/value
    byte_offset: null
    index_a: 0
    index_b: null
    payload: >-
      one unstable language feature into rustc argv
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M21-A#/targets/M21-A/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_FEATURE_WIDENING
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 61
    mutation_id: M21-B
    logical_case_id: M21
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M21-B
    operator: JCS_INSERT
    pointer: /targets/M21-B/value
    byte_offset: null
    index_a: 0
    index_b: null
    payload: >-
      one unstable library feature into rustc argv
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M21-B#/targets/M21-B/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_FEATURE_WIDENING
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 62
    mutation_id: M21-C
    logical_case_id: M21
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M21-C
    operator: JCS_INSERT
    pointer: /targets/M21-C/value
    byte_offset: null
    index_a: 0
    index_b: null
    payload: >-
      one unstable Cargo feature into Cargo argv
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M21-C#/targets/M21-C/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_FEATURE_WIDENING
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 63
    mutation_id: M21-D
    logical_case_id: M21
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M21-D
    operator: JCS_INSERT
    pointer: /targets/M21-D/value
    byte_offset: null
    index_a: 0
    index_b: null
    payload: >-
      one unstable target feature into rustc argv
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M21-D#/targets/M21-D/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_FEATURE_WIDENING
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 64
    mutation_id: M22-A
    logical_case_id: M22
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M22-A
    operator: JCS_REPLACE
    pointer: /targets/M22-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      1.97
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M22-A#/targets/M22-A/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_PIN_POLICY_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 65
    mutation_id: M22-B
    logical_case_id: M22
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M22-B
    operator: JCS_REPLACE
    pointer: /targets/M22-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      >=1.97.1
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M22-B#/targets/M22-B/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_PIN_POLICY_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 66
    mutation_id: M22-C
    logical_case_id: M22
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M22-C
    operator: JCS_REPLACE
    pointer: /targets/M22-C/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      stable
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M22-C#/targets/M22-C/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_PIN_POLICY_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 67
    mutation_id: M22-D
    logical_case_id: M22
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M22-D
    operator: JCS_REPLACE
    pointer: /targets/M22-D/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      nightly
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M22-D#/targets/M22-D/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_PIN_POLICY_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 68
    mutation_id: M23-A
    logical_case_id: M23
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M23-A
    operator: JCS_REPLACE
    pointer: /targets/M23-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      A8-AUTHORING
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M23-A#/targets/M23-A/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: A8_PRODUCT_BINDING_KIND_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 69
    mutation_id: M23-B
    logical_case_id: M23
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M23-B
    operator: JCS_REPLACE
    pointer: /targets/M23-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      a nonnull binding
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M23-B#/targets/M23-B/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: A8_PRODUCT_BINDING_KIND_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 70
    mutation_id: M24-A
    logical_case_id: M24
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M24-A
    operator: JCS_REPLACE
    pointer: /targets/M24-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      1
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M24-A#/targets/M24-A/value
    producer: publish-a8-product-binding
    command_row_id: COMMAND_ROW_ID(publish-a8-product-binding)
    expected_exit: 1
    expected_failure: A8_PRODUCT_REVIEW_INCOMPLETE
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 71
    mutation_id: M24-B
    logical_case_id: M24
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M24-B
    operator: JCS_REPLACE
    pointer: /targets/M24-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      1
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M24-B#/targets/M24-B/value
    producer: publish-a8-product-binding
    command_row_id: COMMAND_ROW_ID(publish-a8-product-binding)
    expected_exit: 1
    expected_failure: A8_PRODUCT_REVIEW_INCOMPLETE
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 72
    mutation_id: M25-A
    logical_case_id: M25
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M25-A
    operator: JCS_REPLACE
    pointer: /targets/M25-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      its subject producer ID
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M25-A#/targets/M25-A/value
    producer: publish-a8-product-binding
    command_row_id: COMMAND_ROW_ID(publish-a8-product-binding)
    expected_exit: 1
    expected_failure: A8_PRODUCT_REVIEW_INCOMPLETE
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 73
    mutation_id: M25-B
    logical_case_id: M25
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M25-B
    operator: JCS_REPLACE
    pointer: /targets/M25-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      the publisher ID
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M25-B#/targets/M25-B/value
    producer: publish-a8-product-binding
    command_row_id: COMMAND_ROW_ID(publish-a8-product-binding)
    expected_exit: 1
    expected_failure: A8_PRODUCT_REVIEW_INCOMPLETE
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 74
    mutation_id: M26-A
    logical_case_id: M26
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M26-A
    operator: BYTE_XOR
    pointer: /targets/M26-A/value
    byte_offset: 0
    index_a: null
    index_b: null
    payload: 1
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M26-A#/targets/M26-A/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: A8_PRODUCT_BINDING_STALE
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 75
    mutation_id: M27-A
    logical_case_id: M27
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M27-A
    operator: JCS_REPLACE
    pointer: /targets/M27-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      SOURCE_CAPTURE
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M27-A#/targets/M27-A/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_STALE_REPORT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 76
    mutation_id: M27-B
    logical_case_id: M27
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M27-B
    operator: JCS_REPLACE
    pointer: /targets/M27-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      QUALIFICATION
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M27-B#/targets/M27-B/value
    producer: validate-a8-product-binding
    command_row_id: COMMAND_ROW_ID(validate-a8-product-binding)
    expected_exit: 1
    expected_failure: RUST_STALE_REPORT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 77
    mutation_id: M28-A
    logical_case_id: M28
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M28-A
    operator: JCS_DELETE
    pointer: /targets/M28-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: null
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M28-A#/targets/M28-A/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_DIRTY_SOURCE_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 78
    mutation_id: M29-A
    logical_case_id: M29
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M29-A
    operator: JCS_REPLACE
    pointer: /targets/M29-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      its limit plus one and retain output
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M29-A#/targets/M29-A/value
    producer: qualify-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(qualify-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_RESOURCE_LIMIT
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 79
    mutation_id: M30-A
    logical_case_id: M30
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M30-A
    operator: POLICY_REBIND
    pointer: /targets/M30-A/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      FALLBACK_RUST_1_97_0
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M30-A#/targets/M30-A/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_PIN_POLICY_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 80
    mutation_id: M30-B
    logical_case_id: M30
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M30-B
    operator: POLICY_REBIND
    pointer: /targets/M30-B/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      REFRESH_LATEST_STABLE
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M30-B#/targets/M30-B/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_PIN_POLICY_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 81
    mutation_id: M30-C
    logical_case_id: M30
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M30-C
    operator: POLICY_REBIND
    pointer: /targets/M30-C/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      PROMPT_USER
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M30-C#/targets/M30-C/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_PIN_POLICY_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
  - ordinal: 82
    mutation_id: M30-D
    logical_case_id: M30
    base_fixture_binding: P330-G0-BASE
    target_binding: P330-G0-TARGET-M30-D
    operator: POLICY_REBIND
    pointer: /targets/M30-D/value
    byte_offset: null
    index_a: null
    index_b: null
    payload: >-
      IMPLEMENTER_SELECTS_PIN
    atomic_target_count: 1
    atomic_targets:
      - P330-G0-TARGET-M30-D#/targets/M30-D/value
    producer: validate-native-bootstrap-capsule
    command_row_id: COMMAND_ROW_ID(validate-native-bootstrap-capsule)
    expected_exit: 1
    expected_failure: RUST_PIN_POLICY_MISMATCH
    receipt_schema: failure-receipt.v1
    publication_assertion: NO_ACCEPTING_ARTIFACT
    row_id: ID(section-9.2,expanded-row-without-row_id)
```

The YAML has 83 distinct mutation IDs, ordinals zero through 82, and no
implicit defaults. Each engine expands the two deterministic ID expressions,
reproduces identical JCS and executes each row against both validators. The
planned result is exactly 166 agreeing FailureReceiptV1 values and zero new
accepting artifacts. This remains a static executable contract until G0.


### 19.3 Mutation acceptance

Both validators execute all 83 rows in registry order from fresh copies of the
same positive fixture. They must produce 166 MutationReceiptV1 values, exact
mapped failure classes, exit status 1, zero class disagreement, zero missing
row, zero extra row, zero accepted artifact, and zero publication.

Changing a transform, target, producer, expected class, receipt schema,
publication assertion, case count, execution count, order, or registry domain
invalidates G0, both review sets, qualification, and every accepted consumer.
It emits NATIVE_MUTATION_REGISTRY_MISMATCH.

## 20. Closed failure-class registry

Every producer and validator emits exactly one of these classes:

    SOURCE_REDIRECT_UNLISTED
    SOURCE_INDEX_ROW_AMBIGUOUS
    SOURCE_INDEX_ROW_DIGEST_MISMATCH
    SOURCE_INDEX_ROW_YANKED
    SOURCE_ARTIFACT_SIZE_MISMATCH
    SOURCE_ARTIFACT_DIGEST_MISMATCH
    SOURCE_VCS_REF_RETARGETED
    SOURCE_VCS_COMMIT_TREE_MISMATCH
    SOURCE_AUTHORITY_DOWNGRADE
    SOURCE_SIGNATURE_INVALID
    SOURCE_ATTESTATION_INVALID
    CAPTURE_DEBIAN_CLOSURE_AMBIGUOUS
    CAPSULE_STAGE0_SOURCE_GAP
    CAPSULE_GO_BOOTSTRAP_UNSUPPORTED
    NATIVE_SCHEMA_MISMATCH
    NATIVE_ID_PREIMAGE_MISMATCH
    NATIVE_COMMAND_SOURCE_REGISTRY_MISMATCH
    NATIVE_MUTATION_REGISTRY_MISMATCH
    NATIVE_BUILD_DAG_MISMATCH
    NATIVE_HOST_PAIR_MISMATCH
    RUST_SOURCE_IDENTITY_MISMATCH
    RUST_MANIFEST_SIGNATURE_INVALID
    RUST_TREE_INVALID
    RUST_TREE_INDEPENDENCE_MISMATCH
    RUST_STAGE0_MISMATCH
    RUST_VENDOR_CLOSURE_MISMATCH
    RUST_PATCH_SET_MISMATCH
    RUST_CAUSAL_BINARY_SEED
    RUST_OLD_NIGHTLY_REUSE
    RUST_SOURCE_LOCK_SUBSTITUTION
    RUST_LLVM_GITLINK_MISMATCH
    RUST_REPAIR_COMMIT_MISMATCH
    RUST_REPAIR_FILE_MISMATCH
    RUST_REPAIR_INCLUSION_MISSING
    RUST_REPAIR_REGRESSION_FAILED
    RUST_FEATURE_WIDENING
    RUST_PIN_POLICY_MISMATCH
    RUST_DIRTY_SOURCE_MISMATCH
    RUST_STALE_REPORT
    RUST_STAGE_EQUALITY_MISMATCH
    RUST_CROSS_CELL_MISMATCH
    RUST_OUTPUT_MANIFEST_MISMATCH
    RUST_RESOURCE_LIMIT
    A8_PRODUCT_BINDING_KIND_MISMATCH
    A8_PRODUCT_BINDING_STALE
    A8_PRODUCT_REVIEW_INCOMPLETE
    A8_PRODUCT_LOCK_TIMEOUT
    A8_PRODUCT_LOCK_IDENTITY_MISMATCH
    A8_PRODUCT_PUBLICATION_IO_FAILED
    A8_PRODUCT_PUBLICATION_CONFLICT
    A8_PRODUCT_PUBLICATION_RECOVERY_FAILED
    A8_PRODUCT_GENERATION_EXHAUSTED
    A8_PRODUCT_POINTER_STALE
    TOOLCHAIN_LOCK_V3_MISMATCH
    MATERIALIZATION_STALE_TOOLCHAIN

An enum token outside this set is itself NATIVE_SCHEMA_MISMATCH. A producer
may emit only the subset frozen in its section 15 registry row. A mutation
passes only when both validators emit the one mapped class in section 19.

## 21. Capsule-keyed immutable publication protocol

### 21.1 Path grammar and ownership

The canonical publication root is:

    docs/release/v1_0/a8-product-publication

Its closed children are:

    claims
    generations
    pointers
    current.v1.json
    publication.lock.v1

The publisher staging root is:

    reports/v1_0/provenance/native-toolchain-v3/publication-staging

The controller opens publication_root once, validates it, and passes the same
read-write directory descriptor capability to every publisher. The permanent
lock child name relative to that descriptor is:

    publication.lock.v1

No publisher resolves publication_root or the lock child from a namespace
path after receiving that capability.

For capsule_id C and generation G, paths are constructed by exact byte
concatenation:

    claim_directory =
      publication_root || "/claims/sha256/" ||
      C[0:2] || "/" || C

    generation_name =
      zero_pad_decimal(G, 20) || ".v1.json"

    generation_path =
      publication_root || "/generations/" || generation_name

    immutable_pointer_path =
      publication_root || "/pointers/" || generation_name

    current_pointer_path =
      publication_root || "/current.v1.json"

    attempt_directory =
      staging_root || "/attempt-" || attempt_id

    staged_generation_path =
      attempt_directory || "/generation-record.v1.json.tmp"

    staged_claim_directory =
      attempt_directory || "/claim.v1.tmp"

    staged_immutable_pointer_path =
      attempt_directory || "/immutable-pointer.v1.json.tmp"

    staged_current_pointer_path =
      attempt_directory || "/current-pointer.v1.json.tmp"

zero_pad_decimal accepts nonzero U53 and emits exactly twenty ASCII decimal
digits. C and attempt_id are Sha256. No slash, symlink, alias, alternate root,
or implementation-selected filename is accepted.

The claim directory contains exactly:

    binding.v3.json
    acceptance-receipt.v1.json
    claim.v1.json

An extra child rejects the claim. All three files are regular mode 0644, have
one link, and are on the same filesystem as the claim parent. The claim
directory and every parent are opened descriptor-relative with no symlink.

attempt_directory and staged_claim_directory are mode 0700 and owned by the
release uid. The four staged file children are regular mode 0644, link count
one, and on the publication-root filesystem. staged_claim_directory contains
only binding.v3.json, acceptance-receipt.v1.json, and claim.v1.json. Renaming
that nested directory never consumes attempt_directory, so both pointer temps
remain reachable for later stages.

The publisher is the sole owner of staging, generation allocation, immutable
claim install, immutable generation-pointer install, and current-pointer
update. It does not own candidate, review, source, build, equality, or
qualification bytes.

### 21.2 Publication schemas

ClaimTargetV1 has exactly:

    schema capsule_id binding_id generation claim_directory binding_path
    acceptance_receipt_path

PointerTargetV1 has exactly:

    schema generation immutable_pointer_path current_pointer_path
    predecessor_pointer_id target_id

predecessor_pointer_id is Nullable Sha256 and is null only for the first
pointer. These target objects appear in A8ProductAcceptanceReceiptV1 and do
not refer to the later claim or pointer IDs, so no identity cycle exists.

PublicationGenerationV1 has exactly:

    schema decision_id generation capsule_id candidate_binding_id
    predecessor_pointer_id owner_attempt_id generation_state
    source_digest_set limits nonclaims generation_id

generation_state is RESERVED. Reservation records are immutable. A reserved
generation may remain unused after a crash; it is never reused. Gaps are legal
and identity-bearing.

A8ProductPublicationClaimV1 has exactly:

    schema decision_id capsule_id binding_id binding_sha256
    acceptance_receipt_id acceptance_receipt_sha256 generation
    generation_record claim_target pointer_target publisher publisher_sha256
    source_digest_set limits nonclaims claim_id

The complete claim embeds both target objects. Its capsule_id equals the
candidate capsule. Its binding_id and binding_sha256 equal the installed
binding. Its generation equals the generation record.

A8ProductPublicationPointerV1 has exactly:

    schema decision_id generation capsule_id binding_id claim_directory
    claim_id binding_path binding_sha256 acceptance_receipt_path
    acceptance_receipt_id predecessor_pointer_id source_digest_set
    pointer_id

Every path equals the section 21.1 construction. predecessor_pointer_id equals
the pointer observed under the lock or is null for first publication.

PublicationStepRowV1 has exactly:

    ordinal step_kind target_path bytes sha256 write_complete fsync_complete
    readback_complete install_complete parent_fsync_complete

Each Boolean is true only after the corresponding syscall and exact readback
succeed. A step not reached is absent from a failed receipt; step_count states
the exact prefix reached.

LockIdentityV1 has exactly:

    schema publication_root_capability_id root_mount_id root_device
    root_inode lock_name lock_device lock_inode lock_link_count parent_device
    parent_inode range_start range_length owner_uid mode permanent_no_replace
    lock_id

root_mount_id, root_device, root_inode, lock_device, lock_inode, parent_device,
and parent_inode are U53 observations from already opened descriptors.
lock_name is publication.lock.v1. lock_link_count is exactly 1. range_start and
range_length are zero, the OFD whole-file range. owner_uid is U32. mode is 384,
the decimal encoding of 0600. permanent_no_replace is true. The controller
supplies one publication_root_capability_id to all writers.

TransactionOutcomeV1 has exactly:

    kind claim pointer failure failure_stage canonical_change_count

kind is CREATED, EQUAL_REPLAY, UNEQUAL_CONFLICT, RECOVERED, or FAILED. claim
and pointer are complete ObjectBindingV1 values only for CREATED,
EQUAL_REPLAY, or RECOVERED. UNEQUAL_CONFLICT has one conflict failure, both
bindings null, and canonical_change_count zero. FAILED has one nonnull
FailureReceiptV1, both bindings null, and no accepting canonical change.

The failure-to-outcome map is exact:

| Event | Outcome | Failure class |
| --- | --- | --- |
| lock wait timeout | FAILED | A8_PRODUCT_LOCK_TIMEOUT |
| lock identity drift | FAILED | A8_PRODUCT_LOCK_IDENTITY_MISMATCH |
| generation exhaustion | FAILED | A8_PRODUCT_GENERATION_EXHAUSTED |
| write or short write | FAILED | A8_PRODUCT_PUBLICATION_IO_FAILED |
| file or directory fsync | FAILED | A8_PRODUCT_PUBLICATION_IO_FAILED |
| readback or digest mismatch | FAILED | A8_PRODUCT_PUBLICATION_IO_FAILED |
| rename or no-replace error | FAILED | A8_PRODUCT_PUBLICATION_IO_FAILED |
| stale predecessor pointer | FAILED | A8_PRODUCT_POINTER_STALE |
| malformed crash residue | FAILED | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| unequal existing claim | UNEQUAL_CONFLICT | A8_PRODUCT_PUBLICATION_CONFLICT |

No listed failure may serialize CREATED, EQUAL_REPLAY, or RECOVERED.

A8ProductPublicationTransactionReceiptV1 has exactly:

    schema decision_id attempt_id publisher publisher_sha256 candidate
    capsule_id binding_id lock_identity predecessor_pointer generation
    generation_record attempt_directory staging_state step_count steps outcome
    limits nonclaims receipt_id

lock_identity is a complete LockIdentityV1. outcome is a complete
TransactionOutcomeV1. steps are the reached prefix of PublicationStepRowV1
values owned only by this transaction schema.

PointerTargetV1 uses ID key target_id and domain
tetra.release.a8-product-pointer-target.v1.
PublicationGenerationV1 uses generation_id and domain
tetra.release.a8-product-publication-generation.v1.
A8ProductPublicationClaimV1 uses claim_id and domain
tetra.release.a8-product-publication-claim.v1.
A8ProductPublicationPointerV1 uses pointer_id and domain
tetra.release.a8-product-publication-pointer.v1.
LockIdentityV1 uses lock_id and domain
tetra.release.a8-product-publication-lock.v1.
A8ProductPublicationTransactionReceiptV1 uses receipt_id and domain
tetra.release.a8-product-publication-transaction.v1.

### 21.3 Lock and preflight

Before any publisher starts, the one controller provisions
publication.lock.v1 exactly once relative to its validated publication-root fd
with O_CREAT, O_EXCL, O_RDWR, O_CLOEXEC, O_NOFOLLOW, and mode 0600. It fsyncs
the child and root. The child is permanent and is never renamed, linked,
unlinked, truncated, or replaced.

Every publisher receives a duplicate of that same root open-file description.
It opens publication.lock.v1 only with openat on that fd and:

    O_RDWR
    O_CLOEXEC
    O_NOFOLLOW

It constructs LockIdentityV1 from fstatfs and fstat of the root, lock, and
parent descriptors. It requires the frozen device, inode, mount, owner, mode,
link-count-one, and no-replace values. It takes one exclusive OFD write lock
over bytes 0 through EOF with F_OFD_SETLKW. A monotonic 60-second timer may
interrupt only with A8_PRODUCT_LOCK_TIMEOUT and outcome FAILED. The fd stays
open through final parent and transaction-receipt fsync.

Under the lock, the publisher:

1. opens all canonical parent directories descriptor-relative;
2. rejects symlinks, writable aliases, unexpected owners, and mount drift;
3. reads current.v1.json twice and requires equal bytes and ID if it exists;
4. opens the referenced immutable pointer, claim, binding, and receipt;
5. recomputes every digest, object ID, path, source set, and generation;
6. validates the candidate and both review sets with the independent validator;
7. requires capsule_id and binding_id equality through every embedded object;
8. checks the capsule-keyed claim path for an existing directory;
9. classifies and recovers any interrupted owned transaction by section 21.7;
   and
10. performs equal replay, unequal conflict, or new allocation as specified
    below.

Immediately before canonical install and immediately before lock release, it
recomputes LockIdentityV1 from the still-open descriptors and requires exact
byte equality. Namespace path substitution, bind mount, rename, unlink,
replacement inode, extra hardlink, changed parent, or another root descriptor
emits A8_PRODUCT_LOCK_IDENTITY_MISMATCH with outcome FAILED and no accepting
canonical change.

The lock serializes writers only. Readers never take it and accept only through
the double-read protocol in section 21.8.

### 21.4 Equal replay and unequal conflict

After crash-state recovery, if the capsule-keyed claim exists, the publisher
opens all three children and recomputes their IDs.

An equal replay requires exact byte equality for binding, acceptance receipt,
claim, immutable generation pointer, and current pointer target. It writes no
generation, claim, pointer, or canonical byte. It emits outcome EQUAL_REPLAY
and a new task-owned transaction receipt only.

If the existing claim names the same capsule_id but any binding, receipt,
source set, claim, or pointer byte differs, the publisher emits:

    A8_PRODUCT_PUBLICATION_CONFLICT

The outcome is UNEQUAL_CONFLICT, exit status is 1, and no canonical file or
directory changes.

If current.v1.json names another capsule under this decision ID, publication
also returns UNEQUAL_CONFLICT. A different capsule requires a reviewed
versioned successor and cannot race this decision.

### 21.5 Generation allocation and attempt creation

Under the descriptor-rooted lock, the owner validates every regular generation
record and chooses one plus the greatest generation. With no record, it chooses
1. A greatest value of 9007199254740991 emits
A8_PRODUCT_GENERATION_EXHAUSTED with outcome FAILED.

Before writing a generation record, the owner creates attempt_directory with
mkdirat, mode 0700, and exclusive release-uid ownership. It creates the nested
staged_claim_directory with the same mode. Any preexisting attempt path after
recovery emits A8_PRODUCT_PUBLICATION_RECOVERY_FAILED with outcome FAILED.

It writes PublicationGenerationV1 only to staged_generation_path with
O_CREAT, O_EXCL, O_NOFOLLOW, and mode 0644. It fsyncs, full-reads, rehashes,
and fsyncs attempt_directory. It installs the record at generation_path with:

    renameat2(RENAME_NOREPLACE)

It fsyncs generations and reads the installed record again. EEXIST permits only
byte-equal replay. Unequal bytes emit A8_PRODUCT_PUBLICATION_CONFLICT. An
installed record reserves its generation permanently.

### 21.6 Exact staging states and transaction order

StagingStateV1 is a closed enum with these exact states and child sets:

| State | Generation temp | Claim dir | Immutable temp | Current temp |
| --- | --- | --- | --- | --- |
| ATTEMPT_CREATED | absent | empty | absent | absent |
| GENERATION_WRITTEN | present | empty | absent | absent |
| GENERATION_INSTALLED | absent | empty | absent | absent |
| BINDING_WRITTEN | absent | binding | absent | absent |
| RECEIPT_WRITTEN | absent | binding, receipt | absent | absent |
| CLAIM_WRITTEN | absent | three files | absent | absent |
| CLAIM_INSTALLED | absent | absent | absent | absent |
| IMMUTABLE_WRITTEN | absent | absent | present | absent |
| IMMUTABLE_INSTALLED | absent | absent | absent | absent |
| CURRENT_WRITTEN | absent | absent | absent | present |
| CURRENT_INSTALLED | absent | absent | absent | absent |
| TRANSACTION_DURABLE | absent | absent | absent | absent |
| ATTEMPT_CLEANED | no attempt directory | no attempt directory | no | no |

Every present file is mode 0644, release-uid owned, regular, link count one,
and exact-readback complete. Both directories are mode 0700. An extra,
missing, wrong-type, wrong-mode, wrong-owner, wrong-link, or out-of-state child
emits A8_PRODUCT_PUBLICATION_RECOVERY_FAILED with outcome FAILED.

The exact transaction order is:

1. create and fsync attempt_directory and staged_claim_directory;
2. write, fsync, read back, and install the generation record;
3. fsync generations and read back the installed generation;
4. write, fsync, and read back staged claim binding.v3.json;
5. write, fsync, and read back acceptance-receipt.v1.json;
6. construct, write, fsync, and read back claim.v1.json;
7. fsync staged_claim_directory and attempt_directory;
8. rename staged_claim_directory to claim_directory with RENAME_NOREPLACE;
9. fsync the claim parent and read back all three installed files;
10. construct, write, fsync, and read staged_immutable_pointer_path;
11. install it at immutable_pointer_path with RENAME_NOREPLACE;
12. fsync pointers and read back the immutable pointer;
13. construct, write, fsync, and read staged_current_pointer_path;
14. install a first current pointer with RENAME_NOREPLACE, or revalidate the
    predecessor and atomically rename the complete temp over current.v1.json;
15. fsync publication_root and read current.v1.json twice;
16. recompute LockIdentityV1 and the complete accepted closure;
17. write and fsync the transaction receipt and its report parent;
18. remove only the now-empty attempt_directory and fsync staging_root; and
19. recompute LockIdentityV1 and release the lock.

Each write, fsync, readback, rename, install, cleanup, and parent fsync appends
one PublicationStepRowV1. The receipt's step_count, steps, staging_state, and
outcome serialize the exact reached prefix. A nested claim rename leaves
attempt_directory and both pointer temp names available.

### 21.7 Crash cuts, failures, cleanup, and recovery

A static crash vector exists after lock acquisition and after every numbered
step, file write, file fsync, directory fsync, readback, rename, and cleanup.
It is not runtime evidence. The future gate executes every cut before and after
first publication with digest-bound binaries and fixtures.

On reacquisition of the same LockIdentityV1, recovery opens attempt_directory
descriptor-relative and requires exactly one StagingStateV1 child set. It then:

1. resumes ATTEMPT_CREATED or GENERATION_WRITTEN at generation validation;
2. resumes GENERATION_INSTALLED through CLAIM_WRITTEN at the first absent claim
   child after validating every present byte;
3. resumes CLAIM_INSTALLED at immutable-pointer construction;
4. resumes IMMUTABLE_WRITTEN after exact temp validation;
5. resumes IMMUTABLE_INSTALLED at current-pointer construction;
6. resumes CURRENT_WRITTEN after predecessor revalidation;
7. validates the complete closure for CURRENT_INSTALLED or
   TRANSACTION_DURABLE and emits RECOVERED;
8. retains every equal canonical object byte-for-byte; and
9. emits FAILED for every malformed, unequal, extra, stale, or unowned state.

Recovery never removes or replaces a canonical generation, claim, or immutable
pointer and never rolls current.v1.json backward. Cleanup touches only the
validated attempt directory after a durable transaction receipt. A crash that
prevents its original receipt causes recovery to write one exact receipt.
Every FAILED outcome has one failure class from section 20, null claim and
pointer bindings, and zero false accepting publication.

At every cut, a reader sees the complete old pointer or one complete new
pointer. A reserved generation, installed unpointed claim, pointer temp, report,
or attempt child is noncurrent and cannot be accepted.
### 21.8 Reader protocol

A reader:

1. opens publication_root and current.v1.json descriptor-relative;
2. reads the pointer completely and recomputes pointer_id;
3. opens immutable_pointer_path and requires exact byte equality;
4. opens the capsule-keyed claim directory without following symlinks;
5. reads claim, binding, and acceptance receipt completely;
6. recomputes every digest, ID, source set, generation, and target path;
7. requires the binding capsule_id and all signature object bytes to match;
8. rereads current.v1.json from a new read-only file description; and
9. accepts only when both pointer reads are byte-equal.

A changed pointer causes a full retry from step 1. The retry cap is four.
After four changes, the reader returns A8_PRODUCT_POINTER_STALE. It never
accepts an unpointed claim, reserved generation, staging file, report path,
symlink, digest-only reference, or partial object.

### 21.9 Static concurrency and crash expected vectors

This record freezes an unexecuted static expected vector. It is not a runtime
test receipt, publication result, or evidence that a publisher executable
exists. Only the future digest-bound publication gate may run 32 concurrent
publisher processes with the same candidate, source set, fixture bytes, and
publication-root descriptor capability. Its required results are:

    created_count=1
    equal_replay_count=31
    unequal_conflict_count=0
    claim_directory_count=1
    generation_pointer_count=1
    current_pointer_count=1
    immutable_byte_change_count=0
    partial_visibility_count=0

A future second race changes one binding byte while retaining the capsule key.
Its expected result is one existing accepted claim, at least one
UNEQUAL_CONFLICT, zero canonical byte changes, and zero second pointer.

The future gate runs every crash cut once before and once after first
publication. The expected reader states are the complete old pointer or the
complete new pointer. Equal retry is idempotent. Unequal retry is a typed
conflict. No test may rely on process timing, random names, sleep, or cleanup
of canonical bytes. Until all fourteen sources and runtime receipts exist,
the only valid author statement is STATIC_VECTOR_CONSTRUCTIBLE.

## 22. Canonical paths and output ownership

### 22.1 Existing current inputs

The current-byte inputs are:

    docs/architecture/native_toolchain_capsule_v2.md
    docs/architecture/security_supply_chain_v1.md
    docs/architecture/surface_host_capability_bootstrap_v1.md
    docs/architecture/surface_execution_and_evidence_v1.md
    docs/architecture/linux_x64_control_flow_security_profile_v1.md
    docs/architecture/actor_runtime_integrated_v1.md
    docs/architecture/actor_runtime_v1.md
    docs/architecture/actor_task_entry_abi_v1.md
    docs/contracts/actors/remote-semantic-ir-causal-sources.v3.json
    docs/release/v1_0/technical_decision_ledger.md
    docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md

Existing bytes do not imply V3 integration or acceptance.

### 22.2 New canonical architecture and schema paths

The future canonical architecture path is:

    docs/architecture/native_toolchain_capsule_v3.md

It must be a faithful canonical integration of this reviewed candidate. It
cannot weaken, summarize away, or redirect an implementer to P318.

The complete dedicated identity-schema set has exactly 90 paths:

1. docs/contracts/release/artifact-binding.v1.schema.json
2. docs/contracts/release/source-file-binding.v1.schema.json
3. docs/contracts/release/object-binding.v1.schema.json
4. docs/contracts/release/architecture-decision-binding.v1.schema.json
5. docs/contracts/release/fd-map-row.v1.schema.json
6. docs/contracts/release/environment-row.v1.schema.json
7. docs/contracts/release/source-digest-row.v1.schema.json
8. docs/contracts/release/source-digest-set.v1.schema.json
9. docs/contracts/release/limit-profile.v1.schema.json
10. docs/contracts/release/nonclaim-set.v1.schema.json
11. docs/contracts/release/failure-receipt.v1.schema.json
12. docs/contracts/release/validation-report.v1.schema.json
13. docs/contracts/release/validation-check-row.v1.schema.json
14. docs/contracts/release/native-bootstrap-source-lock.v2.schema.json
15. docs/contracts/release/native-bootstrap-source-row.v2.schema.json
16. docs/contracts/release/source-redirect-row.v1.schema.json
17. docs/contracts/release/authentication-object.v1.schema.json
18. docs/contracts/release/capture-receipt.v1.schema.json
19. docs/contracts/release/capture-source-row.v1.schema.json
20. docs/contracts/release/transport-observation-row.v1.schema.json
21. docs/contracts/release/rust-extracted-tree.v1.schema.json
22. docs/contracts/release/rust-tree-entry-row.v1.schema.json
23. docs/contracts/release/rust-stage0-binding.v1.schema.json
24. docs/contracts/release/rust-vendored-closure.v1.schema.json
25. docs/contracts/release/rust-vendor-package-row.v1.schema.json
26. docs/contracts/release/rust-build-script-row.v1.schema.json
27. docs/contracts/release/rust-vendor-checksum-row.v1.schema.json
28. docs/contracts/release/forbidden-lookup-row.v1.schema.json
29. docs/contracts/release/native-patch-set.v1.schema.json
30. docs/contracts/release/native-patch-row.v1.schema.json
31. docs/contracts/release/rust-metadata-receipt.v1.schema.json
32. docs/contracts/release/rust-repair-corpus.v1.schema.json
33. docs/contracts/release/rust-repair-test-row.v1.schema.json
34. docs/contracts/release/rust-repair-receipt.v1.schema.json
35. docs/contracts/release/rust-repair-result-row.v1.schema.json
36. docs/contracts/release/phase-p-matrix.v3.schema.json
37. docs/contracts/release/phase-p-matrix-row.v3.schema.json
38. docs/contracts/release/native-bootstrap-recipe.v2.schema.json
39. docs/contracts/release/native-recipe-command-row.v2.schema.json
40. docs/contracts/release/native-recipe-test-row.v2.schema.json
41. docs/contracts/release/native-recipe-lane-row.v2.schema.json
42. docs/contracts/release/native-build-receipt.v2.schema.json
43. docs/contracts/release/native-command-dag-node.v2.schema.json
44. docs/contracts/release/native-command-dag-edge.v2.schema.json
45. docs/contracts/release/rust-bootstrap-binding.v2.schema.json
46. docs/contracts/release/go-bootstrap-binding.v2.schema.json
47. docs/contracts/release/resource-usage.v1.schema.json
48. docs/contracts/release/output-manifest.v2.schema.json
49. docs/contracts/release/output-entry-row.v2.schema.json
50. docs/contracts/release/output-lane-row.v2.schema.json
51. docs/contracts/release/equality-receipt.v2.schema.json
52. docs/contracts/release/equality-row.v2.schema.json
53. docs/contracts/release/qualification.v2.schema.json
54. docs/contracts/release/qualification-gate-row.v2.schema.json
55. docs/contracts/release/native-bootstrap-acquire.v1.schema.json
56. docs/contracts/release/acquire-seed-row.v1.schema.json
57. docs/contracts/release/acquire-node-row.v1.schema.json
58. docs/contracts/release/acquire-edge-row.v1.schema.json
59. docs/contracts/release/native-bootstrap-capsule.v2.schema.json
60. docs/contracts/release/toolchain-lock.v2.schema.json
61. docs/contracts/release/toolchain-lane-row.v2.schema.json
62. docs/contracts/release/full-read-receipt.v1.schema.json
63. docs/contracts/release/author-disjointness.v1.schema.json
64. docs/contracts/release/a8-product-review-subject.v1.schema.json
65. docs/contracts/release/a8-product-review-set.v1.schema.json
66. docs/contracts/release/a8-product-review.v1.schema.json
67. docs/contracts/release/review-finding-row.v1.schema.json
68. docs/contracts/release/mutation-receipt-set.v1.schema.json
69. docs/contracts/release/mutation-receipt.v1.schema.json
70. docs/contracts/release/acceptance-receipt.v1.schema.json
71. docs/contracts/release/accepted-a8-product-binding.v3.schema.json
72. docs/contracts/release/a8-technical-gate-record.v2.schema.json
73. docs/contracts/release/schema-validation-set.v1.schema.json
74. docs/contracts/release/schema-vector-row.v1.schema.json
75. docs/contracts/release/schema-result-row.v1.schema.json
76. docs/contracts/release/native-command-source-registry.v1.schema.json
77. docs/contracts/release/native-command-source-row.v1.schema.json
78. docs/contracts/release/go-build-binding.v1.schema.json
79. docs/contracts/release/python-interpreter-binding.v1.schema.json
80. docs/contracts/release/argv-profile.v1.schema.json
81. docs/contracts/release/argv-substitution.v1.schema.json
82. docs/contracts/release/command-io-row.v1.schema.json
83. docs/contracts/release/native-mutation-registry.v1.schema.json
84. docs/contracts/release/native-mutation-row.v1.schema.json
85. docs/contracts/release/a8-product-publication-lock.v1.schema.json
86. docs/contracts/release/a8-product-pointer-target.v1.schema.json
87. docs/contracts/release/a8-product-publication-generation.v1.schema.json
88. docs/contracts/release/a8-product-publication-claim.v1.schema.json
89. docs/contracts/release/a8-product-publication-pointer.v1.schema.json
90. docs/contracts/release/a8-product-publication-transaction.v1.schema.json

The ordinal order equals section 13. Every path owns exactly one identity
layout, and every identity layout has exactly one path. Nonidentity nested
types exist only as closed `$defs` in the five owners printed in section 13.
No shared anonymous owner or basename inference is permitted.

### 22.3 New canonical static instances

The static instance paths are:

    docs/release/v1_0/native-bootstrap-source-lock.v2.json
    docs/release/v1_0/rust-repair-corpus.v1.json
    docs/release/v1_0/native-bootstrap-patch-set.v1.json
    docs/release/v1_0/native-bootstrap-recipe.v2.json
    docs/release/v1_0/native-bootstrap-phase-p-matrix.v3.json
    docs/release/v1_0/native-command-source-registry.v1.json
    docs/release/v1_0/native-toolchain-mutation-registry.v1.json
    docs/release/v1_0/toolchain-lock.v2.json
    docs/release/v1_0/a8-technical-gate-record.v2.json

The source lock, command registry, and toolchain lock become evidence-bearing
instances only after their future observed byte fields are nonzero and
validated. Their paths are fixed now; their future content is not claimed.

The accepted binding, claim, generation, and pointer paths are derived only by
section 21. There is no second fixed accepted-binding file and no alias.

### 22.4 New implementation paths

The fourteen implementation paths are exactly the section 15 pair map.
The three Rust patch paths are exactly section 10.6. No recursive tools
directory, basename, alias, generated copy, workflow script, or deprecated
workflow verifier is an implementation source.

### 22.5 Generated evidence root

The generated root is:

    reports/v1_0/provenance/native-toolchain-v3

Its closed top-level children are:

    source-intel
    source-amd
    phase-c
    phase-p
    negative
    publication-staging
    qualification.v2.json
    acquire.v1.json
    architecture-review-set.v1.json
    production-review-set.v1.json
    acceptance-receipt.v1.json
    publication-transaction-receipt.v1.json

Failure classes are serialized values, never filesystem children. Failed
task-owned staging remains below publication-staging and is never evidence.

### 22.6 External evidence inputs

External inputs are:

- exact official source, manifest, signature, key, and sidecar bytes;
- the two qualified physical hosts and measured-boot inputs;
- source-independent QEMU and Bochs ancestry receipts; and
- fresh nonauthor reviews over exact current candidate and evidence bytes.

No external input is presumed present. Each must enter through its typed
capture, host, or review schema.

## 23. Lifecycle, evidence gates, and review slots

### 23.1 Lifecycle

The complete lifecycle is:

    reviewed V3 architecture, schemas, static sources, and G0 registries
    -> accepted static architecture review set
    -> two-site V1-000A capture and Rust metadata
    -> V1-000H host qualification
    -> V1-000B phase C
    -> V1-000B eight-cell phase P
    -> repair and equality qualification
    -> V1-000 independent acquire
    -> production review set
    -> immutable local A8-PRODUCT publication
    -> downstream rebuild and evidence recollection

Architecture owns schemas, identities, matrices, limits, and tests. V1-000A
owns capture. V1-000H owns host qualification. V1-000B owns builds. V1-000
owns independent acquire. Reviewers own only their review receipts. The
publisher owns only the section 21 transaction.

### 23.2 G0 static constructibility

G0 requires:

- canonical architecture and all 90 dedicated identity schemas;
- positive vectors accepted by both engines;
- every schema-derived field, type, order, count, and ID mutation rejected;
- exact source identities, causal chain, matrix, limits, paths, and lane order;
- the fourteen-row command registry and exact ordered pair equality;
- the 30-case, 83-execution mutation registry;
- both validators executing all 83 mutations with zero disagreement;
- dependency-cycle count zero;
- command set difference count zero;
- signature-object unique-value count one;
- author unique-value count one; and
- two fresh nonauthor architecture ACCEPT reviews over identical bytes.

No source capture or build is required to accept architecture. Future source
bindings remain absent evidence until their files exist and are reviewed.

### 23.3 G1 authenticated source capture

G1 requires both sites to acquire and retain every source and authentication
object independently. Both replay the exact Rust signature object, source
archive, extracted tree, stage0, vendor closure, patch set, metadata receipt,
and source digest set.

Every active row becomes V1_000A_AUTHENTICATED only after full replay. A
report, review observation, sidecar-only check, or expected recipe row cannot
be relabeled as capture evidence.

### 23.4 G2 source-causal build

G2 requires every phase-P cell to rebuild through source-built 1.96.0 and then
1.97.1. Every command, read, exec, object, archive member, link, output, and
test edge enters the typed Merkle DAG. No binary seed, network, ambient lookup,
shared cache, or cross-cell edge exists. Stage 2 equals stage 3 in all cells.

### 23.5 G3 repair and equality

G3 requires all 40 cell/test-row receipts, 56 atomic repair checks, eight LLVM
subtree closures, seventeen equality rows, complete installed trees, and
complete traces. mismatch_count is zero.

### 23.6 G4 acquire, review, and local publication

G4 requires V1-000 to reconstruct reachability from both seeds through all
sixteen roots. ToolchainLockV2 and all five lanes bind the V3 capsule.

Two fresh nonauthor production reviewers reproduce all IDs, schema vectors,
command pairs, and mutations. After all fourteen command sources exist, the
publisher gate runs the 32-process race and every crash cut before installing
exactly one immutable typed A8-PRODUCT claim and current pointer.

### 23.7 G5 descendant recollection

G5 requires every section 25 consumer to rebuild or recompute from the new
binding. Old report IDs are absent from accepting paths. Performance,
packages, SBOM, RC, final, renderer, ledger, and authority digests are
recomputed from their future canonical current bytes.

G5 is technical completion only. Human A7-RC and A7-FINAL remain immediately
before their corresponding irreversible external actions.

### 23.8 Review slots

The architecture review slots are:

    ARCH-0: fresh nonauthor, full-read and mutation receipts required
    ARCH-1: distinct fresh nonauthor, same requirements

The production review slots are:

    PROD-0: fresh nonauthor, complete G1 through G4 evidence required
    PROD-1: distinct fresh nonauthor, same requirements

No slot instance exists in this proposal. A slot cannot use an empty string,
sentinel, copied identity, producer, publisher, subject author, or reviewer
from the same slot. Real AgentId values enter only when the corresponding
review is executed. Architecture and production reviewer sets are each
cardinality two; all four IDs are pairwise distinct.

P327 and P328 are bounded repair authority. They do not occupy these slots and
cannot accept this P330 subject. Targeted rechecks require fresh receipts over
the exact frozen P330 bytes.

## 24. Migration and compatibility

1. Review this exact P330 candidate with ARCH-0 and ARCH-1.
2. Materialize the canonical V3 architecture and 90 schemas atomically.
3. Materialize the fourteen command sources and bind their exact bytes.
4. Replace the causal beta/nightly suffix with 1.96.0 to 1.97.1.
5. Run G0 before any source capture.
6. Run G1 through G4 in order, with only section 18 parallelism.
7. Publish through the section 21 protocol.
8. Recollect every descendant under G5.
9. Update renderer authority inputs only after accepted bindings exist.
10. Produce two private byte-identical renderer candidates and install through
    its separately accepted atomic transaction.

V2 object IDs are never V3 IDs. There is no V2-to-V3 acceptance adapter,
reader alias, dual publication, or restamp path. Beta, old nightly, and their
outputs remain historical nonpromotable evidence.

Unchanged authenticated Go, Python, C, C++, and CAS source bytes may be
deduplicated by exact content address. Their V3 build, equality, lane,
qualification, and acceptance receipts are new. No old build or report is
copied.

A8-AUTHORING remains independently valid while its own bytes and inputs are
unchanged. A product Rust repin neither mutates nor accepts that capsule.

The planned source-lock v1, recipe v1, and old Rust-bootstrap schema instances
were never accepted. They are rejected paths with no migration reader.

## 25. Complete invalidation cascade

Any selected Rust source, manifest, signature, key, stage0, predecessor,
vendor row, patch, LLVM subtree, compiler argv, environment, feature, target,
regression, schema, limit, command source, producer, verifier, mutation row,
review, claim, or pointer change invalidates:

1. both V1-000A Rust capture and metadata receipts;
2. source lock, source digest set, and command registry bindings;
3. every V1-000H receipt that binds the changed product source set;
4. all phase-C and phase-P receipts and all eight product trees;
5. repair, stage, cross-cell, and global equality;
6. V1-000 acquire, capsule, qualification, toolchain lock, and five lanes;
7. both review sets, disjointness, acceptance receipt, claim, and pointer;
8. every Materialization source, MIR, object, ELF, syscall, comparator,
   unsafe, equality, mutation, P219, P224, and P245 result;
9. SurfaceDrmBrokerV1, unsafe manifest, MIR and ELF derivations, Host and
   broker image, operation catalog, ioctl policy, V1-050, V1-075, and
   V1-084H evidence;
10. Actor rehearsal, relink-liveness proof, broker, remote-entry closure,
    V1-069C, V1-074, and V1-104 evidence;
11. CET, trace-kernel, security, threat, provenance, and supply-chain rows;
12. native packages, installers, SBOM, signatures, performance, size,
    reproducibility, V1-103, and V1-120 through V1-124;
13. RC and final reports, seals, promotion receipts, notes, and candidates;
14. task I/O, catalogs, dependency graph, roadmap, ledger, proof and
    invalidation registries, authority digest sets, and renderer outputs.

The editable task graph Rust consumer closure has exactly 68 rows:

    V1-050 V1-051 V1-052 V1-053 V1-054 V1-069C V1-070 V1-071
    V1-072 V1-073 V1-073E V1-073R V1-074 V1-075 V1-076C V1-076D
    V1-076E V1-078 V1-079 V1-080 V1-081 V1-082 V1-084 V1-084H
    V1-085 V1-086 V1-087 V1-087S V1-088 V1-089 V1-090 V1-091
    V1-092 V1-093 V1-094 V1-102 V1-103 V1-104 V1-105 V1-110
    V1-111 V1-111E V1-112 V1-113 V1-114 V1-114E V1-115 V1-120
    V1-121 V1-122 V1-123 V1-124 V1-130 V1-131 V1-132 V1-133
    V1-134 V1-135A V1-135B V1-136 V1-140 V1-141 V1-142 V1-143
    V1-144A V1-144B V1-145 V1-146

The closure is recomputed after invalidating V1-000A, V1-000H, V1-000B, and
V1-000. A successor graph must derive the same set or an explicit versioned
superset.

Materialization is a separate authority graph. Its first invalid node is the
accepted product-toolchain predecessor. The accepted P316 Materialization V3
registry identity is MutationRegistryV5 with schema and domain exactly
tetra.materialization.mutation-registry.v5 and schema path exactly
docs/contracts/release/materialization-v3/mutation-registry.v5.schema.json.
Its 719 distinct source IDs and exactly 732 result rows are the sole row-set
authority. All 732 result rows are regenerated and requalified. No row is
copied, restamped, or selected through a P324-local subset count.

The 68 task rows, 732 Materialization result rows, accepted P316 registry
identity, renderer authority inputs, and all sixteen renderer outputs remain
invalidated until G5. P330 does not edit them.

## 26. One-for-one admitted-finding disposition

### G2-P318-R1-P1-01

Disposition: CLOSED in this candidate.

Section 6 freezes one 801-byte signature object and one digest. Every source,
capture, equality, source set, review, binding, claim, and pointer preimage
embeds that complete object. No conflicting digest remains.

Recheck: acquire the official signature, require 801 bytes, scan for one
unique signature digest value, and replay every embedded-object equality.

### G2-P318-R1-P1-02

Disposition: CLOSED in this candidate.

The header freezes the sole author identity. Sections 12 and 23 define one
header-bound author field, two architecture reviewers, two production
reviewers, pairwise uniqueness, and intersection_count zero.

Recheck: extract author declarations, require one unique value, materialize
four real nonauthor reviewers, and require an empty intersection.

### G2-P318-R1-P1-03

Disposition: CLOSED in this candidate.

Sections 9 through 14 close scalar domains, key sets, nested layouts, null
rules, ordering, cardinalities, bounds, schema URIs, and every identity
preimage for capture, acquire, gate, review, disjointness, mutation,
publication, and supporting objects. The two-arm review subject and its
cycle-negative schema vector make the acceptance dependency DAG acyclic.

Recheck: two schema engines accept every positive vector, reject the complete
field/type/order matrix, and reproduce identical JCS bytes and IDs.

### G2-P318-R1-P1-04

Disposition: CLOSED in this candidate.

Section 15 freezes the exhaustive fourteen-row executable/source registry,
all five formerly omitted source paths, the metadata aggregator, both formerly
orphaned validator argv contracts, Python authoring binding, source closure,
exact set equality, and exact pair-map equality.

Recheck: derive commands from this record, require both set differences zero,
pair-map mismatches zero, fourteen unique paths, and source-digest replay.

### G2-P318-R1-P1-05

Disposition: CLOSED in this candidate.

Section 19 expands the thirty logical cases into 83 uniquely identified byte
transforms. Every row binds its target, producer, command row, exit status,
one expected failure class, FailureReceiptV1, and NO_ACCEPTING_ARTIFACT.

Recheck: two validators execute 83 rows each, producing 166 exact receipts,
zero disagreement, and zero publication.

### G2-P318-R1-P1-06

Disposition: CLOSED in this candidate.

Section 21 freezes capsule-keyed claim, generation, immutable pointer, current
pointer, lock, staging, write, fsync, readback, no-replace, parent fsync,
atomic current update, recovery, equal replay, unequal conflict, and reader
protocols.

Recheck: the unexecuted static vector expects one CREATED and 31 EQUAL_REPLAY
outcomes from 32 equal publishers. Future digest-bound receipts must show
every crash cut exposes the complete old or new pointer; unequal input must
change no canonical byte.

No other design family is reopened. The six closures are schema, provenance,
negative-evidence, and durability repairs to the selected P318 design.

## 27. Rejected choices, residual risks, and change control

### 27.1 Rejected choices

Retaining the old nightly with a new inclusion proof remains rejected because
no current direct proof exists and an exact official repair release exists.

A later finite stable requires a new official-source audit, stage0 proof,
compatibility analysis, two-lineage build, regression corpus, and complete
invalidation. No stronger later pin is proved here.

A rolling stable or nightly delegates authority to time and network state and
makes output, ABI, tests, performance, and release evidence nonreproducible.

An official binary or distro Rust seed is useful only as a noncausal
differential. It cannot establish a source-causal compiler.

Overwrite publication, mutable claims, digest-only readers, writer-owned
reviews, shared validation sources, and manual projection edits remain
rejected.

### 27.2 Residual P2 and nonclaims

- Physical source capture, extracted-tree equality, compiler builds, host
  qualification, G1 through G4 evidence, and publication are future evidence.
- The fourteen command sources and three patch files do not currently exist.
- Resource feasibility is future execution evidence and fails closed.
- Stable Rust and its LLVM may contain other correlated defects.
- Two lineages and two hosts do not eliminate common malicious source.
- Signing-key, Sigstore, WebPKI, firmware, kernel, VMM, seed, and verifier
  compromise remain bounded trust risks.
- This proposal does not prove Materialization, Surface, Actor, package,
  benchmark, RC, final, legal, license, signing-key, or external publication
  state.
- Renderer split-brain and stale authority inputs remain separate admitted
  cascade work after this architecture is accepted.
- The historical P318 overlength lines are a mechanical P2. This candidate
  requires and verifies a maximum physical line length of 88 bytes.

These risks leave no technical value open inside this contract. A failed gate
returns its fixed class and requires evidence or a versioned successor.

### 27.3 Source and evidence digests

The six repair-input digests are the exact section 1 values. They bind this
authoring decision only. They are not source capture, build, qualification, or
publication evidence.

## 28. Frozen root-adjudication closure

Each item below is a normative repair disposition. `CLOSED` means this P330
candidate applies the root adjudication in its static contract. It does not
claim that future G0 through G5 evidence exists.

1. `CLOSED`: section 6 binds the sole positive manifest-signature digest.
   The false historical value is confined to provenance and the one explicit
   negative fixture. All dependent identities use the positive object.
2. `CLOSED`: every former JSON U64, Generation, and ByteCount field is U53.
   The accepted interval is zero through 9007199254740991; 9007199254740992
   and 18446744073709551615 reject. U64BE is binary length framing only, and
   generation exhaustion occurs at the U53 maximum.
3. `CLOSED`: section 13 prints exactly 90 identity layouts with 90 distinct
   schema paths, URIs, domains, ID keys, field orders, and preimages. Section
   22 repeats the exact path registry; nested nonidentity owners are closed.
4. `CLOSED`: ArchitectureDecisionBindingV1 binds the exact P330 Markdown
   path, bytes, digest, decision ID, status, authority, and binding ID.
   Full-read and review subjects use that type. ACCEPT permits only closed
   P2/P3 residual_nonclaims and requires empty P0/P1 findings.
5. `CLOSED`: section 15 prints fourteen complete normalized command rows,
   their closed source/executable binding union, and G0's accepted
   A8-AUTHORING producer dependency.
6. `CLOSED`: section 19.2.1 prints all 83 NativeMutationRowV1 values as one
   normative YAML document. Operators, fixture and target keys, pointers,
   offsets, indices, payloads, atomic targets, commands, failures, receipts,
   and no-publication assertions are explicit.
7. `CLOSED`: source_bytes_per_row_max is 1216248. The five positive rows fit
   it, while the 1216249-byte vector fails before any output is retained.
8. `CLOSED`: one controller supplies the same publication-root descriptor to
   every publisher. LockIdentityV1 binds the root and permanent relative lock
   child and is revalidated before and after the transaction.
9. `CLOSED`: section 21 names the attempt directory, generation-record temp,
   nested three-file claim, immutable-pointer temp, and current-pointer temp.
   It fixes owner, mode, transition, cut, cleanup, and receipt for each state.
10. `CLOSED`: TransactionOutcomeV1 is a closed CREATED, EQUAL_REPLAY,
    UNEQUAL_CONFLICT, RECOVERED, or FAILED union. Every enumerated timeout,
    exhaustion, I/O, stale-pointer, conflict, and recovery path has one arm.
11. `CLOSED`: the 32-publisher race is only an unexecuted static expected
    vector. Its future expected counts are 1 CREATED, 31 EQUAL_REPLAY, and
    zero UNEQUAL_CONFLICT; only digest-bound future receipts prove a run.
12. `CLOSED`: the generated evidence-root child set has no failure-token
    child. Failure classes are serialized values, never filesystem paths.

## 29. One-for-one P327 and P328 finding closure

Overlapping findings share one repair surface, but every finding retains its
own disposition and recheck. No review ID is subsumed or omitted.

### P327-P1-01

Disposition: CLOSED in this candidate.

Evidence: section 6 contains the authentic 801-byte-signature identity as the
only positive digest. The false value exists only in the negative fixture and
historical provenance. All identity preimages embed the complete positive
AuthenticationObjectV1.

Recheck: perform two official reads, require 801 equal bytes, replay OpenPGP,
scan for one positive digest, and replay every transitive identity.

### P327-P1-02

Disposition: CLOSED in this candidate.

Evidence: sections 9 and 14 replace JSON U64, Generation, and ByteCount with
U53 and close both accepted and rejected numeric boundaries. Generation
allocation fails at the U53 maximum without wrap or alternate encoding.

Recheck: two RFC 8785 engines accept 2^53 minus one, reject 2^53 and the U64
maximum, and reproduce identical JCS bytes and IDs.

### P327-P1-03

Disposition: CLOSED in this candidate.

Evidence: ArchitectureDecisionBindingV1 is a dedicated identity layout and
schema owner. FullReadReceiptV1 and both review subject arms require it.
ResidualReviewNonclaimV1 admits only P2/P3 entries; P0/P1 findings reject.

Recheck: both schema engines bind the exact Markdown bytes and fields, agree
on binding/review IDs, and reject deletion, addition, type, or residual drift.

### P327-P1-04

Disposition: CLOSED in this candidate.

Evidence: section 15.5 prints fourteen normalized rows with union, source,
executable, argv, cwd, environment, mount, FD, I/O, schema, failure, and ID
fields. G0 consumes accepted A8-AUTHORING authority before binding sources.

Recheck: independently expand the macros and require 14 row, 14 source, and
14 pair entries, zero set differences, zero pair mismatches, and equal IDs.

### P327-P1-05

Disposition: CLOSED in this candidate.

Evidence: section 19 closes all nine operators and prints 83 YAML rows with
base and target keys, exact pointers, typed operand positions, payloads,
atomic target sets, producers, command rows, failures, receipts, and rollback.

Recheck: parse 83 distinct IDs and ordinals zero through 82, resolve every
target exactly once, run both validators, and require 166 agreeing failure
receipts with zero accepting artifacts.

### P327-P1-06

Disposition: CLOSED in this candidate.

Evidence: section 18 fixes source_bytes_per_row_max at 1216248, proves the
largest positive row equals the cap, and supplies the exact cap-plus-one
negative with RUST_RESOURCE_LIMIT and no retained output.

Recheck: measure all five inputs, run both engines at the cap, then require
the 1216249-byte input to fail before output retention.

### P327-P1-07

Disposition: CLOSED in this candidate.

Evidence: section 21 fixes the complete attempt subtree, distinct child
names, nested claim rename, modes, owner, thirteen staging states, syscall
order, recovery mapping, receipts, and failed-outcome behavior.

Recheck: cut before and after every transition and require exact path-set,
state, outcome, cleanup, and old-or-new canonical visibility equality.

### P327-P1-08

Disposition: CLOSED in this candidate.

Evidence: sections 14, 21, and 23 classify race material as static and
unexecuted. They prohibit runtime-evidence claims until all fourteen bound
sources, fixtures, commands, and receipt-producing executions exist.

Recheck: the static vector constructs with expected counts 1, 31, and 0; a
future digest-bound run must reproduce those counts before promotion.

### G2-P324-R2-P1-01

Disposition: CLOSED in this candidate.

Evidence: the same section 6 repair that closes P327-P1-01 supplies the only
positive signature object and regenerates every transitive identity contract.

Recheck: require equal official bytes and digest, valid OpenPGP, one positive
value, and no false value outside historical provenance or the negative case.

### G2-P324-R2-P1-02

Disposition: CLOSED in this candidate.

Evidence: sections 13 and 22 map 90 identity layouts one-to-one to 90 schema
owners. The five nested owner schemas close all nine nonidentity types, and
all subject, array, null, cardinality, domain, and ID fields are typed.

Recheck: compare both 90-entry maps, require empty differences and duplicate
sets, and have two suites accept positives and reject every field mutation.

### G2-P324-R2-P1-03

Disposition: CLOSED in this candidate.

Evidence: the same fourteen-row section 15.5 surface that closes P327-P1-04
also closes the binding union, runtime environment, FD/I/O arrays, schema and
failure arrays, source authority, and deterministic row preimage.

Recheck: two generators must produce byte-identical expanded rows and IDs;
each union, source, executable, array, or scalar mutation rejects.

### G2-P324-R2-P1-04

Disposition: CLOSED in this candidate.

Evidence: the same section 19 surface that closes P327-P1-05 provides closed
fixture/target tokens, operands, exact pointers, offsets, indices, payloads,
and atomic two-target execution for M18-A, M18-B, and M19-C.

Recheck: parse and resolve every YAML row, compare both transformed digests,
then require its single expected failure class and NO_ACCEPTING_ARTIFACT.

### G2-P324-R2-P1-05

Disposition: CLOSED in this candidate.

Evidence: LockIdentityV1 binds publication-root mount, device and inode plus
permanent child device, inode, link count, parent, range, mode, and owner.
All publishers receive one descriptor capability; path lookup cannot select
the lock, and identity is checked around publication.

Recheck: substitute namespaces, paths, aliases, and inodes and require lock-ID
rejection; the static equal-publisher vector remains one creator/31 replays.

### G2-P324-R2-P1-06

Disposition: CLOSED in this candidate.

Evidence: the same section 21 topology that closes P327-P1-07 keeps the outer
attempt directory while renaming its nested claim, stages both pointers in
distinct children, and maps every listed failure to one FAILED outcome.

Recheck: replay every syscall cut and injected failure; require one complete
receipt, exact residue handling, no partial canonical object, and no false
success arm.

### Residual path-catalog P2

Disposition: CLOSED in this candidate.

Evidence: section 22's generated-root child set contains only the closed
schema-defined artifacts. The former failure-token child is absent; failure
classes remain values inside receipts and transaction outcomes.

Recheck: compare the declared child set with the path catalog, require both
set differences empty, and reject any failure-class-derived child path.

## 30. Review binding and change control

### 30.1 Future review binding

Future reviews bind:

- this exact candidate SHA-256 and byte count;
- all 90 schema digests;
- the fourteen command source and executable closures;
- the static source, matrix, limit, mutation, and path registries;
- every future G1 through G4 evidence digest required by review kind; and
- the complete source digest set used by the accepted binding.

A review whose subject or source digest set changes is stale.

### 30.2 Change control

This decision changes only through a versioned successor that supplies:

1. current official primary-source evidence for a proposed compiler change;
2. exact archive, signed manifest, signature, key, commit, tree, and stage0;
3. source-causal predecessor and vendored-closure proof;
4. compatibility, migration, resource, and invalidation analysis;
5. updated schemas, commands, mutations, failures, and crash tests;
6. all eight build cells and descendant evidence recollection; and
7. two fresh independent nonauthor architecture reviews.

A moving ref, package resolver, ambient compiler, report, generated example,
implementation convenience, performance preference, clock, network result, or
human prompt cannot modify this decision.

## Appendix B — exact final P339 override bytes

# P339 Native Toolchain Capsule V3 acceptance repair

- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V3-P339`
- Parent decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V3`
- Record kind: `BOUNDED_ACCEPTANCE_REPAIR`
- Author packet: `P339`
- Sole reassignment packet: `P344`
- Consolidated repair packet: `P356`
- Final consolidated repair packet: `P362`
- Author: `/root/native_toolchain_consolidated_repair_author`
- P362 author: `/root/native_final_repair_author`
- Status: `REPAIRED_AWAITING_REVIEW`

## 1. Exact provenance

The three immutable causal inputs are:

1. `P330-native-toolchain-capsule-v3-final-repair.md`
   - SHA-256:
     `8495ff126c5ed3137f9c6490838f8b2d9b756bfd49cda24302bc44f8e356d235`
   - byte length: `294663`
   - LF-delimited line count: `7797`
2. `results/P334.md`
   - SHA-256:
     `d7723a5d2ef56eeca16c8bb78d1dbdbc0318545c87817f007b9867e2568f1d04`
   - byte length: `2772`
   - LF-delimited line count: `57`
3. `results/P335.md`
   - SHA-256:
     `d760c33a3f63006301342b5b14c6708e7c19c2a1478780e924949ecdf6b8ea0f`
   - byte length: `4468`
   - LF-delimited line count: `92`

The procedural authorities are:

- `packets/P339-p330-final-acceptance-repair-author.md`
  (`d486faec365ef305436fd78465b2e5ec22345ae51f5b15311968da2cfca2184f`,
  `7738` bytes, `164` lines);
- `packets/P344.md`
  (`1500121fa04e3447fcbed6131e34908e503149b43726f42a59c10dcd04c3d03d`).

The renderer implementation consulted for its closed output order is
`render_roadmap.py` at
`b6c89f8218279bea867b01790f5f20feec5f779520707353141f57a571c97249`.
The contradiction ledger was diagnostic input at
`c7afeb8686e4ff990b3e722c888345129fb0380fcaf477acecf46a8036cc6b3e`.

## 2. Unchanged-contract boundary

This record directly repairs exactly seven P330 surfaces: nested owner,
fourteen command objects, eighty-three mutation objects, descriptor mount
identity, durable attempt identity, publication transaction, and renderer
output coverage. Sections below are normative targeted overrides of P330 on
only those surfaces.

Every P330 statement outside those seven surfaces remains byte-semantically
unchanged and authoritative through the P330 digest above. This record does
not reopen TD-010 through TD-010E, the universal JCS/identity function, the
U53 bound, the accepted artifact schemas, or unrelated failure semantics.
If an apparent conflict is not explicitly resolved here, P330 wins.

All identifiers introduced below use P330's universal identity rule:

`SHA256(UTF8(domain) || NUL || U64BE(len(JCS(body))) || JCS(body))`,

where `body` omits its identity field, JCS is RFC 8785, hashes are lowercase
64-hex SHA-256 strings, and every JSON integer is in `0..9007199254740991`.

## 3. Finding dispositions

Each disposition is effective only together with the complete normative
section cited as its closure evidence and the final gates in this record.

### P334-P1-01 — nested owner contradiction

- Disposition: `REPAIRED_AWAITING_REVIEW`
- Closure evidence: section 4 assigns sole ownership of
  `ResidualReviewNonclaimV1` to the product-review schema and nowhere else.

### P334-P1-02 — fourteen command rows are not serializable

- Disposition: `REPAIRED_AWAITING_REVIEW`
- Closure evidence: sections 5 and 6 define the closed nested layouts,
  expansion algorithm, and all fourteen complete command source rows.

### P334-P1-03 — eighty-three mutations are not executable

- Disposition: `REPAIRED_AWAITING_REVIEW`
- Closure evidence: sections 7 through 10 define the positive fixture,
  typed targets and payloads, all mutations, and all 166 expected results.

### P335-P1-01 — command typed authority is incomplete

- Disposition: `REPAIRED_AWAITING_REVIEW`
- Closure evidence: sections 5 and 6 close every command union and row field.

### P335-P1-02 — EDGE and RESULT payloads are prose

- Disposition: `REPAIRED_AWAITING_REVIEW`
- Closure evidence: sections 8 through 10 replace all eighteen EDGE and four
  RESULT payloads with closed executable union members.

### P335-P1-03 — root mount identity is not constructible

- Disposition: `REPAIRED_AWAITING_REVIEW`
- Closure evidence: section 11 uses descriptor-only Linux `statx` with
  `AT_EMPTY_PATH`, `AT_STATX_SYNC_AS_STAT`, and `STATX_MNT_ID`.

### P335-P1-04 — attempt namespace and recovery are absent

- Disposition: `REPAIRED_AWAITING_REVIEW`
- Closure evidence: sections 12 and 13 define FD 10 and FD 15 roots, a durable
  non-wrapping attempt index, the exact attempt preimage, and recovery order.

### P335-P1-05 — outcome and receipt lifecycle is unsatisfiable

- Disposition: `REPAIRED_AWAITING_REVIEW`
- Closure evidence: sections 14 through 17 select alternative 3, define the
  WAL and sole commit, close outcomes, and make receipt proof non-recursive.

### P335-P1-06 — renderer consumers are unnamed

- Disposition: `REPAIRED_AWAITING_REVIEW`
- Closure evidence: sections 18 and 19 name the exact ordered sixteen outputs
  and define renderer mutations and rejection behavior.

## 4. Sole nested owner

P339 replaces only the P330 owner pair for ResidualReviewNonclaimV1. Its
complete normative owner record is:

    nested_type: ResidualReviewNonclaimV1
    sole_owner_schema:
      docs/contracts/release/a8-product-review.v1.schema.json
    sole_owner_schema_uri:
      https://tetra-lang.org/schemas/release/
      a8-product-review.v1.schema.json

The wrapped URI joins without a byte. The nested type is a closed $defs
member, has no schema field or independent identity, and is not referenceable
from another schema.

The P330 owner entry naming a8-product-review-set.v1.schema.json is deleted.
That schema embeds complete A8ProductReviewV1 values but neither defines nor
references ResidualReviewNonclaimV1. The schema identity registry and nested
owner map each contain the pair above exactly once. Duplicate-owner,
forward-map, reverse-map, and set-difference mismatch counts are all zero.
Any second owner emits NATIVE_SCHEMA_MISMATCH before review acceptance.

## 5. Lossless command-object grammar

This grammar replaces P330's ambiguous macros. It is a normative, lossless
source encoding: every constructor below expands before JCS and identity
calculation; no field has a default.

H(domain, body) is the universal identity function in section 2. ROLE(kind)
is H("tetra.release.command-object-role.v1", {"object_kind":kind}).

SRC(path) is exactly:

    {"source_entry":path,"kind":"REGULAR_FILE","mode":420,
     "materialization_state":"G0_REQUIRED"}

EXE(GO,path) is exactly:

    {"executable_kind":"GO_EXECUTABLE",
     "executable_path":path without trailing "/main.go",
     "authority_kind":"A8_AUTHORING_GO_BUILD",
     "go":{"source_entry":path,
            "package_path":path without trailing "/main.go",
            "builder_role":"ACCEPTED_A8_AUTHORING_GO_BUILDER",
            "builder_fd":3,"output_fd":4,
            "build_argv":["go","build","-trimpath","-buildvcs=false",
                          "-mod=readonly","-o","/proc/self/fd/4",
                          "./" plus package_path],
            "build_environment":ENV,"network_policy":"DENY",
            "workspace_policy":"EMPTY",
            "materialization_state":"G0_REQUIRED"},
     "python":null}

EXE(PYTHON,path) is exactly:

    {"executable_kind":"PYTHON_SOURCE",
     "executable_path":"tetra-a8-authoring-python",
     "authority_kind":"A8_AUTHORING_PYTHON","go":null,
     "python":{"source_entry":path,
                "interpreter_role":"ACCEPTED_A8_AUTHORING_PYTHON",
                "interpreter_fd":3,"verifier_source_fd":4,
                "exec_kind":"EXECVEAT_EMPTY_PATH",
                "isolation_flags":["-I","-S"],"environment":ENV,
                "network_policy":"DENY",
                "materialization_state":"G0_REQUIRED"}}

ENV is this name-sorted EnvironmentRowV1 array:

    [(0,HOME,/nonexistent),(1,LANG,C),(2,LC_ALL,C),(3,PATH,),
     (4,TZ,UTC)]

Each tuple expands to ordinal, name, value, and row_id. row_id is
H("tetra.release.environment-row.v1", the first three fields).

A(profile,argv,subs) expands to ArgvProfileV1 with its array position as
ordinal, the literal profile_id and argv, substitution_count equal to
len(subs), complete substitutions, and row_id. A substitution tuple
(ordinal,index,values) expands to all five ArgvSubstitutionV1 fields plus:

    H("tetra.release.argv-substitution.v1", body without row_id)

The profile identity uses tetra.release.argv-profile.v1. A multi-profile
command permits exactly one printed argv array; cross-profile mixing rejects.

F(fd,direction,kind,seals,access) expands to all FdMapRowV1 fields:

    fd direction object_kind=kind object_id=ROLE(kind)
    required_seals=seals access_mode=access
    row_id=H("tetra.release.fd-map-row.v1", body without row_id)

I(name,kind,schema,fd,access) expands to all CommandIoRowV1 fields:

    ordinal=array position name object_kind=kind schema_role=schema
    fd access owner=current executable_id
    row_id=H("tetra.release.command-io-row.v1", body without row_id)

Null fd is forbidden for every command I/O row. Input access is READ_ONLY;
output access is WRITE_NEW. A regular input must be opened by the controller,
sealed against write, shrink, grow, and seal-set change, and passed read-only;
a directory capability must be descriptor-confined and identity-bound. A
write target is a task-owned descriptor whose authority is not inherited from
its pathname. S(values) raw-byte sorts the printed unique values and rejects
duplicates.

For every expanded command and every argv profile, `TransportBindingV1` is
materialized before row identity calculation. It has exactly:

    profile_id arm_count arms binding_id

`arms` is fd-sorted and contains exactly one `TransportArmV1` per `fd_map`
member. `arm_count` equals its length. `binding_id` uses
`tetra.release.transport-binding.v1`. Every arm has exactly `kind`, `fd`,
`direction`, `access_mode`, `object_kinds`, its kind-specific fields, and
`arm_id`; `object_kinds` is the raw-byte-sorted unique complete grouped I/O
kind set, and `arm_id` uses `tetra.release.transport-arm.v1`.

`TransportArmV1` is a closed oneOf with these four arms:

1. `ARGV_FD_FLAG` adds `argv_index` and `flag_name`. The selected argv member
   is exactly `flag_name=decimal(fd)` and `flag_name` ends in `-fd`.
2. `EXECVEAT_EMPTY_PATH` adds `exec_kind` and `executable_fd_role`.
   `exec_kind` is exactly `EXECVEAT_EMPTY_PATH`; the executable is opened
   from this fd and invoked by `execveat(fd,"",argv,envp,AT_EMPTY_PATH)`.
3. `POSITIONAL_DESCRIPTOR` adds `argv_index` and `argument_value`.
   `argument_value` is exactly `/proc/self/fd/` plus decimal(fd), and the
   descriptor, not that diagnostic spelling, owns the opened object.
4. `READ_WRITE_DIRECTORY_CAPABILITY` adds `argv_index`, `flag_name`,
   `capability_object_kind`, and `child_output_object_kinds`. Its flag is
   exactly `flag_name=decimal(fd)`. It owns only the printed capability root
   plus the raw-byte-sorted, unique, nonempty child-output kind set.

Arm selection has no fallback. All ordinary command fds select
`ARGV_FD_FLAG`. The complete special-arm table is:

    command|fd|kind|selector|capability-or-role|child-output-kinds
    7|10|READ_WRITE_DIRECTORY_CAPABILITY|--publication-root-fd|
      PUBLICATION_ROOT|[CLAIM,POINTER]
    7|15|READ_WRITE_DIRECTORY_CAPABILITY|--staging-root-fd|
      STAGING_ROOT|[GENERATION]
    13|3|EXECVEAT_EMPTY_PATH|EXECVEAT_EMPTY_PATH|INTERPRETER|[]
    13|4|POSITIONAL_DESCRIPTOR|argv[3]=/proc/self/fd/4|VERIFIER|[]

Physical wrapping in this table inserts no byte. For row 13, fd 3 is the
Python `interpreter_fd`, `executable_fd_role` is `INTERPRETER`, and fd 4 is
the `verifier_source_fd`. No path-to-fd inference is permitted.

The validator independently normalizes `fd_map`, grouped I/O, and arms. A
single-direction I/O group maps normally. A group maps to
`(fd,READ_WRITE,READ_WRITE)` only for a
`READ_WRITE_DIRECTORY_CAPABILITY` arm with exactly one READ_ONLY root row
matching `capability_object_kind` and one or more WRITE_NEW child rows whose
complete kind set equals `child_output_object_kinds`. The arm grants no
operation on the root or any child not enumerated there. Every other mixed
group rejects. For all fourteen rows and every profile it requires:

    {(fd,direction,access_mode) from fd_map}
    == {(fd,direction,access_mode) from normalized grouped I/O}
    == {(fd,direction,access_mode) from TransportArmV1}

It also requires byte-equal fd membership across all three expansions and
byte-equal complete logical object-kind membership between grouped I/O and
the arm; each fd-map role is validated separately against its arm kind. Thus
row 7 fds 10 and 15 and row 13 fds 3 and 4 participate in the total equality.
No fd may be implied by cwd, environment, inheritance, or an untyped pathname.
An unmatched, extra, duplicate, absent, nullable,
redirected, inherited, differently directed, mixed, or argv-mismatched
member emits `NATIVE_COMMAND_SOURCE_REGISTRY_MISMATCH` before exec. The
fourteen rows are the complete transport authority; no ambient descriptor is
added.

C(ordinal,id,role,union,path,argv,cwd,mirror,fds,inputs,outputs,schemas,
failures) expands to NativeCommandSourceRowV1 with exactly:

    ordinal executable_id=id role binding_union=union source=SRC(path)
    executable=EXE(union,path) argv cwd environment=ENV
    mount_mirror=mirror fd_map=fds inputs outputs transport_bindings
    schema_roles=S(schemas) failure_classes=S(failures)
    row_id=H("tetra.release.native-command-source-row.v1",
             every preceding expanded field)

No caller supplies an object ID or row ID. There is no field named failures
in an expanded row. All constructors disappear from materialized JSON.

## 6. Fourteen complete command source rows

The following are the fourteen complete C inputs. Physical wrapping inside an
argv array does not insert a byte.

### Command row 0

    C(0,bind-rust-stage0,PRODUCER,GO,
      tools/cmd/bind-rust-stage0/main.go,
      [A(DEFAULT,
         [tools/cmd/bind-rust-stage0,--source-tree-fd=3,
          --tree-manifest-fd=4,--relative-path=src/stage0,
          --expected-bytes=54643,--expected-sha256-fd=5,
          --binding-fd=6,--receipt-fd=7],[])],
      EMPTY_SANDBOX_ROOT,FDS_ONLY_NO_REPOSITORY_NO_NETWORK,
      [F(3,READ,TREE,[SEALED],READ_ONLY),
       F(4,READ,MANIFEST,[SEALED],READ_ONLY),
       F(5,READ,DIGEST,[SEALED],READ_ONLY),
       F(6,WRITE,BINDING,[],WRITE_ONLY),
       F(7,WRITE,RECEIPT,[],WRITE_ONLY)],
      [I(SOURCE_TREE,TREE,rust-extracted-tree.v1,3,READ_ONLY),
       I(TREE_MANIFEST,MANIFEST,rust-tree-manifest.v1,4,READ_ONLY),
       I(EXPECTED_DIGEST,DIGEST,sha256-ascii.v1,5,READ_ONLY)],
      [I(RUST_STAGE0_BINDING,BINDING,rust-stage0-binding.v1,6,WRITE_NEW),
       I(RECEIPT,RECEIPT,failure-receipt.v1,7,WRITE_NEW)],
      [failure-receipt.v1,rust-stage0-binding.v1],
      [NATIVE_SCHEMA_MISMATCH,RUST_STAGE0_MISMATCH])

### Command row 1

    C(1,build-native-bootstrap-capsule,PRODUCER,GO,
      tools/cmd/build-native-bootstrap-capsule/main.go,
      [A(DEFAULT,
         [tools/cmd/build-native-bootstrap-capsule,--recipe-fd=3,
          --source-lock-fd=4,--matrix-fd=5,--patch-root-fd=10,
          --output-root-fd=11,
          --jobs,1],[])],
      EMPTY_SANDBOX_ROOT,SEALED_INPUT_PATH_MIRROR_NO_NETWORK,
      [F(3,READ,RECIPE,[SEALED],READ_ONLY),
       F(4,READ,SOURCE_LOCK,[SEALED],READ_ONLY),
       F(5,READ,MATRIX,[SEALED],READ_ONLY),
       F(10,READ,PATCH_ROOT,[SEALED],READ_ONLY),
       F(11,WRITE,PHASE_P_ROOT,[],WRITE_ONLY)],
      [I(RECIPE,RECIPE,native-bootstrap-recipe.v2,3,READ_ONLY),
       I(SOURCE_LOCK,SOURCE_LOCK,native-bootstrap-source-lock.v2,4,
         READ_ONLY),
       I(MATRIX,MATRIX,native-bootstrap-phase-p-matrix.v3,5,READ_ONLY),
       I(PATCH_ROOT,PATCH_ROOT,native-patch-set.v1,10,READ_ONLY)],
      [I(BUILD_RECEIPTS,RECEIPT_SET,native-build-receipt.v2,11,WRITE_NEW),
       I(OUTPUT_MANIFESTS,MANIFEST_SET,output-manifest.v2,11,WRITE_NEW),
       I(CAPSULE,CAPSULE,native-bootstrap-capsule.v2,11,WRITE_NEW)],
      [native-bootstrap-capsule.v2,native-build-receipt.v2,
       output-manifest.v2],
      [NATIVE_BUILD_DAG_MISMATCH,RUST_CAUSAL_BINARY_SEED,
       RUST_CROSS_CELL_MISMATCH,RUST_OLD_NIGHTLY_REUSE,
       RUST_RESOURCE_LIMIT])

### Command row 2

    C(2,capture-native-bootstrap-sources,PRODUCER,GO,
      tools/cmd/capture-native-bootstrap-sources/main.go,
      [A(HOST_I,
         [tools/cmd/capture-native-bootstrap-sources,--recipe-fd=3,
          --ca-bundle-fd=4,--keyring-fd=5,--site,HOST_I,
          --cas-root-fd=6,--receipt-fd=7,--response-set-fd=8],
         [(0,5,[HOST_I,HOST_A])]),
       A(HOST_A,
         [tools/cmd/capture-native-bootstrap-sources,--recipe-fd=3,
          --ca-bundle-fd=4,--keyring-fd=5,--site,HOST_A,
          --cas-root-fd=6,--receipt-fd=7,--response-set-fd=8],
         [(0,5,[HOST_I,HOST_A])])],
      EMPTY_SANDBOX_ROOT,NO_REPOSITORY_CAPTURE_NETWORK_ONLY,
      [F(3,READ,RECIPE,[SEALED],READ_ONLY),
       F(4,READ,CA_BUNDLE,[SEALED],READ_ONLY),
       F(5,READ,KEYRING,[SEALED],READ_ONLY),
       F(6,WRITE,CAS_ROOT,[],WRITE_ONLY),
       F(7,WRITE,CAPTURE_RECEIPT,[],WRITE_ONLY),
       F(8,WRITE,NETWORK_RESPONSE_SET,[],WRITE_ONLY)],
      [I(RECIPE,RECIPE,native-bootstrap-recipe.v2,3,READ_ONLY),
       I(CA_BUNDLE,CA_BUNDLE,ca-bundle.v1,4,READ_ONLY),
       I(DEBIAN_KEYRING,KEYRING,debian-keyring.v1,5,READ_ONLY)],
      [I(CAS_OBJECTS,CAS_ROOT,source-cas.v1,6,WRITE_NEW),
       I(CAPTURE_RECEIPT,CAPTURE_RECEIPT,capture-receipt.v1,7,WRITE_NEW),
       I(OFFICIAL_RESPONSES,NETWORK_RESPONSE_SET,http-response-set.v1,8,
         WRITE_NEW)],
      [capture-receipt.v1,failure-receipt.v1,http-response-set.v1],
      [RUST_MANIFEST_SIGNATURE_INVALID,RUST_SOURCE_IDENTITY_MISMATCH,
       SOURCE_ARTIFACT_DIGEST_MISMATCH,SOURCE_ARTIFACT_SIZE_MISMATCH,
       SOURCE_SIGNATURE_INVALID])

### Command row 3

    C(3,capture-rust-bootstrap-metadata,PRODUCER,GO,
      tools/cmd/capture-rust-bootstrap-metadata/main.go,
      [A(HOST_I,
         [tools/cmd/capture-rust-bootstrap-metadata,--site=HOST_I,
          --source-row-fd=3,--tree-manifest-fd=4,--tree-replay-fd=5,
          --stage0-binding-fd=6,--vendored-closure-fd=7,
          --patch-set-fd=8,--receipt-fd=9,
          --expected-source-id=SL-RUST-1_97_1],
         [(0,1,[--site=HOST_I,--site=HOST_A])]),
       A(HOST_A,
         [tools/cmd/capture-rust-bootstrap-metadata,--site=HOST_A,
          --source-row-fd=3,--tree-manifest-fd=4,--tree-replay-fd=5,
          --stage0-binding-fd=6,--vendored-closure-fd=7,
          --patch-set-fd=8,--receipt-fd=9,
          --expected-source-id=SL-RUST-1_97_1],
         [(0,1,[--site=HOST_I,--site=HOST_A])])],
      EMPTY_SANDBOX_ROOT,FDS_ONLY_NO_REPOSITORY_NO_NETWORK,
      [F(3,READ,SOURCE_ROW,[SEALED],READ_ONLY),
       F(4,READ,TREE,[SEALED],READ_ONLY),
       F(5,READ,REPLAY,[SEALED],READ_ONLY),
       F(6,READ,STAGE0,[SEALED],READ_ONLY),
       F(7,READ,VENDOR,[SEALED],READ_ONLY),
       F(8,READ,PATCH_SET,[SEALED],READ_ONLY),
       F(9,WRITE,METADATA_RECEIPT,[],WRITE_ONLY)],
      [I(SOURCE_ROW,SOURCE_ROW,source-digest-row.v1,3,READ_ONLY),
       I(TREE,TREE,rust-extracted-tree.v1,4,READ_ONLY),
       I(REPLAY,REPLAY,rust-tree-replay.v1,5,READ_ONLY),
       I(STAGE0,STAGE0,rust-stage0-binding.v1,6,READ_ONLY),
       I(VENDOR,VENDOR,rust-vendored-closure.v1,7,READ_ONLY),
       I(PATCH_SET,PATCH_SET,native-patch-set.v1,8,READ_ONLY)],
      [I(RUST_METADATA_RECEIPT,METADATA_RECEIPT,
         rust-metadata-receipt.v1,9,WRITE_NEW)],
      [failure-receipt.v1,rust-metadata-receipt.v1],
      [RUST_PATCH_SET_MISMATCH,RUST_STAGE0_MISMATCH,RUST_TREE_INVALID,
       RUST_VENDOR_CLOSURE_MISMATCH])

### Command row 4

    C(4,derive-rust-source-tree,PRODUCER,GO,
      tools/cmd/derive-rust-source-tree/main.go,
      [A(DEFAULT,
         [tools/cmd/derive-rust-source-tree,--source-row-fd=3,
          --archive-fd=4,--output-tree-fd=5,--manifest-fd=6,
          --receipt-fd=7,--expected-source-id=SL-RUST-1_97_1,
          --expected-root=rustc-1.97.1-src,
          --archive-profile=LARGE_SOURCE_V1],[])],
      EMPTY_SANDBOX_ROOT,FDS_ONLY_NO_REPOSITORY_NO_NETWORK,
      [F(3,READ,SOURCE_ROW,[SEALED],READ_ONLY),
       F(4,READ,ARCHIVE,[SEALED],READ_ONLY),
       F(5,WRITE,TREE_ROOT,[],WRITE_ONLY),
       F(6,WRITE,TREE_MANIFEST,[],WRITE_ONLY),
       F(7,WRITE,RECEIPT,[],WRITE_ONLY)],
      [I(SOURCE_ROW,SOURCE_ROW,source-digest-row.v1,3,READ_ONLY),
       I(ARCHIVE,ARCHIVE,source-archive.v1,4,READ_ONLY)],
      [I(TREE_ROOT,TREE_ROOT,rust-extracted-tree.v1,5,WRITE_NEW),
       I(TREE_MANIFEST,TREE_MANIFEST,rust-tree-manifest.v1,6,WRITE_NEW),
       I(RECEIPT,RECEIPT,failure-receipt.v1,7,WRITE_NEW)],
      [failure-receipt.v1,rust-extracted-tree.v1],
      [RUST_TREE_INDEPENDENCE_MISMATCH,RUST_TREE_INVALID])

### Command row 5

    C(5,derive-rust-vendored-closure,PRODUCER,GO,
      tools/cmd/derive-rust-vendored-closure/main.go,
      [A(DEFAULT,
         [tools/cmd/derive-rust-vendored-closure,--source-tree-fd=3,
          --tree-manifest-fd=4,--cargo-lock-path=Cargo.lock,
          --vendor-root=vendor,--closure-fd=5,--receipt-fd=6],[])],
      EMPTY_SANDBOX_ROOT,FDS_ONLY_NO_REPOSITORY_NO_NETWORK,
      [F(3,READ,TREE,[SEALED],READ_ONLY),
       F(4,READ,MANIFEST,[SEALED],READ_ONLY),
       F(5,WRITE,VENDOR_CLOSURE,[],WRITE_ONLY),
       F(6,WRITE,RECEIPT,[],WRITE_ONLY)],
      [I(TREE,TREE,rust-extracted-tree.v1,3,READ_ONLY),
       I(MANIFEST,MANIFEST,rust-tree-manifest.v1,4,READ_ONLY)],
      [I(VENDOR_CLOSURE,VENDOR_CLOSURE,rust-vendored-closure.v1,5,
         WRITE_NEW),
       I(RECEIPT,RECEIPT,failure-receipt.v1,6,WRITE_NEW)],
      [failure-receipt.v1,rust-vendored-closure.v1],
      [RUST_VENDOR_CLOSURE_MISMATCH])

### Command row 6

    C(6,manifest-native-bootstrap-patches,PRODUCER,GO,
      tools/cmd/manifest-native-bootstrap-patches/main.go,
      [A(DEFAULT,
         [tools/cmd/manifest-native-bootstrap-patches,
          --repository-root-fd=3,
          --decision-id=TD-010F-A8-PRODUCT-CAPSULE-V3,
          --patch-root=tools/native-bootstrap/patches/rust,
          --output-fd=4,--receipt-fd=5,--expected-count=3],[])],
      REPOSITORY_ROOT,REPOSITORY_READ_ONLY_PATCH_SUBTREE,
      [F(3,READ,REPOSITORY_ROOT,[SEALED],READ_ONLY),
       F(4,WRITE,PATCH_SET,[],WRITE_ONLY),
       F(5,WRITE,RECEIPT,[],WRITE_ONLY)],
      [I(THREE_PATCH_FILES,PATCH_FILES,native-patch-file.v1,3,READ_ONLY)],
      [I(PATCH_SET,PATCH_SET,native-patch-set.v1,4,WRITE_NEW),
       I(RECEIPT,RECEIPT,failure-receipt.v1,5,WRITE_NEW)],
      [failure-receipt.v1,native-patch-set.v1],
      [NATIVE_SCHEMA_MISMATCH,RUST_PATCH_SET_MISMATCH])

### Command row 7

    C(7,publish-a8-product-binding,PUBLISHER,GO,
      tools/cmd/publish-a8-product-binding/main.go,
      [A(DEFAULT,
         [tools/cmd/publish-a8-product-binding,--publication-root-fd=10,
          --qualification-fd=11,--architecture-reviews-fd=12,
          --production-reviews-fd=13,--receipt-fd=14,
          --staging-root-fd=15,--candidate-fd=16,
          --source-set-fd=17],[])],
      EMPTY_SANDBOX_ROOT,
      SEALED_INPUTS_PLUS_ROOT_AND_STAGING_CAPABILITIES,
      [F(10,READ_WRITE,PUBLICATION_ROOT,[SEALED],READ_WRITE),
       F(11,READ,QUALIFICATION,[SEALED],READ_ONLY),
       F(12,READ,ARCH_REVIEWS,[SEALED],READ_ONLY),
       F(13,READ,PROD_REVIEWS,[SEALED],READ_ONLY),
       F(14,WRITE,TX_RECEIPT,[],WRITE_ONLY),
       F(15,READ_WRITE,STAGING_ROOT,[SEALED],READ_WRITE),
       F(16,READ,CANDIDATE,[SEALED],READ_ONLY),
       F(17,READ,SOURCE_SET,[SEALED],READ_ONLY)],
      [I(CANDIDATE,CANDIDATE,accepted-a8-product-binding.v3,16,READ_ONLY),
       I(QUALIFICATION,QUALIFICATION,qualification.v2,11,READ_ONLY),
       I(ARCH_REVIEWS,ARCH_REVIEWS,a8-architecture-review-set.v1,12,
         READ_ONLY),
       I(PROD_REVIEWS,PROD_REVIEWS,a8-product-review-set.v1,13,READ_ONLY),
       I(SOURCE_SET,SOURCE_SET,source-digest-set.v1,17,READ_ONLY),
       I(PUBLICATION_ROOT,PUBLICATION_ROOT,directory-capability.v1,10,
         READ_ONLY),
       I(STAGING_ROOT,STAGING_ROOT,directory-capability.v1,15,READ_ONLY)],
      [I(GENERATION,GENERATION,accepted-a8-product-binding.v3,15,WRITE_NEW),
       I(CLAIM,CLAIM,a8-product-claim.v1,10,WRITE_NEW),
       I(POINTER,POINTER,a8-product-current-pointer.v1,10,WRITE_NEW),
       I(TRANSACTION_RECEIPT,TX_RECEIPT,
         a8-product-publication-transaction.v2,14,WRITE_NEW)],
      [a8-product-publication-transaction.v2,
       accepted-a8-product-binding.v3],
      [A8_PRODUCT_GENERATION_EXHAUSTED,
       A8_PRODUCT_LOCK_IDENTITY_MISMATCH,A8_PRODUCT_LOCK_TIMEOUT,
       A8_PRODUCT_POINTER_STALE,A8_PRODUCT_PUBLICATION_CONFLICT,
       A8_PRODUCT_PUBLICATION_IO_FAILED,
       A8_PRODUCT_PUBLICATION_RECOVERY_FAILED,
       A8_PRODUCT_REVIEW_INCOMPLETE,NATIVE_SCHEMA_MISMATCH])

### Command row 8

    C(8,qualify-native-bootstrap-capsule,PRODUCER,GO,
      tools/cmd/qualify-native-bootstrap-capsule/main.go,
      [A(DEFAULT,
         [tools/cmd/qualify-native-bootstrap-capsule,--phase-p-root-fd=10,
          --qualification-fd=11,--matrix-fd=12,--negative-root-fd=13],[])],
      EMPTY_SANDBOX_ROOT,SEALED_INPUT_PATH_MIRROR_NO_NETWORK,
      [F(10,READ,PHASE_P_ROOT,[SEALED],READ_ONLY),
       F(11,WRITE,QUALIFICATION,[],WRITE_ONLY),
       F(12,READ,MATRIX,[SEALED],READ_ONLY),
       F(13,READ,NEGATIVE_ROOT,[SEALED],READ_ONLY)],
      [I(MATRIX,MATRIX,native-bootstrap-phase-p-matrix.v3,12,READ_ONLY),
       I(PHASE_P_ROOT,PHASE_P_ROOT,phase-p-root.v1,10,READ_ONLY),
       I(NEGATIVE_ROOT,NEGATIVE_ROOT,negative-result-set.v1,13,READ_ONLY)],
      [I(QUALIFICATION,QUALIFICATION,qualification.v2,11,WRITE_NEW)],
      [failure-receipt.v1,qualification.v2],
      [RUST_CROSS_CELL_MISMATCH,RUST_REPAIR_REGRESSION_FAILED,
       RUST_RESOURCE_LIMIT,RUST_STALE_REPORT])

### Command row 9

    C(9,run-rust-compiler-repair-corpus,PRODUCER,GO,
      tools/cmd/run-rust-compiler-repair-corpus/main.go,
      [A(DEFAULT,
         [tools/cmd/run-rust-compiler-repair-corpus,
          --cell-receipt-fd=3,--source-tree-fd=4,--stage2-rustc-fd=5,
          --stage3-rustc-fd=6,--cell-llvm-bin-root-fd=7,
          --corpus-fd=8,--result-fd=9,--jobs=1],[])],
      EMPTY_SANDBOX_ROOT,FDS_ONLY_NO_REPOSITORY_NO_NETWORK,
      [F(3,READ,CELL,[SEALED],READ_ONLY),
       F(4,READ,TREE,[SEALED],READ_ONLY),
       F(5,READ,STAGE2,[SEALED],READ_ONLY),
       F(6,READ,STAGE3,[SEALED],READ_ONLY),
       F(7,READ,LLVM_ROOT,[SEALED],READ_ONLY),
       F(8,READ,CORPUS,[SEALED],READ_ONLY),
       F(9,WRITE,RESULT,[],WRITE_ONLY)],
      [I(CELL,CELL,native-build-receipt.v2,3,READ_ONLY),
       I(TREE,TREE,rust-extracted-tree.v1,4,READ_ONLY),
       I(STAGE2,STAGE2,compiler-binding.v1,5,READ_ONLY),
       I(STAGE3,STAGE3,compiler-binding.v1,6,READ_ONLY),
       I(LLVM_ROOT,LLVM_ROOT,llvm-tool-set.v1,7,READ_ONLY),
       I(CORPUS,CORPUS,rust-repair-corpus.v1,8,READ_ONLY)],
      [I(RESULT,RESULT,rust-repair-receipt.v1,9,WRITE_NEW)],
      [failure-receipt.v1,rust-repair-receipt.v1],
      [RUST_LLVM_GITLINK_MISMATCH,RUST_REPAIR_COMMIT_MISMATCH,
       RUST_REPAIR_FILE_MISMATCH,RUST_REPAIR_INCLUSION_MISSING,
       RUST_REPAIR_REGRESSION_FAILED])

### Command row 10

    C(10,validate-a8-product-binding,VALIDATOR,GO,
      tools/cmd/validate-a8-product-binding/main.go,
      [A(DEFAULT,
         [tools/cmd/validate-a8-product-binding,
          --candidate-binding-fd=3,--qualification-fd=4,
          --architecture-review-set-fd=5,
          --production-review-set-fd=6,--source-digest-set-fd=7,
          --report-fd=8,--expected-gate-kind=A8-PRODUCT,
          --expected-decision-id=TD-010F-A8-PRODUCT-CAPSULE-V3],[])],
      EMPTY_SANDBOX_ROOT,FDS_ONLY_NO_REPOSITORY_NO_NETWORK,
      [F(3,READ,CANDIDATE,[SEALED],READ_ONLY),
       F(4,READ,QUALIFICATION,[SEALED],READ_ONLY),
       F(5,READ,ARCH_REVIEWS,[SEALED],READ_ONLY),
       F(6,READ,PROD_REVIEWS,[SEALED],READ_ONLY),
       F(7,READ,SOURCE_SET,[SEALED],READ_ONLY),
       F(8,WRITE,REPORT,[],WRITE_ONLY)],
      [I(CANDIDATE,CANDIDATE,accepted-a8-product-binding.v3,3,READ_ONLY),
       I(QUALIFICATION,QUALIFICATION,qualification.v2,4,READ_ONLY),
       I(ARCH_REVIEWS,ARCH_REVIEWS,a8-architecture-review-set.v1,5,
         READ_ONLY),
       I(PROD_REVIEWS,PROD_REVIEWS,a8-product-review-set.v1,6,READ_ONLY),
       I(SOURCE_SET,SOURCE_SET,source-digest-set.v1,7,READ_ONLY)],
      [I(VALIDATION_REPORT,REPORT,validation-report.v1,8,WRITE_NEW)],
      [failure-receipt.v1,validation-report.v1],
      [A8_PRODUCT_BINDING_KIND_MISMATCH,A8_PRODUCT_BINDING_STALE,
       A8_PRODUCT_REVIEW_INCOMPLETE,MATERIALIZATION_STALE_TOOLCHAIN,
       RUST_STALE_REPORT])

### Command row 11

    C(11,validate-native-bootstrap-capsule,VALIDATOR,GO,
      tools/cmd/validate-native-bootstrap-capsule/main.go,
      [A(DEFAULT,
         [tools/cmd/validate-native-bootstrap-capsule,
          --source-lock-fd=3,--recipe-fd=4,--matrix-fd=5,
          --patch-set-fd=6,--capsule-fd=7,--phase-p-root-fd=8,
          --report-fd=9,
          --expected-decision-id=TD-010F-A8-PRODUCT-CAPSULE-V3,
          --expected-cell-count=8],[])],
      EMPTY_SANDBOX_ROOT,FDS_ONLY_NO_REPOSITORY_NO_NETWORK,
      [F(3,READ,SOURCE_LOCK,[SEALED],READ_ONLY),
       F(4,READ,RECIPE,[SEALED],READ_ONLY),
       F(5,READ,MATRIX,[SEALED],READ_ONLY),
       F(6,READ,PATCH_SET,[SEALED],READ_ONLY),
       F(7,READ,CAPSULE,[SEALED],READ_ONLY),
       F(8,READ,PHASE_P_ROOT,[SEALED],READ_ONLY),
       F(9,WRITE,REPORT,[],WRITE_ONLY)],
      [I(SOURCE_LOCK,SOURCE_LOCK,native-bootstrap-source-lock.v2,3,
         READ_ONLY),
       I(RECIPE,RECIPE,native-bootstrap-recipe.v2,4,READ_ONLY),
       I(MATRIX,MATRIX,native-bootstrap-phase-p-matrix.v3,5,READ_ONLY),
       I(PATCH_SET,PATCH_SET,native-patch-set.v1,6,READ_ONLY),
       I(CAPSULE,CAPSULE,native-bootstrap-capsule.v2,7,READ_ONLY),
       I(PHASE_P_ROOT,PHASE_P_ROOT,phase-p-root.v1,8,READ_ONLY)],
      [I(VALIDATION_REPORT,REPORT,validation-report.v1,9,WRITE_NEW)],
      [failure-receipt.v1,validation-report.v1],
      [NATIVE_BUILD_DAG_MISMATCH,NATIVE_ID_PREIMAGE_MISMATCH,
       NATIVE_SCHEMA_MISMATCH,RUST_CAUSAL_BINARY_SEED,
       RUST_CROSS_CELL_MISMATCH,RUST_DIRTY_SOURCE_MISMATCH,
       RUST_FEATURE_WIDENING,RUST_LLVM_GITLINK_MISMATCH,
       RUST_PIN_POLICY_MISMATCH,RUST_SOURCE_LOCK_SUBSTITUTION,
       RUST_STAGE0_MISMATCH,RUST_STALE_REPORT])

### Command row 12

    C(12,verify-native-bootstrap-acquire,INDEPENDENT_VERIFIER,GO,
      tools/cmd/verify-native-bootstrap-acquire/main.go,
      [A(DEFAULT,
         [tools/cmd/verify-native-bootstrap-acquire,--phase-p-root-fd=10,
          --acquire-fd=11,--qualification-fd=12,
          --source-lock-fd=13],[])],
      EMPTY_SANDBOX_ROOT,SEALED_INPUT_PATH_MIRROR_NO_NETWORK,
      [F(10,READ,PHASE_P_ROOT,[SEALED],READ_ONLY),
       F(11,WRITE,ACQUIRE,[],WRITE_ONLY),
       F(12,READ,QUALIFICATION,[SEALED],READ_ONLY),
       F(13,READ,SOURCE_LOCK,[SEALED],READ_ONLY)],
      [I(QUALIFICATION,QUALIFICATION,qualification.v2,12,READ_ONLY),
       I(PHASE_P_ROOT,PHASE_P_ROOT,phase-p-root.v1,10,READ_ONLY),
       I(SOURCE_LOCK,SOURCE_LOCK,native-bootstrap-source-lock.v2,13,
         READ_ONLY)],
      [I(ACQUIRE,ACQUIRE,native-bootstrap-acquire.v1,11,WRITE_NEW)],
      [failure-receipt.v1,native-bootstrap-acquire.v1],
      [NATIVE_BUILD_DAG_MISMATCH,RUST_CROSS_CELL_MISMATCH,
       TOOLCHAIN_LOCK_V3_MISMATCH])

### Command row 13

    C(13,verify-rust-source-tree-v1.py,INDEPENDENT_VERIFIER,PYTHON,
      scripts/release/v1_0/verify-rust-source-tree-v1.py,
      [A(DEFAULT,
         [tetra-a8-authoring-python,-I,-S,/proc/self/fd/4,
          --source-row-fd=5,--archive-fd=6,
          --candidate-manifest-fd=7,--report-fd=8,
          --expected-source-id=SL-RUST-1_97_1,
          --expected-root=rustc-1.97.1-src,
          --archive-profile=LARGE_SOURCE_V1],[])],
      EMPTY_SANDBOX_ROOT,FDS_ONLY_NO_REPOSITORY_NO_NETWORK,
      [F(3,READ,INTERPRETER,[SEALED],READ_ONLY),
       F(4,READ,VERIFIER,[SEALED],READ_ONLY),
       F(5,READ,SOURCE_ROW,[SEALED],READ_ONLY),
       F(6,READ,ARCHIVE,[SEALED],READ_ONLY),
       F(7,READ,CANDIDATE_MANIFEST,[SEALED],READ_ONLY),
       F(8,WRITE,REPORT,[],WRITE_ONLY)],
      [I(INTERPRETER,INTERPRETER,python-interpreter-binding.v1,3,
         READ_ONLY),
       I(VERIFIER,VERIFIER,source-file-binding.v1,4,READ_ONLY),
       I(SOURCE_ROW,SOURCE_ROW,source-digest-row.v1,5,READ_ONLY),
       I(ARCHIVE,ARCHIVE,source-archive.v1,6,READ_ONLY),
       I(CANDIDATE_MANIFEST,CANDIDATE_MANIFEST,rust-tree-manifest.v1,7,
         READ_ONLY)],
      [I(VALIDATION_REPORT,REPORT,validation-report.v1,8,WRITE_NEW)],
      [rust-extracted-tree.v1,validation-report.v1],
      [RUST_TREE_INDEPENDENCE_MISMATCH,RUST_TREE_INVALID])

The complete NativeCommandSourceRegistryV1 envelope is:

    schema:
      https://tetra-lang.org/schemas/release/
      native-command-source-registry.v1.schema.json
    decision_id: TD-010F-A8-PRODUCT-CAPSULE-V3
    row_count: 14
    rows: the fourteen expanded C objects in ordinal order
    ordered_rows_sha256: SHA256(JCS(rows))
    executable_id_set_sha256:
      59c396736aff1f4186b47325ed35c74c1cf0231cabc8117b1c919d5bc81345b4
    source_path_set_sha256:
      10c7d50f455651e27bc8a8ee17e8fd9e8687f4b8cfb3a3472f08e71492fdff5e
    pair_map_sha256:
      5a0ed354b5d22b3731361c4139bcb9cb8bd3d0c3b5c6ee2d8e345ad277bfac54
    g0_producer: null
    g0_authority: null
    evidence_state: STATIC_EXPECTATION
    evidence_count: 0
    evidences: []
    source_digest_set: null
    limits:
      row_count: 14
      maximum_argv_profile_count: 2
      maximum_fd: 17
      maximum_environment_count: 5
    nonclaims:
      [NO_CURRENT_SOURCE_BYTES,NO_G0_BINDINGS,NO_RUNTIME_PASS_RECEIPTS]
    registry_id:
      H("tetra.release.native-command-source-registry.v1",
        every preceding expanded field)

STATIC_EXPECTATION is the only union arm permitting those three null
bindings; G0_BOUND permits none and requires fourteen complete
CommandBindingEvidenceV1 objects without changing static row identities.

The accepted Go validator and accepted A8-AUTHORING Python verifier expand
the registry independently. They must reproduce byte-identical nested JCS,
all nested IDs, fourteen command row IDs, ordered_rows_sha256, and registry_id.
A surviving constructor, bare I/O name, implied fd, omitted field, wrong
union arm, or engine disagreement emits
NATIVE_COMMAND_SOURCE_REGISTRY_MISMATCH and publishes nothing.

## 7. Executable mutation fixture and binding constructors

This section replaces P330 section 19 where P334/P335 found prose. Its source
notation is lossless under section 5: constructors expand before JCS and no
field has a default.

RUST_SIG is the complete AuthenticationObjectV1 row:

    ordinal: 1
    object_id: AUTH-RUST-1971-SIGNATURE
    kind: DETACHED_SIGNATURE
    origin: https://static.rust-lang.org
    path: /dist/channel-rust-1.97.1.toml.asc
    bytes: 801
    sha256:
      14553bf89b963f1d1f0a92413b91510ed43f8d50c68fe665763747d815022017
    authority_role: PRIMARY_AUTHENTICATION
    signer_fingerprint: 108F66205EAEB0AAA8DD5E1C85AB96E6FA1BE5FE
    verification_profile:
      OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1
    row_id:
      H("tetra.release.authentication-object.v1",
        every preceding field)

B(label,content) is not caller-selected. It expands to ObjectBindingV1:

    object_kind: P339_MUTATION_FIXTURE_OBJECT
    schema:
      https://tetra-lang.org/schemas/release/
      p339-mutation-fixture-object.v1.schema.json
    object_id:
      H("tetra.release.p339-mutation-fixture-object.v1",content)
    path: fixtures/p339/objects/lowercase(label).jcs
    bytes: len(JCS(content))
    sha256: SHA256(JCS(content))
    rust_signature: RUST_SIG
    binding_id:
      H("tetra.release.object-binding.v1",every preceding field)

Labels are closed EnumToken values printed here. lowercase changes ASCII A-Z
to a-z, changes underscore to hyphen, preserves digits and hyphen, and rejects
every other byte.

TARGET(row) is the exact positive document:

    {"targets":{row.mutation_id:NODE(row)}}

NODE has mutation_id, logical_case_id, semantic_rule=P330_ plus the mutation ID
with hyphen changed to underscore, and exactly one of value or values. A
two-target row has values=[POS(row,0),POS(row,1)]. JCS_INSERT,
JCS_DUPLICATE, and JCS_SWAP have a four-element value array. BYTE_XOR has
value={"encoding":"HEX","bytes":"00"}. All others have value=POS(row,0).

POS is type-preserving: U53 zero for JCS_U53; accepted EnumToken for JCS_ENUM
or POLICY; accepted ShortText for JCS_TEXT; complete B for EDGE or
JCS_BINDING; the matching positive result arm for RESULT; a 64-hex H for
JCS_ID; and {"limit":8,"observed":8,"retained":false} for JCS_RESOURCE.
Array members are complete objects with kind=POSITIVE_ARRAY_MEMBER, ordinal,
and mutation_id.

The target binding is B(TARGET_ plus mutation_id,TARGET(row)).
TARGET.after_sha256 is SHA256 of the JCS or byte window after APPLY executes
the operator once. APPLY implements the nine P330 operators literally,
requires one RFC 6901 match, changes every atomic target or none, reparses JCS,
and recomputes nested IDs through the target root.

The target registry is:

    schema:
      https://tetra-lang.org/schemas/release/
      p339-mutation-target-registry.v1.schema.json
    decision_id: TD-010F-A8-PRODUCT-CAPSULE-V3
    target_count: 83
    targets: TARGET(row 0) through TARGET(row 82), in ordinal order
    ordered_targets_sha256: SHA256(JCS(targets))
    registry_id:
      H("tetra.release.p339-mutation-target-registry.v1",
        every preceding field)

The base fixture document contains decision_id, state=ACCEPTED, the complete
target registry, target_count=83, and all 83 target bindings in ordinal order.
BASE is B(P339_G0_BASE,that document). Targets do not refer to BASE, so no
identity cycle exists.

### 7.1 Total positive target map and byte windows

This subsection replaces the heuristic `POS` selection above. The following
constructors are complete JCS values; their argument is the literal mutation
ID unless another argument is printed:

    P_EDGE(id) =
      {"edge_kind":"ACCEPTED_BASELINE","state":"ACCEPTED",
       "source":B(POS_SOURCE_ plus id,{"role":"SOURCE","state":"ACCEPTED"}),
       "destination":B(POS_DEST_ plus id,
                       {"role":"DESTINATION","state":"ACCEPTED"})}
    P_ARRAY4(id) =
      [{"kind":"POSITIVE_ARRAY_MEMBER","ordinal":0,"mutation_id":id},
       {"kind":"POSITIVE_ARRAY_MEMBER","ordinal":1,"mutation_id":id},
       {"kind":"POSITIVE_ARRAY_MEMBER","ordinal":2,"mutation_id":id},
       {"kind":"POSITIVE_ARRAY_MEMBER","ordinal":3,"mutation_id":id}]
    P_MEMBER(id) =
      {"kind":"POSITIVE_ARRAY_MEMBER","ordinal":0,"mutation_id":id}
    P_TEXT = "accepted-baseline"
    P_U53 = 0
    P_ENUM = "BASELINE_ACCEPTED"
    P_POLICY = "PINNED_ONLY"
    P_BINDING(id) = B(POS_BINDING_ plus id,
                      {"binding_role":id,"state":"ACCEPTED"})
    P_ID(id) = H("tetra.release.p339-positive-identity.v1",{"role":id})
    P_RESOURCE = {"limit":8,"observed":8,"retained":false}
    P_BYTES = {"encoding":"HEX","bytes":"00"}
    P_STDOUT = {"result_kind":"STDOUT_BYTES","before_hex":"4e6f6e650a",
                "after_hex":"4e6f6e650a"}
    P_RANGE = {"result_kind":"PARSED_RANGE",
               "before":{"start":{"sign":"POSITIVE","magnitude":0},
                         "end":{"sign":"POSITIVE","magnitude":3}},
               "after":{"start":{"sign":"POSITIVE","magnitude":0},
                        "end":{"sign":"POSITIVE","magnitude":3}}}
    P_TWO_STAGE = {"result_kind":"TWO_STAGE","stage2_before":"PASS",
                   "stage2_after":"PASS","stage3_before":"PASS",
                   "stage3_after":"PASS"}

For `PAIR(x)`, NODE has `values=[x,x]`; otherwise NODE has `value=x`.
The map below is the total `PositiveTargetValueMapV1`. Each physical row is
`ordinal|mutation_id|target_kind|positive_value`; there are exactly 83 rows,
ordinals are contiguous, and no rule outside this table selects a kind.

    00|M01-A|EDGE|P_EDGE(M01-A)
    01|M02-A|EDGE|P_EDGE(M02-A)
    02|M03-A|EDGE|P_EDGE(M03-A)
    03|M03-B|EDGE|P_EDGE(M03-B)
    04|M03-C|ARRAY|P_ARRAY4(M03-C)
    05|M03-D|EDGE|P_EDGE(M03-D)
    06|M03-E|ARRAY|P_ARRAY4(M03-E)
    07|M04-A|TEXT|P_TEXT
    08|M04-B|U53|P_U53
    09|M04-C|BYTE_WINDOW|P_BYTES
    10|M04-D|BYTE_WINDOW|P_BYTES
    11|M04-E|BYTE_WINDOW|P_BYTES
    12|M04-F|BYTE_WINDOW|P_BYTES
    13|M04-G|U53|P_U53
    14|M05-A|U53|P_U53
    15|M06-A|EDGE|P_EDGE(M06-A)
    16|M07-A|ARRAY|P_ARRAY4(M07-A)
    17|M07-B|ARRAY|P_ARRAY4(M07-B)
    18|M07-C|ARRAY|P_ARRAY4(M07-C)
    19|M07-D|ARRAY|P_ARRAY4(M07-D)
    20|M08-A|BYTE_WINDOW|P_BYTES
    21|M08-B|TEXT|P_TEXT
    22|M08-C|U53|P_U53
    23|M08-D|U53|P_U53
    24|M08-E|ENUM|P_ENUM
    25|M09-A|EDGE|P_EDGE(M09-A)
    26|M10-A|POLICY|P_POLICY
    27|M10-B|POLICY|P_POLICY
    28|M11-A|ARRAY|P_ARRAY4(M11-A)
    29|M11-B|ARRAY|P_ARRAY4(M11-B)
    30|M12-A|ARRAY|P_ARRAY4(M12-A)
    31|M12-B|ARRAY|P_ARRAY4(M12-B)
    32|M12-C|EDGE|P_EDGE(M12-C)
    33|M12-D|ARRAY|P_ARRAY4(M12-D)
    34|M13-A|ARRAY|P_ARRAY4(M13-A)
    35|M13-B|TEXT|P_TEXT
    36|M13-C|ARRAY|P_ARRAY4(M13-C)
    37|M14-A|ARRAY|P_ARRAY4(M14-A)
    38|M14-B|ENUM|P_ENUM
    39|M14-C|ARRAY|P_ARRAY4(M14-C)
    40|M14-D|ARRAY|P_ARRAY4(M14-D)
    41|M15-A|RESULT|P_STDOUT
    42|M16-A|RESULT|P_RANGE
    43|M16-B|ARRAY|P_ARRAY4(M16-B)
    44|M17-A|ENUM|P_ENUM
    45|M18-A|RESULT_PAIR|PAIR(P_TWO_STAGE)
    46|M18-B|RESULT_PAIR|PAIR(P_TWO_STAGE)
    47|M19-A|ARRAY|P_ARRAY4(M19-A)
    48|M19-B|POLICY|P_POLICY
    49|M19-C|ARRAY_PAIR|PAIR(P_MEMBER(M19-C))
    50|M20-A|EDGE|P_EDGE(M20-A)
    51|M20-B|EDGE|P_EDGE(M20-B)
    52|M20-C|EDGE|P_EDGE(M20-C)
    53|M20-D|EDGE|P_EDGE(M20-D)
    54|M20-E|EDGE|P_EDGE(M20-E)
    55|M20-F|EDGE|P_EDGE(M20-F)
    56|M20-G|EDGE|P_EDGE(M20-G)
    57|M20-H|EDGE|P_EDGE(M20-H)
    58|M20-I|EDGE|P_EDGE(M20-I)
    59|M20-J|EDGE|P_EDGE(M20-J)
    60|M21-A|ARRAY|P_ARRAY4(M21-A)
    61|M21-B|ARRAY|P_ARRAY4(M21-B)
    62|M21-C|ARRAY|P_ARRAY4(M21-C)
    63|M21-D|ARRAY|P_ARRAY4(M21-D)
    64|M22-A|TEXT|P_TEXT
    65|M22-B|TEXT|P_TEXT
    66|M22-C|ENUM|P_ENUM
    67|M22-D|ENUM|P_ENUM
    68|M23-A|ENUM|P_ENUM
    69|M23-B|BINDING|P_BINDING(M23-B)
    70|M24-A|U53|P_U53
    71|M24-B|U53|P_U53
    72|M25-A|IDENTITY|P_ID(M25-A)
    73|M25-B|IDENTITY|P_ID(M25-B)
    74|M26-A|BYTE_WINDOW|P_BYTES
    75|M27-A|ENUM|P_ENUM
    76|M27-B|ENUM|P_ENUM
    77|M28-A|ARRAY|P_ARRAY4(M28-A)
    78|M29-A|RESOURCE|P_RESOURCE
    79|M30-A|POLICY|P_POLICY
    80|M30-B|POLICY|P_POLICY
    81|M30-C|POLICY|P_POLICY
    82|M30-D|POLICY|P_POLICY

`ByteWindowV1` applies only to the six `BYTE_WINDOW` rows above. Its `bytes`
member is lowercase, even-length ASCII hex, decodes exactly one or more bytes,
and re-encodes canonically with two lowercase hex characters per byte.
`byte_offset` is a U53 strictly less than the decoded length. APPLY copies the
complete immutable TARGET prestate, decodes `bytes`, XORs exactly the indexed
octet with `xor_u8`, writes the canonical re-encoding, reparses the complete
TARGET, recomputes every nested identity and binding from leaves to root, and
then sets `after_sha256=SHA256(JCS(complete transformed TARGET))`. A second
independent replay starts from the original prestate and must reproduce the
same complete transformed TARGET and digest. Hashing a decoded byte slice, a
NODE, a binding alone, uppercase/odd hex, an out-of-range offset, or applying
to the first replay output rejects with `NATIVE_MUTATION_REGISTRY_MISMATCH`.

All operators resolve every RFC 6901 pointer and original array index against
one immutable TARGET prestate. They validate target kind, payload kind,
distinctness, bounds, and all nested identity effects for all atomic targets
before changing a byte. Only after every validation succeeds is a private
copy transformed and committed as a unit. Same-array deletes execute by
descending original index; swaps read both original members before either
write; inserts use original indices; duplicate source members come from the
prestate. Any failure discards the private copy. Every one of the 83 rows
binds exactly one complete transformed TARGET digest using the hash domain
above; the two independent expanders must produce 83 targets and 83 equal
digests, with no partial target publication.

## 8. Closed mutation payload union

MutationPayloadV2 is a closed oneOf. Every nonnull member has kind, the fields
below, and payload_id=H("tetra.release.mutation-payload.v2",preceding fields):

- NONE is JSON null and is legal only for delete, duplicate, or swap.
- JCS_U53 has value in the U53 range.
- JCS_TEXT has one exact ShortText.
- JCS_ENUM has one exact EnumToken.
- JCS_ID has H("tetra.release.p339-mutant-identity.v1",{"role":role}).
- JCS_BINDING has B(MUTANT_ plus role,
  {"binding_role":role,"state":"NONNULL_MUTANT"}).
- JCS_RESOURCE has {"limit":8,"observed":9,"retained":true}.
- XOR_U8 has xor_u8 in 1..255.
- POLICY has one exact RecipePolicyV2 enum.
- EDGE has edge_kind and B(EDGE_ plus edge_kind,EDGE_VALUE(edge_kind)).
- RESULT has result_kind and the complete result object below.
- INSERT has insert_kind and the complete INSERT_VALUE below.

EDGE_VALUE is:

    {"edge_kind":edge_kind,"state":"ACTIVE_MUTANT",
     "source":B(EDGE_SOURCE_ plus edge_kind,{"role":"SOURCE"}),
     "destination":B(EDGE_DEST_ plus edge_kind,
                     {"role":"DESTINATION"})}

The eighteen EDGE enum values are exactly those used by the rows below. This
replaces all eighteen P330 prose EDGE payloads with ObjectBindingV1 values.

`SignedU53V1` is the only signed numeric type in this contract. It has exactly
`sign` and `magnitude`, where sign is `POSITIVE` or `NEGATIVE`, magnitude is a
JSON U53, `NEGATIVE` requires magnitude in `1..9007199254740991`, and
`POSITIVE` permits zero. Thus negative zero, a negative JSON integer, a
magnitude above U53, a plus/minus token, and an omitted sign all fail schema
validation before mutation. Its identity, when embedded in an identified
object, is covered by the containing identity and has no independent field.

The four complete RESULT objects are:

    STDOUT_NONE_TO_SOME:
      {"result_kind":"STDOUT_BYTES","before_hex":"4e6f6e650a",
       "after_hex":"536f6d650a"}
    RANGE_0_3_TO_NEG1_2:
      {"result_kind":"PARSED_RANGE",
       "before":{"start":{"sign":"POSITIVE","magnitude":0},
                 "end":{"sign":"POSITIVE","magnitude":3}},
       "after":{"start":{"sign":"NEGATIVE","magnitude":1},
                "end":{"sign":"POSITIVE","magnitude":2}}}
    STAGE2_PASS_STAGE3_FAIL:
      {"result_kind":"TWO_STAGE","stage2_before":"PASS",
       "stage2_after":"PASS","stage3_before":"PASS",
       "stage3_after":"FAIL"}
    STAGE2_FAIL_STAGE3_PASS:
      {"result_kind":"TWO_STAGE","stage2_before":"PASS",
       "stage2_after":"FAIL","stage3_before":"PASS",
       "stage3_after":"PASS"}

The eleven complete INSERT_VALUE entries are:

    RUSTUP_EXECUTES_EDGE:
      EDGE_VALUE(EXECUTES_RUSTUP_TO_COMPILER)
    AMBIENT_CARGO_HOME_READ_EDGE:
      EDGE_VALUE(READS_AMBIENT_CARGO_HOME)
    UNRECOGNIZED_ACTIVE_SOURCE_ROW:
      {"source_id":"SL-RUST-UNRECOGNIZED","state":"ACTIVE",
       "ordinal":8,
       "binding":B(UNRECOGNIZED_SOURCE,{"state":"ACTIVE"})}
    FOURTH_PATCH_ROW:
      {"ordinal":3,
       "path":"tools/native-bootstrap/patches/rust/extra.patch",
       "sha256":H("tetra.release.p339-extra-patch.v1",{"ordinal":3})}
    CRATES_REGISTRY_FETCH_EDGE:
      EDGE_VALUE(FETCHES_CRATES_REGISTRY)
    NETWORK_LLVM_TREE_FETCH_EDGE:
      EDGE_VALUE(FETCHES_NETWORK_LLVM_TREE)
    UNMANIFESTED_SUBMODULE_CHECKOUT_EDGE:
      EDGE_VALUE(CHECKS_OUT_UNMANIFESTED_SUBMODULE)
    UNSTABLE_LANGUAGE_FEATURE_ARG: -Zunstable-options
    UNSTABLE_LIBRARY_FEATURE_ARG: -Zforce-unstable-if-unmarked
    UNSTABLE_CARGO_FEATURE_ARG: -Zunstable-options
    UNSTABLE_TARGET_FEATURE_ARG: -Ctarget-feature=+unstable-p339

Thus JCS_INSERT payloads are complete JCS values rather than prose.

## 9. Complete mutation-row expansion

AT(target_id,pointer) expands to:

    {"target_binding":TARGET(target_id).binding,"pointer":pointer}

M supplies every variable field printed below. It expands to
NativeMutationRowV1 with:

    base_fixture_binding=BASE
    target_binding=TARGET(mutation_id).binding
    command_row_id=the section 6 CR identity for producer
    expected_exit=1
    receipt_schema=failure-receipt.v1
    publication_assertion=NO_ACCEPTING_ARTIFACT
    row_id=H("tetra.release.native-mutation-row.v1",
             every preceding expanded field)

Every null is literal. Every atomic target is a complete AT object. Here are
all 83 M inputs:

### Mutation row 00 — M01-A

    M(
      ordinal=0, mutation_id=M01-A,
      logical_case_id=M01,
      operator=EDGE_REBIND,
      pointer=/targets/M01-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(HISTORICAL_NIGHTLY_EXECUTES),
      atomic_target_count=1,
      atomic_targets=[
        AT(M01-A,/targets/M01-A/value)
      ],
      producer=build-native-bootstrap-capsule,
      expected_failure=RUST_OLD_NIGHTLY_REUSE)

### Mutation row 01 — M02-A

    M(
      ordinal=1, mutation_id=M02-A,
      logical_case_id=M02,
      operator=EDGE_REBIND,
      pointer=/targets/M02-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(HISTORICAL_BETA_EXECUTES),
      atomic_target_count=1,
      atomic_targets=[
        AT(M02-A,/targets/M02-A/value)
      ],
      producer=build-native-bootstrap-capsule,
      expected_failure=RUST_OLD_NIGHTLY_REUSE)

### Mutation row 02 — M03-A

    M(
      ordinal=2, mutation_id=M03-A,
      logical_case_id=M03,
      operator=EDGE_REBIND,
      pointer=/targets/M03-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(OFFICIAL_BINARY_RUSTC_EXECUTES),
      atomic_target_count=1,
      atomic_targets=[
        AT(M03-A,/targets/M03-A/value)
      ],
      producer=build-native-bootstrap-capsule,
      expected_failure=RUST_CAUSAL_BINARY_SEED)

### Mutation row 03 — M03-B

    M(
      ordinal=3, mutation_id=M03-B,
      logical_case_id=M03,
      operator=EDGE_REBIND,
      pointer=/targets/M03-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(OFFICIAL_BINARY_CARGO_EXECUTES),
      atomic_target_count=1,
      atomic_targets=[
        AT(M03-B,/targets/M03-B/value)
      ],
      producer=build-native-bootstrap-capsule,
      expected_failure=RUST_CAUSAL_BINARY_SEED)

### Mutation row 04 — M03-C

    M(
      ordinal=4, mutation_id=M03-C,
      logical_case_id=M03,
      operator=JCS_INSERT,
      pointer=/targets/M03-C/value,
      byte_offset=null, index_a=1, index_b=null,
      payload=INSERT(RUSTUP_EXECUTES_EDGE),
      atomic_target_count=1,
      atomic_targets=[
        AT(M03-C,/targets/M03-C/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_CAUSAL_BINARY_SEED)

### Mutation row 05 — M03-D

    M(
      ordinal=5, mutation_id=M03-D,
      logical_case_id=M03,
      operator=EDGE_REBIND,
      pointer=/targets/M03-D/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(DISTRO_PACKAGE_ARTIFACT_EXECUTES),
      atomic_target_count=1,
      atomic_targets=[
        AT(M03-D,/targets/M03-D/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_CAUSAL_BINARY_SEED)

### Mutation row 06 — M03-E

    M(
      ordinal=6, mutation_id=M03-E,
      logical_case_id=M03,
      operator=JCS_INSERT,
      pointer=/targets/M03-E/value,
      byte_offset=null, index_a=0, index_b=null,
      payload=INSERT(AMBIENT_CARGO_HOME_READ_EDGE),
      atomic_target_count=1,
      atomic_targets=[
        AT(M03-E,/targets/M03-E/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_CAUSAL_BINARY_SEED)

### Mutation row 07 — M04-A

    M(
      ordinal=7, mutation_id=M04-A,
      logical_case_id=M04,
      operator=JCS_REPLACE,
      pointer=/targets/M04-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_TEXT(1.97.0),
      atomic_target_count=1,
      atomic_targets=[
        AT(M04-A,/targets/M04-A/value)
      ],
      producer=capture-native-bootstrap-sources,
      expected_failure=RUST_SOURCE_IDENTITY_MISMATCH)

### Mutation row 08 — M04-B

    M(
      ordinal=8, mutation_id=M04-B,
      logical_case_id=M04,
      operator=JCS_REPLACE,
      pointer=/targets/M04-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_U53(242787897),
      atomic_target_count=1,
      atomic_targets=[
        AT(M04-B,/targets/M04-B/value)
      ],
      producer=capture-native-bootstrap-sources,
      expected_failure=SOURCE_ARTIFACT_SIZE_MISMATCH)

### Mutation row 09 — M04-C

    M(
      ordinal=9, mutation_id=M04-C,
      logical_case_id=M04,
      operator=BYTE_XOR,
      pointer=/targets/M04-C/value,
      byte_offset=0, index_a=null, index_b=null,
      payload=XOR_U8(1),
      atomic_target_count=1,
      atomic_targets=[
        AT(M04-C,/targets/M04-C/value)
      ],
      producer=capture-native-bootstrap-sources,
      expected_failure=SOURCE_ARTIFACT_DIGEST_MISMATCH)

### Mutation row 10 — M04-D

    M(
      ordinal=10, mutation_id=M04-D,
      logical_case_id=M04,
      operator=BYTE_XOR,
      pointer=/targets/M04-D/value,
      byte_offset=0, index_a=null, index_b=null,
      payload=XOR_U8(1),
      atomic_target_count=1,
      atomic_targets=[
        AT(M04-D,/targets/M04-D/value)
      ],
      producer=capture-native-bootstrap-sources,
      expected_failure=RUST_MANIFEST_SIGNATURE_INVALID)

### Mutation row 11 — M04-E

    M(
      ordinal=11, mutation_id=M04-E,
      logical_case_id=M04,
      operator=BYTE_XOR,
      pointer=/targets/M04-E/value,
      byte_offset=0, index_a=null, index_b=null,
      payload=XOR_U8(1),
      atomic_target_count=1,
      atomic_targets=[
        AT(M04-E,/targets/M04-E/value)
      ],
      producer=capture-native-bootstrap-sources,
      expected_failure=RUST_MANIFEST_SIGNATURE_INVALID)

### Mutation row 12 — M04-F

    M(
      ordinal=12, mutation_id=M04-F,
      logical_case_id=M04,
      operator=BYTE_XOR,
      pointer=/targets/M04-F/value,
      byte_offset=0, index_a=null, index_b=null,
      payload=XOR_U8(1),
      atomic_target_count=1,
      atomic_targets=[
        AT(M04-F,/targets/M04-F/value)
      ],
      producer=capture-native-bootstrap-sources,
      expected_failure=RUST_MANIFEST_SIGNATURE_INVALID)

### Mutation row 13 — M04-G

    M(
      ordinal=13, mutation_id=M04-G,
      logical_case_id=M04,
      operator=JCS_REPLACE,
      pointer=/targets/M04-G/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_U53(53),
      atomic_target_count=1,
      atomic_targets=[
        AT(M04-G,/targets/M04-G/value)
      ],
      producer=capture-native-bootstrap-sources,
      expected_failure=RUST_SOURCE_IDENTITY_MISMATCH)

### Mutation row 14 — M05-A

    M(
      ordinal=14, mutation_id=M05-A,
      logical_case_id=M05,
      operator=JCS_REPLACE,
      pointer=/targets/M05-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_U53(46),
      atomic_target_count=1,
      atomic_targets=[
        AT(M05-A,/targets/M05-A/value)
      ],
      producer=capture-native-bootstrap-sources,
      expected_failure=RUST_MANIFEST_SIGNATURE_INVALID)

### Mutation row 15 — M06-A

    M(
      ordinal=15, mutation_id=M06-A,
      logical_case_id=M06,
      operator=EDGE_REBIND,
      pointer=/targets/M06-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(SAME_VERSION_UNEQUAL_SOURCE),
      atomic_target_count=1,
      atomic_targets=[
        AT(M06-A,/targets/M06-A/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_SOURCE_LOCK_SUBSTITUTION)

### Mutation row 16 — M07-A

    M(
      ordinal=16, mutation_id=M07-A,
      logical_case_id=M07,
      operator=JCS_DELETE,
      pointer=/targets/M07-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M07-A,/targets/M07-A/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_SOURCE_LOCK_SUBSTITUTION)

### Mutation row 17 — M07-B

    M(
      ordinal=17, mutation_id=M07-B,
      logical_case_id=M07,
      operator=JCS_DUPLICATE,
      pointer=/targets/M07-B/value,
      byte_offset=null, index_a=0, index_b=null,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M07-B,/targets/M07-B/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_SOURCE_LOCK_SUBSTITUTION)

### Mutation row 18 — M07-C

    M(
      ordinal=18, mutation_id=M07-C,
      logical_case_id=M07,
      operator=JCS_SWAP,
      pointer=/targets/M07-C/value,
      byte_offset=null, index_a=0, index_b=1,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M07-C,/targets/M07-C/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_SOURCE_LOCK_SUBSTITUTION)

### Mutation row 19 — M07-D

    M(
      ordinal=19, mutation_id=M07-D,
      logical_case_id=M07,
      operator=JCS_INSERT,
      pointer=/targets/M07-D/value,
      byte_offset=null, index_a=1, index_b=null,
      payload=INSERT(UNRECOGNIZED_ACTIVE_SOURCE_ROW),
      atomic_target_count=1,
      atomic_targets=[
        AT(M07-D,/targets/M07-D/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_SOURCE_LOCK_SUBSTITUTION)

### Mutation row 20 — M08-A

    M(
      ordinal=20, mutation_id=M08-A,
      logical_case_id=M08,
      operator=BYTE_XOR,
      pointer=/targets/M08-A/value,
      byte_offset=0, index_a=null, index_b=null,
      payload=XOR_U8(1),
      atomic_target_count=1,
      atomic_targets=[
        AT(M08-A,/targets/M08-A/value)
      ],
      producer=bind-rust-stage0,
      expected_failure=RUST_STAGE0_MISMATCH)

### Mutation row 21 — M08-B

    M(
      ordinal=21, mutation_id=M08-B,
      logical_case_id=M08,
      operator=JCS_REPLACE,
      pointer=/targets/M08-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_TEXT(1.95.0),
      atomic_target_count=1,
      atomic_targets=[
        AT(M08-B,/targets/M08-B/value)
      ],
      producer=bind-rust-stage0,
      expected_failure=RUST_STAGE0_MISMATCH)

### Mutation row 22 — M08-C

    M(
      ordinal=22, mutation_id=M08-C,
      logical_case_id=M08,
      operator=JCS_REPLACE,
      pointer=/targets/M08-C/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_U53(97),
      atomic_target_count=1,
      atomic_targets=[
        AT(M08-C,/targets/M08-C/value)
      ],
      producer=bind-rust-stage0,
      expected_failure=RUST_STAGE0_MISMATCH)

### Mutation row 23 — M08-D

    M(
      ordinal=23, mutation_id=M08-D,
      logical_case_id=M08,
      operator=JCS_REPLACE,
      pointer=/targets/M08-D/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_U53(86),
      atomic_target_count=1,
      atomic_targets=[
        AT(M08-D,/targets/M08-D/value)
      ],
      producer=bind-rust-stage0,
      expected_failure=RUST_STAGE0_MISMATCH)

### Mutation row 24 — M08-E

    M(
      ordinal=24, mutation_id=M08-E,
      logical_case_id=M08,
      operator=JCS_REPLACE,
      pointer=/targets/M08-E/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_ENUM(SL-RUST-1_95_0),
      atomic_target_count=1,
      atomic_targets=[
        AT(M08-E,/targets/M08-E/value)
      ],
      producer=bind-rust-stage0,
      expected_failure=RUST_STAGE0_MISMATCH)

### Mutation row 25 — M09-A

    M(
      ordinal=25, mutation_id=M09-A,
      logical_case_id=M09,
      operator=EDGE_REBIND,
      pointer=/targets/M09-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(NEXT_MATRIX_CELL_STAGE0),
      atomic_target_count=1,
      atomic_targets=[
        AT(M09-A,/targets/M09-A/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_STAGE0_MISMATCH)

### Mutation row 26 — M10-A

    M(
      ordinal=26, mutation_id=M10-A,
      logical_case_id=M10,
      operator=POLICY_REBIND,
      pointer=/targets/M10-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=POLICY(RAW_UTF8),
      atomic_target_count=1,
      atomic_targets=[
        AT(M10-A,/targets/M10-A/value)
      ],
      producer=derive-rust-source-tree,
      expected_failure=RUST_TREE_INVALID)

### Mutation row 27 — M10-B

    M(
      ordinal=27, mutation_id=M10-B,
      logical_case_id=M10,
      operator=POLICY_REBIND,
      pointer=/targets/M10-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=POLICY(FOLLOW_ON_EXTRACT),
      atomic_target_count=1,
      atomic_targets=[
        AT(M10-B,/targets/M10-B/value)
      ],
      producer=derive-rust-source-tree,
      expected_failure=RUST_TREE_INVALID)

### Mutation row 28 — M11-A

    M(
      ordinal=28, mutation_id=M11-A,
      logical_case_id=M11,
      operator=JCS_INSERT,
      pointer=/targets/M11-A/value,
      byte_offset=null, index_a=3, index_b=null,
      payload=INSERT(FOURTH_PATCH_ROW),
      atomic_target_count=1,
      atomic_targets=[
        AT(M11-A,/targets/M11-A/value)
      ],
      producer=manifest-native-bootstrap-patches,
      expected_failure=RUST_PATCH_SET_MISMATCH)

### Mutation row 29 — M11-B

    M(
      ordinal=29, mutation_id=M11-B,
      logical_case_id=M11,
      operator=JCS_SWAP,
      pointer=/targets/M11-B/value,
      byte_offset=null, index_a=0, index_b=1,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M11-B,/targets/M11-B/value)
      ],
      producer=manifest-native-bootstrap-patches,
      expected_failure=RUST_PATCH_SET_MISMATCH)

### Mutation row 30 — M12-A

    M(
      ordinal=30, mutation_id=M12-A,
      logical_case_id=M12,
      operator=JCS_INSERT,
      pointer=/targets/M12-A/value,
      byte_offset=null, index_a=0, index_b=null,
      payload=INSERT(CRATES_REGISTRY_FETCH_EDGE),
      atomic_target_count=1,
      atomic_targets=[
        AT(M12-A,/targets/M12-A/value)
      ],
      producer=derive-rust-vendored-closure,
      expected_failure=RUST_VENDOR_CLOSURE_MISMATCH)

### Mutation row 31 — M12-B

    M(
      ordinal=31, mutation_id=M12-B,
      logical_case_id=M12,
      operator=JCS_INSERT,
      pointer=/targets/M12-B/value,
      byte_offset=null, index_a=0, index_b=null,
      payload=INSERT(NETWORK_LLVM_TREE_FETCH_EDGE),
      atomic_target_count=1,
      atomic_targets=[
        AT(M12-B,/targets/M12-B/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_LLVM_GITLINK_MISMATCH)

### Mutation row 32 — M12-C

    M(
      ordinal=32, mutation_id=M12-C,
      logical_case_id=M12,
      operator=EDGE_REBIND,
      pointer=/targets/M12-C/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(DOWNLOADED_BINARY_EXECUTES),
      atomic_target_count=1,
      atomic_targets=[
        AT(M12-C,/targets/M12-C/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_CAUSAL_BINARY_SEED)

### Mutation row 33 — M12-D

    M(
      ordinal=33, mutation_id=M12-D,
      logical_case_id=M12,
      operator=JCS_INSERT,
      pointer=/targets/M12-D/value,
      byte_offset=null, index_a=0, index_b=null,
      payload=INSERT(UNMANIFESTED_SUBMODULE_CHECKOUT_EDGE),
      atomic_target_count=1,
      atomic_targets=[
        AT(M12-D,/targets/M12-D/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_LLVM_GITLINK_MISMATCH)

### Mutation row 34 — M13-A

    M(
      ordinal=34, mutation_id=M13-A,
      logical_case_id=M13,
      operator=JCS_DELETE,
      pointer=/targets/M13-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M13-A,/targets/M13-A/value)
      ],
      producer=run-rust-compiler-repair-corpus,
      expected_failure=RUST_REPAIR_COMMIT_MISMATCH)

### Mutation row 35 — M13-B

    M(
      ordinal=35, mutation_id=M13-B,
      logical_case_id=M13,
      operator=JCS_REPLACE,
      pointer=/targets/M13-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_TEXT(llvm_prior_commit),
      atomic_target_count=1,
      atomic_targets=[
        AT(M13-B,/targets/M13-B/value)
      ],
      producer=run-rust-compiler-repair-corpus,
      expected_failure=RUST_LLVM_GITLINK_MISMATCH)

### Mutation row 36 — M13-C

    M(
      ordinal=36, mutation_id=M13-C,
      logical_case_id=M13,
      operator=JCS_DELETE,
      pointer=/targets/M13-C/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M13-C,/targets/M13-C/value)
      ],
      producer=run-rust-compiler-repair-corpus,
      expected_failure=RUST_REPAIR_FILE_MISMATCH)

### Mutation row 37 — M14-A

    M(
      ordinal=37, mutation_id=M14-A,
      logical_case_id=M14,
      operator=JCS_DELETE,
      pointer=/targets/M14-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M14-A,/targets/M14-A/value)
      ],
      producer=run-rust-compiler-repair-corpus,
      expected_failure=RUST_REPAIR_INCLUSION_MISSING)

### Mutation row 38 — M14-B

    M(
      ordinal=38, mutation_id=M14-B,
      logical_case_id=M14,
      operator=JCS_REPLACE,
      pointer=/targets/M14-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_ENUM(SOURCE_ASSERTION),
      atomic_target_count=1,
      atomic_targets=[
        AT(M14-B,/targets/M14-B/value)
      ],
      producer=run-rust-compiler-repair-corpus,
      expected_failure=RUST_REPAIR_INCLUSION_MISSING)

### Mutation row 39 — M14-C

    M(
      ordinal=39, mutation_id=M14-C,
      logical_case_id=M14,
      operator=JCS_DUPLICATE,
      pointer=/targets/M14-C/value,
      byte_offset=null, index_a=2, index_b=null,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M14-C,/targets/M14-C/value)
      ],
      producer=run-rust-compiler-repair-corpus,
      expected_failure=RUST_REPAIR_INCLUSION_MISSING)

### Mutation row 40 — M14-D

    M(
      ordinal=40, mutation_id=M14-D,
      logical_case_id=M14,
      operator=JCS_SWAP,
      pointer=/targets/M14-D/value,
      byte_offset=null, index_a=2, index_b=3,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M14-D,/targets/M14-D/value)
      ],
      producer=run-rust-compiler-repair-corpus,
      expected_failure=RUST_REPAIR_INCLUSION_MISSING)

### Mutation row 41 — M15-A

    M(
      ordinal=41, mutation_id=M15-A,
      logical_case_id=M15,
      operator=RESULT_REBIND,
      pointer=/targets/M15-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=RESULT(STDOUT_NONE_TO_SOME),
      atomic_target_count=1,
      atomic_targets=[
        AT(M15-A,/targets/M15-A/value)
      ],
      producer=run-rust-compiler-repair-corpus,
      expected_failure=RUST_REPAIR_REGRESSION_FAILED)

### Mutation row 42 — M16-A

    M(
      ordinal=42, mutation_id=M16-A,
      logical_case_id=M16,
      operator=RESULT_REBIND,
      pointer=/targets/M16-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=RESULT(RANGE_0_3_TO_NEG1_2),
      atomic_target_count=1,
      atomic_targets=[
        AT(M16-A,/targets/M16-A/value)
      ],
      producer=run-rust-compiler-repair-corpus,
      expected_failure=RUST_REPAIR_REGRESSION_FAILED)

### Mutation row 43 — M16-B

    M(
      ordinal=43, mutation_id=M16-B,
      logical_case_id=M16,
      operator=JCS_DELETE,
      pointer=/targets/M16-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M16-B,/targets/M16-B/value)
      ],
      producer=run-rust-compiler-repair-corpus,
      expected_failure=RUST_REPAIR_REGRESSION_FAILED)

### Mutation row 44 — M17-A

    M(
      ordinal=44, mutation_id=M17-A,
      logical_case_id=M17,
      operator=JCS_REPLACE,
      pointer=/targets/M17-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_ENUM(WIDENED_RANGE),
      atomic_target_count=1,
      atomic_targets=[
        AT(M17-A,/targets/M17-A/value)
      ],
      producer=run-rust-compiler-repair-corpus,
      expected_failure=RUST_REPAIR_REGRESSION_FAILED)

### Mutation row 45 — M18-A

    M(
      ordinal=45, mutation_id=M18-A,
      logical_case_id=M18,
      operator=RESULT_REBIND,
      pointer=/targets/M18-A/values/0,
      byte_offset=null, index_a=null, index_b=null,
      payload=RESULT(STAGE2_PASS_STAGE3_FAIL),
      atomic_target_count=2,
      atomic_targets=[
        AT(M18-A,/targets/M18-A/values/0),
        AT(M18-A,/targets/M18-A/values/1)
      ],
      producer=qualify-native-bootstrap-capsule,
      expected_failure=RUST_REPAIR_REGRESSION_FAILED)

### Mutation row 46 — M18-B

    M(
      ordinal=46, mutation_id=M18-B,
      logical_case_id=M18,
      operator=RESULT_REBIND,
      pointer=/targets/M18-B/values/0,
      byte_offset=null, index_a=null, index_b=null,
      payload=RESULT(STAGE2_FAIL_STAGE3_PASS),
      atomic_target_count=2,
      atomic_targets=[
        AT(M18-B,/targets/M18-B/values/0),
        AT(M18-B,/targets/M18-B/values/1)
      ],
      producer=qualify-native-bootstrap-capsule,
      expected_failure=RUST_REPAIR_REGRESSION_FAILED)

### Mutation row 47 — M19-A

    M(
      ordinal=47, mutation_id=M19-A,
      logical_case_id=M19,
      operator=JCS_DELETE,
      pointer=/targets/M19-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M19-A,/targets/M19-A/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_CROSS_CELL_MISMATCH)

### Mutation row 48 — M19-B

    M(
      ordinal=48, mutation_id=M19-B,
      logical_case_id=M19,
      operator=POLICY_REBIND,
      pointer=/targets/M19-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=POLICY(DIGEST_ONLY),
      atomic_target_count=1,
      atomic_targets=[
        AT(M19-B,/targets/M19-B/value)
      ],
      producer=qualify-native-bootstrap-capsule,
      expected_failure=RUST_CROSS_CELL_MISMATCH)

### Mutation row 49 — M19-C

    M(
      ordinal=49, mutation_id=M19-C,
      logical_case_id=M19,
      operator=JCS_DELETE,
      pointer=/targets/M19-C/values/0,
      byte_offset=null, index_a=null, index_b=null,
      payload=NONE,
      atomic_target_count=2,
      atomic_targets=[
        AT(M19-C,/targets/M19-C/values/0),
        AT(M19-C,/targets/M19-C/values/1)
      ],
      producer=qualify-native-bootstrap-capsule,
      expected_failure=RUST_CROSS_CELL_MISMATCH)

### Mutation row 50 — M20-A

    M(
      ordinal=50, mutation_id=M20-A,
      logical_case_id=M20,
      operator=EDGE_REBIND,
      pointer=/targets/M20-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(V2_OUTPUT_REBIND),
      atomic_target_count=1,
      atomic_targets=[
        AT(M20-A,/targets/M20-A/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_STALE_REPORT)

### Mutation row 51 — M20-B

    M(
      ordinal=51, mutation_id=M20-B,
      logical_case_id=M20,
      operator=EDGE_REBIND,
      pointer=/targets/M20-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(V2_EQUALITY_RECEIPT_REBIND),
      atomic_target_count=1,
      atomic_targets=[
        AT(M20-B,/targets/M20-B/value)
      ],
      producer=qualify-native-bootstrap-capsule,
      expected_failure=RUST_STALE_REPORT)

### Mutation row 52 — M20-C

    M(
      ordinal=52, mutation_id=M20-C,
      logical_case_id=M20,
      operator=EDGE_REBIND,
      pointer=/targets/M20-C/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(OLD_TOOLCHAIN_MATERIALIZATION),
      atomic_target_count=1,
      atomic_targets=[
        AT(M20-C,/targets/M20-C/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=MATERIALIZATION_STALE_TOOLCHAIN)

### Mutation row 53 — M20-D

    M(
      ordinal=53, mutation_id=M20-D,
      logical_case_id=M20,
      operator=EDGE_REBIND,
      pointer=/targets/M20-D/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(OLD_TOOLCHAIN_VALIDATION_REPORT),
      atomic_target_count=1,
      atomic_targets=[
        AT(M20-D,/targets/M20-D/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=RUST_STALE_REPORT)

### Mutation row 54 — M20-E

    M(
      ordinal=54, mutation_id=M20-E,
      logical_case_id=M20,
      operator=EDGE_REBIND,
      pointer=/targets/M20-E/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(OLD_TOOLCHAIN_QUALIFICATION),
      atomic_target_count=1,
      atomic_targets=[
        AT(M20-E,/targets/M20-E/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=RUST_STALE_REPORT)

### Mutation row 55 — M20-F

    M(
      ordinal=55, mutation_id=M20-F,
      logical_case_id=M20,
      operator=EDGE_REBIND,
      pointer=/targets/M20-F/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(OLD_TOOLCHAIN_ARCHITECTURE_REVIEW),
      atomic_target_count=1,
      atomic_targets=[
        AT(M20-F,/targets/M20-F/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=RUST_STALE_REPORT)

### Mutation row 56 — M20-G

    M(
      ordinal=56, mutation_id=M20-G,
      logical_case_id=M20,
      operator=EDGE_REBIND,
      pointer=/targets/M20-G/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(OLD_TOOLCHAIN_PRODUCTION_REVIEW),
      atomic_target_count=1,
      atomic_targets=[
        AT(M20-G,/targets/M20-G/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=RUST_STALE_REPORT)

### Mutation row 57 — M20-H

    M(
      ordinal=57, mutation_id=M20-H,
      logical_case_id=M20,
      operator=EDGE_REBIND,
      pointer=/targets/M20-H/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(OLD_TOOLCHAIN_ACCEPTED_BINDING),
      atomic_target_count=1,
      atomic_targets=[
        AT(M20-H,/targets/M20-H/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=RUST_STALE_REPORT)

### Mutation row 58 — M20-I

    M(
      ordinal=58, mutation_id=M20-I,
      logical_case_id=M20,
      operator=EDGE_REBIND,
      pointer=/targets/M20-I/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(OLD_TOOLCHAIN_CLAIM),
      atomic_target_count=1,
      atomic_targets=[
        AT(M20-I,/targets/M20-I/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=RUST_STALE_REPORT)

### Mutation row 59 — M20-J

    M(
      ordinal=59, mutation_id=M20-J,
      logical_case_id=M20,
      operator=EDGE_REBIND,
      pointer=/targets/M20-J/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=EDGE(OLD_TOOLCHAIN_POINTER),
      atomic_target_count=1,
      atomic_targets=[
        AT(M20-J,/targets/M20-J/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=RUST_STALE_REPORT)

### Mutation row 60 — M21-A

    M(
      ordinal=60, mutation_id=M21-A,
      logical_case_id=M21,
      operator=JCS_INSERT,
      pointer=/targets/M21-A/value,
      byte_offset=null, index_a=0, index_b=null,
      payload=INSERT(UNSTABLE_LANGUAGE_FEATURE_ARG),
      atomic_target_count=1,
      atomic_targets=[
        AT(M21-A,/targets/M21-A/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_FEATURE_WIDENING)

### Mutation row 61 — M21-B

    M(
      ordinal=61, mutation_id=M21-B,
      logical_case_id=M21,
      operator=JCS_INSERT,
      pointer=/targets/M21-B/value,
      byte_offset=null, index_a=0, index_b=null,
      payload=INSERT(UNSTABLE_LIBRARY_FEATURE_ARG),
      atomic_target_count=1,
      atomic_targets=[
        AT(M21-B,/targets/M21-B/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_FEATURE_WIDENING)

### Mutation row 62 — M21-C

    M(
      ordinal=62, mutation_id=M21-C,
      logical_case_id=M21,
      operator=JCS_INSERT,
      pointer=/targets/M21-C/value,
      byte_offset=null, index_a=0, index_b=null,
      payload=INSERT(UNSTABLE_CARGO_FEATURE_ARG),
      atomic_target_count=1,
      atomic_targets=[
        AT(M21-C,/targets/M21-C/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_FEATURE_WIDENING)

### Mutation row 63 — M21-D

    M(
      ordinal=63, mutation_id=M21-D,
      logical_case_id=M21,
      operator=JCS_INSERT,
      pointer=/targets/M21-D/value,
      byte_offset=null, index_a=0, index_b=null,
      payload=INSERT(UNSTABLE_TARGET_FEATURE_ARG),
      atomic_target_count=1,
      atomic_targets=[
        AT(M21-D,/targets/M21-D/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_FEATURE_WIDENING)

### Mutation row 64 — M22-A

    M(
      ordinal=64, mutation_id=M22-A,
      logical_case_id=M22,
      operator=JCS_REPLACE,
      pointer=/targets/M22-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_TEXT(1.97),
      atomic_target_count=1,
      atomic_targets=[
        AT(M22-A,/targets/M22-A/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_PIN_POLICY_MISMATCH)

### Mutation row 65 — M22-B

    M(
      ordinal=65, mutation_id=M22-B,
      logical_case_id=M22,
      operator=JCS_REPLACE,
      pointer=/targets/M22-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_TEXT(>=1.97.1),
      atomic_target_count=1,
      atomic_targets=[
        AT(M22-B,/targets/M22-B/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_PIN_POLICY_MISMATCH)

### Mutation row 66 — M22-C

    M(
      ordinal=66, mutation_id=M22-C,
      logical_case_id=M22,
      operator=JCS_REPLACE,
      pointer=/targets/M22-C/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_ENUM(stable),
      atomic_target_count=1,
      atomic_targets=[
        AT(M22-C,/targets/M22-C/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_PIN_POLICY_MISMATCH)

### Mutation row 67 — M22-D

    M(
      ordinal=67, mutation_id=M22-D,
      logical_case_id=M22,
      operator=JCS_REPLACE,
      pointer=/targets/M22-D/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_ENUM(nightly),
      atomic_target_count=1,
      atomic_targets=[
        AT(M22-D,/targets/M22-D/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_PIN_POLICY_MISMATCH)

### Mutation row 68 — M23-A

    M(
      ordinal=68, mutation_id=M23-A,
      logical_case_id=M23,
      operator=JCS_REPLACE,
      pointer=/targets/M23-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_ENUM(A8-AUTHORING),
      atomic_target_count=1,
      atomic_targets=[
        AT(M23-A,/targets/M23-A/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=A8_PRODUCT_BINDING_KIND_MISMATCH)

### Mutation row 69 — M23-B

    M(
      ordinal=69, mutation_id=M23-B,
      logical_case_id=M23,
      operator=JCS_REPLACE,
      pointer=/targets/M23-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_BINDING(NONNULL_PRODUCT_BINDING),
      atomic_target_count=1,
      atomic_targets=[
        AT(M23-B,/targets/M23-B/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=A8_PRODUCT_BINDING_KIND_MISMATCH)

### Mutation row 70 — M24-A

    M(
      ordinal=70, mutation_id=M24-A,
      logical_case_id=M24,
      operator=JCS_REPLACE,
      pointer=/targets/M24-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_U53(1),
      atomic_target_count=1,
      atomic_targets=[
        AT(M24-A,/targets/M24-A/value)
      ],
      producer=publish-a8-product-binding,
      expected_failure=A8_PRODUCT_REVIEW_INCOMPLETE)

### Mutation row 71 — M24-B

    M(
      ordinal=71, mutation_id=M24-B,
      logical_case_id=M24,
      operator=JCS_REPLACE,
      pointer=/targets/M24-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_U53(1),
      atomic_target_count=1,
      atomic_targets=[
        AT(M24-B,/targets/M24-B/value)
      ],
      producer=publish-a8-product-binding,
      expected_failure=A8_PRODUCT_REVIEW_INCOMPLETE)

### Mutation row 72 — M25-A

    M(
      ordinal=72, mutation_id=M25-A,
      logical_case_id=M25,
      operator=JCS_REPLACE,
      pointer=/targets/M25-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_ID(SUBJECT_PRODUCER_ID),
      atomic_target_count=1,
      atomic_targets=[
        AT(M25-A,/targets/M25-A/value)
      ],
      producer=publish-a8-product-binding,
      expected_failure=A8_PRODUCT_REVIEW_INCOMPLETE)

### Mutation row 73 — M25-B

    M(
      ordinal=73, mutation_id=M25-B,
      logical_case_id=M25,
      operator=JCS_REPLACE,
      pointer=/targets/M25-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_ID(PUBLISHER_ID),
      atomic_target_count=1,
      atomic_targets=[
        AT(M25-B,/targets/M25-B/value)
      ],
      producer=publish-a8-product-binding,
      expected_failure=A8_PRODUCT_REVIEW_INCOMPLETE)

### Mutation row 74 — M26-A

    M(
      ordinal=74, mutation_id=M26-A,
      logical_case_id=M26,
      operator=BYTE_XOR,
      pointer=/targets/M26-A/value,
      byte_offset=0, index_a=null, index_b=null,
      payload=XOR_U8(1),
      atomic_target_count=1,
      atomic_targets=[
        AT(M26-A,/targets/M26-A/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=A8_PRODUCT_BINDING_STALE)

### Mutation row 75 — M27-A

    M(
      ordinal=75, mutation_id=M27-A,
      logical_case_id=M27,
      operator=JCS_REPLACE,
      pointer=/targets/M27-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_ENUM(SOURCE_CAPTURE),
      atomic_target_count=1,
      atomic_targets=[
        AT(M27-A,/targets/M27-A/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_STALE_REPORT)

### Mutation row 76 — M27-B

    M(
      ordinal=76, mutation_id=M27-B,
      logical_case_id=M27,
      operator=JCS_REPLACE,
      pointer=/targets/M27-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_ENUM(QUALIFICATION),
      atomic_target_count=1,
      atomic_targets=[
        AT(M27-B,/targets/M27-B/value)
      ],
      producer=validate-a8-product-binding,
      expected_failure=RUST_STALE_REPORT)

### Mutation row 77 — M28-A

    M(
      ordinal=77, mutation_id=M28-A,
      logical_case_id=M28,
      operator=JCS_DELETE,
      pointer=/targets/M28-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=NONE,
      atomic_target_count=1,
      atomic_targets=[
        AT(M28-A,/targets/M28-A/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_DIRTY_SOURCE_MISMATCH)

### Mutation row 78 — M29-A

    M(
      ordinal=78, mutation_id=M29-A,
      logical_case_id=M29,
      operator=JCS_REPLACE,
      pointer=/targets/M29-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=JCS_RESOURCE(LIMIT_PLUS_ONE_RETAIN_OUTPUT),
      atomic_target_count=1,
      atomic_targets=[
        AT(M29-A,/targets/M29-A/value)
      ],
      producer=qualify-native-bootstrap-capsule,
      expected_failure=RUST_RESOURCE_LIMIT)

### Mutation row 79 — M30-A

    M(
      ordinal=79, mutation_id=M30-A,
      logical_case_id=M30,
      operator=POLICY_REBIND,
      pointer=/targets/M30-A/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=POLICY(FALLBACK_RUST_1_97_0),
      atomic_target_count=1,
      atomic_targets=[
        AT(M30-A,/targets/M30-A/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_PIN_POLICY_MISMATCH)

### Mutation row 80 — M30-B

    M(
      ordinal=80, mutation_id=M30-B,
      logical_case_id=M30,
      operator=POLICY_REBIND,
      pointer=/targets/M30-B/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=POLICY(REFRESH_LATEST_STABLE),
      atomic_target_count=1,
      atomic_targets=[
        AT(M30-B,/targets/M30-B/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_PIN_POLICY_MISMATCH)

### Mutation row 81 — M30-C

    M(
      ordinal=81, mutation_id=M30-C,
      logical_case_id=M30,
      operator=POLICY_REBIND,
      pointer=/targets/M30-C/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=POLICY(PROMPT_USER),
      atomic_target_count=1,
      atomic_targets=[
        AT(M30-C,/targets/M30-C/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_PIN_POLICY_MISMATCH)

### Mutation row 82 — M30-D

    M(
      ordinal=82, mutation_id=M30-D,
      logical_case_id=M30,
      operator=POLICY_REBIND,
      pointer=/targets/M30-D/value,
      byte_offset=null, index_a=null, index_b=null,
      payload=POLICY(IMPLEMENTER_SELECTS_PIN),
      atomic_target_count=1,
      atomic_targets=[
        AT(M30-D,/targets/M30-D/value)
      ],
      producer=validate-native-bootstrap-capsule,
      expected_failure=RUST_PIN_POLICY_MISMATCH)


The complete NativeMutationRegistryV1 is:

    schema:
      https://tetra-lang.org/schemas/release/
      native-mutation-registry.v1.schema.json
    decision_id: TD-010F-A8-PRODUCT-CAPSULE-V3
    registry_version: 1
    logical_case_count: 30
    execution_count: 83
    base_fixture: the complete positive fixture and BASE binding above
    mutations: the 83 expanded M objects in ordinal order
    ordered_rows_sha256: SHA256(JCS(mutations))
    limits:
      mutation_count: 83
      maximum_atomic_target_count: 2
      maximum_json_integer: 9007199254740991
    nonclaims:
      [NO_RUNTIME_EXECUTION,NO_CURRENT_VALIDATOR_DIGESTS,
       NO_ACCEPTING_ARTIFACT]
    registry_id:
      H("tetra.release.native-mutation-registry.v1",
        every preceding field)

The registry has exactly 33 distinct producer/failure memberships. For each
mutation, `expected_failure` must occur in the expanded producer command's
`failure_classes`. A nonempty mutation-membership-minus-command-classes set
rejects with NATIVE_COMMAND_SOURCE_REGISTRY_MISMATCH before either validator
executes. Extra command classes remain legal only when another positive or
transaction arm in this contract requires them.

## 10. Exact 166-result registry

At G0, A is the opened digest-bound Go mutation validator and B is the
source-disjoint accepted A8-AUTHORING Python mutation verifier. Their complete
CommandBindingEvidenceV1 values supply validator_sha256; producer bindings
supply producer_sha256. Neither digest is caller input.

FR(engine,row) is the complete FailureReceiptV1:

    schema: exact failure-receipt.v1 URI
    decision_id: TD-010F-A8-PRODUCT-CAPSULE-V3
    producer: row.producer
    producer_sha256: opened producer executable digest
    command_row_id: row.command_row_id
    attempt_id:
      H("tetra.release.mutation-attempt.v1",
        {"engine":engine,"mutation_id":row.mutation_id})
    failure_class: row.expected_failure
    exit_status: 1
    input_set_id: NativeMutationRegistryV1.registry_id
    diagnostic_bytes:
      len(JCS({"engine":engine,"mutation_id":row.mutation_id,
               "failure":row.expected_failure}))
    diagnostic_sha256: SHA256(the same diagnostic JCS)
    publication_state: NO_PUBLICATION
    limits: {"maximum_diagnostic_bytes":65536}
    nonclaims: [NO_ACCEPTING_ARTIFACT,NO_EXTERNAL_PUBLICATION]
    receipt_id:
      H("tetra.release.failure-receipt.v1",every preceding field)

ER(engine,row) is the complete MutationReceiptV1:

    schema: exact mutation-receipt.v1 URI
    mutation_id: row.mutation_id
    validator: engine's exact executable_id
    validator_sha256: opened validator executable digest
    producer: row.producer
    producer_sha256: opened producer executable digest
    transformed_input_sha256: TARGET(row).after_sha256
    exit_status: 1
    observed_failure: row.expected_failure
    expected_failure: row.expected_failure
    failure_receipt: FR(engine,row)
    publication_state: NO_PUBLICATION
    result: PASS
    receipt_id:
      H("tetra.release.mutation-receipt.v1",every preceding field)

The ordered projection below is exhaustive. Each line expands to one complete
ER object. A occupies ordinals 0..82; B occupies 83..165:
    000: ER(A,M01-A)
    001: ER(A,M02-A)
    002: ER(A,M03-A)
    003: ER(A,M03-B)
    004: ER(A,M03-C)
    005: ER(A,M03-D)
    006: ER(A,M03-E)
    007: ER(A,M04-A)
    008: ER(A,M04-B)
    009: ER(A,M04-C)
    010: ER(A,M04-D)
    011: ER(A,M04-E)
    012: ER(A,M04-F)
    013: ER(A,M04-G)
    014: ER(A,M05-A)
    015: ER(A,M06-A)
    016: ER(A,M07-A)
    017: ER(A,M07-B)
    018: ER(A,M07-C)
    019: ER(A,M07-D)
    020: ER(A,M08-A)
    021: ER(A,M08-B)
    022: ER(A,M08-C)
    023: ER(A,M08-D)
    024: ER(A,M08-E)
    025: ER(A,M09-A)
    026: ER(A,M10-A)
    027: ER(A,M10-B)
    028: ER(A,M11-A)
    029: ER(A,M11-B)
    030: ER(A,M12-A)
    031: ER(A,M12-B)
    032: ER(A,M12-C)
    033: ER(A,M12-D)
    034: ER(A,M13-A)
    035: ER(A,M13-B)
    036: ER(A,M13-C)
    037: ER(A,M14-A)
    038: ER(A,M14-B)
    039: ER(A,M14-C)
    040: ER(A,M14-D)
    041: ER(A,M15-A)
    042: ER(A,M16-A)
    043: ER(A,M16-B)
    044: ER(A,M17-A)
    045: ER(A,M18-A)
    046: ER(A,M18-B)
    047: ER(A,M19-A)
    048: ER(A,M19-B)
    049: ER(A,M19-C)
    050: ER(A,M20-A)
    051: ER(A,M20-B)
    052: ER(A,M20-C)
    053: ER(A,M20-D)
    054: ER(A,M20-E)
    055: ER(A,M20-F)
    056: ER(A,M20-G)
    057: ER(A,M20-H)
    058: ER(A,M20-I)
    059: ER(A,M20-J)
    060: ER(A,M21-A)
    061: ER(A,M21-B)
    062: ER(A,M21-C)
    063: ER(A,M21-D)
    064: ER(A,M22-A)
    065: ER(A,M22-B)
    066: ER(A,M22-C)
    067: ER(A,M22-D)
    068: ER(A,M23-A)
    069: ER(A,M23-B)
    070: ER(A,M24-A)
    071: ER(A,M24-B)
    072: ER(A,M25-A)
    073: ER(A,M25-B)
    074: ER(A,M26-A)
    075: ER(A,M27-A)
    076: ER(A,M27-B)
    077: ER(A,M28-A)
    078: ER(A,M29-A)
    079: ER(A,M30-A)
    080: ER(A,M30-B)
    081: ER(A,M30-C)
    082: ER(A,M30-D)
    083: ER(B,M01-A)
    084: ER(B,M02-A)
    085: ER(B,M03-A)
    086: ER(B,M03-B)
    087: ER(B,M03-C)
    088: ER(B,M03-D)
    089: ER(B,M03-E)
    090: ER(B,M04-A)
    091: ER(B,M04-B)
    092: ER(B,M04-C)
    093: ER(B,M04-D)
    094: ER(B,M04-E)
    095: ER(B,M04-F)
    096: ER(B,M04-G)
    097: ER(B,M05-A)
    098: ER(B,M06-A)
    099: ER(B,M07-A)
    100: ER(B,M07-B)
    101: ER(B,M07-C)
    102: ER(B,M07-D)
    103: ER(B,M08-A)
    104: ER(B,M08-B)
    105: ER(B,M08-C)
    106: ER(B,M08-D)
    107: ER(B,M08-E)
    108: ER(B,M09-A)
    109: ER(B,M10-A)
    110: ER(B,M10-B)
    111: ER(B,M11-A)
    112: ER(B,M11-B)
    113: ER(B,M12-A)
    114: ER(B,M12-B)
    115: ER(B,M12-C)
    116: ER(B,M12-D)
    117: ER(B,M13-A)
    118: ER(B,M13-B)
    119: ER(B,M13-C)
    120: ER(B,M14-A)
    121: ER(B,M14-B)
    122: ER(B,M14-C)
    123: ER(B,M14-D)
    124: ER(B,M15-A)
    125: ER(B,M16-A)
    126: ER(B,M16-B)
    127: ER(B,M17-A)
    128: ER(B,M18-A)
    129: ER(B,M18-B)
    130: ER(B,M19-A)
    131: ER(B,M19-B)
    132: ER(B,M19-C)
    133: ER(B,M20-A)
    134: ER(B,M20-B)
    135: ER(B,M20-C)
    136: ER(B,M20-D)
    137: ER(B,M20-E)
    138: ER(B,M20-F)
    139: ER(B,M20-G)
    140: ER(B,M20-H)
    141: ER(B,M20-I)
    142: ER(B,M20-J)
    143: ER(B,M21-A)
    144: ER(B,M21-B)
    145: ER(B,M21-C)
    146: ER(B,M21-D)
    147: ER(B,M22-A)
    148: ER(B,M22-B)
    149: ER(B,M22-C)
    150: ER(B,M22-D)
    151: ER(B,M23-A)
    152: ER(B,M23-B)
    153: ER(B,M24-A)
    154: ER(B,M24-B)
    155: ER(B,M25-A)
    156: ER(B,M25-B)
    157: ER(B,M26-A)
    158: ER(B,M27-A)
    159: ER(B,M27-B)
    160: ER(B,M28-A)
    161: ER(B,M29-A)
    162: ER(B,M30-A)
    163: ER(B,M30-B)
    164: ER(B,M30-C)
    165: ER(B,M30-D)


MutationReceiptSetV1 is:

    schema: exact mutation-receipt-set.v1 URI
    registry: complete NativeMutationRegistryV1
    validator_a: complete G0 command binding for A
    validator_b: complete G0 command binding for B
    execution_count: 166
    receipts: the 166 ER objects above, in printed order
    disagreement_count: 0
    publication_count: 0
    result: PASS
    receipt_set_id:
      H("tetra.release.mutation-receipt-set.v1",every preceding field)

The arithmetic is 83 A executions plus 83 B executions equals exactly 166.
Every mutation ID has exactly two receipts, equal transformed digests, equal
observed failures, exit status 1, and no publication. Missing, extra,
reordered, schema-mismatched, digest-mismatched, or disagreeing results emit
NATIVE_MUTATION_REGISTRY_MISMATCH.

This remains STATIC_EXPECTATION until G0 executable bindings exist. That
nonclaim does not weaken constructibility: two independent materializers must
reproduce BASE, 83 target bindings, 83 transformed digests, 83 row IDs, the
registry identity, and this exact 166-slot projection before execution.

## 11. Descriptor-only mount and object identity

P339 replaces every P330 construction of root_mount_id from fstat or fstatfs.
Neither syscall returns the Linux mount ID, so neither may populate that
field. Paths are diagnostic strings only and never identity inputs.

The sole mount query is this syscall on an already opened descriptor:

    statx(
      fd,
      "",
      AT_EMPTY_PATH | AT_STATX_SYNC_AS_STAT,
      STATX_BASIC_STATS | STATX_MNT_ID,
      &stx)

The exact Linux values are:

    AT_EMPTY_PATH=0x1000
    AT_STATX_SYNC_AS_STAT=0x0000
    STATX_BASIC_STATS=0x07ff
    STATX_MNT_ID=0x1000

An implementation must pass an empty one-byte C string, not ".", a procfs
path, readlink output, or a reconstructed pathname. It requires:

    syscall_result=0
    (stx.stx_mask & 0x17ff)=0x17ff

DescriptorIdentityV2 has exactly:

    descriptor_role mount_id device_major device_minor inode file_type
    mode uid gid nlink identity_id

mount_id, device_major, device_minor, inode, uid, gid, and nlink must each fit
U53 before JSON encoding. mode is the low twelve permission/type bits as U16.
file_type is DIRECTORY or REGULAR_FILE and must agree with mode. identity_id
is H("tetra.release.descriptor-identity.v2", all preceding fields).

The four mandatory observations are:

1. PUBLICATION_ROOT from inherited FD 10, requiring DIRECTORY.
2. STAGING_ROOT from inherited FD 15, requiring DIRECTORY.
3. LOCK_PARENT from a descriptor-relative directory opened beneath FD 10.
4. LOCK_OBJECT from the no-follow regular lock opened beneath LOCK_PARENT.

LOCK_PARENT is opened with openat2 using O_PATH, O_DIRECTORY, O_CLOEXEC and:

    RESOLVE_BENEATH | RESOLVE_NO_SYMLINKS |
    RESOLVE_NO_MAGICLINKS | RESOLVE_NO_XDEV

LOCK_OBJECT is opened relative to LOCK_PARENT with O_RDWR, O_CLOEXEC,
O_NOFOLLOW, O_CREAT, mode 0600, and the same resolution constraints.
link count must be one. Every directory must have nonzero link count.

The four mount_id values must be equal because the selected transaction uses
descriptor-relative rename and durable parent fsync across FD 15 and FD 10.
PUBLICATION_ROOT and STAGING_ROOT must not alias: their
(device_major,device_minor,inode) triples differ. LOCK_OBJECT must not alias
either root or LOCK_PARENT.

The publisher records the four identities before lock acquisition, then
repeats descriptor-only statx after the exclusive lock and immediately before
the commit intent. Every identity must remain byte-equal. ENOSYS, EOVERFLOW,
an incomplete mask, type mismatch, mount mismatch, alias, link-count drift,
or identity drift emits A8_PRODUCT_LOCK_IDENTITY_MISMATCH before canonical
mutation. A procfs mountinfo parser, pathname statx, fstatfs fsid, st_dev-only
comparison, or caller-supplied mount ID is forbidden.

PublicationRootCapabilityV2 has exactly:

    descriptor_identity fd_number access resolution_policy capability_id

The two instances use FD 10 and FD 15, access READ_WRITE, and the openat2
policy above. capability_id uses
tetra.release.publication-root-capability.v2. A diagnostic path, process ID,
descriptor number other than the fixed role number, and mount name are absent
from its preimage.

## 12. Durable attempt namespace and exact attempt identity

The publisher command row in section 6 is authoritative: FD 10 is the
publication-root capability and FD 15 is the staging-root capability. Both
are supplied from their durable controller bindings at each process start.
Within one uninterrupted process they remain open from preflight through
terminal recovery. No process-local fd is evidence after crash or exec, and
neither root is ever reopened by pathname.

The controller supplies complete capsule_id, binding_id, and
publisher_identity_id values. Each is recomputed from its opened binding
before use. attempt_ordinal is allocated internally, is in
1..9007199254740991, and cannot wrap.

attempt_id is exactly:

    SHA256(
      UTF8("tetra.release.a8-product-publication-attempt.v2") ||
      OCTET(0) ||
      raw32(publication_root_capability_id) ||
      raw32(staging_root_capability_id) ||
      raw32(capsule_id) ||
      raw32(binding_id) ||
      raw32(publisher_identity_id) ||
      U64BE(attempt_ordinal)
    )

raw32 accepts exactly 64 lowercase hex characters and decodes exactly 32
bytes. It does not append a length, text hex, or NUL. No clock, random value,
PID, hostname, retry counter, caller string, directory name, or receipt ID
enters this preimage. A supplied attempt_id is always rejected.

AttemptIndexRowV2 has exactly:

    schema attempt_ordinal attempt_id publication_root_capability_id
    staging_root_capability_id capsule_id binding_id publisher_identity_id
    staging_relative journal_relative initial_state row_id

The literal values are:

    schema:
      https://tetra-lang.org/schemas/release/
      a8-product-attempt-index-row.v2.schema.json
    staging_relative:
      .tetra-a8/attempts/<attempt_id>
    journal_relative:
      .tetra-a8/attempts/<attempt_id>/journal
    initial_state: ATTEMPT_INDEXED

row_id uses tetra.release.a8-product-attempt-index-row.v2. Angle brackets mean
the exact 64-hex attempt_id substitution and are absent from materialized
JSON.

The immutable index file beneath FD 10 is:

    .tetra-a8/attempt-index/<ordinal16>.v2.json

ordinal16 is the zero-padded sixteen-digit base-10 attempt_ordinal. The
staging directory beneath FD 15 is the staging_relative value above.
Directory components are compile-time ASCII literals or the recomputed
64-hex attempt ID.

Allocation while holding the verified exclusive lock is:

1. Open both .tetra-a8 parents and the attempt-index, attempts, and archive
   children by openat2 with the section 11 resolution policy. Create a missing
   owned directory by mkdirat mode 0700, reopen it, statx it, fsync the opened
   directory, and fsync its durable parent. Retain the resulting
   `attempt_index_fd`, `attempts_fd`, and `archive_fd` only for this process.
2. Read every index entry by descriptor, raw-byte sort its name, require
   regular mode 0600, link count one, JCS bytes, a recomputed row_id, and an
   exact ordinal16/name match.
3. Require ordinals to be contiguous 1..last_reserved_ordinal. An absent
   middle entry is corruption, not a free ordinal.
4. If last_reserved_ordinal is U53 maximum, emit
   A8_PRODUCT_GENERATION_EXHAUSTED without canonical mutation.
5. Set attempt_ordinal to last_reserved_ordinal plus one and compute the exact
   attempt_id and AttemptIndexRowV2.
6. Before reserving an ordinal, probe `O_TMPFILE` and no-replace
   `linkat(AT_EMPTY_PATH)` on the already-open `attempt_index_fd` and
   `attempts_fd`. The latter is the same-filesystem parent for the future
   attempt and journal; no nonexistent attempt or journal path is opened.
   For each parent, open an unnamed mode-0600 object, then link it to the
   already existing `.` entry. Exactly EEXIST is required and the before/after
   descriptor enumeration and identity must be byte-equal. Close the unnamed
   fd. Thus the probe creates no name and leaves no pre-index residue. Any
   link result other than EEXIST, including EOPNOTSUPP, EINVAL, or EISDIR, plus
   a mount drift or any inability to exercise `AT_EMPTY_PATH`, emits
   A8_PRODUCT_PUBLICATION_RECOVERY_FAILED with no reservation.
7. Create the index as
   `openat(attempt_index_fd,".",O_TMPFILE|O_RDWR|O_CLOEXEC,0600)`; write the
   complete JCS, fdatasync, seek to zero, read back through that same fd, and
   verify bytes, row_id, and file digest. Install the final ordinal name once
   with `linkat(tmpfd,"",attempt_index_fd,ordinal_name,AT_EMPTY_PATH)`.
   EEXIST is accepted only after descriptor-opening the existing final file
   and proving complete byte equality; otherwise it is corruption. Fsync
   `attempt_index_fd`; only that successful fsync reserves the ordinal. A
   crash before the link or its parent fsync leaves no active attempt or
   journal name and recovery treats only a durably enumerable index as used.
8. Relative to `attempts_fd`, mkdir the exact attempt leaf mode 0700, reopen
   it with openat2, statx it, require the stored STAGING_ROOT mount ID, fsync
   the opened `attempt_fd`, and fsync `attempts_fd`. Relative to that opened
   `attempt_fd`, mkdir `journal` mode 0700, reopen it with openat2, statx it,
   require the same mount ID, fsync the opened `journal_fd`, and fsync
   `attempt_fd`. EEXIST is accepted only after the same descriptor validation
   and an otherwise valid recovery state.
9. Only after steps 7 and 8 are durable may ordinal zero be installed in the
   reopened `journal_fd` by the section 15 unnamed-object protocol and its
   parent fsync. No pre-index attempt, journal, ordinal-zero, named temporary,
   probe, or other attempt-specific namespace residue is permitted.

The immutable index entry is the durable ordinal reservation. It is never
renamed, deleted, overwritten, or reused, including after precommit failure.
The maximum valid index ordinal therefore is the only next-ordinal source.

## 13. Recovery grammar before a new attempt

Recovery always runs after section 11 identity validation and lock acquisition
and before step 4 of allocation:

1. From freshly supplied FD 10 and FD 15 capabilities, reopen and validate
   `attempt_index_fd`, `attempts_fd`, and `archive_fd` as section 12. No fd
   number, open-file description, cwd, or process-local handle from the
   pre-crash or pre-exec process is reused.
2. Enumerate and validate every immutable index entry as section 12. Enumerate
   attempts and archive from their freshly opened parent descriptors, raw-byte
   sort names, and reject symlinks, non-directories, malformed names, aliases,
   or any leaf not named by exactly one recomputed index row.
3. An indexed row with no directory is the one permitted partial-allocation
   cut. Recreate its exact directory, fsync attempts, initialize its journal,
   and drive it to terminal FAILED_PRECOMMIT without canonical change.
4. For an active side, open the leaf relative to `attempts_fd`, then open
   `journal` relative to that leaf. For an archive side, open the leaf relative
   to `archive_fd`, then open `journal` relative to that leaf. Descriptor statx
   and mount/identity checks precede parsing. Parse each journal by increasing
   attempt_ordinal using section 15. Reject missing ordinals, duplicate states,
   invalid hashes, impossible transitions, and unindexed journal residue.
5. Recover every nonterminal attempt in ordinal order. Do not stop after one,
   and do not allocate while any attempt remains nonterminal.
6. Re-enumerate both roots and revalidate every descriptor identity. Only
   then may the next ordinal be last_reserved_ordinal plus one.

An archived attempt may leave its immutable index row and terminal journal
summary but no active directory. The terminal summary binds the archive
binding and proves that absence. Every other indexed-directory absence is
recovered as step 3 or rejected.

Malformed residue, an unindexed directory, a forged owner, an index gap, a
staging/root mount change, or a recovery transition conflict emits
A8_PRODUCT_PUBLICATION_RECOVERY_FAILED. Recovery may complete an already
committed attempt but never rolls it back or calls it FAILED. Reserved gaps
are never reused.

Recovery enumerates `attempt-index`, `attempts`, and `archive` only from those
freshly reopened directory descriptors. For each child it uses `getdents64`,
raw-byte name sorting, `openat2` with the section 11 resolution mask, and
descriptor `statx`; it rejects symlinks, aliases, mount changes, unexpected
types, duplicate IDs, and noncanonical names. The exact archive leaf is
`<ordinal16>-<attempt_id>` and must be a mode-0700 directory whose identity is
computed from its newly opened descriptor.

`ArchiveBindingV1` has exactly:

    schema attempt_ordinal attempt_id archive_leaf archive_relative
    archive_directory_identity_id archive_intent_entry_id
    archive_intent_entry_sha256 receipt_durable_entry_id
    receipt_durable_entry_sha256 binding_id

The schema URI ends in `a8-product-archive-binding.v1.schema.json`;
`archive_relative` is `.tetra-a8/archive/` plus `archive_leaf`; binding_id
uses `tetra.release.a8-product-archive-binding.v1`. Every field is recomputed
from the opened archive directory and its complete journal.

`AttemptTerminalSummaryV1` has exactly:

    schema attempt_ordinal attempt_id index_row_id disposition
    active_directory_present archive_directory_present archive_binding
    basis_entry_id basis_entry_sha256 receipt_id summary_id

The schema URI ends in `a8-product-attempt-terminal-summary.v1.schema.json`.
Disposition is `FAILED_PRECOMMIT_ARCHIVED`, `COMMITTED_ARCHIVED`,
`EQUAL_REPLAY_ARCHIVED`, or `UNEQUAL_CONFLICT_ARCHIVED`, selected from the
validated WAL basis. `active_directory_present` is false and
`archive_directory_present` true. summary_id uses
`tetra.release.a8-product-attempt-terminal-summary.v1`. `basis_entry_id` and
its digest bind ATTEMPT_ARCHIVE_INTENT, never ATTEMPT_ARCHIVED, so neither the
summary nor archive binding is self-referential. The summary is the payload
of ATTEMPT_ARCHIVED and is durably appended through the still-open journal
descriptor after the rename; the completed archived journal then binds the
leaf, reopened directory identity, archive binding, and summary.

Let I, A, and R be the attempt IDs from valid index, active, and archive
enumerations. Let `NONE` mean no journal entry, `NONARCHIVE` mean any valid
last state except ATTEMPT_ARCHIVE_INTENT and ATTEMPT_ARCHIVED, `INTENT` mean
ATTEMPT_ARCHIVE_INTENT, and `ARCHIVED` mean ATTEMPT_ARCHIVED. These sets are
disjoint. The complete truth table is:

| I | A | R | Last state | Valid | Exact class |
| ---: | ---: | ---: | --- | --- | --- |
| 1 | 0 | 0 | NONE | yes | INDEX_ONLY |
| 1 | 1 | 0 | NONE | yes | ACTIVE_EMPTY_JOURNAL |
| 1 | 1 | 0 | NONARCHIVE | yes | ACTIVE_WAL |
| 1 | 1 | 0 | INTENT | yes | ARCHIVE_IN_PROGRESS/ACTIVE_ONLY |
| 1 | 0 | 1 | INTENT | yes | ARCHIVE_IN_PROGRESS/ARCHIVE_ONLY |
| 1 | 0 | 1 | ARCHIVED | yes | TERMINAL_ARCHIVE |
| 0 | * | * | any | no | none |
| 1 | 1 | 1 | any | no | none |
| 1 | 0 | 0 | NONARCHIVE,INTENT,ARCHIVED | no | none |
| 1 | 1 | 0 | ARCHIVED | no | none |
| 1 | 0 | 1 | NONE,NONARCHIVE | no | none |

`*` ranges over both Boolean values. Rows are evaluated in printed order only
for coverage; predicates are set-disjoint and no first-match behavior exists.
The table expands to every Boolean I/A/R tuple and every last-state class.
Every valid expansion selects exactly one class and every invalid expansion
selects none. The five accepted reconciliation classes are:

1. `INDEX_ONLY`: id in `I-(A union R)`. Recreate the exact active leaf,
   fsync attempts, create the journal, append ATTEMPT_INDEXED from the index,
   append FAILED_PRECOMMIT with stage ATTEMPT_INDEX and zero canonical
   changes, then drive receipt and archive forward. The ordinal remains used.
2. `ACTIVE_EMPTY_JOURNAL`: id in `I intersect A`, not R, with a missing or
   empty journal. Verify the directory is otherwise empty, install ordinal
   zero from the index with the unnamed-object append protocol, classify
   FAILED_PRECOMMIT, and drive forward. Any other child is corruption.
3. `ACTIVE_WAL`: id in `I intersect A`, not R, with one or more entries whose
   last state is `NONARCHIVE`. Validate the complete contiguous chain. A
   precommit state advances to FAILED_PRECOMMIT; a committed/equal/conflict
   basis advances only forward; RECEIPT_DURABLE advances to archive intent.
   ATTEMPT_ARCHIVE_INTENT and ATTEMPT_ARCHIVED are explicitly excluded. No
   outcome or ordinal is recomputed.
4. `ARCHIVE_IN_PROGRESS`: id in I with ATTEMPT_ARCHIVE_INTENT as the last
   valid entry and exactly one of A or R present. Its closed `side` union is:
   - `ACTIVE_ONLY`: reopen active from `attempts_fd` and journal from active;
     validate the intent; perform the exact no-replace rename from
     `attempts_fd` to `archive_fd`; fsync `attempts_fd`, then `archive_fd`;
     reopen archive from `archive_fd` and journal from archive; revalidate the
     chain; append ATTEMPT_ARCHIVED through that newly opened journal fd; and
     fsync the journal and archive leaf.
   - `ARCHIVE_ONLY`: require active lookup from `attempts_fd` to be ENOENT;
     perform no rename and record `ALREADY_RENAMED`; reopen archive from
     `archive_fd` and journal from archive; validate the intent; fsync
     `attempts_fd`, then `archive_fd`; append ATTEMPT_ARCHIVED through that
     newly opened journal fd; and fsync the journal and archive leaf.
   Both sides freeze descriptor reopen, rename disposition, source-parent
   fsync, archive-parent fsync, and terminal append. Both A and R, neither A
   nor R, a preserved pre-crash journal fd, or any other action fails closed.
5. `TERMINAL_ARCHIVE`: id in `I intersect R`, not A, with a valid
   ATTEMPT_ARCHIVED summary. Reopen archive from `archive_fd` and journal from
   archive, then recompute ArchiveBindingV1 and
   AttemptTerminalSummaryV1 and require byte and identity equality. It is
   immutable and requires no write.

The global equations after reconciliation are `A = empty`, `R = I`, and one
valid terminal summary per index row. Before reconciliation, `A-I`, `R-I`,
`A intersect R`, an archive leaf not equal to the index-derived leaf, an
unexplained `I-(A union R)` outside INDEX_ONLY recovery, or a terminal archive
without its summary fails closed. Recovery processes increasing immutable
attempt ordinal, completes every row before allocation, re-enumerates all
three descriptors, and sets the next ordinal to `max(I)+1`; it never chooses
an absent ordinal and never reuses an index-only or failed ordinal.

## 14. Transaction alternative selection

P339 compares three P330-compatible publication alternatives on a 0-through-5
scale. Weight times score is the contribution; the maximum is 500.

| Criterion | Weight | In-place undo | Dual current | Append WAL |
| --- | ---: | ---: | ---: | ---: |
| crash safety | 30 | 2 | 3 | 5 |
| durable ordering | 20 | 2 | 2 | 5 |
| nonrecursive audit | 15 | 2 | 1 | 5 |
| deterministic recovery | 15 | 2 | 2 | 5 |
| descriptor confinement | 10 | 4 | 4 | 5 |
| implementation simplicity | 10 | 4 | 2 | 3 |
| weighted total | 100 | 240 | 235 | 480 |

Alternative 1 is rejected because an in-place undo record cannot prove which
side of a torn undo update is authoritative. Alternative 2 is rejected
because two mutable current aliases add unsolved arbitration and a receipt
cycle. Alternative 3, append-only WAL plus one current-pointer commit, is
selected. This selection is normative.

## 15. Append-only publication WAL

The journal directory is the final journal child named by the
AttemptIndexRowV2 journal_relative path. In a live attempt it is opened from
the active leaf; after rename or restart it is reopened from the archive leaf.
No ambient path or process-local fd is an authority. Every journal file name
is:

    <ordinal16>.<state>.v2.json

ordinal16 uses section 12. state is one of the exact states below.
JournalEntryV2 has exactly:

    schema attempt_id ordinal state prior_entry_id prior_entry_sha256
    publication_root_identity_id staging_root_identity_id payload entry_id

For ordinal zero, prior_entry_id and prior_entry_sha256 are null. For every
later ordinal they equal the immediately preceding complete entry ID and file
SHA-256. entry_id uses tetra.release.a8-product-journal-entry.v2. An entry
does not contain its own file digest.

The closed states are:

    ATTEMPT_INDEXED
    PREFLIGHT_VALIDATED
    GENERATION_RESERVED
    CLAIM_INSTALLED
    IMMUTABLE_POINTER_INSTALLED
    CURRENT_INSTALL_INTENT
    CURRENT_COMMITTED
    EQUAL_REPLAY_CLASSIFIED
    UNEQUAL_CONFLICT_CLASSIFIED
    FAILED_PRECOMMIT
    RECEIPT_PREPARED
    RECEIPT_INSTALLED
    RECEIPT_DURABLE
    ATTEMPT_ARCHIVE_INTENT
    ATTEMPT_ARCHIVED

JournalPayloadV2 is a closed state-tagged union:

- ATTEMPT_INDEXED embeds the complete AttemptIndexRowV2.
- PREFLIGHT_VALIDATED embeds candidate, review, source-set, descriptor, lock,
  predecessor-pointer, and validation-report bindings.
- GENERATION_RESERVED embeds PublicationGenerationV1 and its installed
  ObjectBindingV1.
- CLAIM_INSTALLED embeds ClaimTargetV1 and exact binding, acceptance-receipt,
  claim, claim-parent, and readback bindings.
- IMMUTABLE_POINTER_INSTALLED embeds PointerTargetV1 and its exact installed
  pointer binding.
- CURRENT_INSTALL_INTENT embeds predecessor_pointer_id, new_pointer_id,
  staged pointer binding, install_kind, and commit_parent_identity_id.
- CURRENT_COMMITTED embeds the new pointer, commit readback, successful root
  fsync, and commit_entry_kind.
- EQUAL_REPLAY_CLASSIFIED embeds all five byte-equal existing bindings.
- UNEQUAL_CONFLICT_CLASSIFIED embeds one complete conflict FailureReceiptV1.
- FAILED_PRECOMMIT embeds one complete FailureReceiptV1, failure_stage, and
  canonical_change_count=0.
- RECEIPT_PREPARED embeds one complete TransactionOutcomeV2 and every reached
  PublicationStepRowV2, but no receipt field or receipt digest.
- RECEIPT_INSTALLED embeds receipt_id, bytes, SHA-256, installed relative
  path, and exact readback binding.
- RECEIPT_DURABLE embeds the same receipt identity plus receipt-parent
  identity and the successful parent-fsync observation.
- ATTEMPT_ARCHIVE_INTENT embeds the destination relative path and complete
  receipt-durable entry binding.
- ATTEMPT_ARCHIVED embeds the complete ArchiveBindingV1 and
  AttemptTerminalSummaryV1 from section 13, the reopened archive-directory
  identity, and both successful source-parent and archive-parent fsync
  observations. Neither embedded object references this entry's own identity
  or digest.

Each append opens an unnamed mode-0600 object in the already validated journal
directory with `O_TMPFILE|O_RDWR|O_CLOEXEC`. It writes the complete JCS,
fdatasyncs, seeks to zero, reads back through that same descriptor, and
verifies bytes, entry_id, file digest, and predecessor link. Only then does
`linkat(tmpfd,"",journal_fd,final_name,AT_EMPTY_PATH)` install the final name
without replacement, followed by journal-directory fsync and final-name
descriptor readback. EEXIST is accepted only when that opened final object is
byte-identical and all four bindings match. A crash before link has no
namespace residue; a crash after link is reconciled from the complete final
object. Named temporary files, rename-overwrite, truncation, partial final
names, and fallback from unsupported `O_TMPFILE` are forbidden.

Ordinals begin at zero and are contiguous. State transitions are:

    ATTEMPT_INDEXED -> PREFLIGHT_VALIDATED
    PREFLIGHT_VALIDATED -> GENERATION_RESERVED
    GENERATION_RESERVED -> CLAIM_INSTALLED
    CLAIM_INSTALLED -> IMMUTABLE_POINTER_INSTALLED
    IMMUTABLE_POINTER_INSTALLED -> CURRENT_INSTALL_INTENT
    CURRENT_INSTALL_INTENT -> CURRENT_COMMITTED
    PREFLIGHT_VALIDATED -> EQUAL_REPLAY_CLASSIFIED
    PREFLIGHT_VALIDATED -> UNEQUAL_CONFLICT_CLASSIFIED
    any precommit state -> FAILED_PRECOMMIT
    current/equal/conflict/failed terminal basis -> RECEIPT_PREPARED
    RECEIPT_PREPARED -> RECEIPT_INSTALLED
    RECEIPT_INSTALLED -> RECEIPT_DURABLE
    RECEIPT_DURABLE -> ATTEMPT_ARCHIVE_INTENT
    ATTEMPT_ARCHIVE_INTENT -> ATTEMPT_ARCHIVED

Here, current/equal/conflict/failed terminal basis means exactly one of
CURRENT_COMMITTED, EQUAL_REPLAY_CLASSIFIED, UNEQUAL_CONFLICT_CLASSIFIED, or
FAILED_PRECOMMIT. No other branch, skipped state, repeated state, in-place
entry edit, truncation, deletion, or ordinal reuse is legal.

All schema, review, failure-set, source-set, descriptor, lock, candidate,
predecessor, target-path, generation, and payload validation that could demand
rollback completes before CURRENT_INSTALL_INTENT. Prepared immutable objects
are not accepting without current.v1.json and are never mutated after install.

## 16. Sole commit point and outcome union

The inherited canonical root and relative children remain:

    claims/sha256/<capsule-prefix>/<capsule-id>
    generations/<generation20>.v1.json
    pointers/<generation20>.v1.json
    current.v1.json

generation20 is the exact twenty-digit nonzero U53 generation from P330.
Generation, claim, and immutable pointer objects are installed no-replace,
read back, and parent-fsynced before CURRENT_INSTALL_INTENT. They may be
unreferenced after a precommit failure and are never accepting artifacts.

There is exactly one accepting commit operation: installation of the complete
staged current pointer at FD 10 current.v1.json followed by fsync of FD 10.

For first publication, install_kind is FIRST_NOREPLACE and the syscall is:

    renameat2(staged_parent,staged_name,FD10,"current.v1.json",
              RENAME_NOREPLACE)

For a successor, install_kind is PREDECESSOR_CHECKED_REPLACE. While holding
the exclusive verified OFD lock, the publisher rereads current.v1.json twice,
requires byte equality and the intent predecessor_pointer_id, then calls:

    renameat2(staged_parent,staged_name,FD10,"current.v1.json",0)

It immediately fsyncs FD 10, opens current.v1.json anew, reads it twice, and
requires both bytes to equal the staged pointer and recompute the same ID.
Only then may it append CURRENT_COMMITTED. No claim rename, generation
install, immutable pointer, receipt write, WAL append, or lock release is a
commit point.

At a crash between rename and root fsync, recovery compares descriptor-read
current bytes to the exact predecessor and staged successor:

- exact predecessor means not committed; recreate the staged pointer and
  resume CURRENT_INSTALL_INTENT;
- exact successor means committed; fsync FD 10, double-read, and append
  CURRENT_COMMITTED;
- any other bytes are a recovery conflict. The attempt remains nonterminal,
  A8_PRODUCT_PUBLICATION_RECOVERY_FAILED is returned, and new allocation is
  blocked. It is never guessed or rolled back.

TransactionOutcomeV2 has exactly:

    kind commit_state claim pointer failure failure_stage
    canonical_change_count recovery_required outcome_id

The closed arms are:

| kind | commit_state | bindings | failure | changes | recovery |
| --- | --- | --- | --- | ---: | --- |
| CREATED | COMMITTED | claim,pointer | null | 1 | false |
| EQUAL_REPLAY | ALREADY_COMMITTED | claim,pointer | null | 0 | false |
| RECOVERED | COMMITTED | claim,pointer | null | 1 | false |
| UNEQUAL_CONFLICT | NOT_COMMITTED | null,null | conflict | 0 | false |
| FAILED | NOT_COMMITTED | null,null | required | 0 | false |

outcome_id uses tetra.release.a8-product-transaction-outcome.v2. A postcommit
attempt may have recovery_required=true only as an internal nonterminal
projection and cannot be serialized into a transaction receipt until recovery
finishes; its eventual kind is CREATED or RECOVERED. It can never be FAILED
or UNEQUAL_CONFLICT.

failure_stage is null for CREATED, EQUAL_REPLAY, and RECOVERED. Otherwise it
is exactly one of:

    LOCK PREFLIGHT ATTEMPT_INDEX GENERATION CLAIM IMMUTABLE_POINTER
    CURRENT_INTENT RECEIPT ARCHIVE RECOVERY

FAILED requires one P330 failure class, a precommit journal basis, and
canonical_change_count zero. UNEQUAL_CONFLICT requires exactly
A8_PRODUCT_PUBLICATION_CONFLICT. canonical_change_count counts accepting
current-pointer changes; prepared noncurrent immutable objects do not
increment it.

After CURRENT_COMMITTED, an I/O, receipt, or archive interruption leaves the
attempt nonterminal and returns A8_PRODUCT_PUBLICATION_RECOVERY_FAILED to the
controller without creating a FAILED outcome. Recovery retains the exact
current pointer and advances only forward.

## 17. Non-self-certifying receipt and terminal recovery

A8ProductPublicationTransactionReceiptV2 has exactly:

    schema decision_id attempt_id publisher publisher_sha256 candidate
    capsule_id binding_id lock_identity predecessor_pointer generation
    generation_record claim pointer receipt_basis_entry_id
    receipt_basis_entry_sha256 step_count steps outcome limits nonclaims
    receipt_id

receipt_basis_entry_id and receipt_basis_entry_sha256 bind the complete
RECEIPT_PREPARED journal entry immediately preceding receipt emission.
RECEIPT_PREPARED contains the outcome and reached step prefix but contains no
receipt ID, receipt bytes, receipt digest, receipt path, receipt install, or
receipt fsync claim. receipt_id uses
tetra.release.a8-product-publication-transaction.v2.

PublicationStepRowV2 has exactly:

    ordinal step_kind target_binding write_complete fdatasync_complete
    readback_complete install_complete parent_fsync_complete row_id

Only observations completed before RECEIPT_PREPARED appear in steps. The
receipt therefore cannot certify its own write, install, digest, parent fsync,
or durability.

The authoritative receipt parent beneath FD 10 is:

    .tetra-a8/receipts

Its file name is:

    <attempt_id>.transaction.v2.json

The publisher writes the receipt to a mode-0600 no-replace temp beneath the
opened receipt parent, fdatasyncs it, reads back and recomputes receipt_id,
then renames it no-replace to the final name. It appends RECEIPT_INSTALLED,
fsyncs the receipt parent, reopens and rereads the final file, and only then
appends RECEIPT_DURABLE. The RECEIPT_DURABLE entry, not the receipt itself,
is the proof of receipt durability.

FD 14 receives a byte-equal task-owned export only after RECEIPT_DURABLE.
That export is not an authority input, not part of receipt_id, and cannot
substitute for the FD 10 receipt plus the later journal entry.

Postcommit recovery reconstructs the receipt solely from immutable inputs and
the RECEIPT_PREPARED basis. It requires byte equality if the final receipt
exists; otherwise it installs those deterministic bytes, fsyncs the parent,
and appends the missing receipt states. It never changes current.v1.json,
claim, generation, immutable pointer, outcome, or receipt identity.

After RECEIPT_DURABLE the publisher appends ATTEMPT_ARCHIVE_INTENT and renames
the complete attempt directory, no-replace, beneath FD 15:

    .tetra-a8/archive/<ordinal16>-<attempt_id>

It fsyncs both attempts and archive parents, reopens the archive directory,
reopens journal beneath that archive descriptor, validates its complete
chain, and appends ATTEMPT_ARCHIVED through the newly opened journal
descriptor. It fsyncs the archive journal and parent. A crash at any archive
cut closes all process fds; recovery starts from freshly supplied FD 10 and
FD 15 capabilities and resumes forward. The immutable FD 10 index entry
remains.

The exclusive lock is released only after ATTEMPT_ARCHIVED, repeated section
11 identity equality, durable receipt verification, and double-read current
verification. Receipt or archive failure after commit is never reported as
rollback, FAILED, zero change, or no publication.

## 18. Exact ordered renderer output registry

The renderer source inspected for this closure is:

    .workflow/tetra-v1-roadmap-ultra-rearchitecture/render_roadmap.py

Its consulted SHA-256 is:

    b6c89f8218279bea867b01790f5f20feec5f779520707353141f57a571c97249

That digest is provenance for this repair, not a claim that the current source
already implements P339. A G0 renderer transaction embeds the complete
SourceFileBindingV1 and accepted A8-AUTHORING Python interpreter binding.

RendererAuthorityInputEdgeV2 has exactly:

    ordinal source_role relation binding_rule edge_id

relation is READS_AUTHORITY. binding_rule is
OPENED_DESCRIPTOR_REHASHED_COMPLETE_BINDING. edge_id uses
tetra.release.renderer-authority-input-edge.v2.

Every output row has three authority edges in this exact order:

0. RENDERER_SOURCE.
1. CANONICAL_ROADMAP_MODEL.
2. The row-specific role printed below.

The G0 render receipt replaces each binding rule with the complete opened
ObjectBindingV1 and proves its digest. A namespace path or ambient file cannot
satisfy an edge.

RendererOutputRowV2 has exactly:

    ordinal relative_path content_kind schema_id producer
    producer_transaction_role authority_input_count authority_inputs row_id

producer is RENDER_ROADMAP_PY. authority_input_count is three.
authority_inputs is the three complete edge rows above. row_id uses
tetra.release.renderer-output-row.v2.

The registry has exactly these sixteen rows in this order:

### Renderer output 00

    relative_path:
      docs/contracts/release/v1-roadmap-authority-registry.v1.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.roadmap-authority-registry.v3
    producer_transaction_role: AUTHORITY_REGISTRY
    row_specific_authority: AUTHORITY_DECLARATIONS

### Renderer output 01

    relative_path:
      docs/contracts/release/v1-roadmap-output-content-registry.v1.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.roadmap.output-content-registry.v1
    producer_transaction_role: OUTPUT_CONTENT_REGISTRY
    row_specific_authority: OUTPUT_CONTENT_DECLARATIONS

### Renderer output 02

    relative_path:
      docs/contracts/release/v1-roadmap-proof-modules.v1.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.roadmap.proof-registry.v1
    producer_transaction_role: PROOF_MODULE_REGISTRY
    row_specific_authority: PROOF_MODULE_DECLARATIONS

### Renderer output 03

    relative_path:
      docs/contracts/release/v1-roadmap-proof-cases.v1.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.roadmap.proof-case-manifest.v1
    producer_transaction_role: PROOF_CASE_REGISTRY
    row_specific_authority: PROOF_CASE_DECLARATIONS

### Renderer output 04

    relative_path:
      docs/contracts/release/v1-roadmap-invalidation-dag.v1.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.invalidation-graph.v3
    producer_transaction_role: INVALIDATION_DAG
    row_specific_authority: INVALIDATION_DECLARATIONS

### Renderer output 05

    relative_path:
      docs/contracts/release/v1-external-capabilities.v1.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.roadmap.external-capabilities.v1
    producer_transaction_role: EXTERNAL_CAPABILITY_REGISTRY
    row_specific_authority: EXTERNAL_CAPABILITY_DECLARATIONS

### Renderer output 06

    relative_path:
      docs/contracts/release/v1-roadmap-task-graph.v1.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.roadmap.task-graph.v2
    producer_transaction_role: TASK_GRAPH
    row_specific_authority: TASK_AND_DEPENDENCY_DECLARATIONS

### Renderer output 07

    relative_path:
      .workflow/tetra-v1-roadmap-ultra-rearchitecture/task-io.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.roadmap.task-io.v1
    producer_transaction_role: TASK_IO_WORKFLOW_MIRROR
    row_specific_authority: TASK_IO_DECLARATIONS

### Renderer output 08

    relative_path:
      docs/contracts/release/v1-roadmap-task-io.v1.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.roadmap.task-io.v1
    producer_transaction_role: TASK_IO_CONTRACT
    row_specific_authority: TASK_IO_DECLARATIONS

### Renderer output 09

    relative_path:
      docs/contracts/release/v1-roadmap-evidence-contracts.v1.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.roadmap.evidence-contracts.v1
    producer_transaction_role: EVIDENCE_CONTRACT_REGISTRY
    row_specific_authority: EVIDENCE_DECLARATIONS

### Renderer output 10

    relative_path:
      .workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-map.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.roadmap.coverage.v2
    producer_transaction_role: COVERAGE_WORKFLOW_MIRROR
    row_specific_authority: COVERAGE_DECLARATIONS

### Renderer output 11

    relative_path:
      docs/contracts/release/v1-roadmap-coverage.v2.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.roadmap.coverage.v2
    producer_transaction_role: COVERAGE_CONTRACT
    row_specific_authority: COVERAGE_DECLARATIONS

### Renderer output 12

    relative_path:
      .workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-matrix.md
    content_kind: MARKDOWN_UTF8_LF
    schema_id: tetra.v1.roadmap.coverage-matrix.v1
    producer_transaction_role: COVERAGE_MATRIX_VIEW
    row_specific_authority: COVERAGE_DECLARATIONS

### Renderer output 13

    relative_path:
      .workflow/tetra-v1-roadmap-ultra-rearchitecture/dependency-dag.md
    content_kind: MARKDOWN_UTF8_LF
    schema_id: tetra.v1.roadmap.dependency-dag.v1
    producer_transaction_role: DEPENDENCY_DAG_VIEW
    row_specific_authority: TASK_AND_DEPENDENCY_DECLARATIONS

### Renderer output 14

    relative_path:
      docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md
    content_kind: MARKDOWN_UTF8_LF
    schema_id: tetra.v1.roadmap.master.v1
    producer_transaction_role: MASTER_ROADMAP_VIEW
    row_specific_authority: ROADMAP_NARRATIVE_DECLARATIONS

### Renderer output 15

    relative_path:
      docs/contracts/release/v1-authority-manifest.v1.json
    content_kind: JCS_JSON
    schema_id: tetra.v1.authority-manifest.v4
    producer_transaction_role: AUTHORITY_MANIFEST
    row_specific_authority: AUTHORITY_MANIFEST_DECLARATIONS

For each block, ordinal is its heading number. The complete row inserts
producer=RENDER_ROADMAP_PY, authority_input_count=3, expands the three
RendererAuthorityInputEdgeV2 objects, and computes row_id. No other output is
implicit.

The exact JCS array of the sixteen relative_path strings is 976 bytes and has
SHA-256:

    5bcd20437dd258b8fd4c2a2d706fe7e41cda142e4093592ba54363c684e24b6a

RendererOutputRegistryV2 has exactly:

    schema renderer producer_binding output_count outputs
    ordered_paths_bytes ordered_paths_sha256 ordered_rows_sha256
    transaction_rule limits nonclaims registry_id

Its literal fields are:

    schema:
      https://tetra-lang.org/schemas/release/
      renderer-output-registry.v2.schema.json
    renderer: RENDER_ROADMAP_PY
    producer_binding: G0_REQUIRED
    output_count: 16
    outputs: the sixteen complete rows in ordinal order
    ordered_paths_bytes: 976
    ordered_paths_sha256:
      5bcd20437dd258b8fd4c2a2d706fe7e41cda142e4093592ba54363c684e24b6a
    ordered_rows_sha256: SHA256(JCS(outputs))
    transaction_rule: ALL_SIXTEEN_OR_NO_AUTHORITY
    limits:
      output_count: 16
      authority_edges_per_output: 3
    nonclaims:
      [NO_CURRENT_RENDER_PASS,NO_IMPLICIT_OUTPUT,NO_SELF_DIGEST_AUTHORITY]
    registry_id:
      H("tetra.release.renderer-output-registry.v2",
        every preceding field)

producer_binding becomes the complete G0 source/interpreter binding before a
render can pass. The static G0_REQUIRED arm is not a runtime receipt.

The renderer stages all sixteen bytes, validates JSON with the exact schema ID
or Markdown UTF-8/LF grammar, rehashes every authority input, and computes all
row identities before the first install. It installs in ordinal order with
readback and parent fsync, then emits one render transaction receipt binding
all sixteen output bindings and the registry ID. A partial filesystem prefix
is not authority and invalidates every consumer until a complete rerun.

The output-content registry and authority manifest never include their own
file digest in their own object identity. The later render transaction receipt
binds every final output digest, preventing a self-certifying cycle.

## 19. Renderer registry mutation closure

RendererOutputMutationV2 has exactly:

    ordinal mutation_id operator output_ordinal secondary_ordinal
    authority_edge_ordinal payload expected_failure
    publication_assertion row_id

operator is ADD_OUTPUT, DROP_OUTPUT, SWAP_ADJACENT, PATH_REBIND,
SCHEMA_REBIND, or INPUT_DIGEST_REBIND. Nullability follows:

- ADD_OUTPUT has all three ordinals null and payload equal to one complete
  seventeenth row with path fixtures/p339/extra-output.json.
- DROP_OUTPUT, PATH_REBIND, and SCHEMA_REBIND have output_ordinal only.
- SWAP_ADJACENT has output_ordinal n and secondary_ordinal n+1.
- INPUT_DIGEST_REBIND has output_ordinal and authority_edge_ordinal.

PATH_REBIND changes the final ASCII byte of the selected relative path.
SCHEMA_REBIND appends .mutant to the selected schema ID.
INPUT_DIGEST_REBIND changes the first bit of the selected complete authority
binding SHA-256 and recomputes no dependent identity. Every payload is typed;
no prose transform is serialized.

RendererMutationPayloadV2 is a closed union. Its exact arms are:

- ADD_ROW embeds one complete RendererOutputRowV2 with ordinal 16, path
  fixtures/p339/extra-output.json, content_kind JCS_JSON, schema_id
  tetra.v1.p339.extra-output.v1, producer RENDER_ROADMAP_PY, role
  UNDECLARED_EXTRA, and row-specific authority UNDECLARED_EXTRA_AUTHORITY.
- DROP_OUTPUT and SWAP_ADJACENT use JSON null.
- PATH_REBIND has kind RELATIVE_PATH and replacement_relative_path equal to
  the selected path with its final byte XOR 0x01.
- SCHEMA_REBIND has kind SCHEMA_ID and replacement_schema_id equal to the
  selected exact schema ID followed by the seven ASCII bytes .mutant.
- INPUT_DIGEST_REBIND has kind SHA256_XOR, byte_offset=0, xor_u8=128, and the
  selected complete RendererAuthorityInputEdgeV2.

Every nonnull arm has payload_id from
tetra.release.renderer-output-mutation-payload.v2. The ADD_ROW nested row and
its three authority edge IDs are recomputed; the four mutant arms deliberately
retain the original dependent IDs so validation must reject them.

The exhaustive mutation order and count are:

1. one ADD_OUTPUT row, mutation ID RO-ADD-000;
2. sixteen DROP_OUTPUT rows for output ordinals 00..15, IDs RO-DROP-00..15;
3. fifteen SWAP_ADJACENT rows for pairs 00/01 through 14/15, IDs
   RO-SWAP-00-01 through RO-SWAP-14-15;
4. sixteen PATH_REBIND rows for ordinals 00..15, IDs RO-PATH-00..15;
5. sixteen SCHEMA_REBIND rows for ordinals 00..15, IDs RO-SCHEMA-00..15;
6. forty-eight INPUT_DIGEST_REBIND rows in output-major then edge-major order,
   for outputs 00..15 and edges 0..2, IDs RO-INPUT-OO-E.

OO is the two-digit output ordinal and E is the one-digit edge ordinal. This
expands to exactly:

    1 + 16 + 15 + 16 + 16 + (16 * 3) = 112 mutations

ordinal is zero-based in that six-part order. expected_failure is
NATIVE_SCHEMA_MISMATCH and publication_assertion is
NO_RENDER_AUTHORITY_PUBLICATION for every row. row_id uses
tetra.release.renderer-output-mutation.v2.

Two source-disjoint validators execute all 112 mutations from fresh complete
registries. Each must exit 1, emit NATIVE_SCHEMA_MISMATCH, install no render
transaction receipt, and expose no output as authority. The exact result
arithmetic is 112 times two equals 224 receipts, disagreement_count=0 and
authority_publication_count=0.

An add, drop, swap, path, schema, content-kind, producer-role, authority-edge,
input-binding digest, output count, ordered-path digest, ordered-row digest,
or registry-ID drift invalidates the whole sixteen-output transaction.

## 20. Compatibility and version boundary

This repair solves the seven P339 surfaces directly. It introduces no wrapper,
mock, compatibility alias, caller-selected identity, generated substitute, or
demo-only publication path.

Compatibility is exact:

1. P330 remains authoritative outside the seven section-2 surfaces.
2. ResidualReviewNonclaimV1 keeps its existing fields and meaning; only its
   sole schema owner changes.
3. NativeCommandSourceRowV1 and NativeCommandSourceRegistryV1 keep their P330
   outer layouts. Sections 5 and 6 close previously undefined nested values.
4. NativeMutationRowV1 and NativeMutationRegistryV1 keep their P330 outer
   layouts. Sections 7 through 10 replace only nonconstructible fixtures,
   targets, payloads, IDs, and result expansion.
5. DescriptorIdentityV2, PublicationRootCapabilityV2, AttemptIndexRowV2,
   JournalEntryV2, TransactionOutcomeV2,
   A8ProductPublicationTransactionReceiptV2, RendererOutputRegistryV2, and
   their nested V2 rows are versioned successors, never aliases for V1.
6. A V1 publication receipt cannot satisfy the V2 WAL receipt gate. A V2
   reader never infers missing journal, attempt, mount, or durability fields.
7. The Linux statx, openat2, renameat2, OFD-lock, fdatasync, and fsync profile
   is mandatory. Unsupported kernels fail closed; there is no fstatfs or path
   fallback.
8. Existing accepted immutable generation, claim, and pointer bytes remain
   readable only if a complete current pointer reaches them. P339 never
   rewrites those bytes in place.
9. The current renderer-source digest is provenance only. Runtime acceptance
   requires a future complete G0 source binding whose bytes implement the
   sixteen-row registry.

Mixed V1/V2 transaction objects, schema URI substitution, copied digest-only
bindings, absent future evidence, or silent downgrade emits
NATIVE_SCHEMA_MISMATCH and cannot publish.

## 21. Invalidation closure

InvalidationRootV2 has root_kind, authority_id, descendant_count,
descendants, trigger_set, and row_id. The seven exhaustive roots are:

### Invalidation root 1 — nested owner

    descendants:
      [PRODUCT_REVIEW_SCHEMA,PRODUCT_REVIEW_SET,REVIEW_VALIDATION,
       PRODUCT_ACCEPTANCE,CLAIM,POINTER,CURRENT_READER]
    triggers:
      [SECOND_OWNER,OWNER_PATH_DRIFT,OWNER_URI_DRIFT,REVERSE_MAP_DRIFT]

### Invalidation root 2 — command registry

    descendants:
      [G0_SOURCE_BINDINGS,SOURCE_DIGEST_SET,PRODUCER_RECEIPTS,
       VALIDATOR_RECEIPTS,MUTATION_RECEIPTS,QUALIFICATION,REVIEWS,
       PRODUCT_ACCEPTANCE,PUBLICATION]
    triggers:
      [ROW_FIELD_DRIFT,NESTED_ID_DRIFT,ARGV_DRIFT,FD_DRIFT,IO_DRIFT,
       SOURCE_DRIFT,EXECUTABLE_DRIFT]

### Invalidation root 3 — mutation registry

    descendants:
      [MUTATION_RECEIPT_SET,QUALIFICATION,ARCHITECTURE_REVIEWS,
       PRODUCTION_REVIEWS,PRODUCT_ACCEPTANCE,PUBLICATION]
    triggers:
      [FIXTURE_DRIFT,TARGET_DRIFT,PAYLOAD_DRIFT,ROW_DRIFT,
       RESULT_ORDER_DRIFT,RESULT_DISAGREEMENT]

### Invalidation root 4 — descriptor identity

    descendants:
      [LOCK_IDENTITY,ATTEMPT_INDEX,JOURNAL,TRANSACTION_RECEIPT,
       CLAIM,POINTER,CURRENT_READER]
    triggers:
      [STATX_MASK_DRIFT,MOUNT_DRIFT,INODE_DRIFT,ALIAS,TYPE_DRIFT,
       U53_OVERFLOW]

### Invalidation root 5 — attempt namespace

    descendants:
      [JOURNAL,OUTCOME,TRANSACTION_RECEIPT,ATTEMPT_ARCHIVE,
       PUBLICATION_RECOVERY]
    triggers:
      [PREIMAGE_DRIFT,INDEX_GAP,INDEX_REUSE,UNINDEXED_RESIDUE,
       OWNER_DRIFT,ORDINAL_OVERFLOW]

### Invalidation root 6 — publication transaction

    descendants:
      [TRANSACTION_RECEIPT,RECEIPT_DURABILITY,ATTEMPT_ARCHIVE,
       CLAIM,IMMUTABLE_POINTER,CURRENT_POINTER,CURRENT_READER,
       PRODUCT_ACCEPTANCE]
    triggers:
      [WAL_DRIFT,TRANSITION_DRIFT,COMMIT_DRIFT,OUTCOME_DRIFT,
       RECEIPT_CYCLE,DURABILITY_DRIFT,RECOVERY_DRIFT]

### Invalidation root 7 — renderer registry

    descendants:
      [ALL_SIXTEEN_OUTPUTS,RENDER_TRANSACTION_RECEIPT,
       AUTHORITY_MANIFEST,TASK_GRAPH,TASK_IO,COVERAGE,
       INVALIDATION_DAG,MASTER_ROADMAP]
    triggers:
      [ADD,DROP,SWAP,PATH_DRIFT,SCHEMA_DRIFT,CONTENT_KIND_DRIFT,
       PRODUCER_ROLE_DRIFT,AUTHORITY_INPUT_DRIFT,DIGEST_DRIFT]

Every descendant set is raw-byte sorted during materialization and has no
duplicate. row_id uses tetra.release.p339-invalidation-root.v2. The containing
InvalidationClosureV2 has root_count=7, the seven rows in this order, an
ordered_rows_sha256, and closure_id from the universal function.

A trigger invalidates its root and every listed descendant before a new
accepting receipt can exist. It reopens the corresponding P334/P335 finding
and requires a versioned decision successor plus fresh disjoint reviews.
No stale receipt, equal-replay classification, cached schema result, or
renderer manifest suppresses invalidation.

## 22. Exact negative-test matrix

NegativeVectorV2 has exactly:

    ordinal vector_id target transform expected_exit expected_failure
    expected_publication expected_state row_id

expected_exit is 1. expected_publication is NONE. row_id uses
tetra.release.p339-negative-vector.v2. These are the mandatory base vectors:

The serialized transform EnumToken is the vector_id with hyphens changed to
underscores. target is selected by the vector prefix: OWNER maps to
NESTED_OWNER_REGISTRY, CMD to COMMAND_REGISTRY, MUT to MUTATION_REGISTRY,
STATX to DESCRIPTOR_IDENTITY, ATTEMPT to ATTEMPT_INDEX, WAL to JOURNAL,
COMMIT to CURRENT_POINTER, OUTCOME to TRANSACTION_OUTCOME, RECEIPT to
TRANSACTION_RECEIPT, and ARCHIVE to ATTEMPT_ARCHIVE. expected_state is
REJECTED_NO_ACCEPTING_PUBLICATION for every row. The table Transform column is
a diagnostic label only; it never enters JCS.

| Ordinal | Vector ID | Transform | Failure |
| ---: | --- | --- | --- |
| 0 | N-OWNER-SECOND | add review-set owner | NATIVE_SCHEMA_MISMATCH |
| 1 | N-OWNER-REVERSE | change reverse owner | NATIVE_SCHEMA_MISMATCH |
| 2 | N-CMD-DROP-FIELD | delete executable_id | NATIVE_SCHEMA_MISMATCH |
| 3 | N-CMD-BARE-IO | replace I object with name | NATIVE_SCHEMA_MISMATCH |
| 4 | N-CMD-FAILURES | rename failure_classes | NATIVE_SCHEMA_MISMATCH |
| 5 | N-CMD-PY-GO | select both union arms | NATIVE_SCHEMA_MISMATCH |
| 6 | N-CMD-CALLER-ID | inject row_id | NATIVE_ID_PREIMAGE_MISMATCH |
| 7 | N-MUT-EDGE-TEXT | replace EDGE binding with text | NATIVE_SCHEMA_MISMATCH |
| 8 | N-MUT-RESULT-TEXT | replace result row with text | NATIVE_SCHEMA_MISMATCH |
| 9 | N-MUT-TARGET-SCALAR | replace AT with token | NATIVE_SCHEMA_MISMATCH |
| 10 | N-MUT-FIXTURE-ID | supply BASE ID | NATIVE_ID_PREIMAGE_MISMATCH |
| 11 | N-MUT-DIGEST | flip transformed digest | NATIVE_ID_PREIMAGE_MISMATCH |
| 12 | N-MUT-RESULT-ORDER | move B before A | NATIVE_SCHEMA_MISMATCH |
| 13 | N-STATX-PATH | use pathname statx | A8_PRODUCT_LOCK_IDENTITY_MISMATCH |
| 14 | N-STATX-MASK | clear STATX_MNT_ID | A8_PRODUCT_LOCK_IDENTITY_MISMATCH |
| 15 | N-STATX-OVERFLOW | mount ID above U53 | A8_PRODUCT_LOCK_IDENTITY_MISMATCH |
| 16 | N-STATX-ALIAS | alias FD 10 and FD 15 | A8_PRODUCT_LOCK_IDENTITY_MISMATCH |
| 17 | N-ATTEMPT-SUPPLIED | pass attempt_id | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| 18 | N-ATTEMPT-GAP | remove middle index | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| 19 | N-ATTEMPT-REUSE | reuse failed ordinal | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| 20 | N-ATTEMPT-RESIDUE | add unindexed dir | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| 21 | N-ATTEMPT-U53 | allocate after max | A8_PRODUCT_GENERATION_EXHAUSTED |
| 22 | N-WAL-EDIT | overwrite prior entry | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| 23 | N-WAL-SKIP | skip journal ordinal | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| 24 | N-WAL-HASH | change prior hash | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| 25 | N-WAL-STATE | take illegal transition | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| 26 | N-COMMIT-STALE | predecessor differs | A8_PRODUCT_POINTER_STALE |
| 27 | N-COMMIT-OTHER | neither pointer | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| 28 | N-OUTCOME-ROLLBACK | FAILED after commit | NATIVE_SCHEMA_MISMATCH |
| 29 | N-OUTCOME-COUNT | precommit count one | NATIVE_SCHEMA_MISMATCH |
| 30 | N-RECEIPT-SELF | bind own digest | NATIVE_SCHEMA_MISMATCH |
| 31 | N-RECEIPT-NODURABLE | omit entry | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| 32 | N-RECEIPT-MISMATCH | alter receipt | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |
| 33 | N-ARCHIVE-EARLY | early archive | A8_PRODUCT_PUBLICATION_RECOVERY_FAILED |

The physically long failure tokens remain one table field. In addition to
these 34 base vectors:

- all 83 mutation rows execute under A and B, producing exactly 166 receipts;
- all 112 renderer registry mutations execute under two engines, producing
  exactly 224 receipts;
- every WAL cut executes before and after each append write, fdatasync,
  readback, journal fsync, install rename, canonical-parent fsync, receipt
  parent fsync, archive rename, and archive-parent fsync;
- the current install cut executes before rename, after rename, and after
  FD 10 fsync for first and predecessor-checked publication; and
- 32 concurrent publishers share the same FD 10 capability and verified lock.

P356 adds these mandatory, independently expanded vectors without changing
the 34 base-vector or 33 producer/failure-membership cardinalities:

- each of the fourteen command rows is tested for absent, extra, duplicated,
  redirected, nullable, inherited, and argv-mismatched fds; the two engines
  must compute exact I/O/fd/argv set equality;
- SignedU53V1 accepts positive zero, positive U53 maximum, and negative one;
  it rejects negative zero, missing sign, a raw JSON negative, magnitude above
  U53, and sign substitution. M16-A must contain no `-1` JSON token;
- all six BYTE_XOR rows test lowercase canonical replay, odd and uppercase
  hex, empty hex, out-of-bounds U53 offset, zero and 256 xor values, nested-ID
  recomputation, wrong hash domain, and replay-from-mutant rejection;
- two source-independent expanders each materialize exactly 83 positive
  targets and exactly 83 transformed target digests; both ordered arrays and
  every per-row digest must be byte-equal;
- every index and WAL unnamed-object cut runs before write, after write,
  after fdatasync, after readback, after no-replace link, and after parent
  fsync, followed by two independent restarts; no named temporary residue may
  exist;
- every archive cut runs before intent, after intent, before and after
  no-replace rename, after each parent fsync, before ATTEMPT_ARCHIVED link, and
  after its journal fsync, followed by two restarts; and
- INDEX_ONLY, ACTIVE_EMPTY_JOURNAL, ACTIVE_WAL, ARCHIVE_IN_PROGRESS on either
  side of rename, TERMINAL_ARCHIVE, both-active-and-archive, unindexed archive,
  wrong leaf, wrong directory identity, missing summary, and ordinal reuse are
  independently exercised.

P362 adds these mandatory replays without changing those cardinalities:

- two source-independent in-process expanders materialize every
  `TransportBindingV1` arm for all fourteen rows and every argv profile. Each
  proves byte-equal fd-map, normalized-I/O, and arm triples and complete
  grouped-I/O/arm object-kind membership. They exercise the EXECVEAT,
  positional descriptor,
  and both read/write directory arms plus absent, extra, duplicate,
  redirected, nullable, inherited, argv-mismatch, unenumerated child output,
  and generic mixed-direction rejection;
- the emitted failure-token set is collected from all failure-class rows,
  expected-failure rows, and normative `emits` clauses. Its set difference
  from the P330 closed FailureClassV1 registry is empty. Transport failures
  emit `NATIVE_COMMAND_SOURCE_REGISTRY_MISMATCH`; wrong target/hash-domain
  failures emit `NATIVE_MUTATION_REGISTRY_MISMATCH`;
- the section 13 truth table expands all eight I/A/R tuples against NONE,
  NONARCHIVE, INTENT, and ARCHIVED. Every valid state selects exactly one
  class and every invalid state selects none. ACTIVE_WAL never accepts INTENT
  or ARCHIVED;
- a fresh empty root crashes before and after each capability probe, index
  link, index-parent fsync, attempt mkdir, attempt-parent fsync, journal mkdir,
  attempt-directory fsync, ordinal-zero link, and journal-parent fsync. Two
  restarts after each cut converge without pre-index residue, ordinal reuse,
  a missing journal parent, or a named temporary;
- every archive cut closes all process fds. Each of two restarts reacquires
  FD 10 and FD 15, reopens attempts/archive parents, opens the active-only or
  archive-only leaf, opens journal beneath it, executes the frozen rename
  disposition and both parent fsyncs, and appends at most one byte-identical
  ATTEMPT_ARCHIVED entry.

At every crash/concurrency cut, a reader observes the complete predecessor or
complete successor pointer, never a mixed pointer. A committed cut recovers
forward to RECEIPT_DURABLE and ATTEMPT_ARCHIVED. A precommit failure produces
FAILED with canonical_change_count zero. No negative vector is an accepting
artifact.

## 23. Evidence gates

EvidenceGateV2 has gate_id, prerequisites, required_objects,
required_counts, result, nonclaims, and row_id. The gates are ordered:

### Gate P339-S0 — static constructibility

Required counts are:

    sole_nested_owner_count=1
    command_row_count=14
    mutation_row_count=83
    mutation_expected_result_count=166
    descriptor_identity_role_count=4
    attempt_index_grammar_count=1
    selected_transaction_alternative=3
    renderer_output_count=16
    open_p0_count=0
    open_p1_count=0

Two source-disjoint materializers must reproduce all expanded JCS, IDs,
digests, ordered arrays, and nullability. This author record supplies the
static contract but does not self-certify the gate.

### Gate P339-G0 — nonauthor schema and decision recheck

Two reviewers, disjoint from this author and each other, reread exact P330,
P334, P335, P339, and schema bytes. They require all nine finding dispositions
closed, no new P0/P1, exact owner maps, and equal expanded identities.

### Gate P339-G1 — command binding

All fourteen source files, complete Go closures or Python interpreter/source
bindings, opened executable digests, build receipts, command evidences, and
source digest set must exist. row_count and evidence_count are both fourteen.
Two independent expanders must also accept every total transport triple and
reject every P362 transport vector before any command executes.

### Gate P339-G2 — mutation execution

Both bound validators execute all 83 rows from fresh BASE copies. The receipt
set requires execution_count=166, disagreement_count=0,
publication_count=0, result=PASS, and all exact failure classes.

### Gate P339-G3 — publication execution

Linux descriptor identity vectors, allocation/recovery vectors, all WAL and
commit crash cuts, equal replay, unequal conflict, receipt durability,
archive recovery, reader double-read, and 32-writer serialization must pass
with no false accepting publication. Fresh-root allocation includes every
P362 pre-index through ordinal-zero cut. Archive replay closes all process fds
and converges through two fresh descriptor-rooted restarts at every cut.

### Gate P339-G4 — renderer execution

The bound renderer emits the exact sixteen paths in order and one complete
transaction receipt. Two validators execute 112 mutations each:
execution_count=224, disagreement_count=0,
authority_publication_count=0, result=PASS.

### Gate P339-G5 — product acceptance

Fresh architecture and production review sets each contain two ACCEPT
verdicts from disjoint nonauthors over the same complete evidence bindings.
Only then may the V2 publisher create or recover the current pointer.

Gates are conjunctive. A later gate cannot waive, infer, or synthesize an
earlier receipt. Static source text, a validator score, one green test, an
equal-looking output, or an author assertion is not runtime evidence.

## 24. Residual nonclaims

This record explicitly makes these residual P2 nonclaims:

1. The fourteen command sources and their G0 bindings are not claimed to
   exist in current bytes.
2. No 166-receipt mutation execution is claimed.
3. No runtime statx identity, attempt allocation, WAL, commit, receipt, crash,
   recovery, reader, or 32-writer result is claimed.
4. The current render_roadmap.py digest is not claimed to implement P339.
5. No sixteen-output render transaction or 224 mutation results are claimed.
6. No architecture review, production review, product acceptance, local
   publication, RC, final release, or external publication is claimed.
7. No portability beyond the exact Linux syscall profile is claimed.
8. No legal, licensing, private-key, signing, benchmark, performance,
   package-currency, or vulnerability-currency conclusion is claimed.

These nonclaims prohibit promotion without future evidence; they do not leave
an ambiguity in the static contract. No admitted P359/P360 P1 is intentionally
left unaddressed, but only a fresh nonauthor review may accept the P362 bytes.

## 25. Structured author result

    result_type: P339AuthorResultV1
    decision_id: TD-010F-A8-PRODUCT-CAPSULE-V3-P339
    parent_decision_id: TD-010F-A8-PRODUCT-CAPSULE-V3
    result: ACCEPTABLE
    direct_solution: true
    substitute_count: 0
    mock_count: 0
    caller_selected_identity_count: 0
    self_certifying_receipt_count: 0
    repaired_surface_count: 7
    disposed_p334_p1_count: 3
    disposed_p335_p1_count: 6
    command_row_count: 14
    mutation_row_count: 83
    mutation_result_count: 166
    renderer_output_count: 16
    open_p0_count: 0
    open_p1_count: 0
    evidence_level: STATIC_CONSTRUCTIBILITY
    runtime_evidence_claim_count: 0
    required_nonauthor_recheck_count: 2
    status: REPAIRED_AWAITING_REVIEW
    result_id:
      H("tetra.release.p339-author-result.v1",
        every preceding field)

ACCEPTABLE means this successor is complete and internally repaired as a
static author contract for the nine P334/P335 P1 findings. Closure requires
the targeted nonauthor rechecks in P339-G0. It does not mean runtime evidence
exists, bypass gates P339-G0 through P339-G5, or change the parent decision's
pending-nonauthor status.

## 26. P356 consolidated repair receipt

This same candidate, not a successor memo, applies the root-adjudicated P356
repair over starting SHA-256
`5273cdc81c2aecc7bc5dac08a88c175ae0f13b9ac4eedd94a155b52a64328308`.
The dispositions remain `REPAIRED_AWAITING_REVIEW` until a nonauthor targeted
recheck accepts the new bytes.

| Finding | Disposition | Normative closure surface |
| --- | --- | --- |
| P353-A-P1-01 | REPAIRED_AWAITING_REVIEW | sections 5–6 sealed total transport |
| P353-A-P1-02 | REPAIRED_AWAITING_REVIEW | sections 7.1 and 8 SignedU53V1 |
| P353-A-P1-03 | REPAIRED_AWAITING_REVIEW | section 7.1 ByteWindowV1 and full-target hash |
| P353-A-P1-04 | REPAIRED_AWAITING_REVIEW | sections 12–17 unnamed publication and recovery |
| P354-P1-02 | REPAIRED_AWAITING_REVIEW | section 7.1 total map and immutable-prestate APPLY |
| P354-P1-04 | REPAIRED_AWAITING_REVIEW | section 13 five-class reconciliation |

P354-P1-01 remains an exact duplicate of P353-A-P1-01 and P354-P1-03 remains
an exact duplicate of P353-A-P1-02. The repair preserves fourteen command
rows, eighty-three mutation rows, 166 ordered expected results, sixteen
renderer outputs, and thirty-three producer/failure memberships. It introduces
no accepting runtime evidence and performs no publication.

    result_type: P356AuthorRepairReceiptV1
    decision_id: TD-010F-A8-PRODUCT-CAPSULE-V3-P339
    repair_packet: P356
    direct_solution: true
    substitute_count: 0
    successor_memo_count: 0
    command_row_count: 14
    mutation_row_count: 83
    mutation_result_count: 166
    renderer_output_count: 16
    producer_failure_membership_count: 33
    repaired_unique_p1_count: 6
    duplicate_p1_count: 2
    self_review_count: 0
    status: REPAIRED_AWAITING_REVIEW

## 27. P362 final consolidated repair record

P362 repairs the five admitted P359/P360 findings on the exact starting
SHA-256
`7e344dfbb5926bd72af277549ada5679e91e262f86aec547d20a111635251ce7`.
Its pinned nonauthor finding receipts are:

- `results/P359.md` at
  `641fb43ae38726a8b52ea8f2a13b1919999ae47778f32e0c7778ae1c89ac6d67`;
- `results/P360.md` at
  `5fe5c94ec1155d6bc688f1f5fac4b7898c7a57c3f76f8813a8780ae1bc2c50cc`.

| Finding | Disposition | Normative closure surface |
| --- | --- | --- |
| P359-A-P1-01 | REPAIRED_AWAITING_REVIEW | sections 5–6 typed row-13 arms |
| P359-A-P1-02 | REPAIRED_AWAITING_REVIEW | sections 5, 7.1, and 22 registry tokens |
| P359-A-P1-03 | REPAIRED_AWAITING_REVIEW | section 13 disjoint truth table/actions |
| P360-B-P1-01 | REPAIRED_AWAITING_REVIEW | sections 5–6 typed row-7/13 transport |
| P360-B-P1-02 | REPAIRED_AWAITING_REVIEW | sections 12–17 descriptor lifecycle |

The exact changed regions are the header packet/author binding; section 5
transport grammar and command-row transport field; section 7.1 emitted
mutation token; section 12 capability probe and durable directory allocation;
section 13 restart descriptor acquisition, truth table, and recovery actions;
sections 15 and 17 journal reopen rules; sections 22 and 23 replay gates; the
section 24 review nonclaim; and this section 27 record.

The repair preserves fourteen command rows, eighty-three mutation rows, 166
ordered A/B expected results, sixteen renderer outputs, thirty-three
producer/failure memberships, eighty-three positive targets, and six
BYTE_XOR rows. It does not widen FailureClassV1, introduce runtime evidence,
publish an artifact, or accept its own bytes.

    result_type: P362AuthorRepairReceiptV1
    decision_id: TD-010F-A8-PRODUCT-CAPSULE-V3-P339
    repair_packet: P362
    direct_solution: true
    substitute_count: 0
    successor_memo_count: 0
    command_row_count: 14
    mutation_row_count: 83
    mutation_result_count: 166
    renderer_output_count: 16
    producer_failure_membership_count: 33
    positive_target_count: 83
    byte_xor_row_count: 6
    repaired_unique_p1_count: 5
    self_review_count: 0
    runtime_evidence_claim_count: 0
    status: REPAIRED_AWAITING_REVIEW
