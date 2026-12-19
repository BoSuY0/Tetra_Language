# Optional job integrations

Use the Linux x64 self-hosted compiler with its bundled library. Run fixtures from the
repository root. Set `cc` to its absolute path and `work` to an empty private directory.
The fixtures use disposable loopback services and test keys. Keep their output private.

## Native composition

Build the tool in the checkout. Select one of `multiplexed`, `cached`, `streamed` or
`monitor`. Each invocation requires a new private directory. The tool copies the chosen
adapter and jobwire, writes the application manifest, runs `eco verify --lock`, checks
the graph and builds with one scheduler worker. The lock must survive both commands
unchanged. Use the same project path for offline replay: local dependency records
contain absolute paths. The stock service does not import these adapters.

```sh
umask 077
env PATH='' "$cc" build --target linux-x64 -I tetra-compiler -I . -O2 \
    -o "$work/compose" tools/backend_workspace/compose.t4
env PATH='' "$work/compose" "$cc" "$work" multiplexed
```

### External consumer check

Use a fresh 0700 directory on an executable filesystem outside the repository.
Run this from the checkout. The fixture copies and hashes the compiler, builds the
native tools and drivers from the named sources and runs each consumer outside
the tree. It tests signed loopback package updates and offline replay. Then it
composes each of cached, streamed and multiplexed, checks again with a unit cache,
rebuilds offline and compares both the lock and executable. It uses a separate
database for each workflow. Keep the output directories private.

The external consumer **test** requires Linux Landlock with file execution
rules. The application and composer do not. Before starting any compiler or
fixture child, the driver restricts execution to its new private tree, the x64
ELF loader, OpenSSL, `initdb`, `postgres`, `psql`, `valkey-server` and `/bin/sh`.
PostgreSQL uses the shell internally during initialization. The project drivers
use explicit argument lists. The test must get `EACCES` for the original compiler
and run the byte-identical private copy. An unavailable policy fails the test.

```sh
outside=$(mktemp -d /tmp/tetra-consumer-XXXXXXXX)
env PATH='' "$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/consumer" testdata/selfhost/backend_consumer.t4
env -i PATH='' "$work/consumer" "$cc" "$outside"
```

In each project the test changes the root version without updating the lock.
Check, build and test must reject it. Removing `io` must prevent lock creation.
The driver restores the manifest and checks the old image and lock before it
runs two cursor tests against the resolved jobwire package. To repeat the two
tests in one generated project, without an import override:

```sh
root="$outside/consumer"
env -i PATH='' "$root/native" test --require-tests \
    "$root/multiplexed/project/api/src/replay_test.t4"
```

This last command tests the restored dependency. The full driver above is
required to test the process restrictions, negative cases and live services.

## RESP3

Use a fresh composition directory. For the focused live test:

```sh
env PATH='' "$work/compose" "$cc" "$work" cached
env PATH='' "$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost -l ssl -l crypto \
    -o "$work/cache" testdata/selfhost/backend_cache.t4
mkdir -m 700 "$work/case"
(cd "$work/case" && env -i PATH='' ../cache)
```

Requires PostgreSQL, OpenSSL and /usr/bin/valkey-server. No RESP CLI or server script.
To assemble a fresh consumer without starting it, use
`"$work/compose" "$cc" "$work" cached`. This creates a local
lock, checks the application and builds `$work/backend`. Start it as for tetra-api with
`TETRA_CACHE_PORT` set to a private loopback listener. The optional package uses native
buffer access; the root grants this package specifically. Never share this plaintext
loopback test deployment with other users.

The cache is advisory. Terminal job reads require a live, tenant-specific digest proof
from PostgreSQL (64 slots). A process restart or expired proof requires SQL. Pending
jobs never enter the cache. Committed submissions, including replays, invalidate by ID.
Cache entries expire after two seconds. Each tenant gets 12 job submissions or individual reads per
one-second counter window. MULTI/EXEC groups INCR and PEXPIRE NX. The first increment
sets the expiry. Check authentication first. Throttle with 429. On outage, timeout or
saturation, fall back to SQL and skip the advisory limit. Do not use this as an access
control or a strict quota. Each exchange gets at most 45 ms; four can run together.
There is no cache wait queue. The base entry point has no cache dependency.

## WebSocket

