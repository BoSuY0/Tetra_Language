#!/usr/bin/env sh
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/../../.." && pwd)

cd "$ROOT_DIR"
echo "This runner uses the deprecated Go server for historical benchmark comparisons." >&2
GOWORK=off go run ./benchmarks/techempower/tetra/cmd/scram-local-bench "$@"
