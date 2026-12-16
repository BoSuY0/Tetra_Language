#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
if [[ $# == 0 ]]; then
  set -- refresh
fi
exec python3 "$script_dir/knowledge_graph.py" "$@"
