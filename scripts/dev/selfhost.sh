#!/usr/bin/env bash
set -euo pipefail
# Verify a clean bootstrap from Tetra source. Never use a partial compiler as a fallback.

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo"
output=
reference_seed=
case "$#:${1:-}" in
  0:) ;;
  2:-o)
    output=$2
    if [[ -z $output || -e $output || -L $output || ! -d $(dirname -- "$output") ]]; then
      echo "Expected a new output file in an existing directory: $output" >&2
      exit 2
    fi
    ;;
  2:--reference)
    [[ -n $2 ]] || exit 2
    reference_seed=$2
    ;;
  *)
    echo "Usage: bash scripts/dev/selfhost.sh [-o NEW_FILE | --reference GO_CLI]" >&2
    exit 2
    ;;
esac
if [[ $(uname -sm) != 'Linux x86_64' ]]; then
  echo "The native compiler host is Linux x86-64." >&2
  exit 2
fi

umask 077
mkdir -p "$repo/.cache"
work="$(mktemp -d "$repo/.cache/selfhost-XXXXXXXX")"
temporary=
cleanup() {
  if [[ -n $temporary ]]; then
    rm -f -- "$temporary"
  fi
  if [[ "$work" == "$repo"/.cache/selfhost-???????? && ! -L "$work" ]]; then
    rm -rf -- "$work"
  fi
}
trap cleanup EXIT
mkdir "$work"/{tmp,cache,stage1,stage2,stage3,empty}
export TMPDIR="$work/tmp" XDG_CACHE_HOME="$work/cache"
stage0="$work/tetra-seed"
stage1="$work/stage1/tetra"
stage2="$work/stage2/tetra"
stage3="$work/stage3/tetra"

# Inspect the exact private copy that will run. Go may enter the reference
# lane explicitly, but never through an old ./tetra or a native seed override.
inspect_native() {
  LC_ALL=C readelf -WhlS -- "$1" > "$work/segments"
  if ! grep -Eq 'Machine: +Advanced Micro Devices X86-64' "$work/segments" ||
     ! grep -Eq 'Class: +ELF64' "$work/segments" ||
     ! grep -Eq 'LOAD .* R E ' "$work/segments" ||
     ! grep -Eq 'LOAD .* RW ' "$work/segments" ||
     grep -Eq 'INTERP|DYNAMIC|RWE|\.go\.buildinfo|\.gopclntab|\.note\.go\.' "$work/segments"; then
    echo "Expected a static native Linux x86-64 compiler with separate code and data." >&2
    exit 1
  fi
}

bundled_seed() {
  local assets="$repo/tetra-compiler/seed"
  local packed raw file
  {
    read -r packed file
    [[ $packed =~ ^[0-9a-f]{64}$ && $file == linux-x64.gz ]]
    read -r raw file
    [[ $raw =~ ^[0-9a-f]{64}$ && $file == linux-x64 ]]
  } < "$assets/linux-x64.sha256"
  cp -- "$assets/linux-x64.gz" "$work/linux-x64.gz"
  printf '%s  %s\n' "$packed" "$work/linux-x64.gz" | sha256sum -c --status - || {
    echo "bootstrap: compressed seed checksum mismatch" >&2
    exit 1
  }
  gzip -dc -- "$work/linux-x64.gz" > "$stage0"
  printf '%s  %s\n' "$raw" "$stage0" | sha256sum -c --status - || {
    echo "bootstrap: native seed checksum mismatch" >&2
    exit 1
  }
  chmod 700 "$stage0"
}

native() {
  timeout 30s env PATH="$work/empty" "$@"
}

unset TETRA_SELFHOST_SEED_TYPE
seed="${reference_seed:-${TETRA_STAGE0:-}}"
if [[ -n $seed ]]; then
  if [[ ! -f $seed || ! -x $seed ]]; then
    echo "Expected an executable compiler seed: $seed" >&2
    exit 2
  fi
  cp -- "$seed" "$stage0"
  chmod 700 "$stage0"
else
  bundled_seed
fi

if [[ -n $reference_seed ]]; then
  LC_ALL=C readelf -SW -- "$stage0" > "$work/reference-sections"
  if ! grep -Fq '.go.buildinfo' "$work/reference-sections"; then
    echo "Expected a Go CLI for --reference-check." >&2
    exit 2
  fi
  mkdir "$work"/{go,gotmp}
  export GOCACHE="$work/go" GOTMPDIR="$work/gotmp" GOMAXPROCS=4
  echo "Bootstrap: Go reference"
  "$stage0" build --memory-runtime-v2 -o "$stage1" tetra-compiler
else
  inspect_native "$stage0"
  export TETRA_SELFHOST_SEED_TYPE=native
  echo "Bootstrap: native Tetra"
  native "$stage0" build --memory-runtime-v2 -I . -o "$stage1" tetra-compiler
fi

# Neither Go nor a system assembler or linker may be on the child PATH.
inspect_native "$stage1"
native "$stage1" build --bundle-toolchain -I . tetra-compiler -o "$stage2"
inspect_native "$stage2"
native "$stage2" build --bundle-toolchain -I . tetra-compiler -o "$stage3"
cmp "$stage2" "$stage3"
sha256sum "$stage1" "$stage2" "$stage3"
native "$stage3" check -I . tetra-compiler
native "$stage2" build testdata/selfhost/recursive.t4 -o "$work/recursive"
native "$work/recursive" > "$work/result"
grep -Fxq 'native recursion' "$work/result"
native "$stage2" test examples/cli/smoke/basic/tooling_tests.tetra > "$work/tests"
grep -Fxq 'PASS math' "$work/tests"
if [[ -n $output ]]; then
  # Stage the verified bytes on the destination filesystem. Link without replacement,
  # including when another process creates the output while we bootstrap.
  temporary="$(mktemp -- "$(dirname -- "$output")/.tetra-native-XXXXXXXX")"
  cp -- "$stage2" "$temporary"
  chmod 755 "$temporary"
  cmp "$stage2" "$temporary"
  ln -T -- "$temporary" "$output"
  echo "Built native compiler: $output"
  exit 0
fi
native "$stage2" build examples/cli/smoke/basic/hello.tetra -o "$work/hello"
native "$work/hello" > "$work/result"
grep -Fxq 'Hello from Tetra!' "$work/result"
status=0
native "$stage2" test testdata/selfhost/isolation.t4src > "$work/tests" || status=$?
test "$status" == 1
cat > "$work/expected" <<'EOF'
PASS write
PASS fresh
expect failed: state == 1
stacktrace:
  mismatch (testdata/selfhost/isolation.t4src:13:5)
