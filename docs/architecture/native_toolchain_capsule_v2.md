# Tetra v1 native toolchain capsule v2

Status: `DECIDED`.

Decision ID: `TD-010B-NATIVE-CAPSULE-V2`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This document is a technical contract. It is not a human signature, a legal
opinion, a credential grant, or permission to publish a release.

## Canonical integration provenance

This revision integrates the independently reviewed P168/P176 native/Surface
successor and the P179 official-source rebuttal at repository HEAD
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09` on `main`.

Normative review inputs are:

- P168 native successor SHA-256
  `ce2fade538446e0a6da0837c02855b6dbb831b8d964a8eba9b48eff8e6453769`;
- P176 final integration proposal SHA-256
  `a28c7b02186dac1c75660407930861df6090b96ea9ae27a1de528fa3410a53fe`;
- P176 rebuttal SHA-256
  `403cb5b153b2d68064fdf912d2bb65ec278b6d2ca1d9408b3f8af031a11f13d5`;
- P179 official-source audit SHA-256
  `799ed5968b93faa1c29c0ae573a6b414de01f62fa85b5c059fdf954cc0cdec38`;
- P179 rebuttal/repair SHA-256
  `06100cf10fa5f706d95fcf46cadc3da56d19d2c6646a740579c90895b7d5969e`.

The autonomous coordinator successors consumed by this contract are:

- `TD-010C-SURFACE-NATIVE-TOPOLOGY-V1`,
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
  `P182-surface-toolchain-topology-successor.md`, SHA-256
  `5ab1c4f763b55739fa286d338a6000c3b010bd2e4c5308a879192d165d0f5aea`;
- `TD-010D-EXACT-UPSTREAM-PROVENANCE-V1`,
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
  `P185-toolchain-provenance-successor.md`, SHA-256
  `fca3f2224a6d57e6c61e8c1926078d8df552fae4e19ea0e5ecc93fcfdd7287e3`.

TD-010C supersedes the predecessor topology, V1-104 authority and Surface
process-ownership sections. TD-010D supersedes the causal Go root, acquisition
rows and native source-lock ABI. The base decision ID remains
`TD-010B-NATIVE-CAPSULE-V2`; the predecessor graph, source-lock paths, causal
Go root and rejected Vulkan/LLVM identities have no compatibility adapter.

Official-source access date was 2026-07-16. These packet digests prove review
provenance only; none is source-capture, build, qualification, promotion, or
release evidence. Shared renderer, task-graph, ledger, authority-projection,
and generated-output digests are `PENDING_RECOMPUTATION_AFTER_P185`; no stale
shared digest is adopted by this contract.

## 1. Problem and current state

The rejected four-lane design identified source archives but did not identify a
finite source-to-executable producer for GCC, binutils, glibc, Rust, Go, Python,
CMake, Ninja, QEMU, or their sysroots. It also left source capture inside the
authority-baseline task, omitted the patched Linux trace-kernel lane, and did
not define the Surface dynamic-object loading algorithm.

The replacement has four ordered owners:

```text
WK-EXE-06
  --BOOTSTRAP_TRUST_READY--> V1-000A
  --OFFICIAL_SOURCE_CAS_READY--> V1-000H
  --HETEROGENEOUS_HOST_PAIR_READY--> V1-000B
  --NATIVE_CAPSULE_CONVERGED--> V1-000
```

`V1-000A` is one replicated task and alone owns both site network captures.
`V1-000H` alone qualifies the heterogeneous execution pair. `V1-000B` alone
builds and compares the two native compiler lineages across that pair.
`V1-000` independently acquires their outputs, materializes the authority
baseline, and freezes the five-row toolchain lock.
The split is mandatory: capture retries cannot mutate a compiler build, a failed
compiler comparison cannot reopen the network, and an authority replay cannot
silently replace the captured source generation.

P158 and lock v1 are historical rejected designs. No v1-to-v2 adapter exists.

## 2. Hard constraints

1. Every causal input is an exact CAS object or a repository file bound through
   the hardened local-root resolver selected by P161.
2. There are exactly two C/C++ compiler lineages and exactly five typed product
   lanes. A matching target, basename, property note, or container digest never
   permits substitution.
3. Both C/C++ lineages build the same complete native capsule. GCC stage 2 and
   stage 3 compare as normalized raw bytes within each lineage. The two final
   capsule trees then compare as normalized raw bytes across lineages.
4. Rust has no causal binary `rustc` seed. Both lineages build `mrustc` from C++
   source, then build every Rust compiler source stage through the selected
   2026-07-10 nightly. Official Rust binaries are noncausal differential inputs.
5. Go starts from the exact maintained 2026 Go 1.4 bootstrap source commit in
   section 4.5, compiled by the final C compiler, then advances through the
   exact source sequence in section 9. Pristine 1.4.3 and the 2017 bootstrap
   snapshot are noncausal differentials only.
6. The capsule receipt commits the complete Merkle build DAG. Unused input,
   undeclared file or syscall, clock/random/hostname influence, or same-seed
   aliasing rejects the generation.
7. `V1-000A` is the only task with an Internet socket. Every descendant uses a
   no-socket sandbox, not merely an offline command-line flag.
8. The Surface loader uses `HostObjectClosureManifestV1` and preopened sealed
   object fds only. No environment, cache, JSON, registry, RPATH, RUNPATH, or
   path search exists in the accepted execution path.
9. QEMU evidence is diagnostic. It never substitutes for the final hardware
   evidence owned by V1-084H.
10. A promotable capsule requires a complete two-seed by two-physical-host
    matrix. The two hosts have different CPU vendors, independently measured
    kernels, independently implemented minimal harnesses, and independent
    source capture. One-host convergence is diagnostic only.

## 3. Alternatives and adjudication

Weights follow the project order: correctness 20, security 25,
reproducibility 20, boundedness 5, compatibility 5, machine verification 15,
maintenance 5, and implementation cost 5. Scores are 1 through 5.

### 3.1 Native bootstrap root

| Alternative | C | S | R | B | ABI | V | M | Cost | /500 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ambient or container compiler | 1 | 1 | 1 | 2 | 3 | 1 | 4 | 5 | 150 |
| One signed distribution closure | 4 | 4 | 4 | 4 | 4 | 4 | 4 | 4 | 400 |
| One stage0 source lineage | 4 | 5 | 4 | 4 | 2 | 4 | 2 | 1 | 390 |
| Dual-lineage convergent capsule | 5 | 5 | 5 | 5 | 4 | 5 | 3 | 1 | **465** |

Selected: the dual-lineage convergent capsule. It states both finite trust roots
instead of pretending that a compiler emerges from no executable bytes.

### 3.2 Rust bootstrap

| Alternative | C | S | R | B | ABI | V | M | Cost | /500 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Official nightly binary stage0 | 4 | 2 | 4 | 4 | 5 | 2 | 5 | 5 | 330 |
| Two opaque binary stage0 origins | 4 | 3 | 4 | 4 | 4 | 3 | 3 | 3 | 350 |
| Historical OCaml-to-old-Rust chain | 3 | 4 | 2 | 2 | 1 | 2 | 1 | 1 | 260 |
| `mrustc` source bridge in both lineages | 5 | 5 | 5 | 4 | 4 | 5 | 3 | 1 | **460** |

Selected: `mrustc` source bridge. The historical OCaml compiler path would add
an obsolete runtime, many unsupported language transitions, and no current
binary-equality result. `mrustc` v0.12.0 explicitly targets Rust 1.90.0 and its
upstream bootstrap test compares a fully bootstrapped Rust 1.91.1 tree.

### 3.3 Network lifecycle

| Alternative | Isolation | Retry isolation | Machine proof | Result |
| --- | ---: | ---: | ---: | --- |
| Task-wide URL allowlist | 2 | 1 | 2 | Rejected |
| Command-scoped namespace transition | 4 | 3 | 4 | Rejected |
| Separate capture task and immutable CAS | 5 | 5 | 5 | Selected |

### 3.4 Surface object loading

| Alternative | C | S | R | B | ABI | V | M | Cost | /500 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ambient glibc and Vulkan search | 1 | 1 | 1 | 2 | 4 | 1 | 4 | 5 | 155 |
| Fully static Mesa and Wayland | 5 | 5 | 5 | 5 | 2 | 5 | 2 | 1 | 450 |
| Separate sealed ICD process | 4 | 5 | 4 | 5 | 2 | 4 | 3 | 2 | 405 |
| Sealed manifest loader namespace | 5 | 5 | 5 | 5 | 4 | 5 | 3 | 2 | **470** |

### 3.5 Execution-substrate diversity

| Alternative | C | S | R | B | ABI | V | M | Cost | /500 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Same host, disjoint compiler roots | 4 | 2 | 4 | 5 | 4 | 4 | 4 | 5 | 350 |
| Two hosts, same kernel/harness | 4 | 3 | 4 | 4 | 4 | 4 | 3 | 3 | 365 |
| Intel+AMD, independent substrate, one seed each | 4 | 4 | 4 | 4 | 4 | 4 | 3 | 2 | 400 |
| Intel+AMD complete two-seed matrix | 5 | 5 | 5 | 4 | 4 | 5 | 3 | 1 | **465** |

The full matrix is selected. Cost cannot outrank correctness or security. A
single host leaves a common malicious kernel/harness able to manufacture false
convergence, while one seed per host confounds seed and host effects. The full
matrix makes each seed reproduce across both host substrates and makes both
seeds converge independently on each substrate.

## 4. Exact source identities

All sizes are decimal bytes and all digests are SHA-256. A row with a derived
closure has a deterministic derivation in section 5; it is not an implementer
choice. Release dates are provenance, not permission to refresh a pin.

### 4.1 Distribution seed A

The seed is Debian 12.15 `bookworm` snapshot `20260715T000000Z`.

- initial metadata URL:
  `https://snapshot.debian.org/archive/debian/20260715T000000Z/dists/bookworm/InRelease`;
- canonical snapshot path:
  `/file/736a99b8b096598d48c438eb356bd074fecfbf23/InRelease`;
- `InRelease`: size `151075`, SHA-256
  `77737fa4b34f2693e982cc9ee35736816c35a7778fc2d326cc1bbf5b301fe1aa`;
- `main/binary-all/Packages.xz`: size `4231936`, SHA-256
  `743228b0bd99db92c91c5c133952cea0ff0c93a2b5b47a058973f3cab40d6481`;
- `main/binary-amd64/Packages.xz`: size `8790396`, SHA-256
  `9e0b5aabb2465b3d2e7a7fe27f9913846277833f7a2826e7767acccff5b588c5`;
- `main/source/Sources.xz`: size `9491888`, SHA-256
  `92d11a035571df011f06f28c61cb9825130ef1d92abb2f2e0525e8674dc44af8`;
- keyring package `debian-archive-keyring_2023.3+deb12u2_all.deb`: size
  `178572`, SHA-256
  `f699e2f88dca05212f2a452b58475f2993cb6993dfbafb1d0205a3291eb8b4b8`;
- extracted keyring: size `55918`, SHA-256
  `506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017`.

The metadata must contain good signatures from both bookworm keys
`4CB50190207B4758A3F73A796ED0E7B82643E131` and
`4D64FEC119C2029067D6E791F8D2585B8783D481`. Extra valid signatures do not
replace either required signature. The root package names are:

```text
bash binutils bison build-essential bzip2 coreutils diffutils file findutils
flex gawk gcc g++ grep gzip libssl-dev make patch perl pkgconf python3
qemu-system-x86 sed tar xz-utils bc
```

The exact package/version/path/digest set is the unique dependency closure
defined in section 5.1. Debian signing keys, package maintainers, binary
compiler provenance, and package resolver correctness are residual seed-A trust.

### 4.2 Stage0 seed B

- live-bootstrap commit
  `9a268c4c39cae952b268bc86da342be2175f03d4`, tree
  `a1cdd49e41776ce150b790fe18f93c7611a142ae`;
- builder-hex0 commit
  `a2781242d19e6be891b453d8fa827137ab5db31a`, tree
  `55e4ac540177b589bbb09a704597f5beff7ef914`;
- stage0-posix commit
  `45d90f5955b6907dc6cdea9ebafce558359edcd3`, tree
  `8f04291c361e9a7b83cf8b402e6abb619fcc77cb`;
- bootstrap-seeds commit
  `cedec6b8066d1db229b6c77d42d120a23c6980ed`, tree
  `7f86f673c9894d731bdf4cc9885ffe2f4a3a93ed`;
- `steps/manifest`: size `6644`, SHA-256
  `10d7fd566cdffab1802befcaaeb48484248c8e8eb0e2bc4efaa95fa8de54c592`;
- `steps/SHA256SUMS.pkgs`: size `13901`, SHA-256
  `909af55b16b901dc46182bbe7e3c21804353c1af4cb75bb788aa3660c30bff49`;
- causal executable seed `POSIX/AMD64/hex0-seed`: size `229`, SHA-256
  `66c95985e668f20f2465c2b876f83fef066fd7c8c2dd3adb51a969f2d7120c8b`;
- causal executable seed `POSIX/AMD64/kaem-optional-seed`: size `618`,
  SHA-256
  `153b8915b73bd07132b59538d10fe53d26578eb160a67db72af07aaa61c51b3b`.

Both are static native POSIX AMD64 ELFs and are distinct `SEED` roots. They run
directly on the bound common host CPU and Linux kernel. Neither is produced,
emulated, wrapped, or rewritten by seed A.

`builder-hex0-x86-stage1.img`, size `512`, SHA-256
`7f28529822cac96d8b54c65c9b4f0a559040ba430113c2bffae93f038f886c7b`,
is a `NONCAUSAL_DIFFERENTIAL` input only. A separate seed-reproduction probe
may boot it under the signed-Debian QEMU and compare the two reproduced POSIX
seed bytes with the causal roots above. No byte, filesystem, executable,
receipt, success flag, or derived object from that probe may reach lineage B.

The selected manifest path is fixed:

```text
hex0-seed + kaem-optional-seed -> stage0-posix -> Mes 0.27.1
-> TCC 0.9.26 -> TCC 0.9.27
-> binutils 2.30 -> GCC 4.0.4 -> GCC 4.7.4 -> binutils 2.41
-> GCC 10.5.0 -> GCC 15.2.0
```

The manifest also builds every shell, make, autotools, parser, compression,
Perl, Python, libc, and kernel transition on that path. The source closure is
not a prose subset: it is every source row reachable from every selected
`build:` or `improve:` row plus all recursive gitlinks. Missing one row is
`CAPSULE_STAGE0_SOURCE_GAP`.

### 4.3 Final native sources

The stable IDs below are the exact `source_id` values in source-lock v2.

| Source-lock ID | Input | Size |
| --- | --- | ---: |
| `SL-GCC-16_1` | GCC 16.1.0 `tar.xz` | 102456900 |
| `SL-BINUTILS-2_46_1` | binutils 2.46.1 `tar.xz` | 28636456 |
| `SL-GMP-6_3` | GMP 6.3.0 `tar.xz` | 2094196 |
| `SL-MPFR-4_2_2` | MPFR 4.2.2 `tar.xz` | 1505596 |
| `SL-MPC-1_3_1` | MPC 1.3.1 `tar.gz` | 773573 |
| `SL-ISL-0_27` | isl 0.27 `tar.xz` | 2056436 |
| `SL-LINUX-6_18_38` | Linux 6.18.38 `tar.xz` | 154507736 |
| `SL-CMAKE-4_3_4` | CMake 4.3.4 `tar.gz` | 12976016 |
| `SL-NINJA-1_13_2` | Ninja 1.13.2 `tar.gz` | 292385 |
| `SL-PYTHON-3_14_6` | Python 3.14.6 `tar.xz` | 23921184 |
| `SL-MESON-1_11_2` | Meson 1.11.2 `tar.gz` | 2463316 |
| `SL-GLIB-2_88_2` | GLib 2.88.2 `tar.xz` | 5782636 |
| `SL-LIBFFI-3_7_1` | libffi 3.7.1 `tar.gz` | 1515185 |
| `SL-PCRE2-10_47` | PCRE2 10.47 `tar.bz2` | 2145789 |
| `SL-ZLIB-1_3_1` | zlib 1.3.1 `tar.gz` | 1512791 |
| `SL-QEMU-11_0_2` | QEMU 11.0.2 `tar.xz` | 141403712 |

Their exact source-lock digest fields are:

```text
SL-GCC-16_1=sha256:50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79
SL-BINUTILS-2_46_1=sha256:e127a709cba24c76de8936cb7083dd768f28cd37eb010492e2f19b71eb1294e4
SL-GMP-6_3=sha256:a3c2b80201b89e68616f4ad30bc66aee4927c3ce50e33929ca819d5c43538898
SL-MPFR-4_2_2=sha256:b67ba0383ef7e8a8563734e2e889ef5ec3c3b898a01d00fa0a6869ad81c6ce01
SL-MPC-1_3_1=sha256:ab642492f5cf882b74aa0cb730cd410a81edcdbec895183ce930e706c1c759b8
SL-ISL-0_27=sha256:6d8babb59e7b672e8cb7870e874f3f7b813b6e00e6af3f8b04f7579965643d5c
SL-LINUX-6_18_38=sha256:ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045
SL-CMAKE-4_3_4=sha256:fdeff897b9eb49d764539f2b1edc6eb7e1440df325678a97c1978499e931adda
SL-NINJA-1_13_2=sha256:974d6b2f4eeefa25625d34da3cb36bdcebe7fbce40f4c16ac0835fd1c0cbae17
SL-PYTHON-3_14_6=sha256:143b1dddefaec3bd2e21e3b839b34a2b7fb9842272883c576420d605e9f30c63
SL-MESON-1_11_2=sha256:698feae069cef3ecd4d7aaf281d7df359bdfcf555a9a1564383d3b913fa8a736
SL-GLIB-2_88_2=sha256:cf3f215a640c8a4257f14317586b8f1fdd25a10a93cb4bdda147c0f9ad88e74f
SL-LIBFFI-3_7_1=sha256:d5e9a6638ddbd2513ddb54518eb67e4bbe6fa707bcc01c10f6212f0a088d819d
SL-PCRE2-10_47=sha256:47fe8c99461250d42f89e6e8fdaeba9da057855d06eb7fc08d9ca03fd08d7bc7
SL-ZLIB-1_3_1=sha256:9a93b2b7dfdac77ceba5a558a580e74667dd6fede4585b91eefb60f03b72df23
SL-QEMU-11_0_2=sha256:3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5
```

