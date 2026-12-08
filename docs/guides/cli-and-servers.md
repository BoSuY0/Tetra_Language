# Build a command-line tool or HTTP service

Use the Linux x86-64 compiler for these examples. Run the commands from the repository root.
Install OpenSSL development files and PostgreSQL tools to check the service.

## Search a directory

```bash
mkdir -p .cache/portfolio
./tetra build --target linux-x64 --memory-runtime-v2 --runtime builtin \
  --actor-workers 3 --actor-limit 3 -O2 -g -o .cache/portfolio/tgrep \
  examples/portfolio/tgrep/main.t4
gdb -q -batch -se .cache/portfolio/tgrep -s .cache/portfolio/tgrep.debug \
  -ex 'info functions search_blocks'
```

Pass a literal pattern and a directory. Each worker searches a distinct set of files.
The search keeps a partial match across reads and prints each matching path once.
It does not follow symbolic links. Exit status 1 means no matches; status 2 means the search failed.
The authenticated runtime stops at its exit evidence checkpoint. Use a parent that resumes it
with SIGCONT, as the portfolio smoke test does.

## Check a service with PostgreSQL

```bash
mkdir -p .cache/portfolio
./tetra build --target linux-x64 --linker cc -l ssl -l crypto -O2 \
  -o .cache/portfolio/tetra-api examples/portfolio/tetra-api/main.t4
./tetra build --target linux-x64 --runtime builtin -O2 \
  -o .cache/portfolio/tetra-api-front examples/portfolio/tetra-api/front.t4
bash scripts/release/v1_0/phase9-api.sh .cache/portfolio/tetra-api \
  .cache/portfolio/tetra-api-front .cache/portfolio/api-check
```

The frontend waits for loopback requests with async/await and epoll. It serves one
fixed-length request per connection and forwards it over a private Unix socket.
The backend reads
`TETRA_DB_PORT` from the environment, `ca.pem` from its working directory, and the
database password from stdin. Pass only the password bytes, with no trailing newline.
The check starts a private PostgreSQL instance. The server must verify the TLS certificate and
complete SCRAM authentication before it accepts requests. It executes `SELECT $1::text` with a
bound parameter and treats the result as data when it encodes JSON.

`GET /health` returns a health response. Send `POST /names` with
`Content-Type: application/json` and a short `{"name":"Ada"}` body.
The service bounds the header, body, and wait times. It serves one request per connection.
The check rejects invalid JSON and records memory use after a warm-up.