FAIL mismatch (exit code 1)
test entry: __tetra_test_2_mismatch (testdata/selfhost/isolation.t4src:12)
PASS last
Tetra tests: 3/4 passed
EOF
cmp "$work/tests" "$work/expected"
native "$stage2" run -I . testdata/selfhost/transfer.t4 <<< Tetra > "$work/transfer"
printf 'Te' > "$work/expected"
cmp "$work/transfer" "$work/expected"
printf x | native "$stage2" run -I . -O3 testdata/selfhost/descriptor.t4
check_exit() {
  local expected="$1" sample="$2" actual=0
  native "$stage2" run -I . -O3 "examples/cli/$sample.tetra" || actual=$?
  test "$actual" == "$expected"
}
check_exit 42 core/platform/core_net_smoke
check_exit 42 core/memory/core_capability_smoke
check_exit 123 memory/raw/mmio_smoke
check_exit 66 memory/raw/ctx_switch_sysv_smoke
native "$stage2" build -O3 -I . --target windows-x64 \
  examples/cli/memory/raw/ctx_switch_win64_smoke.tetra -o "$work/context.exe"
for sample in outcomes nested_try optional_chain ranges portable_values dynamic_islands \
  initialization \
  array_values inline_records checked_numbers vectors actor_results; do
  native "$stage2" run -O3 "testdata/selfhost/$sample.t4"
done
# The immediate reap assumes a cooperative turn. actor_capacity.mjs also runs this
# fixture with automatic and dual workers, checking exit before the nonblocking reap.
native "$stage2" run -O3 --actor-workers=1 testdata/selfhost/actor_state.t4
native "$stage2" run -I . -O3 examples/cli/numerics/scalar_arithmetic.tetra
native "$stage2" run -I . -O3 examples/cli/stdlib/math_real.tetra
native "$stage2" run -O3 testdata/selfhost/intervals.t4
services=examples/services/microservices
for sample in net/backend_net_epoll_lifecycle net/backend_net_port_bounds_guard \
  misc/backend_memory_io_buffer misc/backend_slice_capability_window; do
  native "$stage2" run -I . -O3 "$services/backend/${sample}_service.tetra"
done
for sample in compiler/generics/generic_typed_error compiler/optionals/generic_optional_router \
  memory/slices/memory_slice_optional memory/islands/core/island_cache_pool; do
  native "$stage2" run -O3 -I . "$services/${sample}_service.tetra"
done
for sample in protocol_extension interface_jobs island_generic async_throw_generic_resource \
  callable callable_return throwing_callable; do
  native "$stage2" run -O3 -I . "$services/compiler_${sample}_pack/app/main.tetra"
done
native "$stage2" run -O3 -I . examples/cli/core/memory/allocator.t4
native "$stage2" run -O3 testdata/selfhost/island_pages.t4
native "$stage2" build --fail-if-heap -O3 testdata/selfhost/frame_views.t4 -o "$work/views"
native "$work/views"
# A kernel without user shadow stacks returns 1 from both constructors.
status=0
reference=0
"$stage0" build -o "$work/token-seed" testdata/selfhost/shadow_token.t4
native "$work/token-seed" || reference=$?
native "$stage2" build testdata/selfhost/shadow_token.t4 -o "$work/token-self"
native "$work/token-self" || status=$?
[[ $status == "$reference" && ( $status == 0 || $status == 1 ) ]]
timeout 30s node testdata/selfhost/heap_views.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/managed.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/memory_runtime.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/lifetimes.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/actor_lifetimes.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/capabilities.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/reports.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/bounds.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/telemetry.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/tooling.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/usage.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/format.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/text_literals.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/literals.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/patterns.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/outcomes.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/imports.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/specialization.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/inspect.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/docs.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/maintenance.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/surface.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/surface_turns.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/packets.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/measurement.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/web_latency.mjs "$stage0" "$stage2" "$work"
for scenario in dev dev_morph dev_watch dev_present; do
  timeout 30s node "testdata/selfhost/$scenario.mjs" "$stage0" "$stage2" "$work"
done
timeout 45s node testdata/selfhost/tests.mjs "$stage0" "$stage2" "$work"
timeout 150s node testdata/selfhost/native_verify.mjs "$stage0" "$stage2" "$work"
timeout 240s node testdata/selfhost/native_affected.mjs "$stage0" "$stage2" "$work"
native "$stage2" build -I tetra-compiler -I . testdata/selfhost/native_history.t4 \
  -o "$work/native-history"
native "$stage2" build -I tetra-compiler -I . tools/native_verify/main.t4 -o "$work/native-verify"
for scenario in bisect retention limits property typed mutate performance scheduling \
  runners budget image units eviction cache-pressure costs reports gate instability workflow \
  affected experiments assets asset-profiles generation; do
  mkdir "$work/$scenario"
  if [[ $scenario == budget ]]; then
    cp -- testdata/selfhost/compiler_budget.t4src "$work/$scenario/"
  fi
  cp -- "$work/native-verify" "$work/$scenario/verify"
  timeout 240s env -C "$work/$scenario" PATH='' "$work/native-history" "$stage2" "$scenario"
done
timeout 60s node testdata/selfhost/modules.mjs "$stage0" "$stage2" "$work"
python3 -B scripts/tools/selfhost_assets.py
timeout 45s node testdata/selfhost/scaffold.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/project.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/workspace.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/eco.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/registry.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/hub.mjs "$stage0" "$stage2" "$work"
for sample in heap_lifetime heap_leaf heap_nested heap_iteration heap_workers \
    heap_fields field_inout island_ownership island_results raw_transfer temporary_release; do
  native "$stage2" build -I . -O3 "testdata/selfhost/$sample.t4" -o "$work/$sample"
  (ulimit -v 32768; native "$work/$sample")
done
native "$stage2" run -O3 --allocator=arena testdata/selfhost/heap_nested.t4
native "$stage2" run -O3 --allocator=arena testdata/selfhost/heap_iteration.t4
for sample in callable_globals generic_closures copy_into; do
  native "$stage2" run -O3 "testdata/selfhost/$sample.t4"
done
status=0
native "$stage2" run --memory-runtime-v2 examples/cli/memory/islands/islands_overflow.tetra \
  || status=$?
test "$status" == 70
for sample in flow/core_values generics/generic_values generics/ring_buffer \
  benchmarks/classic/awfy_closure_dispatch memory/safe_view/safe_view_actor_copy_boundary; do
  native "$stage2" run -O3 -I . "examples/cli/$sample.tetra"
