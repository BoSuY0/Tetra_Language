#!/usr/bin/env sh
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/../../.." && pwd)

: "${TETRA_TE_HOST:=127.0.0.1}"
: "${TETRA_TE_PORT:=8080}"
: "${TETRA_TE_WORKERS:=}"
: "${TETRA_TE_PG_HOST:=localhost}"
: "${TETRA_TE_PG_PORT:=5432}"
: "${TETRA_TE_PG_USER:=benchmarkdbuser}"
: "${TETRA_TE_PG_DATABASE:=hello_world}"
: "${TETRA_TE_PG_PASSWORD:=}"
: "${TETRA_TE_PG_POOL:=}"

export TETRA_TE_HOST
export TETRA_TE_PORT
export TETRA_TE_WORKERS
export TETRA_TE_PG_HOST
export TETRA_TE_PG_PORT
export TETRA_TE_PG_USER
export TETRA_TE_PG_DATABASE
export TETRA_TE_PG_PASSWORD
export TETRA_TE_PG_POOL

cd "$ROOT_DIR"
if [ -z "$TETRA_TE_PG_PASSWORD" ]; then
  echo "Set TETRA_TE_PG_PASSWORD for PostgreSQL SCRAM authentication." >&2
  exit 2
fi
if [ ! -x ./tetra ]; then
  echo "Build ./tetra with bash scripts/dev/bootstrap.sh first." >&2
  exit 1
fi

mkdir -p .cache/techempower
build_dir=$(mktemp -d .cache/techempower/build-XXXXXXXX)
cleanup() {
  rm -f -- "$build_dir/server"
  rmdir -- "$build_dir"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
env -u TETRA_TE_PG_PASSWORD ./tetra build -target linux-x64 -release -linker cc -l ssl -l crypto \
  -o "$build_dir/server" benchmarks/techempower/tetra/native/server.tetra >&2
mv -f -- "$build_dir/server" .cache/techempower/server
trap - EXIT HUP INT TERM
rmdir -- "$build_dir"
exec .cache/techempower/server
