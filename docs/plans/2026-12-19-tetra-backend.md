# Building concurrent backend services in Tetra

Implementation plan, 19 December 2026. Target: Linux x64 and the self-hosted Tetra compiler.
[Copy the implementation prompt](2026-12-19-tetra-backend-goal.md).

A developer should be able to write a typed HTTP handler, run a PostgreSQL transaction and
call another service without writing `unsafe`, managing descriptors or driving an event loop.
Prove this in [tetra-api](../../examples/services/tetra-api/), using the same library code
available to other applications.

**First proof:** hold one real SQL request open. A health check and an independent SQL request
must finish before the first request resumes, even with one scheduler worker. Then cancel the
held request and prove that the next borrower gets a clean database session.

## Scope and order

Implement B0 through B12 in order. Each step includes its tests. Check a box only after running
the relevant code. If an existing implementation passes, keep it and record the evidence.

| Checkpoint | Steps | What a developer can do |
| --- | --- | --- |
| [Service](#b0-capture-the-baseline) | B0-B6 | Keep serving while a query waits. |
| [Application](#b7-give-applications-typed-apis) | B7-B9 | Run and diagnose tenant jobs. |
| [Tools](#b10-improve-development-on-a-large-service) | B10-B11 | Edit and connect services. |
| [Acceptance](#b12-validate-the-integrated-result) | B12 | Prove recovery and endurance. |

The decision list after B12 covers further work. Evaluate each trigger against the service.
Do not count a deferred feature as support. Do not expand the compiler, add a broker or
replace the scheduler just to complete a checklist. The [original plan](../../GOAL.md) and
the compiler migration record remain separate.

## Starting evidence

- [Compiler migration](../../tetra-compiler/MIGRATION.md): all 80 checks closed on 16 December.
  Do not repeat cutover. A launcher hash alone does not identify an edited compiler or library.
- [The native build](../../scripts/dev/selfhost.sh) uses `-l ssl -l crypto`. The
  [server guide](../guides/cli-and-servers.md) also specifies `--linker cc`. These differ.
  [Host selection](../../tetra-compiler/runtime/host.t4) excludes system linking from the
  Linux reactor. The [native ELF linker](../../tetra-compiler/link/dynamic.t4) already knows
  both libraries. Test the default path first. Do not assume OpenSSL requires `cc`.
- The [actor runtime](../../tetra-compiler/runtime/actors.parts/) has descriptor waits, timers,
  cancellation and workers. New actors can move between queues. Saved stacks stay with their
  worker. [Worker argument checks](../../tetra-compiler/sema/threads.t4) restrict transfers.
- [front.t4](../../examples/services/tetra-api/front.t4) awaits the listener, then handles a
  client inline. [main.t4](../../examples/services/tetra-api/main.t4) owns one SQL connection
  and one scratch area. Its event loop calls the handler before accepting the next request.
- [HTTP](../../lib/core/http/transport.tetra) polls when a socket would block.
  [PostgreSQL](../../lib/core/postgres/client.tetra) uses blocking connect and TLS reads and
  writes. The [pool](../../lib/core/postgres/pool.tetra) already checks leases and resets or
  discards sessions on release. Keep those guarantees.
- [Dynamic dispatch](../../tetra-compiler/ir/dynamic.t4) excludes async methods and records
  with destructors. [Drop](../../tetra-compiler/sema/methods.t4) is synchronous and cannot
  perform effects. Typed throws, `try`, callbacks and explicit cleanup are available.

## Ownership and overload rules

Start with one owner per resource and bounded communication. A worker owns its live connections.
Handlers borrow a request and use a scoped lease. They never choose a thread, pass an open
connection through a message or keep a borrowed request buffer in a background job.

| Resource | Who releases it | When capacity runs out |
| --- | --- | --- |
| Accepted socket | Connection owner after drain or close | Pause accepts or refuse promptly. |
| Request scope | Handler supervisor after children stop | Bound the queue; reject excess work. |
| Database connection | Pool owner after reset or discard | Wait within budget or fail explicitly. |
| Outbound call | Client pool after a complete response | Bound per-origin wait and retry costs. |
| Job and event | Durable owner after an acknowledged transition | Keep pending work durable. |
| Subscriber | Stream owner on cancel, timeout or close | Disconnect slow readers; allow resume. |

A client disconnect must reach the backend even across the front process. Cancel request work,
not a job already committed to the outbox. Orderly shutdown stops admission before draining.
Use one terminal result for each operation. Record which side owns cleanup at every transition.
Use request-scoped diagnostics from B0 onward; B8 makes them usable outside the test harness.

## B0. Capture the baseline

- [x] Record HEAD, relevant local changes, compiler and input hashes, asset pins, build flags,
  OS, CPU allocation, memory limit and dependency versions. Keep the working tree intact.
  Check the current sources before relying on any fact above.
- [x] Run the existing two-process example and PostgreSQL check using the commands below.
  Record startup, routes, errors, request count, latency, open descriptors and memory for
  both processes. Preserve the private Unix socket and the existing startup protocol.
- [x] Add a local harness for the first proof. Use two independent HTTP clients plus a health
  probe, two database sessions and a separate PostgreSQL control connection. Give every wait
  a watchdog. Capture the current serialization before changing the server.
- [x] Use a fixture-only repository operation that waits on a row locked by the controller.
  Confirm the wait in PostgreSQL before sending the other requests. Do not expose a delay
  endpoint or change public SQL semantics. Also test the real, unchanged `/names` route.

**Pass:** reproduce the current ordering or explain a changed baseline with a trace. The harness
must distinguish serialization from a fast query, cached reply, timeout or failed connection.
Run the original portfolio check separately from the new load tests.

## B1. Prove that the reactor and OpenSSL work together

- [x] Build a small program that waits on a nonblocking descriptor, performs a verified TLS
  exchange and lets a second task progress. First use the default linker with `-l ssl -l crypto`.
  Compare with a standalone descriptor probe and an explicit `--linker cc` build.
- [x] Trace actual wait registration, suspension, wakeup and execution of the peer before input.
  Inspect the executable and build flags. A successful link or an `async` declaration proves
  neither scheduling nor progress.
- [x] Check thread-local state, loader bindings, stack alignment, signal ownership, allocator
  callbacks and OpenSSL calls on every eligible worker. Keep a connection with its owner.
  If foreign calls are unsafe on a worker, fix the boundary or restrict and diagnose that path.
- [x] Reuse the existing runtime. Give the I/O owner the minimum authority it needs. If workers
  cannot acquire or capture `cap.io`, keep waits in an authorized owner and route operations
  through bounded requests. Reject escaping loans and unauthorized capability transfers.
- [x] Keep explicit system linking supported for its existing uses. If it cannot provide async
  progress, make that limitation visible. Do not remove host guards to force a pass.

**Pass:** on the supported native path, a peer runs before input with one worker. Repeat with
two workers and at `-O0` and `-O3`. Verify timeout, cancellation and clean process exit.
Record which combinations work, fail clearly or remain unsupported. Correct the build guide
once the supported command is proven.

## B2. Bound live work and remove lifetime exhaustion

- [x] In [futures.t4](../../tetra-compiler/runtime/actors.parts/futures.t4), distinguish live
  work, completed results still observable by a scope, and retired storage. The current
  131072-job counter resets only when the last scope closes. It is not an HTTP request limit.
- [x] Reclaim closed scopes independently. Reuse slots with generation checks. Preserve repeated
  awaits, `select`, `join_all`, cancellation, ordering and wide results. A finished job may
  still have readers. Do not reuse its storage until the contract permits it.
- [x] Keep a finite admission limit. Give each request a short child scope. Bound outstanding
  work, retained results and queued bytes. Define overload, fairness and cancellation when
  queues fill. Do not fix exhaustion by increasing a constant.
- [x] Audit ticket arithmetic, serials, descriptor generations and deadlines. The
  [Linux clock](../../tetra-compiler/codegen/reactor.t4) uses signed millisecond offsets.
  Exercise the boundary near 24.9 days with a controlled clock. Use wide internal time or a
  checked rebasing scheme. Preserve public timeout conventions and deterministic tests.
- [x] Resolve readiness, close, cancellation and timeout exactly once. Remove watchers and
  timers before releasing storage. A late event must not wake a new owner of the same number.

**Pass:** keep one scope open while short scopes complete at least 1,000,000 jobs in total.
Bound simultaneous work well below the old limit. Also fill the live limit deliberately.
Check stale tickets, retained results, wrap boundaries, nested scopes and recovery after drain.
Run real descriptor tests with a monotonic clock, separately from simulated time.

## B3. Share nonblocking transport across protocols

- [x] Extend [net](../../lib/core/net/) for nonblocking TCP and Unix-domain connect, accept,
  read, write and close. Check connect completion. Bound DNS resolution and isolate any
  blocking resolver work from scheduler workers. Include resolution in the request deadline.
- [x] Provide one internal wait interface for readiness, time and cancellation. Attempt I/O
  first. Preserve progress on partial transfers. Park only when needed. Limit work per turn.
  Keep existing synchronous entry points for their callers.
- [x] Reuse [TLS](../../lib/core/tls.tetra) handshake and raw operations. Honor both
  `WANT_READ` and `WANT_WRITE` on each step. Preserve pending write bytes and handle buffered
  plaintext before waiting. Bound shutdown. Keep peer and hostname verification enabled.
- [x] Carry one absolute deadline through retries and nested calls. Give cleanup a separate,
  bounded budget. Never retain an invalid buffer or borrow across suspension.

**Pass:** exercise split frames, small buffers, slow readers, half-close, reset, wrong hostname,
untrusted certificate, handshake timeout, cancellation and descriptor reuse on loopback.
A stalled peer must not prevent progress on an unrelated connection. No spin or leaked watch.

## B4. Serve HTTP/1.1 concurrently

- [x] Adapt [HTTP sessions](../../lib/core/http/session.tetra) to B3. Separate parsing from
  waiting. Own state per connection and scratch space per request. Keep pipelined responses
  ordered. Limit header bytes, body bytes, idle time, total time and queued output.
- [x] Move listening, dispatch, routing, path parameters, query parsing, middleware, error
  responses and graceful shutdown into reusable APIs. Keep routing static by default.
  Support streaming, chunked bodies and consumers that read more slowly than producers.
- [x] Migrate the example front end, including the private socket in both directions.
  The accept loop must not wait for a whole exchange. Bound admitted clients before allocating
  large buffers. Reject overload early when possible; close safely after a partial response.
- [x] Build a reusable HTTP/HTTPS client with per-origin pool bounds, expiry, safe redirects,
  connection reuse and explicit retry policy. Never replay a non-replayable body or repeat
  a write with an unknown outcome. Strip origin credentials when crossing origins.

**Pass:** test keep-alive, pipelining, fragmented heads, invalid framing, partial uploads,
slow downloads, disconnects and cancellation. Verify the original `GET /health` and
`POST /names` responses, method errors, content type checks and malformed JSON handling.
Run a concurrent client and server with one worker.

## B5. Make PostgreSQL and the pool asynchronous

- [x] Drive TCP, TLS, SCRAM, parameter binding, row reads and completion through B3. Keep
  protocol framing and authentication checks. Stream rows with explicit lifetimes and caps.
- [x] Give each connection one owner. Start with bounded local pools and a total connection
  budget across workers. Keep immediate `checkout` for existing callers. Add a fair bounded
  wait with deadline and cancellation. Separate pool timeout, no live sessions and overload.
- [x] Make connect, health checks, replacement and reset nonblocking. Limit reconnection
  attempts with backoff. Reserve capacity for cleanup. Never hold a shared lock over I/O.
- [x] Expose scoped transactions, savepoints, explicit commit and rollback. On cancellation,
  recover protocol state within the cleanup budget or discard the connection. Never return a
  session with unread rows, failed transaction state or previous tenant settings.
- [x] Reconcile prepared statement caching with `DISCARD ALL`. Invalidate per-session state
  after reset or reconnect. Preserve reset guarantees before measuring any optimization.

**Pass:** use real local PostgreSQL with TLS and SCRAM. Exercise an exhausted pool, a canceled
waiter, timeout during a query, failed transaction, partial result, failed reset, backend
restart, replacement and stale lease. Check that the next borrower sees clean state.
Distinguish unknown commit outcome from failure before submission.

## B6. Prove end-to-end concurrency

- [x] Replace the inline backend loop with B4 handlers and the B5 pool. Remove shared mutable
  request buffers. Keep the documented front/backend topology working throughout migration.
  Do not route around the frontend or serve health from a separate process to pass the test.
- [x] Run B0's barrier with one scheduler worker per service process. Hold transaction A.
  Once PostgreSQL confirms the wait, send B to the database on a different connection and
  C to `/health`. Require successful, validated B and C responses while A is still waiting.
  Confirm distinct database activity. Release A and check its response.
- [x] Repeat with A canceled and timed out. Check that the lease returns clean or is replaced.
  With a one-connection pool, B must wait or time out by policy while C still succeeds.
  Repeat with two workers and with a slow HTTP client instead of a slow database.
- [x] Port the [native benchmark](../../benchmarks/techempower/tetra/native/) to shared
  components where behavior is equivalent. Preserve all six routes, pooling, pipelining and
  persisted updates. Compare like-for-like configurations. Keep benchmark code out of codegen.

**Pass:** record the ordering in the local test report, including negative controls and
resource counts before and after drain. The original smoke and all six benchmark routes pass.
No extra request worker, fixed sleep or different HTTP port may conceal serialization.

## B7. Give applications typed APIs

- [x] Expose owned listeners, streams, sessions, leases and transactions. Separate borrowing
  from transfer. Reject use after transfer, double release and loans that outlive the owner.
  Use existing ownership rules first. If a gap remains, add the smallest general language
  change with positive and negative compiler cases.
- [x] Keep `Drop` synchronous and effect-free. Make network cleanup explicit and awaitable.
  Provide scoped helpers that run cleanup on return, throw, timeout and cancellation.
  Preserve both the primary error and any cleanup failure. Test resource release exactly once.
- [x] Map low-level statuses to typed faults with operation, safe context, cause and retry
  policy. Use `throws` and `try` where appropriate. Preserve raw adapters for existing callers.
  Do not expose database errors, secrets or internal paths to API clients.
- [x] Build a small deterministic Tetra generator for JSON records and SQL row adapters.
  Start with explicit schemas or existing compiler metadata. Generate ordinary, reviewable
  Tetra. Check missing, unknown, duplicate and nullable fields, column order, ranges, Unicode,
  size limits and field-level diagnostics. Detect stale output. No general macro system.
- [x] Map UUID v4/v7, exact decimal, UTC instants, RFC 3339, `timestamptz`, `numeric`, `jsonb`,
  `bytea` and arrays. Test round trips, precision, null versus empty and conversion failures.
  Add binary mappings only with independent fixtures.
- [x] Keep request-local allocation inside proven lifetimes. Use islands only where supported;
  do not assume an island may span an await or that cleanup always has constant cost.
  Copy or move only the data needed by a longer-lived job.
- [x] Rewrite `tetra-api` with those APIs. No raw syscalls, unsafe blocks, descriptor numbers,
  pointer arithmetic, manual token indexes or protocol state machines in application handlers.
  Keep entry-point authority acquisition behind a narrow, reviewed bootstrap boundary.

**Pass:** implement another typed route with a test double for the database, then run the
same handler against PostgreSQL. Verify error and cleanup paths. Regeneration twice is byte
identical. Existing low-level callers still build and run.

## B8. Make failures observable and recoverable

- [x] Propagate request and trace context across handlers, outbound HTTP, jobs and RPC. Add
  structured logs, bounded metric labels, counters, gauges and latency histograms. Expose
  local Prometheus/OpenMetrics output and an optional OpenTelemetry adapter.
- [x] Measure admitted, queued, active, rejected and canceled requests, pool wait time,
  connection resets, scheduler lag, live tasks, descriptors, memory and queue high-water marks.
  Correlate SQL spans without logging parameters. Keep identifiers out of metric labels.
- [x] Split liveness from readiness. Stop accepting work on shutdown, drain to a deadline,
  cancel remaining operations and close resources. Integrate SIGINT, SIGTERM and broken-pipe
  handling with the existing signal owner. Preserve default behavior for unrelated programs.
- [x] Exercise symbolized diagnostics for panic, bounds failures and allocation failures in
  isolated children. Reject work before memory exhaustion. Return 503 only if a response is
  still safe to send. Define controlled termination when recovery is impossible.
- [x] Profile the allocator under concurrent allocation and remote frees. Inspect contention
  and fragmentation before changing size classes, arenas or locking. Preserve allocation
  accounting, guard checks and explicit allocator selection.

**Pass:** trace a failed request through all components. A slow or absent exporter cannot block
requests or grow an unbounded queue. Scan outputs for synthetic secret markers. During graceful
shutdown, account for every accepted request, job and lease, including deadline expiry.

## B9. Build a real multi-tenant workflow

Use one job service, not unrelated demonstrations. Keep the two original routes. Store the schema
and reproducible migrations with the example. Run only against disposable local dependencies.

- [x] Verify locally issued test JWTs with a maintained provider. Pin the allowed algorithm and
  trusted keys in the fixture. Check issuer, audience, expiry and key rotation. Derive tenant
  identity and permissions from the principal. Enforce them on queries, cache, events and jobs.
- [x] `POST /v1/jobs` validates a typed body and an idempotency key. In one transaction write
  the tenant job, request fingerprint and outbox event. Return the same job for a matching
  replay, reject conflicting reuse and leave no partial state after rollback.
- [x] `GET /v1/jobs/{id}` returns typed status. Add bounded pagination for the collection.
  Enforce tenant isolation before cache reads. Never use caller-controlled SQL fragments.
- [x] A bounded worker claims outbox entries, calls a local HTTPS fixture with a stable
  operation key and persists results. Model retry, terminal failure, crash recovery and
  duplicate delivery. Reconcile uncertain outcomes before retrying side effects.
- [x] Stream committed changes through SSE with tenant authorization, resumable event IDs,
  bounded replay and a slow-consumer policy. Record event order and duplicate semantics.

**Pass:** two tenants submit matching keys concurrently. Each sees only its own jobs, events
and traces. Test invalid, expired and unauthorized tokens, duplicate writes, rollback, lost
responses, worker restart after a successful remote call, and a slow subscriber. The fixture
must observe one logical side effect per operation, even when delivery repeats.

## B10. Improve development on a large service

- [x] Capture a reproducible multi-package workload of at least 50,000 Tetra source lines.
  Include the service and representative imports, generics, effects and generated adapters.
  Label generated workload separately. Measure cold and warm edit/check/test cycles.
- [x] Extend the [native LSP](../../tetra-compiler/driver/lsp.t4) and its existing semantic
  analysis. Resolve cross-file definitions, references and safe rename by symbol identity.
  Cover imports, re-exports, shadowing, unsaved edits, UTF-16 positions, diagnostics,
  completion, hover, cancellation and fixes for imports, effects and mutability.
- [x] Share dependency data with the compiler. Cache only validated, reusable results.
  Include compiler, target, flags, imports, interface and implementation dependencies,
  generic instantiations, effects, package locks, permissions, generated inputs and runtime
  assets in invalidation. Recover from corrupt or interrupted cache writes.
- [x] Exercise a private edit, an exported type change, a generated schema change, a moved
  module and a dependency update. Compare diagnostics and behavior with clean builds.
  Keep test-runner caches distinct from compiler incrementality.
- [x] Use versioned Eco packages for optional integrations. Exercise deterministic resolution,
  SemVer constraints, lock replay offline, conflicts and explicit native dependencies.
  Keep current core imports working. No registry publication or unrequested package moves.

**Pass:** a recorded multi-file editor session edits, renames, checks and runs the service.
A canceled request cannot publish stale edits. Warm and cold results agree. Target a warm
leaf edit to checked result under two seconds at p95 on the recorded host; report focused
test latency separately. Report a missed target rather than hiding cold starts or failures.

## B11. Connect the service to other systems

Keep each integration independently testable. Use private loopback peers and disposable data.
A missing dependency is a pending check. Preserve the base service without optional packages.

- [x] Provide a Redis/Valkey RESP3 adapter for tenant-scoped cache entries and rate limits.
  Define expiry, invalidation after commit, bounded connections and outage policy. Test stale
  values, reconnects and isolation. Keep PostgreSQL authoritative.
- [x] Add WebSocket status updates for clients that send subscription changes. Reuse B9's
  event model. Test handshake, message size limits, fragmentation, close, heartbeat, ordering
  and slow consumers. Keep SSE for read-only clients.
- [x] Add HTTP/2 as a separate transport over the same handler API. Test ALPN, stream and
  connection limits, flow control, reset and graceful drain with an independent local peer.
  A blocked stream must not stall another. Preserve HTTP/1.1 behavior.
- [x] Extend the [EcoNet example](../../examples/econet/shop_mesh/README.md) with a versioned,
  bounded job-status contract. Preserve the existing twelve-word request profile. Negotiate
  support for records, strings, lists and typed results; reject incompatible changes before
  activation. Keep ownership and size checks at both ends.
- [x] Exercise local and mutual-TLS mesh calls, identity renewal, trusted certificate reload,
  expiry, revocation and failed rotation with local fixtures. Keep previous trusted material
  on a failed reload when still valid. Do not treat short-lived example identities as a
  deployment policy. Keep package history diffs distinct from wire compatibility checks.

**Pass:** run the job workflow with each adapter enabled and disabled. Test old and new peers,
malformed inputs, disagreement on limits, service restart and a failed dependency. A feature
requires a working caller and independent peer or fixture, not just a serializer or manifest.

## B12. Validate the integrated result

Use the same candidate and assets for all evidence supporting the final claim. Keep expensive
runs opt-in, outside the ordinary smoke suite. Fix a failed check and rerun that check before
broadening. Rerun affected evidence if the candidate or workload changes.

- [x] **Compatibility:** run the existing portfolio contract, focused native regressions and
  all six native benchmark routes. Run B6 and B9 on the final candidate. Test a clean consumer
  outside the checkout using the bundled standard library and locked local packages.
- [x] **Load:** after warm-up, run at least 1,000,000 mixed HTTP requests with concurrent
  clients. Include successful reads and writes, keep-alive, cancellations and controlled
  overload. Count actual database work and validated outcomes separately from offers.
- [ ] **Soak:** run a 30-minute mixed profile, then a separate 24-hour endurance profile.
  Alternate steady load, bursts and quiet periods. Repeat the same drain checkpoint hourly.
  Record wall time. A shorter run or virtual clock cannot substitute for the long run.
- [x] **Recovery:** interrupt PostgreSQL, the cache and the outbound peer separately; cancel
  work in each I/O phase. Exercise signal handling, memory pressure and restart. Reconcile
  durable state after each fault. Keep normal traffic separate from injected failures.
- [x] **Handoff:** document setup, public API examples, effects, defaults, limits, queue
  policy, migration, supported linker modes, diagnostics, local recovery and known gaps.
  Include measured results, exact commands and the location of private evidence. Do not
  publish artifacts, deploy services or change the release version.

**Pass:** meet the criteria below on the final candidate. Attach the exact inputs to each
result. Distinguish the supported Linux x64 service from untested platforms and deployment.

### How to judge the measurements

Freeze the workload, resource limits, warm-up, sampling and thresholds before comparison.
Record CPU and memory allocation, compiler and library hashes, worker count, database settings,
pool and queue sizes, data volume, route mix, offered rate, client concurrency and run length.
Compare the same machine and profiles. Save individual runs, not just a selected result.

| Property | Acceptance |
| --- | --- |
| Correctness | Every submitted operation has an explained result. No wrong or cross-tenant data. |
| Progress | B and C finish before A resumes. The single-connection control behaves as specified. |
| Capacity | Live work, queued bytes, connections and subscriber buffers stay within limits. |
| Recovery | After drain, no request, borrowed session, watch or temporary descriptor remains. |
| Memory | Keep the smoke limits. Set a numeric resident memory (RSS) budget per load profile. |
| Latency | Record p50, p95, p99, throughput, errors, timeouts and rejections by route and phase. |

For the current [portfolio smoke](../../scripts/release/portfolio/phase9-api.sh), retain the
per-process limits of 4 KiB final and 64 KiB sampled peak growth after warm-up. Do not apply
these serial smoke numbers to a loaded pool. For load tests, predeclare absolute peak RSS,
permitted drift after drain, recovery deadline and route latency budgets in the fixture.
Base them on the measured warm working set, per-request caps and host capacity. Compare early
and late equal-load windows. Fail sustained growth, exceeded budgets or missing measurements.
Report both the service and its dependencies. Never hide nonresponses by counting successes only.

## Decisions that require a workload

For each decision, record the use case, evidence, cost, result and next test. If the trigger
is absent, leave the feature deferred. If a change exceeds the authorized backend scope, propose
it separately. The following options are not prerequisites for B6.

| Option | Trigger and proof before adoption |
| --- | --- |
| Thread per core | Compare with existing workers under skew. Measure locality, fairness and p99. |
| Shared ownership | Show a local pool bottleneck. Try messages and snapshots before `Arc`. |
| `io_uring` | Profile reactor overhead. Compare equal semantics, cancellation and fallback. |
| Async `dyn` | Show two real implementations that need runtime selection across suspension. |
| Built-in `derive` | Show a gap the B7 generator cannot close with stable public metadata. |
| NATS or Kafka | Require cross-process delivery. Verify replay, deduplication and bounded lag. |
| gRPC | Require a client in another language. Test calls, status, deadlines and cancellation. |
| SQL extensions | Add `COPY` for bulk loads or `LISTEN/NOTIFY` for wakeups with reconnect tests. |
| Uploads and compression | Require large data. Test multipart, gzip/zstd and decoded size caps. |
| Time zones | Require local scheduling. Pin tzdata and test skipped and repeated local times. |
| Regex | Require more than route parsing. Bound resources and test growth on long inputs. |
| Password login | Require local accounts. Use an established Argon2id provider and test upgrades. |

If a shared handle is needed, specify ownership, aliasing, destruction and thread safety before
changing the type system. Reference counting alone does not protect mutable data. For async
dispatch, specify receiver lifetime, effect checks, cancellation and ownership through return.
Keep invalid captures rejected. Do not remove the destructor restriction without a safe model.
Use established providers for authentication and key operations. Add no custom cryptography.

## Running and recording the checks

These are starting commands for implementation, not results. Run from the repository root as
an ordinary user. Inspect scripts before invoking them. Keep a private task directory, log
stdout and stderr, and retain the actual exit status. Use a new output name for each rerun.
The native drivers create disposable local PostgreSQL clusters and TLS material. Do not
reuse a test data directory or upload it. Historical commands below name retired drivers;
use this section for the current checkout.

### Baseline and native checks

Use the installed native compiler for the initial baseline only if it matches the intended
inputs. For changes to compiler, runtime or bundled assets, use a fresh, non-installing build.
Follow the [asset procedure](../../tools/native_assets/README.md): review changed inputs,
regenerate only affected catalogs and pins, then regenerate the toolchain index last.
Check [bootstrap requirements](../../tetra-compiler/README.md) before rebuilding.

```sh
umask 077
mkdir -p .cache
work=$(mktemp -d "$PWD/.cache/backend-XXXXXXXX")
env PATH='' ./tetra build -I tetra-compiler -I . tools/native_assets/main.t4 -o "$work/assets"
env PATH='' "$work/assets"
```

For a private compiler candidate, use a new path. Keep the original baseline and candidate
reports separate. Apply the repository's preflight rule before heavy checks.

```sh
bash scripts/ci/preflight-fast.sh
bash scripts/dev/bootstrap.sh --self-host -o "$work/candidate"
cc="$work/candidate"
```

Run the [native B0–B11 drivers](../../examples/services/tetra-api/acceptance.md#native-b0b11)
one at a time. The `order` driver builds the stock two-process service and its lock
fixture. The `tls` driver checks actual suspension on Linux x64, with cc as a separate
control. The `six` driver checks all benchmark routes. Use the same candidate for
[incremental, LSP and package checks](../../tools/backend_workspace/README.md#reproduce),
[wire and consumer tests](../../examples/services/integrations/README.md) and
[EcoNet](../../examples/econet/shop_mesh/README.md). Use a new output for each run.

For standalone runtime checks, build and run the executable separately. Example:

```sh
env PATH='' "$cc" build --target linux-x64 -O3 --actor-workers=1 \
    -o "$work/million-one" testdata/selfhost/future_retirement.t4
timeout 60s env -i PATH='' "$work/million-one"
```

Use `--actor-limit 1` instead of the worker flag for inline retirement, then
`--actor-workers=2` for parallel retirement. Use one worker for `backend_queue` and
`backend_callback_clock`, three for `scoped_jobs` (it also starts a dedicated thread)
and `--deterministic-clock --actor-limit 1` for `future_cancel_tree`. Keep the separate
B12 freeze and test intervals independent of these controls.

### Compatibility and final checks

Use the narrowest relevant selectors, for example:

```sh
scripts/ci/verify run --fresh ./compiler/tests/stdlib/TestSystemTLS13Interoperability
scripts/ci/verify run --fresh ./compiler/tests/stdlib/TestNativeHTTPSession
scripts/ci/verify run --fresh ./compiler/tests/stdlib/TestNativeHTTPSJSONPostgres
scripts/ci/verify run --fresh ./compiler/tests/stdlib/TestNativePostgresTLS
scripts/ci/verify run --fresh ./compiler/tests/stdlib/TestNativePostgresPool
scripts/ci/verify run --fresh ./compiler/tests/stdlib/TestNativeTechEmpowerEndpoints
```

These Go-driven checks cover compatibility. They do not prove the current native candidate.
Check subtest counts and skips, especially real PostgreSQL cases. Run equivalent native
fixtures with the candidate. Use `test --require-tests` for selected Tetra test modules.

- Follow [AGENTS.md](../../AGENTS.md). Keep at most four compiler processes active. Avoid
  parallel edits to shared runtime, library and compiler code. Preserve unrelated work.
- Before heavy checks run `bash scripts/ci/preflight-fast.sh`. Once edits stabilize, refresh
  indexes once with `bash scripts/tools/knowledge_graph.sh refresh`. Follow the required
  commit-before-final-gate order. This document does not grant permission to commit.
- For relevant final coverage use `bash scripts/dev/bootstrap.sh --self-host-check` and
  the applicable repository gate, including `bash scripts/ci/test.sh` for the Go suite.
  If a prerequisite needs permission, finish independent work and mark that gate pending.
- Never weaken checks, change production credentials, provision paid services, sign a release,
  push, publish or deploy. Use local test identities and non-production data only.

### Progress and recovery

At each checkpoint keep a short entry with step, input identity, files changed, checks,
actual counts, skipped cases, measured results, log paths and the next unverified condition.
Store raw evidence in private task storage. Keep only sanitized summaries in project files.
After interruption, compare inputs, rerun invalidated checks and resume from that condition.

If a migration fails, keep the last verified public API and fixture runnable. Isolate the
failing path, repair it and repeat the failing check. Use a disposable database to rehearse
schema upgrades and recovery. Never restore a whole checkout or overwrite someone else's work.

**Done:** B0-B12 have reproducible evidence, the decision list has explicit dispositions,
the service runs from a clean consumer project and all required gates passed on the stated
candidate. Report incomplete checks, unavailable authority and residual risks separately.

## Verification log

### B0 — pre-migration, Linux x64

Private evidence: `.cache/backend-GdkasLqd/` (below, `$work`). Each named run directory holds
`cmd` (argv), `out`, `err` and `exit` (status and elapsed seconds). No installation or commit.
HEAD `defabda23b75943a89a85af4371a814c615621ba`; `initial.status` lists 598 paths, including
edits to compiler, runtime, PostgreSQL, JSON, benchmarks, catalogs, CI and untracked tools.
`initial.sha256` digest `c4bf3e8cf0a5b6bc4170064d5450bce28b71af9b1142e1cb7e0a9111968d337d`.
Both launchers hash to `f1ce3be8336cdc16ccaacf8938c4d4ee7c28be116a16f9002a61c807e0a5dc32`.
They differ from the private seed build. Use the latter for this baseline.

- Linux 7.3.0-4-cachyos, i9-14900HX, CPUs 0–31, no CPU quota, cgroup cap 37439627264 B.
  PostgreSQL 18.6, OpenSSL 3.6.5, curl 8.23.0, Python 3.14.8.
- Preflight passed (`pre-9eqh_6lb`). Native assets and reference checks agree on all pins
  (`assets-__w2jrbz`, `pins-ov7rvoav`): library aeea219b, standard a771d3ad, toolchain
  f4afaab1, templates 892f4e6a. Private bootstrap above (`bootstrap-fpmd2fsm`), stages 2/3
  `1975fcb0c710b9ba7da1642287162b73b58eb2058862a918b45f905fd011eb02`.
- Unmodified builds and separate portfolio check as above (`backend-k4zoc6m_`,
  `front-b_88znye`, `smoke-8bk2y2su`). Health, two expected 400s, 40 warm-ups and 400
  measured names passed. Backend/front RSS constant at 9644/280 KiB. No unexpected errors.
- Added `testdata/selfhost/backend_order.py`; run
  `python3 -B testdata/selfhost/backend_order.py "$work/candidate" "$work" --serial`.
  Only the temporary copy adds the locking repository operation. Controller holds row 1;
  observer independently locks row 2. The old service has one database session. Each build
  specifies one scheduler worker. The front also has its existing signal/timer thread.
  In `order-kug5tbz1`, backend/front startup took 79.89/2.22 ms. Unmodified SQL and health
  took 2.35/0.42 ms. PostgreSQL confirmed A blocked at 662.74 ms. Neither B nor C replied
  during the 200 ms observation; no B SQL ran. A still blocked just before release at
  868.47 ms. A/B/C validated at 874.74/875.12/875.23 ms. B used A's session. All five
  responses correct. Warm and drained backend/front: 6/10 FDs, 9608/248 KiB.
  The harness terminates services after sampling; this does not prove graceful shutdown.

Next: B1 native TLS suspension versus explicit system linking.

### B1 — baseline candidate

- Added `testdata/selfhost/backend_tls.py` and `backend_tls.t4src`; corrected
  `docs/guides/cli-and-servers.md`. Run the Python script as for B0 without `--serial`.
  Also ran the descriptor, reactor and scoped job commands above (`descriptor-yd9ju5pr`,
  `reactor-k_6y_fwl`, `jobs-r919dn2i`). Both standalone descriptor optimizations, four
  reactor combinations, real and logical clocks, signals, Darwin bindings and one scope
  program passed. Darwin was inspected only.
- `tls-3ruo4j10`: 8 verified TLS 1.3 exchanges, including timeout, parked actor stop and
  exit 0. At O0 and O3 with 1/2 workers the native build registered a one-shot epoll read
  on the socket alias. The peer ran locally/remotely before input; only after input did
  SSL_read return the expected byte. Signal mask 0x4002. Explicit cc: no watch, no peer
  before input with one worker, progress on the other thread with two. Not reactor support.
- Four negative builds rejected capability acquisition, capability capture, use of a loan
  after suspension and foreign calls in an actor. Only the entry thread can call OpenSSL.
  No custom allocator callback is imported or installed. Native ELF uses eager relocations.
  GDB (`abi-ndpgbzls`, private `abi.py tls-srhg0dv_`) sampled the resolved context, handshake,
  read, write and free entries in all four native images. Thread 1 only, stable nonzero FS,
  RSP mod 16 = 8. Symbol-only breakpoints missed this sectionless ELF; the passing trace
  used the loader's relocated addresses. Fixture failures before these runs were corrected.
  Stopping a parked actor does not prove client disconnect propagation; that remains B3–B6.

Next: B2, reuse only storage retired by its scope.

### B2 — scheduler and native clock

- Changed `runtime/actors.t4`, its futures, workers, descriptors and reactor parts,
  `frontend/{actor,catalog,expression,flow}.t4`, `sema/symbols.t4`, `codegen/{reactor,x64}.t4`,
  `runtime/{bundle.t4,toolchain.index}` under `tetra-compiler`, and `docs/spec/runtime/actors.md`.
  Catalog pins were updated first, then native toolchain emission and bundle pin, then the
  reference check. Toolchain f58e6d6b (`assetcheck-p4to7jmt`). Private bootstrap `b2d`
  e754a5682295db0740d8fad53ea83c720a8753d7d877c534123fb4aa1102b9cf, manifest `b2d.sha256`.
- `"$work/b2d" run -I . --actor-workers=1 -O3 testdata/selfhost/future_retirement.t4`.
  Old candidate exited 3. A wider stress case caught 32-bit array truncation on b2b (exit 3).
  Switched array storage and access together. Final runs `million-b2d-{igrbyqez,tf99jsm6,e15xk3v7}`
  passed with one worker, inline (`--actor-limit 1`) and two workers. Each validated 1,000,000
  results across 62,500 child scopes, one retained wide result, stale handles, 131072 occupied
  slots, 64 MiB packet admission, refusal and recovery. These are jobs, not HTTP requests.
- `"$work/b2d" run -O3 --deterministic-clock --actor-limit 1`
  with `testdata/selfhost/future_cancel_tree.t4`
  passed (`tree-f8fldhon`) after exit 3 on b2c exposed a sleeping grandchild surviving timeout.
  Added descendant cancellation, queued unlink and a 64-call dispatch budget. Existing
  `actor_capacity.mjs` suite passed (`capacity-v663iln4`), including mixed scopes, Linux x86,
  actor generation exhaustion and compiler refusals. Repeated B1 matrix: 8+4 passed.
- `python3 -B testdata/selfhost/reactor_epoch.py "$work/b2d" "$work"` moved only the child
  origin in GDB. Real 800 ms descriptor and scope timeouts crossed cycles 1 and 3 with 1 and 2
  workers (`b2d-epoch-jdk38bkn`). Same command with `reactor_reuse.py`: 2 passed
  (`reuse-dit_v50p`), including late input to a retained alias. Public absolute deadlines need
  a half-cycle horizon. The deterministic clock is unchanged. Native waits use wide internal time.

Next: B3 shared transport. The request-specific part of B2 admission needs B4/B6 integration.

### B3 — Linux transport

- Changed `lib/core/net/socket.tetra`, added `reactor.tetra`, `transport.tetra` and `dns.tetra`
  there, corrected the link comment in `lib/core/tls.tetra`. Updated standard and toolchain
  indexes in that order and their pins in `frontend/providers.t4` and `runtime/bundle.t4`.
  Native and reference asset checks agree (`provider-5daa5xa3`, `pins-b3b-b5q5v_t_`).
  Private seed build `b3b` 78ae6d13c36d1ac074ebc53c4d2d5e8ee7db839dc91697ec5645ccb3dd1848c7.
- One I/O owner uses up to 1024 one-shot registrations. Readiness, expiration or explicit
  cancellation consumes the token. Waits park via the existing scheduler. Use absolute
  `reactor.now` deadlines throughout; stage at most 16 KiB and drain before restaging.
  Linux Unix backlog EAGAIN requires a fresh connection. TCP completion checks SO_ERROR
  and peer attachment. The synchronous APIs remain separate.
- `"$work/b3b" run --actor-workers=1 -O3 testdata/selfhost/backend_queue.t4` passed
  (`queue-b3b-m1v_7n9p`): accept, connect, refusal, read, timer, busy slot, stale cancellation.
  The fixture initially violated the mutable borrow rule; sampling time first corrected it.
- `python3 -B testdata/selfhost/backend_transport.py "$work/b3b" "$work"` plus its t4src:
  five passed (`tx-b3b-dkblp1q3`). A Unix exchange and half-close completed while the TLS
  reader withheld reads. All 1048576 staged bytes verified. Also split TLS input, wrong host,
  untrusted issuer, handshake timeout and reset. Cleanup budget 500 ms. Service-level
  cancellation and broken pipe handling remain integration checks.
- Same Python command with `backend_dns.py`: five passed (`dns-2a3d47tw`). Direct A and AAAA,
  bad ID and short reply completed before the withheld query timed out. The API uses one
  nonblocking UDP exchange with an explicit IPv4 resolver. No NSS, CNAME or TCP fallback.
  Keep TLS name verification separate. No external DNS was queried.

Next: B4 HTTP sessions, front and reusable client.

### B4 — front migration

- Added `lib/core/http/proxy.tetra`, rewrote `examples/services/tetra-api/front.t4` and
  refreshed standard/toolchain indexes and pins. The owner pauses at 32 admitted clients.
  Each has a dedicated Unix stream and two 4096-byte windows. Idle/total limits 2/30 s.
  No handler runs on an extra thread. Replaced a reserved identifier after the first build
  failed. Private `b4b` dfcab68d4339553b3bcaf6a533eb7f8fa553a12913ba1344a9c26d960f6da504.
- B0 portfolio commands on b4b: `smoke-b4b-si57bxs_` passed 400 measured requests with
  constant backend/front RSS 9640/324 KiB. Added and ran
  `python3 -B testdata/selfhost/backend_proxy.py "$work/front-b4b" "$work"` (`proxy-h2fbevmj`).
  Independent round trip during a fragmented head, partial upload and blocked download;
  both disconnects propagated. Ordered pipeline bytes and 400/413/431 passed. Warm and
  drained front at 12 FDs, 320 KiB. This tests forwarding, not origin pipeline support.
- B0 serial harness (`order-b4b-tkmf6pp7`): still serialized at the original backend.
  A confirmed at 678.70 ms; release 884.74 ms; B and C validated after 890 ms.

Next: B4 nonblocking HTTP session operations and client/server integration.

### B4 — sessions, origin and client

- Changed `lib/core/net/transport.tetra`, `lib/core/http/{transport,session}.tetra`; added
  `session.parts/steps.tetra`, `server.tetra`, `client.tetra` in HTTP. Shared the session parser,
  stepped both body directions, added bounded static dispatch and a draining stop. The client
  pools by origin, checks tickets, expires idle entries and permits one explicit GET retry.
  A redirect requires an exact authorized target; the new origin receives no credentials.
- Updated indexes and pins. Private bootstrap `b4c`
  19273aa9405c3065c7c45b1e5a4400fa9d85e9ee8029c4dfb463c487747a253c. Native/reference
  f06cce34/e2a32cfd, input manifest `b4c.sha256`. Fixed a duplicate local in the origin fixture.
  `fmt --check` passed. Fast preflight caught a long command in this log; wrapped it.
- New tests in `testdata/selfhost/`. Ran `backend_http.t4` via b4c run and built
  `backend_origin.t4` with `-O3 --actor-workers=1 -l ssl -l crypto` (bundled library).
  One worker drove both ends of an echo (`round-c-e510ya0p`). Ran `backend_origin.py` with
  that binary, front-b4c and work dir. Eight validated responses plus two pipelined replies,
  chunked upload beside a GET, forbidden trailer, limits, continue, stale request,
  cancellation and drained exit 0 (`origin-test-c-lqsp5d2_`).
- `python3 -B testdata/selfhost/backend_client.py "$work/b4c" "$work"` builds its t4src.
  Six verified TLS exchanges on two local origins, reuse, expiry, redirect, admission,
  stale GET retry and lost POST reply without replay passed (`hc-c-hcwg2lj2`).
  Same portfolio commands as B0: 400 passed, RSS steady 9832/324 KiB (`smoke-b4c-cipmpi8v`).

Next: B5 asynchronous PostgreSQL and pool.

### B5 — PostgreSQL

- Fast preflight also caught declaration order in B4. Moved constants after types in
  `http/server` and `net/{dns,reactor,transport}` without behavior changes. Rerun passed
  (`pre-layout-miutdz9b`), then regenerated indexes and pins (`provider-34x0e51b`).
- Changed `lib/core/postgres/{client,pool,scram}.tetra`, added the client and pool
  `parts/steps.tetra` files, updated `crypto/sha256.tetra` to slice existing PBKDF2 work,
  `net/socket.tetra` for explicit process SIGPIPE handling, `net/reactor.tetra` for fair
  alternation of immediate timers with FD readiness. Fixed a reserved word, borrow overlap
  and a test expression requiring an allocation effect. Fixed an overlong declaration;
  `bash scripts/ci/preflight-fast.sh` passed (`pre-pg-y78_qgf7`).
- Updated standard then toolchain indexes and pins. Reference/native 6ba7ba71/8ac2cfcb.
  Private bootstrap b5a 18d1b4ef8dc1833661920278b43f9c1fbaa22658d943e78ba30554fa0e7c2452.
  `fmt --check`, `run -O3 examples/cli/stdlib/sha256.tetra` and B3 queue test passed.
  Original two-process portfolio passed 400 against the shared sync engine (`syncsmoke-oj65kkxf`).
- Added `testdata/selfhost/backend_pg.{py,t4}`. Run
  `python3 -B testdata/selfhost/backend_pg.py "$work/b5a" "$work"`. Two programs passed,
  legacy pool and stepped TLS/SCRAM (`pgcompat-b5a-t2e73mqk`). One connection, three waiters:
  FIFO, cancel, deadline, full, empty and stale handles. Savepoint recovery, explicit commit
  and rollback, failed transaction reset, session variable and PREPARE removal, unread row
  discard, row cap, query timeout, failed reset and dial during shutdown, restart, replacement,
  clean checkout, zero watches at close. PostgreSQL confirmed COMMIT blocked in a deferred
  trigger. Deadline after submission reported unknown outcome; cancel before send did not.
- A lease scopes a transaction. Release revokes it, then rollback and DISCARD ALL have
  500 ms total. A canceled query loses the connection. Reconnect delay doubles from 50 to
  2000 ms. An idle probe runs after 15 s. No cache of prepared statements; use unnamed Parse.
  The owner passes a password view per turn and holds no shared lock. Structured application
  cleanup on throw and typed errors remain B7.

Next: B6 migrate the origin, repeat the lock experiment and verify the six routes.

### B6 — origin and resource controls

- Replaced inline handling in `examples/services/tetra-api/main.t4` and updated
  `docs/guides/cli-and-servers.md`. One request scope per active handler owns its buffers,
  ticket and lease. Children are I/O operations; none is a detachable actor task. The compiler
  disallowed storing TaskScope and String in raw slot storage. Kept those guards: the handler
  owns only bounded data and never stores an actor handle or SQL text. Up to 32 clients,
  16 queued SQL requests and 2 live database sessions by default. Cancel removes a waiter or
  discards the connection. Losing the last session fails queued requests with 503.
- Extended `testdata/selfhost/backend_order.py` with private pg_stat_statements execution
  counts, transaction, session and descriptor observations. Used the three guide commands on
  b5a (no serial flag). The barrier requires a real lock and an independent increase in calls
  of unchanged bound SQL plus a different PID completing reset. Extra method, media type,
  JSON and unknown route cases passed.
- `order-full-_itcuqqi` one worker: health C validated at 716.83 ms, SQL B at 717.22,
  release at 719.37, A validated at 723.92. After disconnect, replacement reused before
  release at 864.46; timeout A returned 503 in 1002.60 ms, replacement also verified. With
  both leases held, 16 queued responses valid, one 503, health unaffected. Slow upload also
  passed. Backend/front FDs 13/11 before and after, RSS 9912/268 to 9928/268 KiB.
- `one6-26l18c00`: one connection, health in 0.29 ms, B queued until release; after abort,
  queued B got 503 and the replacement served clean SQL. `two6-3oqh9s7w`: two workers,
  two connections, C/B in 0.35/0.87 ms before release. Both passed cancellation, timeout,
  replacement and slow upload. Original separate portfolio `smoke-b5a-u68znhw6`: 400,
  backend/front start, peak and end 9904/320 KiB. No process was added to the service.

### B6 — benchmark comparison before migration

- Added `testdata/selfhost/backend_six.py`. Frozen profile: the same private local server
  hardware and TLS cluster as B0, 10000 World rows, 15 fortunes, 1 prefork worker, 2 DB
  connections, 8 s application timeout. One keep-alive client, equal mix in route order
  plaintext, JSON, DB, queries=4, updates=5, fortunes. Warm 60, then 1800, zero errors
  allowed; all responses verified. Also check 16 pipelined responses, clamping, persistence,
  HTML escaping and a table-lock barrier. Diagnostic comparison, not B12 load acceptance.
- Built `benchmarks/techempower/tetra/native/server.tetra` using
  `"$work/b5a" build -I . --target linux-x64 --release --linker cc -l ssl -l crypto`
  to `$work/te-before`. Ran the Python file with that path, work directory and `--serial`.
  `six-before-_ydmguf4`: 1800 correct, 22.36 requests/s, p99 ms by route
  42.52/42.81/43.99/45.04/103.18/44.10. A world lock prevented a JSON reply. The native
  linker also built the original program, not counted as execution.

Next: B6 migrate the prefork workers without increasing their number or pool budget.

### B6 — shared benchmark workers

- Replaced the benchmark's blocking per-exchange driver in `native/{app,worker,worlds,
  fortunes,server}.tetra`. Changed its README and the finite-client example
  `examples/cli/stdlib/techempower_server.tetra`. Same pool budget and prefork count. Each
  process shares HTTP and database steps with the service. Added a finite accept limit,
  form queries, optional Date and Server, a single initial head/body write and capped spill
  storage to `http/{server,session,session.parts/steps}`. Updated `net/{socket,reactor}`
  and `postgres/{pool,client}` and their step files under `lib/core`.
- Native b6a passed the requests but exited 143 instead of zero (`six-native-b6a-q2o6plzf`).
  A reachable scheduler wait started a signal/timer thread before fork. The benchmark now
  waits synchronously on the entire ready set in a dedicated worker process, with no actors
  or inherited scheduler. Supervisor test enforces one thread. The two-process application
  still parks via core.wait_fd. Fast preflight passed (`pre-proc-m_4x85xt`).
- b6b passed both benchmark links and all three extended lock commands including overload
  (`db2-b6b-s2wl1xkf`, `db1-b6b-mxar4pd2`, `workers2-b6b-7c46nksz`). Smoke:
  400, backend start/peak/end 9852/9864/9852 KiB, front steady 324 KiB.
- Named `scripts/ci/verify run --fresh ./compiler/tests/stdlib/TestNativeTechEmpowerEndpoints`
  ran zero: all four idle markers mismatch actual device/inode pairs. Recovery accepts only
  busy markers. Left the sealed trees alone. Used a task-private Go build and temp cache
  for `go test -p=4 -c ./compiler/tests/stdlib`; ran that binary with exact selectors,
  `-test.parallel=1 -test.count=1 -test.v`. Go compatibility caught wide global constants,
  duplicate locals, a double consume through a wrapper, a callback resolution error and
  constants in parts. Moved constants before functions, used local callbacks and removed
  the wrapper. Same benchmark selector passed 1 parent and 5 nested checks (`cg-p777xjyg`).
  The other five B12 named selectors passed 16 including nested (`cglib-kbbv999c`).
  Zero skips. This does not establish a sealed proof.
- Updated indexes/pins, native and reference agree 6e4dce47/17faea7e. Private bootstrap b6c
  3a84fdb9ec219a90f6b596a5fc95ea65b54f0ecc7d0542df571e780d66e76667. Same build flags as
  baseline without `--serial` for `backend_six.py`. 1800 correct per profile. Explicit cc:
  533.71 requests/s, p99 ms 0.69/0.77/1.26/2.30/12.41/2.23 (`six-b6c-jyxl1m1o`).
  Separate native linker: 351.39 requests/s (`six-native-b6c-4xwikxz1`). Both passed
  peer-before-release and exited zero. Two workers, four connections and finite fixture
  passed (`six-two-b6c-fzk0mawa`), including large HTML followed by JSON, wrong identity,
  missing authority file and insufficient pool rejection. Do not infer a linker ranking
  from single runs. All per-run results retained privately.

Next: B7 typed APIs, generated adapters and scoped resources.

### B7 — owned handles and scoped transactions

- Added `lib/core/service/{fault,owned,scope}.tetra`. The typed handles use existing
  borrow, consume and synchronous Drop rules. Drop only invalidates a token. Explicit close
  or a scoped helper releases the resource. A dedicated connection can await transaction
  completion and cleanup. Multiplexed owners must use their dispatcher. Faults carry only
  operation, category, numeric cause, field, retry policy and cleanup status.
- `"$work/b6c" run -I . -O3 -l ssl -l crypto testdata/selfhost/backend_owned.t4`:
  one real loopback session and a throwing callback passed (`owned7-me_hytmg`).
  `python3 -B testdata/selfhost/backend_owned.py "$work/b6c" "$work" -I .` rejected
  seven cases (`ownneg7-fi4i99yk`), including loan escape, transferred stream, transaction
  and lease reuse. No language relaxation. Fixed a multiline alias, a bare try rejected by
  the older formatter and duplicate discard bindings. Fast preflight passed.
- Built `testdata/selfhost/backend_transaction.t4` with the same flags and
  `--actor-workers=1`. Ran `backend_transaction.py` with executable and work directory.
  Two processes exited zero (`tx-run-uzih5pvi`). Five terminal releases, one committed row.
  Normal return, validation throw, cancellation fault, real query timeout and a deliberately
  terminated fixture session during rollback. Both primary and cleanup errors preserved.
  Actual HTTP disconnect cancellation is measured in B6.

Next: B7 deterministic JSON and SQL adapters, scalar mappings and handler migration.

### B7 — typed service and generated records

- Added `tools/backend_adapters/main.t4`, the service schema, generated `main.parts/records.t4`
  and README. Moved the owner loop from `main.t4` into `lib/core/service/host.tetra`.
  The two typed handlers use `service/record.tetra`. A request owns its store, binds and
  output until response or cancellation. No request island crosses a suspension.
  The original authority acquisition remains in main. Updated the lock fixture to copy
  generated parts and select the fixture statement from the decoded name.
- Updated PostgreSQL client, client and pool steps for bounded column labels. Added
  `postgres/value.tetra` and its arrays and time parts. Text only. Limits in the README.
  Fixed a failed reuse check after swapped columns: drain before rollback rather than
  closing a good connection on a mapping failure. Fixed the generator's explicit import
  roots after testing a bundled consumer. Fast preflight passed (`pre-b7a-8_m1_vaq`).
  Native and reference pins agree 9f228bab/7aac27be. Private self-host bootstrap b7a
  5e4836b4dfbadc0a885579d45a0b6363494630aeeb21eecf00b3c95bb9078392.
- `python3 -B testdata/selfhost/backend_adapters.py "$work/b7a" "$work"` passed
  (`ad7-er742k51`). Two identical regenerations; eight malformed schemas rejected.
  `backend_adapters.t4src` checked the same greeting handler with a double, an outage and
  seven field errors. Sixteen real requests including malformed Unicode, SQL label order
  and recovery. `backend_values.t4`: ten PostgreSQL round trips and 14 conversion failures.
- Repeated owned, seven negative, transaction and raw/stepped PG probes on b7a without
  `-I .`. All passed. Same B6 ordering commands passed (`db2-b7a-jforvuoz`,
  `db1-b7a-pfs0hrkx`, `workers2-b7a-47m8s3ri`). Portfolio API smoke 400: backend
  flat at 10068 KiB and front 324 KiB (`smoke-b7a-gvw911vs`). Five low-level Go
  selectors: 16 including nested, zero skipped (`cg7-lib-lsh7np1s`).

Next: B8 request context, instrumentation, signal drain, diagnostics and allocator profiling.

### B8 — telemetry, shutdown and failures

- Added `core.shutdown_fd(cap)` and `core.live_tasks(cap)` in the existing Linux signal
  owner (`runtime/actors.parts/reactor.t4`, frontend actor/catalog/expression).
  A private duplicate and atomic handoff prevent a closed descriptor redirecting a wake.
  Updated actor spec and pins. No scheduler or signal thread was added. Private b8a:
  `python3 -B testdata/selfhost/backend_signal.py "$work/b8a" "$work"` passed six exits
  and four negative builds. The default 130/143 exits remain. The new opt-in requires
  Linux x64 standalone; explicit cc still supports the earlier synchronous probes.
- Added `lib/core/service/{trace,telemetry,telemetry.parts/process}.tetra`, integrated host,
  HTTP client, server, proxy, net/socket and front. Added optional loopback JSON collector
  and OTLP/HTTP adapter under `tools/backend_telemetry`. Updated README and fixtures.
  Repaired a README line length. Fast preflight passed (`pre-finish8-udma2pw6`).
  Private b8b 602cae280823d527bcfdadd884d0b249b5297dbead8f88fbd0bbb85c12bd6dbc,
  native and reference assets 38aab5f0/c58c8d01. Ran the commands below with
  `python3 -B testdata/selfhost/<script> "$work/b8b" "$work"` unless noted.
- `backend_observe.py` (`ocmd-b8b-yosvzwqb`): normal drain 7.60 ms, 4 finished and
  3 leases returned. Deadline drain 607.13 ms, 4 finished, 1 canceled, 4 leases returned.
  Zero active handlers and watches in both. One worker, two connections, 15 sampled FDs.
  Failed SQL and HTTP spans matched. The private HTTP receiver decoded OTLP and then
  stopped responding. 256 health requests took 49.70 ms with it stalled and 49.37 ms
  with no collector. The marker scan passed. A 1 KiB admission threshold rejected SQL
  before taking a ticket and kept liveness available. This is a pressure policy probe.
- `backend_client.py` (`client-b8b-um3aoixr`): six TLS requests. A scoped job passed
  context through a failed JSON-RPC POST. Three correlated spans matched the independent
  peer's traceparent. No automatic POST retry or forwarded redirect credentials.
  Repeated signal checks, `reactor.py`, adapters, all three lock controls and 400-request
  API smoke. Passed. Backend flat at 10080 KiB; front 320 KiB.
- `faults.py` on b8a (`fault8-m_jfj6vi`): 44 child executions at O0/O3 with stack guards,
  panic 101, bounds 1, real allocation failure 2 and symbolized callers. Explicit arena
  and legacy selections exercised. `backend_heap.py` on b8a (`heaptest-qwm6sia9`):
  40000 local allocations, single vs two threads wall 163.80/163.79 ms and CPU
  115.54/245.07 ms. More CPU with no throughput gain is consistent with the shared
  allocator lock; this is not a lock wait measurement. 4096 remote drops through scoped
  MPSC, 7822608 payload bytes, 11840 KiB full minus drained virtual size. Half-drained
  retained 6208 KiB above empty. Zero final current and reserved heap bytes in all three
  profiles. The channel and allocator costs are mixed. No allocator policy was changed.

Next: B9 local authentication, transactional jobs, outbox delivery and resumable events.

### B9 — tenant jobs and recovery

- Added service principal, delivery and host bindings/events, HTTP streaming and header checks,
  telemetry and collector accounting. Updated adapter generator, API schema, records, main,
  job handlers, migration and README. Added backend_jobs, backend_peer and backend_events
  fixtures. Corrected a SQL keyword collision, test tuple handling and indentation before
  repeating. Updated asset pins (both checks 79d117c8/091148bc); preflight passed.
- Private bootstrap b9a 2a8c37ca507be0a3c8614cf5ab2e8ebab1f3492c0cc81c7cb22665e917ef6d91.
  Ran `python3 -B testdata/selfhost/backend_jobs.py "$work/b9a" "$work"`
  (jobs-b9a-ntsh8ioe, 6.50 s). 13 unauthenticated requests and one unauthorized write
  rejected. Read-only access, overlap and retirement of keys and secret scan passed.
  Three overlapping writes across two tenants, replay, conflict, forced rollback and
  lost response passed. Killed the origin after HTTPS application before acknowledgment.
  Real restart: 7 jobs, 8 submissions, 3 reconciliations, 6 distinct successful effects,
  one rejection. Trace linkage, lease accounting and stale acknowledgment checks passed.
  Live SSE and replay kept tenant order. Tested a 128-ID replay limit and four unread
  subscribers with a fifth refused. Clients outside the window must re-read job state.
- Repeated B8 signal, observation, client, adapter and B6 three ordering commands with b9a.
  Native two-process smoke (smoke-b9a-ftp8zpjz): 400 requests, flat 10044/320 KiB.
  Repeated the six focused Go selectors via isolated fallback: 22 passes including nested,
  zero skips (cg9-lib-bmtaai2_, cg9-6ckbbet0).

Next: B10 editor identity, validated dependency reuse and package replay.

### B10 — editor and incremental package checks

- Updated compiler driver/{lsp,navigation,rpc,documents,pipeline,command_flags,cli},
  runtime/{analysis,analysis.parts/sheets,host}, frontend/{lexer,closures,parts} and README.
  Added tools/backend_workspace and optional examples/services/integrations/{jobwire,jobpolicy}.
  The native formatter also wrapped an existing closure signature (no behavior change).
  Fixed bootstrap import/static limits with a shared analysis part and dynamic overlay arena.
  Repaired stale notification handling, CLI grammar, integer output and the moved-file oracle
  before rerunning. Native fmt and preflight passed. Private bootstrap b10b
  e3e610dcf9caa7a0eb50f8840ab29f5b1e47cfd5538f6787815301c7da8c5cdd.
- Ran the existing Node LSP transcript (lsp-b10b-c98mrq13) and
  `python3 -B testdata/selfhost/<script> "$work/b10b" "$work"` for these three fixtures.
  backend_editor.py (editor-b10b-2oy8mizk): three files with unsaved and closed dependencies,
  re-export, shadow, Unicode path, two rejected and two canceled edits. Three fixes rechecked.
  Applied versioned edits to the service, verified the caller diagnostic, rebuilt and served
  /health. Rename covers the selected entry graph. Cancellation suppresses publication;
  a running compiler child can still consume its bounded analysis time.
- backend_workspace.py (inc-b10b-13qd3a4_): 51958 lines, 51424 synthetic, 36 files.
  Empty check cache 837.13 ms, unchanged 82.14 ms. 20 leaf edits rechecked one of ten
  entries each, p50/p95 143.42/145.96 ms including file write. Focused test cold 47.81 ms,
  warm p50/p95 47.26/48.09 ms, 21 actual tests. All 20 clean behaviors and three negative
  diagnostics agreed. Schema regeneration, generic body, movement, mode, flags, corruption
  and interrupted publication exercised. Receipts reuse whole checked graphs, not test
  results or partial IR. Ordinary OS file cache, same host as B0.
- backend_packages.py (pack-b10b-tnwbw3oq): 19 loopback GETs for ephemeral signed packages.
  Backtracking, conflict, native step refusal, deterministic patch update, closed-peer replay
  of both locks, store tamper detection and 3 executions of 4 cursor checks passed.
  Native dependencies stay explicit in the host. Nothing was published.

Next: B11 optional RESP3 cache and rate limiting with a disposable local server.

### B11 — RESP3 and optional application assembly

- Added integrations/jobcache, tetra-api/cached.t4, tools/backend_workspace/compose.py,
  backend_cache.py and backend_callback_clock.t4. Changed main.t4, core service host,
  HTTP encoding, asset pins and compiler codegen/storage. Fixed the x64 heap lock
  overlapping clock storage in a callback-only program. Old b10b timed out on shutdown;
  `timeout -k 2 3 "$work/b11a" run -I . --actor-workers=1 -O2
  testdata/selfhost/backend_callback_clock.t4` exited 0 (clock-b11a-b_ese3sy).
- Repaired HELLO parsing for Valkey's nested module list. Used the text environment
  API and explicit env.read and ffi.allow grants after two locked-consumer refusals.
  Preflight, private bootstrap b11a (5630c55e310e), both asset checks (standard
  e55867c1, toolchain 46b155ed) passed. Input manifest b11a.sha256.
- `python3 -B testdata/selfhost/backend_cache.py "$work/b11a" "$work"`
  (cache-b11a-mor83dlf) verified three locked Capsules, one durable job and real HTTPS
  delivery. Valkey 9.1.2: stale repair, hit without SQL, expiry bounds, invalidation,
  isolation, 13th read refused, four held exchanges, cancellation, outage and restart.
  Repeated backend_jobs.py without packages (jobs-b11a-tsi5qf39), B0 smoke (400 flat
  10244/324 KiB), five focused Go selectors (16 including nested, zero skips).

Next: authenticated WebSocket changes over the durable B9 cursor.

### B11 — WebSocket

- Added jobstream, streamed.t4 and backend_ws.py. Updated composition, integration README,
  core HTTP server/session, service host and both library pins. The same reactor slot
  switches between disconnect detection during SQL and read/write readiness. An upgrade
  cannot consume a pipelined request. SQL leases return before network writes.
- Repaired the misplaced declaration, staged with the current index, and isolated the
  oversized-header refusal from unread bytes that correctly triggered a TCP reset.
  Preflight, private bootstrap and native/reference asset verification passed.
  b11b a0791d2d4b0c (b11b.sha256), standard 8d33cf46 and toolchain 98ee2e54.
- `python3 -B testdata/selfhost/backend_ws.py "$work/b11b" "$work"` (ws-b11b-afr_8h5y):
  three locked Capsules, real peer delivery, 11 malformed/policy refusals plus four
  handshake/auth/cursor refusals. Verified fragmented pause, interleaved ping, commit
  while paused, resume, close, missed heartbeat, four unread subscribers and rejection
  of the fifth. Restart replay agreed with SSE. Both processes exited 0.
  Repeated cache-b11b-xz2tzcbs, jobs-b11b-_pieyhnc (disabled), cg11b-rswztano
  (16 passes, zero skips), smoke-b11b-11kp_bp3 (400 flat 10152/320 KiB).

Next: HTTP/2 ALPN, multiplexing and stream cancellation on the same handlers.

### B11 — HTTP/2

- Added multiplexed.t4, jobedge including its external HTTP/2 transport, backend_h2.py
  and updated composition and integration docs. The locked Tetra application announces
  its limits. Node 26.12.1 replaces front.t4 for this mode only. It uses nghttp2 and
  TLS over loopback and forwards streams to the ordinary native handler over backend.sock.
  No handler runs in Node. Fixed the explicit package grant, decimal settings encoding
  and the independent client's HPACK table updates before rerunning.
- `python3 -B testdata/selfhost/backend_h2.py "$work/b11b" "$work"` (h2-b11b-cotli1vw):
  three locked Capsules; rejected two incompatible profiles. Raw TLS peer and curl
  8.23.0: h2 ALPN, refused HTTP/1, malformed HPACK, 401/413/400, four sessions and
  four streams, fifth refused, zero-credit stream stalled while another completed.
  Held a tenant row: health and other SQL completed. RST removed the lock waiter before
  unlock. One durable submission, HTTPS, isolated replay, 502 during origin outage,
  restart and GOAWAY before final credit. All three service exits 0. The same b11b
  HTTP/1 tests above used no HTTP/2 package.

Next: EcoNet job contract and old peer compatibility.

### B11 — bounded EcoNet job status

- Extended shop_mesh/gateway and README. Added jobstatus, monitor.t4, backend_mesh.py
  and updated compose.py. Added a checked, non-aborting read-only probe to
  lib/core/econet/mesh. The original entry still aborts on transport failure. Wire
  methods remain within twelve words. JS 2.1 is an application protocol, not arbitrary
  compiler support for strings, lists or throws across services.
- Updated provider and toolchain pins; preflight, private bootstrap b11c (fa028d1d8d2f),
  reference and native checks passed. Fixed the supervisor exit oracle to expect SIGTERM
  and check every actor through pidfds. Tested misuse in a locked project after explicit
  include roots correctly disabled bundled resolution.
- `python3 -B testdata/selfhost/backend_mesh.py "$work/b11c" "$work"` (mesh-b11c-vtp7dfv5):
  local and cluster each passed three checkout, six negotiation and ten job cases.
  Two durable job outcomes from the real HTTPS workflow survived restart. Compiled and
  invoked old and new island hosts with the typed client. Four invalid pages stopped
  before transfer, six damaged replies rejected. Double close rejected at compile time.
  No history commit, deployment or external endpoints.

Next: certificate renewal, revocation and rollback on the generated mTLS gateway.

### B11 — mTLS and rotation

- Added backend_rotation.py and updated shop_mesh README. A real generated gateway
  with a common name but no SAN was accepted on b11c (rotation-b11c-5eblz6_8).
  Fixed that behavior in core TLS and EcoNet mesh: both directions now require the
  exact DNS SAN. The general TLS hostname API stays unchanged. Updated standard and
  toolchain pins. Native fmt, preflight and both asset checks passed (9081e9d2/14ece211).
- Private bootstrap b11d, SHA-256
  66b71b874ca0924877b28e7a381c7b45c041815ec645b8bd92fa91b326c3d768 (b11d.sha256).
  `python3 -B testdata/selfhost/backend_rotation.py "$work/b11d" "$work"`
  (rotation-b11d-2ve17f_7): two issuers, live renewal and new trust, retired trust refused,
  outage and restart. Ten failed probes retained a usable generation, including both
  revocation directions, caller/server expiry, expired CRL, missing SAN and key mismatch.
  No plaintext fallback. Repeated backend_mesh.py (mesh-b11d-38sl86ev) successfully.
  Client rotation is live. Server replacement uses separate generated processes.

Next: B12 integrated compatibility with the same candidate, then explicit load budgets.

### B12 — integrated compatibility

- Same b11d fixed point and assets as above. comp12.sha256 includes the rebuilt images.
  Preflight pre-12a-xvru8269 passed. Ran B0 portfolio with those binaries:
  smoke-b11d-cwvv81d1, 400 flat 10280/320 KiB. Added backend_consumer.py.
  `python3 -B testdata/selfhost/backend_consumer.py "$work/b11d" "$work"` ran an
  executable copy under /dev/shm outside the checkout with empty PATH. Signed lock
  replay and locked Valkey workflow passed; offline rebuild identical cdc8e229afec
  (consumer-b11d-t5a8991j). All suffixes below are private run IDs for b11d.
- Repeated B1–B5 commands including both TLS linkers, the one-worker million jobs,
  clock wrap, retained alias, nested cancellation, transport, DNS, HTTP, proxy and
  both PG clients (backend_tls-iyf69hr9, million-jobs-ewei9ijo, reactor_epoch-37r4hn9r,
  pgfinal-a427ldzl). The six Go selectors above ran via the existing isolated fallback:
  stdlib-tls-zg84hysl and stdlib-te-8_h5lmax, 16+6 passes including nested, zero skips.
- Repeated B6: db2-clxdfb8t held 9.75 ms, health 0.265 ms, B 0.954 ms before release.
  db1-4i_8s27c health 0.3 ms, B 108.72 ms after unlock. workers2-vwwinjzb health
  0.242 ms, B 1.296 ms before release. All three passed cancellation, timeout,
  replacement and overload. Six-route fixture, 1800 measured per run, zero errors:
  six-native-0k2i72mt 366.74/s, six-a0atppmz (cc) 338.95/s, six-two-qy2opm6h
  228.69/s for two workers plus the separate fixture run. Per-route tails in out.
- Repeated B7–B10 commands: seven ownership refusals, 10 values, 14 bad conversions,
  16 adapter requests, two drains, pressure, stalled/absent collectors, HTTP client,
  jobs-j8ryuj05 (seven jobs, six effects, one refusal, durable restart and SSE).
  Native LSP, editor, 52096 lines (51424 synthetic), 20 leaf edits p95 141.68 ms,
  21 focused tests and three matching failures. Repeated ws-ovzlysd2 and h2-3lu5n1uc;
  mesh and rotation above. No skips credited. Full gates still require a prior commit.

Next: freeze and exercise the mixed workload independently of the serial smoke.

### B12 — frozen workload

- Added testdata/selfhost/backend_{meter,load}.py. Extended the disposable certificate
  fixtures in backend_{order,transport}.py to allow two days only for the 24-hour run.
  Repaired cgroup discovery, added exact final accounting and window distributions.
  Fast preflight pre-load-852n8yoj passed. Series run12c/frozen.json SHA-256
  cb60a3ee44e607dea99a6002a90c730006d76f276cdbbc697a14c556a6319e3d before comparisons.
  Commands: `python3 -B testdata/selfhost/backend_load.py "$work/b11d" "$work/run12c" STEP`
  with freeze, probe, million, load and soak, in order. Use a fresh series for changes.
  Explicit one-worker -O2 images 621d51a846de/ca16425baa0b. Portfolio builds omit the
  worker option; same compiler, linker selection and libraries. No runtime speedup claim.
- Probe run12c-probe-5_kgdivb: 4000 real requests plus two admissions exercises.
  Baseline warm origin/front 10408/268 KiB, 16/13 descriptors; sum of PostgreSQL
  processes 209024 KiB. Probe does not count toward the three acceptance runs.
  Frozen budgets include fixed application capacity, TLS/allocator headroom, and
  separate caps for the database and driver. See backend_meter.py and frozen.json.
- Next: confirm the million run (run12c-million-67ejhy5x) exit and terminal accounting
  before starting the timed profiles. No duration inferred from request counts.

### B12 — delivery across load windows

- run12c-million-67ejhy5x failed after its first 100000 responses: 397 of 512 durable
  acknowledgments by the four-second drain. The worker sent the TLS head and body
  separately. Enabled TCP_NODELAY for the current ready call in lib/core/http/client.tetra
  through the I/O capability in lib/core/service/{host,delivery}.tetra. No global socket
  policy change. Added before-ready, ready and stale tests in backend_http.t4.
  Refreshed pins (standard e644c84f, toolchain ca3e56da). Preflight pre-b12a-3cbqersq
  and private bootstrap bootstrap-b12a-ib0wzdw2 passed. Candidate b12a:
  7d875884f5e35bb9300629697100a4ec68f4490cd226dbbfc676c724bbb61142.
- Same commands on run12d (freeze f2dd3175721be22955a0b59dc5349feb5468430f2498d52110e4ea6ec5f72c99).
  Probe passed. run12d-million-dsadx5w6 validated ten windows but **failed** final
  drain: the worker recorded 5014 attempts for 5012 writes; the load peer only spoke
  /apply. One further PG discard and three peer errors; discard cause unconfirmed.
  No failed run counts. Implemented /lookup with exact content checks in backend_load.py.
  Keep the one-attempt limit for normal traffic. Added failure aggregates, sample counts
  and a two-interval maximum gap in backend_meter.py. Documented in
  examples/services/tetra-api/acceptance.md. No latency, recovery or memory budget relaxed.
- Repeated preflight pre-b12e-foer8hca. Repeated commands with "$work/b12a" and
  "$work/run12e": freeze run12e-freeze-h70ro3qy
  5933ec9b6b272abbd03cca72542a6ff96b4cae8f49a0d2bc08c5099ff85395b2.
  Images cc2f258101d8/ca16425baa0b identical to run12d. Probe run12e-probe-ugxd0kiu
  passed (4000, 12 samples, two cancellations, eight explicit overload refusals).
  Next: check run12e-million-80tkv03x and repeat compatibility on b12a.


### B12 — SQL deadlines under storage latency

- run12e-million-80tkv03x failed at 200000. All 1012 outbox rows finished in one attempt,
  but one acknowledgment was lost. In a separate diagnostic (diagnostic12-z4xpe2to),
  pg_stat_activity showed WalSync on COMMIT for 988 ms and WALWrite on claim for 953 ms.
  Both SQL watches remained armed. Submit returned 503. This is not a comparison run.
  PostgreSQL execution statistics alone did not include that wait.
- Changed backend_{order,load,meter}.py and acceptance.md for local disk. No change to
  service budgets or clients. Only new disposable Btrfs WAL directories disable CoW;
  synchronized initialization, open_datasync, fsync, full-page writes, data checksums and
  synchronous commit verified. Preflight pre-b12f-eryegowz. Same b12a images,
  run12f-freeze-8fxbf079 cfb19b42c0c816f5ecdbc88117449d6e31319c1547a8bd2b8e758f9960deaaab.
  Probe passed. run12f-million-afp9h1ud failed at 700000, 3512 finished, 3511 observed.
- Added testdata/selfhost/backend_recovery.py:
  `python3 -B testdata/selfhost/backend_recovery.py "$work/b12a" "$work/run12f"`.
  run12f-recovery-mshrscdy proved the worker alone dropped a live locked jobs.finish
  after its 400 ms sub-limit. In lib/core/service/delivery.tetra start the existing
  1800 ms total budget before pool admission. Give the claim up to 1000 ms. Limit all
  HTTPS work together to 1000 ms and reserve at least 400 ms for acknowledgment.
  The latter now uses the remaining time. No extra retry, connection or thread.
- Pins standard a9f3adf6, toolchain c8f62849. Preflight pre-b12b-pka61bdi and bootstrap
  bootstrap-b12b-t3n7rc0x passed. Private b12b stages 2 and 3:
  86ff3a83ee1ecf5d547e2d37bc0b7372708dc2ca6b0ea6cdaf2532cb292fd617.
  Repeated commands with b12b and run12g. Freeze run12g-freeze-mijhnqej:
  af4ccde1858b241b29223ff81ade285f82dd15c1b621468a1694bf69bf68818f.
  Images c459b941f8f2/ca16425baa0b. Recovery run12g-recovery-icwdjnrm passed:
  health and independent SQL during 527 ms finish and 523 ms claim holds. Aborted a
  blocked backend; stopped and restarted the cluster. Health 200 and readiness 503
  during outage. Replay and isolation passed. Separate peer refusal, lookup 404 then
  apply in 201 ms. Two durable effects, three attempts, 20 grants returned, zero watches.
  Probe run12g-probe-giur47nd passed. Next: run12g-million-jpad32uq on b12b.


### B12 — million and compatibility, b12b

- Frozen run12g-million-jpad32uq, million-xs8srl0b: 1000000 offered and validated
  in 161.205 s (6203.30/s including checkpoints), 999816 reused sockets. 400000 health,
  350000 names, 225000 greetings, 15000 reads, 5000 expected denials and 5000 submissions.
  600000 foreground SQL calls. Separately counted two confirmed cancellations, 46
  pressure requests and eight explicit refusals. Zero unexpected errors, timeouts or
  normal rejections. 5000 measured SQL finishes, 5012 worker claims and acknowledgments
  including seeds and warm-up. All 612350 grants returned, no active requests or watches.
- Route p50/p95/p99 ms: health 0.172/0.356/0.582; names 1.777/2.823/3.936;
  greetings 1.774/2.948/3.969; reads 2.078/3.191/4.352; denied 2.038/3.234/4.435;
  submit 3.642/16.723/21.244. First/last equal windows 6610/6475 requests/s,
  submit p99 7.489/17.453 ms. All windows within limits. 179 samples, longest gap
  1.010 s rounded up. Sixteen checkpoints, maximum recovery 155 ms.
  Peak RSS KiB/FD count: origin 10824/34, front 340/49, driver and peer 44764/39,
  PostgreSQL sum 240544/316. Warm to drain: origin 10280 to 10304 KiB, front 268
  unchanged; FDs back to 16/13. Peak pool held/queued 2/16. Max scheduler lag 2 ms.
- Added testdata/selfhost/backend_cancel.{py,t4src}; first build refused an overlapping
  mutable borrow; sampled the clock separately. Ran
  `python3 -B testdata/selfhost/backend_cancel.py "$work/b12b" "$work"`
  (cancel-b12b-r8hjrjbb). Six cancellations with a pending watch: DNS, full TCP backlog,
  TLS handshake, saturated upload (135168 bytes received), response head and partial
  body. Stale tokens refused, then fresh HTTP 200 through the same capacity-one pool.
- Repeated 51 commands sequentially (assets, builds and focused suites; not a test count).
  Retained cmd, out, err and exit under LABEL-b12b-* for each. comp12g.sha256 digest
  a16f2e981fb80942ea038eb558a3bf50b39c439c69a824885aaedb5c4fcc5035.
  Native TLS -O0/-O3 parked and ran a peer before input with one or two workers. Explicit
  cc had no watch and needed the second worker. Four negative builds, four GDB probes
  (abi-b12b-hxo0z3l5), one million open-scope jobs, stale handles, clocks, stack guards
  and actual allocation failure (faults-b12b-ofa7i474) passed. Native and reference
  indexes agree. Same Go selectors, 16+6 checks including nested, zero skips.
- B6 db2-b12b-5rnf523r: health 0.185 ms, SQL 0.507 ms, both before release.
  One connection (db1-b12b-renk328h): health 0.237 ms, B 86.316 ms after unlock.
  Two workers (workers2-b12b-mnkcbtwj): health 0.738 ms, SQL 1.177 ms before release.
  Abort, clean reuse, timeout (1001.755 ms for db2), queue saturation and slow body
  passed. Portfolio smoke-b12b-b5r5qr37: 400, origin/front flat 10272/320 KiB.
  Six routes, 1800 each, zero errors: native 540.62/s, cc 496.84/s, two workers
  564.93/s, separate fixture 303.49/s. No ranking inferred. Tails in six*-b12b-*/out.
- Repeated B7–B11 equivalents. Seven move/loan refusals, 10 values, 14 conversion
  rejections, 16 adapter requests, transaction rollback and failed cleanup, PG shutdown
  and in-flight COMMIT ambiguity. Signal drains (one forced, 620.92 ms), pressure and
  slow/absent collector (256 health, 47.46/47.23 ms), no marker leak. Seven jobs, eight
  submissions, three reconciliations, six successful effects, one rejection. Live/replayed
  events, cache stall, disconnect and restart, four slow WebSockets, HTTP/2 RST and
  GOAWAY, typed old/new hosts and certificate rotation passed. Clean external consumer
  offline binary 79c2768e499f. Workspace: 52096 lines of which 51424 generated for
  scale, 20 leaf edits p95 103.12 ms, 21 focused tests, three matching failures.
- Updated tetra-api README and acceptance.md with commands, limits, recovery and all
  twelve decision records. Private run12g-timed-3pcg8hlu sequences the documented
  load and soak commands as separate processes, identities and databases, stopping
  on failure. Next: verify both real durations under run12g/sequence. No time credited
  until the profile exits zero and both manifest and final accounting match.


### B12 — first timed profile and recovery expansion

- run12g-load-ba1zarua failed at 520 s measured after 8 complete cycles and the next
  steady window. The 20 submissions in that window had p50/p95/p99 7.093/30.494/446.109 ms.
  Local 250 ms limit exceeded. No wrong responses. Max scheduler lag 3 ms. The trace
  does not attribute that sample to storage conclusively. Soak did not start.
- Extended backend_recovery.py with three disconnects during queue and SQL waits, a
  fourth while PostgreSQL confirmed a deferred COMMIT, replay and pressure restart.
  run12g-recovery-kme0morv: four canceled of 21, all 28 grants returned, four claims
  acknowledged, three durable effects and no leaked watches. Under the low RSS policy,
  no grant. The ordinary restart returned the same jobs.
- Switched only the disposable profile WAL synchronization method to fdatasync.
  Added bounded live wait evidence for writes above 100 ms in backend_{load,order,meter}.py.
  Preserve every latency, capacity, sampling and recovery limit. No service change.
  Preflight pre-b12h-xaiw2zkg, repeat with b12b, run12h-freeze-4v725exz digest
  6708d7d45e29084a4a2cd41aaa4dd1af85e4f1d2133f645166cc04f4fab4232a.
  Same native images. Probe run12h-probe-ymwspk8k passed. Keep this series separate.
  Next: confirm run12h-million-c18vpdmp and repeat recovery including an immediate stop
  with WAL redo, before restarting the 30-minute profile.


### B12 — recovery and disk-backed measurement

- b12b run12h-million-c18vpdmp (million-li00foxu): 1000000 validated in 202.560 s,
  4936.82/s including checkpoints. Same normal mix and imposed failures as run12g.
  999813 reuses, 600000 matching foreground SQL calls, 5000 measured finishes.
  Zero errors, timeouts or normal load refusals. All 612563 grants returned and
  5012 claims acknowledged including setup. 220 samples, max gap 1.044 s. No active
  requests or watches. Independent pressure: two cancellations, 46 offers, eight 503s.
- p50/p95/p99 ms: health 0.191/0.498/2.011; names 1.976/4.394/8.157; greetings
  1.987/4.429/8.212; reads 2.352/5.374/9.399; denied 2.353/5.511/9.666;
  submit 4.232/20.241/33.342. First/last 100000: 4843.68/5121.91 requests/s.
  Peak KiB/FDs: origin 11008/34, front 344/49, driver 47228/39, PostgreSQL 237120/310.
  Warm to drain: origin 10464 to 10488, front 272 unchanged, 16/13 FDs. Max drain
  156.9 ms. Peak leases/waiters 2/16. Max lag 5 ms. 36 of 39 slow-write observations
  included WalSync; one COMMIT reached 605 ms while the other session served work.
  A small number of slow writes can pass the 500-write p99 despite this risk.
- Extended backend_recovery.py; run12h-recovery-vvcbmouy passed including verified WAL
  redo after immediate stop. The frozen origin and front recovered from PostgreSQL
  and HTTPS outages. Four cancellations of 21 admitted, four acknowledgments, 27 grants
  returned. Three durable effects remained after replay, pressure rejection before SQL
  and normal restart. Use the b12b cancellation, cache, signal and memory probes above
  for the complementary phases. Separate fault traffic, no timing credit.
- Next: verify run12h-timed-l9z0eva3 with unchanged budgets and both real durations.


### B12 — storage limit

- run12h-load-19heetin (exit 1): 11 complete cycles then one steady window, 114000
  correct responses, 700 s measured. Submission p50/p95/p99 6.541/22.532/596.185 ms
  in that last window. Five live observations showed a COMMIT in WalSync from 100 to
  510 ms. The other DB session progressed. Health p99 3.624 ms. The gate stopped before
  soak. No budget change and no use of asynchronous or unverified commits.
- Both timed attempts failed. All mounted local persistent filesystems checked share
  one Btrfs device. More scheduler workers cannot make that COMMIT durable sooner.
  Do not count a RAM-backed control as a disk pass. No comparison with a different
  storage profile. See examples/services/tetra-api/acceptance.md for both sets of results.
- Supplemental b12b: repeated actor_capacity.mjs (actor_capacity-b12b-1g9n9roz) with
  TETRA_SELFHOST_SEED_TYPE=native, original seed and private candidate. Repeated the
  B2 inline and two-worker commands (inline-b12b-yuntlyv1, two-retire-b12b-wf089o4_).
  Both validated 1000000 jobs, capacity and stale tickets. The B5 sha256 example
  also exited zero (sha-b12b-b58_jr8s). No sealed or final suite result inferred.
  Workspace unchanged check 46.29 ms, empty check cache 518.50 ms. Focused tests p50
  27.65 ms, p95 30.13 ms. Next: a viable storage profile for the two timed checks.


### B12 — separate volatile storage control

- Per user decision, leave the disk timing gate open. Used a separate mode-0700
  directory under /dev/shm for the RAM control. Repeated the documented commands
  on b12b with series /dev/shm/tetra-backend-lBCav8Eh/ram12i. Preflight
  pre-ram12i-i87ypn21 passed. Freeze ram12i-freeze-iy5t856v digest
  52082b1792f246306760685225c213f864a631af2191c619a19625e60f5f6612.
  Only filesystem and private_wal_no_cow differ from run12h. Same code, compiler,
  binaries, database configuration, routes, pacing and limits. Same host. No
  persistent-storage or power-loss claim. Updated acceptance.md.
- Probe ram12i-probe-9vui9gaw passed. ram12i-million-_vkuwv5x: 1000000 validated
  in 161.374 s (6196.78/s). 999799 reuses, 600000 foreground SQL calls, 5000 measured
  writes finished. Zero normal errors, rejections or timeouts. Separate two disconnects,
  46 saturation offers with eight refusals. 612489 grants returned, no outstanding
  watches or deferred claims. 16 checkpoints, max 156.6 ms. Peak leases/waiters 2/16.
  Peak KiB/FDs origin 10912/34, front 344/49, driver 45472/39, PostgreSQL 239124/316.
  Origin grew 24 KiB, front unchanged; drained FDs 16/13. 179 samples, max gap 1.026 s.
  p50/p95/p99 ms: health 0.185/0.389/0.637; names 1.859/2.844/3.751; greetings
  1.856/2.825/3.761; reads 2.132/3.196/3.971; denied 2.112/3.184/4.092;
  submit 2.774/3.839/4.900. Early/late 6182.77/6296.54 requests/s.
- Private helper control12.py archives only frozen.json, inputs and numeric JSONL
  under "$work/ram12i". Session ram12i-timed-ubw6ew0p: run each timed profile in
  its own subprocess and new database. Require complete load evidence before soak.
  Next: check "$work/ram12i/sequence", exit status, final report and inputs.
  Do not rerun a profile already active. Retain both failed disk runs.


### B12 — 30-minute RAM control

- ram12i-load-i5xrd95j, load-b5d0vmp_, exit 0. 1800.093 s real time,
  300000 offered and validated, 166.66/s including quiet and checkpoints.
  299040 reuses. 180000 foreground SQL calls. 1500 writes finished, 1512
  acknowledgments with warm-up. Two cancellations, eight of 46 pressure offers refused.
  No normal errors, timeouts or refusals. All 201885 grants returned, zero watches.
- Steady p50/p95/p99 ms: health 1.600/2.918/3.443; names 3.359/4.636/5.333;
  greetings 2.646/3.950/4.734; reads 3.138/4.334/4.938; denied 3.055/4.269/5.266;
  submit 3.813/5.131/5.799. First/last steady 100.02/100.01 per second.
  Bursts: health 1.105/1.865/2.429; names 1.768/2.694/3.320;
  greetings 1.738/2.688/3.394; reads 2.109/3.040/3.496; denied 2.085/3.039/3.619;
  submit 2.726/3.617/4.353. First/last bursts 400.03/400.02 per second.
- Peak KiB/FDs origin 11012/35, front 340/49, PostgreSQL 240548/389 and driver
  42160/39. Drained growth 32/0 KiB origin/front, FDs 16/13. Private tmpfs run
  directory after exit: 60284 KiB. Peak leases/waiters 2/16, lag 4 ms. Max gap
  1.013 s in 1826 samples. 36 checkpoints; longest 154.9 ms.
- Separate real soak launched 2026-12-19 12:12:53 UTC. Same control, fresh fixtures.
  Next: wait for the 24-hour terminal report and success status before crediting it.
  The disk gate remains open.


### B12 — endurance stopped by user, incomplete

- Stopped only the ram12i 24-hour control by SIGINT to the verified driver.
  Do not restart it. ram12i-soak-pissvwcl ended interrupted after 2766.319 s
  including setup and teardown (wrapper exit 254). Front and origin exited 0.
  PostgreSQL reported shutdown. No fixture processes remain.
- 46 complete cycles, 92000 requests in complete windows. Exclude 93 offers in
  the interrupted window. No final accounting or 24-hour pass. Preserved the
  input digest, phases and samples under "$work/ram12i/soak-j6_12r0v" and verified
  all three against the source. The separate 30-minute control passed. The disk
  gate remains open. Next: finish handoff and index refresh only; no soak restart.


### B12 — handoff, acceptance incomplete

- [Service setup, effects and migration](../../examples/services/tetra-api/README.md),
  [commands, budgets, results and decisions](../../examples/services/tetra-api/acceptance.md),
  [editor and cache](../../tools/backend_workspace/README.md) and
  [optional packages](../../examples/services/integrations/README.md). All twelve
  proposals remain deferred. Only the Linux x64 local service is in scope.
- Last complete RAM drain: 91540 successes, 460 expected denials across completed
  windows. 460 measured writes, 472 acknowledgments including setup, 84291 grants
  returned. No active requests, both leases idle. Peak origin/front 10976/344 KiB
  and 34/49 descriptors. Max submission window p99 8.746 ms. Partial evidence only.
  The 24-hour box remains unchecked. No further endurance attempt is authorized.
- Private evidence root from B0. handoff12.sha256 records 849 input hashes, digest
  bc9be69e4e01ac85277dac4e5808c869fb0b2455b38dda39c92921f09b9957c6.
  Both launchers and HEAD still match B0. Scoped git diff --check passed.
  Final fast validation: `bash scripts/ci/preflight-fast.sh` (handoff-preflight-*).
  Index command: `GRAPHIFY_MAX_WORKERS=4 GRAPHIFY_TETRA_BIN="$work/b12b"
  bash scripts/tools/knowledge_graph.sh refresh` (handoff-graph-*).
  Each private exit file records status and elapsed seconds.
- Remaining limits: disk-backed submission latency, incomplete timed profiles and
  final gates. AGENTS.md requires a commit before the final gate. The user forbids
  commits and deployment. No commit, push, publication, deployment or version change.
  Neither `bash scripts/dev/bootstrap.sh --self-host-check` nor
  `bash scripts/ci/test.sh` has a final pass. The former also invokes commit and
  deployment fixtures. Do not bypass them or substitute focused results.

### Native B10/B11 replacement — new acceptance scope

The earlier B10 graph receipts and B11 Node transport are historical evidence only.
Neither proves this scope. B12 remains open. No endurance runs or budget changes.
At HEAD defabda23b75943a89a85af4371a814c615621ba, both launchers still matched
f1ce3be8. All 849 previous handoff hashes matched before this work. The tree includes
prior edits and untracked files. Private evidence is in
`.cache/native-backend-5nOfOAMo` (mode 0700), with each command and exit code in
`LABEL.exit` and combined output in `LABEL.log`. The recovery archive
`original-backend.tar` includes the retired jobedge/http2.mjs and backend_h2.py.

- Added lib/core/http2/{frame,fields,hpack,server} and parts, TLS ALPN selection,
  http/server.parts/streams, http/session.parts/decoded and the service host transport
  entry. Updated jobedge, its link permission and tetra-api/multiplexed.t4. No socket
  forwarding or HTTP/1 parser is used by HTTP/2. Reused the queue, service request
  slots, cancellation, session field access, HTTP handlers, SQL pool and outbox.
- Added tools/backend_workspace/compose.t4 and process.command_view. The native
  composer uses explicit compiler arguments, verifies three Capsules and checks the
  lock across check and build. Added testdata/selfhost/backend_{fixture,process,alpn,
  hpack,h2,h2_origin,h2_jobs}.t4, fixture parts and h2peer.t4. Reproduction commands
  and remaining dependencies are in the
  [integration guide](../../examples/services/integrations/README.md).
- Built tools/native_assets/main.t4 from the prior b12b compiler with `-I tetra-compiler
  -I .`. Emitted and reviewed standard, then toolchain indexes; updated providers
  and bundle pins. Repaired declaration order after pre-h2a failed. Rebuilt after
  command_view invalidated a provider. A strict absent-ALPN check found an unclean
  TLS close (wire3, exit 3); added close_notify, then wire4 passed. Latest native
  asset check assets-h2d: standard e31a4c0e, toolchain 17833552. Native fmt passed.
  `bash scripts/ci/preflight-fast.sh` and
  `bash scripts/dev/bootstrap.sh --self-host -o "$work/h2d"` passed (pre/boot-h2d).
  Private stage 2/3 SHA-256:
  b0e52537b9e8a742e424791db96c391e3bb8788942d8d5cd5da99c48f5afad75.
- Bundled tests use no explicit source search root. An explicit fixture-only root
  excluded library imports. Four executable checks passed (bundled-h2d-*):
  HPACK (three RFC request vectors, 256 octets, ten invalid blocks, eviction and
  list limits), ALPN, backend_http and the raw TLS frame suite. The latter used
  one worker and four connections x four streams. A fifth was refused for both.
  Stream 3 completed before 1 received any credit. Connection credit stopped at
  65535 bytes; PING still worked. Shrinking a live stream's window to negative
  credit, invalid frames, CONTINUATION, SSE, cancellation, timeout, 401/413/400
  and GOAWAY before final credit passed. This peer uses no server codec.
- h2-jobs-runh2d passed against PostgreSQL with TLS and SCRAM. Held tenant 7's row;
  health and tenant 8 SQL completed on the same connection. RST removed the waiter
  before COMMIT. One durable job, one HTTPS operation, isolated replay and restart
  passed. Both drains had zero active requests and watches. All threads had empty
  children lists during the lock. A stopped endpoint refused TCP rather than
  producing the old proxy's 502. No external HTTP/2 client library used.
- Clean consumer outside checkout: outside-h2d-{compose,offline,jobs,run}, empty
  PATH and environment except PATH. Rebuilt and ran the same live workflow.
  `cmp` matched the offline and composed executable; SHA-256
  d240c6bbaad7a5572023c58f716a6ac6abbd2294706c4aaffa8be3c36421e48e.
  Local lock paths differ across roots; no difference in executable bytes.
  readelf and loader inspection: libssl, libcrypto, libc; transitive zlib,
  Brotli, zstd, libm, loader and vDSO. No separate transport runtime.

### Native compiler incrementality and workspace measurements

- Added opt-in check/build and LSP diagnostic reuse in tetra-compiler: driver
  command_flags, compiler, context and lsp; runtime host, analysis and files;
  frontend catalog, flow and flow.parts/{incremental,bodies}; codegen x64.
  Parsing, graph resolution, permissions, locks, declarations, reachability,
  stack/ownership and link validation still run. The unit cache handles concrete
  pure Int bodies with scalar locals, calls and straight-line IR. Other bodies
  are checked normally. Reuse of machine code additionally requires matching
  post-optimization IR, no fixups, scopes, profiling or trap metadata.
- The verified seed had no spare import edges (inc-first, exit 1). Factored
  common descriptor close and output through files.close and bin.send instead
  of increasing the limit. Driver callers: paths, content, sources, fmt,
  golden_inputs, local_store, action_channel, dev_compile and dev_diagnostic.
  inc-first-3, inc-format2, pre-inc1 and boot-inc1 passed. New tools in
  tools/backend_workspace/check.t4 and testdata/selfhost/backend_{tool,
  incremental,workspace}.t4. Fixed directory mode handling (ws-try exit 1,
  ws-try-2 and ws-try-warm passed). lib/core/process/capture.tetra now feeds
  bounded input while draining both pipes. Regenerated standard then toolchain
  indexes and owner pins (cde07989, f36cf8dc). No custom digest implementation.
- See the [workspace commands](../../tools/backend_workspace/README.md).
  Private compiler inc3: 05051f8e746b279b6f1d3d4fedbb0548086254d92041e9158abb4b1e9def6600.
  Assets, preflight and non-installing bootstrap passed. incremental-runlog-b
  passed with four byte-identical clean/incremental executable pairs, matching
  errors after three invalid edits, interrupted cache recovery and live stdio
  edits. A private edit changed one of two left bodies. Right reused one IR
  body and one machine-code body; main reused IR. No other compilation process
  supplied those bodies. LSP overlay reuse left the file unchanged.
- workspace-runlog-a passed: 40 files, 52097 lines including 51424 synthetic.
  Fixture SHA-256 in generation order:
  b036399a451cb297fa4a9d946b795e4a9634eb92f9dbf6f0ec3cebc0325e11ba.
  Ten checks cold/warm 9929.020/986.495 ms. Client build clean 52.749 ms,
  incremental cold/warm 847.027/855.092 ms. The unit path is slower here.
  Twenty edits: write-to-checked p50/p95 1798.962/1849.056 ms, incremental
  build 843.881/872.483 ms. Focused test cold 50.537 ms, p50/p95
  49.560/104.398 ms (21 actual tests). Each edit checked two rate bodies
  and restored 1600 in the same entry graph. All 20 clean executable pairs
  matched; three clean negative diagnostics matched. Generic, move/rebind,
  schema, regeneration, permissions, flags, two damaged receipts, interrupted
  publication and recovery passed. These are B10 development costs, not B12.
- Next: signed local package updates without the old curl transport, offline
  replay, broader reuse and remaining test drivers. Keep the commit-before-gate
  restriction and the B12 disk and endurance checks open.

### Native local package transport and B11 recheck

- Compiler inc4: 76c42099e1aba69f85ae30c286f49988a07e61188b2b7b2235effb447b0e63e7.
  Native asset verification, fast preflight and private self-host bootstrap passed.
  driver/{transport,endpoint,endpoint.parts/download,registry,package_cache}.t4 now use
  Tetra sockets for numeric loopback GETs. No curl subprocess on the fixture path.
  Reused files.close in archive, history_transport, proc_group, target_probe,
  render_bundle and publisher to fit the seed's import edge limit. Other remote
  transports are outside the workflow. See the workspace guide for commands.
- backend_packages.t4 + package_client.t4: packages-runlog-a passed. 19 signed local
  GETs, highest version, backtrack, patch lock, reordered index, modified package
  rejection, two other refusals, two offline locks and 3 executions of 4 policies.
  Checked the compiler had no descendants during the GETs.
- backend_api.t4 and backend_fixture.t4 support live HTTP/1 probes. jobcache and
  its response part use atomic MULTI/EXEC, INCR and PEXPIRE NX without a server
  script. backend_cache.t4 cache-runa passed including stopped, canceled, failed
  and restarted Valkey. backend_ws.t4 ws-runa/b returned 25 (compared a successful
  response with zero). ws-runc passed with status 200: 4 handshake + 11 frame
  refusals, fragmented commands, ping, idle, 4 slow readers, restart and SSE.
- backend_mesh.t4 + parts/{supervisor,pipe,issuer,rotation}.t4: mesh-rund/e exposed
  adopted child cleanup and missing CA serial configuration. mesh-rung passed
  with empty PATH, as documented in examples/econet/shop_mesh. Local and cluster
  each checked 3 checkouts, 6 negotiations, 10 status calls and host exit via
  pidfds. Checked affine double-close refusal, two persisted jobs, failed legacy
  negotiation, 4 sender and 6 response refusals. Mutual TLS renewal, SAN, expiry,
  CRL, revocation in both directions, trust change, offline and restart passed.
- See examples/services/integrations/README.md and tetra-api/acceptance.md.
  backend_consumer.t4: fixed directory fsync (consumer-runtest-b); c passed
  in /tmp/tetra-native-sZlFU6Yi/consumer. Empty PATH, compiler copy verified,
  independent signed/offline runs, three locked builds with byte-identical offline
  executables. SHA-256 in cached, streamed, multiplexed order:
  8cb66f9874499ca9d2a92d02c8cc26aff1a57089d92037f5f88f3296e19eeb51,
  bd5b63979357980890daa281f2566b9077fa4dc154ec7e271fddd8c2beeca0de,
  d240c6bbaad7a5572023c58f716a6ac6abbd2294706c4aaffa8be3c36421e48e.
  All three live workflows passed with no application children at the probes.
  readelf -d: compiler static, composer libc, each app libssl, libcrypto, libc.
  Loader --list matched the transitive set above. No system settings changed.
- Replaced tools/backend_workspace/{check,compose}.py and testdata/selfhost/
  backend_{packages,workspace,consumer,mesh,rotation,ws,cache}.py. Private archive
  original-drivers.tar verified before removal. B12 frozen drivers stay untouched.
  Next: interactive editor and B0-B9 migration. No final gate or endurance run.

### Native editor, conditional IR and database fixtures

- testdata/selfhost/backend_editor.t4 + parts/{session,edits}.t4 replaced
  backend_editor.py. editor-runc passed three live LSP sessions with the inc4
  compiler. Verified three-file references, hover, completion, definition, two
  rename refusals, two cancellations including an unsaved change, versioned edits,
  three applied quick fixes and caller diagnostics. Ran the edited executable and
  rebuilt and served /health on the renamed API. Commands: tools/backend_workspace.
- frontend/flow.parts/{bodies,incremental} now rebase conditional targets and joins,
  Bool operands, string tokens and literal return producer PCs. No code reuse for
  branches or text fixups. runtime/files and tools/backend_workspace/check share
  generation publication that tolerates stale PID scratch names without deleting them.
  Fixed a guide line reported by pre-inc5. inc5b restored no API root IR; inc6
  restores two. Native assets, preflight, private bootstrap (identical stages 2/3):
  abac7860968fdeaab8cf36654a95d42c79c999650a0edfcd0fc2a290fbfb80b8.
- incremental-runlog-c6 passed 9 byte-identical clean/incremental pairs with both
  images executed. Includes a shifted branch and literal producer, new literal and
  changed always-inline dependency. Three diagnostic pairs for check and build,
  corrupt and interrupted files and live LSP passed. consumer-runtest-d passed
  three live integrations, signed packages and offline checks with inc6. Additional
  cold and warm incremental binaries matched in all three. main checked 35 bodies
  and restored 2 IR bodies in each; no machine-code restores on these applications.
- Native B5/B7/B8 regression drivers: backend_tool.parts/worker, backend_controls
  + heap part, backend_database + adapters part, backend_cases/records.t4 (moved
  from backend_adapters.t4src), backend_fixture + sql/identity parts. Commands
  in examples/services/tetra-api/{README,acceptance}.md. Verified backups before
  replacing backend_{signal,owned,heap,pg,transaction,adapters}.py. fmt6 passed.
  controls-runlog-c: six signal exits, four refused builds, one real scoped session
  and seven affine rejections. Allocation counts 40002, 40005 and 8200; all three
  drained to zero current and reserved. Four transfer checkpoints, peak 8052260
  bytes for 7822608 bytes of payload.
- database-runc passed two exact regenerations, eight bad schemas, repository
  success/outage and seven field errors, ten live values with fourteen conversion
  errors, sixteen HTTP requests and five terminal releases. Observed blocked
  COMMIT before timeout, then zero rows after release on this run. Verified
  discard, connection failure, PostgreSQL restart, reuse and drain. Next: repeat
  workspace measurement, remaining service and transport tests and collector.

### Native transport, benchmark and observability drivers

- workspace-runlog-6 on inc6: same 52097 lines and fixture digest. Cold/warm checks
  6185.980/596.670 ms; clean/cold/warm builds 30.945/533.466/527.612 ms. Twenty
  edits p50/p95 1120.840/1162.437 ms to checked, builds 523.995/536.439 ms,
  focused 27.966/29.247 ms after cold 28.134 ms. All 20 checked 2 and reused
  1600 rate bodies. 20 identical image comparisons, 21 focused tests, 3 matched
  failures. Content hashing still costs more than compiling the small client.
- Added disable_tickets to lib/core/tls for controlled TLS 1.3 suspension. Updated
  standard and toolchain indexes and owner pins (2e8ce1fb, c1de2e51). assets-inc7,
  pre-inc7 and boot-inc7 passed. Current private compiler SHA-256:
  a302837564922788f73cc0ae09cc232b0845de2ea92d23dde13ad29047c36ae6.
- backend_tls.t4 and parts, backend_network.t4 and parts, backend_cases/{tls,client,
  dns,transport,cancel}.t4. Replaced backend_{tls,dns,client,cancel}.py. tls-runb:
  8 exchanges over native and explicit cc links, O0/O3 and one/two workers.
  Matched duplicate epoll watch by inode, signal bits 0x4002 and peer before
  bytes (local at one, remote at two) on native. No watch or peer before input
  with one worker on cc. Four negative builds. Inspected ELF imports for all 8.
  network-rund: four held-DNS controls, Unix progress during 1 MiB blocked TLS,
  wrong identity/trust, reset, deadlines, six requests, three spans. Canceled
  DNS, connect, handshake, upload (135168/8388608 bytes), head and body, fresh 200.
- backend_front.t4 and proxy part replace backend_{origin,proxy}.py. front-rune
  passed after correcting buffer byte order and effects. 212992 bytes before
  backpressure, 13 descriptors before and after. Held origin, cancellation,
  pipelines, chunk trailers, 400/413/431 and 100-continue passed.
- backend_six.t4 plus verify and backend_fixture.parts/benchmark replace
  backend_six.py. six-runb: bound SQL persistence, clamping, dates, escaping,
  16-response pipeline, finite drain, three startup refusals and secret checks.
  Each profile 60 warm, 1800 verified, 0 errors. Finite 326/s, one worker native
  325/s, explicit cc 308/s, two workers native 309/s. Native one worker p99 us
  by frozen route order: 718, 593, 1182, 3294, 31185, 3315. JSON completed before
  unlocking World on both single-worker builds. Checked pool count and 31 large
  rows followed by JSON. Diagnostic loopback measurements only.
- backend_order.t4 and parts/{smoke,admission,lock,observe,export}, backend_tool
  worker, backend_fixture and parts/{identity,reap}, backend_api; replaced the
  Python collector with tools/backend_telemetry/{collector,record}.t4. order-rune
  passed. Stock API RSS KiB 10256/272 steady over 400 after 40. One worker, two
  leases: lock 31.540, health 32.887, independent SQL with DISCARD ALL 34.050,
  release 34.813 ms. Disconnect, timeout, replacement, queue 16+1, partial
  upload, one connection and two workers passed. Seven/nine spans; normal and
  expired drains 25.628/622.592 ms. Pressure refusal and OTLP validated. 256
  replies stalled/absent 34.073/34.668 ms. No markers in telemetry.
- Verified original-drivers.tar before removals. Frozen B12 Python sources named
  in backend_meter.inputs and recovery stay unchanged. They are not drivers for
  B0-B11. Next: native tenant workflow, recheck and record final candidate.

### Native tenant workflow and Linux clock

- Added testdata/selfhost/backend_jobs.t4 and peer and events parts. Extended backend_api
  and backend_fixture.parts/{identity,reap} for test principals, monitoring and exit checks.
  Fixed a name collision and an incorrect event cursor: acknowledgment advances it too.
  jobs-runc and jobs-run9a passed. Thirteen authentication refusals, read-only denial,
  six invalid submissions, two tenants, three overlapping writes, rollback, lost reply,
  key rotation and forced exit after delivery. Seven jobs, eight submissions, three
  lookups, six effects and one refusal. Stale acknowledgment refused. Verified linked
  traces, live SSE and replay, a 128-ID window and four slow readers. No private output.
- Added optional `build --clock-offset-ms N` to tetra-compiler/runtime/host,
  driver/command_flags and codegen/reactor. This changes initial elapsed time only
  inside the executable. Fixed a declaration collision (clock-check2). Private inc8
  passed assets, preflight and bootstrap. SHA-256:
  68edef0defd4149fc67a24212f21409241d428d8562abbba8cd7311b86d97bde.
- Ported reactor_epoch.py and reactor_reuse.py to backend_tls.parts/{reactor,guards}
  and backend_cases/{clock,descriptors,epoch,reuse,wait,signals}.t4. Saved the originals
  in original-reactor.tar. Fixed the blocking write end of the test pipe (tls-run8a
  failed, tls-run8b passed). Preserved the stock serial request override in backend_order.
  Formatted the existing effect list in backend_queue.t4; no behavior change.

### Native acceptance

HEAD and launcher hashes remain as in B0. Private Linux x64 compiler `inc9` (stages 2/3):
`b41c392b86005d0ad83b54c015ebf1b08abe711ad41428371870c96353c1eef4`.
Reviewed and regenerated standard and toolchain indexes and owner pins, in that order.
assets-inc9 passed (library aeea219b, standard 38627c3b, toolchain f032468d,
templates 892f4e6a), as did pre-inc9 and boot-inc9. The following labels refer to
private command, status and output files under `.cache/native-backend-5nOfOAMo`.
Commands are in [Running and recording the checks](#running-and-recording-the-checks).
Counts below describe live cases, not a sum of potentially overlapping checks.

#### Transport and isolated consumer

- Updated lib/core/http2/{fields,server.parts/input}.tetra and backend_h2 and h2peer.
  Validate authority or Host, methods and fragmented terminal trailers. Discard
  validated trailers without changing routing or authentication. inc9-hp2: three
  RFC requests, all 256 octets, ten invalid blocks, eviction and bounds. inc9-alpn2:
  TLS 1.3, h2 and omitted extension. inc9-http2test: existing HTTP/1 session executable.
  inc9-h2-driver: independent Tetra wire peer with fixed bytes, pre-ACK dynamic table,
  Huffman, eviction, Host and three invalid trailers. Rejected missing or HTTP/1-only
  ALPN, malformed compression, lengths and interleaving. At four sessions and four
  streams refused excess work. One worker: stream 3 completed with stream 1 still at
  zero credit. Exhausted 65535 connection bytes, then PING and one byte of credit.
  Tested SETTINGS decrease, deadlines, reset and GOAWAY before final credit. No
  pending requests or watches. No external HTTP/2 implementation or proxy.
- consumer-runtest-9a: compiler copy verified in /tmp/tetra-native-aQPfh0j3/consumer.
  Empty PATH. Inputs are the compiler and explicitly named source trees. Native
  compose, fresh lock, incremental check, independent clean and cold/warm builds
  and live runs of all three projects outside the checkout. Identical offline locks
  within each project. Each main rechecked 35 bodies and reused two IR bodies;
  24 generated bodies, no code reuse in main. Executable SHA-256 in cached,
  streamed and multiplexed order:
  `8cb66f9874499ca9d2a92d02c8cc26aff1a57089d92037f5f88f3296e19eeb51`,
  `bd5b63979357980890daa281f2566b9077fa4dc154ec7e271fddd8c2beeca0de`,
  `4c5dff2ca7599622deab32e7631eecf9b915451784b9b656a8380b5ce9a3002e`.
- Held, canceled, stopped and restarted Valkey. Verified TTL, invalidation and isolation.
  Four WebSocket handshake and eleven frame or policy refusals, ping, fragmentation,
  four slow peers and WS/SSE replay. On one HTTP/2 connection, held SQL while health
  and another tenant read finished, then RST removed the waiter before COMMIT.
  Replayed a durable job across restart and drained. No children at live service probes.
- mesh-run9a: local and cluster each ran three checkouts, six negotiations and ten
  typed status calls. Reaped one and four hosts respectively. Verified real terminal
  jobs, affine refusal, old island ABI, mTLS renewal, revocation, trust change,
  outage and restart. editor-run9a: three files and bindings, two rejected and two
  canceled renames, three fixes, edited executable and live /health.
- needed-9 and loader-9: `readelf -Wd` on 14 images plus loader `--list` on
  multiplexed. Compiler static, checker and composer libc, all three services
  and eight TLS probes libssl.so.3, libcrypto.so.3 and libc.so.6. OpenSSL's system
  dependencies include zlib, Brotli, zstd and libm; loader and vDSO supplied by OS.
  No HTTP/2 library. Procfs observations are samples, not continuous process tracing.
  Valkey warned about host overcommit; no system setting changed.

#### Compiler and workload

- Extended testdata/selfhost/backend_incremental.t4. incremental-runlog-9a: 14
  clean/incremental image pairs matched byte for byte and both ran. Three edits
  (public type, effect and inout) failed with identical check and build diagnostics.
  Checked branch relocation, inline change, literals, live LSP overlays and a layout
  change (exit 7 to 11). On a private left edit, right reported
  `checked=0 ir_reused=1 codegen=0 code_reused=1`. Root IR reused. Interrupted
  writes, truncation and a changed byte in a complete generation recovered cold
  and then reused. Only eligible bodies are cached. No whole-graph hit counted.
- swap-{cold,warm,changed,restored}: used private copies of inc8 then inc9 at
  the same path with unchanged sources, flags and cache. Right IR/code hits
  were 0/0, 1/1, 0/0 and 1/1. Both inc9 images and a clean reference matched
  and each returned the expected 11. target-{cold,warm,switch,restore}: workspace
  checks on linux-x64, linux-x64, linux-x86, linux-x64 respectively checked,
  reused, checked and checked four inputs. No x86 runtime result claimed.
- Extended backend_packages.t4 with a test-only revision. packages-runlog-9a
  and consumer-runtest-9a each observed 19 local GETs with no compiler children,
  three refusals including damaged content, two offline locks and three runs of
  four policy checks. Four pairs returned 10, 10, 11, 10 on replay, patch and
  rollback. A changed lock yielded zero IR hits.
- Extended backend_workspace.t4 to compare generated API images before and after
  regeneration and exercise the actual five-copy decoder boundary in both images.
  pre-workload-9b and workspace-runlog-9b passed. Same 40 files, 52097 lines,
  51424 synthetic. SHA-256 of ordered source paths and bytes:
  `b036399a451cb297fa4a9d946b795e4a9634eb92f9dbf6f0ec3cebc0325e11ba`.
  Cold/warm ten-entry checks 7081.695/590.180 ms. Single-client clean build
  30.214 ms; cold/warm incremental builds 808.475/557.448 ms. No speedup on
  that small build: identity hashing outweighs code generation saved.
- Twenty private edits: write-to-checked p50/p95 1130.019/1155.125 ms, incremental
  build 541.726/611.619 ms, focused test 27.650/29.156 ms (cold 27.174 ms).
  Each build checked two bodies and reused 1600 in rates. All 20 image pairs
  matched and ran; 21 live focused tests, three matching failures, generic edit,
  move/rebind, schema, permissions, flags, two damaged receipts and recovery.
  Clean and incremental adapters rejected five copies, then accepted five after
  regeneration. Prior workspace-runlog-9 also passed at p95 1202.686 ms.
  The two-second target is for edits, not clean builds.

#### Native B0–B9 regression checks on inc9

- tls-run9a: eight live exchanges (two linkers, O0/O3, one/two workers) and four
  rejected builds, plus rejection of logical time with a nonzero real offset.
  Native one worker: read watch, signal mask 0x4002 and peer before data. Explicit
  cc one worker: no watch or progress before data. Two descriptor exchanges,
  four waits, two reuses, two timers, guard pages, SIGINT and SIGTERM. Real 800 ms
  waits crossed public cycles 1 and 3 in 814.068 and 814.504 ms.
- queue-9 and clock-9 passed. scope-9-build correctly rejected a dedicated thread
  with one worker. scope-9b ran with three. cancel-tree-9b passed. million-{one,
  inline,two}-9b each validated 1000000 results, stale handles, admission and
  recovery with the outer scope open. controls-runlog-9a: six signal exits, four
  signal build refusals, seven ownership refusals and matched heap profiles.
- network-run9a: DNS controls, Unix progress during 1 MiB TLS, six requests,
  three spans, six cancellation phases and fresh 200. front-run9a: backpressure
  after 212992 bytes, 13 descriptors before/after, pipelining, trailers and limits.
  database-run9a: two regenerations, eight invalid schemas, seven field errors,
  FIFO, timeout, restart, five terminal leases, ten values, 14 conversion refusals
  and 16 HTTP requests with rollback and clean reuse.
- order-run9a: two-process RSS KiB 10260/268 steady across 400 requests after 40.
  Each process had one scheduler worker and the existing signal/timer thread.
  At one worker and two leases, lock confirmed 44.923 ms, health 46.039 ms, SQL
  47.172 ms, release 47.893 ms. With one lease SQL still waited at 118.662 ms.
  Two workers independently passed. Cancellation, timeout, overload, clean reuse,
  partial upload, trace redaction and pressure passed. Seven and nine spans.
  Drains 23.309 and 623.925 ms. 256 replies with stalled/absent telemetry in
  33.926/34.561 ms. jobs-run9a passed as recorded above.
- six-run9a: six routes, 16 pipelined replies, persistence and finite shutdown.
  Four profiles each verified 1800 replies with zero errors. Finite 247/s,
  native one worker 260/s, cc one worker 429/s and native two workers 367/s.
  Native one-worker route p99 us in fixture order: 814, 862, 1254, 2903, 45662,
  3032. Both one-worker servers returned JSON with /db locked. Loopback only.
- Scope audit: native B0–B11 drivers use Linux, procfs, libc, OpenSSL 3 for TLS,
  certificates and test identities, PostgreSQL tools for private SQL clusters
  and Valkey for RESP3. Only explicit link controls need cc. Native Tetra tools
  handle launch, generation, collection, signed local packages and testing.
  Bash, Go and Python in repository preflight, index and release tooling and the
  broader cross-platform compiler suite remain outside the application workflow.
  The Python drivers imported by `backend_meter.py:inputs` and recovery remain
  unchanged. The compiler, indexes and application have changed, so the prior
  B12 results cannot qualify this candidate.
  Do not run the historical standalone Python observation driver: its retired
  collector was replaced by the native order driver and telemetry collector.
  To recover removed originals, extract only the required members from
  original-{backend,drivers,reactor}.tar into a fresh private directory.
- Updated the service README and acceptance guide, integrations and workspace
  guides, cli-and-servers, benchmark README and clock/CLI contracts. allfmt-9b,
  diff-check-9, assets-final9 and pre-final-9 passed. No remaining fixture
  PostgreSQL, Valkey, origin or application processes at the final probe.
- Private handoff9.log: 836 scoped launcher, compiler, library, application,
  tool and fixture hashes, all rechecked. Manifest SHA-256:
  `e44d688d6e36d25226dfbfd974c24ddfd4db3c6be3cc4aecace1ce81ff5fc99a`.
  The plan is outside this manifest. Local index command after edits:
  `GRAPHIFY_MAX_WORKERS=4 GRAPHIFY_TETRA_BIN="$work/inc9"` with
  `bash scripts/tools/knowledge_graph.sh refresh`. Read `index-final9.exit`
  and `index-final9.log` before resuming. Require exit 0.
- Next unmet gate after indexing: AGENTS.md requires a commit before final
  validation. The user prohibits committing. Neither `bash scripts/dev/bootstrap.sh
  --self-host-check` nor `bash scripts/ci/test.sh` is credited. B12 remains open;
  no load or endurance run and no budget change.

### Native consumer execution and lock audit

- At resumption HEAD and all 836 handoff9 hashes matched. index-final9 passed:
  zero stale sources and index errors, CodeGraph complete. The application,
  compiler, indexes and timed workload did not change in this follow-up.
- An empty PATH and child probes alone did not rule out absolute interpreter
  paths. Added testdata/selfhost/backend_consumer.parts/executables.t4. The
  consumer driver now applies Linux Landlock file execution rules to itself
  and its children. Only the new consumer tree, x64 loader, OpenSSL, PostgreSQL
  tools, Valkey and /bin/sh are allowed. The same compiler must fail to execute
  at its original absolute path (EACCES) and run from the private copy. No
  system or user setting changes. No application dependency on Landlock.
- consumer-runtest-10b denied the original compiler but exited 1 at database
  initialization (fixture 61). Allowing the shell used internally by PostgreSQL
  initdb resolved this in 10c and 10d. No project shell command, Node.js or
  Python executable is needed. This is a file execution check, not tracing
  every syscall or restricting reads. The application probes still check
  for children and the signed registry still observes the compiler.
- Extended backend_consumer.t4 and added backend_cases/replay_test.t4. In a
  disposable local package, changing MAX_REPLAY to 127 failed the boundary
  test (1/2 passed); restoring 128 passed 2/2. Local graph locks cover manifest
  resolution, not immutable local source bytes. Removing a required parent
  grant failed resolution. Restoring the manifest reproduced the lock exactly
  (lockverify-same), passed check and ran 2/2 tests (locktest-restored).
- [Reproduction](../../examples/services/integrations/README.md#external-consumer-check):
  consumer-build-10d and consumer-runtest-10d, inc9 and a new private tree
  /tmp/tetra-native-ZXL3atck/consumer. Three stale locks each rejected check,
  build and test. Three missing io grants each prevented lock creation. All
  prior executables and locks survived. After restoration, six of six real
  tests passed via `test --require-tests`, without import overrides. All three
  live workflows and both signed offline lock versions passed. All nine
  composed/clean/incremental images matched their inc9 application hashes.
  Replayed the documented two-test command (replay-doc10); no extra cases
  counted. No test servers remained. fmt-consumer-10d passed.
- consumer-needed-10d inspected 11 ELF files with `readelf -Wd`. The copied
  compiler is static. Consumer, composer, checker and package driver require
  only libc. Each of three service drivers and services requires libc, libssl
  and libcrypto. No scripting runtime or external HTTP/2 library in these dependencies.
- handoff10.log rechecked 838 scoped hashes, manifest SHA-256
  `1cf1d75dc9dc8391280ea226f0c5613ed3ca03a66b2e06537b8dc0139a0b42b7`.
  Only the three Tetra test files above differ from handoff9. Guide and plan
  edits are outside the code manifest. Recheck assets, preflight and refresh
  the local indexes once for this change (assets-10d, pre-10d, index-10d,
  same commands and candidate as index-final9). Next unmet condition: the
  commit required by AGENTS.md before final gates remains prohibited. No B12
  workload, budget, publication or deployment change.

### Native B6 local launcher audit

- The native six-route fixture already launched the server directly. The
  documented local path still used run-local.sh and forced a system linker.
  Moved the remaining empty-setting defaults and missing-password diagnostic
  to benchmarks/techempower/tetra/native/{settings,server}.tetra. Kept the
  supervisor's existing signals, worker settings, TLS and startup protocol.
  The [local command](../../benchmarks/techempower/tetra/README.md#run-locally)
  now builds a private executable before supplying credentials, then runs
  it directly. There is no shared launcher output or compile on every start.
  Rebuild when changing sources. Container and historical Go profiling
  tooling is independent of the B6 local path and was not changed.
- Retired the matching HEAD copy of benchmarks/techempower/tetra/run-local.sh
  after comparing the private original-launcher.tar against it. To recover,
  extract that member into a fresh private directory. Original SHA-256:
  `8139eee1acd304d85522d846f8e7afa03e746645bbbf0c796be426d4342a7c9b`.
- Extended backend_six.t4 and backend_fixture.parts/benchmark.t4. six-run10a
  exposed the missing diagnostic. six-run10b passed: two refusals before
  bind, an empty bind variable with a real loopback JSON exchange, three
  existing error cases and four profiles with 1800 verified replies apiece,
  zero errors. Both single-worker controls completed JSON before SQL release.
  Native one-worker p99 us in route order: 728, 538, 1100, 1932, 12313, 3097.
  launch-doc-10 matched the tested native image byte for byte; no password
  exited 2 as required. fmt-launch-10 passed. No fixture server remained.
- handoff10b.log, 838 verified hashes, differs only in the four Tetra files
  above from handoff10.log. Digest:
  `6f7fc57da06e01195d3f50f1849f7cf8e11ab72aa95265b250fc40f9a044f933`.
  Use the assets-10d, pre-10d, diff-10d and index-10d private exit records for
  the combined changes. The next gated checks still require a commit. Do not
  change the launchers at the checkout root or resume B12.

### Scoped native validation after commit authorization

- Base defabda23. Rechecked all 838 entries of handoff10b, the inc9 image,
  assets-10d, pre-10d, diff-10d and index-10d before editing. They describe
  a mixed checkout. Reconstructed the backend changes in a private worktree
  from the base and matching pre-backend files. Kept unrelated CLI, test
  scheduler, optimizer, release, Go and local policy edits out. The B12-only
  Python harness and prior private records stay in place outside this change.
- Retained the required bounded JSON parser, process groups and compiler
  admission, supervised capture, shared output arena, input tracking, array
  checks, required-test selection and native asset tool. Verified the B6
  deletion and the new guides separately. A compiler inside a different
  checkout can find that checkout's assets. Build the private image **outside
  other source trees**. A stale digest is an error.
- Private evidence directory: `.cache/backend-final-dyCgi9VO`. Each label
  has a log and an exit file with the command. The initial reference asset
  check saw only part of the source tree under the ignored parent cache.
  Moved the isolated checkout outside that tree. Reviewed regenerated indexes
  and pins. Both generators agree. pre6 and boot6 passed. Stages 2/3 of inc6:
  `2538fff0b670eeed84e7e1977972c3461032329329c915e319401b28b92ada2a`.
  Catalog digests: library aeea219b, standard 08d8c298, toolchain cadf847a,
  templates 892f4e6a. Eight asset controls passed. The separate original
  checkout retains its own pins and both original launcher images.
- A front test sampled 13 then 12 descriptors (exit 26). The front closes
  downstream before upstream. Half-close the test origin and wait for EOF
  on both sockets before counting. Both counts were 13 on the final run.
  Rechecked all scoped Tetra formatting after seven formatting corrections,
  including the effect lists and pinned actor sources.
- c6-run-* records 25 successful driver executions, not 25 individual tests.
  The three retirement modes each checked a million jobs. TLS ran eight
  native/cc, optimization and worker combinations. The stock smoke measured
  400 requests. With one worker and two leases, health and the second SQL
  completed at 11999 and 12702 us before release at 13155 us. Rechecked
  cancellation, timeout, reuse and one-lease and two-worker controls. Six
  routes in four profiles returned 7200 verified replies with zero errors.
- HPACK vectors, ALPN, malformed frames, overload, reset and GOAWAY passed.
  Stream 3 drained with stream 1 at zero credit. Three Landlock consumers
  passed two tests each and rejected stale locks and reduced grants. The
  compiler copy matched inc6. c6-elf: 11 images; the two compiler images
  were static. Other dependencies were libc and, for six images, OpenSSL 3.
- The incremental driver compared 14 builds and three rejected edits and
  reported sibling IR and machine-code reuse. Three editor sessions passed.
  The 52097-line workspace ran 20 edits and 21 focused tests. Cold/warm
  client builds: 639411/636310 us. Check, build and focused test p95:
  1359456, 643938 and 51515 us. Signed registry: 19 local requests and
  four offline clean/incremental comparisons. Local and cluster mesh passed.
- Next: refresh the isolated indexes, verify the staged tree, commit and
  run both required gates on that tree. B12 remains open. No performance
  budget change, load run, soak or production readiness claim.

### Gate repairs on 3a2d8bc9d

- The staged scope had 167 additions, 84 modifications and the reviewed
  B6 deletion. The isolated checkout matched tree 6785dbb9. pre-index6,
  index6 and both cached whitespace checks passed before the local commit.
- gate6-selfhost reproduced an old standard catalog pin in the unbundled
  n97c seed at text_literals.mjs. That seed still built the new compiler.
  Reproduced with the original seed separately. Regenerated the tracked
  Linux x64 seed from the committed Tetra sources using that verified seed,
  `build --memory-runtime-v2 -I . tetra-compiler` and deterministic
  `gzip -n -9`. Four unbundled builds (original seed, two successive
  rebuilds and inc6) matched at 991d9d19. The new seed built the identical
  bundled inc6; the failed literal suite passed. Kept the original seed
  and receipt under the private bootstrap directory and in 3a2d8bc9d.
  No installed compiler, launcher, bootstrap check or asset rule changed.
- gate6-ci initially missed the Graphify interpreter link in the private
  sandbox. Included its installed target and the resolved local Todium
  executable. The skipped scope contract then ran and passed. The cold
  Graphify export failed one of twelve queries. The converter folds case;
  the corpus includes three distinct pairs of global identifiers that
  collide after normalization. Kept this cold graph for diagnosis.
  Resumed from the previous graph and manifest as incremental inputs,
  without its receipt or CodeGraph database. The scoped scan identified
  111 stale paths before refresh. Require current source validation and
  all twelve unmodified baseline queries. Cold indexing remains a tooling
  limitation. Neither initial gate is a pass.
- Next: repeat preflight, refresh and commit the reproducible seed and
  receipt before running both gates again in the detached checkout.

### Gate repairs on 7c2cd1612

- pre-index7, index7 and the 12 baseline queries passed before the second
  commit. gate7-selfhost failed at surface.mjs:172. The unbundled seed built
  with the stage **one** memory option failed in a forked golden command
  (MEMRT2011). Reproduced with repro7-surface. With the same source and
  default stage two settings the same check passed (plain7-surface).
- gate7-ci: 43 Python tests, the Todium contract and 12 graph queries
  passed. The Go run exited 1 with 14611 top-level passes, 685 failures
  and 153 skips; 83 package failures. The unsharded run used -p=4 and
  one test per package at a time. The next run uses a short private mount
  and disk scratch for Chromium socket length and replay path checks.
- Kept the existing launcher checks in the repository validator. They now
  verify the documented B6 executable, its settings and worker wiring.
  The Go frontend needs declarations before functions, an Int constant and
  a known target for every indirect call, even without an installed driver.
  Moved the optional calls into lib.core.http.origin. Preserved admission
  and reactor waits for the host and the independent HTTP/2 origin.
  compat8d-go: four named tests and five nested cases passed, no skips.
- The status decoder now accumulates the matching nibble at the point of
  string validation. It no longer compares decoded strings a second time.
  mesh8-go: TestServiceHistory and TestServiceTodex passed. TestServiceDeploy
  and TestServiceMesh still fail: the old Go generator in
  cli/internal/econet/wire.go emits value1 again in the same function for
  the next method. Leave that generator unchanged under the Tetra-only rule.
  c8b-run-mesh passed locally and in cluster mode: three checkouts, six
  negotiations and ten status calls each, plus renewal and outage recovery.
- Regenerated the isolated and mixed pins separately. Native and reference
  checks agree. Isolated standard cfa0b281, toolchain ed5ae142. pre8 and
  boot8 passed. inc8 stages 2/3 and the independent seed rebuild agree:
  `db1d7772e5f50fcfd6a8e029242e085b3181e2f76fabdbcb80eedc25f66e95ff`.
  s8-seed1 uses the original seed and --memory-runtime-v2. Repeated
  `build -I . tetra-compiler` without bundling for s8-seed2, 3 and 4.
  These matched at 41b242c2. Verified deterministic gzip, literal tests,
  surface, modules and workspace. The bootstrap gate still checks stage one.
- c8-run-* passed 25 drivers, including three million-job retirement
  modes, all eight TLS combinations, lock and permissions checks, three
  Landlock consumers (2/2 tests each), three editor sessions and 14 matching
  incremental builds. An unchanged sibling reused both IR and code. c8-elf:
  11 images, two static compilers, nine using libc and six using OpenSSL 3.
  HTTP/2 stream 3 completed while stream 1 had no credit. The stock smoke
  measured 400 requests. On one worker and two leases, health and peer SQL
  completed at 14050 and 14732 us before release at 15233 us. Six benchmark
  routes across four profiles returned 7200 verified responses, zero errors.
- 52097 lines, 20 edit comparisons and 21 focused tests. Cold and warm
  builds took 644197 and 639561 us. Check, build and focused test p95
  were 1499764, 645371 and 37924 us. No change to B12 or its budgets.
- Next: recheck the scoped pins, preflight and indexes, commit, then run
  both final gates in the private checkout. Keep the independent Go
  failures visible, including absent release schemas, absent selfhostrt
  sources and stale generated filenames already present in the base.

<!-- next-check -->