done
for mode in -O0 -O3; do
  native "$stage2" run -I . "$mode" testdata/selfhost/copied_message.t4
  native "$stage2" run -I . "$mode" testdata/selfhost/closures.t4
  native "$stage2" run -I . "$mode" testdata/selfhost/storage.t4
  native "$stage2" run -I . "$mode" testdata/selfhost/fixed_width.t4
  native "$stage2" run -I . "$mode" testdata/selfhost/raw_slices.t4
  native "$stage2" run -I . "$mode" testdata/selfhost/atomic_heap.t4
  native "$stage2" run -I . "$mode" examples/services/network/ipv4_tcp_header.tetra
done
timeout 60s python3 -B testdata/selfhost/privacy.py "$stage0" "$stage2" "$work"
timeout 60s python3 -B testdata/selfhost/privacy.py "$stage2" "$stage2" "$work"
for sample in production_collections owned_vector owned_sort owned_hash owned_heap \
  format collection_growth sha256; do
  native "$stage2" run -I . -O3 "examples/cli/stdlib/$sample.tetra"
done
native "$stage2" build -I . examples/cli/stdlib/process.tetra -o "$work/process"
timeout 20s env -i -C "$work/empty" PATH= T6_K=inherited "$work/process"
native "$stage2" build -I . examples/cli/stdlib/buffered_io.tetra -o "$work/buffered"
mkdir "$work/files"
timeout 20s env -i -C "$work/files" PATH= "$work/buffered"
printf '\001\002\003' > "$work/expected"
cmp "$work/files/buf" "$work/expected"
for sample in channel_contention synchronization; do
  native "$stage2" build -O3 -I . -l c -l atomic "examples/cli/stdlib/$sample.tetra" \
    -o "$work/$sample"
  native "$work/$sample"
done
native "$stage2" build -I . examples/cli/stdlib/owned_text.tetra -o "$work/owned-text"
printf -v long_arg '%08192d' 0
native "$work/owned-text" --mode= -abvalue --limit -11 --missing -- --literal '🦊' '' "$long_arg"
for mode in -O0 -O3; do
  native "$stage2" run -I . "$mode" examples/cli/stdlib/scoped_channels.tetra
  native "$stage2" run -I . "$mode" examples/cli/ffi/c_boundary.tetra
  native "$stage2" build -I . "$mode" -l c -l m -l sqlite3 \
    examples/cli/ffi/system_libraries.tetra -o "$work/ffi$mode"
  native "$work/ffi$mode"
done
timeout 45s node testdata/selfhost/ffi.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/assembly.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/code_models.mjs "$stage0" "$stage2" "$work"
for sample in task_payload_v1 task_scope typed_actor_v1 typed_send_v1; do
  native "$stage2" test -I . "lib/core/actors/$sample.tetra" >"$work/tests"
  grep -q '^PASS ' "$work/tests"
done
ui=(-I . -I packages/tetra-surface -I packages/tetra-ui)
timeout 45s node testdata/selfhost/execution.mjs "$stage0" "$stage2" "$work"
native "$stage2" run -I . -O3 testdata/selfhost/surface_providers.t4
timeout 45s python3 -B testdata/selfhost/editor.py "$stage2" "$work"
native "$stage2" run "${ui[@]}" --memory-runtime-v2 \
  compiler/tests/fixtures/surface_text_call_v1.tetra
for sample in surface/core_draw_smoke surface/core_surface2_smoke \
  surface_app/core_surface_runtime_smoke; do
  status=0
  native "$stage2" run "${ui[@]}" -O3 "examples/cli/core/$sample.tetra" || status=$?
  test "$status" == 42
done
native "$stage2" build "${ui[@]}" -O3 examples/cli/platforms/surface_wayland.t4 -o "$work/wayland"
for sample in text spatial graph layout caps; do
  native "$stage2" test "${ui[@]}" "packages/tetra-surface/tests/engine_${sample}_test.t4" \
    >"$work/tests"
  grep -q '^PASS ' "$work/tests"
done
# Studio controls import the native Surface host. Exercise the real source
# with the consumer grants from packages/tetra-ui/tests/check.sh. Include
# paths alone must not authorize an extern (negative case below).
mkdir -p "$work/controls/tests"
ln -s "$repo/packages/tetra-ui/tests/studio_controls.t4" "$work/controls/tests/"
cat >"$work/controls/Capsule.t4" <<'CAPSULE'
manifest "tetra.capsule.v1"
capsule Controls:
    id "tetra://tests/controls"
    version "0.1.0"
    entry "tests/studio_controls.t4"
    target "linux-x64"
    permission "io"
    permission "link"
    allow:
        ffi.allow("tetra://packages/tetra-surface")
        ffi.allow("tetra://packages/tetra-ui")
    dependency "tetra://packages/tetra-ui" "0.1.0" "../../../packages/tetra-ui"
CAPSULE
native "$stage2" run "${ui[@]}" "$work/controls/tests/studio_controls.t4"
native "$stage2" run "${ui[@]}" packages/tetra-ui/tests/unit.t4 >"$work/tests"
grep -Fq 'PASS 100000 rows and prepend anchor' "$work/tests"
native "$stage2" check examples/cli/platforms/surface_commands.t4
native "$stage2" run packages/tetra-ui/tests/tdlib_routing.t4 >"$work/tests"
grep -Fq 'PASS optional TDLib client routing' "$work/tests"
native "$stage2" run -O3 examples/apps/tetragram_core_demo.t4 >"$work/tests"
grep -Fq '100000 messages, Cyrillic selection, springs, glass, and TDLib JSON' "$work/tests"
for app in surface_levels tetra_studio; do
  native "$stage2" build -I . "examples/apps/$app" -o "$work/$app"
  native "$stage3" build "${ui[@]}" "examples/apps/$app/main.t4" -o "$work/$app-source"
  cmp "$work/$app" "$work/$app-source"
done
native "$stage2" run "${ui[@]}" -O3 testdata/selfhost/motion.t4
native "$stage2" build "${ui[@]}" -O3 examples/apps/tetra-studio-native -o "$work/monitor"
native "$work/monitor" --once >"$work/frame"
python3 -B testdata/selfhost/canvas.py "$work/frame"
for sample in raw_bounds raw_indirect_bounds raw_slice_bounds island_bounds atomic_alignment \
  atomic_bounds malformed_enum task_contract frame_view_bounds; do
  status=0
  native "$stage2" run -O3 "testdata/selfhost/$sample.t4" || status=$?
  test "$status" == 70