The exact initial URLs are:

- https://ftp.gnu.org/gnu/gcc/gcc-16.1.0/gcc-16.1.0.tar.xz
- https://ftp.gnu.org/gnu/binutils/binutils-2.46.1.tar.xz
- https://ftp.gnu.org/gnu/gmp/gmp-6.3.0.tar.xz
- https://ftp.gnu.org/gnu/mpfr/mpfr-4.2.2.tar.xz
- https://ftp.gnu.org/gnu/mpc/mpc-1.3.1.tar.gz
- https://libisl.sourceforge.io/isl-0.27.tar.xz
- https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-6.18.38.tar.xz
- https://github.com/Kitware/CMake/releases/download/v4.3.4/cmake-4.3.4.tar.gz
- https://github.com/ninja-build/ninja/archive/refs/tags/v1.13.2.tar.gz
- https://www.python.org/ftp/python/3.14.6/Python-3.14.6.tar.xz
- https://github.com/mesonbuild/meson/releases/download/1.11.2/meson-1.11.2.tar.gz
- https://download.gnome.org/sources/glib/2.88/glib-2.88.2.tar.xz
- https://github.com/libffi/libffi/releases/download/v3.7.1/libffi-3.7.1.tar.gz
- https://github.com/PCRE2Project/pcre2/releases/download/pcre2-10.47/pcre2-10.47.tar.bz2
- https://zlib.net/fossils/zlib-1.3.1.tar.gz
- https://download.qemu.org/qemu-11.0.2.tar.xz

GCC 16.1.0 was released on 2026-04-30. QEMU 11.0.2 was released on
2026-06-26. Those dates and each server's observed Last-Modified value are
capture-receipt fields; the size and digest remain content authority.

glibc is the normalized `git archive` of commit
`1c9988e52540c844928c6d93ff45305adc2c24a0`, tree
`0fa358553eb3ed41bbebeea5ea153b53b63b75d3`, with prefix
`glibc-2.43-tetra/`. Its SHA-256 is
`667d59d8ff4f57a6ab8d7071f6845d4547bb3530e5c29f200bcd421b522f9525`.
The byte size is computed by that exact archive operation and recorded before
the object enters the CAS; a digest mismatch rejects it.

### 4.4 Rust source bridge

`mrustc` is tag v0.12.0, commit
`2d14b09a7e75166bec4413f48f61e3b3cd4de8ca`, tree
`7a2135bf0768053832312e17c2568005f61d9dec`. Its source archive is size
`1439259`, SHA-256
`88801c05b82ffbfebb77fc431db0675237238e1e4d0161c520f1efa2f6305c75`.

Its initial source URL is:

https://github.com/thepowersgang/mrustc/archive/2d14b09a7e75166bec4413f48f61e3b3cd4de8ca.tar.gz

| Source-lock ID | Rust source stage | Size |
| --- | --- | ---: |
| `SL-RUST-1_90_0` | 1.90.0 | 272348992 |
| `SL-RUST-1_91_1` | 1.91.1 | 270957016 |
| `SL-RUST-1_92_0` | 1.92.0 | 271887480 |
| `SL-RUST-1_93_1` | 1.93.1 | 270888296 |
| `SL-RUST-1_94_1` | 1.94.1 | 274077388 |
| `SL-RUST-1_95_0` | 1.95.0 | 238952004 |
| `SL-RUST-1_96_0` | 1.96.0 | 241429160 |
| `SL-RUST-BETA-0417C258` | beta commit `0417c258` | 242587732 |
| `SL-RUST-NIGHTLY-AF3D9558` | nightly commit `af3d9558` | 246357340 |

The exact source-lock digest fields are:

```text
SL-RUST-1_90_0=sha256:6bfeaddd90ffda2f063492b092bfed925c4b8c701579baf4b1316e021470daac
SL-RUST-1_91_1=sha256:66401bb815e236cc6b2aacbbe23b61b286c1fe27a67902e7c0222cfe77b3dbab
SL-RUST-1_92_0=sha256:ebee170bfe4c4dfc59521a101de651e5534f4dae889756a5c97ca9ea40d0c307
SL-RUST-1_93_1=sha256:848c9171212c998c069e6979a205a1a44fa3235a463696d62e24701c83596ce0
SL-RUST-1_94_1=sha256:174fce10ce012317ca995810296d8af199318838180b03d68a853e0f02d4b571
SL-RUST-1_95_0=sha256:62b67230754da642a264ca0cb9fc08820c54e2ed7b3baba0289876d4cdb48c08
SL-RUST-1_96_0=sha256:b99ce16cdf0ecfc761b585ac84d131b46733465a02f8ecd0ff2de9713c62ee09
SL-RUST-BETA-0417C258=sha256:a16f707bed3e23e7d386fb68e0d8a5e140cf87962f20e616fd35b365cf556f8c
SL-RUST-NIGHTLY-AF3D9558=sha256:8ac6d25aee3a899827e2f35aeeb9bae9968df51eba47ccf04e12b235595b5a51
```

The beta source URL is dated `2026-05-31`; it declares version `1.97.0` and
commit `0417c25868d6dfbd1c291dfeae950504faa6f790`. The final source URL is dated
`2026-07-10`; it declares nightly version `1.99.0` and commit
`af3d95584dbddcae597890340995509a7fb47a50`.

The final source's exact `src/stage0` file is size `71705`, SHA-256
`ee610c286b028bb69a7778b566a2a4352ef0d8ca5499700d7c9cfa70fa92b306`.
It binds compiler manifest SHA-256
`e0c64bdcc0840d6f5fcfad29b2782e4e06ec600cd1104f81d8b7cfd82299179e`,
commit `0417c25868d6dfbd1c291dfeae950504faa6f790`, date `2026-05-31`, and channel
`beta`. The source-built predecessor must match all four fields.

The exact upstream `mrustc` support files are:

- `rustc-1.90.0-src.patch`: size `2053`, SHA-256
  `1e9ccb9979febcfc91630c4f5a45614ef166daa763825528b3d441a17e18fcd0`;
- `rustc-1.90.0-overrides.toml`: size `331`, SHA-256
  `1e3404644bb9de98c8ddf9ead4ea0a2ba9ae2a1fe223f0e10a13ef6f57e3f9b4`;
- `disabled_tests_run-pass.txt`: size `17511`, SHA-256
  `bf1ab04be8f949bd24ea8b89bc32e3ecdcb8b68fe6262de61c9b4695b9130b2a`;
- `TestRustcBootstrap.sh`: size `3990`, SHA-256
  `89d9efa3c670b443f247ece9f64baace7f058a452137b941fd2b4e95cd8f9563`;
- `run_rustc/Makefile`: size `12385`, SHA-256
  `22117964a2769333b2d64fa42ca3bb65d635cf41cdf96bb6746e03ab7e670361`.

Only entries in that exact disabled-test allowlist may be skipped. The validator
derives the test set from the 1.90.0 source tree, requires a reason-bearing
allowlist match, and rejects an unused, duplicate, glob, or newly disabled row.

The official nightly binaries remain differential references only:

| Reference | Size | SHA-256 |
| --- | ---: | --- |
| rustc | 79729696 | `ee80bf3ba4d483eb0372188c68ed58f5a56c7dc4e8554c577cbd7b52c8a659b7` |
| rust-std | 30744076 | `4a4f58da0835ba9a122f98a853b41e23cf24215233be902e40ac6faa35b56135` |
| cargo | 11637756 | `b706b7c0c425235bb840d07cf47ed455d9098aa1357f7123aca8ac7f8a6842fd` |
| rust-src | 5750788 | `af73a309f04a7823c6bdf5b0232d02dafe87cc009a84d5f4c427fee5066424be` |

No path from one of those four objects to a causal compiler node is valid.

Rust source URLs are exact substitutions into these forms:

```text
https://static.rust-lang.org/dist/rustc-<release>-src.tar.xz
https://static.rust-lang.org/dist/2026-05-31/rustc-beta-src.tar.xz
https://static.rust-lang.org/dist/2026-07-10/rustc-nightly-src.tar.xz
```

The release placeholder expands only to the seven ordered values printed in
the table. The final nightly was published on 2026-07-10. Stable Rust 1.97 was
published on 2026-07-09 but is not the selected toolchain and is not a causal
bootstrap input.

### 4.5 Go source bridge

| Go source | Size | SHA-256 |
| --- | ---: | --- |
| Go14-20260507 | 10985248 | `be795fb45ef9158b1e38a669103ba9bb3b520f1b975337c2c3e32ca6a4235f83` |
| 1.17.13 | 22206518 | `a1a48b23afb206f95e7bbaa9b898d965f90826f6f1d1fc0c1d784ada0cd300fd` |
| 1.20.14 | 26202564 | `1aef321a0e3e38b7e91d2d7eb64040666cabdcc77d383de3c9522d0d69b67f4e` |
| 1.22.12 | 27566409 | `012a7e1f37f362c0918c1dfa3334458ac2da1628c4b9cf4d9ca02db986e17d71` |
| 1.24.6 | 30794139 | `e1cb5582aab588668bc04c07de18688070f6b8c9b2aaf361f821e19bd47cfdbd` |
| 1.26.5 | 34140216 | `495be4bc87176ac567392e5b4116abd98466d33d7b49d41e764ccc6976b2dc42` |

The first causal row is `GO14_MAINTAINED_BOOTSTRAP_20260507`. Its mutable
provenance ref is `refs/heads/release-branch.go1.4`, but its only build identity
is commit `6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f`, tree
`a41643c3ba776e9575e98717fc325eb7c9b32a57`, and parent
`ceb95ea6aef52c1fb472d3539c6ef68670778b5b`. The official VCS and exact commit
metadata locator are:

```text
https://go.googlesource.com/go
https://go.googlesource.com/go/+/6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f?format=JSON
```

The exact initial archive URL is
`https://github.com/golang/go/archive/`
`6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f.tar.gz`. It permits exactly one
HTTP 302 to `https://codeload.github.com/golang/go/tar.gz/`
`6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f`, with no query. The extracted root
is `go-6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f/`; `VERSION` is exactly
`go1.4-bootstrap-20260507\n`, SHA-256
`3743196651619f1a802b3cc690df1b028941f7c727f25a15070becc00f33bfd5`.
The 4,836-row `SourceContentManifestV1` SHA-256 is
`8041da01f477d0618dbe5f71cb36bd565526bf636f006bcb1af97c4ceb592fc3`.
The moving branch may advance without changing this pin; resolving its current
HEAD as a build input is forbidden.

The later five rows use exact URL
`https://go.dev/dl/go<VERSION>.src.tar.gz`. Go 1.26.5 was published on
2026-07-07. A redirect may end only at `dl.google.com/go/` with the identical
basename.

Pristine `go1.4.3.src.tar.gz`, size 10875170 and SHA-256
`9947fc705b0b841b5938c48b22dc33e9647ec0752bae66e50278df4f23f64959`,
and `go1.4-bootstrap-20171003.tar.gz`, size 11009739 and SHA-256
`f4ff5b5eb3a3cae1c993723f3eab519c5bae18866b5e5f96fe1102f0cb5c3e52`,
are captured only as pedigree/negative differentials. Neither may contribute
an executable, object, generated source, cache, success bit, environment row,
or Merkle ancestry edge to a causal build.

### 4.6 Surface loader source

`SURFACE_HOST_NATIVE` builds the complete selected graphics closure from source;
no distro ICD/loader object is admitted. Exact additional source rows are:

| Source-lock ID | Input | Size |
| --- | --- | ---: |
| `SL-MESA-26_1_4` | Mesa 26.1.4 `tar.xz` | 77677128 |
| `SL-LIBDRM-2_4_134` | libdrm 2.4.134 `tar.xz` | 437244 |
| `SL-WAYLAND-1_25` | Wayland 1.25.0 `tar.xz` | 609628 |
| `SL-WAYLAND-PROTOCOLS-1_49` | wayland-protocols 1.49 `tar.xz` | 150612 |
| `SL-VULKAN-LOADER-1_4_350_1` | Vulkan-Loader SDK 1.4.350.1 | 1800017 |
| `SL-VULKAN-HEADERS-1_4_350_1` | Vulkan-Headers SDK 1.4.350.1 | 3271464 |
| `SL-LLVM-22_1_8` | LLVM/Clang 22.1.8 `tar.xz` | 167061596 |
| `SL-MAKO-1_3_12` | Mako 1.3.12 sdist | 400219 |
| `SL-MARKUPSAFE-3_0_3` | MarkupSafe 3.0.3 sdist | 80313 |
| `SL-PYYAML-6_0_3` | PyYAML 6.0.3 sdist | 130960 |
| `SL-PACKAGING-26_2` | packaging 26.2 sdist | 228134 |

Their exact source-lock digest fields are:

```text
SL-MESA-26_1_4=sha256:072705caa9adf4740f1489194b13e278ad959166863b5271fe423a86353c9ab6
SL-LIBDRM-2_4_134=sha256:ac5e74d157830eb8bee44c6a6bf3ad49774ef0dd2a72bdad74a8f20308b52a95
SL-WAYLAND-1_25=sha256:c065f040afdff3177680600f249727e41a1afc22fccf27222f15f5306faa1f03
SL-WAYLAND-PROTOCOLS-1_49=sha256:ec4c8f74942d6dff7ace8b4ce4764f0ef9ff618a935d974ea77edee2ad240b14
SL-VULKAN-LOADER-1_4_350_1=sha256:602984a71000981e25e4feb419e6cdd70b18ffe2b8004f60f591706027bca468
SL-VULKAN-HEADERS-1_4_350_1=sha256:6d1bb65e49520344cc0a48af3dc02e993781efff14c7ebdcb8ae9fa23ddf7e83
SL-LLVM-22_1_8=sha256:922f1817a0df7b1489272d18134ee0087a8b068828f87ac63b9861b1a9965888
SL-MAKO-1_3_12=sha256:9f778e93289bd410bb35daadeb4fc66d95a746f0b75777b942088b7fd7af550a
SL-MARKUPSAFE-3_0_3=sha256:722695808f4b6457b320fdc131280796bdceb04ab50fe1795cd540799ebe1698
SL-PYYAML-6_0_3=sha256:d76623373421df22fb4cf8817020cbb7ef15c725b9d5e45f17e189bfc384190f
SL-PACKAGING-26_2=sha256:ff452ff5a3e828ce110190feff1178bb1f2ea2281fa2075aadb987c2fb221661
```

Mesa and libdrm URLs are respectively
`https://archive.mesa3d.org/mesa-26.1.4.tar.xz` and
`https://dri.freedesktop.org/libdrm/libdrm-2.4.134.tar.xz`. The remaining
literal acquisition rows are:

```text
WAYLAND_1_25_0
https://gitlab.freedesktop.org/wayland/wayland/-/releases/1.25.0/downloads/wayland-1.25.0.tar.xz

WAYLAND_PROTOCOLS_1_49
origin=https://gitlab.freedesktop.org
path=/wayland/wayland-protocols/-/releases/1.49/downloads/
filename=wayland-protocols-1.49.tar.xz

VULKAN_LOADER_SDK_1_4_350_1
https://github.com/KhronosGroup/Vulkan-Loader/archive/refs/tags/vulkan-sdk-1.4.350.1.tar.gz

VULKAN_HEADERS_SDK_1_4_350_1
https://github.com/KhronosGroup/Vulkan-Headers/archive/refs/tags/vulkan-sdk-1.4.350.1.tar.gz

LLVM_PROJECT_22_1_8
https://github.com/llvm/llvm-project/releases/download/llvmorg-22.1.8/llvm-project-22.1.8.src.tar.xz
```

The two Wayland signature locators are the corresponding archive URL plus
`.sig`; neither archive nor sidecar redirects. Vulkan permits exactly one 302
from `github.com` to `codeload.github.com` and these terminal paths, with no
query:

```text
/KhronosGroup/Vulkan-Loader/tar.gz/refs/tags/vulkan-sdk-1.4.350.1
/KhronosGroup/Vulkan-Headers/tar.gz/refs/tags/vulkan-sdk-1.4.350.1
```

The Vulkan tags are lightweight and unsigned. Exact VCS rows are:

`SL-VULKAN-LOADER-1_4_350_1`

- VCS remote: `https://github.com/KhronosGroup/Vulkan-Loader.git`.
- Ref: `refs/tags/vulkan-sdk-1.4.350.1`.
- Commit: `a9e72c66d5cb79911eb9a9063bf4016dd0a3a123`.
- Tree: `61eb65af794dc839eb61dde009755179f58c2c90`.
- Identity SHA-256:
  `ff9814c3ba349b7ef305e2e871c8159a8706321fa2bc11adf7b04ece0ad33e04`.

`SL-VULKAN-HEADERS-1_4_350_1`

- VCS remote: `https://github.com/KhronosGroup/Vulkan-Headers.git`.
- Ref: `refs/tags/vulkan-sdk-1.4.350.1`.
- Commit: `8864cdc896bbc2a9b6eb36b3218fc9ef57908d77`.
- Tree: `25b446994cd7956846e2d07e9958724d78c7ae3d`.
- Identity SHA-256:
  `ea135c35a06cf5a2f5245f386ebb4dcd0ff8ef482e842bcb33cbe523f74eed6a`.

