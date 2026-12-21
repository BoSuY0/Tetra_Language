# Tetra backend implementation goal

Open the repository root in T3 Code. Copy the command below as one message.
The command contains 4,000 ASCII characters including `/goal ` and internal LF line breaks.
The Markdown fence and final line break are not part of the command.

[Full implementation plan](2026-12-19-tetra-backend.md)

```text
/goal Implement the full Linux x64 backend plan in docs/plans/2026-12-19-tetra-backend.md.
Read AGENTS.md and the plan first. Deliver B0 through B12 in order, including working code,
tests, documentation and measured results. Do not stop at a design, a demo or the first
successful milestone. Use examples/services/tetra-api as the reference application.

Start with the current checkout. The self-hosted cutover is recorded as complete. Verify the
launchers, local edits, native assets and actual build inputs. Preserve unrelated work. Use a
private compiler candidate when sources change. Reuse the existing scheduler, reactor, TLS,
HTTP sessions, PostgreSQL client and pool. Test the native -l ssl -l crypto path separately
from --linker cc. Prove actual suspension and peer progress. Do not bypass linker, ownership,
capability or effect checks.

First reproduce the current request ordering. Hold a real PostgreSQL transaction using a
fixture lock. With one scheduler worker per service process and two database connections,
prove that /health and another SQL request both succeed before the lock is released. Test
cancellation, timeout and clean lease reuse. Repeat with one connection and two workers as
separate controls. Preserve the two-process smoke and all six native benchmark routes.
Do not hide a blocked event loop by adding threads or processes.

Bound active work, buffers, queues and pool waits. Reclaim retired future storage without
invalidating observable results. Test stale handles, clock boundaries and a million jobs
while a scope stays open. Implement nonblocking TCP, Unix sockets, TLS, HTTP and PostgreSQL
with shared deadlines, fair admission, backpressure and deterministic cleanup. Keep DNS,
connection setup, session reset and retries from blocking unrelated requests.

Give application authors typed errors, scoped resources, transactions, streaming HTTP,
routing and generated JSON/SQL adapters. Keep raw pointers, unsafe code, syscalls and manual
event loops out of handlers. Build the tenant job workflow with local authentication,
idempotent writes, an outbox, background work, a local HTTPS peer and resumable events.
Verify isolation, recovery and duplicate delivery. Add structured logs, metrics, tracing,
diagnostics and graceful shutdown. Never log credentials or private payloads.

Complete workspace navigation, safe rename, incremental checks, cache invalidation and
reproducible package use. Deliver the B11 cache, WebSocket, HTTP/2 and typed EcoNet
integrations with local peers. Keep the base application independent of optional packages.
Evaluate every deferred decision against real evidence. Do not mandate Arc, thread-per-core,
async dyn, macros, io_uring or a broker without a demonstrated need.

Work sequentially. Use project tools and at most four compiler processes. Start with focused
tests, retain private logs and exit codes, confirm actual test counts and rerun failures
after repairs. Follow asset pinning, preflight, index and final gate rules. Preserve existing
checks. Never count a skip, dry run, mock or source-only check as runtime evidence.

Run B12 on a consistent candidate. Freeze workloads and budgets before comparisons. Verify
one million mixed requests, a 30-minute load test, a separate 24-hour soak and fault recovery.
Record tail latency, throughput, errors, memory, descriptors, queue depth and pool state.
Keep sensitive artifacts private. Use disposable local dependencies and test identities only.

Track each step, changed files, commands, results and next unmet check in the plan. Resume
after interruptions from verified evidence. Resolve ordinary failures without waiting for
approval. Do not commit, push, publish, deploy, use production credentials, incur charges or
transfer private data. If a required gate needs permission, finish all independent work and
report the exact blocker. Mark the goal complete only when all required checks pass.
Report measured outcomes, deferred decisions and remaining limits.
```
