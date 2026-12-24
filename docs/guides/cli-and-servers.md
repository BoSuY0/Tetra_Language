# Build a command-line tool or HTTP service

Use the Linux x86-64 compiler for these examples. Run the commands from the repository root.
Install the OpenSSL command and its development files to check the service.

## Search a directory

```bash
mkdir -p .cache/portfolio
./tetra build --target linux-x64 --memory-runtime-v2 --runtime builtin \
  --actor-workers 3 --actor-limit 3 -O2 -g -o .cache/portfolio/tgrep \
  examples/cli/tgrep/main.t4
gdb -q -batch -se .cache/portfolio/tgrep -s .cache/portfolio/tgrep.debug \
  -ex 'info functions search_blocks'
```

Pass a literal pattern and a directory. Each worker searches a distinct set of files.
The search keeps a partial match across reads and prints each matching path once.
It does not follow symbolic links. Exit status 1 means no matches; status 2 means the search failed.
The authenticated runtime stops at its exit evidence checkpoint. Use a parent that resumes it
with SIGCONT, as the portfolio smoke test does.

## Serve JSON over HTTPS

Database clients and service frameworks are separate packages. This service uses only the
standard library. Create a private directory with a one-day test certificate, then build:

```sh
umask 077 && mkdir -p .cache/api
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 1 \
  -subj /CN=localhost -addext subjectAltName=DNS:localhost \
  -keyout .cache/api/key.pem -out .cache/api/certificate.pem
cp .cache/api/certificate.pem .cache/api/ca.pem
./tetra build -O2 -I . -l ssl -l crypto -o .cache/api/server \
  examples/cli/stdlib/https_json_server.tetra
```

Run the server in that directory. It prints its port and ends after the given number of
connections:

```sh
cd .cache/api && TETRA_TEST_HTTP_CONNECTIONS=1 ./server
```

Send a request from another terminal in the same directory. Replace `PORT`:

```sh
curl --cacert ca.pem -H 'Content-Type: application/json' -d '{"name":"Ada"}' \
  "https://localhost:PORT/items?copies=2"
```

Expect `{"item":"AdaAda"}`. The server accepts at most 8192 bytes of request head, 4096 bytes
of body and 128 bytes of name. It answers errors with 400, 404, 405, 413, 415 or 431.

For Linux x64 reactor waits, use the native linker as shown. It can load OpenSSL 3
directly. Explicit `--linker cc` supports synchronous calls but uses a blocking poll
for `core.wait_fd`. With a single worker, other actors cannot run during that poll.
Keep OpenSSL and the I/O capability on the entry thread. Secondary scheduler workers
have no independent libc thread-local storage. They cannot acquire the capability or
call functions with the `link` effect. A direct `await` stays on the owning actor.
