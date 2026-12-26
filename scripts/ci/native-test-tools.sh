#!/usr/bin/env bash
set -euo pipefail
# Install what the native tests and the desktop checks need on a hosted Linux runner.
[[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_OS:-} == Linux && $# == 0 ]]

sudo apt-get update
sudo apt-get install -y --no-install-recommends weston xvfb xauth ripgrep libvulkan-dev \
  mesa-vulkan-drivers libxkbcommon-x11-0 libx11-xcb1 libxi6 libxrandr2 libxcursor1 \
  libwayland-cursor0 spirv-tools bubblewrap llvm lld clang binutils openssl openssh-client \
  curl jq git gzip gcc-multilib
# Ubuntu brings the linker for macOS only under a name with the version.
command -v ld64.lld >/dev/null || sudo ln -s "$(ls /usr/lib/llvm-*/bin/ld64.lld | tail -n 1)" \
  /usr/bin/ld64.lld
ld64.lld --version
if [[ -r /proc/sys/kernel/apparmor_restrict_unprivileged_userns ]]; then
  sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
fi
# The browser tests start Chromium by this path. The runner image brings Google Chrome.
if [[ ! -x /usr/lib/chromium/chromium ]]; then
  chrome=$(dirname "$(realpath "$(command -v google-chrome)")")
  sudo ln -sfn "$chrome" /usr/lib/chromium
  sudo ln -sf chrome "$chrome/chromium"
fi
command -v chromium >/dev/null || sudo ln -s /usr/lib/chromium/chromium /usr/local/bin/chromium
chromium --version
for value in MOZ_ENABLE_WAYLAND=0 GDK_BACKEND=x11 LIBGL_ALWAYS_SOFTWARE=1 \
  TETRA_VERIFY_FREE_DISK_GIB=3; do
  printf '%s\n' "$value" >>"$GITHUB_ENV"
done
