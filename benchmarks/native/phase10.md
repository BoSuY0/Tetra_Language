# Phase 10 verification

The full native matrix met the peak RSS target on all three workloads.
The latest fixed-core run confirmed CPU parity or better for matrix, ECS,
and JSON. The CPU gate remains open for sort and SipHash.

## Native matrix

The 2026-12-10 run used Linux x64 on an Intel Core i9-14900HX, Tetra `v1.0.0`,
Clang `23.1.4`, and Rust `1.97.1`. It compared Tetra `-O3 --cpu=native` with
Clang `-O2` and `-O3` and Rust `-O`.

```sh
python3 benchmarks/native/run.py --json .cache/phase10-final-bench.json --cpu native
```

All 108 recorded samples ran for at least 2.217 CPU seconds. The runner
verified matching results for all four builds and took three samples for each
case and build. The table gives median Tetra throughput relative to each
comparison. A value of 100% means equal throughput.

| Case | Clang `-O2` | Clang `-O3` | Rust `-O` |
| --- | ---: | ---: | ---: |
| `matrix` | 136.8% | 133.6% | 86.7% |
| `ecs` | 531.0% | 532.8% | 293.8% |
| `siphash` | 76.2% | 76.2% | 48.5% |
| `json` | 63.3% | 78.3% | 31.6% |
| `sort` | 86.6% | 86.3% | 62.3% |
| `hash_table` | 81.7% | 79.3% | 69.2% |
| `echo` | 99.4% | 102.5% | 60.9% |
| `island_http` | 61.2% | 67.9% | 38.4% |
| `async_tasks` | 1.4% | 1.4% | 51.1% |

The target was 20–50% lower median peak RSS than Rust. ECS was within the target
range. The task and HTTP workloads exceeded the target.

| Workload | Tetra (MiB) | Rust (MiB) | Reduction |
| --- | ---: | ---: | ---: |
| 100,000 async tasks | 13.93 | 40.73 | 65.8% |
| 1,000,000 ECS entities | 18.98 | 32.94 | 42.4% |
| Scoped Island HTTP | 0.99 | 2.57 | 61.5% |

Median HTTP p99 latency was 128.2 µs for Tetra and 97.6 µs for Rust.

## Functional checks

The Wayland example presented through the Vulkan swapchain under
`--allocator=global`. The hosted probe presented 10,000 frames. Its resident
memory and peak RSS stayed flat at all ten samples. The dynamic library TLS
test and all 70 Linux x64 smoke cases passed.

The latest run held RSS at 89,824 KiB and peak RSS at 112,788 KiB at all ten
frame samples. The host lacked Vulkan headers, so the test used a private
copy of the headers through `CPATH`. The JSON and HTTP checks also rejected
invalid input. Preflight, 25 reference packages, and eight selected driver tests
passed with the latest compiler.

The stale local `scripts/release/v1_0/__pycache__` directory blocks preflight's
release structure check. A view of the tracked release files excludes it.
The focused reference run used the historical optimizer audit fixture at
`96a27caae^:reports/optimizer-core-coverage-v1/closure.md`. The checkout no
longer tracks that fixture. Two opt-in real WebGPU tests were skipped.

## Fixed-core follow-up

Native `-O3` now replaces signed division by a positive power of two with
shifts and a bias. The bias preserves rounding toward zero. In paired sort
samples on the same core and with the same input, median CPU time fell from
3.024 to 2.956 seconds. Throughput rose 2.3% over the preceding Tetra build.

An optimized collection loop can skip a repeated scalar equality test when
an early `continue` leaves the tested local unchanged. The new path checks
the next index before it loads an element. In three paired JSON samples
using 80,000 repeats on the same core, median CPU time fell from 3.873 to
3.673 seconds. Throughput rose 5.4% over the preceding Tetra build. All six
samples produced the same digest.

