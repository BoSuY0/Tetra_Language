"""Opt-in Linux acceptance. The probe cannot satisfy a load or duration gate."""

import argparse
import asyncio
from collections import Counter, defaultdict
from contextlib import ExitStack
import json
import os
from pathlib import Path
import socket
import tempfile
import time
import uuid

from backend_jobs import Identity, migrate
from backend_meter import (CLIENTS, CLOCK, Counts, Monitor, PROFILES, RECOVERY, SAMPLE,
                           WARM, freeze, usage, verify)
from backend_order import WAL_SYNC, check, child, line, postgres
from backend_transport import identity

HEALTH = {"ok": True}
WAIT = "SELECT count(*) FROM pg_stat_activity WHERE wait_event_type='Lock'"
IDLE = ("SELECT count(*) FROM pg_stat_activity WHERE application_name='' "
        "AND usename='tetra_api' AND state='idle' AND xact_start IS NULL")
STATEMENTS = (
    "SELECT $1::text",
    "SELECT $1::text AS name, $2::int AS copies, $3::text AS note",
    "SELECT * FROM jobs.read($1::int,$2::uuid)",
    "SELECT * FROM jobs.submit($1::int,$2::text,$3::jsonb,$4::text)",
    "SELECT * FROM jobs.claim()",
    "SELECT jobs.finish($1::uuid,$2::int,$3::int)",
)
KEYS = ("names", "greetings", "read", "submit", "claim", "finish")


def queries(sql):
    fields = ",".join(f"coalesce(sum(calls) FILTER (WHERE query='{q}'),0)" for q in STATEMENTS)
    result = sql("SELECT " + fields + " FROM pg_stat_statements")
    return Counter(dict(zip(KEYS, map(int, result.split("|")), strict=True)))


def request(path, data=None, token=None, key=None):
    method = "GET" if data is None else "POST"
    head = f"{method} {path} HTTP/1.1\r\nHost: localhost\r\n"
    if token:
        head += f"Authorization: Bearer {token}\r\n"
    if key:
        head += f"Idempotency-Key: {key}\r\n"
    body = b""
    if data is not None:
        body = json.dumps(data, separators=(",", ":")).encode()
        head += f"Content-Type: application/json\r\nContent-Length: {len(body)}\r\n"
    return head.encode() + b"\r\n" + body


class Stream:
    def __init__(self, addr):
        self.addr, self.writer = addr, None

    async def close(self):
        if self.writer:
            self.writer.close()
            await self.writer.wait_closed()
            self.writer = None

    async def send(self, payload):
        reused = self.writer is not None
        if reused and (CLOCK() - self.opened > 15 or CLOCK() - self.last > 1.25):
            await self.close()
            reused = False
        if not self.writer:
            self.reader, self.writer = await asyncio.open_connection(*self.addr, limit=8192)
            self.opened = CLOCK()
        self.writer.write(payload)
        await self.writer.drain()
        self.last = CLOCK()
        return reused

    async def receive(self):
        head = (await self.reader.readuntil(b"\r\n\r\n")).split(b"\r\n")
        check(head[0].startswith(b"HTTP/1.1 "), "invalid response")
        code = int(head[0].split()[1])
        sizes = [int(h.split(b":")[1]) for h in head if h.lower().startswith(b"content-length:")]
        check(len(sizes) == 1 and 0 <= sizes[0] <= 4096, "response size")
        data = await self.reader.readexactly(sizes[0])
        if any(h.lower() == b"connection: close" for h in head):
            await self.close()
        return code, data


async def once(addr, payload):
    conn = Stream(addr)
    async with asyncio.timeout(3):
        try:
            await conn.send(payload)
            return await conn.receive()
        finally:
            await conn.close()


async def metrics(addr):
    code, text = await once(addr, request("/metrics"))
    check(code == 200, "missing metrics")
    return {k.removeprefix("tetra_"): int(v) for k, v in
            (s.split() for s in text.decode().splitlines() if not s.startswith("#"))}


