# Native throughput

Build the local Tetra CLI with `bash scripts/dev/bootstrap.sh`. On Linux x64,
run the suite with Python 3.9 or later, Clang, and Rust:

```sh
python3 benchmarks/native/run.py --json .cache/native-throughput.json
```

The runner builds Tetra with `-O2`, C with `clang -O2`, and Rust with
`rustc -O`. Each language runs the same algorithms on the same inputs.
The runner chooses one work count per case and measures at least two seconds
of user plus system CPU time per sample. It reports the median of three
samples. The JSON output includes each sample's CPU and wall time.

Use `--quick` to check results without measuring throughput. The runner
compares all eight bytes of each compute result, checks the JSON digest
against Python's JSON parser in the quick run, and checks each echoed byte.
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

The echo client is shared. It opens an ephemeral loopback connection and
passes the accepted socket to the native program. Connection setup is outside
the benchmark, and no request goes to an external host.

## Actor scheduler soak

Build the Linux x64 workload after bootstrapping the CLI:

```sh
./tetra build -O2 --target=linux-x64 --allocator=global --actor-mailbox-depth=12288 \
  -o .cache/actor-soak benchmarks/native/actor_soak.tetra
```

The workload keeps 10,240 child actors live for about five and a half minutes.
The child actors compute and yield. The main actor allocates and releases memory
and checks that all child actors send a computed result. Start measuring CPU
time and RSS after `ready` and a 15-second warm-up. Measure for five minutes.
Divide the CPU time by elapsed seconds and the physical core count available
to the process. Check for `done` and a successful exit.