Native `-O3` can separate the initial iterations of a counted loop from its
tail. A guard checks the initial index and excludes signed overflow. The
compiler retains the original loop for the tail and when the guard fails.
If the initial path exposes a small constant bound in a nested scalar loop,
the compiler emits the required copies of its body.

In three paired SipHash samples with 950,000 repeats on the same core,
median CPU time fell from 2.781 to 2.716 seconds. Throughput rose 2.4%.
In the same comparison, JSON throughput rose 8.3% and sort changed by less
than 0.1%. All paired digests matched.

```sh
taskset --cpu-list 2 python3 benchmarks/native/run.py matrix ecs siphash json sort --cpu native
```

The runner used the same logical performance core for all four builds. All
60 samples ran for at least 2.012 CPU seconds and produced matching results.
These values express median Tetra CPU throughput relative to each comparison.

| Case | Clang `-O2` | Clang `-O3` | Rust `-O` |
| --- | ---: | ---: | ---: |
| `matrix` | 184.2% | 179.3% | 181.2% |
| `ecs` | 431.9% | 428.5% | 431.8% |
| `siphash` | 94.0% | 94.0% | 97.2% |
| `json` | 76.1% | 95.7% | 61.8% |
| `sort` | 81.0% | 80.8% | 82.9% |

The follow-up confirmed 42.4% lower peak RSS than Rust for ECS. It did not
repeat the async or HTTP memory measurements.

## Scan loop follow-up

The compiler can replace two equality tests with one masked test when
the compared constants differ by exactly one bit. In three paired JSON
samples with 96,000 repeats, median CPU time fell from 4.064 to 3.774
seconds. Throughput rose 7.7% over the preceding Tetra build.

Native `-O3` can also put a scan loop's test at the end of the body. The
initial test stays. Checked reads keep their bounds checks on both paths.
A collection scan that continues with the same state checks the new index
before loading the next element. It branches straight to the body if the
inner test passes.

In three paired samples against the masked-test build, JSON throughput
rose 8.4%, from 3.780 to 3.488 CPU seconds per sample. Sort throughput rose
1.6%, from 3.610 to 3.554 CPU seconds per sample with 900 repeats. All
paired samples ran on CPU 2 and produced matching digests for their case.

### Full matrix after scan loop rotation

The 2026-12-11 run used compiler commit `4e4dfbbf3` and the same Clang and
Rust versions as the initial run. All four builds ran on CPU 2.

```sh
taskset --cpu-list 2 python3 benchmarks/native/run.py --cpu native \
    --json .cache/phase10-final-bench.json
```

All 108 samples produced matching results for their case. The shortest
sample took 2.032722 CPU seconds. The table gives median Tetra throughput
relative to each comparison.

| Case | Clang `-O2` | Clang `-O3` | Rust `-O` |
| --- | ---: | ---: | ---: |
| `matrix` | 186.0% | 180.2% | 181.9% |
| `ecs` | 460.3% | 463.6% | 460.8% |
| `siphash` | 96.2% | 96.2% | 99.7% |
| `json` | 88.1% | 110.6% | 71.3% |
| `sort` | 82.4% | 82.2% | 84.2% |
| `hash_table` | 79.8% | 79.2% | 80.5% |
| `echo` | 92.5% | 93.4% | 93.4% |
| `island_http` | 63.9% | 68.6% | 55.8% |
| `async_tasks` | 1.3% | 1.3% | 48.9% |

| Workload | Tetra peak RSS (MiB) | Rust peak RSS (MiB) | Reduction |
| --- | ---: | ---: | ---: |
| 100,000 async tasks | 13.93 | 40.80 | 65.9% |
| 1,000,000 ECS entities | 18.98 | 32.96 | 42.4% |
| Scoped Island HTTP | 0.99 | 2.57 | 61.5% |

Median HTTP p99 latency was 67.2 µs for Tetra and 41.3 µs for Rust.

## Bounded collection updates and tail recursion