LLVM uses VCS remote `https://github.com/llvm/llvm-project.git`, annotated tag
object `e013073558445169e8732e25fa86e9913bfdd24e`, peeled commit
`ca7933e47d3a3451d81e72ac174dcb5aa28b59d1`, and tree
`1e4fdb95266974a0cbca9ec4c6f740488322f238`. Its `GitRefIdentityV1` SHA-256 is
`9b4a6ba41f68ebca326d6f9e43cdc58f289a914b097911c67c695ff3fc31b781`.
The exact release API is
`https://api.github.com/repos/llvm/llvm-project/releases/tags/llvmorg-22.1.8`;
release ID is 340179026, asset ID 449271625, node
`RA_kwDOBITxeM4ax1dJ`, and 623-byte `GitHubReleaseAssetRowV1` SHA-256
`0977a8b84dfce5099a3c77246cdec030dc2f94062233329fcf5bb8d1bd1fa833`.
One 302 may end only at `release-assets.githubusercontent.com` path
`/github-production-release-asset/75821432/`
`b02c4600-de28-4c0d-b8b9-1f470bd76abe`; expiring query bytes are transport
observations. The extracted source must match the frozen Git-tree projection.

The exact Python generator rows are:

The exact rows use source-lock IDs `SL-MAKO-1_3_12`,
`SL-MARKUPSAFE-3_0_3`, `SL-PYYAML-6_0_3` and `SL-PACKAGING-26_2`.
For each ID, source-lock v2 stores the literal version API, artifact URL and
selected-row JCS SHA-256. In the records below, each URL is the exact bytewise
concatenation of its `origin`, `path` and `filename` fields with no separator.

```text
source_id=SL-MAKO-1_3_12
version_api_origin=https://pypi.org
version_api_path=/pypi/Mako/1.3.12/json
artifact_origin=https://files.pythonhosted.org
artifact_path=/packages/00/62/791b31e69ae182791ec67f04850f2f062716bbd205483d63a215f3e062d3/
artifact_filename=mako-1.3.12.tar.gz
row_jcs_sha256=99e34eaafbae2ec4eeb6b1460ba7678c6e3a3d20f41272e5082bd55262baedaa

source_id=SL-MARKUPSAFE-3_0_3
version_api_origin=https://pypi.org
version_api_path=/pypi/MarkupSafe/3.0.3/json
artifact_origin=https://files.pythonhosted.org
artifact_path=/packages/7e/99/7690b6d4034fffd95959cbe0c02de8deb3098cc577c67bb6a24fe5d7caa7/
artifact_filename=markupsafe-3.0.3.tar.gz
row_jcs_sha256=c0f8bca50593fca9755db0794e2e582baccee8b4772b3c5bc23274f0387f8419

source_id=SL-PYYAML-6_0_3
version_api_origin=https://pypi.org
version_api_path=/pypi/PyYAML/6.0.3/json
artifact_origin=https://files.pythonhosted.org
artifact_path=/packages/05/8e/961c0007c59b8dd7729d542c61a4d537767a59645b82a0b521206e1e25c2/
artifact_filename=pyyaml-6.0.3.tar.gz
row_jcs_sha256=2974da2e33e2c97a43b605bbb75256348264ca49756872841131aface8e32dc0

source_id=SL-PACKAGING-26_2
version_api_origin=https://pypi.org
version_api_path=/pypi/packaging/26.2/json
artifact_origin=https://files.pythonhosted.org
artifact_path=/packages/d7/f1/e7a6dd94a8d4a5626c03e4e99c87f241ba9e350cd9e6d75123f992427270/
artifact_filename=packaging-26.2.tar.gz
row_jcs_sha256=1eba3d3d4bc252bb13246f1e208f588d004ea48f365f38bdecf144d5a21069fc
```

Version and artifact URLs permit zero redirects. V1-000A selects exactly one
`sdist` by exact filename and emits RFC 8785 `PyPIReleaseFileRowV1` over
`schema`, `project`, `version`, `filename`, `packagetype`, `python_version`,
`requires_python`, `size`, `sha256`, `blake2b_256`,
`upload_time_iso_8601`, `url`, `yanked`, and `has_sig`. The row must be
non-yanked and match the printed size/SHA-256 table and JCS digest. Whole API
response bytes are retained as transport evidence but are not stable identity.

V1-050 first source-builds LLVM/Clang 22.1.8 and the Mesa `mesa_clc`/Intel
precompile tools under both compiler lineages, compares their raw bytes, then
uses only those exact tools to generate the fixed ANV internal shaders. The
final Mesa runtime configuration is Wayland-only ANV: `platforms=wayland`,
`vulkan-drivers=intel`, `mesa-clc=system`, `precomp-compiler=system`, empty
Gallium/video/tool lists, and OpenGL/GLX/EGL/GBM, runtime LLVM, shader cache,
zlib, zstd, expat/xmlconfig, display-info, libunwind, Valgrind, tests, Vulkan
beta, libudev, and every fallback/download disabled. LLVM/Clang/generator
objects are build-only and absent from `HostObjectClosureManifestV1`.
The exact source-built Python 3.14.6, Meson 1.11.2, Ninja 1.13.2,
bison 3.8.2, flex 2.6.4, pkg-config 0.29.2, and pure-Python module trees above
are named generator members. No pip, wheel, distro build-dep, or Meson wrap is
allowed.

V1-050 owns source patches
`mesa-26.1.4-tetra-drm-broker-rpc.patch`,
`mesa-26.1.4-tetra-wsi-legacy-fence.patch`,
`mesa-26.1.4-tetra-thread-factory.patch`, and
`libdrm-2.4.134-tetra-broker-only.patch`. The selected ANV entry consumes only
the authenticated fd-196 `SOCK_SEQPACKET` broker channel and its joint
Host/broker/device receipt. The libdrm patch removes device enumeration/open
and direct ioctl helpers from the selected Host closure. Any `/dev`, sysfs,
udev, shader-cache, debug environment, alternate adapter, render-fd receipt, or
path lookup is unreachable and has a negative test.

### 4.7 Per-source authentication matrix

Every source-lock row has exactly one authentication mode; generic HTTPS is
never silently treated as an upstream signature.

- **Debian seed A:** `OPENPGP_THRESHOLD_2`; both section 4.1 fingerprints
  authenticate the exact InRelease bytes.
- **GCC/binutils/GMP/MPFR/MPC:** detached OpenPGP over each artifact, with the
  required signer fingerprints below.
- **Linux 6.18.38:** detached OpenPGP over the decompressed tar; fingerprint
  `647F28654894E3BD457199BE38DBBDC86092693E`.
- **QEMU 11.0.2:** detached OpenPGP; fingerprint
  `CEACC9E15534EBABB82D3FA03353C9CEF108B584`.
- **Python 3.14.6:** Sigstore bundle v0.3, pinned Fulcio/Rekor/TUF root set and
  exact release identity.
- **Rust stages:** signed channel manifest under fingerprint
  `108F66205EAEB0AAA8DD5E1C85AB96E6FA1BE5FE`, then the exact manifest SHA row.
- **Maintained Go 1.4 bootstrap:**
  `WEBPKI_PLUS_COUNCIL_SHA256_AND_DUAL_UPSTREAM_COMMIT`; the archive and both
  official Go VCS and GitHub-mirror identities have identical commit and tree.
- **Later Go stages:** `WEBPKI_PLUS_COUNCIL_SHA256`; official metadata publishes
  the exact SHA, but the selected releases have no signature trust path.
- **Mesa/libdrm/Wayland:** detached OpenPGP with the exact freedesktop signer
  below.
- **Vulkan archives:** `WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS`; exact lightweight
  tag, commit, tree, archive and redirect row, without a signature claim.
- **LLVM 22.1.8:** valid annotated tag, release-API asset identity and digest,
  extracted-tree match, and WebPKI.
- **Mako/PyYAML sdists:** `WEBPKI_PLUS_COUNCIL_SHA256` over the exact selected
  PyPI row and artifact bytes.
- **MarkupSafe/packaging sdists:** `PYPI_PEP740_SIGSTORE_PUBLISH_V1` over the
  exact PyPI row, Integrity response and publisher identity.
- **Remaining unsigned archives and Bochs:**
  `WEBPKI_PLUS_COUNCIL_SHA256` over exact URL, size and SHA-256 under the frozen
  WebPKI root-set digest.

GNU signatures consume official `gnu-keyring.gpg`, size `3675217`, SHA-256
`5de4e5fc372d8c32fd6cf154f4250c4d882d1cd4f765fe4f1bc2602bc8bf1510`.
Required signer fingerprints are GCC
`D3A93CAD751C2AF4F8C7AD516C35B99309B5FA62`, binutils primary
`5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2` with signing subkey
`25A6BB88DD9B764C6B5541C2738409F520DF9190`, GMP
`343C2FF0FBEE5EC2EDBEF399F3599FF828C67298`, MPFR
`A534BE3F83E241D918280AEB5831D11A0D4DB02A`, and MPC
`AD17A21EF8AED8F1CC02DBD9F7D5C9BF765C61E3`.

Exact detached/bundle objects are:

| Authentication-object ID | Object | Size |
| --- | --- | ---: |
| `SIG-GCC-16_1` | GCC 16.1.0 `.sig` | 543 |
| `SIG-BINUTILS-2_46_1` | binutils 2.46.1 `.sig` | 395 |
| `SIG-GMP-6_3` | GMP 6.3.0 `.sig` | 374 |
| `SIG-MPFR-4_2_2` | MPFR 4.2.2 `.sig` | 119 |
| `SIG-MPC-1_3_1` | MPC 1.3.1 `.sig` | 119 |
| `SIG-LINUX-6_18_38` | Linux 6.18.38 `.tar.sign` | 991 |
| `SIG-QEMU-11_0_2` | QEMU 11.0.2 `.sig` | 310 |
| `SIG-PYTHON-3_14_6` | Python 3.14.6 `.sigstore` | 5539 |
| `SIG-MESA-26_1_4` | Mesa 26.1.4 `.sig` | 310 |
| `SIG-LIBDRM-2_4_134` | libdrm 2.4.134 `.sig` | 566 |
| `SIG-WAYLAND-1_25` | Wayland 1.25.0 `.sig` | 566 |
| `SIG-WAYLAND-PROTOCOLS-1_49` | wayland-protocols 1.49 `.sig` | 566 |

Their exact source-lock authentication-object digest fields are:

```text
SIG-GCC-16_1=sha256:33a851c045ea2ef6f580d82b2abfb1dc75d8b270727800028ca5f40c3b4a4246
SIG-BINUTILS-2_46_1=sha256:43d12006876d390ea1644cfecfad56fc71871b884dcc4826a0af1a101f677d30
SIG-GMP-6_3=sha256:94def8c1a731854de684689126046ec93589147abd4cd0025f12d741d323aa82
SIG-MPFR-4_2_2=sha256:c63aa4c8a9e678b235e6bdeba3d79f0c0d35c355129ef478a5050655e636bfaa
SIG-MPC-1_3_1=sha256:1e34f97870c82ba4ba3e96e3f134906e3d1a43b88ed52061bf1b44f3b6ed1991
SIG-LINUX-6_18_38=sha256:8a6f5151734c4a4838890c1bb806f66e920343fec0290e54f1ecb781ca04a007
SIG-QEMU-11_0_2=sha256:90930d077385f63676da944f9e849767eca75a25657425d7bdae968af7aaf811
SIG-PYTHON-3_14_6=sha256:237b33fd3dcdb3acbd060d21d63fcfd4c06e17e0b35878888b3d37e683a1c36e
SIG-MESA-26_1_4=sha256:cd5c898539279a5377a91f8b485208b117d46efe79e987cc220391fe82a8c617
SIG-LIBDRM-2_4_134=sha256:735f7ec2ac0a38cc6d4fb7c6c74a9c399e2216a8ae6475c7176af06c62ce9a79
SIG-WAYLAND-1_25=sha256:2a951bebd73ebe55e202cfaecd64c07b2665dc25a00cba7629fda3d7e91c0e6f
SIG-WAYLAND-PROTOCOLS-1_49=sha256:b7ac08d3dc5ac88f7a29d4031b725f48dccd29d35f790a5f1de9b905d849bf3f
```

Mesa signer fingerprint is
`57551DE15B968F6341C248F68D8E31AFC32428A6`. libdrm, Wayland, and
wayland-protocols require
`34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48`.

Rust uses official key bytes from
`https://static.rust-lang.org/rust-key.gpg.ascii`, size `5326`, SHA-256
`e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b`.
Manifest and signature digests are:

```text
stage=1.90.0
manifest=489c19f20d331765ab2835661eb546de90f6446a107a8db83045e7371e45cae2
signature=d6462be2325588bca99d549c3a0a32ec8ec8c37e6fce799d7c38963afcd9b734
stage=1.91.1
manifest=483bb8b271168ee654e3be4f111beefa23b9d0c8b7f4a563a8278978dbe982e5
signature=64f5ed95d835d931e03e26eb8845cfc62fcb5d0e30c4c10c9a906b76124e0948
stage=1.92.0
manifest=b2a49624353173ecdacf59c158c00929300606e1963f6e4609fb483a508402d0
signature=70dee7300df3ea156c4352dfcf946fbd638b7c674f983132e88364a1f64c795d
stage=1.93.1
manifest=4812a3c610bacc74eed12c89c312e540722dccccd867bd55096402da13b3a516
signature=098a19e7253ae98dc893228960228cae111de33118f6e6d2eb25726b49c5ebb4
stage=1.94.1
manifest=cc2f04dfc883549d683c8cc2a9393f523a3dfbd931f5d5eaef00303cca64a60d
signature=936b893ba3ebb57c160a13102836f6a81b3b7364cc14f552dca512f71afb3ebc
stage=1.95.0
manifest=821ff14e4c4a1cbe1e8915f35aff0a3fbbdf8d293ad48ab8f31e3b0440c581f9
signature=3a675df488a0be0e110c99b8c944c2ff4b6a416f34a4862e600a8144e7152dc3
stage=1.96.0
manifest=9af50610e1d82699f78a40b985c9277ae1a2c5a0bec86ae430cfe58832038285
signature=f1a44cb1c41bf4bf4fc47a531d2cf49f09726bc440e4b0454d1d20fc14a54d1a
stage=beta-2026-05-31
manifest=e0c64bdcc0840d6f5fcfad29b2782e4e06ec600cd1104f81d8b7cfd82299179e
signature=b676fd1363917e23e7186096357411e2860374794fb3ea727f49f94153f5612b
stage=nightly-2026-07-10
manifest=6f3fbadf6a5514ab9ee2b2b7dd2c34726e4535be4cba04f9828e3d2039e1d67b
signature=c7e60bb57e9d067b4037b06cd32ee9af0945fd5322605a35afd024e9b96be7a3
```

Python's bundle must contain Fulcio SAN `hugo@python.org`, OIDC issuer
`https://github.com/login/oauth`, certificate serial
`2E479E1D52DE6F378A5FED3770CE63F240E18928`, validity
`2026-06-10T13:11:12Z..2026-06-10T13:21:12Z`, Rekor log ID
`wNI9atQGlz+VWfO6LRygH4QUfY/8W4RFwiT5i5WRgB0=`, log index `1779450776`,
integrated time `1781097073`, and `hashedrekord/0.0.1`. A different Python
release manager, workflow/OIDC issuer, Rekor entry, or certificate interval
rejects even when the artifact SHA matches.

V1-000A stores exact public-key bytes as source-lock objects and requires their
SHA-256 and full primary/subkey fingerprints. A signature is valid only at its
embedded creation time inside the key validity interval. Unknown critical
subpackets, SHA-1 where a stronger official signature exists, missing binding
signature, wrong primary/subkey, revocation effective at or before signature
time, or an unpinned additional signer rejects. Later expiry does not rewrite
historical validity; a later revocation requires a versioned council decision
and full descendant invalidation.

`WEBPKI_PLUS_COUNCIL_SHA256` means the frozen WK-EXE WebPKI bundle, the exact
per-attempt DNS/TLS policy, and exact council-decided URL/size/SHA-256 in this
document and source lock. It is an explicit residual authority, not an upstream
signature claim. Threshold is one exact content digest plus two independent
swarm source reviews recorded by agent IDs; templates or historical reports do
not count. Sigstore verification additionally pins the official TUF root bytes,
Fulcio roots, Rekor key/log ID, certificate issuer/subject workflow identity,
integrated time, and inclusion proof in
`docs/release/v1_0/trust/sigstore-trusted-root.v1.json`. Any missing mandatory
auth object or verification failure publishes no CAS row.

MarkupSafe's exact Integrity locator is
`https://pypi.org/integrity/MarkupSafe/3.0.3/`
`markupsafe-3.0.3.tar.gz/provenance`; its 9,208-byte response SHA-256 is
`826b5d3da9af488e8d4100ba99cdf202a876a5040f9c050e47d6d451f42507b9`.
The required publisher is GitHub repository `pallets/markupsafe`, workflow
`publish.yaml`, environment `publish`, with SAN
`https://github.com/pallets/markupsafe/.github/workflows/`
`publish.yaml@refs/tags/3.0.3`.

Packaging's exact Integrity locator is
`https://pypi.org/integrity/packaging/26.2/packaging-26.2.tar.gz/provenance`;
its 9,601-byte response SHA-256 is
`27fb8591c0c3459e6852a1fbc3314f92e652a6dfaf0b68751cfef0b4bbe19e38`.
The required publisher is GitHub repository `pypa/packaging`, workflow
`publish.yml`, environment `pypi`, with SAN
`https://github.com/pypa/packaging/.github/workflows/`
`publish.yml@refs/heads/main`.

Both PEP 740 rows validate the DSSE subject filename and artifact SHA-256,
Fulcio certificate, publisher identity, Rekor inclusion proof, Fulcio CT
inclusion and pinned trusted roots. Missing or changed evidence is
`SOURCE_ATTESTATION_INVALID`; it never downgrades to WebPKI. Mako and PyYAML
had no selected Integrity object at adjudication and stay in the explicit
WebPKI mode; a later attestation requires a versioned successor.

The only source-lock schema and canonical release instance paths are:

```text
docs/contracts/release/native-bootstrap-source-lock.v2.schema.json
docs/release/v1_0/native-bootstrap-source-lock.v2.json
```

