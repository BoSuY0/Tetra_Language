#!/usr/bin/env bash
set -euo pipefail

case "${BASH_SOURCE[0]}" in
    /dev/fd/*|/proc/self/fd/*)
        script_dir="$(pwd -P)/scripts/tools"
        ;;
    *)
        script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
        ;;
esac
exec python3 "$script_dir/knowledge_graph.py" "$@"
