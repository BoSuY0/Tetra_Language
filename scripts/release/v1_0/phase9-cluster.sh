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
    rm -f -- ca.key broker.key node-1.key node-2.key node-3.key
}
trap cleanup EXIT

"$compiler" build --target linux-x64 --memory-runtime-v2 --runtime builtin \
    --actor-workers 3 --actor-limit 32 -O2 -o "$work/cluster" "$entry"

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
openssl ca -gencrl -config ca.conf -out crl.pem >>pki.log 2>&1

mkfifo broker.out 1.out 2.out 3.out
"$compiler" actor-net --addr 127.0.0.1:0 --tls-cert broker.pem --tls-key broker.key \
    --client-ca ca.pem --client-crl crl.pem --report transport.json >broker.out 2>broker.err &
broker=$!
exec {broker_stdout}<broker.out
read -r -t 8 line <&"$broker_stdout"
[[ $line =~ ^Actor\ network\ broker\ listening\ on\ (127\.0\.0\.1:[0-9]+)$ ]]
address=${BASH_REMATCH[1]}

start_node() {
    local id=$1
    "$compiler" actor-net node --addr "$address" --server-name localhost \
        --tls-cert "node-$id.pem" --tls-key "node-$id.key" --broker-ca ca.pem \
        --broker-crl crl.pem -- "$work/cluster" "$id" >"$id.out" 2>"$id.err" &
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
kill -TERM "$node2"
wait "$node2" || true
node2=
read -r -t 8 line <&"$first"
[[ $line == 'node 2 lost; work completed on node 3' ]]
printf '%s\n' "$line"
wait "$client"
client=