done
timeout 45s python3 -B testdata/selfhost/workloads.py "$stage0" "$stage2" "$work"
native "$stage2" fmt --check tetra-compiler/main.t4
native "$stage2" fmt --check testdata/selfhost/ownership.t4
native "$stage2" fmt testdata/selfhost/color.t4 > "$work/color.t4"
cmp testdata/selfhost/color.t4 "$work/color.t4"
timeout 30s node testdata/selfhost/lsp.mjs "$stage2" "$work/empty" "$work/fixed.t4"
native "$stage2" build "$work/fixed.t4" -o "$work/edited"
status=0
native "$work/edited" > "$work/edited.txt" || status="$?"
test "$status" == 42
grep -Fxq x "$work/edited.txt"
timeout 55s node testdata/selfhost/history.mjs "$stage0" "$stage2" "$work"
timeout 60s python3 -B testdata/selfhost/history_transport.py "$stage0" "$stage2" "$work"
timeout 60s node testdata/selfhost/service_history.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/commit.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/interfaces.mjs "$stage0" "$stage2" "$work"
native "$stage2" interface -o "$work/rec.t4i" testdata/selfhost/recursive.t4
"$stage0" interface -o "$work/ref.t4i" testdata/selfhost/recursive.t4
cmp "$work/ref.t4i" "$work/rec.t4i"
timeout 70s python3 -B testdata/selfhost/object_link.py "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/scopes.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/capsule_scopes.mjs "$stage0" "$stage2" "$work"
native "$stage2" run -I . examples/econet/shop_mesh/gateway/gateway.t4
timeout 45s node testdata/selfhost/ui.mjs "$stage0" "$stage2" "$work"
timeout -k 3s 90s node testdata/selfhost/mesh_workspace.mjs "$stage0" "$stage2" "$work"
timeout -k 3s 45s node testdata/selfhost/mesh.mjs "$stage0" "$stage2" "$work"
shop=examples/econet/shop_mesh
native "$stage2" build "$shop/auth" -o "$work/auth"
native "$stage2" build "$shop/billing" -o "$work/billing"
native "$stage2" build "$shop/inventory" -o "$work/inventory"
native "$stage2" build "$shop/gateway" -o "$work/gateway"
native "$work/auth"
native "$work/billing"
native "$work/inventory"
native "$work/gateway"
native "$stage2" build testdata/selfhost/checkout.t4 -o "$work/checkout" \
  -I "$shop/gateway" -I "$shop/auth" -I "$shop/inventory" -I "$shop/billing"
native "$work/checkout"
mkdir "$work/shop"
cp "$shop/Tetra.workspace" "$work/shop/"
for name in auth billing inventory gateway; do
  dir="$work/shop/$name"
  mkdir "$dir"
  cp "$shop/$name/Capsule.t4" "$shop/$name/$name.t4" "$dir/"
done
for name in auth billing inventory gateway; do
  dir="$work/shop/$name"
  "$stage0" eco commit --root "$dir" -m bootstrap >"$work/reference"
  cut -d' ' -f2 "$work/reference" >"$work/reference.pin"
  native "$stage2" eco pin "$dir" >"$work/native.pin"
  cmp "$work/reference.pin" "$work/native.pin"
done
contracts=examples/cli/contracts/main.t4
native "$stage2" prove "$contracts" >"$work/proof" 2>"$work/proof.err"
grep -Fxq "Proved 7 obligations: $contracts" "$work/proof"
test ! -s "$work/proof.err"
timeout 60s python3 -B testdata/selfhost/contracts.py "$stage0" "$stage2" "$work"
native "$stage2" build "$contracts" -o "$work/contracts"
native "$work/contracts" >"$work/result"
grep -Fxq 'contracts passed' "$work/result"
native "$stage2" build testdata/selfhost/iteration.t4 -o "$work/iteration"
native "$work/iteration"
native "$stage2" build testdata/selfhost/ownership.t4 -o "$work/ownership"
native "$work/ownership"
native "$stage2" build -I . testdata/selfhost/integers.t4 -o "$work/integers"
native "$work/integers"
native "$stage2" build testdata/selfhost/callback.t4 -o "$work/callback"
native "$work/callback"
native "$stage2" build testdata/selfhost/alias.t4 -o "$work/alias"
native "$work/alias"
native "$stage2" build -I . testdata/selfhost/buffer.t4 -o "$work/buffer"
native "$work/buffer"
native "$stage2" build testdata/selfhost/collections.t4 -o "$work/collections"
native "$work/collections" Tetra
native "$stage2" run testdata/selfhost/collections.t4 -- Tetra
native "$stage2" run testdata/selfhost/islands.t4
native "$stage2" run testdata/selfhost/spans.t4 >"$work/result"
grep -Fxq 'bounded buffers' "$work/result"
for level in 0 2; do
    native "$stage2" build "-O$level" testdata/selfhost/registers.t4 -o "$work/regs$level"
    native "$work/regs$level"
    native "$stage2" build "-O$level" testdata/selfhost/columns.t4 -o "$work/rows$level"
    native "$work/rows$level"
done
test "$(stat -c %s "$work/regs2")" -lt "$(stat -c %s "$work/regs0")"
storage() {
    readelf -lW "$1" | awk '$1 == "LOAD" && $7 == "RW" {print $6}'
}
# Only the private array may lose its three padding bytes per row. The alias
# and the repr(C) array must retain their original 16-byte stride.
before=$(storage "$work/rows0")
after=$(storage "$work/rows2")
test "$((before - after))" == 384
lanes=testdata/selfhost/lanes.t4
timeout 45s node testdata/selfhost/optimization.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/scalar.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/scalar_traps.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/columns.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/profile.mjs "$stage0" "$stage2" "$work"
native "$stage2" build -O2 "$lanes" -o "$work/vector"
native "$stage2" build -O2 --no-sse "$lanes" -o "$work/scalar"
for mode in vector scalar; do
    native "$work/$mode"
    objdump -D -b binary -m i386:x86-64 "$work/$mode" >"$work/$mode.asm"
done
grep -qw paddd "$work/vector.asm"
grep -qw movdqu "$work/vector.asm"
if grep -Eq 'paddd|movdqu' "$work/scalar.asm"; then
    echo 'Unexpected SIMD under --no-sse' >&2
    exit 1
