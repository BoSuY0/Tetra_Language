# tetra-service

A service host for Linux x64, written in Tetra. A handler is a chain of small functions. Each
function returns the next operation: a query, a transaction step, a timer, an outbound call or a
reply. The host waits for the result and then calls the next function with it. Handlers contain
no `unsafe` code, pointers, system calls or event loops.

## Tutorial

This service answers a greeting and stores notes. The complete file is
[tutorial/notes.t4](tutorial/notes.t4).

`Work` is what one request remembers between its steps. Every request starts with a fresh copy.

```tetra
module tutorial.notes

import service.error as error
import service.host as svc

struct Work:
    title: svc.Text

typealias Exchange = svc.Exchange
typealias Next = svc.Next<Work>

func hello(x: inout Exchange, w: inout Work) -> Next throws svc.Error:
    let name = try svc.path(x, "name")
    svc.open_object(x, "")
    svc.field(x, "hello", name)
    svc.close_object(x)
    return svc.send<Work>(x, 200)
```

A step that needs the database binds its parameters and names the step that continues:

```tetra
func create(x: inout Exchange, w: inout Work) -> Next throws svc.Error:
    let input = try svc.object(x)
    w.title = try svc.member_string(x, input, "title", 1, 200)
    svc.bind(x, w.title)
    return svc.query(x, "INSERT INTO notes (title) VALUES ($1) RETURNING id", 1, created)

func created(x: inout Exchange, w: inout Work) -> Next throws svc.Error:
    if !svc.next_row(x):
        throw error.reject(error.Reason.internal)
    let id = svc.cell_long(x, 0)
    svc.open_object(x, "")
    svc.field_long(x, "id", id)
    svc.field(x, "title", w.title)
    svc.close_object(x)
    return svc.send<Work>(x, 201)
```

`main` registers the routes and runs until SIGTERM:

```tetra
func main() -> Int
uses alloc, capability, io, link, mem, runtime:
    var app = svc.service(fresh())
    svc.get(app, "/hello/{name}", hello)
    svc.post(app, "/notes", create)
    svc.body_limit(app, 2048)
    return svc.run(app)
```

Build and run it from the repository root:

```sh
./tetra build -O2 -I . -I packages/tetra-service --actor-workers=1 -l ssl -l crypto \
    -o notes packages/tetra-service/tutorial/notes.t4
SERVICE_LISTEN=127.0.0.1:8080 ./notes
curl http://127.0.0.1:8080/hello/Ada
```

`/notes` needs `SERVICE_DB_HOST` and its companions from the table below, and this table:

```sql
CREATE TABLE notes (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, title text NOT NULL);
```

Without a database `/notes` answers 500 and `/hello` still works.

[orders/](orders/) is a larger example: bearer tokens, a conditional stock update, an order and an
outbox row in one transaction, and a call to an HTTPS peer after the commit.

## Handlers

| Step returns | Meaning |
| --- | --- |
| `query(x, sql, max_rows, then)` | One statement with the bound parameters. |
| `begin(x, then)`, `commit(x, then)`, `rollback(x, then)` | A transaction on one session. |
| `sleep(x, ms, then)` | Continue later. |
| `fetch(x, upstream, target, then)` | GET from a configured upstream. |
| `submit(x, upstream, target, then)` | POST the JSON written so far. |
| `receive(x, then)` | The next part of a streamed request body. |
| `stream(x, status, type, then)`, `flush(x, then)`, `finish(x)` | A streamed response. |
| `send(x, status)` | The written text as the whole response. |
| `jump(x, then)` | Another step at once. |
| `forward(x)` | Middleware only: go on. |
| `done(x)` | Jobs only: success. |

- `otherwise(next, step)` handles a failure of one operation. `failure(x)` tells what happened.
  Without it, the request ends with the matching error response.
- `within(x, ms)` gives the next outbound call less time than the request has left.
- A disconnect, a deadline or an error before `commit` rolls the transaction back. The session
  returns to the pool clean, or the pool replaces it.
