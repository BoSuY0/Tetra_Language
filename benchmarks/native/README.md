# Native throughput

Build the local Tetra CLI with `bash scripts/dev/bootstrap.sh`. On Linux x64,
run the suite with Python 3.9 or later, Clang, and Rust:

```sh
python3 benchmarks/native/run.py --json .cache/native-throughput.json
```

The runner builds Tetra with `-O3`, C with `clang -O2` and `clang -O3`, and Rust with
`rustc -O`. Each language runs the same algorithms on the same inputs.
The runner chooses one work count per case and measures at least two seconds
of user plus system CPU time per sample. It reports the median of three
samples. The JSON output includes each sample's CPU time, wall time, and peak RSS.
Each successful child stops after its work. The runner reads Linux `VmHWM` in KiB
before resuming it. This avoids counting memory inherited from the Python process
before `exec`. If Tetra stops again during runtime teardown, the runner keeps the
higher reading. Peak RSS covers the child process, including its threads.

For a Linux x64 comparison with an unmodified `tetra build`, Clang C++20, Zig 0.13 and Go:

```sh
python3 benchmarks/native/run.py matrix --matrix-peers --json .cache/matrix-peers.json
```

`tetra-default` uses no optimization, allocator or CPU options. The usual `tetra` row uses
`-O3 --cpu=baseline`. The extra peers use `clang++ -O3`, `zig build-exe -O ReleaseFast
-mcpu=baseline` and `go build`. Set `CXX`, `ZIG` or `GO` to select the compiler. They implement only
this matrix case. All builds use the same seed, three 96 × 96 arrays, work count and checksum.
The runner rotates execution order, checks every digest and removes the temporary compiler caches.
Results include the chosen toolchains' normal link and runtime costs. They apply to this case
and machine only.

Local matrix run: Linux 7.3.0-4-cachyos, Core i9-14900HX, Tetra v1.0.0, Clang 23.1.4,
Rust 1.97.1, Zig 0.13.0, Go 1.26.5. Medians of three samples per build, 20,039 rounds each,
checksum `0499a9eb19fd29eb`. The runner calibrates the rounds for each run.

| Build | Peak RSS (KiB) | CPU seconds |
| --- | ---: | ---: |
| Tetra default | 872 | 33.758 |
| Tetra -O3 | 800 | 2.743 |
| C -O2 | 2,004 | 2.591 |
| C -O3 | 2,004 | 2.417 |
| C++ -O3 | 3,988 | 2.404 |
| Rust -O | 2,732 | 2.448 |
| Zig ReleaseFast | 316 | 2.524 |
| Go | 5,732 | 6.029 |

For the current Intel CPU tier, pass `--cpu native`. The runner passes this option
to `tetra build`. The default is `baseline`, which builds for portable x86-64.
See the [Phase 10 results](phase10.md) for the sustained native matrix and its
remaining throughput gaps.

For a small allocation workload, run the named Go test `TestLeafBurstRSS` in
`./tools/internal/localbenchmarktier1` on Linux x64. It builds `burst.t4` twice,
with default settings and with the explicit global allocator. Each program calls
a leaf function 100,000 times and checks that its 4 KiB array starts zeroed.
The test takes five process peaks at exit and five separate CPU samples without tracing.
On the machine above, the default build used 32 KiB and 2.28 ms (medians).
The explicit allocator used 304 KiB and 251.84 ms. This measures repeated frame reuse;
the matrix arrays exceed the limit for that optimization.

Use `--quick` to check results without measuring throughput. The runner
compares all eight bytes of each compute result, checks the JSON digest
against Python's JSON parser in the quick run, and checks each network response.
Compilation, calibration, and client CPU time do not enter the reported rates.
The runner bounds each sample with a wall-time limit.

| Case | One round |
| --- | --- |
| Matrix | Multiply two dense 96-by-96 integer matrices and digest every result |
| JSON | Parse a 1,536-value JSON array of signed integers |
| Hash table | Probe an open-addressed table 65,536 times, with hits and misses |
| Sort | Sort 32,768 generated integers with the same in-place quicksort |
| SipHash | Hash 4 KiB with SipHash-2-4 and feed the digest into the next key |
| Echo | Read and echo 64 KiB over a TCP connection on loopback |
| `island_http` | Stream an HTTP request on loopback, parse JSON, and return its digest |
| `async_tasks` | Start 100,000 tasks, yield twice in each task, then join and digest every result |
| `ecs` | Update the positions of one million entities with four hot and two cold fields |

The `ecs` case uses default-layout records and checks every entity after the last
update. It uses ordinary array indexing and field assignments so Tetra can choose
column storage and vectorize independent position updates. The quick check also
compares the digest with a Python reference.

The `async_tasks` case also needs Cargo. Fetch its locked dependencies once:

```sh
cargo fetch --locked --manifest-path benchmarks/native/tokio_async/Cargo.toml
python3 benchmarks/native/run.py async_tasks --quick
```

The runner builds Tokio offline. Tetra and Tokio each use one worker and start all
tasks before the first join. C uses a FIFO of native continuations and runs the
same two yields per task. All three digest results in start order. The quick
check also compares the digest with an independent Python calculation. The
shared work count can make a full sample take several minutes. Use `--samples 1`
for one sustained measurement per compiler.

The echo client is shared. It opens an ephemeral loopback connection and
passes the accepted socket to the native program. Connection setup is outside
the benchmark, and no request goes to an external host.

`island_http` uses one persistent TCP connection with a bounded `POST /ingest`
request format. The client splits each JSON body across two writes and checks
the response against Python's JSON parser. The p99 latency runs from the first
write to the last response byte as measured by the client. C uses `malloc` and
`free`; Rust uses `Vec`. Tetra builds a separate `--allocator=global` binary.
The request body lives in a scoped Island. The scope releases the body before
the program sends the response.

## Actor scheduler soak

Run the Linux x64 workload with the candidate compiler:

```sh
python3 benchmarks/native/run_actor_soak.py ./tetra .cache/actor-soak-report
```

The report directory must be new. The runner builds with Memory Runtime v2 and
four Actor workers. The workload keeps 10,240 child actors live for about five
and a half minutes. The main actor allocates and frees memory while the children
compute and yield. It requires one reply from each child and an empty mailbox
before exit.

After `ready` and a 15-second warm-up, the runner samples the workload's RSS,
kernel RSS high-water mark, thread count, and CPU time for five minutes. It fails
if the sampled RSS peak or kernel high-water mark grows by more than 1 MiB during
that window, or if the workload cannot finish cleanly. The runner requires and
resumes one Memory Runtime v2 evidence stop before it checks the exit status.
`rss.tsv` contains the samples. `native-actor-soak.json` records exact start,
sampled peak, and end RSS in KiB. It binds the compiler, source, and executable
hashes.

The local Actor audit runs this workload with the bundled compiler. These
measurements do not replace the full P21 production stress campaign.