The schema `$id` is exactly
`https://tetra-lang.org/schemas/release/native-bootstrap-source-lock.v2.schema.json`
and the instance `schema_version` is exactly `2`. The planned `.v1` schema and
instance paths were never produced and are `REJECTED_BY_SUCCESSOR`; they are
replaced within V1-000A's twelve locators, not appended. No alias, symlink,
dual publication, migration reader or v1-to-v2 adapter exists.

Every source-lock-v2 row contains all of these fields, with inapplicable values
encoded as JSON `null`, never omitted:

```text
source_id, kind, project, version, filename, initial_url,
redirect_statuses, terminal_host, terminal_normalized_path,
expected_size, sha256, authentication_mode, authentication_objects,
index_url, selected_row_size, selected_row_sha256,
vcs_repository, vcs_ref, tag_object, peeled_commit, tree,
verification_level, direct_consumers, invalidation_descendants
```

`verification_level` is the closed enum
`UPSTREAM_IDENTITY_VERIFIED`, `AUDIT_BYTES_VERIFIED`, or
`V1_000A_AUTHENTICATED`. Only `V1_000A_AUTHENTICATED` may feed V1-000H or a
product lane. A streamed audit hash, metadata projection, sidecar hash,
historical report, or review packet cannot be restamped as authenticated.

## 5. V1-000A source capture

### 5.1 Debian closure algorithm

The resolver parses only the three signed indexes in section 4.1. It implements
Debian version comparison, filters to `amd64` and `all`, and resolves `Pre-Depends`
then `Depends` in lexical package-name order. For alternatives it selects the
leftmost satisfiable alternative; for multiple versions it selects the greatest
version satisfying the constraint. Virtual packages select the lexically first
provider among greatest versions. Recommends, Suggests, ambient apt policy,
mirrors, and local package state are forbidden.

Every selected package path, size, SHA-256, control stanza, and extracted file
is recorded. The resolver runs twice from independently parsed index bytes and
the two canonical closures must be identical. A package root or dependency with
no unique result is `CAPTURE_DEBIAN_CLOSURE_AMBIGUOUS`, not a prompt.

Package acquisition is data parsing, never package installation. Two
source-disjoint repository-owned bounded readers parse ar, control.tar, and
data.tar bytes and must produce the same file manifest. Neither `apt`, `dpkg`,
`dpkg-deb`, `ldconfig`, `update-alternatives`, a shell, nor any package member
is executed. `preinst`, `postinst`, `prerm`, `postrm`, triggers, conffile
scripts, and maintainer commands are retained only as hashed nonexecuting
metadata. The fresh seed-A sysroot contains only exact dependency-closure file
rows; interpreter and recursive DSO identities are validated before the first
seed executable runs. A malicious maintainer-script canary must remain
unexecuted and produce no file, process, log token, or timestamp change.

### 5.2 HTTPS authority and redirect rules

The source lock enumerates every initial URL. Capture requires TLS 1.3, RFC 6125
hostname validation, the WK-EXE-06 frozen WebPKI root set, no userinfo, no URL
fragment, and at most three redirects. HTTPS may never downgrade.

Redirect identity is `(status, source host, destination host, normalized path)`.
CDN query signatures are recorded but are not stable identity. GitHub release
assets may redirect only from `github.com` to
`release-assets.githubusercontent.com`; repository archives may redirect only
to `codeload.github.com`. Debian snapshot paths may redirect only within
`snapshot.debian.org` to the exact `/file/<object>/<path>` row. All other rows
must either have no redirect or match their explicit lock transition.

DNS answers are observations, not persistent source identity. For each
connection attempt, the downloader resolves exactly once, validates the full
CNAME chain and every A/AAAA result as global unicast, selects the first address
in canonical address-family/byte order, and connects directly to that sockaddr
without proxy use or a second resolution. `getpeername` must equal the selected
sockaddr, while SNI, RFC 6125 validation, and HTTP `Host` use the original
hostname. Each redirect starts a fresh bounded resolution/binding attempt.
CNAME/answer/peer mismatch, rebinding, connect to an unvalidated address, or
reuse of a prior hostname's address rejects. Long-lived IP identity and
accepting a different hostname merely because it shares an IP remain forbidden.
The negative canary changes the second DNS answer after validation; no second
lookup occurs and the attempted peer cannot be admitted.

The capture process receives only these fds:

```text
0 /dev/null
1 bounded log
2 bounded log
3 source-lock bytes
4 frozen CA bundle
5 downloader executable
6 output CAS root
7 capture receipt
8 Debian keyring
```

It receives no repository mount, source-root fd, `HOME`, proxy variable,
`.netrc`, SSH agent, credential helper, cloud metadata route, token, or secret.
The environment is exactly `LC_ALL=C`, `LANG=C`, `TZ=UTC`, `HOME=/nonexistent`,
`NO_PROXY=` and `SOURCE_DATE_EPOCH=1783987200`. Response bodies are streamed to
an unnamed temporary file with the exact expected size as the hard byte cap,
hashed, fsynced, and linked into `cas/sha256/<first-two>/<digest>` only after all
checks pass.

### 5.3 Archive limits

| Profile | Entries | Path bytes | One file | Expanded bytes |
| --- | ---: | ---: | ---: | ---: |
| `SMALL_SOURCE_V1` | 65536 | 240 | 536870912 | 8589934592 |
| `LARGE_SOURCE_V1` | 262144 | 240 | 2147483648 | 34359738368 |
| `LIVE_BOOTSTRAP_V1` | 524288 | 240 | 2147483648 | 68719476736 |
| `DEBIAN_CLOSURE_V1` | 2000000 | 240 | 2147483648 | 274877906944 |

GCC, Linux, QEMU, and every Rust source stage use `LARGE_SOURCE_V1`.
live-bootstrap and all recursive sources use `LIVE_BOOTSTRAP_V1`. Debian package
closure uses `DEBIAN_CLOSURE_V1`. All other archives use `SMALL_SOURCE_V1`.
Aggregate compressed input is capped at 68719476736 bytes. Device, FIFO, socket,
sparse, absolute, traversal, NUL, duplicate, and case-colliding paths reject.
Extraction is descriptor-relative. The extractor prevalidates the complete
member table, creates regular directories/files with `openat2` using
`RESOLVE_BENEATH|RESOLVE_NO_SYMLINKS|RESOLVE_NO_MAGICLINKS`, never reopens a
member by pathname, and rejects any member whose ancestor is or becomes a
symlink. Symlinks and hardlinks are created only after the regular-directory
closure is fsynced; symlink targets must be relative and remain in-root, while
hardlinks name an earlier regular-file identity by validated parent fd.
Duplicate raw paths, Unicode/case-fold collisions, duplicate hardlink identity,
rename/exchange races, symlink-then-child traversal, and any changed parent
stat identity reject. A second source-disjoint extractor must derive the same
type/mode/size/digest/inode-equivalence manifest before a tree is admitted.

### 5.4 Capture failure and rollback

Any TLS, redirect, DNS, size, signature, checksum, extraction, or fsync failure
publishes no CAS generation. A failed generation remains under a
`promotable:false` diagnostic name and is never an input to V1-000B. Retry
creates a new generation; it never edits an existing object.

The closed top-level source failure enum is:

```text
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
```

The receipt binds the code and bounded reason fields. It never embeds partial
artifact bytes or converts a failure into `AUDIT_BYTES_VERIFIED`.

## 6. V1-000H heterogeneous host qualification

V1-000H consumes the two independently captured CAS roots and produces the
only promotable execution-substrate pair. It is an offline qualification task;
the CI/control plane stages external evidence inputs before invocation and no
qualifier or descendant process receives a socket.

The fixed sites are:

- `HOST_I`: physical Intel N100 (`GenuineIntel`, family 6, model 190), at
  least 16 GiB physical RAM, no hypervisor CPUID bit, TPM 2.0 measured boot,
  IOMMU enabled;
- `HOST_A`: physical AMD Zen 4 (`AuthenticAMD`, family 25, model 97), no
  hypervisor CPUID bit, at least 16 GiB physical RAM, TPM 2.0 measured boot,
  IOMMU enabled.

If multiple inventory rows qualify, the task selects the lexicographically
smallest SHA-256 hardware-identity digest. Absence of either exact class is a
deterministic infrastructure failure, not a user decision and not permission
to substitute a VM or a second same-vendor host.

The two replicated V1-000A workers, one at each site, independently capture
every source from the original authority over their own resolver/TLS paths.
V1-000H only consumes their staged receipts and CAS roots. The two JCS capture
receipts and CAS Merkle roots must be byte-identical except the declared site,
DNS, TLS, time, and transport receipt fields. The source object bytes and
object paths must be identical. Cross-site transfer admits only immutable CAS
objects, recipe/source bundles, raw result trees, and signed receipts; no
executable produced by one compiler lineage may execute in the other lineage
or become a host substrate.

Both hosts boot independently built, TPM-measured Linux kernels and initramfs
harnesses. Their kernel image, config, build recipe, builder-root, boot PCRs,
initramfs, harness source, harness executable, syscall trace, and signer-chain
digests are unequal across sites and recorded. Neither builder root may be
seed A, seed B, a derivative of either, or share a compiler/tool digest with
the other site. `HOST_I` uses the independently reviewed
`BOOTSTRAP_LAUNCHER_ASM_V1`; `HOST_A` uses the separately implemented
`BOOTSTRAP_LAUNCHER_C_V1`. The two implementations share only the versioned
behavioral schema and negative corpus, not source, generated tables, parser
code, or executable bytes. External provisioners produce those measured-boot
inputs; V1-000H authenticates their technical trust-root chains and never uses
their signing credentials.

`heterogeneous-bootstrap-host-profile.v1` binds site ID, physical CPU identity,
microcode, memory topology, TPM EK identity, PCR quote over a CAS-root-derived
nonce, firmware, kernel and initramfs measurements, harness implementation and
builder ancestry, IOMMU state, network absence, storage identity, physical RAM,
swap/zram absence, overcommit sysctls, cgroup-v2 controller values, and clean
boot generation. Host identities, TPM EKs, CPU vendors, kernel builders,
harness builders, and harness implementations must all be distinct. A missing
field, shared ancestry, virtualized host, stale quote, or unverifiable kernel
image rejects.

The capsule target is independent of either build CPU: GCC/binutils/glibc and
native helpers use `-march=x86-64-v2 -mtune=generic`; Rust uses
`-Ctarget-cpu=x86-64-v2`; Go uses `GOAMD64=v2`. `-march=native`,
`-mtune=native`, runtime CPU dispatch in a byte producer, `/proc/cpuinfo`, CPU
sysfs, and undeclared configure probing are forbidden. Merely calling
`ARCH_SET_CPUID` before exec is rejected because Linux resets that setting on
exec. Raw executable-byte scanning is also rejected: seed-A GCC/glibc contains
XGETBV-class byte patterns and exact indirect reachability cannot be proved
without false positives.

Each physical site therefore executes cells inside a different, independently
implemented `TETRA_DETERMINISTIC_MACHINE_V1` software CPU. `HOST_I` uses exact
QEMU 11.0.2 TCG, never KVM, plus
`0001-bootstrap-deterministic-machine-v1.patch`. `HOST_A` uses Bochs 3.0
interpreter source archive size `5680930`, SHA-256
`cb6f542b51f35a2cc9206b2a980db5602b7cd1b7cf2e4ed4f116acd5507781aa`,
plus its source-disjoint patch of the same basename. The initial Bochs URL is
`https://downloads.sourceforge.net/project/bochs/bochs/3.0/bochs-3.0.tar.gz`.
KVM, Firecracker, hardware passthrough, and a common emulator core are rejected.
The VMM binaries are causal execution-substrate trust roots, not noncausal
diagnostics and not compiler-seed ancestors. V1-000H records their different
source, compiler, signer, host-kernel, patch, and provisioner ancestry.

Both VMMs expose the same closed guest machine: vendor `TetraV1CPU`,
x86-64-v2, one vCPU, 8 GiB RAM, no OSXSAVE/AVX, one read-only IDE source disk,
one fresh IDE output disk, serial console, fixed topology, and no RTC, HPET,
network, USB, audio, graphics, entropy, or hotplug device. They boot separately
built Linux 6.18.38 guest kernels and initramfs harnesses but independently
implement identical CPUID/HWCAP/XCR0 tables, logical TSC, and device bytes.
RDTSC/RDTSCP return a counter derived only from command/read ordinal;
RDRAND/RDSEED return deterministic failure with zero destination; XGETBV
returns the fixed non-AVX state. Unknown leaves, nondeterministic exits, host
feature passthrough, or unmanifested device access terminate the cell. Guest
clock/getrandom syscalls and random-device opens are denied and traced; the
guest kernel exposes no vDSO clock page. QEMU uses exact `-icount
shift=0,align=off,sleep=off`; Bochs advances its patched virtual clock only at
the same manifested input events.

Each host has at least 16 GiB physical RAM and boots with no swap device, no
zram device, `zswap.enabled=0`, `vm.overcommit_memory=2`,
`vm.overcommit_ratio=100`, and `vm.overcommit_kbytes=0`. The complete VMM,
harness, input/output page cache, and helper process set is in one cgroup v2
domain with `memory.max=12884901888`, `memory.high=11811160064`,
`memory.swap.max=0`, `memory.oom.group=1`, and `pids.max=64`. All build systems
use one job: Make/Ninja `-j1`, Cargo `-j1`, Go `-p=1`, and no hidden compiler
worker pool. `memory.events` fields `high`, `max`, `oom`, `oom_kill`, and
`oom_group_kill` must remain zero; guest OOM and allocation-fallback records
are forbidden. Page cache is charged to that cgroup, never dropped globally,
and cannot be hidden in a provisioner domain.

V1-000H runs four nonpromoting rehearsals before it may publish the host pair:
`HOST_I/QEMU/seed A`, `HOST_I/QEMU/seed B`, `HOST_A/Bochs/seed A`, and
`HOST_A/Bochs/seed B`. A fixture-only rate or RSS test is not qualification.
Each rehearsal starts from captured source/seed bytes, executes every real
command through the GCC-10.5.0 cut, and records total retired instructions,
guest peak RSS, VMM/cgroup `memory.peak`, page-cache charge, exit status, and
every memory event.

Each of those four results then independently executes
`GO_BOOTSTRAP_REHEARSAL_SUFFIX_V1`. From its own nonpromoting convergence tree
it advances the exact native-C suffix to GCC 16.1.0, binutils 2.46.1, and glibc
2.43, builds `GO14_MAINTAINED_BOOTSTRAP_20260507`, runs its selected dist tests
and hello fixture, then builds and tests Go 1.17.13. Exact commands are:

```text
env -i HOME=/nonexistent LANG=C LC_ALL=C TZ=UTC SOURCE_DATE_EPOCH=0 \
  GOOS=linux GOARCH=amd64 GOHOSTOS=linux GOHOSTARCH=amd64 GOAMD64=v2 \
  CGO_ENABLED=0 GOENV=off GOTOOLCHAIN=local GOEXPERIMENT= \
  GOROOT_FINAL=/opt/tetra/go14-bootstrap \
  CC=/opt/tetra/capsule/bin/gcc \
  /opt/tetra/capsule/bin/bash src/make.bash -v
/opt/tetra/go14-bootstrap/bin/go tool dist test -rebuild
/opt/tetra/go14-bootstrap/bin/go run /fixtures/go/hello.go
env -i <same closed environment> \
  GOROOT_BOOTSTRAP=/opt/tetra/go14-bootstrap \
  GOROOT_FINAL=/opt/tetra/go1.17.13 \
  /opt/tetra/capsule/bin/bash src/make.bash -v
/opt/tetra/go1.17.13/bin/go test std cmd
/opt/tetra/go1.17.13/bin/go run /fixtures/go/hello.go
```

`<same closed environment>` means the complete preceding explicit environment,
not an implementer-selected expansion. The frozen hello source digest is a
recipe field and stdout is exactly `hello, world\n`. GOROOT paths, extraction
roots, argv and fd maps are identical in all cells. Host Go, gccgo, a binary Go
archive, shared cache, cross-cell output or patch-on-failure is fatal. The
maintained-bootstrap and Go 1.17.13 trees compare as raw bytes across all four
cells. Historical Go objects are recorded only as noncausal deltas.

Every base-cut and suffix output tree is destroyed after receipt serialization
and cannot be a V1-000B input. Any suffix source/build/test/output/resource/
ancestry/equality failure returns `CAPSULE_GO_BOOTSTRAP_UNSUPPORTED`, publishes
no V1-000H success row, and leaves V1-000B unreachable. It never raises RAM,
enables swap, changes jobs, substitutes a host, moves the cut, falls back to
another toolchain, or asks the user.

Every configure answer that could vary by host is an explicit recipe value.
The qualification corpus proves the upstream `ARCH_SET_CPUID` exec reset, then
tests every instruction control, loader IFUNC before main, repeated snapshot,
and an Intel-versus-AMD specialization fixture under both VMMs. The two VMM
event streams must have identical canonical instruction-input transcripts;
same output bytes without equal transcripts are nonpromoting.

The base software-CPU convergence cut does not build LLVM, Rust, Go, Mesa,
QEMU, or product images. It converges the exact
`BOOTSTRAP_CONVERGENCE_CAPSULE_V1` cut: the
selected live-bootstrap manifest prefix through GCC 10.5.0, binutils 2.41,
complete musl sysroot, and every shell/make/autotools/parser/compression/Perl/
Python tool reachable at or before that manifest row. Seed A builds the same
source/recipe closure from its signed Debian root. The prefix is selected by
manifest row identity and digest, never by a hand-maintained prose file list.
The fixed Go suffix follows the completed cut and cannot widen or replace it.