fi
status=0
native "$stage2" run -O2 testdata/selfhost/lane_bounds.t4 || status=$?
test "$status" == 70
native "$stage2" run testdata/selfhost/desktop.t4 >"$work/result"
grep -Fxq 'desktop storage passed' "$work/result"
native "$stage2" run -I . testdata/selfhost/layout.t4 >"$work/result"
grep -Fxq 'storage layout passed' "$work/result"
native "$stage2" run testdata/selfhost/target.t4 >"$work/result"
grep -Fxq 'linux-x64' "$work/result"
native "$stage2" build testdata/selfhost/threads.t4 -o "$work/threads"
native "$work/threads"
native "$stage2" build --actor-limit 3 testdata/selfhost/actors.t4 -o "$work/actors"
native "$work/actors"
for target in linux-x64 linux-x86; do
  native "$stage2" build -O3 --target "$target" --memory-runtime-v2 \
    --actor-limit 4 --actor-mailbox-depth 1 testdata/selfhost/actor_mail.t4 -o "$work/mail"
  if [[ "$target" == linux-x64 ]] || [[ -e /proc/sys/abi/vsyscall32 ]]; then
    (ulimit -v 32768; native "$work/mail")
  fi
done
native "$stage2" run -I . testdata/selfhost/futures.t4
native "$stage2" run -I . --actor-limit 1 testdata/selfhost/futures.t4
native "$stage2" run -I . --actor-limit 2 --deterministic-clock testdata/selfhost/task_groups.t4
timeout 45s node testdata/selfhost/actor_capacity.mjs "$stage0" "$stage2" "$work"
timeout 36s python3 -B testdata/selfhost/descriptors.py "$stage2" "$work"
timeout 45s python3 -B testdata/selfhost/reactor.py "$stage2" "$work"
timeout 45s python3 -B testdata/selfhost/faults.py "$stage2" "$work"
for sample in actor/state/actor_state_status_service \
  actor/typed/actor_typed_struct_payload_service \
  compiler_typed_task_match_pack/app/main parallel/typed_task/struct_payload_service \
  parallel/group_status/typed_group_cancel_status_service \
  parallel/selection/parallel_join_until_rejoin_service \
  parallel/tasks/group_cancel/task_group_self_cancel_service \
  memory/scalars/inout/memory_u16_inout_stride_service memory/scalars/loops/memory_u16_lane_service
do
  native "$stage2" run -O3 -I . --deterministic-clock "$services/$sample.tetra"
done
actor_sample() {
  local sample="$1" expected="$2" status=0
  native "$stage2" run -I . --deterministic-clock "examples/actors/$sample.tetra" || status=$?
  if [[ "$status" != "$expected" ]]; then
    echo "$sample: expected exit $expected, got $status" >&2
    exit 1
  fi
}
for sample in sender receiver; do
  source="examples/actors/distributed/$sample.tetra"
  native "$stage2" build -O3 -I . "$source" -o "$work/$sample"
  native "$stage2" build -O3 --actor-workers=2 -I . "$source" -o "$work/$sample-parallel"
done
timeout 12s python3 -B testdata/selfhost/actor_packets.py "$work/sender" "$work/receiver"
timeout 12s python3 -B testdata/selfhost/actor_packets.py \
  "$work/sender-parallel" "$work/receiver-parallel"
timeout 45s python3 -B testdata/selfhost/actor_net.py "$stage0" "$stage2" "$work" \
  "$work/sender-parallel" "$work/receiver-parallel"
native "$stage2" run -I . testdata/selfhost/local_message.t4
for sample in actors_decl_spawn actor_sleep_pingpong actors_pingpong actors_tagged_stress \
  system_messages/system_sender_unchanged system_messages/system_poll_timeout_cancel \
  system_messages/system_monitor_down system_messages/system_exit_trap \
  system_messages/system_user_queue_isolation async/deadline_aware_waits_smoke \
  async/wait_composition_smoke async/time_sleep_smoke tasks/task_sleep_deadline_smoke \
  supervision/restart_tree; do
  actor_sample "$sample" 0
done
for sample in core_actors_smoke tasks/task_smoke tasks/task_group_lifecycle_smoke \
  tasks/task_bounded_stress async/core_async_smoke async/async_smoke async/scoped_future_smoke; do
  actor_sample "$sample" 42
done
actor_sample tasks/task_join_wait_smoke 5
actor_sample tasks/task_group_cancel_smoke 1
bash scripts/release/portfolio/phase9-tgrep.sh "$stage2" examples/cli/tgrep/main.t4 "$work/tgrep"
api=testdata/selfhost/sample_api/api/src
native "$stage2" build --target linux-x64 -l ssl -l crypto -O2 -o "$work/backend" "$api/main.t4"
native "$stage2" build --target linux-x64 --runtime builtin -O2 -o "$work/front" "$api/front.t4"
timeout -k 3s 75s bash scripts/release/portfolio/phase9-api.sh "$work/backend" "$work/front" \
  "$work/api"
TETRA_NATIVE_LINKER=1 timeout -k 3s 60s bash scripts/release/portfolio/phase9-cluster.sh \
  "$stage2" examples/actors/tetra-cluster/main.t4 "$work/cluster"
TETRA_DRIVER_COMPILER="$stage2" TETRA_DRIVER_WORK_BASE="$work" \
  bash scripts/tests/driver-qemu-smoke.sh --bare-only
if [[ ${TETRA_SELFHOST_CROSS:-0} == 1 ]]; then
  timeout 45s node testdata/selfhost/ilp32.mjs "$stage0" "$stage2" "$work"
  timeout 36s python3 -B testdata/selfhost/descriptors.py "$stage2" "$work" --target linux-x86
  bash testdata/selfhost/embedded.sh "$stage2" "$work"
fi

smoke() {
  local sample="$1" expected="$2" group="${3:-language}" status=0
  native "$stage2" build "examples/cli/smoke/$group/${sample}_smoke.tetra" -o "$work/$sample"
  native "$work/$sample" || status="$?"
  if [[ "$status" != "$expected" ]]; then
    echo "$sample: expected exit $expected, got $status" >&2
    exit 1
  fi
}
smoke generic 42
smoke generic_struct 42
smoke struct_ctor 94
smoke protocol_impl 42
smoke extension 42
smoke globals 49
smoke typed_errors 42 errors
for sample in bool compound_assignment const const_bool local_const unary_not; do
  smoke "$sample" 42 scalars
done
for sample in complex_control_flow else_if for_collection for_collection_u8 loop_control; do
  smoke "$sample" 42 control
