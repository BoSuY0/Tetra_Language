#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

require_clean=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --require-clean)
      require_clean=1
      ;;
    -h | --help)
      cat <<'USAGE'
Usage: bash scripts/ci/preflight-fast.sh [--require-clean]

Fast (~10-15s) pre-gate to run before heavy canonical suites (scripts/ci/test.sh):
- gofmt check on tracked/untracked Go files
- line-length validator (--max 100)
- ./tetra fmt --check on changed .t4/.tetra files under lib/ and examples/
- dependency rules, runtime trust tests, and a compiled CLI run check
- optional clean working-tree check (--require-clean)
USAGE
      exit 0
      ;;
    *)
      echo "preflight-fast.sh: unknown option $1" >&2
      exit 2
      ;;
  esac
  shift
done

export GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1
export GOTELEMETRY=off
if [[ -f "$repo_root/.git" && " ${GOFLAGS:-} " != *" -buildvcs="* ]]; then
  export GOFLAGS="${GOFLAGS:+${GOFLAGS} }-buildvcs=false"
fi

mkdir -p -- "$repo_root/.cache"
shm_avail_kb=0
if [[ -d /dev/shm && -w /dev/shm ]] && command -v df >/dev/null 2>&1; then
  shm_avail_kb="$(df -Pk /dev/shm 2>/dev/null | awk 'NR==2 {print $4}')"
fi
if [[ "${shm_avail_kb:-0}" -ge 2097152 && "${TETRA_CI_NO_SHM:-0}" != 1 ]]; then
  tmp_dir="$(mktemp -d "/dev/shm/tetra-ci-preflight-XXXXXXXX")"
else
  tmp_dir="$(mktemp -d "$repo_root/.cache/ci-preflight-XXXXXXXX")"
fi
cleanup_preflight_tmp() {
  rm -rf -- "$tmp_dir"
}
trap cleanup_preflight_tmp EXIT
caller_gocache="${GOCACHE:-}"
export GOCACHE="${GOCACHE:-"$repo_root/.cache/ci-go-build"}"
export GOTMPDIR="${GOTMPDIR:-"$tmp_dir/go-tmp"}"
export TMPDIR="${TMPDIR:-"$tmp_dir"}"
mkdir -p -- "$GOCACHE" "$GOTMPDIR" "$TMPDIR"
if [[ -z "${GOCACHEPROG:-}" && -z "$caller_gocache" && "${TETRA_GOCACHEPROG:-1}" != 0 ]]; then
  if gocacheprog_bin="$(command -v tetra-gocacheprog 2>/dev/null)"; then
    export GOCACHEPROG="$gocacheprog_bin"
  elif [[ -x "${HOME:-}/.local/bin/tetra-gocacheprog" ]]; then
    export GOCACHEPROG="$HOME/.local/bin/tetra-gocacheprog"
  fi
fi

go_bin_dir="$(go env GOROOT)/bin"
export PATH="$go_bin_dir:$PATH"
gofmt_bin="$go_bin_dir/gofmt"

# 1. Go formatting
unformatted="$(
  git ls-files -z --cached --others --exclude-standard '*.go' |
    while IFS= read -r -d '' path; do
      case "${path#./}" in
        compiler/driver/buildnative/surface_*_object_generated.go) continue ;;
      esac
      [[ -f "$path" ]] && printf '%s\0' "$path"
    done |
    xargs -0 -r "$gofmt_bin" -l
)"
if [[ -n "$unformatted" ]]; then
  echo "preflight-fast: unformatted Go files:" >&2
  printf '%s\n' "$unformatted" >&2
  exit 1
fi

# 2. Line-length gate
go run -buildvcs=false -ldflags="-s -w" ./tools/cmd/validate/line-length \
  --max 100 \
  --baseline tools/cmd/validate/line-length/baseline.json

# 3. Tetra source formatting for changed lib/examples files
if [[ -x "$repo_root/tetra" ]]; then
  mapfile -d '' changed_tetra < <(
    git status --porcelain -z -- lib examples 2>/dev/null |
      awk -v RS='\0' '{
        p = substr($0, 4)
        if (p ~ /\.(t4|tetra)$/) printf "%s\0", p
      }'
  )
  existing_tetra=()
  for f in "${changed_tetra[@]}"; do
    [[ -f "$f" ]] && existing_tetra+=("$f")
  done
  if (( ${#existing_tetra[@]} > 0 )); then
    "$repo_root/tetra" fmt --check "${existing_tetra[@]}"
  fi
fi

# 4. Architecture, structure, runtime trust, and one native CLI execution
go run -p=4 -buildvcs=false ./tools/cmd/dep-lint
go test -p=4 -buildvcs=false \
  ./tools/cmd/dep-lint \
  ./tools/internal/repocmd/validate-targets \
  ./tools/scriptstest/structure \
  ./compiler/runtime/runtimeobjecttrust
go test -p=4 -buildvcs=false ./cli/internal/cmd \
  -run '^TestRunFlagsForwardLiteralProgramArguments$' -count=1

# 5. Clean worktree reminder / enforcement
dirty="$(git status --porcelain)"
if [[ -n "$dirty" ]]; then
  if [[ "$require_clean" == 1 ]]; then
    echo "preflight-fast: working tree is not clean (commit before final gate)" >&2
    exit 1
  fi
  echo "preflight-fast: note: working tree has uncommitted changes (commit before final gate)"
fi

echo "preflight-fast: OK"
