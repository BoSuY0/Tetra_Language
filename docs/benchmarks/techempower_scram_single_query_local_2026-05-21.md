# TechEmpower SCRAM Local Evidence - 2026-05-21

Status: pass for local DB-backed TechEmpower-compatible validation.

This is local harness evidence, not an official TechEmpower publication. The
runner builds the Tetra server and benchmark harness in release mode, starts a
real PostgreSQL 16.9 process from embedded PostgreSQL binaries, rewrites
`pg_hba.conf` to require `scram-sha-256`, seeds the TechEmpower `hello_world`
schema, validates all six endpoints semantically, and runs release benchmark
matrices.

Environment:

- local time: `2026-05-21T16:47:20+03:00` for the 60s `/db` matrix
- UTC time: `2026-05-21T13:47:20Z` for the 60s `/db` matrix
- host: `tetra-4`
- OS/kernel: Linux `7.0.5-2-cachyos` x86_64
- Go: `go1.26.3-X:nodwarf5 linux/amd64`
- git head: `be39ab2ab4e1`
- git worktree: dirty
- Tetra app: release binary built with `go build -trimpath -ldflags=-s -w`
- Benchmark harness: release binary built with `go build -trimpath -ldflags=-s -w`
- PostgreSQL: 16.9.0, local loopback, `password_encryption=scram-sha-256`
- User/database: `benchmarkdbuser` / `hello_world`
- Auth evidence: role password verifier prefix `SCRAM-SHA-256`
- Seed evidence: `World=10000`, `Fortune=12`
- Pool size: `TETRA_TE_PG_POOL=64`

Primary 60s `/db` command:

```sh
benchmarks/techempower/tetra/run-scram-local-bench.sh \
  --duration 60s \
  --warmup 10s \
  --soak 120s \
  --repeats 1 \
  --levels 8:8,16:16 \
  --worker-levels 1,2 \
  --endpoints db \
  --semantic-requests 64 \
  --semantic-concurrency 8 \
  --workers 1 \
  --pool 64 \
  --semantic-report docs/benchmarks/techempower_scram_single_query_local_report.json \
  --matrix-report docs/benchmarks/techempower_scram_single_query_matrix_local_report.json
```

Endpoint matrix command:

```sh
benchmarks/techempower/tetra/run-scram-local-bench.sh \
  --duration 60s \
  --warmup 5s \
  --repeats 1 \
  --levels 8:8 \
  --worker-levels 2 \
  --endpoints queries,updates,fortunes \
  --semantic-requests 32 \
  --semantic-concurrency 4 \
  --workers 2 \
  --pool 64 \
  --semantic-report reports/techempower/tetra-scram-endpoints-semantic-benchmark.json \
  --matrix-report docs/benchmarks/techempower_scram_endpoint_matrix_local_report.json
```

Durable reports:

```sh
docs/benchmarks/techempower_scram_single_query_local_report.json
docs/benchmarks/techempower_scram_single_query_matrix_local_report.json
docs/benchmarks/techempower_scram_endpoint_matrix_local_report.json
```

Semantic report:

- generated at: `2026-05-21T16:47:20+03:00`
- endpoints: `/plaintext`, `/json`, `/db`, `/queries?queries=2`,
  `/updates?queries=2`, `/fortunes`
- requests: 384
- successes: 384
- failures: 0
- each endpoint records `observed_content_type` and `semantic_checks`

Semantic probe evidence in the matrix report:

- `/plaintext`: status, `text/plain` body, `Date`, and `Server` headers.
- `/json`: JSON object shape and content type.
- `/db`: response matched a real PostgreSQL `World` row.
- `/queries`: `queries` parameter clamps to `1..500`.
- `/updates`: response values persisted back into PostgreSQL.
- `/fortunes`: request-time Fortune insertion, HTML escaping, and sorted order.

Observed `/db` Single Query matrix:

- **workers:** 1
  - **concurrency:** 8
  - **connections:** 8
  - **repeat:** 1
  - **requests:** 1108444
  - **failures:** 0
  - **rps:** 18473.87478037671
  - **avg ms:** 0.4319324313470054
  - **p50 ms:** 0.382641
  - **p90 ms:** 0.677937
  - **p95 ms:** 0.803452
  - **p99 ms:** 1.124632
  - **p99.9 ms:** 1.764247
  - **max ms:** 16.875712
  - **RSS KB:** 14092
  - **FD:** 132