Each convergence cell has a 45-day wall cap, `2^44` retired guest-instruction
cap, 8 GiB guest RAM, 64 GiB output cap, one vCPU, and build parallelism one.
Its Go suffix has a separate additive 45-day wall cap, `2^44` retired
guest-instruction cap, 64 GiB output cap, the same exact 8 GiB guest RAM, one
vCPU, build parallelism one and cgroup. The base cap is never consumed as
suffix credit or reduced by the suffix. At each physical site the two lineages
run sequentially; Intel and AMD sites may run concurrently. The resulting
V1-000H task wall cap is 180 days.
Completing the instruction budget inside the wall cap requires at least
4,525,000 retired guest instructions per second. V1-000H must demonstrate that
floor on the exact mixed integer, compiler, linker, archive, and block-I/O
qualification trace under both VMMs; the frozen cut itself does not change on
failure. A timeout or instruction overrun is not permission to use KVM, skip
Bochs, or move the cut.

The arithmetic is exact: `2^44 = 17592186044416` instructions,
`45*24*60*60 = 3888000` seconds, and
`4525000*3888000 = 17593200000000`. The latter exceeds the cap by exactly
`1013955584` instructions. Integer division yields quotient `3887775` and
remainder `4169416`; the required whole-second ceiling is `3887776`, leaving
224 whole seconds. The verifier recomputes those integer equalities; no decimal
display is authoritative. The qualification commands are exactly:

```text
tools/cmd/qualify-heterogeneous-bootstrap-hosts \
  --profile docs/release/v1_0/heterogeneous-bootstrap-host-profile-intel.json \
  --machine TETRA_DETERMINISTIC_MACHINE_V1 --backend qemu-tcg-11.0.2 \
  --seed seed-a --recipe docs/release/v1_0/native-bootstrap-recipe.v1.json \
  --instruction-cap 17592186044416 --minimum-rate 4525000 \
  --wall-seconds 3888000 --guest-bytes 8589934592 --jobs 1 \
  --nonpromoting --out \
  reports/v1_0/provenance/bootstrap-vmm-feasibility-qemu-seed-a.json
tools/cmd/qualify-heterogeneous-bootstrap-hosts \
  --profile docs/release/v1_0/heterogeneous-bootstrap-host-profile-amd.json \
  --machine TETRA_DETERMINISTIC_MACHINE_V1 --backend bochs-3.0 \
  --seed seed-a --recipe docs/release/v1_0/native-bootstrap-recipe.v1.json \
  --instruction-cap 17592186044416 --minimum-rate 4525000 \
  --wall-seconds 3888000 --guest-bytes 8589934592 --jobs 1 \
  --nonpromoting --out \
  reports/v1_0/provenance/bootstrap-vmm-feasibility-bochs-seed-a.json
tools/cmd/qualify-heterogeneous-bootstrap-hosts \
  --profile docs/release/v1_0/heterogeneous-bootstrap-host-profile-intel.json \
  --machine TETRA_DETERMINISTIC_MACHINE_V1 --backend qemu-tcg-11.0.2 \
  --seed seed-b --recipe docs/release/v1_0/native-bootstrap-recipe.v1.json \
  --instruction-cap 17592186044416 --minimum-rate 4525000 \
  --wall-seconds 3888000 --guest-bytes 8589934592 --jobs 1 \
  --nonpromoting --out \
  reports/v1_0/provenance/bootstrap-vmm-feasibility-qemu-seed-b.json
tools/cmd/qualify-heterogeneous-bootstrap-hosts \
  --profile docs/release/v1_0/heterogeneous-bootstrap-host-profile-amd.json \
  --machine TETRA_DETERMINISTIC_MACHINE_V1 --backend bochs-3.0 \
  --seed seed-b --recipe docs/release/v1_0/native-bootstrap-recipe.v1.json \
  --instruction-cap 17592186044416 --minimum-rate 4525000 \
  --wall-seconds 3888000 --guest-bytes 8589934592 --jobs 1 \
  --nonpromoting --out \
  reports/v1_0/provenance/bootstrap-vmm-feasibility-bochs-seed-b.json
```

The JCS recipe fixes command order and per-command maximum instructions. Each
receipt records backend/source/patch/compiler/kernel/profile digests, exact
instruction count, monotonic host nanoseconds, integer rate
`floor(instructions*1000000000/nanoseconds)`, peak guest RSS, cgroup
`memory.peak`, every memory event, transcript root, nonpromoting-tree digest,
and exit status. Rate below 4,525,000, a count above `2^44`, an incomplete
GCC-10.5.0 cut, any nonzero memory event, retained output, or disagreement
between independently decoded event streams rejects V1-000H.

Checkpoints are content-addressed full-machine snapshots taken only at declared
command boundaries; resume must replay the preceding and following event
roots. Snapshot mismatch or emulator-specific output invalidates all cells.

V1-000B phase C executes `(seed A, HOST_I/QEMU)`, `(seed B, HOST_I/QEMU)`,
`(seed A, HOST_A/Bochs)`, and `(seed B, HOST_A/Bochs)`. Each cell runs twice
under different backing paths, so promotion first compares eight complete
convergence-capsule trees. All within-cell, same-seed cross-VMM, same-VMM
cross-seed, and global raw-byte comparisons must pass.

Only after phase-C global equality and an independent acquisition check may
phase P expose the converged bytes. It preserves two lineage-labelled immutable
roots with distinct receipts but byte-identical contents. Each root builds the
complete final native capsule directly under both measured physical harnesses,
twice from different backing paths. Phase P therefore compares another eight
complete product-capsule trees: two lineage receipts by two CPU vendors by two
runs. Each physical run has one build job, a seven-day wall cap, the same
12-GiB cgroup memory envelope, a 128-GiB output cap, and no network. Phase C
and phase P together compare sixteen trees.

The cut cannot hide a post-convergence compiler or environment divergence.
Each physical run rebuilds GCC 16.1.0 through stage 3, requires stage-2/stage-3
raw equality, rebuilds the full Rust and Go chains, records every input/read/
exec/syscall/output Merkle edge, and must equal the other lineage label, CPU
vendor, and backing-root run byte for byte. Direct CPUID/RDTSC or other
unmediated host influence can only promote if all eight physical outputs and
their declared traces remain equal. A source-correlated payload that
deliberately emits the same bytes everywhere remains a stated source-origin
residual; neither a full Bochs product build nor another common emulator would
eliminate it.

Same-host-only, diagonal-only, phase-C-only, or phase-P-only results are
nonpromoting diagnostics.

## 7. V1-000B capsule build

### 7.1 Host-side assembly

`tools/cmd/build-native-bootstrap-capsule` is the only build-plan producer. It
emits the canonical tokenized cell bundle but does not execute inside a
qualified cell. Each site's independently implemented measured harness opens
inputs by manifest row and invokes executables with argv arrays. Neither uses
`sh -c`, `eval`, a login shell, `PATH` lookup, or upstream
`download-distfiles.sh`/`rootfs.py` network code. Source-built `kaem`, Bash, and
other interpreters inside the stage0 computation remain named causal tools;
their script bytes and argv are Merkle nodes.

For seed B, the orchestrator materializes the exact stage0-posix source tree
from CAS into a new empty lineage-B root and verifies every regular-file,
symlink, mode, size, and digest before execution. It then enters a new mount,
PID, IPC, UTS, cgroup, and no-network namespace, mounts sources read-only where
the recipe does not write, mounts declared build/output tmpfs roots, clears the
environment to section 7.2, installs the no-socket seccomp policy, and directly
invokes:

```text
execveat(kaem_fd, "",
  ["./bootstrap-seeds/POSIX/AMD64/kaem-optional-seed",
   "./AMD64/mescc-tools-seed-kaem.kaem"],
  exact_environment, AT_EMPTY_PATH)
```

`kaem_fd` is the exact 618-byte sealed read-only seed. The first script invokes
the exact 229-byte `hex0-seed`, rebuilds hex0, and continues through the frozen
stage0-posix/live-bootstrap manifest. Phase C stops only at the exact
GCC-10.5.0 manifest-row boundary and emits GCC 10.5.0, binutils 2.41, the
complete musl sysroot, and every reachable prerequisite output. The later
GCC-15.2.0 row is captured source provenance but is not executed in either
software CPU. Phase P starts from the byte-converged GCC-10.5.0 capsule and
builds final GCC 16.1.0 directly on both measured physical hosts.

Each minimal host harness is a distinct `HOST_EXECUTION_SUBSTRATE` residual,
not a compiler lineage. Its source digest, executable digest, syscall trace,
mount table, fd table, CPUID leaf/value set, microcode revision, kernel
build-id, kernel image measurement, and boot identity are committed. Before
`execveat` it may only create namespaces, mount already verified CAS bytes,
create empty declared roots, normalize fds, apply limits/seccomp, and verify
manifests. The trace must prove it never writes, renames, links, mmaps
executable, or supplies a byte in any compiler output namespace. Failure to
obtain an unambiguous kernel image measurement rejects the run. No seed-A
executable, compiler, interpreter, QEMU, filesystem output, or success verdict
has an edge into either lineage-B causal DAG.

The 512-byte builder/QEMU seed-reproduction run is executed only after the
causal lineage-B receipt has closed. It is nonpromoting differential evidence;
its namespace and outputs are disjoint and deleted after the comparison receipt
is written. A matching differential never repairs or authorizes a failed
causal lineage.

### 7.2 Common deterministic environment

Each of the four phase-C seed/VMM cells and four phase-P lineage/physical-host
cells runs twice in different backing paths, mounted at the same virtual paths
`/src`, `/build`, `/tools`, and `/out`. The environment is exactly:

```text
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
```

umask is 022. The wrapper adds
`-ffile-prefix-map=/build=/usr/src/tetra`,
`-fdebug-prefix-map=/build=/usr/src/tetra`,
`-fmacro-prefix-map=/build=/usr/src/tetra`. Archive members are lexical,
uid/gid are zero, owner names are empty, mtimes equal `SOURCE_DATE_EPOCH`, and
no timestamp, random seed, hostname, machine-id, CPU-count, or locale read is
permitted.

GNU binutils 2.46.1 has no `--build-id=sha256` style. Intermediate,
noninstalled links therefore use `--build-id=none`. Every installed ELF uses
this exact two-pass `TETRA_ELF_BUILD_ID_SHA256_V1` procedure:

1. link with supported option `--build-id=0x` followed by exactly 64 zero hex
   digits;
2. require exactly one `.note.gnu.build-id`, GNU owner, SHA-256-sized 32-byte
   descriptor, and record its unique file offset;
3. compute SHA-256 over ASCII domain `TETRA_ELF_BUILD_ID_SHA256_V1\0` followed
   by the complete first-pass ELF with only those 32 descriptor bytes zero;
4. relink the identical objects, archives, linker script, environment, and
   ordered argv, changing only the build-id literal to `--build-id=0x<64hex>`;
5. require byte equality between both ELFs everywhere except that descriptor;
6. zero the final descriptor, recompute the domain-separated SHA-256, and
   require equality with the embedded descriptor.

Both response files, both ELFs, the descriptor offset, and the comparison are
Merkle nodes. Unsupported styles, another build-id note, a descriptor that
changes any other byte, or a self-zero recomputation mismatch rejects.

### 7.3 Frozen native recipe

`native-bootstrap-recipe.v1.json` uses tokenized argv arrays. Token expansion is
limited to declared CAS, build, tools, sysroot, and output roots. Unknown token
or shell metacharacter in an argv element rejects.

The fixed high-level order is:

1. install Linux 6.18.38 headers into the empty sysroot;
2. build GMP 6.3.0, MPFR 4.2.2, MPC 1.3.1, and isl 0.27 as static libraries;
3. build binutils 2.46.1 with NLS, gold, gdb, and gprofng disabled and
   deterministic archives enabled;
4. configure GCC 16.1.0 for `x86_64-tetra-linux-gnu`, languages `c,c++`, POSIX
   threads, shared and static runtimes, system zlib, and full bootstrap;
5. run `bootstrap-lean`; require GCC's stage comparison, then compare the
   normalized stage-2 and stage-3 object/install manifests byte-for-byte;
6. build glibc 2.43 from the normalized commit with prefix `/usr`, headers from
   the selected sysroot, `--enable-kernel=6.18.0`, NLS/profile/nscd disabled;
7. rebuild binutils and GCC against that final glibc sysroot and repeat step 5;
8. build zlib, libffi, PCRE2, Python 3.14.6, Meson 1.11.2, CMake 4.3.4, Ninja
   1.13.2, and GLib 2.88.2 from their source rows;
9. build QEMU 11.0.2 for `x86_64-softmmu` only, TCG only, headless, no network
   backends, no user-mode emulation, no tools/docs/guest-agent/VNC/SDL/GTK/OpenGL,
   no downloaded subprojects, and `pixman=disabled`;
10. execute the Rust recipe in section 8 and Go recipe in section 9;
11. install only manifest-listed executables, libraries, headers, pkg-config
    files, and licenses into the read-only capsule tree.

Configure scripts are always invoked by the exact capsule Bash path as
`[bash, script, args...]`; Python and Meson likewise use exact capsule members.
No shebang or `PATH` resolution is authoritative. The machine recipe contains
the complete argv arrays and every compiler/linker flag; this section does not
authorize additional flags.

### 7.4 Merkle build DAG

The receipt has typed nodes `SEED`, `SOURCE`, `PATCH`, `RECIPE`, `ENV`, `TOOL`,
`FILE_READ`, `COMMAND`, `OBJECT`, `ARCHIVE_MEMBER`, `LINK_MAP`, `OUTPUT`, and
`TEST`. Every edge is `READS`, `EXECUTES`, `GENERATES`, `SELECTS`, `LINKS`, or
`VERIFIES`. Node identity is the JCS hash of type, byte digest, size, mode,
canonical virtual path, and type-specific fields.

The independent verifier starts from both distinct seed nodes in both phase-C
host receipts, crosses one explicit `CONVERGES_TO` cut only after all eight
convergence trees are equal, then reconstructs each lineage-labelled phase-P
root through all eight final product trees. It requires:

- two unequal compiler-seed digests and no compiler-ancestry edge between the
  lineages before the phase-C convergence cut;
- two distinct CPU/kernel/harness nodes typed `HOST_EXECUTION_SUBSTRATE`, each
  fully committed as residual trust, with disjoint ancestry and zero seed-A
  executable or QEMU edge into either lineage-B cell before convergence;
- every source, patch, environment, executable, response file, archive member,
  and link-map row to be both declared and used;
- no read, exec, mmap-exec, or output outside the graph;
- no clock, random, hostname, machine-id, network, or undeclared proc/sys read;
- no product-lane output, executable, object, cache, success bit, or partial
  result transferred between phase-P cells before the final comparison;
- stage-2/stage-3 equality on normalized raw bytes, not package metadata; and
- equality across both lineage labels, both physical hosts, and both runs for
  every installed raw file, manifest, and link map.

An unused declared input is as fatal as an undeclared used input. Package names,
ELF notes, or normalized metadata cannot stand in for byte equality.

## 8. Causal Rust recipe

All eight physical phase-P builds, preserving both lineage-labelled converged
roots, execute the following independently:

1. build `mrustc` and `minicargo` with GCC 16.1.0, `PARLEVEL=1`, no ccache,
   the exact upstream 1.90 patch/override, and no ambient LLVM or Rust tool;
2. build Rust 1.90.0 libstd, rustc, and cargo from its vendored source;
3. run all `mrustc` local tests and Rust run-pass tests except exact rows in the
   frozen disabled-test allowlist; derive and record selected/skipped counts;
4. build Rust 1.91.1 with the source-built 1.90 compiler/cargo, full bootstrap,
   vendored sources, source LLVM, and stages 1, 2, and 3;
5. require raw stage-2/stage-3 equality and compare the canonical 1.91.1 tree
   to the official-binary-built reference tree as noncausal differential proof;
6. repeat source-only full bootstrap for 1.92.0, 1.93.1, 1.94.1, 1.95.0,
   1.96.0, beta commit `0417c258`, and final nightly commit `af3d9558`;
7. at each transition require the source tree's `src/stage0` predecessor family
   to match the preceding source-built compiler; patch releases may satisfy the
   same minor predecessor but a different minor may not;
8. for final nightly, rebuild `std` and compiler-builtins with `panic=abort` for
   the Actor target, then require stage-2/stage-3 and cross-lineage equality.

The three repository patches have fixed ownership and semantics:

- `0001-hermetic-vendor-only.patch` makes any dist, cargo, git, or LLVM download
  path a fatal error and accepts only source-tar vendor rows;
- `0002-reproducible-bootstrap-paths.patch` fixes metadata, remaps all build/source
  paths, sorts archive/object iteration, and removes wall-clock/hostname inputs;
- `0003-causal-stage0-only.patch` removes binary-stage0 acquisition and requires the
  exact source-built compiler/cargo fds supplied by the recipe.

No other Rust patch is allowed. Any causal DAG edge from the official nightly
binary reference, Debian `rustc`, rustup, a host cargo cache, or a newer stable
compiler is `RUST_CAUSAL_BINARY_SEED`. The signed Debian Rust 1.95 package is not
part of this architecture.

## 9. Causal Go recipe

Each of the eight physical phase-P builds builds
`GO14_MAINTAINED_BOOTSTRAP_20260507` with its final C compiler using
`make.bash`, then:

```text
Go maintained bootstrap 20260507 -> Go 1.17.13 -> Go 1.20.14 -> Go 1.22.12
-> Go 1.24.6 -> Go 1.26.5
```

For every step `GOROOT_BOOTSTRAP` is the preceding read-only tree;
`CGO_ENABLED=0`, `GOENV=off`, `GOTOOLCHAIN=local`, `GOOS=linux`,
`GOARCH=amd64`, and `GOEXPERIMENT=` are exact. The source is extracted fresh,
the bootstrap tree is not mutated, and `src/make.bash -v` is invoked by the
exact capsule Bash. The Go version rule is validated from each source tree;
skipping a required intermediate or using the published Go binary is fatal.
Pristine Go 1.4.3 and the 2017 bootstrap snapshot may be read only by the
typed differential step after causal outputs are sealed. A Merkle `EXECUTES`,
`GENERATES`, `READS_AS_TOOL`, cache, environment or success-decision edge from
either historical object is `GO_NONCAUSAL_BOUNDARY_VIOLATION`.
The final Go tree must compare across both lineage labels, both physical hosts,
and both backing-root runs as raw bytes.