done
smoke for_range 55 control
smoke optional 42 types
smoke optional_match 42 types
smoke optional_match_some 42 types
smoke enum_match 42 types
smoke enum_exhaustive_match 42 types
smoke enum_payload 42 types

web() {
  local label="$1" source="$2" expected="$3"
  shift 3
  native "$stage2" build --target=wasm32-web "$source" -o "$work/$label.wasm" "$@"
  timeout 10s node testdata/selfhost/web.mjs "$work/$label.wasm" "$expected"
}
shared=examples/cli/platforms/shared_cli.t4
native "$stage2" run -I . -O3 "$shared" >"$work/result"
grep -Fxq 'Tetra cross-platform CLI OK' "$work/result"
web shared "$shared" 'Tetra cross-platform CLI OK' -I . -O3
web contracts "$contracts" 'contracts passed'
web recursive testdata/selfhost/recursive.t4 'native recursion'
web iteration testdata/selfhost/iteration.t4 ''
web ownership testdata/selfhost/ownership.t4 ''
web integers testdata/selfhost/integers.t4 '' -I .
web callback testdata/selfhost/callback.t4 ''
web closures testdata/selfhost/closures.t4 '' -O3
web columns testdata/selfhost/columns.t4 '' -O3
web storage testdata/selfhost/storage.t4 ''
web fixed testdata/selfhost/fixed_width.t4 ''
web wasm-static testdata/selfhost/desktop.t4 'desktop storage passed'
web escaped examples/cli/memory/safe_view/safe_view_aggregate_copy_escape.tetra ''
web alias testdata/selfhost/alias.t4 ''
web islands testdata/selfhost/islands.t4 ''
web dynamic-islands testdata/selfhost/dynamic_islands.t4 ''
web portable-values testdata/selfhost/portable_values.t4 ''
web typed-outcomes testdata/selfhost/outcomes.t4 ''
web nested-try testdata/selfhost/nested_try.t4 ''
web optional-chain testdata/selfhost/optional_chain.t4 '' -O3
web ranges testdata/selfhost/ranges.t4 '' -O3
web frame-views testdata/selfhost/frame_views.t4 '' -O3
web vectors testdata/selfhost/vectors.t4 '' -O3
web inline-records testdata/selfhost/inline_records.t4 '' -O3
web spans-source testdata/selfhost/spans.t4 'bounded buffers'
web gateway "$shop/gateway" ''
web target testdata/selfhost/target.t4 wasm32-web
web heap_nested testdata/selfhost/heap_nested.t4 ''
web heap_iteration testdata/selfhost/heap_iteration.t4 ''
web copy_into testdata/selfhost/copy_into.t4 ''

wasi() {
  local name="$1" file="$2" expected="$3" code=0
  shift 3
  native "$stage2" build -I . --target wasm32-wasi -O3 "$file" -o "$work/$name.wasm"
  timeout 10s node --no-warnings scripts/tools/wasi_run_module.mjs --dir "$work/guest" \
    --env TETRA_WASI_SMOKE=known "$work/$name.wasm" "$@" >"$work/result" || code=$?
  test "$code" == "$expected"
}
mkdir "$work/guest"
printf 'phase8-io\n' >"$work/guest/input.txt"
wasi wasi-files examples/cli/platforms/wasi_commands.t4 0 known-argument
grep -Fxq 'Tetra WASI files, args, env and clock OK' "$work/result"
printf 'phase8-ok\n' | cmp - "$work/guest/output.txt"
wasi wasi-bounds testdata/selfhost/wasi_bounds.t4 0
wasi wasi-target testdata/selfhost/target.t4 0
grep -Fxq wasm32-wasi "$work/result"
wasi wasi-exit examples/cli/smoke/scalars/bool_smoke.tetra 42
wasi wasi-shared "$shared" 0
grep -Fxq 'Tetra cross-platform CLI OK' "$work/result"
wasi wasi-scalar examples/cli/numerics/scalar_arithmetic.tetra 0
wasi wasi-real examples/cli/stdlib/math_real.tetra 0
wasi wasi-values examples/cli/flow/core_values.tetra 0

shader() {
  local name="$1" file="$2" output="$3"
  "$stage0" build --emit=render-ir -o "$work/reference.json" "$file"
  native "$stage2" build --emit=render-ir -o "$work/$name.json" "$file"
  node -e 'require("node:assert/strict").deepEqual(require(process.argv[1]),
    require(process.argv[2]))' "$work/reference.json" "$work/$name.json"
  native "$stage2" build --target=wasm32-web "$file" -o "$work/$name.wasm"
  timeout 10s node testdata/selfhost/web.mjs "$work/$name.wasm" "$output" "$name"
}
shader tint testdata/selfhost/color.t4 ''
timeout 45s node testdata/selfhost/render.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/units.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/todex_run.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/command_flags.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/watch.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/publish.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/island_guard.mjs "$stage0" "$stage2" "$work"
timeout 45s node testdata/selfhost/browser.mjs "$stage0" "$stage2" "$work"
timeout 30s node testdata/selfhost/wasm_traps.mjs "$stage0" "$stage2" "$work"
shader green examples/cli/todex_portable/main.t4src 'Portable Todex OK'
native "$stage2" build examples/cli/todex_portable -o "$work/portable"
native "$work/portable" > "$work/result"
grep -Fxq 'Portable Todex OK' "$work/result"

portable() {
  local name="$1" source="$2" expected="$3"
  local payload="$work/$name.tsir" bundle="$work/$name.tdx"
  native "$stage2" build --emit=tsir "$source" -o "$payload"
  native "$stage3" build --emit=tsir "$source" -o "$payload.repeat"
  cmp "$payload" "$payload.repeat"
  native "$stage2" build --emit todex "$source" -o "$bundle"
  node -e 'const read = require("node:fs").readFileSync;
    require("node:assert/strict").deepEqual(read(process.argv[1]),
      read(process.argv[2]).subarray(41, -64))' "$payload" "$bundle"
  "$stage0" materialize "$bundle" --target linux-x64 -o "$work/$name.materialized"
  native "$work/$name.materialized" > "$work/result"
  grep -Fxq "$expected" "$work/result"
  native "$stage2" materialize "$bundle" --target linux-x64 -o "$work/$name.native"
  native "$work/$name.native" > "$work/result"
  grep -Fxq "$expected" "$work/result"
  native "$stage2" materialize "$bundle" --target wasm32-web -o "$work/$name.wasm"
  timeout 10s node testdata/selfhost/web.mjs "$work/$name.wasm" "$expected" "${4:-}"
}
portable recursion testdata/selfhost/recursive.t4 'native recursion'
portable spans testdata/selfhost/spans.t4 'bounded buffers'
timeout 35s node testdata/selfhost/spans.mjs "$stage0" "$stage2" "$work"
portable portable examples/cli/todex_portable 'Portable Todex OK' green

