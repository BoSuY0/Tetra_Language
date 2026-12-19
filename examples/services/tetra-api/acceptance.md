# Opt-in Linux x64 acceptance

Run from the repository root. Use a private disposable work directory with space for
PostgreSQL, a free loopback port range and executable tmpfs for the clean consumer.
Never point a fixture at an existing cluster. No internet access is required.
See the [application guide](README.md) and [optional transports](../integrations/README.md).

## Native B0–B11

Use an unprivileged account with readable per-process procfs. The native drivers
use system OpenSSL 3 for TLS and test keys, PostgreSQL 18 with pg_stat_statements
and Valkey for the cache fixture. Install the tools in `/usr/bin`. No external
HTTP/2 stack, Node.js or Python is needed. Only the explicit `--linker cc`
comparison needs a system C toolchain. Keep logs, keys, databases and outputs
in private directories. Check exit status after each command.

For a changed checkout, follow the [asset procedure](../../../tools/native_assets/README.md)
first. Preflight and bootstrap are repository maintenance steps. A consumer with
a matching native compiler does not need them.

```sh
umask 077
mkdir -p .cache
work=$(mktemp -d "$PWD/.cache/backend-XXXXXXXX")
env PATH='' ./tetra build -I tetra-compiler -I . tools/native_assets/main.t4 -o "$work/assets"
env PATH='' "$work/assets"
bash scripts/ci/preflight-fast.sh
bash scripts/dev/bootstrap.sh --self-host -o "$work/cc"
cc="$work/cc"
```

Select one driver at a time from the repository root. Use absolute paths. Each
driver reserves a new subdirectory, so choose a fresh directory on reruns.

```sh
driver=order
env PATH='' "$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost -l ssl -l crypto \
    -o "$work/$driver-test" "testdata/selfhost/backend_$driver.t4"
env -i PATH='' "$work/$driver-test" "$cc" "$work"
```

- `tls`: separate native and cc links at O0/O3, one and two workers, real
  readiness, descriptor reuse, clock boundaries, stack guards and signals.
- `network`: held DNS, Unix and TCP progress, TLS and HTTP cancellation.
- `front`: forwarding windows, pipelining, deadlines and client disconnect.
- `database`: asynchronous queries, leases, transactions and generated adapters.
- `order`: two-process smoke, SQL lock, cancellation, timeout and reuse. One
  worker and two leases by default, then one lease and two workers as separate
  controls. Also runs pressure, tracing, collector loss and signal drain checks.
  Pass `TETRA_API_SOAK_REQUESTS=400` after `env -i` to override the serial count
  (100–2000). This is not an endurance run.
- `jobs`: authentication, tenant isolation, replay, recovery and slow subscribers.
- `six`: six benchmark routes, native and cc controls and pool limits.