## 10. Capsule ABI and five product lanes

`toolchain-lock.v2.json` contains exactly these rows in this byte order:

```text
GO_RELEASE_TOOLS
TETRA_NATIVE
LINUX_TRACE_KERNEL_NATIVE
SURFACE_HOST_NATIVE
ACTOR_BROKER_NATIVE
```

Every row has `lane_kind`, `capsule_generation`, `capsule_members`,
`product_materializers`, `direct_consumers`, `byte_producer`, `source_inputs`,
`semantic_inputs`, `argv`, `environment`, `network_policy`, `outputs`,
`relink_contract`, and `invalidation_descendants`. The validator derives direct
consumers from exact path and command edges and compares them to the lock.

- `GO_RELEASE_TOOLS` uses the source-built Go 1.26.5 members.
- `TETRA_NATIVE` uses the repository-native emitter/linker/ELF writer; GCC,
  GNU as, and GNU ld are parsers or Host helpers, never Tetra byte producers.
- `LINUX_TRACE_KERNEL_NATIVE` is materialized only by V1-041T. V1-041V consumes
  `reports/v1_0/security/bzImage-tetra-trace-v1` and
  `reports/v1_0/security/trace-isolation-initramfs.v1.cpio`. Its diagnostic
  replay uses only capsule-built QEMU 11.0.2 with machine
  `pc-q35-11.0,accel=tcg,usb=off,vmport=off,dump-guest-core=off`, CPU
  `max,cet-ss=on,cet-ibt=off`, `-m 2048`, `-smp 1`, `-nodefaults`,
  `-no-user-config`, `-nographic`, `-monitor none`, `-serial stdio`,
  `-no-reboot`, `-no-shutdown`, and `-nic none`. Firmware is the exact
  `bios-256k.bin` built from `roms/seabios/` inside the pinned QEMU source tar;
  its source-tree and binary digests are lock rows. The kernel command line is
  exactly `console=ttyS0,115200n8 earlycon=uart,io,0x3f8,115200n8 panic=-1
  oops=panic nokaslr init=/init tetra.trace_fixture=v1`. Any ambient firmware,
  QEMU package member, alternate accelerator, device, machine, CPU, kernel,
  initramfs, or argv rejects. This replay is diagnostic and cannot satisfy
  V1-084H hardware evidence.
- `SURFACE_HOST_NATIVE` is materialized only by V1-050 and consumes the private
  glibc, source-built Wayland/Vulkan loader/Mesa 26.1.4 ANV/libdrm 2.4.134,
  explicit driver-thread factory, manifest namespace, memory-safe
  `SurfaceDrmBrokerV1`, broker channel, broker-owned real render fd, and
  `A11-LT1-N100-CAP-v3` object rows. The lock row binds both image closures.
- `ACTOR_BROKER_NATIVE` is first rehearsed by V1-069C and finalized by V1-074;
  it consumes only the source-built nightly Rust tree. V1-000 is an explicit
  eighth hard predecessor of V1-069C. The generic scheduling path
  `V1-000 -> V1-001 -> V1-003 -> V1-100` exists, but it carries no exact
  capsule-member, acquisition-receipt or invalidation authority and cannot
  stand in for the direct capsule-consumer edge.

Exact lock/schema/CAS inputs are mandatory in V1-041T, V1-041V, V1-050,
V1-069C, V1-074, V1-079, V1-080, V1-084H, V1-100, V1-103, V1-104, and V1-120.
V1-074 additionally names the exact V1-069C builder and producer validator
paths; a recursive `tools` directory edge is insufficient.

## 11. HostObjectClosureManifestV1

The runtime manifest is little-endian binary bytes on sealed fd 6. The Host
executable is sealed fd 5. The Host's literal `PT_INTERP` is
`/proc/self/fd/64`, and row 0 is the RTLD object on fd 64. Object rows occupy
fds 64 through 191. There are 5 through 128 rows, each 256 bytes, following one
256-byte header. Total size is therefore 1536 through 33024 bytes.

### 11.1 Header layout

| Offset | Size | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `THOCMV1\0` |
| 8 | 2 | version `1` |
| 10 | 2 | header size `256` |
| 12 | 2 | row size `256` |
| 14 | 2 | flags `0` |
| 16 | 4 | total byte size |
| 20 | 2 | row count, 5 through 128 |
| 22 | 2 | Host root count, 1 through 16 |
| 24 | 4 | manifest fd, exactly 6 |
| 28 | 4 | first object fd, exactly 64 |
| 32 | 32 | contextual self SHA-256, computed with this field zero |
| 64 | 8 | generation, exactly 1 |
| 72 | 8 | Host sealed-memfd size |
| 80 | 32 | Host SHA-256 |
| 112 | 4 | Host `st_dev` major |
| 116 | 4 | Host `st_dev` minor |
| 120 | 8 | Host `st_ino` |
| 128 | 8 | Host `statx_mnt_id` |
| 136 | 4 | Host mode, exactly regular 0555 |
| 140 | 4 | Host required seals |
| 144 | 2 | Vulkan-loader row index |
| 146 | 2 | Vulkan-ICD row index |
| 148 | 2 | RTLD row index, exactly 0 |
| 150 | 2 | reserved, zero |
| 152 | 32 | sixteen Host root row indices, unused `0xffff` |
| 184 | 4 | dependency edge count |
| 188 | 4 | reserved, zero |
| 192 | 32 | toolchain-lock-v2 SHA-256 |
| 224 | 32 | A11 environment-profile SHA-256 |

Required seals are `F_SEAL_SEAL|F_SEAL_SHRINK|F_SEAL_GROW|F_SEAL_WRITE|F_SEAL_EXEC`.
The launcher creates writable memfds, copies admitted bytes, applies all seals,
reopens them read-only through `/proc/self/fd` before final Landlock/seccomp
sealing, normalizes fds, and closes every writable description before exec.

The contextual self digest is SHA-256 over domain
`TETRA_HOST_OBJECT_CLOSURE_MANIFEST_V1\0`, the complete manifest with bytes
32..63 zero, and the 32-byte SHA-256 of the exact env-vector bytes. The env
vector, in this order, is `LC_ALL=C\0LANG=C\0TZ=UTC\0`; its SHA-256 is
`6692f19faf8d2639fdcb04962fc904ea1ab30d55e474f2f3de8540be935ae44c`.
No other environment row exists. In particular `HOME`, `PATH`, `XDG_*`,
`WAYLAND_*`, `DISPLAY`, `DBUS_*`, `LD_*`, `GLIBC_TUNABLES`, Mesa/Intel/Vulkan
debug/cache variables, proxy variables, and locale-directory variables reject.
Discovery and socket bytes arrive only through authenticated fd 3 adoption.

### 11.2 Row layout

| Offset | Size | Field |
| ---: | ---: | --- |
| 0 | 2 | role enum |
| 2 | 2 | flags |
| 4 | 4 | fd, exactly `64 + row_index` |
| 8 | 4 | load order, exactly `row_index` |
| 12 | 2 | dependency count, 0 through 32 |
| 14 | 2 | SONAME byte length, 1 through 95 |
| 16 | 8 | exact file size |
| 24 | 4 | `st_dev` major |
| 28 | 4 | `st_dev` minor |
| 32 | 8 | `st_ino` |
| 40 | 8 | `statx_mnt_id` |
| 48 | 4 | mode, exactly regular 0555 |
| 52 | 4 | required seals |
| 56 | 2 | ELF type, exactly `ET_DYN` |
| 58 | 2 | ELF machine, exactly `EM_X86_64` |
| 60 | 1 | ELF class, exactly 2 |
| 61 | 1 | ELF data, exactly 1 |
| 62 | 2 | GNU property mask, exactly 2 |
| 64 | 32 | object SHA-256 |
| 96 | 96 | SONAME bytes followed by zero padding |
| 192 | 64 | thirty-two little-endian dependency indices; unused `0xffff` |

Roles are `RTLD=0`, `GLIBC_LIBC=1`, `WAYLAND_CLIENT=2`,
`VULKAN_LOADER=3`, `VULKAN_ICD=4`, `HOST_DEPENDENCY=5`, and
`DRIVER_DEPENDENCY=6`. Exactly one row exists for roles 0 through 4. SONAMEs,
fds, digests, and stat identities are unique. Every dependency index is less
than the referencing row index; cycles, forward edges, duplicates, and graph
edges not equal to parsed `DT_NEEDED` reject.

The role ABI is vendor-neutral. The current promotable A11 profile binds the
`VULKAN_ICD` row to the exact Intel ICD digest, PCI device identity, driver
build, and N100 calibration evidence. An AMD or NVIDIA ICD is structurally a
valid role value but cannot satisfy that Intel-bound A11 profile. A future
capability profile may bind another vendor without changing this manifest ABI.

### 11.3 Descriptor lifecycle

The launcher uses separate open file descriptions for every surviving fd.
Immediately before
`execveat(5, "", argv, envp, AT_EMPTY_PATH)`, the descriptor table is exactly
the initial-exec table in `surface_host_capability_bootstrap_v1.md`: fds 0, 1,
2, 3, 5, 6, and 64 through `63 + row_count`. For fd 5, fd 6, and every object
fd, `F_GETFD & FD_CLOEXEC` is zero, `F_GETFL & O_ACCMODE` is `O_RDONLY`, the
exact size/stat/digest matches the manifest, and all required seals are set.
Every writable description, duplicate, unexpected fd, and unused fd in
64..191 is closed. The launcher re-enumerates `/proc/self/fd` and authenticates
each surviving target. A minimal private procfs remains mounted because the
kernel must resolve the literal `/proc/self/fd/64` `PT_INTERP` during that same
exec. Before exec, the launcher applies `no_new_privs` and phase-1 seccomp. It
denies `open`, `openat`, `openat2`, `creat`, `readlink`, `readlinkat`,
`name_to_handle_at`, `mount`, `umount2`, `move_mount`, `open_tree`, `fsopen`,
`fsmount`, and `fspick`; permits the one IP/argument-bound launcher
`execveat(5,"",...,AT_EMPTY_PATH)`; and permits Landlock setup only from the
manifested raw-RTLD bootstrap instruction range. No Landlock restriction is
applied before exec because its execute check could block the kernel's
interpreter open. The launcher performs `execveat` without another allocation
or fd operation.

After the kernel maps row 0, patched RTLD authenticates row 0 and the complete
closure. It then installs Landlock layer `F1`. `F1` handles every filesystem
access right supported by Linux 6.18.38 except
`LANDLOCK_ACCESS_FS_RESOLVE_UNIX`, adds no allow rule, calls
`landlock_restrict_self`, and proves an `EACCES` negative for every handled
right. Excluding `RESOLVE_UNIX` is deliberate: Linux Landlock ABI 9 mediates
pathname AF_UNIX connection with that right, and handling it here would make
the two required Host connections impossible.

RTLD next stacks phase-2 seccomp. It denies every path-open/readlink/mount
operation and every unmanifested Landlock or connect call. Before H3, it allows
only the two exact fd/IP/sockaddr-bound `connect` calls, the two exact
`SO_PEERPIDFD` acquisitions, the exact `PIDFD_GET_INFO`/liveness/close sites,
and the no-rule `F2` Landlock create/restrict sites described below. It allows
no `landlock_add_rule` site. After peer authentication, raw Host installs `F2`,
which handles only `LANDLOCK_ACCESS_FS_RESOLVE_UNIX` and has no allow rule,
then installs TSYNC H3. H3 denies all Landlock and connect operations before
deferred initialization or user work. RTLD and Host can use existing-fd
`fstat`, `pread`, and `mmap`, but cannot open or inspect `/proc/self/fd/*`,
relax either Landlock layer, or execute another image.

RTLD retains fd 3 for the trace/capability handshake. After authenticating and
mapping the complete object graph, applying relocations, and proving the final
link-map graph, it copies the authenticated manifest fields into private
read-only loader memory, then closes fd 5, fd 6, and every fd 64 through
`63 + row_count`. Before transfer to the Host entrypoint, the exact open table
is therefore fds 0, 1, 2, and 3; no closure fd or duplicate remains. The private
Vulkan entrypoint can return only an already mapped link-map row from that
authenticated in-memory table. It never reopens or remaps an object.

### 11.4 Loader algorithm

The kernel maps the literal `PT_INTERP` fd 64 before RTLD runs. After the
call-free SHSTK patch locks CET, glibc patch
`0002-surface-fd-namespace.patch` parses fd 6 and authenticates fd 5 and every
row. It authenticates the already-mapped RTLD's `AT_BASE`, program headers,
mapping extents, stat identity, seals, and digest against row 0 and fd 64. It
must not remap row 0. It maps only rows 1 through `row_count - 1` in index order
and resolves `DT_NEEDED` only through the row indices. It disables `LD_*`,
`GLIBC_TUNABLES`, audit, preload, cache, default directories, RPATH, RUNPATH,
and name lookup before any Host code runs. The final link-map graph must equal
the manifest graph exactly.

The source-pinned Vulkan-loader patch `0001-tetra-fd-icd.patch` disables ICD JSON,
environment, registry, and filesystem enumeration. It calls the private,
versioned glibc entry `__tetra_dlopen_manifest_row_v1` with the exact
`VULKAN_ICD` row and resolves only
`vk_icdNegotiateLoaderICDInterfaceVersion` and `vk_icdGetInstanceProcAddr`.
Those symbol names are constants in the patched loader, never caller input.

### 11.5 Early-code, constructor, and thread policy

Normal ELF initialization must not run before capability adoption. Host,
Wayland, Vulkan-loader, Mesa/ANV, libdrm, and every non-glibc dependency reject
`DT_INIT`, nonzero `DT_INIT_ARRAYSZ`, `.init`/`.init_array` code, audit hooks,
`STT_GNU_IFUNC`, and `R_X86_64_IRELATIVE`. Their source patches expose explicit
idempotence-forbidden initialization functions instead.

Pinned RTLD/libc may contain only rows in `GlibcEarlyResolverManifestV1`, at
most 64 exact symbol/range/digest rows. Two source-disjoint ELF/CFG producers
must prove every admitted IFUNC resolver and the call-free RTLD prefix performs
no syscall, path access, allocation, lock, TLS access, writable-global access,
constructor call, audit callback, or function-pointer escape. Any unmanifested
IFUNC/IRELATIVE row rejects. RTLD relocates under that manifest but suppresses
normal init dispatch and transfers to `tetra_host_bootstrap_entry_v1`.

That raw Host entry authenticates fd 3, adopts the seven capabilities including
the nonblocking `SOCK_SEQPACKET` DRM-broker channel at fd 196, installs H1/H2, and
activates `HostThreadFactoryV1`. It creates the eight threads below as raw
manifest trampolines. Each trampoline acknowledges bootstrap READY and waits
on its immutable start gate; it cannot enter glibc, Wayland, Vulkan, Mesa, or
libdrm before H3.

Raw Host then performs and authenticates the two exact AF_UNIX connections,
closes both temporary peer pidfds, installs Landlock `F2`, and installs TSYNC
H3. Only after all of those steps does it call the private
`__tetra_run_deferred_init_v1` exactly once in order: glibc post-init, Wayland
client init and authenticated protocol handshake, Vulkan-loader init, then
ANV/libdrm broker-RPC init. The driver receives only channel fd 196, the joint
broker/device receipt, and compiled `SurfaceDrmBrokerOperationCatalogV1`.
Successful initialization
release-opens the eight start gates in row order. A constructor, peer, policy,
or init failure is terminal; no later row or start gate runs.

The thread factory creates exactly eight joinable auxiliary threads before H3:
row 1 `SURFACE_REACTOR`; rows 2..5 `MESA_SHADER_COMPILE`; row 6
`ANV_QUEUE_SUBMIT`; row 7 `ANV_WSI_PRESENT`; row 8 `ANV_SYNC_WAIT`. Rows 9..63
are `RESERVED_DISABLED` and are never cloned. The clone-plan header contains an
exact active-row bitmap `0x00000000000000ff`. H0, H1, and H2 allow only the
eight complete active tuples. A disabled row or any tuple mutation reaches
`KILL_PROCESS`; H3 returns `EPERM` only for the same eight exact tuples and
kills every other clone path. Preserving the 63-row ABI does not preserve 55
unused capabilities.

Every active row uses its immutable clone-plan stack, TLS, TID cells, role,
entry IP, and generation through private glibc entry
`__tetra_pthread_create_manifest_row_v1`. Selected objects contain no raw
`pthread_create`, `clone`, `clone3`, detached-thread, autonomous util-queue, or
post-H3 creation path. After all eight bootstrap READY acknowledgements, H3
makes the factory terminal. Shutdown joins rows 8..1 in reverse order before
closure; timeout, detach, cancellation, missing acknowledgement, or an
unjoined driver thread is fatal.

### 11.6 Peer identity and terminal filesystem confinement

The sealed fd-192 capability object contains exactly two
`SurfacePeerLaunchReceiptV1` records in role order `WAYLAND=1`, `AT_SPI=2`.
Each record is 512 little-endian bytes:

| Offset | Size | Field |
| ---: | ---: | --- |
| 0 | 16 | magic `TETPEERLAUNCHV1` |
| 16 | 4 | record bytes, 512 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | closed role, 1 or 2 |
| 28 | 4 | flags, exactly 63 |
| 32 | 32 | Host-attempt binding |
| 64 | 32 | peer executable SHA-256 |
| 96 | 32 | complete peer image-closure digest |
| 128 | 32 | peer supervisor image digest |
| 160 | 32 | inherited no-reexec seccomp digest |
| 192 | 32 | exact initial-exec tuple digest |
| 224 | 32 | executable open-file identity and seal digest |
| 256 | 32 | pid/user/mount namespace digest |
| 288 | 32 | nondelegated cgroup control-seal digest |
| 320 | 32 | socket-discovery row digest |
| 352 | 32 | Linux image/config digest |
| 384 | 32 | source-lock and peer-build Merkle root |
| 416 | 32 | self SHA-256, zero while hashing |
| 448 | 4 | peer pid |
| 452 | 4 | peer tgid, equal to pid |
| 456 | 4 | peer ppid |
| 460 | 4 | peer uid |
| 464 | 4 | peer gid |
| 468 | 4 | required `pidfd_info.mask`, exactly 7 |
| 472 | 8 | peer cgroup ID |
| 480 | 8 | peer generation, exactly 1 |
| 488 | 8 | control-seal generation, exactly 1 |
| 496 | 16 | required zero |

