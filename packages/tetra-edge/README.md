# Tetra Edge

Outbound HTTP, WebSocket, event streams, multipart forms, compression and S3 objects for
Linux x64 services. Everything runs in one owner's `lib.core.net.reactor` queue and never
blocks: give each event to `advance` and act on the returned turn. Values that own memory or
descriptors need an explicit `close`.

Link with `-l z -l zstd -l ssl -l crypto` and add `-I packages/tetra-edge`.

- `edge.client`: requests by URL with pools, redirects, retries and a circuit breaker.
  Example: `examples/fetch.t4`.
- `edge.address`, `edge.url`, `edge.dns`, `edge.dial`: outbound guard, URL rules, lookup and
  connect. Example: `examples/fetch.t4` with the word `public`.
- `edge.codec`: gzip and zstd streams with size and ratio limits. Example:
  `examples/compress.t4`.
- `edge.multipart`: form parsing and writing with limits. Example: `examples/form.t4`.
- `edge.sse`: server-sent events with resume. Example: `examples/events.t4`.
- `edge.websocket`, `edge.frame`: WebSocket client. Example: `examples/chat.t4`.
- `edge.s3`, `edge.sigv4`: S3-compatible objects and Signature Version 4. Example:
  `examples/objects.t4`.

Build an example from the repository root:

```sh
./tetra build -O2 -I . -I packages/tetra-edge -l z -l zstd -l ssl -l crypto \
  -o .cache/fetch packages/tetra-edge/examples/fetch.t4
```

## HTTP client

`prepare` a call, add fields with `header` or `secret`, optionally `attach` a body, then
`launch`. A call reports `HEAD`, any number of `DATA` turns, then `DONE` or `FAILED`. Ask for
each next piece with `read`, so a slow reader stops its own peer only. For a streaming upload,
prepare a length (or -1 for chunked) and answer each `WRITABLE` turn with `write` or `end`.
`cancel` works at any point. The client uses `calls + 1` reactor slots from its base slot.

- **Deadlines.** `connect_ms` covers DNS, TCP and TLS. `read_ms` limits each wait for the peer
  and restarts with progress. `total_ms` covers the whole call with redirects and retries.
- **Pool.** Each scheme, host and port has at most `per_origin` connections. Other calls wait in
  launch order. Idle connections close after `idle_ms`.
- **Redirects.** At most `redirects`. Zero delivers the redirect itself. HTTPS never goes to
  HTTP. A new origin drops `Authorization`, `Cookie`, `Proxy-Authorization` and every field
  added with `secret`. 303 turns each method but HEAD into GET; 301 and 302 do so for POST. 307
  and 308 repeat the request and need an attached body.
- **Retries.** Only GET, HEAD, PUT, DELETE, OPTIONS, TRACE and calls marked `idempotent`, and
  only with a body that the client can replay. Connection failures, 429, 502, 503 and 504 count.
  Pauses use full jitter and respect `Retry-After`; a longer pause than the deadline allows
  delivers the answer. Retries spend a budget that grows by
  `budget_percent` of normal calls.
- **Circuit breaker.** After `breaker` consecutive failures an origin fails fast for
  `breaker_ms`. One probe then decides. Zero turns the breaker off.
- **Encoding.** Offers `zstd, gzip` and decodes within `decoded_bytes` and `ratio`. `raw` turns
  this off for one call.

## Outbound guard

Set `options.guard = address.public_guard()` for URLs that users supply. The guard checks every
resolved address directly before `connect`, for each redirect and retry too. A DNS answer
cannot change in between. It blocks private, loopback, link-local (including cloud metadata),
shared, multicast, documentation and reserved ranges, also as IPv4 inside IPv6. The guard does
not limit ports or paths, and it cannot know about public addresses that your network treats as
internal.

## Limits

- TLS 1.3 only, from `lib.core.tls`. HTTP/1.1 only.
- DNS uses TCP to IPv4 name servers. It ignores `/etc/hosts`, search domains and DNSSEC. Pass
  international host names in their `xn--` form.
- One body is limited to 2147483647 bytes. One S3 PUT is limited to 2143289344 bytes; use a
  multipart upload for more.
- An answer that arrives before the end of an upload is reported as `RESET` if the peer closes.
- The WebSocket client offers no compression. It checks UTF-8 on each complete message, and on
  outgoing text only when it is not fragmented. It does not follow redirects.
- Server-sent events resume with the last ID. Whether missed events arrive depends on the server.
- Multipart parsing rejects `filename*`, repeated parameters and other ambiguous headers. File
  names are data from the peer: never use them as paths.
- S3 needs a system clock within 15 minutes of the server. Downloads are not checked against an
  entity tag. Redirects are off. Keys with `.` or `..` segments are refused.
- Each client keeps about 8 KiB on the heap after `close`. Open one per reactor.

See [gaps](gaps/README.md) for compiler and library limits behind some of these choices.

## Tests

```sh
./tetra test --require-tests packages/tetra-edge
```

The drivers need OpenSSL, zlib and libzstd, so they are programs. Build `drivers/peer.t4` as
`.cache/run/peer` and a driver as `.cache/run/NAME`. Then run `../NAME` in an empty directory
`.cache/run/work` (mode 0700). Each driver starts its own peer process on free loopback ports,
prints one line per check and returns zero only if all passed.

- `client`: DNS, pools, deadlines, redirects, retries, breaker, guard, TLS failures and hostile
  peers.
- `harsh`: malformed answers, exact limits, misuse, cancellation after every event, 12000
  damaged HTTP and DNS answers, foreign certificates (`openssl s_server`) and a killed peer.
- `live`: server-sent events and WebSocket, with 16 kinds of faulty peers and 3000 damaged
  streams.
- `forms`: forms sent by curl and by the client.
- `objects`: S3 operations, checked against signatures that curl makes.
- `codec`: gzip and zstd against the command line tools, corruption and bombs.
- `soak`: 100000 mixed operations with latency, memory and descriptors.
- `examples`: the output of every example (build them as `ex-NAME`).
