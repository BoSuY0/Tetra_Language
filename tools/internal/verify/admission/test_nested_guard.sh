#!/usr/bin/env bash
set -euo pipefail

repo=/home/tetra/Desktop/Projects/Tetra_Language
client="${1:?pass the absolute path to the staged admission client}"
[[ "$client" = /* && -x "$client" ]] || { echo 'client is not executable' >&2; exit 2; }
if [[ "$(< /proc/self/cgroup)" == *tetraverify.slice/* ]]; then
  echo 'run this non-Go test outside an admitted scope' >&2
  exit 2
fi
work="$(mktemp -d "$repo/.cache/smart-tests-20261108/impl/admission/nested-test.XXXXXXXX")"
mkfifo "$work/waiter.err"
outer_pid=''
waiter_pid=''
cleanup() {
  if [[ -n "$outer_pid" ]]; then
    kill -TERM "$outer_pid" 2>/dev/null || :
    wait "$outer_pid" || :
  fi
  if [[ -n "$waiter_pid" ]]; then
    kill -TERM "$waiter_pid" 2>/dev/null || :
    wait "$waiter_pid" || :
  fi
}
trap cleanup EXIT

coproc OUTER {
  env -u TETRA_VERIFY_ADMISSION HEAVY_SLOTS=1 W3_SESSION=admission-nested-outer \
    "$client" /bin/bash -c 'printf "ready %s\n" "$$"; IFS= read -r go; "$1" /bin/sh -c "exit 7"' \
    nested-parent "$client" 2>"$work/outer.err"
}
outer_pid=$OUTER_PID
IFS= read -r ready <&"${OUTER[0]}" || { cat "$work/outer.err" >&2; exit 1; }
read -r label job_pid <<< "$ready"
[[ "$label" == ready && "$job_pid" =~ ^[0-9]+$ ]] || {
  echo 'outer job did not become ready' >&2
  exit 1
}
group="$(< "/proc/$job_pid/cgroup")"
unit="${group##*/}"
python3 - "$unit" <<'PY'
import socket, sys
with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as connection:
    connection.settimeout(10)
    connection.connect("\0tetra.verify." + sys.argv[1])
    data, rights, _, _ = connection.recvmsg(1, socket.CMSG_SPACE(16))
    if data or rights:
        raise SystemExit("outside process received a parent reservation")
PY

env -u TETRA_VERIFY_ADMISSION HEAVY_SLOTS=4 W3_SESSION=admission-nested-waiter \
  "$client" /bin/true 2>"$work/waiter.err" &
waiter_pid=$!
exec 3<"$work/waiter.err"
IFS= read -r line <&3 || { echo 'larger request did not wait' >&2; exit 1; }
[[ "$line" == *'waiting for'* ]] || { echo "unexpected waiter output: $line" >&2; exit 1; }
printf 'go\n' >&"${OUTER[1]}"
set +e
wait "$outer_pid"
rc=$?
set -e
outer_pid=''
if (( rc != 7 )); then
  cat "$work/outer.err" >&2
  echo "nested command returned $rc instead of 7" >&2
  exit 1
fi
kill -TERM "$waiter_pid" 2>/dev/null || :
wait "$waiter_pid" 2>/dev/null || :
waiter_pid=''
echo 'PASS: nested command used its parent reservation ahead of a blocked four-slot request'
