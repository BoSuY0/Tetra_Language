# Linux x64 service

Use the native self-hosted compiler with matching standard assets. Build the origin with

```sh
api=examples/services/tetra-api
"$cc" build -O2 -l ssl -l crypto --actor-workers=1 -o "$work/api" "$api/main.t4"
"$cc" build -O2 --runtime builtin --actor-workers=1 -o "$work/front" "$api/front.t4"
```

The separate cc link mode does not provide scheduler suspension. Do not use it for this service.
See the [acceptance guide](acceptance.md) for prerequisites, locked consumers and measurement.

Use the [native order driver](acceptance.md#native-b0b11) for the two-process smoke.
It builds both programs and owns the disposable PostgreSQL cluster and TLS material.
The origin reads its test secret from stdin and the port from `TETRA_DB_PORT`. The public
listener is loopback only. With `TETRA_API_LOCAL=1` the origin binds `backend.sock` instead.
The front process connects to that socket from the same working directory.

## Migrating the local example

Rebuild both executables with the same compiler. Keep the existing port variable,
private `ca.pem` file, raw password bytes on stdin and socket directory. The original
`/health` and `/names` clients need no schema change. Allow for two database sessions
instead of one. If capacity is fixed, set `TETRA_DB_CONNECTIONS=1`; another SQL request
must then wait behind a held lease. A health check still runs.

For tenant jobs, start with a fresh local database. Apply
[`001_jobs.sql`](migrations/001_jobs.sql) once before enabling the key slots and
worker. It creates the jobs schema in one transaction. If it fails, fix the cause
and verify rollback before retrying. Do not drop a populated outbox to roll back an
application update. Stop the worker and keep the database for reconciliation.

## Handlers

- `GET /health` answers without taking a lease.
- `POST /names` takes a required UTF-8 name of 1–128 bytes and echoes the SQL result.
- `POST /greetings` accepts e.g. `{"name":"Ada","copies":2,"note":null}` and returns a
  typed row. Copies must be an integer in 1–4. A note is required but nullable (0–96 bytes).
  Both POST routes require application/json. Unknown and duplicate keys are errors.

Only main acquires I/O authority. The host owns the listener, requests and database pool.
A handler can return an immediate status or bind parameters and call `host.query`. The host
runs one statement in a transaction. It commits after one valid row. Failure rolls back or
discards the session. Never carry a field offset past the next decode, or store a request
buffer in a background task. Use `service.scope` for a dedicated asynchronous transaction,
not for a reactor with other owners. Drop invalidates handles; explicit close releases them.

For example, the names handler in [main.t4](main.t4) only decodes and binds:

```tetra
func names(ctx: inout host.Context) -> Int throws fault.Fault:
    let bytes = ctx.bytes
    let input = try decode_Name(ctx.data, bytes)
    let _ = try host.bind_text(ctx, input.name)
    return host.query(ctx, NAMES)
```

Keep SQL in the statement callback and decode its row in the reader. Neither the
handler nor its generated adapter takes a network capability. Only the entry point
declares `uses capability, io, link, runtime` and passes `core.cap_io()` to the host.
The host performs I/O, scheduler and library calls. See the [scoped transaction
fixture](../../../testdata/selfhost/backend_transaction.t4) for a dedicated owner and
the [negative cases](../../../testdata/selfhost/backend_controls.t4) for forbidden captures.

The origin admits 32 clients, with 4 KiB headers and a 1 KiB body. It has a 2 s idle limit
and a 3 s request deadline. SQL has at most 1 s including wait and transaction work.
Set `TETRA_DB_CONNECTIONS` to 1–8 (default 2); at most 16 requests wait in FIFO order.
Further SQL requests get 503. With no live session, SQL fails fast during reconnect.
The front pauses admission at 32 clients, with 4096 bytes per direction per client.
It has a 2 s idle deadline and a 30 s connection lifetime.

## Schema and conversions

Each schema line gives record, field, type, minimum and maximum. Keep records contiguous.
Use Tetra identifiers, text or nonnegative int, and append ? to allow null. Bounds count
decoded UTF-8 bytes or integer values. Field numbers in diagnostics start at one.
SQL must return exactly the declared labels in order. Use parameter binds for all values.

```sh
"$cc" build -I . -I tetra-compiler --runtime builtin -o "$work/gen" tools/backend_adapters/main.t4
api=examples/services/tetra-api
"$work/gen" < "$api/api.schema" > "$work/records.t4"
diff -u "$api/main.parts/records.t4" "$work/records.t4"
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost -l ssl -l crypto \
    -o "$work/database-test" testdata/selfhost/backend_database.t4
env -i PATH='' "$work/database-test" "$cc" "$work"
```

The native fixture also checks the legacy and stepped pools, in-flight COMMIT,
transaction cleanup, PostgreSQL restart and actual HTTP requests. Use a new private
work directory and the disposable database tools from the integration guide.

Review and replace the generated part after a schema edit. The check rejects stale output.
The PostgreSQL value module supports text format: UUID v4/v7, exact decimal (18 coefficient
digits and scale 0–18), UTC microseconds in years 1–9999, RFC 3339 with explicit offset,
ISO timestamptz, hex bytea, JSONB and one-dimensional nullable int4 arrays. Precision loss,
leap seconds and unsupported forms are errors. Use ISO DateStyle and hex bytea output.
The server validates PostgreSQL-specific numeric limits and normalizes JSONB. Keep the
SQL null flag separate from empty bytes and empty arrays.

## Observing a private run

Use `GET /health` for liveness and `GET /ready` before sending SQL work. Scrape
`GET /metrics` over loopback for Prometheus text. Admission counts application handlers,
excluding readiness and scrape traffic. Latencies cover admission to queueing a response
or cancellation. A held pool slot includes pending reset. The 250 ms sample measures
scheduler delay, live tasks, descriptors and resident KiB. At `TETRA_RSS_LIMIT_KIB`
(default 65536), the service rejects new work before allocating handler storage.
The health and metrics responses use reserved storage. This is admission control, not
a guarantee against an OS kill. A panic, bounds trap or unrecoverable heap failure is
fatal. Retain a private symbolized diagnostic and restart from durable state.

Build the native collector from the repository root:

```sh
env PATH='' "$cc" build -O2 -I tetra-compiler -I . -l ssl -l crypto \
    -o "$work/collector" tools/backend_telemetry/collector.t4
env -i PATH='' "$work/collector"
```

Pass its first stdout line as `TETRA_TRACE_PORT` to the service. The collector
validates each event within a 512-byte buffer. Use `--port PORT` to select a fixed
loopback port. Optional `--http-port PORT` exports OTLP JSON to a local
HTTP receiver. Never bind either side outside the private fixture. Events contain numeric
operations, W3C trace and span IDs, status and timing. No paths, headers, body or SQL text.
The service sends one nonblocking datagram per sampled span. The collector has a bounded
kernel receive queue, one in-flight export and no retries. The drop counter cannot see
receiver-side losses. Invalid traceparent values start new traces. Redirects drop context.

Signal both processes with SIGTERM or SIGINT. The origin stops accepting requests and
drains admitted work for at most 600 ms; the front process allows 900 ms. A second signal
forces exit. The private directory owner removes the Unix socket after both processes exit.

## Tenant jobs

Run the [native jobs driver](acceptance.md#native-b0b11) from the checkout.
The fixture requires OpenSSL and PostgreSQL. It applies `migrations/001_jobs.sql`
once to a fresh database. It uses disposable Ed25519 identities and exercises
two tenants, a real process kill and a local HTTPS peer.
Do not apply this example schema or its disposable database role to a deployed database.

Enable a key by setting `TETRA_JWT_A` or `TETRA_JWT_B` to its 32-byte public value in
unpadded base64url. Restart with both keys for overlap, then restart without the old one.
Requests require one Bearer header. The closed profile pins Ed25519 (OpenSSL 3), type
`at+jwt`, key ID a or b, issuer local-fixture, audience tetra-api, positive integer tenant,
scope jobs:read or jobs:write, and iat/exp Unix seconds (through 2038, lifetime up to 1 h).
No other fields are accepted. Authentication starts a new trace. Never use production keys.
See [JWT best practices](https://www.rfc-editor.org/rfc/rfc8725.html) and
[fully specified algorithms](https://www.rfc-editor.org/rfc/rfc9864.html).

- `POST /v1/jobs` requires write permission, an Idempotency-Key of 1–64 ASCII letters,
  digits, underscores or hyphens and application/json, e.g. `{"message":"local","priority":2}`.
  The message is 1–128 UTF-8 bytes and priority is 1–9. The tenant and key identify a job.
  The same canonical input returns its current status. A different input returns 409.
- `GET /v1/jobs/{uuid}` returns id, state and position, or 404 for an absent or foreign job.
  List in creation order with `GET /v1/jobs?limit=8&after=0`. Advance after to the last
  position received. Gaps are expected. Payloads are never included in status responses.
- `GET /v1/events` streams only this tenant's committed changes, in commit order.
  Send Last-Event-ID on reconnect. Store the ID only after processing. Replaying from an
  earlier ID repeats events. Outside the last 128 IDs, restart from an application snapshot
  after a 409. Batches contain at most eight events. Only one chunk per stream is queued.
  Four streams can run concurrently. Polling stops after about 1.8 s; the request and
  write deadlines still apply. Reconnect after EOF. An expired token must be renewed.

`TETRA_PEER_PORT` enables one delivery at a time against loopback with a dedicated
`peer-ca.pem` and verified localhost. The operation is the job UUID. A worker commits a
two-second claim and releases its SQL lease before POST /apply. The peer must deduplicate
that operation and implement POST /lookup (200 applied, 404 absent). On a lost response or
crash, reconcile before another write. A successful apply returns 200, a definitive
rejection 400, and a pre-application outage 503. Store done, failed or uncertain.
After four attempts, do not replay an uncertain result automatically. Inspect the peer's
operation record before manual recovery. With the worker off, pending jobs remain durable.

An attempt gets 1800 ms, including its first pool wait. The claim gets up to 1000 ms.
Lookup and apply together get at most 1000 ms. They leave at least 400 ms of the
budget for acknowledgment. An early reply leaves more time for the database commit.
If delivery fails repeatedly, check the peer certificate, database wait events and
oldest unfinished outbox row. Preserve the original operation ID on recovery.
See the [optional packages](../integrations/README.md) and
[typed job monitor](../../econet/shop_mesh/README.md#job-status) for separate builds.
For cross-file rename, incremental checks and lock replay, see the
[workspace guide](../../../tools/backend_workspace/README.md).