Native `-O3` can run several consecutive collection updates after it
checks the accumulator and the remaining length. Each update still
tests its term. The original path handles the end of the collection
and values outside the fast path's range.

A self call that only forwards its `inout` results can reuse its private
frame. The regression verified 1,000,001 updates with the recursive
arguments exchanged on each iteration.

In three paired samples on CPU 2, JSON throughput rose 8.7% over
`14da15d26`, from 3.511 to 3.231 CPU seconds at 96,000 repeats. Sort
throughput rose 0.9%, from 3.572 to 3.542 CPU seconds at 900 repeats.
All paired digests matched.

### Full matrix after bounded updates

The 2026-12-11 run used compiler commit `9176b7cfc`, Clang `23.1.4`,
and Rust `1.97.1`. All four builds ran on CPU 2.

```sh
taskset --cpu-list 2 python3 benchmarks/native/run.py --cpu native \
    --json .cache/phase10-final-bench.json
```

All 108 samples produced matching results for their case. The shortest
sample took 2.052615 CPU seconds. The table gives median Tetra throughput
relative to each comparison.

| Case | Clang `-O2` | Clang `-O3` | Rust `-O` |
| --- | ---: | ---: | ---: |
| `matrix` | 183.67% | 174.47% | 175.48% |
| `ecs` | 611.79% | 614.58% | 614.65% |
| `siphash` | 95.95% | 96.20% | 100.32% |
| `json` | 95.99% | 114.71% | 76.77% |
| `sort` | 84.12% | 83.26% | 84.36% |
| `hash_table` | 77.47% | 76.37% | 79.12% |
| `echo` | 95.43% | 96.26% | 96.34% |
| `island_http` | 69.47% | 74.02% | 61.10% |
| `async_tasks` | 1.21% | 1.24% | 46.87% |

| Workload | Tetra peak RSS (MiB) | Rust peak RSS (MiB) | Reduction |
| --- | ---: | ---: | ---: |
| 100,000 async tasks | 13.94 | 40.76 | 65.8% |
| 1,000,000 ECS entities | 18.98 | 32.88 | 42.3% |
| Scoped Island HTTP | 0.99 | 2.58 | 61.7% |

Median HTTP p99 latency was 28.0 µs for Tetra and 20.5 µs for Rust.

## Literal loop states

Native `-O3` can specialize paths in a loop that assigns only integer
literals to a private local. The compiler folds tests when it knows the
state on entry to a block. It keeps the original test if it does not know
the state. It writes the state back when code outside the loop needs it.

At 150,000 repeats on CPU 2, median JSON CPU time fell from 2.094 to
1.028 seconds over three paired samples against `91c41966d`. Throughput
rose 103.7%. All six samples produced the same digest. A separate check
matched the previous compiler on 196 valid and invalid inputs.

### Fixed-core verification after literal state specialization

The unchanged native runner compared compiler commit `71afacd84` with
Clang `23.1.4` and Rust `1.97.1` on CPU 2.

```sh
taskset --cpu-list 2 python3 benchmarks/native/run.py matrix ecs siphash json sort island_http \
    --cpu native --json .cache/phase10-final-bench.json
```

All 72 samples produced matching results for their case. The shortest
sample took 2.147218 CPU seconds. The table gives median Tetra throughput
relative to each comparison.

| Case | Clang `-O2` | Clang `-O3` | Rust `-O` |
| --- | ---: | ---: | ---: |
| `matrix` | 180.66% | 172.20% | 174.76% |
| `ecs` | 558.86% | 564.29% | 695.72% |
| `siphash` | 94.23% | 94.25% | 99.46% |
| `json` | 199.64% | 246.38% | 172.61% |
| `sort` | 82.64% | 82.46% | 83.69% |
| `island_http` | 81.58% | 85.99% | 70.58% |

