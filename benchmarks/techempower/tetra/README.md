# Tetra TechEmpower-Compatible Web Benchmark

This directory contains the local TechEmpower-compatible packaging for the
in-repo Tetra web runtime.

It is not an official upstream TechEmpower submission yet. The upstream
FrameworkBenchmarks repository was archived in March 2026, and official
submission/round mechanics may require a fork-specific review path.

The native server and Docker image serve `/plaintext` and `/json` in Tetra on Linux x86-64.
Database clients are separate packages, so the endpoints that need PostgreSQL exist only in
the deprecated Go server. `TestNativeTechEmpowerEndpoints` checks the native executable,
including HTTP pipelining.

## Endpoints

| Path | Tetra server | Go server |
|---|---|---|
| `/plaintext`, `/json` | yes | yes |
| `/db`, `/queries?queries=N`, `/updates?queries=N`, `/fortunes` | no | yes |

## Run Locally

Use the Linux x64 compiler and OpenSSL 3. Build and start from the project root:

```sh
./tetra build --release -I . -l ssl -l crypto \
    -o .cache/run-local benchmarks/techempower/tetra/native/server.tetra
.cache/run-local
```

The executable is its own supervisor. It owns configuration, signals, worker startup and
shutdown. It prints the bound port to stdout. Rebuild after edits.

Useful overrides:

```sh
TETRA_TE_HOST=127.0.0.1 \
TETRA_TE_PORT=8080 \
TETRA_TE_WORKERS=4 \
TETRA_TE_TIMEOUT_MS=5000 \
.cache/run-local
```

Unset or empty values use the defaults above. `TETRA_TE_HOST` takes an IPv4 or IPv6 address.
Each worker has its own event loop and admits at most 512 connections. Pipelined requests
complete in order on each connection. Unlike an actor-based service, this prefork supervisor
owns its signals and must remain single-threaded before fork.

For a self-contained run of the server and a benchmark report in Docker Compose:

```sh
benchmarks/techempower/tetra/run-full-local.sh
```

Quick smoke probes:

```sh
curl -s http://127.0.0.1:8080/plaintext
curl -s http://127.0.0.1:8080/json
```

If `wrk` is installed:

```sh
wrk -t4 -c128 -d15s http://127.0.0.1:8080/plaintext
wrk -t4 -c128 -d15s http://127.0.0.1:8080/json
```

## Local Benchmark Report

With the server running, produce a machine-readable correctness and load report:

```sh
benchmarks/techempower/tetra/run-bench.sh
```

The report schema is `tetra.techempower.benchmark.v1` and defaults to:

```sh
reports/techempower/tetra-local-benchmark.json
```

Each endpoint row records the observed content type, semantic checks,
p50/p90/p95/p99/p99.9/max latency, request counters, and threshold decision.

Useful overrides:

```sh
TETRA_TE_BENCH_BASE_URL=http://127.0.0.1:8080 \
TETRA_TE_BENCH_REQUESTS=1000 \
TETRA_TE_BENCH_CONCURRENCY=64 \
TETRA_TE_BENCH_MIN_RPS=1 \
benchmarks/techempower/tetra/run-bench.sh
```

Set `TETRA_TE_BENCH_SKIP_DB=true` for the native server. It has no database endpoints.
Without it the report covers all six endpoints of the Go server.

For historical comparisons with the deprecated Go server, use:

```sh
benchmarks/techempower/tetra/run-scram-local-bench.sh
```

This legacy runner builds Go binaries, starts embedded PostgreSQL 16.9 with
`scram-sha-256` host authentication, seeds `World` and `Fortune`, validates all
six endpoints semantically, and writes both a six-endpoint report and a `/db`
Single Query matrix. Those reports do not measure the native Tetra server.
Use longer durations for comparisons:

```sh
benchmarks/techempower/tetra/run-scram-local-bench.sh \
  --duration 60s \
  --warmup 10s \
  --soak 120s \
  --repeats 1 \
  --levels 8:8,16:16 \
  --worker-levels 1,2 \
  --endpoints db
```

The checked-in SCRAM-SHA-256 local evidence lives at
`docs/benchmarks/techempower_scram_single_query_local_report.json`, with run
notes in `docs/benchmarks/techempower_scram_single_query_local_2026-05-21.md`.
It used PostgreSQL 16.9 with `scram-sha-256` host authentication and includes a
passing Single Query `/db` matrix at
`docs/benchmarks/techempower_scram_single_query_matrix_local_report.json`. A
separate endpoint matrix for `/queries`, `/updates`, and `/fortunes` lives at
`docs/benchmarks/techempower_scram_endpoint_matrix_local_report.json`. Validate
both semantic and matrix JSON reports with
`go run ./tools/cmd/validate-techempower-report --report <path>`.

For Linux `perf` profiling of the legacy server, pass `--profile-build` to
`run-scram-local-bench.sh`. This opt-in mode builds the app and benchmark helper
without `-trimpath` or `-ldflags=-s -w`, and adds `-gcflags=all=-N -l` so
profiles preserve Go symbols. Do not use profile-build RPS numbers as
competitive benchmark claims; use it only to collect profiling evidence, then
rerun release builds for performance comparisons.

For live server Go pprof evidence, pass `--pprof-dir <dir>`. The runner binds a
private loopback-only pprof endpoint for the benchmark server, records a CPU
profile during the first DB-backed matrix load, captures a heap profile
afterward, and writes artifact paths into the matrix report. Keep this opt-in
for profiling runs only; default release/benchmark runs do not expose pprof.

## Docker

Build the local image from the repository root:

```sh
docker build -f benchmarks/techempower/tetra/Dockerfile -t tetra-techempower .
```

Run it:

```sh
docker run --rm -p 127.0.0.1:8080:8080 tetra-techempower
```

Or run the compose stack:

```sh
docker compose -f benchmarks/techempower/tetra/docker-compose.yml up --build
```

Run the Compose benchmark job after the app is healthy:

```sh
docker compose -f benchmarks/techempower/tetra/docker-compose.yml \
  --profile benchmark run --rm tetra-benchmark
```

The port binds to the host loopback address.

In the 2026-05-21 local environment, Compose static validation passed but the
stack could not be executed because `docker info` could not connect to the
Docker daemon at `/var/run/docker.sock`.
