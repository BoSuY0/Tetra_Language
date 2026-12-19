# Build a command-line tool or HTTP service

Use the Linux x86-64 compiler for these examples. Run the commands from the repository root.
Install OpenSSL development files and PostgreSQL tools to check the service.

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

## Check a service with PostgreSQL

Follow the [native setup](../../examples/services/tetra-api/acceptance.md#native-b0b11)
to select the compiler and private directory. Run from the repository root:

```sh
env PATH='' "$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost -l ssl -l crypto \
    -o "$work/order-test" testdata/selfhost/backend_order.t4
env -i PATH='' "$work/order-test" "$cc" "$work"
```

For Linux x64 reactor waits, use the native linker as shown. It can load OpenSSL 3
directly. Explicit `--linker cc` supports synchronous calls but uses a blocking poll
for `core.wait_fd`. With a single worker, other actors cannot run during that poll.
Keep OpenSSL and the I/O capability on the entry thread. Secondary scheduler workers
have no independent libc thread-local storage. They cannot acquire the capability or
call functions with the `link` effect. A direct `await` stays on the owning actor.

The front accepts 32 clients. Each has a private Unix stream to the backend and two
4096-byte forwarding windows. It closes idle connections after two seconds and limits
each connection to 30 seconds. Responses to pipelined requests stay in order.
The backend reads
`TETRA_DB_PORT` from the environment, `ca.pem` from its working directory, and the
database password from stdin. Pass only the password bytes, with no trailing newline.
The check starts a private PostgreSQL instance. The server must verify the TLS certificate and
complete SCRAM authentication before it accepts requests. It executes `SELECT $1::text` with a
bound parameter and treats the result as data when it encodes JSON.

`GET /health` returns a health response. Send `POST /names` with
`Content-Type: application/json` and a short `{"name":"Ada"}` body.
The backend limits each request to a 4096-byte header, a 1024-byte body and three seconds.
`TETRA_DB_CONNECTIONS` selects 1–8 database sessions per process (default 2). Up to 16
requests wait in arrival order. The one-second database deadline includes queueing, query
and commit. A full queue, no live sessions or a database timeout returns 503. Disconnecting
discards an active database connection. The owner reconnects without blocking other clients.
On normal release, rollback if needed and `DISCARD ALL` have a separate 500 ms budget.

The smoke rejects invalid JSON and records memory use after warm-up. The same driver
then holds a real database lock and checks health and unrelated SQL before releasing
it. It repeats with one connection and with two workers separately. PostgreSQL must
include `pg_stat_statements`. Run the pool and generated adapter checks separately:

```sh
env PATH='' "$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost -l ssl -l crypto \
    -o "$work/database-test" testdata/selfhost/backend_database.t4
env -i PATH='' "$work/database-test" "$cc" "$work"
```