Flags are `SOURCE_BOUND=1`, `CLOSURE_BOUND=2`, `ONE_EXEC=4`,
`NO_REEXEC=8`, `NONDELEGATED_CGROUP=16`, and `SEALED_RECEIPT=32`. The peer
child inherits a filter that permits one argument/IP/fd-bound initial
`execveat` from its launch stub and kills every other `execve` or `execveat`.
The initial exec replaces that sole callsite, so the peer executable cannot
re-exec. The supervisor has no cgroup delegation and seals its launch-control
generation before publishing the receipt. Host therefore transitively attests
peer executable bytes through the immutable receipt; it does not claim to
rehash `/proc/<pid>/exe` after filesystem denial.

Raw Host connects fd 194 and fd 195 in that order. It then calls
`getsockopt(SOL_SOCKET, SO_PEERPIDFD)` at the two exact H2 sites without
closing the first result. With no other fd-producing operation, the results
must be fd 4 then fd 5. These are the only two pre-READY rows with role
`PEER_PIDFD_VERIFY=12`, live cap two and byte cap zero. A third acquisition or
another result fd kills the process.

For each pidfd, Host zeroes the 80-byte Linux 6.18.38 `pidfd_info`, sets input
mask `PIDFD_INFO_PID|PIDFD_INFO_CREDS|PIDFD_INFO_CGROUPID` (`7`), and invokes
the exact `PIDFD_GET_INFO` request from its manifested H2 IP. Output mask must
equal 7; pid/tgid, ppid, every real/effective/saved/fs uid and gid, and cgroup
ID must equal the sealed peer receipt and A11 profile. `poll(pidfd, POLLIN, 0)`
must return zero immediately before close. Host closes fd 5 then fd 4, proves
both `F_GETFD=-EBADF`, and records both rows `CLOSED_VERIFIED` before `F2`, H3,
deferred initialization, or READY. EOF, HUP, pidfd readiness, later peer death,
or a protocol identity change is terminal for the Host generation.

`F2` uses Landlock ABI 9 and handles exactly
`LANDLOCK_ACCESS_FS_RESOLVE_UNIX`, with no allow rule. Its
`landlock_restrict_self` result, the two closed pidfd rows, and the exact two
peer receipts are hard predecessors of TSYNC H3. Neither F1 nor F2 contains a
path rule. Any `RESOLVE_UNIX` operation after F2 therefore returns `EACCES`,
and H3 independently denies every later `connect` and Landlock operation.

### 11.7 Closed DRM ioctl authority

An in-process Host policy is rejected. Classic seccomp can inspect fd, request,
integer arguments, and instruction pointer, but cannot dereference a DRM
structure. A compromised C Mesa process could jump to an allowed syscall site
with attacker-controlled pointed bytes. Source/CFG evidence is not runtime
memory enforcement, and v1 does not exclude Host memory corruption from its
threat model.

V1-050 therefore builds `SurfaceDrmBrokerV1`, a separate single-reactor static
PIE written in memory-safe Rust `no_std`, using the source-causal final Rust
nightly from this capsule. It uses `panic=abort`, has no unwinding, allocator,
JIT, dynamic loader, C/C++ object, thread, async runtime, signal handler, or
post-entry executable mapping. Unsafe code is limited to one generated raw
syscall/UAPI veneer; every unsafe block is an exact range/digest row in
`SurfaceDrmBrokerUnsafeManifestV1`, at most 32 rows. A source-disjoint MIR/ELF
verifier proves no other unsafe operation or FFI edge.

Host main and its eight helpers use only their manifested glibc TLS and never
attach, read or detach memrt or interpret `%fs+56` as a memrt slot. The broker
has no libc/glibc, `PT_TLS`, TLS relocation, `__tls_get_addr`, pthread symbol,
second clone site, thread-runtime TLS, memrt mapping or FS-base swap. The sole
Execution Kernel owns all Tetra runtime CPU workers and memrt TLS; Host's image
threads and the broker reactor are not Kernel workers and create no second
Kernel or runtime pool. The channel carries no memrt base, generation, worker
ID, slot word or attach capability.

The broker alone owns the actual Intel render-node open file description at its
fd 196. The launcher, Host, and every other process close their aliases before
broker READY. Host fd 196 is instead one preconnected nonblocking
`SOCK_SEQPACKET` capability channel to broker fd 3. Host cannot open, inherit,
duplicate, receive, or reconstruct a render fd, and every Host `ioctl` kills.
The `SURFACE_HOST_NATIVE` lock row is one inseparable two-image set: protected
Host plus DRM broker, with separate image/toolchain/closure digests and one
joint A11/profile receipt. Missing either image rejects the lane.

#### 11.7.1 Pointer-free broker wire ABI

Every packet begins with this 160-byte little-endian
`SurfaceDrmBrokerMessageV1` header:

| Offset | Size | Field |
| ---: | ---: | --- |
| 0 | 16 | magic bytes `TETDRMBROKERV1\0\0` |
| 16 | 2 | ABI, 1 |
| 18 | 2 | kind: REQUEST=1, RESPONSE=2, CANCEL=3, EVENT=4 |
| 20 | 4 | header bytes, 160 |
| 24 | 4 | total bytes, 160..65536 |
| 28 | 2 | operation, 1..22 |
| 30 | 2 | closed flags |
| 32 | 8 | broker generation, nonzero |
| 40 | 8 | sequence, nonzero and nonwrapping |
| 48 | 8 | absolute monotonic deadline ns |
| 56 | 8 | primary broker handle or zero |
| 64 | 8 | primary handle generation or zero |
| 72 | 4 | payload bytes, exactly total minus 160 |
| 76 | 2 | input fd count, 0..2 |
| 78 | 2 | output fd budget, 0..2 |
| 80 | 4 | offset/row count, operation-bounded |
| 84 | 4 | response status or request zero |
| 88 | 8 | cancellation target sequence or zero |
| 96 | 32 | operation-catalog/policy digest |
| 128 | 32 | contextual self SHA-256, zero while hashing |

Payloads contain only fixed-width integers, broker handles, and checked
offset/length pairs relative to this packet or one sealed input blob. A raw
pointer, Host virtual address, native `size_t`, C padding, union discriminator
not fixed by the operation, host-endian field, or offset outside its declared
object rejects. Self hashing uses domain `TETRA_SURFACE_DRM_MESSAGE_V1\0`, the
header with bytes 128..159 zero, payload bytes, ordered input-fd identity
digests, and channel-attempt digest.

The closed operation catalog is:

```text
1 QUERY_DEVICE              12 VM_DESTROY
2 CONTEXT_CREATE            13 SYNCOBJ_CREATE
3 CONTEXT_DESTROY           14 SYNCOBJ_DESTROY
4 BUFFER_CREATE             15 SYNCOBJ_IMPORT_FENCE
5 BUFFER_DESTROY            16 SYNCOBJ_EXPORT_FENCE
6 BUFFER_UPLOAD_SEALED      17 SUBMIT_COMMANDS_SEALED
7 BUFFER_READBACK_SEALED    18 WAIT_SUBMISSION
8 BUFFER_EXPORT_PRESENT     19 CANCEL
9 BUFFER_RETIRE_PRESENT     20 DEVICE_STATUS
10 VM_CREATE                21 DRAIN
11 VM_BIND                  22 SHUTDOWN
```

Each operation has one versioned schema row generated from the exact Mesa
26.1.4 ANV/libdrm patch and Linux 6.18.38 UAPI. Operation IDs, field offsets,
allowed flags, request values, maximum pointed counts, input/output fd roles,
and state transitions are compiled into both endpoints. A source/CFG producer
and source-disjoint final-MIR/ELF/UAPI decoder must emit the same canonical
catalog bytes. Runtime traces cannot add or remove an operation or field.

Broker handles are u64 values: bits 0..23 slot, bits 24..31 kind, and bits
32..63 nonzero generation. Slot zero and generation zero are invalid. Kinds are
DEVICE=1, CONTEXT=2, VM=3, BUFFER=4, SYNCOBJ=5, SUBMISSION=6, and
PRESENT_LEASE=7. Reuse checked-increments generation; overflow retires the
slot. A response returns only handles allocated in this namespace, never a DRM
kernel handle, GPU address, pointer, or fd number.

#### 11.7.2 Kernel argument construction and transfer policy

The broker copies the complete packet and every sealed blob into a zeroed
private arena before validation. It performs all addition, multiplication,
alignment, count, and offset checks in u64 with explicit overflow failure. It
then zero-initializes private Linux UAPI structures, copies only validated
fields, rewrites every nested pointer to broker-private memory, and issues the
ioctl. No Host pointer or Host-mutable structure reaches the kernel. Output
padding, reserved bits, kernel pointers, and unrequested fields are zeroed
before the typed response is constructed.

`HostDrmIoctlPolicyV1` now applies only inside the broker. It has a 256-byte
header, 1..256 fixed 64-byte rows, and at most 16640 bytes. Each row binds the
exact request, real fd 196, one lifecycle phase, operation ID, `_IOC_DIR`,
encoded size, and the saved x86-64 RIP immediately after one exact `0f 05`
SYSCALL instruction. Linux seccomp's `instruction_pointer` is that saved return
RIP in this profile; the policy uses no range and permits no `int 0x80` or
SYSENTER path. cBPF enforces only architecture/request/fd/IP/scalar fields.
Typed pointed-byte validation is performed by the memory-safe broker before it
constructs its private UAPI object; no document claims that cBPF enforces those
bytes.

The broker owns exactly one DRM context and one GPU VM in one IOMMU-isolated
device domain. It accepts no foreign context, VM, GEM handle, GPU address, or
command stream. Host command/data input is a fully sealed read-only memfd of at
most 8 MiB. Broker validates the embedded shader/operation registry, copies it
into broker-owned GEM memory, and never submits from shared mutable Host bytes.

Host-visible upload/readback uses sealed memfds, not a render fd. Present
exports use at most eight finalized single-plane dma-buf leases, two per
window, with immutable size/format/modifier/plane identity and explicit
acquire/release fences. Host never maps a present dma-buf. Its only legal
actions are one exact registry adoption, one authenticated SCM_RIGHTS transfer
to Wayland, and close; `mmap`, `mprotect`, `ioctl`, read/write and duplicate on
that role kill. Broker retains the GPU object until the exact Wayland release
and fence completion, then retires the lease once. Syncobj handles remain
broker-private. Exactly one sync-file fd may cross for an acquire or release
role, and the Host transient registry owns that fd until transfer or close. No
generic fd, mutable ioctl struct, implicit-sync fallback, userptr, foreign
dma-buf import, or command-buffer mapping crosses the channel.

Every VM bind and command submission is explicitly asynchronous and produces a
broker-owned syncobj that is immediately exported to one nonblocking sync-file
fd. The reactor registers that fd in its fixed poll table. No selected policy
row may call `SYNCOBJ_WAIT`, a DRM wait ioctl, a blocking VM bind, or an
implicit-sync submission. `WAIT_SUBMISSION` only returns current state and, if
requested, registers the caller's sequence for a later completion response; it
never waits in the kernel.

One reactor tick alternates its starting class by tick parity, admits at most
four channel packets, processes at most four ready sync files, issues at most
four nonblocking DRM ioctls, and flushes at most four responses. A channel
`EAGAIN` ends that class quantum; an output response remains in its bounded
queue. A DRM `EAGAIN` returns typed BACKPRESSURE without retry. `EINTR` from
poll, channel or ioctl is fatal because all signals are blocked and there is no
handler. An unsignaled sync file consumes one table row but no reactor time.
Thus submission sequence 1 cannot starve DEVICE_STATUS sequence 2 or CANCEL
sequence 3.

#### 11.7.3 Lifecycle, resources, and failures

Broker lifecycle is:

```text
ABSENT -> IMAGE_ATTESTED -> DRM_FD_ADOPTED -> CHANNEL_BOUND
-> POLICY_LOCKED -> READY -> DRAINING -> DEAD
```

The single reactor is the sole state/handle/fd/ioctl owner. `BrokerArenaV1`
owns one 33554432-byte page-aligned fixed mapping before policy lock. Its
layout is exact and contains no allocator metadata:

| Offset | Bytes | Purpose |
| ---: | ---: | --- |
| 0 | 4096 | immutable arena/control header |
| 4096 | 65536 | one complete ingress packet |
| 69632 | 8388608 | one complete sealed input blob |
| 8458240 | 16777216 | zeroed ioctl/command construction |
| 25235456 | 4194304 | terminal responses and transcript rows |
| 29429760 | 4124672 | handles, fds, poll rows, queues and state |

The response/transcript partition contains 64 response slots of 4256 bytes
and 1024 transcript rows of 256 bytes. Its used extent is 534528 bytes and its
remaining 3659776 bytes stay zero. A terminal response is one 160-byte header
plus at most 4096 payload bytes; bulk output crosses only as a typed sealed fd.

The state partition contains 64 `BrokerSequenceRowV1` rows of 256 bytes, 507
handle rows of 128 bytes, 512 fd rows of 128 bytes, 17 poll rows of 128 bytes,
two 64-entry ordinal queues of eight-byte rows, and one 4096-byte control
block. The exact used extent is 154112 bytes and the remaining 3970560 bytes
stay zero. The 507 handle rows are one device, one context, one VM, 448 buffer,
32 syncobj, 16 submission, and eight present-lease rows.

At most one input fd carries the single sealed blob; the other input role is
one sync-file fd or absent. A sequence row retains only copied scalar state and
a bounded terminal response. It never retains the ingress packet or blob.
After validation, broker-owned command/GEM transfer, and input-fd close, the
packet and blob slots are scrubbed before another packet is read. A transcript
row is reserved before admission, emitted as a chained authenticated EVENT,
and scrubbed only after successful channel transfer. Admission stops when no
row is free; a fabricated 1025-row pending state is fatal rather than wrapped.

There is no general allocator. Every partition uses fixed slots/bitmaps,
checked generations, deterministic lowest-slot selection, and scrubs the
complete slot before reuse and the complete arena at shutdown. Its final Landlock
layer handles every supported filesystem right including `RESOLVE_UNIX` with no
allow rule. Its seccomp filter denies path, network creation/connect, exec,
clone, ptrace, process_vm, userfaultfd, io_uring, BPF, perf, module, keyring,
mount, namespace, and every unselected ioctl. It allows bounded channel
recvmsg/sendmsg, poll, memory management inside the fixed arena, exact fd
close/transfer sites, and exact policy rows only. There is no USER_NOTIF,
`SECCOMP_USER_NOTIF_FLAG_CONTINUE`, LSM pointer inspection, or TOCTOU-prone
Host-memory continuation.

Hard caps are 65536 bytes per packet, 8 MiB per sealed blob, two input and two
output fds per packet, 64 queued/outstanding sequences, 448 buffers, 32
syncobjs, 16 submissions, eight present leases, one context, one VM, 256 MiB
combined GPU allocations, 32 MiB private broker arena, 64 MiB broker RSS, 512
fds, and 1024 transcript rows. Request 65, byte/fd/handle/cap plus one, or a
pending-transcript count of 1025 fails before enqueue or state mutation.

After authenticating a packet, the broker samples `CLOCK_MONOTONIC` once as an
unsigned 64-bit `now`. Checked arithmetic must prove
`now + 100000 <= deadline <= now + 16666667`. A too-soon or too-far value
returns typed `INVALID_DEADLINE` before enqueue; overflow of either broker-side
addition is a fatal invariant failure. Each reactor tick samples monotonic time
once, expires every due live sequence before its parity-ordered work classes,
and uses that same sample for all expiry decisions in the tick. CANCEL has its
own validated deadline and never changes the named target's deadline.

Request sequences start at one and are admitted in exact increasing order.
Each live sequence receives one terminal response, but asynchronous terminal
responses are emitted in completion order and matched by generation+sequence;
response order need not equal admission order. An unknown, duplicate,
wrong-generation, never-admitted, or twice-terminal sequence kills both
endpoint generations. CANCEL uses its own next request sequence and names one
live target. It succeeds immediately only while the target is QUEUED. For an
in-kernel or submitted target it marks discard-on-completion; broker still
drains/retires resources exactly once and later returns terminal CANCELED for
the target. If the tick-entry expiry sweep already terminalized the target,
CANCEL returns typed `NOT_LIVE`. Deadline expiry never reuses a sequence or
handle.

Broker crash, channel EOF, device loss, IOMMU fault, reset, or protocol failure
atomically marks the reactor terminal and enters DEAD. The reactor closes
channel fd 3 exactly once without receiving or parsing another packet; the
kernel discards queued `SOCK_SEQPACKET` records and closes their queued
`SCM_RIGHTS` descriptions. It then closes every live registry fd and real
render fd 196, invalidates the generation and every handle/lease/submission,
and scrubs the arena. Host observes EOF and fails all pending Surface work
once. No post-DEAD code parses a message or attempts to salvage an fd.
In-process restart is forbidden. A new broker requires a new Host generation,
new A11 attestation, and new handles; no old receipt or fd is translated.

A11 hardware calibration performs 100000 no-op/query round trips and 10000
1-MiB sealed-submit admissions on the exact N100 system. Excluding kernel/GPU
execution, control round-trip p99 must be at most 500000 ns and maximum at most
5000000 ns; 1-MiB admission p99 must be at most 2000000 ns. There are zero
deadline misses, allocations after READY, queue overflows, broker restarts, or
fd leaks. Failure rejects the A11 profile and never enables an in-process ioctl
fallback.