- **workers:** 1
  - **concurrency:** 16
  - **connections:** 16
  - **repeat:** 1
  - **requests:** 1172117
  - **failures:** 0
  - **rps:** 19535.0510947854
  - **avg ms:** 0.8179399507736856
  - **p50 ms:** 0.72013
  - **p90 ms:** 1.220962
  - **p95 ms:** 1.452921
  - **p99 ms:** 2.309208
  - **p99.9 ms:** 4.76986
  - **max ms:** 25.375004
  - **RSS KB:** 14256
  - **FD:** 148

- **workers:** 2
  - **concurrency:** 8
  - **connections:** 8
  - **repeat:** 1
  - **requests:** 2347648
  - **failures:** 0
  - **rps:** 39122.4630959888
  - **avg ms:** 0.20354224388749934
  - **p50 ms:** 0.184287
  - **p90 ms:** 0.340789
  - **p95 ms:** 0.405096
  - **p99 ms:** 0.591746
  - **p99.9 ms:** 0.935977
  - **max ms:** 13.708611
  - **RSS KB:** 15192
  - **FD:** 20

- **workers:** 2
  - **concurrency:** 16
  - **connections:** 16
  - **repeat:** 1
  - **requests:** 2666178
  - **failures:** 0
  - **rps:** 44435.284989964974
  - **avg ms:** 0.35919239768125005
  - **p50 ms:** 0.338973
  - **p90 ms:** 0.537602
  - **p95 ms:** 0.632137
  - **p99 ms:** 0.843595
  - **p99.9 ms:** 1.275039
  - **max ms:** 5.602574
  - **RSS KB:** 15008
  - **FD:** 36

Matrix summary: 7294387 total `/db` requests, 0 failures, best run
44435.284989964974 rps, worst p99 2.309208 ms, worst p99.9 4.76986 ms.

Soak evidence:

- endpoint: `/db`
- duration: 120s
- requests: 2194528
- failures: 0
- rps: 18287.698915731577
- avg latency: 0.43638156438878883 ms
- p99: 1.113969 ms
- p99.9: 1.622909 ms
- max: 4.45315 ms
- RSS start/end: 14256 KB / 14244 KB
- open sockets after shutdown: 0
- shutdown clean: true

Additional 60s endpoint matrix:

- **endpoint:** `/queries?queries=2`
  - **workers:** 2
  - **concurrency:** 8
  - **requests:** 1180000
  - **failures:** 0
  - **rps:** 19665.706007744328
  - **avg ms:** 0.40562214076694914
  - **p99 ms:** 1.523879
  - **p99.9 ms:** 5.657515
  - **max ms:** 17.428599

- **endpoint:** `/updates?queries=2`
  - **workers:** 2
  - **concurrency:** 8
  - **requests:** 661365
  - **failures:** 0
  - **rps:** 11021.61024830387
  - **avg ms:** 0.7244700978672897
  - **p99 ms:** 2.7451
  - **p99.9 ms:** 8.281976
  - **max ms:** 21.288297

- **endpoint:** `/fortunes`
  - **workers:** 2
  - **concurrency:** 8
  - **requests:** 1199025
  - **failures:** 0
  - **rps:** 19982.058293634254
  - **avg ms:** 0.39914159810929717
  - **p99 ms:** 1.180501
  - **p99.9 ms:** 3.338541
  - **max ms:** 11.85496

Docker status:

- `docker info` failed with
  `dial unix /var/run/docker.sock: connect: no such file or directory`.
- `docker compose -f benchmarks/techempower/tetra/docker-compose.yml config`
  passed.
- `docker compose -f benchmarks/techempower/tetra/docker-compose.yml --profile benchmark config`
  passed.
- The Compose stack was not executed because the Docker daemon was not
  reachable in this environment.

Limitations:

- This is local harness evidence, not an official TechEmpower publication.
- Docker Compose packaging is statically valid but was not executed because the
  Docker daemon was not reachable.
- The endpoint matrix covers `/queries`, `/updates`, and `/fortunes` at one
  worker/concurrency level; expand it before making competitive claims.
- No mature external baseline was run in this environment.
- SCRAM-SHA-256-PLUS channel binding and SASLprep for non-ASCII credentials
  remain unsupported.
