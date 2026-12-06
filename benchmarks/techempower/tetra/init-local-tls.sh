#!/usr/bin/env sh
set -eu

database=${1:?database certificate directory required}
trust=${2:?public trust directory required}
test -d "$database"
test -d "$trust"

# A running database may use these files. Keep an existing complete set.
if [ -f "$database/server.key" ] && [ -f "$database/server.crt" ] && [ -f "$trust/ca.pem" ]; then
  openssl verify -CAfile "$trust/ca.pem" -purpose sslserver -verify_hostname tfb-database \
    "$database/server.crt"
  exit
fi

umask 077
work=$(mktemp -d)
cleanup() {
  rm -f -- "$work/ca.key" "$work/ca.pem" "$work/server.key" "$work/server.csr" \
    "$work/server.crt" "$work/leaf.cnf"
  rmdir -- "$work"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 365 \
  -subj "/CN=Tetra local benchmark CA" -addext "basicConstraints=critical,CA:TRUE,pathlen:0" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" -keyout "$work/ca.key" -out "$work/ca.pem"
openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
  -subj "/CN=tfb-database" -keyout "$work/server.key" -out "$work/server.csr"
printf '%s\n' 'basicConstraints=critical,CA:FALSE' 'keyUsage=critical,digitalSignature' \
  'extendedKeyUsage=serverAuth' 'subjectAltName=DNS:tfb-database' > "$work/leaf.cnf"
openssl x509 -req -in "$work/server.csr" -CA "$work/ca.pem" -CAkey "$work/ca.key" \
  -set_serial 2 -days 365 -sha256 -extfile "$work/leaf.cnf" -out "$work/server.crt"
openssl verify -CAfile "$work/ca.pem" -purpose sslserver -verify_hostname tfb-database \
  "$work/server.crt"

install -m 0600 "$work/server.key" "$database/server.key"
if [ "$(id -u)" -eq 0 ]; then
  chown postgres:postgres "$database/server.key"
fi
install -m 0644 "$work/server.crt" "$database/server.crt"
install -m 0644 "$work/ca.pem" "$trust/ca.pem"