# Check the other direction with the signed fixture from the Go compiler.
fixture=examples/cli/todex_portable/app.tdx
signer=9354477f6c12fb8bf5ca55cf0ce15d09d7adb2a58519a01be86c047243a00832
native "$stage2" run --trust-signer "$signer" "$fixture" > "$work/result"
grep -Fxq 'Portable Todex OK' "$work/result"
native "$stage2" materialize "$fixture" --target linux-x64 -o "$work/from-go"
native "$work/from-go" > "$work/result"
grep -Fxq 'Portable Todex OK' "$work/result"
native "$stage2" materialize "$fixture" --target wasm32-web -o "$work/from-go.wasm"
timeout 10s node testdata/selfhost/web.mjs "$work/from-go.wasm" 'Portable Todex OK' green

desktop() {
  local action="$1" file="$2" label="$3"
  native "$stage2" "$action" "$file" --target windows-x64 -o "$work/$label.exe" "${@:4}"
  native "$stage2" "$action" "$file" --target macos-x64 -o "$work/$label.macho" "${@:4}"
  native "$stage2" "$action" "$file" --target macos-arm64 -o "$work/$label.arm" "${@:4}"
  timeout 10s node testdata/selfhost/desktop.mjs "$work/$label.exe" "$work/$label.macho" \
    "$work/$label.arm"
}
desktop build testdata/selfhost/desktop.t4 desktop
desktop build testdata/selfhost/target.t4 target
desktop build "$shared" shared -O3 -I .
grep -aFq windows-x64 "$work/target.exe"
grep -aFq macos-x64 "$work/target.macho"
grep -aFq macos-arm64 "$work/target.arm"
desktop materialize "$fixture" from-go
native "$stage2" build -O3 -I . --target windows-x64 examples/cli/platforms/windows_native.t4 \
  -o "$work/platform.exe"
native "$stage2" build -O3 -I . --target windows-x64 examples/cli/ffi/c_boundary.tetra \
  -o "$work/boundary.exe"
llvm-readobj --coff-imports --coff-exports "$work/platform.exe" >"$work/platform.imports"
for symbol in CreateThread WSARecv BCryptGenRandom tetra_windows_worker; do
  grep -Fq "$symbol" "$work/platform.imports"
done
actor_samples=(examples/actors/{actors_pingpong,actor_sleep_pingpong}.tetra
  examples/cli/effects/effects_actors_smoke.tetra
  examples/cli/projects/dogfood_actor_task/src/main.tetra)
for sample in "${actor_samples[@]}"; do
  name="actor-${sample##*/}"
  opts=()
  if [[ $sample == */actor_sleep_pingpong.tetra ]]; then opts+=(--deterministic-clock); fi
  native "$stage2" build -O3 --target windows-x64 "${opts[@]}" "$sample" -o "$work/$name.exe"
  native "$stage2" build -O3 --target macos-x64 "${opts[@]}" "$sample" -o "$work/$name.macho"
done
actor="$work/actor-actors_pingpong.tetra"
llvm-readobj --coff-imports "$actor.exe" >"$work/actor.imports"
for symbol in VirtualAlloc VirtualProtect VirtualFree GetTickCount64 Sleep; do
  grep -Fq "Symbol: $symbol " "$work/actor.imports"
done
llvm-objdump --macho --dyld-info "$actor.macho" >"$work/actor.binds"
for symbol in _mmap _mprotect _munmap _clock_gettime_nsec_np _poll; do
  grep -Fq " $symbol" "$work/actor.binds"
done
if [[ ${TETRA_SELFHOST_WINE:-0} == 1 ]]; then
  (
    unset DISPLAY WAYLAND_DISPLAY
    export WINEPREFIX="$work/wine" XDG_CONFIG_HOME="$work/config" XDG_DATA_HOME="$work/data"
    export WINEDLLOVERRIDES="winemenubuilder.exe,mshtml,mscoree=d" WINEDEBUG=-all
    timeout 45s wine "$work/desktop.exe" >"$work/wine.txt"
    grep -Fxq 'desktop storage passed' "$work/wine.txt"
    for label in imported consumed local; do
      timeout 45s wine "$work/linked-$label.exe" >"$work/wine.txt"
      grep -Fxq 'linked desktop library' "$work/wine.txt"
    done
    timeout 45s wine "$work/shared.exe" >"$work/wine.txt"
    grep -Fxq 'Tetra cross-platform CLI OK' "$work/wine.txt"
    timeout 45s wine "$work/from-go.exe" >"$work/wine.txt"
    grep -Fxq 'Portable Todex OK' "$work/wine.txt"
    timeout 45s wine "$work/target.exe" >"$work/wine.txt"
    grep -Fxq 'windows-x64' "$work/wine.txt"
    timeout 45s wine "$work/platform.exe" >"$work/wine.txt"
    grep -Fxq 'Tetra Windows native APIs OK' "$work/wine.txt"
    timeout 45s wine "$work/boundary.exe"
    for sample in scalar-trap scalar-client; do
      code=0
      timeout 45s wine "$work/$sample.exe" >"$work/wine.txt" 2>"$work/wine.err" || code=$?
      test "$code" == 70
      test ! -s "$work/wine.txt"
      grep -Fxq 'tetra: fatal scalar INTEGER_DIVIDE_BY_ZERO' "$work/wine.err"
    done
    timeout 45s wine "$work/win-archive.exe"
    timeout 45s wine "$work/win-shared.exe"
    timeout 45s wine "$work/win-varargs.exe"
    for sample in "${actor_samples[@]}"; do
      timeout 45s wine "$work/actor-${sample##*/}.exe"
    done
    code=0
    timeout 45s wine "$work/context.exe" || code=$?
    test "$code" == 66
    timeout 30s wineserver -w
  )
fi

