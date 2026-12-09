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
for tool in initdb pg_ctl postgres openssl curl awk shuf; do
    command -v "$tool" >/dev/null
done
if (( EUID == 0 )); then
    echo 'Run this test as an ordinary user; initdb refuses root.' >&2
    exit 2
fi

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
    if [[ -f db/postmaster.pid ]]; then
        pg_ctl -D db -m fast -w -t 15 stop >>postgres.log 2>&1
    fi
    rm -f -- password key.pem backend.sock
}
trap cleanup EXIT
openssl rand -hex 32 | tr -d '\n' >password
initdb -D db -U tetra_api --auth=scram-sha-256 --pwfile="$work/password" \
    --no-locale -E UTF8 --no-sync >initdb.log 2>&1
printf '%s\n' 'hostssl all all 127.0.0.1/32 scram-sha-256' >db/pg_hba.conf
openssl req -x509 -nodes -newkey rsa:2048 -days 1 -sha256 -subj '/CN=localhost' \
    -addext 'subjectAltName=DNS:localhost' -keyout key.pem -out ca.pem >openssl.log 2>&1

port=$(shuf -i 21000-39000 -n 1)
cat >db/postgresql.auto.conf <<CONF
listen_addresses = '127.0.0.1'
port = $port
unix_socket_directories = ''
ssl = on
ssl_cert_file = '../ca.pem'
ssl_key_file = '../key.pem'
ssl_min_protocol_version = 'TLSv1.3'
CONF
pg_ctl -D db -l postgres.log -t 15 -w start >pg-start.log 2>&1

mkfifo ready backend-ready
TETRA_DB_PORT=$port TETRA_API_LOCAL=1 "$backend" <password >backend-ready 2>service.log &
server=$!
exec {worker_ready}<backend-ready
read -r -t 10 startup <&"$worker_ready"
[[ $startup == ready && -S backend.sock ]]
exec {worker_ready}<&-
"$front" >ready 2>reactor.log &
reactor=$!
exec {announce}<ready
if ! read -r -t 10 api_port <&"$announce" || [[ ! $api_port =~ ^[0-9]{1,5}$ ]]; then
    echo 'tetra-api failed to announce its listener.' >&2
    exit 1
fi
exec {announce}<&-
rm -- ready backend-ready password
url="http://127.0.0.1:$api_port"
request() {
    local result
    result=$(curl --noproxy '*' -fsS --max-time 5 -H 'Content-Type: application/json' \
        --data-binary '{"name":"a \"quoted\" name"}' "$url/names")
    [[ $result == '{"name":"a \"quoted\" name"}' ]]
}
[[ $(curl --noproxy '*' -fsS --max-time 5 "$url/health") == '{"ok":true}' ]]
bad=$(curl --noproxy '*' -sS --max-time 5 -o rejected.body -w '%{http_code}' \
    -H 'Content-Type: application/json' --data-binary '{"name":17}' "$url/names")
[[ $bad == 400 ]]
bad=$(curl --noproxy '*' -sS --max-time 5 -o rejected.body -w '%{http_code}' \
    -H 'Content-Type: application/json' --data-binary '{"name":"a","name":"b"}' "$url/names")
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
# One page of allocator noise is normal. Cap both the retained and transient growth.
(( end - start <= 4 && peak - start <= 64 &&
   front_end - front_start <= 4 && front_peak - front_start <= 64 ))
