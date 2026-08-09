#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/v1_0/gate/helpers.sh

gate_helper_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

source "$gate_helper_dir/reporting.sh"
source "$gate_helper_dir/checks.sh"
