#!/usr/bin/env bash
set -euo pipefail
umask 077

if [[ $# != 3 ]]; then
    echo 'Usage: bash scripts/release/v1_0/phase9-cluster.sh COMPILER ENTRY FRESH_REPORT_DIR' >&2
    exit 2
fi
compiler=$(realpath -- "$1")
entry=$(realpath -- "$2")
mkdir -- "$3"
work=$(realpath -- "$3")
cd -- "$work"
broker=
client=
node2=
node3=
cleanup() {
    local process
    for process in "$client" "$node2" "$node3" "$broker"; do
        if [[ -n $process ]]; then
            kill "$process" 2>/dev/null || true
            wait "$process" 2>/dev/null || true
        fi
    done
    rm -f -- ca.key broker.key node-1.key node-2.key node-3.key unknown.key revoked.key
    rm -f -- broker.out 1.out 2.out 3.out
}
trap cleanup EXIT

"$compiler" build --target linux-x64 --memory-runtime-v2 --runtime builtin \
    --actor-workers 3 --actor-limit 32 -O2 -o "$work/cluster" "$entry"
"$compiler" build --target linux-x64 --linker cc -l ssl -l crypto -O2 \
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
policy = names
copy_extensions = copy
[ names ]
commonName = supplied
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

mkfifo broker.out 1.out 2.out 3.out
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
    local id=$1
    "$work/transport" "$id" "$port" >"$id.out" 2>"$id.err" &
    node=$!
}

start_node 2
node2=$node
exec {second}<2.out
read -r -t 8 line <&"$second"
[[ $line == ready ]]
start_node 3
node3=$node
exec {third}<3.out
read -r -t 8 line <&"$third"
[[ $line == ready ]]
start_node 1
client=$node
exec {first}<1.out
read -r -t 8 line <&"$first"
[[ $line == 'single actor exit and restart on reachable node 2' ]]
printf '%s\n' "$line"
read -r -t 8 line <&"$first"
[[ $line == 'ready for node failure' ]]
read -r -d '' actor_pid <"/proc/$node2/task/$node2/children" || true
[[ $actor_pid =~ ^[1-9][0-9]*$ ]]
kill -KILL "$actor_pid"
node2_status=0
wait "$node2" || node2_status=$?
[[ $node2_status == 25 ]]
node2=
read -r -t 8 line <&"$first"
[[ $line == 'node 2 lost; work completed on node 3' ]]
printf '%s\n' "$line"
wait "$client"
client=
