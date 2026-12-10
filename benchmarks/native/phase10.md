# Phase 10 verification

The latest native matrix met the peak RSS target on all three workloads.
Matrix and ECS beat all three CPU references. JSON beat Clang `-O3`.
SipHash, JSON, and sort still trail at least one reference.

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

The 2026-12-11 rerun held RSS at 87,796 KiB and peak RSS at 111,364 KiB
at all ten frame samples. The JSON and HTTP checks also rejected invalid input.

The stale local `scripts/release/v1_0/__pycache__` directory blocks preflight's
release structure check. A view of the tracked release files excludes it.
The focused Go run used the historical optimizer audit fixture at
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

### Latest full matrix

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