Peak RSS was 42.4% lower than Rust for ECS (18.98 vs. 32.94 MiB) and
61.3% lower for scoped Island HTTP (0.99 vs. 2.56 MiB). Median HTTP p99
latency was 22.9 µs for Tetra and 17.6 µs for Rust. This run did not
repeat the async workload. The JSON and HTTP checks rejected invalid
input. All 25 focused reference packages and all 70 Linux x64 smoke tests passed.

## Repeated loop guards

Native `-O3` can rotate a loop when its last branch repeats the scalar
entry test. If that branch is false and no cleanup follows, control goes
directly to the exit. Tests cover entry, the latch, `continue`, and cleanup.

Compiler commit `9d52667b3` ran the same six-case matrix on CPU 2 with
Clang `23.1.4` and Rust `1.97.1`. All 72 samples gave matching results
for their case. The shortest sample took 2.066652 CPU seconds.

| Case | Clang `-O2` | Clang `-O3` | Rust `-O` |
| --- | ---: | ---: | ---: |
| `matrix` | 182.70% | 173.56% | 176.02% |
| `ecs` | 719.70% | 724.57% | 713.79% |
| `siphash` | 95.57% | 95.57% | 100.43% |
| `json` | 216.17% | 267.59% | 178.79% |
| `sort` | 87.10% | 86.95% | 88.15% |
| `island_http` | 80.34% | 86.27% | 71.01% |

Peak RSS was 42.3% lower than Rust for ECS (18.98 vs. 32.92 MiB) and
60.6% lower for scoped Island HTTP (0.99 vs. 2.52 MiB). Median HTTP p99
latency was 22.2 µs for Tetra and 17.5 µs for Rust. The async workload was
not repeated. All 25 focused reference packages, seven selected driver tests, and
all 70 Linux x64 smoke tests passed. JSON and HTTP rejected invalid input.

## Bounds-check experiments on CPU 2

A runtime guard let the portable verifier prove eight access sites in the
bidirectional sort scan. At 1,500 repeats, the version cut retired
instructions from 14.11 to 10.75 billion and branches from 3.29 to 2.04
billion. Digests matched. Median throughput fell 6.05% over three pairs.
Moving the checked fallback after the return reduced throughput by 7.85%
against the unchanged compiler in another paired run.

Separate 1,700-repeat runs measured these counters. All three digests matched.

| Build | CPU seconds | Front-end slots (billions) | Fetch latency slots (billions) |
| --- | ---: | ---: | ---: |
| Tetra `9d52667b3` | 2.518 | 35.31 | 16.35 |
| Tetra with the guarded scan copy | 2.672 | 41.35 | 21.19 |
| Clang `-O3` | 2.189 | 29.76 | 17.91 |

The guarded copy increased fetch latency slots despite removing work. A
guard before the counted SipHash prefix proved two access sites across the
whole loop. It changed median throughput by +0.48%; removing the repeated
length loads as well changed it by +0.01% against the unchanged compiler.
Neither optimization is in the compiler.

### In-place checks and packed reads

Keeping the first check in each sort scan proved six later accesses without
copying the loop. Median throughput rose 1.52% over three pairs on CPU 2.
Proving the callers and recursive paths removed all nine checks and raised
throughput 2.96% over three pairs. A separate counter run at 1,700 repeats
showed 15.87 to 11.52 billion retired instructions. Branch misses went from
406.3 to 412.0 million. The digests matched.

On the same core, removing dead frame stores slowed SipHash by 6.57%.
Keeping the intermediate stores for locals that were live at the next block
reduced that loss to 2.12%. Reading the two signed words in one load slowed
SipHash by 2.79%. These three-pair runs all produced matching digests.

None of these variants closed the CPU gap. The compiler keeps the previous
implementation.

## Latest full matrix

On 2026-12-11, the restored compiler (`9d52667b3`) ran all nine workloads
on CPU 2 with `--cpu native`, Clang `23.1.4`, and Rust `1.97.1`. All 108
samples produced matching results for their case. The shortest sample took
2.075781 CPU seconds.

