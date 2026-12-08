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
