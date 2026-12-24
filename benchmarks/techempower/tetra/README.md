# Tetra TechEmpower-Compatible Web Benchmark

This directory contains the local TechEmpower-compatible packaging for the
in-repo Tetra web runtime.

It is not an official upstream TechEmpower submission yet. The upstream
FrameworkBenchmarks repository was archived in March 2026, and official
submission/round mechanics may require a fork-specific review path.

The native server and Docker image serve `/plaintext` and `/json` in Tetra on Linux x86-64.
Database clients are separate packages, so the endpoints that need PostgreSQL are not part of
it. The suite `backend_six` of the test core checks the executable, including HTTP pipelining.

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

The port binds to the host loopback address.

In the 2026-05-21 local environment, Compose static validation passed but the
stack could not be executed because `docker info` could not connect to the
Docker daemon at `/var/run/docker.sock`.