V1-050 emits the wire/catalog/policy schemas and instances, memory-safe broker,
unsafe manifest, binary policy, canonical decode, source and independent
derivation receipts, handle/fd/lifecycle transcript, negative corpus, and
latency calibration producer. V1-075 owns integrated Host/broker semantics;
V1-084H owns current-kernel N100 calibration. Any source, compiler, unsafe row,
wire field, operation, cap, image, request, IP, UAPI, IOMMU/device, transfer
role, runtime, or verifier change invalidates the complete Surface lane.

## 12. Actor relink liveness and independent verification

V1-069C owns patch
`compiler/internal/actorbroker/native/patches/glibc/`
`0005-relink-liveness-note.patch`. It adds source
`csu/tetra-relink-liveness.c`, forces symbol `tetra_relink_liveness_v1` through
the linker response file, and emits a nonexecuting allocatable
`.note.tetra.relink` descriptor containing ASCII `TETRA_RELINK_LIVENESS_V1=0`.

The negative fixture changes the final ASCII byte `0` (`0x30`) to `1`
(`0x31`) in that named source, deletes every prior object/archive/output, and
rebuilds under file-open tracing. Exactly the source digest, its object/member
digest, the note descriptor digest, link map row, and final ELF digest may
change; `.text`, executable relocations, and runtime output must not. No change
is `RELINK_SOURCE_NOT_LIVE`; any extra semantic change is
`RELINK_MUTATION_ESCAPED_NOTE`.

V1-104 owns `tools/cmd/verify-actor-broker-relink-independent`. It may not
import, exec, copy parser tables from, or compare PASS text with
`tools/cmd/validate-actor-broker-relink`. It independently parses USTAR/gzip,
ELF, archives, relocations, notes, selected members, and the link map. The relink
subject uses the source archive cap column: 65536 entries, depth 32, 240-byte
paths, 256 MiB one file, 16 MiB manifest, 8 GiB expanded, and 2 GiB compressed.

## 13. Local Git authority binding

V1-000A receives no Git directory. V1-000B and V1-000 consume P161's typed,
local-only resolved-root API for both source and destination. Raw inherited
`git rev-parse` output is never an authority root.

The resolver clears and rejects `GIT_DIR`, `GIT_WORK_TREE`, `GIT_COMMON_DIR`,
`GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_INDEX_FILE`,
`GIT_CONFIG_COUNT`, every `GIT_CONFIG_KEY_*`/`GIT_CONFIG_VALUE_*`, replace refs,
and foreign ceiling/quarantine paths. It rejects alternates, shallow roots,
promisor remotes, partial-clone extensions, worktree indirection outside the
bound root, nonlocal object paths, and a destination whose acquired HEAD/tree
does not equal the receipt. Negative fixtures cover foreign environment,
promisor object fetch, source/destination swap, and same-HEAD different-tree.

## 14. Concurrency, resource, and failure rules

- Source CAS objects and completed capsule generations are immutable.
- Parallel lineages have disjoint mounts, caches, output roots, pids, and fds.
- Descendant sandboxes deny `socket`, `socketpair`, `connect`, `bind`, `listen`,
  `accept`, `accept4`, `sendto`, `sendmsg`, `recvfrom`, `recvmsg`, and `shutdown`.
- No AF_INET, AF_INET6, NETLINK, or connect-capable AF_UNIX fd is inherited.
- The following task envelopes are hard maxima. GiB is `2^30` bytes. A child
  receives the smaller of its row and command-recipe limit; it cannot borrow
  unused credit from another row.

| Task | CPU | Wall | RSS | FDs | PIDs | Output bytes | Log bytes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| V1-000A, each site | 4 | 72 h | 8 GiB | 128 | 32 | 384 GiB | 256 MiB |
| V1-000H | 16 | 180 d | 32 GiB | 512 | 1024 | 128 GiB | 2 GiB |
| V1-000B phase C, each run | 1 vCPU | 45 d | 12 GiB cgroup | 256 | 64 | 64 GiB | 4 GiB |
| V1-000B phase P, each run | 1 CPU | 7 d | 12 GiB cgroup | 512 | 64 | 128 GiB | 4 GiB |
| V1-000 | 8 | 48 h | 16 GiB | 512 | 64 | 64 GiB | 1 GiB |
| V1-041T | 16 | 24 h | 16 GiB | 512 | 512 | 16 GiB | 1 GiB |
| V1-041V | 8 | 24 h | 8 GiB | 256 | 128 | 16 GiB | 1 GiB |
| V1-050 | 16 | 7 d | 32 GiB | 1024 | 512 | 128 GiB | 4 GiB |
| V1-069C | 8 | 48 h | 16 GiB | 512 | 256 | 32 GiB | 1 GiB |
| V1-104 | 8 | 7 d | 32 GiB | 1024 | 512 | 128 GiB | 4 GiB |

V1-000A additionally permits at most 16384 DNS resolutions, 16384 TLS
connections, three redirects per source row, 64 GiB aggregate compressed input
and the archive limits in section 5.3. V1-000B permits at most two simultaneous
runs, one per physical site; every lineage/backing-root repetition at one site
is sequential. Phase-C guest RAM is exactly 8 GiB, every phase has build
parallelism one, and phase C has one vCPU. Each task has one
nonwrapping generation. A limit breach kills the complete task-owned
generation, writes only a bounded diagnostic receipt, and emits no promotable
pointer or partial success.
- A source, recipe, environment, patch, executable, sysroot, response-file,
  member, link-map, test, or raw-byte mismatch has no fallback. It invalidates
  the affected lane and every DAG descendant.
- Rollback removes only the failed task-owned staging name. It never edits the
  prior CAS, prior capsule, user dirty paths, or the six user-owned deleted
  `dumps/*` files.

## 15. Negative corpus

The following independent fixtures must reject with stable codes:

1. omitted live-bootstrap source and hidden host executable;
2. seed-A package substitution, seed-B same-digest alias, any seed-A
   executable edge into lineage B, or a malicious QEMU that equalizes both
   lineages;
3. GCC stage mismatch hidden by package metadata;
4. cross-lineage file, member, response-file, or link-map mismatch;
5. unused source input and undeclared file/syscall access;
6. clock, random, hostname, CPU-count, locale, or absolute-path influence;
7. any causal binary `rustc`, cargo, rustup, Debian Rust, or newer stable seed;
8. extra disabled Rust test or missing allowlisted-test reason;
9. skipped Go bridge release or published Go binary as bootstrap;
10. source-capture repository/secret access, proxy use, redirect escape,
    private DNS answer, DNS rebinding, changed CNAME, selected-peer mismatch,
    second lookup, digest mismatch, truncated body, and response overrun;
11. a descendant socket, loopback registry, or inherited connected fd;
12. missing or invalid mandatory signature, stale/revoked signer, wrong key
    bytes, signature made after the source, missing Sigstore identity/Rekor
    field, WebPKI-only substitution where detached authentication is required,
    or a trust-root validity interval that does not cover source signing time;
13. archive symlink-then-child, hardlink-before-target, rename/exchange race,
    changed parent identity, source-disjoint extractor disagreement, or an
    executed Debian maintainer script/trigger;
14. same physical host, same CPU vendor, shared kernel/harness/VMM ancestry,
    diagonal-only matrix, virtual host, stale TPM quote, missing measured-boot
    input, or cross-site executable transfer;
15. QEMU/Bochs source, patch, compiler, machine, CPUID/HWCAP/XCR0, TSC, random,
    device, firmware or event-transcript drift; KVM/Firecracker use; same VMM
    core at both sites; timeout fallback; or byte equality with unequal event
    transcripts;
16. host RAM below 16 GiB; swap, zram, zswap or permissive overcommit; guest
    RAM other than 8 GiB; build parallelism above one; cgroup/page-cache escape;
    changed memory controller value; nonzero memory event; guest OOM; or an
    ambient memory-cap increase after failed qualification;
17. QEMU/SeaBIOS source or digest drift, NIC, alternate machine/CPU/argv,
    missing V1-041T image, or QEMU-as-hardware substitution;
18. missing/extra/swapped Surface fd, SONAME, digest, stat, seal, dependency,
    root, property, or graph row;
19. wrong Host `PT_INTERP`, an attempted row-0 remap, loader lookup fallback,
    or a fake ICD with one undeclared dependency;
20. `FD_CLOEXEC` on fd 5, fd 6, or fd 64; missing fd 6; a writable alias;
    leaked closure duplicate; any post-loader fd other than 0, 1, 2, 3; or a
    Host/loader attempt to open/readlink `/proc/self/fd/*` or another proc path;
    pre-exec Landlock causing kernel `PT_INTERP` `EACCES`; F1 handling
    `RESOLVE_UNIX`; an F1/F2 allow rule; missing F2; post-H3 Landlock
    creation/relaxation; or Host re-exec;
21. one extra/reordered/changed environment row; direct path discovery; an
    actual render fd in Host; non-broker Host fd196; multiple owners or an
    ambient writable alias of broker render fd196; or a stale A11 profile;
22. preconnected/swapped peer, wrong connect IP/fd/sockaddr, broad pathname
    rule, missing/third/leaked peer pidfd, stale `pidfd_info` mask, missing
    cgroup ID, PID reuse, exec-after-receipt, cgroup swap, peer death, procfs
    fallback, reconnect, or connect after F2/H3;
23. constructor/IFUNC/IRELATIVE outside its manifest, raw pthread/clone,
    active-row bitmap other than rows 1..8, pre-H3 row 9, ninth thread,
    post-H3 creation, detached thread, missing READY, or unjoined thread;
24. Host ioctl; pointer/native-endian/padding-bearing broker packet; 15/17-byte
    magic or nonzero implicit padding; duplicate, late, wrapped,
    wrong-generation, never-admitted or wrong-deadline sequence; 65537-byte
    packet; 8388609-byte blob; 33554433-byte arena; 67108865-byte RSS;
    513th fd; 65th live sequence; 1025 pending transcript rows; two blob fds;
    second input fd not typed as sync-file; 4257-byte terminal response; raw
    kernel handle/address/render-fd transfer; mutable command or UAPI bytes;
    unchecked offset overflow; deadline below `now+100000`, above
    `now+16666667`, or overflowing either bound; target-deadline mutation by
    CANCEL; foreign
    context/VM/buffer; IOMMU mismatch; syncobj leak; request plus one;
    unselected/wildcard request; broker fd/IP/phase/operation substitution;
    trace-only row; policy row 257; source/MIR/ELF disagreement; USER_NOTIF
    continuation; cancellation double-completion; post-DEAD recv/parse/fd
    salvage; channel closed twice; in-process broker restart;
    latency cap failure; blocking wait/VM-bind/ioctl row; implicit sync; EINTR
    retry; unsignaled sequence 1 starving status 2 or cancel 3; present dma-buf
    mapping/writing/post-submit mutation/out-of-span access/lease reuse;
    response-order head-of-line blocking; or ioctl outside broker policy;
25. an AMD/NVIDIA ICD offered under the Intel-bound N100 A11 profile, while a
    vendor-neutral role parser must still accept its role encoding;
26. unsupported `--build-id=sha256`, nonunique/wrong-sized build-id,
    descriptor influence on another byte, or failed self-zero recomputation;
27. source-offer producer validator reused as V1-104 promotion verdict; and
28. relink liveness mutation with no output change or an executable-code
    change; and
29. missing direct V1-000 -> V1-069C edge, attempted substitution through
    generic V1-100 ancestry, or retiming unrelated V1-100 consumers to
    manufacture artifact authority;
30. pristine Go 1.4.3 or the 2017 snapshot on a causal edge; moving-branch
    resolution; missing one of four Go suffixes; host Go, gccgo, binary Go,
    shared cache or cross-cell output; maintained-bootstrap/dist/hello/1.17.13
    failure; raw inequality; retained rehearsal output; or fallback after
    `CAPSULE_GO_BOOTSTRAP_UNSUPPORTED`;
31. an unlisted Wayland/Vulkan/LLVM/Python host, path, redirect status,
    additional redirect, query identity, HTTPS downgrade or inferred URL;
32. Vulkan tag retargeting, archive regeneration, lightweight tag described as
    signed, commit/tree mismatch, or source-lock identity-row mismatch;
33. LLVM release/tag/asset/API/size/digest/tree disagreement or a release page
    used as authentication;
34. zero or two matching Python sdists, selected-row JCS mismatch, changed
    filename/URL/size/digest/yanked state, or whole mutable API response used as
    stable row identity;
35. MarkupSafe/packaging PEP 740 downgrade, DSSE subject mismatch, wrong
    publisher/SAN, missing Rekor/Fulcio CT proof, or Mako/PyYAML silently
    upgraded to a later authentication mode;
36. `UPSTREAM_IDENTITY_VERIFIED` or `AUDIT_BYTES_VERIFIED` used as a causal
    input, sidecar digest treated as signature verification, or historical
    P168/P176/P179 review packet used as runtime/release evidence; and
37. source producer, schema, artifact, commit, tree, selected index row,
    authentication object, trusted root or verification level changed without
    invalidating every descendant; and
38. either rejected
    `docs/contracts/release/native-bootstrap-source-lock.v1.schema.json` or
    `docs/release/v1_0/native-bootstrap-source-lock.v1.json` path, its schema ID,
    or an alias accepted, emitted or consumed.

## 16. Evidence gates and compatibility

V1-000B publishes success only when both site-capture roots, two qualified
physical-host receipts, two source-independent VMM receipts, all eight capsule
convergence trees and all eight physical product trees pass. Phase C requires
four same-cell repeats, two same-seed cross-VMM comparisons, two same-VMM
cross-seed comparisons, and one global comparison. Phase P requires four
same-cell repeats, two same-lineage cross-host comparisons, two same-host
cross-lineage comparisons, and one global comparison. Both internal GCC
comparisons, Rust/Go source chains, capsule Merkle DAG, complete installed-file
manifest, no-network trace, equal canonical phase-C VMM transcripts, zero
cross-cell product transfer, and the full negative corpus must pass. V1-000
independently reconstructs reachability from both seeds and all sixteen trees,
then publishes
`native-bootstrap-acquire.json` before emitting lock v2.

Before V1-000B is eligible, V1-000H additionally requires all four
`GO_BOOTSTRAP_REHEARSAL_SUFFIX_V1` receipts, maintained-bootstrap and Go
1.17.13 test/hello success, equal raw trees, zero historical-object causal
edges, destroyed suffix outputs, and `V1_000A_AUTHENTICATED` on every source
row. Base-cut success alone cannot qualify the host pair.

Surface promotion additionally requires the source-built A11 v3 closure,
two-layer Landlock receipt, two sealed peer-launch receipts, exact
`PIDFD_GET_INFO` transcript, closed two-row `PEER_PIDFD_VERIFY` ledger,
active-row clone-policy receipt, memory-safe DRM-broker unsafe manifest,
source/MIR/ELF-equal operation catalog and ioctl policy, channel/handle/fd/
cancellation transcript, broker crash-generation negative, eight-thread join
receipt, no-path/no-reexec negatives, and same-kernel N100 latency/hardware
replay.

Any change to a seed, trust key/root, signature/authentication rule, source,
URL/DNS/redirect policy, selected index row, VCS commit/tree/tag object,
verification level, source-closure algorithm, archive limit, host or VMM
identity, measured-boot input, recipe, resource cap, environment, patch,
Rust/Go stage, test allowlist, manifest ABI, A11 profile, Mesa/driver closure,
peer receipt, F1/F2/H0/H1/H2/H3 policy, active-row bitmap, DRM policy, lane, or
comparison rule requires a versioned successor. It invalidates V1-000B,
V1-000, every affected materializer, V1-075, V1-084H, V1-103, V1-104,
packaging, RC, and final evidence. A report whose producer, schema, source,
ABI, runtime, hardware, policy digest, or transitive input changes is stale and
cannot be translated or reused. There is no compatibility adapter.

## 17. Provenance, review, and residual risk

Observed repository HEAD was
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09` on branch `main`. Graphify reported
the same abbreviated commit. Critical inputs were checked directly in P158,
P166, official source metadata, source archives, live-bootstrap, stage0-posix,
builder-hex0, and `mrustc` v0.12.0.

Independent reviewer IDs at decision time:

- `/root/p166_native_toolchain_prereview` — rejected the predecessor;
- `/root/p168_toolchain_successor` — authored the selected native successor;
- `/root/p176_surface_toolchain` — independently reconciled P168 integration
  and authored the P179 rebuttal;
- `/root/p179_toolchain_primary_source` — official-source auditor whose two P1
  classes were accepted and whose inconsistent VCS values were independently
  corrected from official refs and commit objects;
- `/root` — final architecture adjudicator and official-source cross-check;
- a fresh nonauthor post-integration reviewer is required before acceptance.

Residual canonical P0 findings in this contract: `0`.

Residual canonical P1 architecture decisions in this contract: `0`. Renderer,
editable-graph, ledger, task-I/O, catalog, roadmap and authority-digest replay
remain mechanically pending and must consume these bytes before they can claim
integration. Their shared digests remain
`PENDING_RECOMPUTATION_AFTER_P185`; no value is guessed here.

Residual risks are each independently qualified CPU/kernel/harness execution
substrate, Debian and upstream signing roots, source-origin compromise,
correlated source defects, the 229-byte hex0 seed, the 618-byte kaem seed, and
verifier defects.
The 512-byte builder and seed-A QEMU are noncausal witnesses, not lineage-B
roots. Dual lineage, full causal Rust and Go source bridges, raw-byte
convergence, hardware evidence, and independent replay bound those risks
without claiming mathematical elimination.

Rejected alternatives remain rejected: ambient tools, container-only identity,
one compiler root, opaque Rust stage0, an unbounded historical Rust chain,
task-wide network, ambient Surface discovery, producer-owned promotion replay,
or any design that asks an implementation agent or user to choose a tool,
version, loader rule, patch family, tolerance, or fallback.