See [workspace and editor](../../../tools/backend_workspace/README.md#reproduce),
[external consumer and HTTP/2](../integrations/README.md#external-consumer-check),
[mesh](../../econet/shop_mesh/README.md) and the controls command below.

## B12 only: freeze once per series

The separate frozen load and recovery series still require Python 3.14 with
cryptography and cgroup v2. Its inputs and limits are independent of the native
drivers above. Do not resume an interrupted soak or substitute a RAM control
for the disk result.

Use `backend_load.py` with the same compiler and directory every time. Check the exit
code after each command. If any input changes, start a new series. Do not reuse the
database from another run. The command creates a new database and short-lived test
identity for each invocation. SIGINT stops the driver and runs fixture cleanup. Do not
count an interrupted run toward an endurance interval.

```sh
suite=testdata/selfhost/backend_load.py
series="$work/series"
python3 -B "$suite" "$cc" "$series" freeze
python3 -B "$suite" "$cc" "$series" probe
python3 -B "$suite" "$cc" "$series" million
python3 -B "$suite" "$cc" "$series" load
python3 -B "$suite" "$cc" "$series" soak
```

The freeze step builds both native images with one worker, records the environment and
hashes all inputs to the driver. Keep the freeze and every individual output directory.
The timed profiles, probe, million run and recovery test use PostgreSQL with page
checksums, full-page writes, synchronous commit and fsync enabled. WAL uses
`fdatasync`. On Btrfs the fixture needs `chattr` and `lsattr` to disable
copy-on-write for **only the new empty WAL directory**. The filesystem does not
checksum that directory's data. PostgreSQL still checks its WAL. No mount or global
setting changes. Use persistent local storage to include real commit I/O.
The probe is a short fixture check only. Other commands run actual load. Do not change
the clock, use a replayed trace or substitute the probe. Allow at least 24 hours plus
30 minutes and setup time. The load generator and local HTTPS peer share one event
loop. The native front and origin each run as one process. All HTTP traffic goes through
the front. No diagnostic or username in the logs is a bearer token.

## Workload

Start with two authenticated tenants and one committed job each. Warm up with 2000
requests. Check every HTTP result, including full JSON content, the operation's tenant,
and the expected denial for cross-tenant reads. Refresh test access tokens per cycle.
Validate each submitted job against the actual outbound operation, tenant and payload,
then reconcile counts in PostgreSQL. Sample once per second, at saturation and at each
drain. Fail any gap above two intervals. Absolute latency includes client scheduling
delay on the paced profiles. The peer implements both apply and lookup. A retry or
reconciliation fails normal traffic even if it eventually repairs the durable state.

- Eight clients use keep-alive. Every 200 requests include 80 health checks, 70 names,
  45 greetings, three job reads, one denial and one durable submission. A closed loop
  submits the next operation only after the previous result on that lane.
- **million:** ten closed-loop windows of 100000 requests each. Count cancellations and
  forced overload separately. They never fill out a missing success sample.
- **load:** 30 real minutes. Each minute runs 40 s at 100/s, then 15 s at 400/s,
  followed by drain and quiet time.
- **soak:** a separate 24 hours with the same cycle at 20/s and 80/s. No accumulator
  merges interrupted runs. Repeat the forced lock, cancellation and saturation checkpoint
  in the first cycle and every hour.
- At the checkpoint, cancel a confirmed blocked replay. Verify session disposal. Hold
  two more replays, send 20 SQL requests to fill the 16 wait places, validate the
  explicit excess refusals and make progress on health. Release the lock. Check for
  leaked leases, missing outcomes, dirty sessions, missing resets and open descriptors.

## Reading the evidence

`frozen.json` binds the compiler, assets, images, inputs, resource settings and budgets.
Each run has an `inputs` digest, `phases.jsonl` and `samples.jsonl`. Durations are seconds,
route percentiles are milliseconds, memory is KiB, and each resource pair is RSS and
open descriptors. PostgreSQL RSS sums the postmaster and children, so shared pages can
count more than once. The driver includes the peer. Read measured SQL calls separately
from the number of offers. The six tracked statements exclude setup, monitoring,
transaction boundaries and session resets. The final worker report includes claims and
returns. A missing report, checksum mismatch or nonzero exit fails the run.

If drain fails, compare `drain_failure` with the server counters. The four values in
`attempts` are outbox rows, unfinished rows, retried rows and the highest attempt number.
SQL execution time alone excludes some commit and network delays. After 100 ms waiting
for a submission, `slow_write` records PostgreSQL state, wait type, event, operation
class and query age in milliseconds. No query strings are recorded. Do not treat a
diagnostic run as acceptance.

Use capped allocations and the measured warm set to interpret RSS. The probe warms
about 10 MiB at the origin and less than 1 MiB at the front. The 32-client server keeps
4 KiB heads and a 1 KiB body per request, plus handler buffers. There are two TLS
database sessions and one outbound worker. Allow 32 MiB at the origin and 8 MiB at
the front, including allocator and library overhead. Loaded drift after drain may not
exceed 2 MiB and 512 KiB respectively. Reject sustained growth across four intervals.
The driver plus peer gets 256 MiB and PostgreSQL 1 GiB. The recovery deadline is
four seconds. Reject p99 above 100 ms on health, 150 ms on names or greetings and
250 ms on authenticated operations. These are local fixture budgets, not a service
level agreement.

## Recovery

Keep these runs separate from response-time measurements. Use the same frozen images
and compiler. The cache, observation and transport fixtures compile their own variants.
The cache variant uses the locked local package. The base origin needs none of them.

```sh
python3 -B testdata/selfhost/backend_recovery.py "$cc" "$series"
```

Run the [focused Valkey fixture](../integrations/README.md#resp3) and native
`network`, `order` and `database` drivers separately. To exercise owned sessions, negative
compilations, signal handling and allocator accounting on the private compiler:

```sh
env PATH='' "$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/controls-test" testdata/selfhost/backend_controls.t4
env -i PATH='' "$work/controls-test" "$cc" "$work"
```

The recovery fixture interrupts a blocked query before stopping the private database.
It checks health, failed readiness, clean reconnect, replay and tenant isolation.
It holds claim and acknowledgment SQL independently. Peer outage ends only after an
attempt is durable. The peer must see lookup before apply. A separate jobs test kills
the origin after apply and before acknowledgment. Never retry an unknown write under
a new key. Verify job state, outbox generation and committed event sequence together.
Disconnect while waiting for a lease, during two locked statements and after the server
has entered COMMIT. Reconcile again after immediate database shutdown and WAL replay.
Start with an admission limit below warm RSS to verify refusal before checkout. Restart
with the normal limit, read the original jobs and verify that replay adds no effect.

## Linux x64 reference measurement

The [verification log](../../../docs/plans/2026-12-19-tetra-backend.md#verification-log)
records the exact candidate and private evidence directories, including failed runs.
The following results use b12b (compiler SHA-256 prefix `86ff3a83ee1e`), native linking,
run12g (WAL `open_datasync`), an i9-14900HX with 32 CPUs, Linux 7.3.0-4-cachyos, PostgreSQL 18.6
and OpenSSL 3.6.5. Shared host, no CPU quota, 37439627264-byte cgroup memory ceiling.
Do not compare these figures with a different input digest or a remote database.

The closed loop validated 1000000 requests in 161.205 s including drain and injections.
That is 6203.30 requests/s overall. There were 600000 matching foreground SQL calls,
including 5000 submissions. All measured writes finished. The 5000 denials returned
the expected empty 404. Normal traffic had no errors, timeouts or overload responses.
The eight separate overload refusals and two cancellations were intentional.

| Route | Requests | p50 ms | p95 ms | p99 ms |
| --- | ---: | ---: | ---: | ---: |
| Health | 400000 | 0.172 | 0.356 | 0.582 |
| Names | 350000 | 1.777 | 2.823 | 3.936 |
| Greetings | 225000 | 1.774 | 2.948 | 3.969 |
| Job read | 15000 | 2.078 | 3.191 | 4.352 |
| Cross-tenant denial | 5000 | 2.038 | 3.234 | 4.435 |
| Submission | 5000 | 3.642 | 16.723 | 21.244 |

Pool use reached two leases and 16 waiters. Shutdown returned all 612350 grants with
zero watches. The longest drain took 155 ms. The separate serial smoke measured
400 requests with no sampled or final RSS growth in either process.

| Component | Warm KiB | Peak KiB | Drained KiB | Peak FDs | Drained FDs |
| --- | ---: | ---: | ---: | ---: | ---: |
| Native origin | 10280 | 10824 | 10304 | 34 | 16 |
| Native front | 268 | 340 | 268 | 49 | 13 |
| PostgreSQL sum | 209936 | 240544 | 232016 | 316 | 300 |
| Driver and HTTPS peer | 38156 | 44764 | 44764 | 39 | 21 |

The driver retains per-route histograms through the last checkpoint. The database
keeps pages and relation files open. Check the two server processes against their
drained limits separately. This request-count result does not establish endurance.
The run12g timed load failed in minute nine. Submission p99 was 446.109 ms in that
40-second phase (20 writes), above the 250 ms limit. The driver did not start its soak.

### Disk-backed series with fdatasync

The run12h freeze uses the same binaries and thresholds. It records the new WAL
setting and an extra slow-write observer. Treat it as a separate series. One million
requests passed in 202.560 s (4936.82/s). There were 999813 reused connections and
no wrong replies, timeouts or unexpected refusals. All 5000 measured submissions
finished. The two cancellations and eight refusals were separate fault injections.

| Route | p50 ms | p95 ms | p99 ms |
| --- | ---: | ---: | ---: |
| Health | 0.191 | 0.498 | 2.011 |
| Names | 1.976 | 4.394 | 8.157 |
| Greetings | 1.987 | 4.429 | 8.212 |
| Job read | 2.352 | 5.374 | 9.399 |
| Cross-tenant denial | 2.353 | 5.511 | 9.666 |
| Submission | 4.232 | 20.241 | 33.342 |

The pool reached two leases and 16 waiters. All 612563 grants were returned, with
zero watches after shutdown. Peak RSS in KiB and peak open descriptors were 11008/34
at the origin, 344/49 at the front, 237120/310 across PostgreSQL and 47228/39 for
the driver and peer. Origin RSS rose 24 KiB after drain; front RSS was unchanged.
Both returned to the warm descriptor counts of 16 and 13 respectively.

**Timed load failed.** After 11 full cycles and the next steady phase, 114000
responses had correct contents. In the last 40 seconds, p99 for the 20 submissions
was 596.185 ms. PostgreSQL reported a COMMIT waiting on WalSync at 100, 203, 305,
407 and 510 ms, while the other connection served work. Health p99 was 3.624 ms.
With 20 samples, nearest-rank p99 includes the slowest response. Do not average away
this violation or disable synchronous commit. There is no endurance pass for this series.

The separate recovery test confirmed WAL replay after an immediate stop. Three jobs,
three terminal acknowledgments and six events survived. The service returned all 27
grants, canceled four of 21 requests and left no watches. Testing admission below the
warm RSS rejected work before SQL. A normal restart preserved all three results.

### Separate RAM-backed PostgreSQL control

To isolate disk wait time, repeat the same five commands with a new series on private
executable tmpfs. For example, after setting `umask 077`:

```sh
ram=$(mktemp -d /dev/shm/tetra-backend-XXXXXXXX)
series="$ram/control"
python3 -B "$suite" "$cc" "$series" freeze
python3 -B "$suite" "$cc" "$series" probe
python3 -B "$suite" "$cc" "$series" million
python3 -B "$suite" "$cc" "$series" load
python3 -B "$suite" "$cc" "$series" soak
```

Run the commands individually. Stop after any failed command. Verify that only
`filesystem` and `private_wal_no_cow` differ from the disk manifest. Keep the
compiler, native binaries, WAL settings, traffic and limits identical. Archive the
manifest and numeric reports privately before the temporary volume disappears.
PostgreSQL still performs the transactions and calls fdatasync. The database, WAL,
fixture binaries and raw samples now live in volatile memory. Database RSS does not
include all bytes stored in tmpfs. This control cannot pass the disk gate or prove
survival of host power loss.

On this host the ram12i million-request control passed in 161.374 s with 6196.78
validated responses/s. Its submission p99 was 4.900 ms. A new database then served
300000 requests over 1800.093 s. All 1500 measured writes finished. The front and
origin returned to 13 and 16 descriptors. No unexpected errors, timeouts or refusals
occurred. All 201885 grants were returned. The longest of 36 drains took 154.9 ms.

| 30-minute control | Steady p50/p95/p99 ms | Burst p50/p95/p99 ms |
| --- | --- | --- |
| Health | 1.600 / 2.918 / 3.443 | 1.105 / 1.865 / 2.429 |
| Names | 3.359 / 4.636 / 5.333 | 1.768 / 2.694 / 3.320 |
| Greetings | 2.646 / 3.950 / 4.734 | 1.738 / 2.688 / 3.394 |
| Job read | 3.138 / 4.334 / 4.938 | 2.109 / 3.040 / 3.496 |
| Cross-tenant denial | 3.055 / 4.269 / 5.266 | 2.085 / 3.039 / 3.619 |
| Submission | 3.813 / 5.131 / 5.799 | 2.726 / 3.617 / 4.353 |

**Endurance incomplete.** The separate 24-hour RAM control was stopped on request
after 46 complete cycles. It was not restarted. The completed windows accounted for
92000 requests, including 460 expected denials. The last complete drain had two
idle leases, zero borrowers or waiters, and 472 acknowledged jobs including warm-up.
The final partial window had 93 offers. There is no terminal endurance report.
Do not count these minutes toward a later run. Neither the disk timing gate nor
the 24-hour gate passed.

## Decisions for this workload

Keep the following choices deferred. Each would need a new comparison or a requirement
outside this fixture. One successful configuration cannot establish that another is slower.

- **Thread per core.** A blocked transaction previously delayed both peers. One worker now
  serves both with two leases. A second worker is a control. Before adding affinity and
  routing, measure p99, per-core locality and queue fairness under skewed tenant traffic.
- **Shared ownership.** One owner can return a clean lease while another is blocked.
  The single-lease control limits SQL concurrency. A reference count would add cross-core
  traffic without protecting mutable state. Compare bounded messages and snapshots first
  if ownership transfer dominates a measured profile.
- **io_uring.** The observed long database wait was WAL synchronization. An additional
  kernel interface would still need cancellation, stale-handle tests and an epoll fallback.
  Profile reactor CPU separately before comparing backends under equal semantics.
- **Async dynamic dispatch.** A typed repository callback supplies both the greeting
  implementation and the test replacement. The host owns suspension. Require two live
  implementations that must switch at runtime before changing receiver and capture rules.
- **Derivation and macros.** Repeated generation produced identical adapters. Eight bad
  schemas failed. Compiler support would couple schema versions to expansion rules.
  First demonstrate an unmappable record with stable public metadata.
- **NATS or Kafka.** The SQL outbox survived a process kill after a peer effect. A broker
  would add independent retention, redelivery and operations. If consumers must fan out
  across processes, measure replay, duplicate effects and lag during a consumer outage.
- **gRPC.** Typed EcoNet handled the local job status contract and old peers. HTTP/2
  interoperability alone does not verify gRPC. Require a foreign-language RPC client
  before adding schemas, generated bindings, deadlines, trailers and cancellation tests.
- **COPY or LISTEN/NOTIFY.** Sent individual bound writes and read bounded pages. Bulk
  framing or long-lived listener leases would compete with two sessions. Compare a
  real bulk import or measure required wake latency, including a missed notification
  and a reconnection with durable catch-up.
- **Uploads and compression.** Requests have a 1 KiB body cap. Oversized inputs failed;
  transport saturation needs no multipart parser. Require a larger application payload
  before adding multipart and codec state. Bound decoded bytes and expansion work.
- **Time zones.** The conversion tests use explicit offsets. There is no local recurring
  schedule. A zone database needs versioning and updates. Pin it and test repeated and
  skipped local times when such scheduling becomes a requirement.
- **Regex.** Segment matching identified job IDs and rejected malformed paths. There is
  no search language. Require patterns beyond routing and measure worst-case long input
  time and space before adopting an engine.
- **Password login.** The application verifies local test identities with key rotation.
  Thirteen unauthenticated cases failed closed. Local password storage would require a
  credential lifecycle and resource limits. If needed, test an established Argon2id
  provider, concurrency limits, upgrade and recovery with disposable accounts.
