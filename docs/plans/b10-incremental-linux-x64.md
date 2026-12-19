# Linux x64 incremental builds: B10

All 20 warm comparisons passed: unchanged and edited p50 and p95 on five workloads.
The smallest excess over measured noise was 0.446 ms (512 transforms, edited p95).
With a fixed private edit, median speedup rose from 2.34x to 3.59x as the number of
reachable transforms rose from 512 to 4,096. Empty caches still cost more than plain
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
- Candidate: `f47fde54f72d97226a916d522a6a412eff692187548f3ae0b73dfba0d03c2fb1`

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
| Compiler digest | 556657 | 7435 | 467726 | 5981 |
| Input digests | 10937 | 136 | 34638 | 1022 |
| Parse | 16703 | 19424 | 78758 | 64403 |
| Invalidation | 25022 | 31 | 23786 | 97 |
| Cache read | 141 | 360 | 8 | 405 |
| Validation | 11885 | 755 | 410 | 719 |
| IR replay / operand checks | 2809 | 76 | 84 | 247 |
| Analysis | 23517 | 0 | 91522 | 0 |
| x64 | 42 | 0 | 10273 | 0 |
| Link and output | 45199 | 143 | 77440 | 14295 |
| Cache write phase | 15730 | 1742 | 4585 | 2619 |
| Bytes read | 13933307 | 14340707 | 14941750 | 15540091 |
| Bytes hashed | 14536632 | 14699979 | 16684154 | 17884132 |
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
with the unpinned baseline. Both complete comparison runs used default affinity.

The first 20-pair run failed the edited 512-function p95: 6.689 ms margin against
13.797 ms noise. The other 19 margins passed. The candidate then reused declaration
checks on validated closed graphs and hashed the mapped executable in place. The
following tables use the entire new run, with the same gate, workloads and host.

### Baseline build times

| Entry | Plain | Empty | Warm | Edit plain | Edit warm |
|---|---|---|---|---|---|
| Client | 50.531/52.578 | 858.337/877.297 | 853.065/867.452 | 50.668/51.840 | 858.474/897.042 |
|API|305.332/323.553|1127.986/1175.454|1122.411/1143.340|303.854/312.745|1124.212/1240.407|
| 512 | 36.856/39.229 | 807.949/823.688 | 813.715/880.048 | 37.158/39.287 | 814.388/831.135 |
| 1536 | 98.822/103.691 | 958.454/1003.806 | 958.290/1020.637 | 97.946/100.494 | 960.423/1044.639 |
| 4096 | 158.946/235.735 | 833.929/1196.608 | 843.506/880.514 | 166.563/233.126 | 858.707/1112.430 |

### Candidate build times

| Entry | Plain | Empty | Warm | Edit plain | Edit warm |
|---|---|---|---|---|---|
| Client | 50.363/52.926 | 61.503/63.263 | 19.494/20.432 | 50.321/52.320 | 22.050/23.963 |
| API | 227.043/233.591 | 244.351/250.760 | 75.890/78.185 | 228.249/231.393 | 81.376/83.445 |
| 512 | 29.815/31.569 | 46.998/49.915 | 9.935/11.929 | 30.268/32.192 | 12.928/16.548 |
| 1536 | 78.910/80.743 | 123.053/142.425 | 21.780/24.647 | 77.610/80.318 | 25.059/26.644 |
| 4096 | 128.912/192.227 | 198.235/296.603 | 30.926/47.874 | 125.485/190.309 | 34.967/50.566 |

### Paired savings and noise

Each row compares a warm build with a plain build of exactly the same revision.
Savings are paired plain minus warm, including negative results. Margin uses the
faster of the two plain quantiles. Both margins must be strictly above noise.

| Entry | Edit | Baseline saved | Candidate saved | Margin | Noise |
|---|---|---|---|---|---|
| Client | No | -804.169/-789.387 | 30.799/33.491 | 30.500/31.322 | 1.160/18.551 |
| Client | Yes | -812.326/-736.471 | 27.959/36.547 | 28.181/27.195 | 0.901/19.231 |
| API | No | -820.919/-772.273 | 151.280/178.993 | 151.153/155.406 | 3.428/73.697 |
| API | Yes | -820.325/-787.588 | 147.164/151.176 | 146.351/147.948 | 2.593/47.194 |
| 512 | No | -778.624/-613.045 | 19.660/21.907 | 19.880/19.640 | 1.397/10.774 |
| 512 | Yes | -780.810/-748.704 | 17.043/19.643 | 17.340/15.644 | 1.367/15.198 |
| 1536 | No | -865.050/-847.837 | 56.588/64.199 | 56.771/56.096 | 1.269/29.837 |
| 1536 | Yes | -866.617/-722.703 | 52.606/55.484 | 52.551/53.673 | 1.549/27.787 |
| 4096 | No | -672.975/-642.677 | 96.176/153.508 | 97.118/144.353 | 6.145/58.561 |
| 4096 | Yes | -689.563/-607.843 | 90.746/147.402 | 90.518/137.658 | 8.509/67.608 |

