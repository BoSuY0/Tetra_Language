#!/usr/bin/env bash
set -euo pipefail
umask 077

if [[ $# != 3 ]]; then
    echo 'Usage: bash phase9-api.sh BACKEND FRONT FRESH_REPORT_DIRECTORY' >&2
    exit 2
fi
backend=$(realpath -- "$1")
front=$(realpath -- "$2")
mkdir -- "$3"
work=$(realpath -- "$3")
cd -- "$work"
for tool in curl awk; do
    command -v "$tool" >/dev/null
done

server=
reactor=
cleanup() {
    if [[ -n $reactor ]]; then
        kill "$reactor" 2>/dev/null || true
        wait "$reactor" 2>/dev/null || true
    fi
    if [[ -n $server ]]; then
        kill "$server" 2>/dev/null || true
        wait "$server" 2>/dev/null || true
    fi
    rm -f -- backend.sock
}
trap cleanup EXIT

mkfifo ready backend-ready
SAMPLE_LOCAL=1 "$backend" >backend-ready 2>service.log &
server=$!
exec {worker_ready}<backend-ready
read -r -t 10 startup <&"$worker_ready"
[[ $startup == ready && -S backend.sock ]]
exec {worker_ready}<&-
"$front" >ready 2>reactor.log &
reactor=$!
exec {announce}<ready
if ! read -r -t 10 api_port <&"$announce" || [[ ! $api_port =~ ^[0-9]{1,5}$ ]]; then
    echo 'The front failed to announce its listener.' >&2
    exit 1
fi
exec {announce}<&-
rm -- ready backend-ready
url="http://127.0.0.1:$api_port"
order='{"name":"a \"quoted\" name","copies":2,"note":""}'
request() {
    local result
    result=$(curl --noproxy '*' -fsS --max-time 5 -H 'Content-Type: application/json' \
        --data-binary "$order" "$url/orders")
    [[ $result == "$order" ]]
}
[[ $(curl --noproxy '*' -fsS --max-time 5 "$url/health") == '{"ok":true}' ]]
bad=$(curl --noproxy '*' -sS --max-time 5 -o rejected.body -w '%{http_code}' \
    -H 'Content-Type: application/json' \
    --data-binary '{"name":17,"copies":2,"note":""}' "$url/orders")
[[ $bad == 400 ]]
bad=$(curl --noproxy '*' -sS --max-time 5 -o rejected.body -w '%{http_code}' \
    -H 'Content-Type: application/json' \
    --data-binary '{"name":"a","name":"b","copies":2,"note":""}' "$url/orders")
[[ $bad == 400 ]]

rss() {
    awk '$1 == "Rss:" { print $2; found = 1 } END { if (!found) exit 1 }' \
        "/proc/$1/smaps_rollup"
}

requests=${TETRA_API_SOAK_REQUESTS:-400}
[[ $requests =~ ^[0-9]{1,4}$ ]]
requests=$((10#$requests))
(( requests >= 100 && requests <= 2000 ))
for ((i = 0; i < 40; i++)); do request; done
start=$(rss "$server")
front_start=$(rss "$reactor")
peak=$start
front_peak=$front_start
printf 'requests completed\tbackend RSS (KiB)\treactor RSS (KiB)\n0\t%s\t%s\n' \
    "$start" "$front_start" >rss.tsv
for ((i = 1; i <= requests; i++)); do
    request
    sample=$(rss "$server")
    front_sample=$(rss "$reactor")
    if (( sample > peak )); then peak=$sample; fi
    if (( front_sample > front_peak )); then front_peak=$front_sample; fi
    printf '%s\t%s\t%s\n' "$i" "$sample" "$front_sample" >>rss.tsv
done
end=$(rss "$server")
front_end=$(rss "$reactor")
if (( end > peak )); then peak=$end; fi
if (( front_end > front_peak )); then front_peak=$front_end; fi
printf 'Backend requests=%s start=%s KiB peak=%s KiB end=%s KiB\n' \
    "$requests" "$start" "$peak" "$end" | tee rss-summary.txt
printf 'Reactor requests=%s start=%s KiB peak=%s KiB end=%s KiB\n' \
    "$requests" "$front_start" "$front_peak" "$front_end" | tee -a rss-summary.txt
# A pool may touch a few pages when two buffers meet for the first time. A leak of 41 bytes per
# request still exceeds the limit after 400 requests. Cap the transient growth too.
(( end - start <= 16 && peak - start <= 64 &&
   front_end - front_start <= 16 && front_peak - front_start <= 64 ))
