# Linux x64 incremental builds: B10

All 20 warm comparisons passed: unchanged and edited p50 and p95 on five workloads.
The smallest excess over measured noise was 1.874 ms (client, edited p95).
With a fixed private edit, median speedups were 1.89x, 3.30x and 3.80x for 512,
1,536 and 4,096 reachable transforms respectively. Empty caches still cost more than plain
builds and take more space than the old body-only generations. These measurements
do not establish a speedup for structural changes or smaller single-function programs.

Reproduce with the [native workspace commands](../../tools/backend_workspace/README.md#reproduce).
Use fresh private outputs. No installed launcher or Go source is involved in these timings.

## Inputs

Measured on 20 December 2026 on the same Intel Core i9-14900HX Linux host, using the
default scheduler and a local Btrfs volume. All compiler invocations were serial.
One incremental build may overlap compiler hashing with parsing using one child.
The two privately bootstrapped, bundled native executables had matching stage 2
and stage 3 SHA-256 values in their respective checkouts:

- `839ec7b45`: `db1d7772e5f50fcfd6a8e029242e085b3181e2f76fabdbcb80eedc25f66e95ff`
- Candidate: `3ab45a914b04e29c011e4be8d9c470d4357e7423de703f8916dd780517f826a3`

The unmodified workspace test passed before implementation. The fixture contained
40 files and 52,097 lines, including 51,424 generated client lines. Generation-order
SHA-256: `e61400a75af37cb170ed9f9cfd34d03d30f6d1d70123c515388ff64a13c44621`.
The historical single-client plain / empty / unchanged build was 30.214 / 808.475 /
557.448 ms; the local reproduction was 42.503 / 553.694 / 529.068 ms. These were
single observations. They are separate from the ten-entry workspace checks.

## Profile before changes

Separate instrumented warm runs, in microseconds. The probe added phase counters to
the baseline before optimizing. The client is a fresh sibling in the same fixture.
The API profiles use each checkout's own standard assets. These runs explain costs;
they do not supply samples for the gate.

| Phase | Client before | Client after | API before | API after |
|---|---:|---:|---:|---:|
| Compiler digest | 556657 | 5322 | 467726 | 5458 |
| Input digests | 10937 | 109 | 34638 | 924 |
| Parse | 16703 | 14609 | 78758 | 56329 |
| Invalidation | 25022 | 29 | 23786 | 99 |
| Cache read | 141 | 301 | 8 | 401 |
| Validation | 11885 | 718 | 410 | 624 |
| IR replay / operand checks | 2809 | 74 | 84 | 221 |
| Analysis | 23517 | 0 | 91522 | 0 |
| x64 | 42 | 0 | 10273 | 0 |
| Link and output | 45199 | 107 | 77440 | 10653 |
| Cache write phase | 15730 | 2960 | 4585 | 2493 |
| Bytes read | 13933307 | 14344803 | 14941750 | 15544187 |
| Bytes hashed | 14536632 | 14704063 | 16684154 | 17888216 |
| Bytes written | 333651 | 191 | 419644 | 2622 |

Timings overlap. The probe identified full hashing of the running compiler as the
dominant cost. The candidate still reads the entire image, including the trailer,
using the existing SHA-256 compressor. It reuses working storage and hashes a mapped
image when possible. It compares scalar body bytes instead of repeatedly hashing
short strings. A larger generation costs more bytes to read. The first unchanged hit
writes only the changed counters; subsequent identical hits also skip those writes.

The workspace checker verifies its inventory and receipts and rechecks every affected
entry. Live editor changes still go through the overlay resolver and body checker. They
cannot use a previous executable as a diagnostic result. Forced replay still exercises
the independent unit path and all original per-module assertions.

## Measurement and gate

Each workload has 20 pairs. Both compilers receive exactly the same source revision
before the next edit. Each runs `build --target linux-x64` with the ordinary optimization
default. Both use `-I "$baseline" -l ssl -l crypto` for the real API, so even the standard
library sources match. Only the *harness* is built at `-O2`. No profile or force option
is present in the timed commands. Output paths are stable per lane. Every empty run
gets a fresh compiler cache. Each unchanged and edited lane gets its own primed cache.
The OS page cache is not reset. Results include process startup, input, cache and
executable I/O, validation and publication, through child exit.

The order of compilers and the direction of the lane sequence alternate. The same
process driver times two independent plain runs per revision. Every output digest
must agree with both clean builds and with the other compiler. Every edit must
change the image. The client calls just one of 1,600 rate functions. It changes
the private adjustment. The service changes the case of a private SQL literal.
The other trials have 4, 12 and 32 imported groups of 128 reachable transforms,
plus a sum per group. The private arithmetic operand in a separate dependency
changes by the same amount at each scale. Every transform contributes to the
checked exit status. The edited lane starts at revision 30 and visits 31 through
50 exactly once. A whole-image hit on this lane fails the benchmark.

All pairs below are **p50/p95 in milliseconds** unless marked otherwise. Use the
10th and 19th sorted observations. At each rank, noise is the larger of the absolute
difference between the two plain quantiles and that rank of the absolute differences
within the paired plain runs. Subtract the warm quantile from the smaller plain
quantile. If this margin is less than or equal to noise, the harness exits nonzero.
There is no outlier removal. The first plain run is shown in the time tables.

A preliminary CPU-affinity experiment on cores 4 and 6 produced large scheduling
delays, including a 402.994 ms link/output phase for a 491-byte image. Its workspace
edit-to-check p95 was 1267.181 ms, but its build timings were unsuitable for comparison
with the unpinned baseline. All complete comparison runs used default affinity.

The first 20-pair run failed the edited 512-function p95: 6.689 ms margin against
13.797 ms noise. The other 19 margins passed. The candidate then reused declaration
checks on validated closed graphs and hashed the mapped executable in place. The
second run passed all 20 comparisons. The supervisor memory fix below changed the
compiler again. The following tables use the entire final run under the same rules.

### Baseline build times

| Entry | Plain | Empty | Warm | Edit plain | Edit warm |
|---|---|---|---|---|---|
| Client | 29.135/51.133 | 534.180/627.007 | 548.145/826.983 | 30.873/48.201 | 561.128/844.897 |
| API | 196.280/282.616 | 723.274/1045.536 | 715.836/1046.012 | 196.246/261.168 | 726.030/1064.745 |
| 512 | 22.861/30.279 | 520.856/658.613 | 515.324/718.991 | 23.629/34.381 | 525.593/621.523 |
| 1536 | 61.391/87.169 | 613.982/908.274 | 609.901/671.754 | 61.864/87.549 | 638.240/890.229 |
| 4096 | 163.973/237.044 | 849.728/1111.434 | 837.843/883.078 | 167.257/212.977 | 829.686/1036.856 |

### Candidate build times

| Entry | Plain | Empty | Warm | Edit plain | Edit warm |
|---|---|---|---|---|---|
| Client | 28.575/47.381 | 37.186/60.237 | 10.400/12.543 | 28.842/45.966 | 12.325/20.953 |
| API | 141.593/161.028 | 151.354/187.260 | 47.195/58.020 | 146.584/214.755 | 49.801/70.356 |
| 512 | 18.424/27.501 | 32.556/46.270 | 8.078/9.835 | 18.763/20.804 | 9.940/11.386 |
| 1536 | 48.535/71.219 | 77.221/118.560 | 12.427/14.491 | 49.225/74.371 | 14.917/22.321 |
| 4096 | 131.661/208.470 | 206.941/260.660 | 31.396/39.204 | 127.224/189.496 | 33.479/43.802 |

### Paired savings and noise

Each row compares a warm build with a plain build of exactly the same revision.
Savings are paired plain minus warm, including negative results. Margin uses the
faster of the two plain quantiles. Both margins must be strictly above noise.

| Entry | Edit | Baseline saved | Candidate saved | Margin | Noise |
|---|---|---|---|---|---|
| Client | No | -519.415/-465.263 | 17.964/37.262 | 18.175/33.849 | 0.659/15.988 |
| Client | Yes | -528.104/-503.673 | 16.872/34.297 | 16.357/19.659 | 1.627/17.785 |
| API | No | -527.556/-408.104 | 92.092/115.021 | 94.398/103.008 | 6.682/75.993 |
| API | Yes | -526.057/-438.399 | 94.188/164.449 | 90.766/140.092 | 6.017/71.854 |
| 512 | No | -492.456/-482.292 | 10.453/19.097 | 10.346/12.403 | 1.168/9.407 |
| 512 | Yes | -501.964/-485.165 | 8.659/10.283 | 8.350/7.789 | 0.584/2.417 |
| 1536 | No | -548.510/-515.372 | 36.178/59.482 | 36.108/55.216 | 1.564/24.630 |
| 1536 | Yes | -578.665/-524.485 | 34.265/60.702 | 34.230/42.391 | 0.894/9.659 |
| 4096 | No | -677.151/-600.799 | 99.959/163.569 | 95.821/151.290 | 4.444/64.151 |
| 4096 | Yes | -674.646/-641.029 | 92.683/155.556 | 93.745/143.744 | 4.859/63.919 |

Paired baseline minus candidate in milliseconds, by matching command and revision:

| Entry | Plain | Empty | Warm | Edit plain | Edit warm |
|---|---|---|---|---|---|
| Client | 0.507/16.281 | 491.518/590.990 | 537.680/816.644 | 0.636/17.501 | 549.678/833.546 |
| API | 50.229/142.394 | 557.314/899.557 | 669.270/997.530 | 49.493/108.022 | 672.903/996.401 |
| 512 | 4.182/11.411 | 489.727/627.717 | 507.043/708.727 | 4.840/15.423 | 515.158/611.525 |
| 1536 | 11.880/39.292 | 535.168/826.619 | 597.036/659.095 | 12.891/38.206 | 622.727/876.560 |
| 4096 | 27.342/110.017 | 620.611/823.817 | 806.231/847.695 | 34.255/87.696 | 795.018/1002.929 |

### Cost and reuse

Cold cost is the paired empty-cache minus plain time. Cache bytes are logical
file sizes for the last empty, unchanged and edited generations, including counters.

| Entry | Compiler | Cold cost | Empty B | Warm B | Edit B |
|---|---|---|---|---|---|
| Client | Baseline | 499.785/598.572 | 333160 | 333160 | 333160 |
| Client | Candidate | 8.130/29.676 | 722935 | 722956 | 722953 |
| API | Baseline | 522.648/860.223 | 14140 | 14140 | 14140 |
| API | Candidate | 7.556/37.395 | 959901 | 959876 | 959873 |
| 512 | Baseline | 497.995/625.581 | 173469 | 173469 | 173469 |
| 512 | Candidate | 13.664/28.739 | 329760 | 329776 | 329773 |
| 1536 | Baseline | 545.231/847.751 | 520039 | 520039 | 520039 |
| 1536 | Candidate | 27.872/70.463 | 989339 | 989339 | 989336 |
| 4096 | Baseline | 665.049/919.935 | 1386479 | 1386479 | 1386479 |
| 4096 | Candidate | 71.035/110.699 | 2640800 | 2640760 | 2640757 |

On the first edit, totals below are body checks / typed bodies replayed or rebound /
functions generated / reachable functions restored. Each edited sample required
an actual typed operand change and nonzero code reuse. Speedup is candidate plain
divided by candidate warm on the edited source, using corresponding quantiles.

| Entry | Baseline | Candidate | Edited speedup |
|---|---|---|---|
| Client | 4 / 1600 / 5 / 0 | 0 / 1 / 0 / 4 | 2.34x/2.19x |
| API | 1011 / 16 / 842 / 0 | 0 / 1 / 0 / 841 | 2.94x/3.05x |
| 512 | 6 / 513 / 7 / 512 | 0 / 1 / 0 / 518 | 1.89x/1.83x |
| 1536 | 14 / 1537 / 15 / 1536 | 0 / 1 / 0 / 1550 | 3.30x/3.33x |
| 4096 | 34 / 4097 / 35 / 4096 | 0 / 1 / 0 / 4130 | 3.80x/4.33x |

Output comparison and execution are outside compiler timings. The times below
sum both compilers and both revisions per sample. The API runs separately.

| Entry | Compare | Execute |
|---|---|---|
| Client | 0.494/0.544 | 3.599/4.378 |
| API | 3.297/3.911 | Separate |
| 512 | 0.749/0.910 | 4.219/5.665 |
| 1536 | 1.400/1.573 | 4.356/5.621 |
| 4096 | 2.783/3.097 | 5.015/6.090 |

## Workspace checks, tests and diagnostics

The single workspace command alternates one-entry edits and full correctness checks.
Timings below exclude comparison, execution and the separate forced replay. Focused
test time includes actually running the selected test. There were 21 focused runs
including the first cold run. The 2 s limit applies to the edit-to-check p95.

| Operation | Baseline ms | Candidate ms |
|---|---:|---:|
| Ten cold checks, once | 8183.085 | 535.489 |
| Ten unchanged checks, once | 582.352 | 17.748 |
| Write to checked | 1136.044/1438.532 | 63.230/74.734 |
| Incremental client build | 535.507/819.681 | 13.628/17.762 |
| Focused test | 28.605/34.807 | 30.908/40.249 |

These two workspace runs were not interleaved. The focused test was slower in this
run. The repeated paired build measurements above are the performance gate. The
forced replay checked two bodies and restored 1,600 in the rates module on each edit.
On the timed path, only the adjustment changes: the two previously emitted functions
in that module are the quote and the single reachable rate.

- The workspace matched 20 edits, three refusals, generic and effect changes, import
  moves, permissions, regeneration after schema changes and interrupted receipts.
- The forced unit test matched 14 builds and three refused edits, including inline
  and layout changes, damaged code and live LSP diagnostics. The separate link test
  matched 20 build pairs. It covered an image change with the same inode, length and
  mtime, an encoding-width transition, flags, target bypass, interrupted writes,
  modified cache bytes, ownership diagnostics and a changed heap runtime.
- The editor test applied live cross-file edits, checked cancellation and fixes and
  served the renamed API. Offline package checks exercised two locks, update and
  rollback with exit codes 10, 10, 11 and 10. The separate service test compared the
  final plain and warm images of both revisions from both compilers against one
  temporary PostgreSQL database. It verified health and authenticated jobs responses.
  The eight runs took 89.053–93.499 ms each, excluding database setup.

## Bootstrap seed

The first native gate on `a0471e12b` failed in `text_literals.mjs`. The original
unbundled seed still pinned the old standard library catalog. It independently
reproduced `unexpected compiler asset digest` on the greeting program. The next gate on
`b6d3f479a` passed that check but hit `MEMRT2011` in a forked Surface golden
command with the stage-one memory setting. This reproduces the failure and fix
in [Gate repairs](2026-12-19-tetra-backend.md#gate-repairs-on-7c2cd1612).

Use the original verified seed for `build --memory-runtime-v2 -I . -o NEW tetra-compiler`.
Then use each successive compiler for `build -I . -o NEW tetra-compiler` without
bundling. Three successive default builds and the measured compiler's independent
build agreed at `f5f9b06a`. The resulting seed passed the literal and Surface checks
and produced the measured candidate byte for byte with
`build --bundle-toolchain -I . -o NEW tetra-compiler`. The repository seed is the
fixed point compressed with `gzip -n -9`. The original and its receipt remain in
`839ec7b45`. No launcher or bootstrap assertion changed.

The next native gate on `290673d12` measured 21,288 KiB in the local mesh, above
the 20,480 KiB limit. The diagnostic supervisor and its child each accounted for
6,144 KiB of anonymous huge pages in the string table mappings. Starting with 8,192
slots and growing the table by load reduced the focused test to 9,004 KiB. A new
test rechecked 20,000 interned names across three resizes. The seed and all paired
measurements were regenerated after that fix. No memory budget changed.

## Reading the raw log

`sample` lines give a workload, sample number, seven baseline microsecond values,
seven candidate values, comparison time and execution time. The seven lanes are
plain, plain repeat, empty, unchanged, edited plain, edited plain repeat and edited
warm. In `p50/p95` lines these are columns 0–6 and 8–14. Columns 7 and 15 are the
comparison and execution totals. Columns 16–23 alternate absolute repeat differences
and paired savings for baseline original, baseline edited, candidate original and
candidate edited. Columns 24–30 are paired differences between compilers. The
`gain/noise` lines give revision (0 original, 1 edited), percentile, margin and noise.

For CI, run preflight before heavy checks. Once sources are stable, refresh the
indexes, commit the task locally, then run the gates separately in each checkout.
Use different private `scratch` directories and the matching absolute `cc` path.
The existing graph and manifest may seed an incremental refresh as described in
[Native acceptance](2026-12-19-tetra-backend.md#native-acceptance). Do not copy a
receipt or CodeGraph database.

```sh
TETRA_CI_NO_SHM=1 TETRA_GOCACHEPROG=0 bash scripts/ci/preflight-fast.sh
GRAPHIFY_TETRA_BIN="$cc" bash scripts/tools/knowledge_graph.sh refresh
# Commit the task before the following two gates.
env -u TETRA_STAGE0 bash scripts/dev/bootstrap.sh --self-host-check
env -u TETRA_STAGE0 -u TETRA_TEST_ALL_SHARED_CLI_READY \
    TETRA_CI_NO_SHM=1 TETRA_GOCACHEPROG=0 TETRA_GO_SHARDS=0 TETRA_CI_GO_JSON=1 \
    TETRA_TEST_FRESH=1 GOFLAGS=-parallel=1 TMPDIR="$scratch" TETRA_CI_NATIVE_CLI="$cc" \
    bash scripts/ci/test.sh
```