| Case | Clang `-O2` | Clang `-O3` | Rust `-O` |
| --- | ---: | ---: | ---: |
| `matrix` | 181.40% | 173.25% | 175.56% |
| `json` | 216.55% | 268.32% | 178.95% |
| `hash_table` | 79.39% | 78.99% | 80.34% |
| `sort` | 87.64% | 87.32% | 88.60% |
| `siphash` | 96.29% | 96.30% | 100.76% |
| `echo` | 95.32% | 95.30% | 95.54% |
| `island_http` | 81.30% | 87.09% | 71.52% |
| `async_tasks` | 1.25% | 1.26% | 48.47% |
| `ecs` | 698.49% | 698.39% | 693.10% |

Sort and SipHash still miss the CPU parity requirement. Matrix, ECS, and
JSON beat all three references.

| Workload | Tetra peak RSS (MiB) | Rust peak RSS (MiB) | Reduction |
| --- | ---: | ---: | ---: |
| 100,000 async tasks | 13.94 | 40.93 | 65.9% |
| 1,000,000 ECS entities | 18.99 | 32.87 | 42.2% |
| Scoped Island HTTP | 0.99 | 2.57 | 61.5% |

Median HTTP p99 latency was 21.6 µs for Tetra and 16.9 µs for Rust.

## Scan fusion and call experiments

Fusing the two checked sort scans cut branch misses from 406.3 to 281.6
million on CPU 2 at 1,700 repeats. Retired instructions rose from 15.87 to
25.23 billion. The median throughput fell 31.24% over three pairs. An
unchecked variant did not pass the compiler's bounds-proof requirement.

A private SipHash copy with a literal loop bound used 211 SSA operations
instead of 226. Throughput rose 0.35%. Moving parameter reads before a
conditional loop entry raised SipHash throughput another 0.77% and cut Sort
throughput 6.70%. Assigning an extra saved register or favoring the scalar
operand of an indexed comparison changed Sort throughput by at most 0.20%.

Removing stores of unchanged slice headers after self calls reduced the
four stores in the original Sort IR to zero after optimization. Sort
throughput fell 0.35%. All paired runs produced matching results. No
variant was kept; the full matrix above still describes the compiler.

## Cycle profiles and loop layout

On CPU 2, cycle samples put 13,296 of 13,920 Sort samples in `quick_sort`
and 13,430 of 13,631 SipHash samples in `sip_hash`. The Tetra link map
came from an executable that matched the baseline byte for byte. Clang's
Sort profile put 12,024 of 12,177 samples in `quick_sort`. The Sort
function spanned 446 bytes in Tetra and 182 bytes in Clang.

Sharing one checked test between scan entry and the back edge cut Sort
throughput by 1.83%. With that layout, the native IR could reuse the two
stopped elements at the swap. That removed two more checked reads but cut
throughput by 7.67% relative to the baseline.

A shared initial and final test in the counted prefix cut SipHash
throughput by 4.10%. Running two prefix iterations per test cut it by
5.37%. All four comparisons used three pairs with matching digests. These
changes were reverted. Sort and SipHash still miss CPU parity.

## Packed loads and frame stores

The native register allocator reported no spills for temporary values in
the two Sort scan loops or the hot SipHash loop body. Each Sort scan read
one frame slot. The SipHash body read two frame slots and moved five
results to local slots. The traced executable matched the baseline byte
for byte.

Advancing a pointer through packed signed input pairs cut SipHash
throughput by 4.93%. The planned driver also rejected the rewritten call
because it could no longer prove that the stack slice did not escape.
A private source copy that cast the low word through `u32` cut throughput
by 7.76% on the benchmark input. The benchmark source is unchanged.

Removing unread frame stores while keeping register-backed locals cut
SipHash throughput by 3.03%. Skipping exchanges at equal indices cut
Sort throughput by 0.36%. All comparisons used three pairs on CPU 2 with
matching digests. None of the changes was kept.