reject() {
  local file="$1" reason="$2" action="${3:-build}"
  local -a args=("$file" "${@:4}")
  if [[ "$action" != prove ]]; then
    args+=(-o "$work/rejected")
  fi
  if native "$stage2" "$action" "${args[@]}" >"$work/negative" 2>&1; then
    echo "Unexpected acceptance: $file" >&2
    exit 1
  fi
  if ! grep -Fq "$reason" "$work/negative"; then
    echo "Wrong rejection for $file; expected $reason" >&2
    head -n 8 "$work/negative" >&2
    exit 1
  fi
  test ! -e "$work/rejected"
}
reject testdata/selfhost/invalid_bound.t4 'does not prove where'
reject testdata/selfhost/invalid_alias.t4 'does not prove where'
reject testdata/selfhost/invalid_divisor.t4 'divisor may be zero' prove
reject testdata/selfhost/invalid_divisor.t4 'usage: tetra prove' prove -o "$work/rejected"
reject testdata/selfhost/invalid_borrow.t4 'overlapping mutable borrow'
reject testdata/selfhost/invalid_nested_borrow.t4 'overlapping mutable borrow'
reject testdata/selfhost/invalid_raw_slice.t4 'borrowed slice return'
reject testdata/selfhost/invalid_frame_mapping.t4 'frame mapping requires a scoped'
reject testdata/selfhost/invalid_move.t4 'use after move'
reject testdata/selfhost/invalid_generic.t4 'type mismatch'
reject testdata/selfhost/invalid_callback.t4 'function signature mismatch'
reject testdata/selfhost/invalid_c_callback.t4 'C callback signature mismatch'
reject testdata/selfhost/invalid_guard.t4 'guard else must leave'
reject testdata/selfhost/invalid_record.t4 'duplicate record field'
reject testdata/selfhost/denied_package 'extern requires a root ffi.allow' build "${ui[@]}"
reject packages/tetra-ui/tests/studio_controls.t4 'requires a root ffi.allow' build "${ui[@]}"
reject testdata/selfhost/invalid_protocol.t4 'protocol result mismatch'
reject testdata/selfhost/invalid_match.t4 'non-exhaustive match'
reject testdata/selfhost/invalid_tuple.t4 'invalid tuple index'
reject testdata/selfhost/invalid_forward.t4 'unknown identifier'
reject testdata/selfhost/invalid_number.t4 'missing exponent'
reject testdata/selfhost/invalid_default.t4 'does not prove where'
reject testdata/selfhost/invalid_cap.t4 'missing uses effect'
reject testdata/selfhost/invalid_raw_escape.t4 'type mismatch'
reject testdata/selfhost/invalid_raw_use.t4 'use after move'
reject examples/cli/memory/islands/islands_double_free.tetra 'cannot use dropped island'
reject testdata/selfhost/invalid_island_return.t4 'arena value cannot escape'
reject testdata/selfhost/invalid_mutable_closure.t4 'mutable capture requires'
reject testdata/selfhost/invalid_resource_move.t4 'use after move'
reject testdata/selfhost/invalid_view_send.t4 'cannot send borrowed view' build -I .
reject examples/cli/memory/safe_view/safe_view_string_borrow_return.tetra 'borrowed String return'
reject testdata/selfhost/invalid_unhandled.t4 'throwing call requires try or catch'
reject testdata/selfhost/invalid_propagation.t4 'error does not match'
reject testdata/selfhost/no_grant 'missing Capsule.t4 permission'
reject testdata/selfhost/no_grant/main.t4 'missing Capsule.t4 permission'
reject testdata/selfhost/invalid_effect.t4 'missing uses effect'
reject testdata/selfhost/invalid_arena.t4 'island capacity exceeded'
reject testdata/selfhost/invalid_escape.t4 'cannot store an island view'
reject testdata/selfhost/invalid_suffix.t4src 'unknown integer suffix'
reject testdata/selfhost/invalid_thread.t4 'shared mutable global'
reject testdata/selfhost/invalid_capture.t4 'plain scalar arguments'
reject testdata/selfhost/invalid_record_capture.t4 'plain scalar arguments'
reject testdata/selfhost/invalid_extension.t4 'type argument does not implement protocol'
reject testdata/selfhost/invalid_pointer_width.t4 'address-sized integer'
reject testdata/selfhost/invalid_const_write.t4 'mutable pointer for write'
reject testdata/selfhost/invalid_volatile.t4 'type mismatch'
reject testdata/selfhost/invalid_union.t4 'union field access requires unsafe'
reject testdata/selfhost/invalid_pack.t4 'packed field value does not fit'
reject testdata/selfhost/invalid_transparent.t4 'transparent requires exactly one field'
reject testdata/selfhost/wasi_bounds.t4 'requires unsafe wasm32-wasi' build -I . --target wasm32-web
reject testdata/selfhost/invalid_actor_ref.t4 'raw actor reference requires unsafe' build -I .
reject testdata/selfhost/invalid_async_capture.t4 'shared mutable global storage' build -I .
reject examples/actors/system_messages/system_forgery_negative.tetra \
  'actor payload requires a sendable value' build -I .
mini=examples/os/tetra-os-mini/x86_64
as --64 -o "$work/boot.o" "$mini/boot.S"
head -c 64 "$work/boot.o" >"$work/truncated.o"
bare=(--target x86_64-freestanding --freestanding --no-red-zone --no-sse)
reject "$mini/kernel.t4" 'truncated ELF object' build "${bare[@]}" \
  --link-obj "$work/truncated.o" --linker-script "$mini/kernel.ld"
sed 's/ASSERT(. < 0x180000/ASSERT(. < 0x100000/' "$mini/kernel.ld" >"$work/short.ld"
reject "$mini/kernel.t4" 'linker assertion failed' build "${bare[@]}" \
  --link-obj "$work/boot.o" --linker-script "$work/short.ld"
sed 's/price: Int/cost: Int/;s/\.price/.cost/;s/price: 7/cost: 7/' \
  "$shop/billing/billing.t4" >"$work/shop/billing/billing.t4"
reject "$work/shop/gateway" 'incompatible wire schema'
cp "$shop/billing/billing.t4" "$work/shop/billing/"
printf '        io\n' >>"$work/shop/billing/Capsule.t4"
reject "$work/shop/gateway" 'incompatible wire schema'
cp "$shop/billing/Capsule.t4" "$work/shop/billing/"
sed 's/"1.2.0"/"2.0.0"/' "$shop/auth/Capsule.t4" >"$work/shop/auth/Capsule.t4"
reject "$work/shop/gateway" 'incompatible service version'
node -e 'const fs = require("node:fs"); const bytes = fs.readFileSync(process.argv[1]);
  bytes[45] ^= 1; fs.writeFileSync(process.argv[2], bytes, {flag: "wx"})' \
  "$fixture" "$work/changed.tdx"
reject "$work/changed.tdx" 'invalid Todex signature' materialize
echo 'Native bootstrap, service, Linux, QEMU, Wasm, TSIR and desktop format checks passed.'
