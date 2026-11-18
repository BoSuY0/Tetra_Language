#!/usr/bin/env bash
set -euo pipefail
export PATH=/usr/bin:/bin

preflight_only=0
if (( $# == 1 )) && [[ "$1" == --preflight-only ]]; then
  preflight_only=1
elif (( $# != 0 )); then
  echo "standalone static V2: only --preflight-only is accepted" >&2
  exit 2
fi

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
repo_root="$(cd "$script_dir/../.." && pwd -P)"
cd "$repo_root"
if [[ ! -f go.work || ! -f go.work.sum ]]; then
  echo "standalone static V2: repository workspace metadata is missing" >&2
  exit 1
fi
if [[ ! -d "$repo_root/.cache" || -L "$repo_root/.cache" ]]; then
  echo "standalone static V2: repository .cache must be a real directory" >&2
  exit 1
fi

task_dir="$(mktemp -d "$repo_root/.cache/rtm-standalone-static-v2.XXXXXXXX")"
mkdir -p "$task_dir/workspace" "$task_dir/gotmp" \
  "$task_dir/tmp" "$task_dir/gomodcache" "$task_dir/gopath" "$task_dir/toolchain" \
  "$task_dir/source-view"

# The verifier can provide one persistent Go build cache. Keep the path seen
# by the generator inside its private task directory, as its contract requires.
shared_go_cache="${TETRA_STANDALONE_STATIC_V2_GOCACHE:-}"
if [[ -z "$shared_go_cache" ]]; then
  mkdir -- "$task_dir/gocache"
else
  cache_owner="$repo_root"
  if [[ "$repo_root" =~ ^(.+)/\.cache/v/[^/]+$ ]]; then
    cache_owner="${BASH_REMATCH[1]}"
  fi
  if [[ "$shared_go_cache" != /* || ! -d "$shared_go_cache" ]]; then
    echo "standalone static V2: shared Go cache must be an existing absolute directory" >&2
    exit 1
  fi
  shared_go_cache="$(realpath -e -- "$shared_go_cache")"
  if [[ "$shared_go_cache/" != "$cache_owner/.cache/"* ]]; then
    echo "standalone static V2: shared Go cache must stay inside the repository cache" >&2
    exit 1
  fi
  ln -s -- "$shared_go_cache" "$task_dir/gocache"
fi

live_metadata=(
  go.work go.work.sum go.mod go.sum
  compiler/go.mod compiler/go.sum
  cli/go.mod cli/go.sum
  tools/go.mod tools/go.sum
)
hash_live_metadata() {
  local path
  for path in "${live_metadata[@]}"; do
    if [[ -f "$path" ]]; then
      sha256sum -- "$path"
    elif [[ ! -e "$path" ]]; then
      printf 'MISSING  %s\n' "$path"
    else
      printf 'INVALID  %s\n' "$path"
      return 1
    fi
  done
}
hash_live_metadata > "$task_dir/live-metadata-before.sha256"

finish() {
  local status=$?
  trap - EXIT
  set +e
  hash_live_metadata > "$task_dir/live-metadata-after.sha256"
  if ! cmp -s "$task_dir/live-metadata-before.sha256" "$task_dir/live-metadata-after.sha256"; then
    echo "standalone static V2: live workspace/module metadata changed; inspect $task_dir" >&2
    diff -u "$task_dir/live-metadata-before.sha256" "$task_dir/live-metadata-after.sha256" >&2
    status=1
  fi
  if [[ -n "${source_view_before:-}" &&
    "$(sha256sum -- "$source_view" "$source_stub")" != "$source_view_before" ]]; then
    echo "standalone static V2: task-local source view changed; inspect $task_dir" >&2
    status=1
  fi
  if (( status != 0 )); then
    echo "standalone static V2: failed; retained task cache: $task_dir" >&2
  fi
  exit "$status"
}
trap finish EXIT

{
  printf 'go 1.26.0\n\nuse (\n'
  printf '\t%s\n' "$repo_root" "$repo_root/compiler" "$repo_root/cli" "$repo_root/tools"
  printf ')\n'
} > "$task_dir/workspace/go.work"
cp -- go.work.sum "$task_dir/workspace/go.work.sum"

# Go must never compile a prior generated pin as generator authority. The
# overlay is the same for the outer preflight, outer go run, and inner lists.
# Its task-unique paths are checked, while the inert bytes have a canonical
# repository-relative identity in the V2 producer closure.
if [[ ! "$repo_root" =~ ^/[A-Za-z0-9_./-]+$ || ! "$task_dir" =~ ^/[A-Za-z0-9_./-]+$ ]]; then
  echo "standalone static V2: path cannot be encoded in the exact Go overlay" >&2
  exit 1
fi
source_view="$task_dir/source-view/overlay.json"
source_stub="$task_dir/source-view/inert_generated.go"
printf 'package runtimeobjecttrust\n\n' > "$source_stub"
printf 'var embeddedLinuxX64StandaloneStaticManifestBytesV2 []byte\n' >> "$source_stub"
printf 'var embeddedLinuxX64StandaloneStaticManifestDigestV2 [32]byte\n' >> "$source_stub"
printf 'var embeddedLinuxX64StandaloneStaticGeneratorSourceDigestV2 [32]byte\n' >> "$source_stub"
printf 'var embeddedLinuxX64StandaloneStaticProducerSetDigestV2 [32]byte\n' >> "$source_stub"
printf 'var embeddedLinuxX64StandaloneStaticDeclarationsV2 %s\n' \
  '[]embeddedDeclarationRecordV1' >> "$source_stub"
printf '{"Replace":{"%s":"%s"}}\n' \
  "$repo_root/compiler/internal/runtimeobjecttrust/generated_linux_x64_standalone_static_v2.go" \
  "$source_stub" > "$source_view"
source_view_before="$(sha256sum -- "$source_view" "$source_stub")"

seed_cache="${TETRA_STANDALONE_STATIC_V2_SEED_CACHE:-${GOMODCACHE:-${GOPATH:-$HOME/go}/pkg/mod}}"
if [[ ! "$seed_cache" = /* || ! -d "$seed_cache/cache/download" ]]; then
  echo "standalone static V2: an existing local module download cache is required" >&2
  exit 1
fi
toolchain_zip="$seed_cache/cache/download/golang.org/toolchain/@v/v0.0.1-go1.26.5.linux-amd64.zip"
if [[ ! -f "$toolchain_zip" || -L "$toolchain_zip" ]]; then
  echo "standalone static V2: pinned local Go toolchain archive is absent" >&2
  exit 1
fi
if [[ "$(sha256sum -- "$toolchain_zip")" != \
  "fa1f92e41b70c6649bd78b1ab98b940f19adf3e71aeb0bcb5a177bcc25699df5  $toolchain_zip" ]]; then
  echo "standalone static V2: pinned local Go toolchain archive changed" >&2
  exit 1
fi
unzip -q "$toolchain_zip" -d "$task_dir/toolchain"
go_bin="$task_dir/toolchain/golang.org/toolchain@v0.0.1-go1.26.5.linux-amd64/bin/go"
if [[ ! -f "$go_bin" || "$(sha256sum -- "$go_bin")" != \
  "8da5fd321795754b994c64e3eb8a5a14ff47bd285559a7e876f3c79abafc67f9  $go_bin" ]]; then
  echo "standalone static V2: extracted Go binary differs from pinned bytes" >&2
  exit 1
fi

go_proxy="off"
run_go() {
  env -i \
    PATH=/usr/bin:/bin \
    GOWORK="$task_dir/workspace/go.work" \
    GOCACHE="$task_dir/gocache" \
    GOTMPDIR="$task_dir/gotmp" \
    TMPDIR="$task_dir/tmp" \
    GOMODCACHE="$task_dir/gomodcache" \
    GOPATH="$task_dir/gopath" \
    GOENV=off GOTOOLCHAIN=local GOEXPERIMENT=nodwarf5 \
    GOTELEMETRY=off GOFLAGS=-p=1 GO111MODULE=on \
    GOOS=linux GOARCH=amd64 GOAMD64=v1 CGO_ENABLED=0 \
    GOSUMDB=off GOPROXY="$go_proxy" \
    "$go_bin" "$@"
}

version="$(run_go version)"
if [[ "$version" != 'go version go1.26.5 linux/amd64' ]]; then
  echo "standalone static V2: pinned Go 1.26.5 is unavailable: $version" >&2
  exit 1
fi

go_proxy="file://$seed_cache/cache/download"
run_go list -mod=readonly -overlay="$source_view" -m all > "$task_dir/selected-modules.txt"
run_go list -mod=readonly -overlay="$source_view" -deps -buildvcs=false \
  ./compiler/cmd/generate-runtime-object-trust-standalone-static-v2-internal ./compiler \
  > "$task_dir/selected-packages.txt"
mod_count="$(find "$task_dir/gomodcache/cache/download" -type f -name '*.mod' | wc -l)"
info_count="$(find "$task_dir/gomodcache/cache/download" -type f -name '*.info' | wc -l)"
list_count="$(find "$task_dir/gomodcache/cache/download" -type f -name list | wc -l)"
zip_count="$(find "$task_dir/gomodcache/cache/download" -type f -name '*.zip' | wc -l)"
ziphash_count="$(find "$task_dir/gomodcache/cache/download" -type f -name '*.ziphash' | wc -l)"
decoder_zip="$task_dir/gomodcache/cache/download/golang.org/x/arch/@v/v0.31.0.zip"
if [[ "$mod_count" -ne 187 || "$info_count" -ne 165 || "$list_count" -ne 165 ||
  "$zip_count" -ne 1 || "$ziphash_count" -ne 1 || ! -f "$decoder_zip" ||
  "$(sha256sum -- "$decoder_zip")" != \
  "2abf5781a8ed4e0665818bc4a67ac5e83dcac92a7303f1548c8b88e53924e5ed  $decoder_zip" ]]; then
  echo "standalone static V2: offline module seed differs from pinned graph inputs" >&2
  exit 1
fi
go_proxy=off
if [[ "$(sha256sum -- "$source_view" "$source_stub")" != "$source_view_before" ]]; then
  echo "standalone static V2: source view changed during preflight" >&2
  exit 1
fi
hash_live_metadata > "$task_dir/live-metadata-before-generation.sha256"
if ! cmp -s "$task_dir/live-metadata-before.sha256" \
  "$task_dir/live-metadata-before-generation.sha256"; then
  echo "standalone static V2: Go preflight changed live module metadata" >&2
  exit 1
fi
if (( preflight_only )); then
  echo "standalone static V2: offline preflight passed; no generated output was written"
  echo "standalone static V2: retained task cache: $task_dir"
  exit 0
fi

run_go run -mod=readonly -overlay="$source_view" \
  ./compiler/cmd/generate-runtime-object-trust-standalone-static-v2-internal \
  --target=linux-x64 \
  --out-go=compiler/internal/runtimeobjecttrust/generated_linux_x64_standalone_static_v2.go \
  --inventory=docs/contracts/runtime/runtime-object-trust-manifest.standalone-static.v2.json

sha256sum -- \
  compiler/internal/runtimeobjecttrust/generated_linux_x64_standalone_static_v2.go \
  docs/contracts/runtime/runtime-object-trust-manifest.standalone-static.v2.json \
  > "$task_dir/generated-outputs.sha256"
cat "$task_dir/generated-outputs.sha256"
echo "standalone static V2: retained task cache: $task_dir"
