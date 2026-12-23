#!/usr/bin/env bash
set -euo pipefail
# Provision the manual Linux jobs. Keep the two canonical invocations identical.
[[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_OS:-} == Linux ]]
[[ ${GITHUB_EVENT_NAME:-} == workflow_dispatch ]]
[[ $# == 2 && $1 == bash && $2 == scripts/ci/test.sh ||
   $# == 1 && $1 == --prepare ]]

sudo apt-get update
sudo apt-get install -y weston xvfb xauth ripgrep libvulkan-dev mesa-vulkan-drivers \
  libxkbcommon-x11-0 libx11-xcb1 libxi6 libxrandr2 libxcursor1 libwayland-cursor0 \
  spirv-tools qemu-user python3-venv bubblewrap
if [[ -r /proc/sys/kernel/apparmor_restrict_unprivileged_userns ]]; then
  sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
fi
work=$(mktemp -d "$RUNNER_TEMP/hosted-go.XXXXXXXX")
keep_work=0
cleanup() {
  if [[ "$keep_work" == 0 ]]; then
    rm -rf -- "$work"
  fi
}
trap cleanup EXIT
# Keep fixtures under the checkout for library discovery and replay scratch policy.
# Large test trees in /dev/shm also compete with the native memory probes.
export TETRA_CI_NO_SHM=1
# Seed the file proxy used by the closed generator, including transitive .info
# files. Keep any sums written by the Go command out of the pinned workspace.
(
  export GOTOOLCHAIN=go1.26.5 GOWORK="$work/go.work"
  go -C "$work" work init "$PWD" "$PWD/compiler" "$PWD/cli" "$PWD/tools"
  cp go.work.sum "$work/go.work.sum"
  # The closed generator needs the decoder archive and metadata for the
  # entire workspace, not the source archives of every transitive dependency.
  go mod download golang.org/x/arch
  go list -mod=readonly -m all >/dev/null
)
python3 -m venv "$work/graph"
# The upstream PR retains the compiler extractor even when the contributor fork is private.
archive=https://codeload.github.com/Graphify-Labs/graphify/tar.gz
revision=fb20a642fba01ca2a5dc9bed5c3e8d6181db78e1
digest=e8c8f2df8dd2a123f6d738aa6b62eb15abb3f0277f8d6d12d03abf214ad7ecb7
curl -fsSL --retry 3 "$archive/$revision" -o "$work/graphify.tar.gz"
printf '%s  %s\n' "$digest" "$work/graphify.tar.gz" | sha256sum -c -
"$work/graph/bin/pip" install "$work/graphify.tar.gz"
export PATH="$work/graph/bin:$PATH"
npm install --ignore-scripts --no-audit --no-fund --prefix .codegraph-tool \
  @colbymchenry/codegraph@1.5.0
bash scripts/tools/knowledge_graph.sh

if ! command -v chromium >/dev/null; then
  ln -s "$(command -v google-chrome)" "$work/graph/bin/chromium"
fi
command -v firefox
export TETRA_SURFACE_TEST_CLI="$work/reference-tetra"
GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1 \
  go build -p=4 -buildvcs=false -o "$TETRA_SURFACE_TEST_CLI" ./cli/cmd/tetra
export TETRA_STUDIO_TODEX="$PWD/examples/apps/tetra_studio/tetra_studio.tdx"
export TETRA_STUDIO_FIREFOX_HEADED=1 TETRA_SHADER_VULKAN_TEST=1
export MOZ_ENABLE_WAYLAND=0 GDK_BACKEND=x11 LIBGL_ALWAYS_SOFTWARE=1
# Hosted runners have limited RAM below go-shard's 5120 MiB single-shard cap.
export TETRA_GO_SHARDS="${TETRA_GO_SHARDS:-0}"
if [[ $1 == --prepare ]]; then
  echo "$work/graph/bin" >> "$GITHUB_PATH"
  for name in TETRA_CI_NO_SHM TETRA_SURFACE_TEST_CLI TETRA_STUDIO_TODEX \
    TETRA_STUDIO_FIREFOX_HEADED TETRA_SHADER_VULKAN_TEST MOZ_ENABLE_WAYLAND GDK_BACKEND \
    LIBGL_ALWAYS_SOFTWARE; do
    printf '%s=%s\n' "$name" "${!name}" >> "$GITHUB_ENV"
  done
  keep_work=1
  exit 0
fi
bash scripts/ci/with-headless-wayland.sh --socket wayland-go-gate -- xvfb-run -a "$@"