- While a transaction is open, only statements, `commit`, `rollback` and `sleep` are allowed. A
  call to an upstream, `receive` or a streamed response there is a bug in the handler and gives
  500. `send` with an open transaction rolls it back.
- The host never repeats a statement or a POST. A lost connection during `commit` gives
  `unknown_outcome`, so let clients send an idempotency key.
- `svc.Text` values live in the request arena until the reply is complete. `mark` and `rewind`
  release them earlier in long loops.
- For a streaming route, finish reading before the response starts.
- The deadline also ends steps that never wait, after at most 32 of them.

Input: `path`, `query_value`, `header`, `bearer`, `object`, `member_string`, `member_number`,
`element`, `text`, `integer`, `long`. A bad value gives 400 with the field name and never repeats
the value. Output: `open_object`, `field`, `field_number`, `field_long`, `field_true`, `item`,
`write`, `write_text`, `set_header`, `media`. `set_header` refuses the names that the host sets:
framing, `Connection`, `Host`, `Date`, `Content-Type` and `X-Request-Id`.

## Routes, middleware and jobs

```tetra
svc.before(app, authenticate)       // applies to every later route
svc.after(app, add_header)          // runs before the response head, also for errors
svc.get(app, "/files/{name}", file)
svc.deadline(app, 60000)            // options change the route added last
svc.stream_body(app, 50000000)
let mail = svc.job(app, send_mail)  // start it with svc.enqueue(x, mail, payload)
svc.every(app, 500, deliver)
```

- A literal segment wins over a parameter. An unknown path gives 404. A known path with another
  method gives 405 with `Allow`. HEAD uses the GET route.
- The host keeps a valid `X-Request-Id` or creates one, and returns it with every reply to a
  complete request head, also with 404, 405 and the pages of the host. A request that breaks
  HTTP itself gets an empty 400, 413, 431 or 501 without it.
- Errors look like `{"error":{"code":"invalid_input","field":"title","request_id":"..."}}`.
- The job queue lives in memory and refuses work when full. Use an outbox row for work that must
  survive a crash.
- A scheduled job runs in the first worker. `enqueue` also starts it early, in the worker of that
  request and without the payload. In one worker its runs never overlap: calls during a run lead
  to one more run. Another worker can run it at the same time, so claim rows with
  `FOR UPDATE SKIP LOCKED`, as [orders/outbox.t4](orders/outbox.t4) does.
- `/healthz`, `/readyz` and `/metrics` answer even when every request slot is busy. They are
  public on the service address, so hide them at the proxy if that matters.

| Code | Status | Cause |
| --- | --- | --- |
| `invalid_input` | 400 | A missing or bad value. |
| `unauthorized`, `forbidden` | 401, 403 | Thrown by a handler or middleware. |
| `not_found`, `conflict` | 404, 409 | Thrown by a handler. |
| `request_timeout` | 408 | The body stopped arriving. |
| `too_large` | 413 | The body exceeds the limit of the route, or JSON has too many values. |
| `unsupported_media_type` | 415 | A JSON route got another type. |
| `overloaded`, `unavailable` | 503 | No free slot or session, or no database. |
| `deadline_exceeded` | 504 | The request deadline passed. |
| `upstream_failed` | 502 | An outbound call failed. |
| `unknown_outcome`, `internal` | 500 | A lost commit, or a bug in a handler. |

## Configuration

Only environment variables that start with `SERVICE_` count. An unknown name, a bad value or a
contradiction stops the start with exit code 78 and names the variable, never the value. Exit
code 3 means that a file, address or host does not work. With several workers it also stops the
start; a worker that is replaced later keeps trying.