Paired baseline minus candidate in milliseconds, by matching command and revision:

| Entry | Plain | Empty | Warm | Edit plain | Edit warm |
|---|---|---|---|---|---|
| Client | 0.204/19.007 | 795.074/824.091 | 833.225/848.103 | -0.350/1.879 | 837.551/875.350 |
| API | 77.935/153.814 | 880.676/933.168 | 1047.882/1071.851 | 76.016/85.536 | 1047.050/1158.006 |
| 512 | 6.595/16.225 | 761.701/775.880 | 803.468/869.463 | 7.387/16.962 | 801.363/814.587 |
| 1536 | 20.662/31.505 | 831.187/877.287 | 936.911/998.979 | 20.602/48.574 | 935.616/1020.190 |
| 4096 | 31.437/51.836 | 632.565/947.003 | 806.747/846.130 | 36.595/106.104 | 822.781/1077.569 |

### Cost and reuse

Cold cost is the paired empty-cache minus plain time. Cache bytes are logical
file sizes for the last empty, unchanged and edited generations, including counters.

| Entry | Compiler | Cold cost | Empty B | Warm B | Edit B |
|---|---|---|---|---|---|
| Client | Baseline | 807.064/834.546 | 333160 | 333160 | 333160 |
| Client | Candidate | 11.042/26.455 | 722935 | 722956 | 722953 |
| API | Baseline | 818.344/870.979 | 14140 | 14140 | 14140 |
| API | Candidate | 15.580/93.620 | 959901 | 959876 | 959873 |
| 512 | Baseline | 771.084/790.805 | 173469 | 173469 | 173469 |
| 512 | Candidate | 17.602/28.100 | 329760 | 329776 | 329773 |
| 1536 | Baseline | 861.353/920.478 | 520039 | 520039 | 520039 |
| 1536 | Candidate | 44.498/78.180 | 989339 | 989339 | 989336 |
| 4096 | Baseline | 674.732/1001.795 | 1386479 | 1386479 | 1386479 |
| 4096 | Candidate | 69.504/166.334 | 2640800 | 2640760 | 2640757 |

On the first edit, totals below are body checks / typed bodies replayed or rebound /
functions generated / reachable functions restored. Each edited sample required
an actual typed operand change and nonzero code reuse. Speedup is candidate plain
divided by candidate warm on the edited source, using corresponding quantiles.

| Entry | Baseline | Candidate | Edited speedup |
|---|---|---|---|
| Client | 4 / 1600 / 5 / 0 | 0 / 1 / 0 / 4 | 2.28x/2.18x |
| API | 1011 / 16 / 842 / 0 | 0 / 1 / 0 / 841 | 2.80x/2.77x |
| 512 | 6 / 513 / 7 / 512 | 0 / 1 / 0 / 518 | 2.34x/1.95x |
| 1536 | 14 / 1537 / 15 / 1536 | 0 / 1 / 0 / 1550 | 3.10x/3.01x |
| 4096 | 34 / 4097 / 35 / 4096 | 0 / 1 / 0 / 4130 | 3.59x/3.76x |

Output comparison and execution are outside compiler timings. The times below
sum both compilers and both revisions per sample. The API runs separately.

| Entry | Compare | Execute |
|---|---|---|
| Client | 0.878/0.957 | 7.130/12.083 |
| API | 3.691/3.965 | Separate |
| 512 | 0.945/0.987 | 6.431/9.573 |
| 1536 | 1.710/1.845 | 7.206/8.904 |
| 4096 | 2.764/2.910 | 5.724/6.713 |

## Workspace checks, tests and diagnostics

The single workspace command alternates one-entry edits and full correctness checks.
Timings below exclude comparison, execution and the separate forced replay. Focused
test time includes actually running the selected test. There were 21 focused runs
including the first cold run. The 2 s limit applies to the edit-to-check p95.

| Operation | Baseline ms | Candidate ms |
|---|---:|---:|
| Ten cold checks, once | 8183.085 | 837.656 |
| Ten unchanged checks, once | 582.352 | 26.794 |
| Write to checked | 1136.044/1438.532 | 93.073/104.305 |
| Incremental client build | 535.507/819.681 | 22.246/23.107 |
| Focused test | 28.605/34.807 | 50.312/86.416 |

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
  The eight runs took 87.629–90.202 ms each, excluding database setup.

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
build agreed at `fcdfb494`. The resulting seed passed the literal and Surface checks
and produced the measured candidate byte for byte with
`build --bundle-toolchain -I . -o NEW tetra-compiler`. The repository seed is the
fixed point compressed with `gzip -n -9`. The original and its receipt remain in
`839ec7b45`. No launcher or bootstrap assertion changed.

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
