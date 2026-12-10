# Phase 10 verification

The native matrix met the peak RSS target on all three workloads. ECS met the
CPU throughput target. Matrix trailed Rust, and SipHash, JSON, and sort trailed
both Clang and Rust. Phase 10 throughput acceptance remains open.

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

The stale local `scripts/release/v1_0/__pycache__` directory blocks preflight's
release structure check. A view of the tracked release files excludes it.
The focused Go run used the historical optimizer audit fixture at
`96a27caae^:reports/optimizer-core-coverage-v1/closure.md`. The checkout no
longer tracks that fixture. Two opt-in real WebGPU tests were skipped.
