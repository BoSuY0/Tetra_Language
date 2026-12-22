# Tetra Redis

A RESP3 client for Valkey and Redis on Linux x64: a bounded pool, typed commands, publish and
subscribe, and helpers for caches, rate limits, leases and work queues. Everything runs in one
owner's `lib.core.net.reactor` queue and never blocks. Tested with Valkey 9.1.2. The server must
support `HELLO 3`; the queue helper needs `XPENDING IDLE` (6.2 or later).

The package uses `tetra-edge` for names, TCP and TLS. Build with
`-I packages/tetra-edge -I packages/tetra-redis -l ssl -l crypto`.

- `redis.link`: the server address and login. Example: `examples/session.t4`.
- `redis.batch`, `redis.command`: typed and free commands in one round trip, scripts and
  `MULTI`. Example: `examples/store.t4`.
- `redis.client`: the pool, deadlines, and a held connection for `WATCH`. Example:
  `examples/transfer.t4`.
- `redis.resp`: replies and the codec. Example: `examples/store.t4`.
- `redis.channel`: publish and subscribe. Example: `examples/news.t4`.
- `redis.cache`: cache-aside with one loader. Example: `examples/page.t4`.
- `redis.limit`: a shared rate limit. Example: `examples/throttle.t4`.
- `redis.lease`: a lease with a fencing number. Example: `examples/holder.t4`.
- `redis.queue`: a durable work queue. Example: `examples/worker.t4`.

Build and run an example from the repository root:

```sh
./tetra build -O2 -I . -I packages/tetra-edge -I packages/tetra-redis -l ssl -l crypto \
  -o .cache/store packages/tetra-redis/examples/store.t4
.cache/store 127.0.0.1 6379
```

The examples delete and write keys that start with `example:`.

## Client

Fill a `batch`, `launch` it, and give each reactor event to `advance`. A call reports one
`REPLY` for each command, then `DONE` or `FAILED`. A reply is valid until the next `advance`. An
error reply is a `REPLY` too: test it with `resp.is_error`. The client uses `calls + 1` reactor
slots from its base slot.

- **Pool.** A call owns one of at most `connections` connections until its last reply, so a slow
  command delays only its own connection. Other calls wait in launch order. `BUSY` means that
  all `calls` slots are in use. Idle connections close after `idle_ms`.
- **Deadline.** `total_ms` covers the wait for a connection, connecting and all replies. The
  timeout of a blocking command must be shorter.
- **Reconnect.** The client reconnects with growing random pauses until the deadline, also while
  the server loads its data. A wrong password or certificate fails at once.
- **Repeats.** After a lost connection the server may have run the batch. `FAILED` with `sent`
  says so. The client repeats a sent batch only if you set `repeatable`, and only before its
  first reply. `INCRBY` and `XADD` are not repeatable.
- **Connection state.** `SELECT`, `AUTH`, `CLIENT`, `SUBSCRIBE`, `UNSUBSCRIBE` and similar
  commands are refused. Use the login or `redis.channel`. A connection with an open `MULTI` or
  `WATCH` is closed, not reused. For `WATCH`, set `keep`, send the second batch with `again`,
  then call `release`. A held connection ends with its deadline, and its batch never moves to
  another one.
- **Limits.** `limits` bounds the bytes, depth and values of one reply. A larger reply fails the
  call and closes its connection.

`link.login` takes the TLS flag; the host name must match the certificate, and `trust` holds the
authorities. The password is wiped from the login at `close`, and it never appears in an error.

## Publish and subscribe

A channel has its own connection. After a loss it reports `LOST` once, reconnects, subscribes
again and reports `READY` with `resumed`. Messages from that gap are lost: the server does not
keep them. Read your state from its source again after such a `READY`. A `PING` finds a dead
server within two times `heartbeat_ms`. The server also drops a subscriber that reads too
slowly; this looks like any other loss.

## What the helpers guarantee

- **cache.** One loader per key while its lease lasts, and no store after an invalidation. After
  the lease ended or the key was evicted, a second caller can load too.
- **limit.** An exact limit by the server's clock. After lost data, callers get a full burst
  again.
- **lease.** One owner at a time by the server's clock, with growing fences. Without a fence
  check in the protected resource it is not safe.
- **queue.** Each stored job runs at least once, or becomes a dead job. Not exactly once, and
  without an order between jobs.

These promises assume one server that keeps its data. With `appendfsync everysec`, a crash can
lose about one second of acknowledged writes; `command.wait_disk` asks for the disk.
A failover to an asynchronous replica can lose acknowledged writes, leases and jobs. Each module
starts with its full list.

## Limits

- One server. No cluster routing, no Sentinel and no replica reads. Helpers with two keys
  (`lease`, `queue`) would need a hash tag in a cluster.
- Names, DNS and TLS have the limits of `tetra-edge`: DNS over TCP to IPv4 name servers, no
  `/etc/hosts`, TLS 1.3 only.
- No client-side caching. Push messages on pooled connections are skipped.
- One batch is held in memory twice: in the batch and in its call. Its limit is the argument of
  `batch.open`.
- Scripts are sent in full each time with `EVAL`. Use `script_load` and `eval_digest` for large
  ones.
- Each client keeps about 8 KiB on the heap after `close`. Open one per reactor.
- Compiler and library limits: see [the list in tetra-edge](../tetra-edge/gaps/README.md).

## NATS and Kafka

They are not part of this package, because no server was available to test against. They would
need this interface:

- **Both.** `edge.dial` for names, TCP and TLS, one reactor slot per connection, and the same
  turns as `redis.channel`: `READY`, `MESSAGE`, `LOST`, `CLOSED`.
- **NATS.** A line codec for `INFO`, `CONNECT`, `PUB`, `SUB`, `MSG`, `PING` and `PONG`; Ed25519
  signatures for key logins; TLS that starts after the first server line, which `edge.dial`
  cannot do today. Durable queues also need the JetStream JSON requests with an acknowledgement
  per message, and `resumed` with the last sequence number.
- **Kafka.** Length-prefixed binary requests with correlation IDs, several in flight per
  connection; version negotiation; CRC-32C and record batches; metadata that maps partitions to
  brokers, so a pool per broker; a consumer group with heartbeats and rebalancing; SCRAM login.
  The caller would see `ASSIGNED`, `REVOKED`, `RECORDS` with offsets, and commit offsets itself.

## Tests

```sh
./tetra test --require-tests packages/tetra-redis
```

The drivers start their own `/usr/bin/valkey-server` on free loopback ports with data in the
working directory. Build `packages/tetra-edge/drivers/peer.t4` as `.cache/run/peer`,
`drivers/hostile.t4` as `.cache/run/hostile` and a driver as `.cache/run/NAME`. All need
`-l z -l zstd -l ssl -l crypto`. Then run `../NAME` in an empty directory `.cache/run/work` (mode
0700). Each driver prints one line per check and returns zero only if all passed.

- `store`: typed commands, transactions, large pipelines, logins, TLS failures and a hostile
  server, checked with `valkey-cli`.
- `faults`: a stopped server beside a healthy one, `kill -9`, restarts, cancellation and bounds.
- `news`: 20000 ordered messages, dropped subscribers, a stopped and a killed server.
- `helpers`: 200 callers of one cache key, a shared limit, competing lease owners, and 3000 jobs
  with dying workers and a killed server.
- `load`: 100000 mixed operations with latency, memory and descriptors.
- `demos`: the output of every example (build them as `ex-r-NAME`).