| Variable | Default | Meaning |
| --- | --- | --- |
| `SERVICE_LISTEN` | `127.0.0.1:8080` | IPv4, `[::1]` or `[::]` with a port. Zero picks one. |
| `SERVICE_WORKERS` | 1 | Worker processes. |
| `SERVICE_CLIENTS` | 256 | Client connections of one worker. |
| `SERVICE_REQUESTS` | 128 | Requests in progress in one worker, fewer than clients. |
| `SERVICE_HEAD_BYTES` | 8192 | Request head limit. |
| `SERVICE_BODY_BYTES` | 65536 | Buffered body limit. A route can lower it. |
| `SERVICE_STREAM_BYTES` | 67108864 | Largest streamed body. |
| `SERVICE_REPLY_BYTES` | 65536 | Buffered reply and one streamed part. |
| `SERVICE_ARENA_BYTES` | 65536 | Texts and rows of one request. |
| `SERVICE_REQUEST_MS` | 10000 | Request deadline. |
| `SERVICE_IDLE_MS` | 30000 | Idle connection and head timeout. |
| `SERVICE_DRAIN_MS` | 10000 | Time to finish after SIGTERM. |
| `SERVICE_JOB_SLOTS`, `SERVICE_JOB_QUEUE` | 2, 64 | Running and waiting jobs. |
| `SERVICE_MEMORY_KIB` | 524288 | Memory above which readiness fails. |
| `SERVICE_DB_HOST`, `SERVICE_DB_PORT` | none, 5432 | The host turns the database on. |
| `SERVICE_DB_NAME`, `SERVICE_DB_USER` | none | Required with a host. |
| `SERVICE_DB_PASSWORD_FILE` | none | Required. Only its owner may have access. |
| `SERVICE_DB_CA`, `SERVICE_DB_TLS_NAME` | system, host | Trust file and certificate name. |
| `SERVICE_DB_POOL` | 4 | Sessions of one worker. |
| `SERVICE_DB_WAIT_MS` | 1000 | Longest wait for a session or an upstream connection. |
| `SERVICE_DB_CONNECT_MS` | 3000 | Connection timeout. |
| `SERVICE_UPSTREAM<n>_URL` | none | Upstream 1 to 4, `http://` or `https://`. |
| `SERVICE_UPSTREAM<n>_ADDRESS` | from DNS | Fixed address. |
| `SERVICE_UPSTREAM<n>_CA` | system | Trust file. |
| `SERVICE_UPSTREAM<n>_TOKEN_FILE` | none | Bearer token for each call. |
| `SERVICE_UPSTREAM<n>_CONNECTIONS` | 8 | Connections of one worker. |

SIGTERM or SIGINT starts the drain: idle connections close, running requests finish and the
process exits with status 0. What still runs after `SERVICE_DRAIN_MS` is rolled back and cut, and
the log says so. A second signal exits at once. Set these for the database role, so
that PostgreSQL stops the work of a client that is gone:

```sql
ALTER ROLE app SET client_connection_check_interval = '250ms';
ALTER ROLE app SET idle_in_transaction_session_timeout = '15s';
```

## Decisions

**Steps and not a task for each request.** Both models ran the same five steps against two
sessions with one scheduler worker (`prototype/compare.t4`, 20000 requests, three rounds):

| Clients | Steps, requests/s | Tasks, requests/s | Steps p99 | Tasks p99 | KiB, steps/tasks |
| --- | --- | --- | --- | --- | --- |
| 1 | 3347-4030 | 2359-2567 | 0.8-1.5 ms | 1.2-1.6 ms | 10240/10230 |
| 16 | 4823-6226 | 3270-3442 | 4.0-12.7 ms | 10-14 ms | 10330/10410 |
| 128 | 3950-4517 | 2375-2577 | 38-59 ms | 81-82 ms | 10810/11320 |
| 250 | 3038-3136 | 1663-1965 | 123-135 ms | 204-254 ms | 11330/12360 |

Tasks read better, because locals survive a wait. Steps are faster, use less memory, and let the
host see every wait, so a deadline or a disconnect can end a request at any point.

**One inherited listener and not `SO_REUSEPORT`.** `prototype/listener.t4` connects 64 clients to
four listeners and lets one worker die before it accepts. With `SO_REUSEPORT`, the 15 to 20
clients in its queue are reset. With one shared queue, all 64 are served. A worker that is ahead
of another waits 1 ms before it accepts, which gave 16, 17, 16 and 16 of 65 connections.