class Peer:
    def __init__(self):
        self.effects = {}
        self.errors = self.active = self.peak = 0
        self.lookups = Counter()
        self.failures = Counter()

    async def handle(self, reader, writer):
        self.active += 1
        self.peak = max(self.peak, self.active)
        try:
            async with asyncio.timeout(2):
                head = await reader.readuntil(b"\r\n\r\n")
                lookup = head.startswith(b"POST /lookup HTTP/1.1\r\n")
                check(lookup or head.startswith(b"POST /apply HTTP/1.1\r\n"), "delivery")
                check(b"authorization:" not in head.lower(), "credential forwarded")
                size, = (int(h.split(b":")[1]) for h in head.split(b"\r\n")
                         if h.lower().startswith(b"content-length:"))
                check(0 < size <= 1800, "peer cap")
                row = json.loads(await reader.readexactly(size))
                op = row["operation"]
                check(set(row) == {"operation", "tenant", "job"}, "envelope")
                check(self.active == 1, "overlapping calls")
                effect = (row["tenant"], row["job"])
                status = b"200 OK"
                if lookup:
                    if op in self.effects:
                        check(self.effects[op] == effect, "changed operation")
                        self.lookups["applied"] += 1
                    else:
                        status = b"404 Not Found"
                        self.lookups["absent"] += 1
                else:
                    check(op not in self.effects, "duplicate delivery")
                    self.effects[op] = effect
                writer.write(b"HTTP/1.1 " + status +
                             b"\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
                await writer.drain()
        except Exception as error:
            self.errors += 1
            self.failures[type(error).__name__] += 1
        finally:
            self.active -= 1
            writer.close()


class Trace(asyncio.DatagramProtocol):
    def __init__(self):
        self.done = asyncio.get_running_loop().create_future()

    def datagram_received(self, data, addr):
        if data.startswith(b'{"event":"drain"') and not self.done.done():
            self.done.set_result(json.loads(data))


class Series:
    def __init__(self, addr, monitor, peer, ctl, sql):
        self.addr, self.meter, self.peer = addr, monitor, peer
        self.ctl, self.sql = ctl, sql
        self.users = Identity()
        self.next_id = self.total = self.validated = 0
        self.inflight = {}
        self.phase = "warm"
        self.seed = {}
        self.refresh()
        self.waves = []
        self.aggregate = Counter()
        self.distributions = defaultdict(Counts)
        self.duration = Counter()
        self.sql_work = Counter()
        self.interruptions = Counter()

    def refresh(self):
        self.token = {t: self.users.issue(t) for t in (7, 8)}

    def submit(self, i, tenant):
        data = {"message": f"fixture-{i}", "priority": 1}
        return request("/v1/jobs", data, self.token[tenant], f"write-{i}"), data

    def posted(self, reply, tenant, body):
        check(set(reply) == {"id", "position", "state"} and reply["position"] > 0, "write")
        check(reply["state"] == "pending" and uuid.UUID(reply["id"]).version == 4, "job result")
        check(reply["id"] not in self.inflight, "nonunique operation")
        self.inflight[reply["id"]] = (tenant, body)
        self.total += 1

    async def prepare(self):
        for t in (7, 8):
            payload, data = self.submit(-t, t)
            code, reply = await once(self.addr, payload)
            check(code == 200, "seed")
            job = json.loads(reply)
            self.posted(job, t, data)
            self.seed[t] = dict(job, state="done")

    def offer(self, i):
        # A coprime stride spreads signatures and writes across each 200 offers.
        n = (i * 73) % 200
        if n < 80:
            return "health", request("/health"), HEALTH, 0
        if n < 150:
            data = {"name": f"name-{i}"}
            return "names", request("/names", data), data, 0
        if n < 195:
            greeting = {"name": f"g-{i}", "copies": i % 4 + 1, "note": None}
            return "greetings", request("/greetings", greeting), greeting, 0
        tenant = 7 + ((i // 200 + n) % 2)
        if n == 199:
            write, item = self.submit(i, tenant)
            return "submit", write, item, tenant
        target = self.seed[tenant]
        owner = 15 - tenant if n == 198 else tenant
        read = request("/v1/jobs/" + target["id"], token=self.token[owner])
        return ("denied" if n == 198 else "read"), read, target, tenant

    async def write_response(self, stream):
        # Capture transient WAL/lock waits before the query disappears. Use the
        # existing observer, never include a query body or parameter in evidence.
        async with asyncio.TaskGroup() as group:
            reply = group.create_task(stream.receive())
            while not reply.done():
                done, _ = await asyncio.wait([reply], timeout=.1)
                if not done:
                    state = self.sql(
                        "SELECT coalesce(string_agg(concat_ws('/',state,wait_event_type,"
                        "wait_event,CASE WHEN query='COMMIT' THEN 'commit' "
                        "WHEN query LIKE '%jobs.submit%' THEN 'submit' ELSE 'other' END,"
                        "(extract(epoch FROM clock_timestamp()-query_start)*1000)::int),"
                        "';'),'-') FROM pg_stat_activity WHERE application_name='' "
                        "AND usename='tetra_api' AND backend_type='client backend'")
                    self.meter.save("slow_write", phase=self.phase, sessions=state)
        return reply.result()

    async def lane(self, bucket, lane, total, start, rate):
        stream = Stream(self.addr)
        try:
            for j in range(lane, total, CLIENTS):
                due = start + j / rate if rate else CLOCK()
                if rate:
                    await asyncio.sleep(max(0, due - CLOCK()))
                route, data, expected, tenant = self.offer(self.next_id + j)
                bucket.offers[route] += 1
                try:
                    async with asyncio.timeout(3):
                        bucket.reused += await stream.send(data)
                        if route == "submit":
                            code, raw = await self.write_response(stream)
                        else:
                            code, raw = await stream.receive()
                        if route == "denied":
                            check(code == 404 and not raw, "tenant disclosure")
                        else:
                            check(code == 200, f"{route}: status {code}")
                            value = json.loads(raw)
                            if route == "submit":
                                self.posted(value, tenant, expected)
                            else:
                                check(value == expected, f"wrong {route} response")
                    bucket.record(route, due, code)
                except BaseException as failure:
                    outcome = "timeout" if isinstance(failure, TimeoutError) else "error"
                    bucket.record(route, due, outcome)
                    raise
        finally:
            await stream.close()

    async def window(self, label, count, rate=0):
        self.phase = label
        start = CLOCK()
        bucket = Counts()
        before = queries(self.sql)
        try:
            async with asyncio.TaskGroup() as group:
                for i in range(CLIENTS):
                    group.create_task(self.lane(bucket, i, count, start, rate))
        finally:
            duration = CLOCK() - start
            stats = bucket.summary(duration)
            executed = queries(self.sql) - before
            self.meter.save("responses", phase=label, sql=dict(executed), **stats)
        self.next_id += count
        bucket.validate(stats)
        check(stats["offers"] == count, "lost offers")
        for route in ("names", "greetings", "submit", "read"):
            expected = bucket.offers[route] + (bucket.offers["denied"] if route == "read" else 0)
            check(executed[route] == expected, f"{route} actual SQL count {executed[route]}")
        if label != "warm":
            self.validated += count
            self.aggregate.update(bucket.offers)
            self.distributions[label].merge(bucket)
            self.duration[label] += duration
            self.sql_work.update(executed)
            self.waves.append(stats)
        if rate:
            check(duration <= count / rate + 0.5, "fell behind scheduled load")
            await asyncio.sleep(max(0, count / rate - duration))
        return stats

    async def sample(self):
        while True:
            self.meter.sample(self.phase, await metrics(self.addr))
            await asyncio.sleep(SAMPLE)

    async def checkpoint(self, label):
        start = CLOCK()
        self.phase = label
        while CLOCK() - start < RECOVERY:
            m = await metrics(self.addr)
            if (m["active"] == m["pool_waiters"] == m["pool_held"] == 0 and
                    m["pool_idle"] == 2 and m["pool_grants_total"] == m["pool_returns_total"] and
                    m["job_acknowledged_total"] == self.total and self.sql(IDLE) == "2" and
                    not self.peer.active):
                # Let the metrics socket retire before sampling the closed-connection baseline.
                await asyncio.sleep(.015)
                processes = self.meter.processes
                if self.meter.base and any(usage(p.pid)[1] != self.meter.base[k][1]
                                           for k, p in processes.items()):
                    continue
                break
            await asyncio.sleep(.02)
        else:
            self.diagnose(m)
            raise RuntimeError("recovery deadline")
        check(CLOCK() - start < RECOVERY, "checkpoint exceeded recovery budget")
        if self.peer.errors or self.peer.lookups or self.peer.effects != self.inflight:
            self.diagnose(m)
        check(not self.peer.lookups, "unexpected reconciliation under normal load")
        check(not self.peer.errors and self.peer.effects == self.inflight, "effect mismatch")
        check(m["job_deferred_total"] == 0 and m["job_claims_total"] == self.total, "worker")
        check(m["admitted_total"] == m["finished_total"] + m["canceled_total"], "active leak")
        state = self.sql("SELECT count(*) FROM jobs.job j JOIN jobs.outbox o USING(id,tenant) "
                         "WHERE j.state='done' AND o.finished IS NOT NULL AND o.attempt=1")
        change = self.sql("SELECT count(*) FROM jobs.change")
        check(int(state) == self.total and int(change) == self.total * 2, "durable count")
        resources = self.meter.sample(label, m, drain=label != "seed")
        self.meter.save("checkpoint", phase=label, rss_fds=resources, metrics=m,
                        writes=self.total, seconds=round(CLOCK() - start, 4))
        self.peer.effects.clear()
        self.inflight.clear()
        return m

    def diagnose(self, m):
        # Capture aggregate failure evidence before teardown. No SQL values or job IDs.
        fields = ",".join(f"coalesce(max(max_exec_time) FILTER (WHERE query='{q}'),0)"
                          for q in STATEMENTS)
        durations = self.sql("SELECT " + fields + " FROM pg_stat_statements")
        attempts = self.sql("SELECT count(*), count(*) FILTER (WHERE finished IS NULL), "
                            "count(*) FILTER (WHERE attempt > 1), max(attempt) FROM jobs.outbox")
        self.meter.save("drain_failure", metrics=m, writes=self.total,
                        deliveries=len(self.peer.effects), failures=dict(self.peer.failures),
                        lookups=dict(self.peer.lookups), sql=dict(queries(self.sql)),
                        max_sql_ms=dict(zip(KEYS, map(float, durations.split("|")), strict=True)),
                        attempts=attempts)

    async def expect_locks(self, n):
        stop = CLOCK() + 0.7
        while int(self.sql(WAIT)) != n:
            check(CLOCK() < stop, "failed to confirm SQL suspension")
            await asyncio.sleep(.005)

    async def pressure(self):
        # A committed, idempotent replay can be interrupted without creating a new job.
        self.phase = "injected"
        replay, _ = self.submit(-7, 7)
        before = await metrics(self.addr)
        start = CLOCK()
        hold = ("BEGIN; SELECT tenant FROM jobs.stream WHERE tenant=7 FOR UPDATE")
        check(self.ctl(hold) == "7", "row lock")
        victim = Stream(self.addr)
        await victim.send(replay)
        await self.expect_locks(1)
        await victim.close()
        await self.expect_locks(0)
        self.ctl("COMMIT; SELECT 1")
        after = await self.checkpoint("canceled")
        check(after["canceled_total"] == before["canceled_total"] + 1, "cancel not observed")
        check(after["pool_discards_total"] > before["pool_discards_total"], "dirty session")
        self.meter.save("cancel", route="submit", seconds=CLOCK() - start, count=1)
        self.interruptions["canceled"] += 1
        self.phase = "injected"
        counts = Counts()

        async def issue(label, query, expected):
            counts.offers[label] += 1
            began = CLOCK()
            code, raw = await once(self.addr, query)
            if label == "names" and code == 503:
                check(not raw, "error body")
            else:
                check(code == 200 and json.loads(raw) == expected, "admitted work lost")
            counts.record(label, began, code)

        started = CLOCK()
        check(self.ctl(hold) == "7", "overload lock")
        async with asyncio.TaskGroup() as group:
            for _ in range(2):
                group.create_task(issue("submit", replay, self.seed[7]))
            await self.expect_locks(2)
            for i in range(20):
                body = {"name": f"pressure-{i}"}
                group.create_task(issue("names", request("/names", body), body))
            stop = CLOCK() + .6
            while counts.codes["names"][503] < 4:
                check(CLOCK() < stop, "overload not explicit")
                await asyncio.sleep(.005)
            await issue("health", request("/health"), HEALTH)
            held = await metrics(self.addr)
            self.meter.sample("saturated", held)
            check(held["pool_waiters"] == 16 and self.sql(WAIT) == "2", "lost queue or holder")
            self.ctl("COMMIT; SELECT 1")
        refused = counts.codes["names"][503]
        check(4 <= refused <= 5, "unexpected admission count")
        self.interruptions["overload"] += counts.offers.total()
        self.interruptions["refused"] += refused
        self.meter.save("pressure", **counts.summary(CLOCK() - started))
        await self.checkpoint("released")

    async def run(self, name):
        await self.prepare()
        await self.checkpoint("seed")
        await self.window("warm", WARM)
        await self.checkpoint("warm")
        baseline = queries(self.sql)
        cycles, steady, burst = PROFILES[name]
        start = CLOCK()
        utc = time.time()
        for index in range(cycles):
            at = CLOCK()
            self.refresh()
            if steady:
                await self.window("steady", 40 * steady, steady)
                await self.window("burst", 15 * burst, burst)
            else:
                await self.window("closed", 100000 if name == "million" else 2000)
            await self.checkpoint("quiet")
            if index == 0 or (index + 1) % (60 if name == "soak" else cycles) == 0:
                await self.pressure()
            if steady:
                self.phase = "quiet"
                check(CLOCK() - at < 59.5, "no quiet interval")
                await asyncio.sleep(max(0, 60 - (CLOCK() - at)))
            if not steady or (index + 1) % 5 == 0:
                print(name, index + 1, self.validated, round(CLOCK() - start, 3), flush=True)
        wall, seconds = time.time() - utc, CLOCK() - start
        expected = cycles * (steady * 40 + burst * 15) if steady else (
            1000000 if name == "million" else 4000)
        check(self.validated == expected, "incomplete profile")
        check(not steady or min(wall, seconds) >= 60 * cycles, "short run")
        width = 2 if steady else 1
        for a, b in zip(self.waves[:width], self.waves[-width:]):
            check(a["offers"] == b["offers"], "unequal traffic")
            self.meter.save("comparison", early=a, late=b)
        for phase, dist in self.distributions.items():
            self.meter.save("distribution", phase=phase, **dist.summary(self.duration[phase]))
        database = queries(self.sql) - baseline
        check(database["finish"] == self.aggregate["submit"], "unaccounted SQL acknowledgments")
        check(self.meter.count >= int(seconds / (2 * SAMPLE)), "insufficient resource evidence")
        summary = dict(profile=name, seconds=seconds, wall=wall, offered=self.validated,
                       validated=self.validated, rps=self.validated / seconds,
                       samples=self.meter.count, longest_gap=self.meter.longest,
                       mix=dict(self.aggregate), injected=dict(self.interruptions),
                       sql_during_normal=dict(self.sql_work), all_sql=dict(database),
                       writes_including_warmup=self.total,
                       peaks=self.meter.peak, peer_peak=self.peer.peak,
                       warm=self.meter.base, drained=self.meter.drain[-1])
        self.meter.save("summary", **summary)
        print(json.dumps(summary), flush=True)


async def run(root, directory, name):
    loop = asyncio.get_running_loop()
    packet, trace = await loop.create_datagram_endpoint(Trace, local_addr=("127.0.0.1", 0))
    peer = Peer()
    days = 2 if name == "soak" else 1
    context = identity(root, "peer-ca", days=days)
    server = await asyncio.start_server(peer.handle, "127.0.0.1", 0, limit=4096, backlog=4,
                                        ssl=context, ssl_handshake_timeout=2)
    try:
        async with server:
            with ExitStack() as cleanup:
                cluster = postgres(root, True, days=days, profile=True)
                port, password, ctl, sql = cleanup.enter_context(cluster)
                durability(sql)
                check(ctl("CREATE EXTENSION pg_stat_statements; SELECT 1") == "1", "tracking")
                migrate(ctl)
                pg = int((root / "db/postmaster.pid").read_text().splitlines()[0])
                processes = {}
                meter = Monitor(root, pg, processes)
                series = Series(None, meter, peer, ctl, sql)
                env = dict(TETRA_API_LOCAL="1", TETRA_DB_PORT=port, TETRA_DB_CONNECTIONS="2",
                           TETRA_PEER_PORT=str(server.sockets[0].getsockname()[1]),
                           TETRA_TRACE_PORT=str(packet.get_extra_info("sockname")[1]),
                           **series.users.public("ab"))
                for program in ("origin", "front"):
                    args = [str(directory / program)]
                    owner = program == "origin"
                    proc = cleanup.enter_context(child(root, program, args,
                                                       env if owner else {},
                                                       password if owner else None))
                    processes[program] = proc
                    output = line(proc, 10)
                    if owner:
                        check(output == "ready", "origin startup")
                    else:
                        series.addr = ("127.0.0.1", int(output))
                async with asyncio.TaskGroup() as group:
                    samples = group.create_task(series.sample())
                    try:
                        await series.run(name)
                    finally:
                        samples.cancel()
                for program in ("front", "origin"):
                    proc = processes[program]
                    proc.terminate()
                    check(proc.wait(timeout=2) == 0, "exit " + program)
                report = await asyncio.wait_for(trace.done, 2)
                meter.save("final", **report)
                extra = series.interruptions
                total = 2 + WARM + series.validated + extra["overload"] + extra["canceled"]
                check(report["admitted"] == total and report["canceled"] == extra["canceled"]
                      and report["finished"] == total - extra["canceled"], "accounting")
                check(not report["deadline"] and not report["watches"] and not report["active"]
                      and report["grants"] == report["returned"], "final drain")
                print("terminal", report)
    finally:
        packet.close()


def durability(sql):
    settings = ("fsync", "synchronous_commit", "full_page_writes", "data_checksums",
                "wal_sync_method")
    result = sql("SELECT " + ",".join(f"current_setting('{s}')" for s in settings))
    check(result == "on|on|on|on|" + WAL_SYNC, "wrong durability settings")
    print("database", result, flush=True)


if __name__ == "__main__":
    os.umask(0o077)
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("compiler", type=Path)
    cli.add_argument("series", type=Path)
    cli.add_argument("profile", choices=["freeze", *PROFILES])
    args = cli.parse_args()
    directory = args.series.resolve()
    cc = args.compiler.resolve()
    if args.profile == "freeze":
        freeze(cc, directory)
    else:
        signature = verify(cc, directory)
        work = Path(tempfile.mkdtemp(dir=directory, prefix=args.profile + "-"))
        (work / "inputs").write_text(signature + "\n")
        print(work, signature, flush=True)
        asyncio.run(run(work, directory, args.profile))
        check(verify(cc, directory) == signature, "series changed")
