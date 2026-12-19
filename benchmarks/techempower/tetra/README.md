# Tetra TechEmpower-Compatible Web Benchmark

This directory contains the local TechEmpower-compatible packaging for the
in-repo Tetra web runtime.

It is not an official upstream TechEmpower submission yet. The upstream
FrameworkBenchmarks repository was archived in March 2026, and official
submission/round mechanics may require a fork-specific review path.

The native launcher and Docker image run all six routes in Tetra on Linux
x86-64. `TestNativeTechEmpowerEndpoints` checks the executable against an
isolated PostgreSQL cluster with TLS 1.3 and SCRAM. It checks HTTP pipelining,
persisted updates, HTML escaping, and rejection of untrusted certificates.
The Go server is deprecated and remains available for historical profiles.

## Endpoints

- `/plaintext`
- `/json`
- `/db`
- `/queries?queries=N`
- `/updates?queries=N`
- `/fortunes`

## Run Locally

Use the Linux x64 bundled compiler and OpenSSL 3. From the project root, follow
the [native setup](../../../examples/services/tetra-api/acceptance.md#native-b0b11)
to set `cc` and `work`. Build once with an empty environment, before setting
the database password:

```sh
env -i PATH='' "$cc" build --target linux-x64 --release -I . -l ssl -l crypto \
    -o "$work/run-local" benchmarks/techempower/tetra/native/server.tetra
```

Start disposable PostgreSQL with the `hello_world` schema, TLS 1.3 and
SCRAM-SHA-256. Provide `TETRA_TE_PG_PASSWORD` only to the executable, through
its environment. The Tetra supervisor replaces the shell launcher. It owns
configuration, signals, worker startup and shutdown. No compiler, cc linker
or shared output directory is needed at launch time. Rebuild after edits.

```sh
"$work/run-local"
```

The separate Docker Compose packaging still has its own container tooling.
For a self-contained run with PostgreSQL, schema initialization, the app and
a six-endpoint benchmark report:

```sh
benchmarks/techempower/tetra/run-full-local.sh
```

Useful overrides:

```sh
TETRA_TE_HOST=127.0.0.1 \
TETRA_TE_PORT=8080 \
TETRA_TE_WORKERS=4 \
TETRA_TE_PG_HOST=localhost \
TETRA_TE_PG_PORT=5432 \
TETRA_TE_PG_USER=benchmarkdbuser \
TETRA_TE_PG_DATABASE=hello_world \
TETRA_TE_PG_CA_FILE=/path/to/ca.pem \
TETRA_TE_PG_POOL=8 \
"$work/run-local"
```

Unset or empty host, port, user and database values use the defaults above.
An unset or empty password causes exit 2 before binding the listener.
`TETRA_TE_HOST` takes an IPv4 or IPv6 address. The executable prints the bound
port to stdout; probe `/db` to check readiness. `TETRA_TE_WORKERS` defaults to
four. Each worker has its own event loop and pool. `TETRA_TE_PG_POOL` is the
total number of connections. It defaults to two per worker and must be between
the worker count and 128. `TETRA_TE_TIMEOUT_MS` defaults to 5000.

Each worker admits at most 512 connections and drives the same nonblocking HTTP
and PostgreSQL steps as tetra-api. It waits on the entire queue only when there
is no buffered work. Unlike the actor-based service, this prefork supervisor owns
its signals and must remain single-threaded before fork. Worker wait queues are
bounded by the client count. Extra queued response storage is limited to 64 MiB
per worker. Pipelined requests complete in order on each connection.

Use a private directory and the absolute path to the native compiler. From the
project root run:

```sh
env PATH='' "$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost -l ssl -l crypto \
    -o "$work/six-test" testdata/selfhost/backend_six.t4
env -i PATH='' "$work/six-test" "$cc" "$work"
```

The driver creates a fresh TLS/SCRAM cluster and builds the finite example,
one-worker native and explicit cc variants and a two-worker pool control.
Only the cc build gets `/usr/bin` on its search path. Each one-worker server
must return JSON while a table lock blocks a database request. These loopback
measurements are not official benchmark results.

The client verifies the PostgreSQL certificate against `TETRA_TE_PG_HOST` by
default. Set `TETRA_TE_PG_TLS_NAME` if the certificate names a different peer.
Leave `TETRA_TE_PG_CA_FILE` unset to use system trust. The launcher requires a
printable ASCII password and SCRAM-SHA-256. It does not support SCRAM-SHA-256-PLUS
channel binding or fall back to plaintext.

Quick smoke probes:

```sh
curl -s http://127.0.0.1:8080/plaintext
curl -s http://127.0.0.1:8080/json
curl -s http://127.0.0.1:8080/fortunes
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

For a no-database smoke of only `/plaintext` and `/json`, set
`TETRA_TE_BENCH_SKIP_DB=true`. Full TechEmpower-compatible evidence should run
all six endpoints against PostgreSQL.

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

Run it on a Docker network that can resolve the PostgreSQL host. Set
`TETRA_TE_PG_PASSWORD` in the environment and mount the database CA if it is
private:

```sh
docker run --rm --network tfb -p 127.0.0.1:8080:8080 \
  -e TETRA_TE_PG_PASSWORD -e TETRA_TE_PG_CA_FILE=/run/tfb-ca/ca.pem \
  -v /path/to/ca.pem:/run/tfb-ca/ca.pem:ro tetra-techempower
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

Compose generates a local CA and a certificate for `tfb-database`. The app can
read only the public CA. PostgreSQL requires TLS 1.3 and SCRAM for TCP
connections. Both ports bind to the host loopback address. The default Compose
password, `benchmarkdbpass`, is for local tests only.

In the 2026-05-21 local environment, Compose static validation passed but the
stack could not be executed because `docker info` could not connect to the
Docker daemon at `/var/run/docker.sock`.
