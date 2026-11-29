#!/usr/bin/env bash
# Run one heavy command while holding the machine-wide wave-3 slots.
# HEAVY_SLOTS=n (default 1) holds n slots for n compiler processes at once.
set -u
D=/home/tetra/Desktop/Projects/Tetra_Language/.cache/memory-w3-20261011/locks
repo=/home/tetra/Desktop/Projects/Tetra_Language
mkdir -p "$D"
need="${HEAVY_SLOTS:-1}"
if (( need < 1 || need > 4 )); then echo "heavy: HEAVY_SLOTS must be 1..4" >&2; exit 2; fi
request="$$.$(date +%s%N)"
submitted=$SECONDS
ledger() {
  local event="$1" resource="$2" available="$3" result="$4" record
  shift 4
  record=$(jq -cn --arg event "$event" --arg id "$request" \
    --arg time "$(date -u +%FT%T.%NZ)" --arg session "${W3_SESSION:-?}" \
    --arg resource "$resource" --arg available "$available" --arg result "$result" \
    --arg need "$need" --arg age "$((SECONDS - submitted))" \
    --arg trust "${trust_status:-unknown}" --arg needs_trust "${HEAVY_REQUIRES_TRUST:-unknown}" \
    '{schema:"tetra.heavy.event.v1",event:$event,id:$id,time:$time,session:$session,
      slots:($need|tonumber),age_seconds:($age|tonumber),
      blocked_resource:(if $resource == "" then null else $resource end),
      available_kib:(if $available == "" then null else ($available|tonumber) end),
      exit_code:(if $result == "" then null else ($result|tonumber) end),
      memory_below_threshold:(if $event == "start" then
        (($available|tonumber) < 2097152 * ($need|tonumber)) else null end),
      v1_input_status:$trust,
      doomed_stale_trust:(if $event != "start" or $needs_trust != "1" or $trust == "unknown"
        then null else $trust == "stale" end),argv:$ARGS.positional}' --args -- "$@") || return 1
  # The separate ledger lock prevents concurrent appends from interleaving.
  {
    flock -x 9 && printf '%s\n' "$record" >&9
  } 9>>"$D/heavy.events.jsonl" || {
    echo '[heavy] warning: ledger write failed' >&2
    return 1
  }
}
ledger enqueue '' '' '' || exit 2
waited=0
while :; do
  fds=(); got=()
  for i in 1 2 3 4; do
    (( ${#fds[@]} >= need )) && break
    exec {fd}>>"$D/slot$i"
    if flock -n "$fd"; then fds+=("$fd"); got+=("$i"); else exec {fd}>&-; fi
  done
  # Memory guard: start only when at least 2 GiB per held slot is available.
  avail_kb=$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo)
  blocked=slots
  if (( ${#fds[@]} >= need && avail_kb < 2097152 * need )); then
    for fd in "${fds[@]}"; do flock -u "$fd"; exec {fd}>&-; done
    fds=()
    blocked=memory
    if (( waited % 120 == 0 )); then
      echo "[heavy] waiting for memory (${avail_kb} kB available)" >&2
    fi
  fi
  if (( ${#fds[@]} >= need )); then
    printf '%s slots=%s %s %s\n' "$(date +%FT%T)" "${got[*]}" "${W3_SESSION:-?}" "$*" \
      >> "$D/heavy.log"
    trust_status=$(python3 "$repo/tools/internal/verify/admission/runtime_trust_status.py" "$repo" \
      2>/dev/null) || trust_status=unknown
    case "$trust_status" in fresh|stale) ;; *) trust_status=unknown ;; esac
    ledger start '' "$avail_kb" '' "$@"
    "$@"; rc=$?
    for fd in "${fds[@]}"; do flock -u "$fd"; exec {fd}>&-; done
    ledger end '' "$avail_kb" "$rc"
    exit "$rc"
  fi
  for fd in "${fds[@]}"; do flock -u "$fd"; exec {fd}>&-; done
  ledger wait "$blocked" "$avail_kb" ''
  if (( waited % 120 == 0 )); then
    echo "[heavy] waiting for $need free slot(s) (${waited}s)" >&2
  fi
  sleep $(( 3 + RANDOM % 5 )); waited=$((waited + 5))
done