Use a new directory and the RESP3 test commands with `streamed` instead of
`cached`, `backend_ws.t4` instead of `backend_cache.t4` and `ws` instead of `cache`
for the test executable. This version serves ordinary HTTP and SSE too.
Only an authenticated HTTP/1.1 GET of /v1/events can upgrade. Machine clients send
Connection: Upgrade, Upgrade: websocket, version 13, a fresh key and Authorization.
Do not send an Origin or a body. No extensions or subprotocols are negotiated. Use
only private loopback with disposable credentials.

Each text message carries one batch in the same SSE format. Send masked text `pause`
to stop polling after the current batch. Wait for `paused`. Send `resume`; after
`resumed` the next batch starts at the saved tenant cursor. Reconnect with Last-Event-ID
before the three-second request limit. If replay has expired, read current job state.
Reply to ping with the same bytes. The first ping is due after 300 ms. A missing pong
at the next 350 ms deadline ends the subscription. A stalled write gets 300 ms.
SSE and WebSocket share four slots. Each upgrade uses 8 KiB of private storage.
Control payloads are limited to 125 bytes. Text commands allow 128 bytes in 16 fragments.
The optional library uses OpenSSL for the upgrade challenge. Handlers use no FFI.

## HTTP/2

The `multiplexed` binary listens directly on loopback. It prints the port as its
first stdout line. Use the same database, authentication and delivery settings as
tetra-api. Supply a localhost certificate and private key as `edge.pem` and `edge.key`.
Connect with TLS 1.3 and ALPN `h2`. There is no separate front, backend socket, h2c,
HTTP/1 fallback, push, CONNECT or WebSocket upgrade on this port.
Use the ordinary or streamed entry for HTTP/1.1. A stopped endpoint refuses connections;
there is no proxy to return 502. Send SIGTERM to the single service.

`lib.core.http2.server.transport` attaches to the host queue. Header metadata and
body storage move into the ordinary handler slots. Reset cancels the associated
request. There are four connections, four streams each, 32 fields, 4096 decoded
header bytes including field overhead, 1024 body bytes and no admission wait queue.
The decoder accepts plain and Huffman strings and a bounded 4096-byte dynamic table
until SETTINGS acknowledgment. The tenant endpoint advertises zero. Responses do
not index application fields. The server validates Host and `:authority` before
routing. Terminal request trailers can span CONTINUATION frames. The server
decodes and validates them to keep HPACK synchronized, then discards them.
They cannot override authentication, framing or routing.
DATA uses a 4096-byte round-robin quantum and both flow-control windows. One queued
chunk per stream limits SSE memory. A stream gets 3200 ms. Connection limits are
1500 ms for handshake, 5 s idle and 30 s lifetime. GOAWAY allows 1200 ms to drain.
See [RFC 9113](https://www.rfc-editor.org/rfc/rfc9113) and
[RFC 7541](https://www.rfc-editor.org/rfc/rfc7541).

### Native protocol and workflow checks

After composition, use an empty subdirectory for each disposable database. The Tetra
fixture invokes the installed PostgreSQL tools (`initdb`, `postgres`, `psql` for migration)
and OpenSSL for disposable certificates under `/usr/bin`. It creates fresh test identities,
uses the Tetra PostgreSQL client for observation and locking, then stops the cluster.
The separate wire test needs only the generated localhost test identity. Never use
production credentials. Keep the database, certificates and test logs private.
The wire fixture writes its own bytes and uses fixed vectors rather than the
server encoder. It holds stream 1 at zero credit while stream 3 completes, then
exercises negative credit, reset, connection exhaustion, admission and drain.

```sh
env PATH='' "$cc" build -O2 -l ssl -l crypto -o "$work/jobs" testdata/selfhost/backend_h2_jobs.t4
env PATH='' "$cc" build -O2 -o "$work/hpack" testdata/selfhost/backend_hpack.t4
env PATH='' "$cc" build -O2 -l ssl -l crypto -o "$work/alpn" testdata/selfhost/backend_alpn.t4
env PATH='' "$cc" build -O2 -l ssl -l crypto --actor-workers=1 \
    -o "$work/h2-origin" testdata/selfhost/backend_h2_origin.t4
env PATH='' "$cc" build -O2 -l ssl -l crypto -o "$work/wire" testdata/selfhost/backend_h2.t4
cd "$work"
mkdir -m 700 case
(cd case && env -i PATH='' ../jobs)
openssl req -x509 -nodes -newkey rsa:2048 -days 1 -subj /CN=localhost \
    -addext subjectAltName=DNS:localhost -keyout edge.key -out edge.pem
env -i PATH='' ./hpack
env -i PATH='' ./alpn
env -i PATH='' ./wire
```
