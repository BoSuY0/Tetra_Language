#!/usr/bin/env bash
set -euo pipefail
umask 077

if [[ $# != 3 ]]; then
    echo "Usage: bash ${BASH_SOURCE[0]} COMPILER ENTRY FRESH_REPORT_DIR" >&2
    exit 2
fi
compiler=$(realpath -- "$1")
entry=$(realpath -- "$2")
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
mkdir -- "$3"
work=$(realpath -- "$3")
cd -- "$work"
broker=
client=
node2=
node3=
proxy=
replacement=
cleanup() {
    local process
    for process in "$client" "$node2" "$node3" "$proxy" "$replacement" "$broker"; do
        if [[ -n $process ]]; then
            kill "$process" 2>/dev/null || true
            wait "$process" 2>/dev/null || true
        fi
    done
    rm -f -- ca.key broker.key node-1.key node-2.key node-3.key unknown.key revoked.key
    rm -f -- broker.out 1.out 2.out 3.out proxy.out replacement.out
}
trap cleanup EXIT

command -v socat >/dev/null || {
    echo 'The cluster link interruption check requires socat.' >&2
    exit 2
}
"$compiler" build --target linux-x64 --memory-runtime-v2 --runtime builtin \
    --actor-workers 3 --actor-limit 32 -o "$work/cluster" "$entry"
# The native linker resolves system libraries directly, without a C compiler driver.
linker=(--linker cc)
if [[ ${TETRA_NATIVE_LINKER:-0} == 1 ]]; then
    linker=()
fi
"$compiler" build --target linux-x64 "${linker[@]}" -l ssl -l crypto \
    -o "$work/transport" "${entry%/*}/transport.t4"

mkdir -- certdb
: > index.txt
printf '01\n' >serial
printf '01\n' >crlnumber
cat >ca.conf <<'CONFIG'
[ ca ]
default_ca = local
[ local ]
certificate = ca.pem
private_key = ca.key
database = index.txt
new_certs_dir = certdb
serial = serial
crlnumber = crlnumber
default_md = default
default_days = 1
default_crl_days = 1
crl_extensions = crl
x509_extensions = leaf
policy = names
copy_extensions = copy
[ names ]
commonName = supplied
# Strict clients ask for both identifiers. OpenSSL 4 does not add them by itself.
[ leaf ]
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always
[ crl ]
authorityKeyIdentifier = keyid:always
CONFIG
openssl req -x509 -nodes -newkey ed25519 -days 1 -subj '/CN=Phase 9 test CA' \
    -addext 'basicConstraints=critical,CA:true' -addext 'keyUsage=critical,keyCertSign,cRLSign' \
    -addext 'subjectKeyIdentifier=hash' \
    -keyout ca.key -out ca.pem >pki.log 2>&1

issue() {
    local cert=$1 name=$2 use=$3
    openssl req -new -nodes -newkey ed25519 -subj "/CN=$name" \
        -addext "subjectAltName=DNS:$name" -addext "extendedKeyUsage=$use" \
        -addext 'basicConstraints=critical,CA:false' -addext 'keyUsage=critical,digitalSignature' \
        -keyout "$cert.key" -out "$cert.csr" >>pki.log 2>&1
    openssl ca -batch -config ca.conf -in "$cert.csr" -out "$cert.pem" >>pki.log 2>&1
}

issue broker localhost serverAuth
for id in 1 2 3; do issue "node-$id" "tetra-node-$id" clientAuth; done
issue unknown unknown-node clientAuth
issue revoked revoked-node clientAuth
openssl ca -config ca.conf -revoke revoked.pem >>pki.log 2>&1
openssl ca -gencrl -config ca.conf -out crl.pem >>pki.log 2>&1

python3 "$here/phase9_cluster_fragment.py" "$work/transport" | tee fragment.log

mkfifo broker.out 1.out 2.out 3.out proxy.out replacement.out
"$work/transport" >broker.out 2>broker.err &
broker=$!
exec {broker_stdout}<broker.out
read -r -t 8 port <&"$broker_stdout"
[[ $port =~ ^[1-9][0-9]{0,4}$ && $port -le 65535 ]]

reject_peer() {
    local name=$1 reason=$2 result=0
    shift 2
    timeout 3s openssl s_client -quiet -tls1_3 -connect "127.0.0.1:$port" \
        -CAfile ca.pem -verify_hostname localhost -verify_return_error "$@" \
        </dev/null >"reject-$name.out" 2>"reject-$name.log" || result=$?
    [[ $result == 1 && ! -s reject-$name.out ]]
    grep -Fq -- "$reason" "reject-$name.log"
}
reject_peer absent 'alert certificate required'
reject_peer revoked 'alert certificate revoked' -cert revoked.pem -key revoked.key
reject_peer unknown 'unexpected eof' -cert unknown.pem -key unknown.key
printf '%s\n' 'Rejected missing, revoked, and unknown node identities.'

start_node() {
    local id=$1 listen_port=$2
    "$work/transport" "$id" "$listen_port" >"$id.out" 2>"$id.err" &
    node=$!
}

start_proxy() {
    local requested=$1 upstream=$2 line
    # Forward encrypted bytes only. The two Tetra peers still authenticate each other.
    socat -d -d "TCP4-LISTEN:$requested,bind=127.0.0.1,reuseaddr" \
        "$upstream" 2>proxy.out &
    proxy=$!
    exec {proxy_log}<proxy.out
    while IFS= read -r -t 5 line <&"$proxy_log"; do
        printf '%s\n' "$line" >>proxy.log
        if [[ $line =~ listening\ on\ AF=2\ 127\.0\.0\.1:([0-9]+)$ ]]; then
            proxy_port=${BASH_REMATCH[1]}
            [[ $proxy_port -ge 1 && $proxy_port -le 65535 ]] || return 1
            [[ $requested == 0 || $requested == "$proxy_port" ]]
            return
        fi
    done
    return 1
}

reap_proxy() {
    local status=0
    wait "$proxy" || status=$?
    proxy=
    cat <&"$proxy_log" >>proxy.log || return 2
    exec {proxy_log}<&-
    return "$status"
}

stop_proxy() {
    kill -TERM -- "$proxy"
    local status=0
    reap_proxy || status=$?
    [[ $status == 143 ]]
}

child_pid() {
    local relay=$1 pid
    read -r -d '' pid <"/proc/$relay/task/$relay/children" || true
    [[ $pid =~ ^[1-9][0-9]*$ ]] || return 1
    printf '%s\n' "$pid"
}

upstream="TCP4:127.0.0.1:$port"
start_proxy 0 "$upstream"
start_node 2 "$proxy_port"
node2=$node
exec {second}<2.out
read -r -t 8 line <&"$second"
[[ $line == ready ]]
actor_pid=$(child_pid "$node2")
start_node 3 "$port"
node3=$node
exec {third}<3.out
read -r -t 8 line <&"$third"
[[ $line == ready ]]
start_node 1 "$port"
client=$node
exec {first}<1.out
read -r -t 8 line <&"$first"
[[ $line == 'node 2: remote exits and supervised restart verified' ]]
printf '%s\n' "$line"
read -r -t 8 line <&"$first"
[[ $line == 'ready for link interruption' ]]
stop_proxy
read -r -t 8 line <&"$first"
[[ $line == 'node 2 link interrupted' ]]
# Make the first reconnect fail after accepting TCP, then restore the proxy.
start_proxy "$proxy_port" UNIX-CONNECT:missing-upstream
proxy_status=0
reap_proxy || proxy_status=$?
[[ $proxy_status == 1 ]]
grep -Fq 'No such file or directory' proxy.log
start_proxy "$proxy_port" "$upstream"
read -r -t 8 line <&"$first"
[[ $line == 'node 2 reconnected and rejected its stale reference' ]]
[[ $(child_pid "$node2") == "$actor_pid" ]]
printf '%s\n' "$line"
read -r -t 8 line <&"$first"
[[ $line == 'ready for node failure' ]]
kill -KILL -- "$actor_pid"
node2_status=0
wait "$node2" || node2_status=$?
[[ $node2_status == 25 ]]
node2=
read -r -t 8 line <&"$first"
[[ $line == 'node 2 lost; node 3 completed work and a supervised restart' ]]
printf '%s\n' "$line"
wait "$client"
client=

# A restarted broker can still authenticate but must not roll a live node's epoch back.
reap_proxy || true
"$work/transport" >replacement.out 2>replacement.err &
replacement=$!
exec {replacement_stdout}<replacement.out
read -r -t 8 replacement_port <&"$replacement_stdout"
[[ $replacement_port =~ ^[1-9][0-9]{0,4}$ && $replacement_port -le 65535 ]]
start_proxy 0 "$upstream"
exec {second}<&-
start_node 2 "$proxy_port"
node2=$node
exec {second}<2.out
read -r -t 8 line <&"$second"
[[ $line == ready ]]
stop_proxy
start_proxy "$proxy_port" "TCP4:127.0.0.1:$replacement_port"
node2_status=0
wait "$node2" || node2_status=$?
node2=
[[ $node2_status == 30 ]]
printf '%s\n' 'node 2 refused an older epoch from an authenticated replacement broker'
