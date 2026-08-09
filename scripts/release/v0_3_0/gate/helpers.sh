#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/v0_3_0/gate/helpers.sh

gate_helper_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

source "$gate_helper_dir/preflight.sh"
source "$gate_helper_dir/reporting.sh"
source "$gate_helper_dir/checks.sh"
source "$gate_helper_dir/residual_risks.sh"
source "$gate_helper_dir/runtime_smoke.sh"
source "$gate_helper_dir/security.sh"