The parent process owns the listener and replaces a worker that dies after 100 ms, then 200 ms and
so on up to 5 s. A worker that ran for 10 s starts again at 100 ms.

## Measurements

100000 requests of the order service: half read an order, a fifth create one, a tenth list
orders, and the rest are repeats, health checks and requests that must fail. PostgreSQL and the
peer use TLS, each worker has two sessions, and everything runs on one machine. The numbers cover
the last 90000 requests.

| Workers | Clients | Commit | Requests/s | p50 ms | p95 ms | p99 ms | KiB in all | Descriptors |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 32 | disk | 989 | 26.8 | 74.3 | 124.4 | 12044 | 47 |
| 4 | 32 | disk | 2326 | 8.3 | 40.3 | 72.1 | 46116 | 96 |
| 1 | 128 | disk | 802 | 135.2 | 348.5 | 534.6 | 14532 | 143 |
| 4 | 128 | disk | 2688 | 35.4 | 101.3 | 174.1 | 48700 | 192 |
| 1 | 32 | fast | 1941 | 14.8 | 31.1 | 44.9 | 12072 | 47 |
| 4 | 32 | fast | 6593 | 4.2 | 13.0 | 19.2 | 45704 | 96 |
| 1 | 128 | fast | 1953 | 60.0 | 111.7 | 150.2 | 14548 | 143 |
| 4 | 128 | fast | 6796 | 16.3 | 34.6 | 54.5 | 48868 | 192 |

Every answer was checked, and stock, orders, outbox and peer agreed at the end of each run. The
machine was shared with builds: the load average was 16 to 21 on 32 threads. Earlier runs with
32 clients and disk commits gave 818 to 1259 requests/s with one worker and 2115 to 4094 with
four, so expect such differences.

"Fast" sets `synchronous_commit = off`, which shows the cost of the service without the
disk. Resident memory grew by at most 240 KiB after the first tenth. The number of descriptors
was the same after the first tenth and at the end, counted without idle upstream connections.

## Checks

```sh
./tetra test --require-tests packages/tetra-service
```

The drivers start a private PostgreSQL, an HTTPS peer and the service, and stop them again. Build
`orders/main.t4` as `orders`, `drivers/peer.t4` as `peer` and `drivers/probe.t4` as `probe` with
the build command above. Then run each driver in a fresh directory next to them, with mode 0700:

| Driver | What it proves |
| --- | --- |
| `drivers/orders.t4` | Locks, cancellation, deadlines, overload, restart of PostgreSQL. |
| `drivers/features.t4` | Routing, protocol errors, streaming, timers, jobs, drain. |
| `drivers/workers.t4` | Sharing, crashes, backoff, a group stop. |
| `drivers/settings.t4` | Refused configuration, no secret in any output. |
| `drivers/chaos.t4` | Leaving clients and dying sessions. Arguments: rounds, workers. |
| `drivers/mixed.t4` | Volume. Arguments: workers, sessions, clients, requests, 0 for fast commit. |

## Limits

- Linux x64 only. Clients speak plain HTTP/1.1, so put a TLS proxy in front.
- Addresses of the database and the upstreams are resolved once, at the start.
- PostgreSQL and HTTPS peers must offer TLS 1.3.
- Outbound calls are GET, or POST with JSON, without own headers. An answer is at most 8 MiB.
- The parameters of one statement hold at most `SERVICE_BODY_BYTES` plus 64 KiB, and 8 MiB. A
  JSON document holds one value for each 16 bytes of `SERVICE_BODY_BYTES`, 4096 by default. SQL
  text has at most 64 KiB. All sessions of a worker together buffer at most 256 MiB.
- Statement errors carry no SQLSTATE. Detect conflicts in SQL, for example with `ON CONFLICT`.
- The log gives the cause of a failed statement, but the pool hides why it cannot connect.
- A client that closes its sending side counts as gone.
- A request head that stops halfway ends without an answer.
- With one worker there is no parent process, so the process manager must restart it.
- If the parent process is killed, its workers end at once.
- [gaps/](gaps/) has a small program for each compiler and library limit met here.
