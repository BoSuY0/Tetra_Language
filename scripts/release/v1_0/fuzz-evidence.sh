#!/usr/bin/env bash
set -euo pipefail

require_fuzz_mutations() {
    local target=$1 log=$2
    # Go includes the seed and cached corpus in its execution count. Require a
    # completed baseline and at least one additional, generated input.
    if ! awk '
        /^fuzz: / {
            for (i = 2; i < NF; i++) {
                if ($i == "completed," && $(i+1) == "now" && $(i+2) == "fuzzing" &&
                    $(i-1) ~ /^[0-9]+\/[0-9]+$/) {
                    split($(i-1), coverage, "/")
                    baseline = coverage[2] + 0
                    ready = (coverage[1] + 0 == baseline)
                }
                if ($i == "execs:" && $(i+1) ~ /^[0-9]+$/) executions = $(i+1) + 0
            }
        }
        END { exit !(ready && executions > baseline) }
    ' "$log"; then
        printf '%s did not record any mutations after its baseline.\n' "$target" >&2
        return 1
    fi
}
