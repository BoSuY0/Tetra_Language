"""Frozen budgets, response accounting and resource sampling for the opt-in profiles."""

from collections import Counter, defaultdict
import hashlib
import json
import math
import os
from pathlib import Path
import platform
import subprocess as sp
import time

from backend_order import WAL_SYNC, check, filesystem

# Latency from scheduled offer (closed loop: actual start), through body verification.
LIMITS = dict(health=100, names=150, greetings=150, read=250, denied=250, submit=250)
RSS = dict(origin=32768, front=8192, postgres=1048576, driver_and_peer=262144)
FDS = dict(origin=64, front=96, postgres=1024, driver_and_peer=128)
DRIFT = dict(origin=2048, front=512)
PROFILES = {
    "probe": (2, 0, 0),
    "million": (10, 0, 0),
    "load": (30, 100, 400),
    "soak": (1440, 20, 80),
}
WARM = 2000
RECOVERY = 4
CLIENTS = 8
SAMPLE = 1
CLOCK = time.monotonic


def sha(file):
    return hashlib.sha256(file.read_bytes()).hexdigest()


def digest(items):
    encoded = json.dumps(items, sort_keys=True).encode()
    return hashlib.sha256(encoded).hexdigest()


def inputs(cc):
    # Include the complete driver and its imported fixtures. Changes invalidate old freezes.
    fixtures = Path(__file__).parent
    paths = [fixtures / f"backend_{name}.py" for name in (
        "load", "meter", "order", "jobs", "transport", "events", "observe", "peer")]
    paths += [Path("tetra-compiler/runtime") / f for f in ("standard.index", "toolchain.index")]
    app = Path("examples/services/tetra-api")
    paths.extend(app.glob("*.t4"))
    paths.extend((app / "main.parts").glob("*.t4"))
    paths.append(app / "migrations/001_jobs.sql")
    group = Path("/sys/fs/cgroup") / Path("/proc/self/cgroup").read_text().strip()[4:]
    ceilings = {}
    for key in ("cpu.max", "memory.max"):
        limits = {p.read_text().strip() for d in (group, *group.parents)
                  if d.is_relative_to("/sys/fs/cgroup") and (p := d / key).is_file()}
        check(limits, "missing cgroup limit " + key)
        ceilings[key] = sorted(limits)
    return dict(compiler=sha(cc), sources={str(f): sha(f) for f in sorted(paths)},
                kernel=platform.release(), cpu=sorted(os.sched_getaffinity(0)),
                ceilings=ceilings,
                pg=sp.check_output(["postgres", "-V"], text=True).strip(),
                openssl=sp.check_output(["openssl", "version"], text=True).strip(),
                python=platform.python_version())


def freeze(cc, directory):
    directory.mkdir(mode=0o700)
    spec = dict(inputs=inputs(cc), profiles=PROFILES, warm=WARM, clients=CLIENTS,
                latency_ms=LIMITS, peak_kib=RSS, fds=FDS, drained_kib=DRIFT,
                recover_seconds=RECOVERY, sample_seconds=SAMPLE, workers=1,
                pool=2, waiters=16, slots=32, header=4096, body=1024,
                db="disposable pg_stat_statements, TLS 1.3, SCRAM, idle tx 10s, statement 5s",
                filesystem=filesystem(directory),
                private_wal_no_cow=filesystem(directory) == "btrfs",
                durability="fsync, synchronous_commit, full_page_writes, checksums, " + WAL_SYNC,
                slow_write_probe_ms=100,
                mix="per 200: health 80, names 70, greetings 45, read 3, denied 1, submit 1",
                timing="40s steady, 15s burst, 5s quiet; million: 10x100000 closed loop",
                target="linux-x64", images={})
    for program, source, flags in (("origin", "main", ["-l", "ssl", "-l", "crypto"]),
                                   ("front", "front", ["--runtime", "builtin"])):
        cmd = [cc, "build", "--target", "linux-x64", *flags, "--actor-workers=1", "-O2",
               "-o", directory / program, "examples/services/tetra-api/" + source + ".t4"]
        print(*cmd, flush=True)
        sp.run(cmd, check=True, env={"PATH": ""}, timeout=30)
        spec["images"][program] = sha(directory / program)
    path = directory / "frozen.json"
    path.write_text(json.dumps(spec, indent=2, sort_keys=True) + "\n")
    print("freeze", path, sha(path), spec["images"])


def verify(cc, directory):
    check(directory.stat().st_mode & 0o077 == 0, "require private profile directory")
    path = directory / "frozen.json"
    spec = json.loads(path.read_text())
    check(filesystem(directory) == spec["filesystem"], "profile filesystem changed")
    check(inputs(cc) == spec["inputs"], "profile inputs changed; freeze a new series")
    for program in ("origin", "front"):
        check(sha(directory / program) == spec["images"][program], "binary changed")
    return sha(path)


def percentile(hist, percentage):
    rank = math.ceil(hist.total() * percentage / 100)
    for ms, n in sorted(hist.items()):
        rank -= n
        if rank <= 0:
            return ms / 1000
    raise RuntimeError("missing latency data")


class Counts:
    def __init__(self):
        self.offers = Counter()
        self.codes = defaultdict(Counter)
        self.latency = defaultdict(Counter)
        self.reused = 0

    def record(self, route, start, status):
        self.codes[route][status] += 1
        elapsed = max(1, math.ceil((CLOCK() - start) * 1_000_000))
        self.latency[route][elapsed] += 1

    def merge(self, batch):
        self.offers.update(batch.offers)
        self.reused += batch.reused
        for key in batch.offers:
            self.codes[key].update(batch.codes[key])
            self.latency[key].update(batch.latency[key])

    def summary(self, elapsed):
        def row(key, n):
            codes = self.codes[key]
            times = self.latency[key]
            check(codes.total() == n == times.total(), "unexplained operation")
            return dict(n=n, codes=dict(codes), rps=round(n / elapsed, 2),
                        errors=codes["error"], timeouts=codes["timeout"], rejected=codes[503],
                        **{f"p{p}": percentile(times, p) for p in (50, 95, 99)})

        return dict(offers=self.offers.total(), reuse=self.reused, elapsed=elapsed,
                    rps=round(self.offers.total() / elapsed, 2),
                    routes={k: row(k, n) for k, n in self.offers.items()})

    def validate(self, result):
        check(self.reused > self.offers.total() * 0.9, "insufficient keep-alive")
        for route, limit in LIMITS.items():
            row = result["routes"][route]
            check(row["n"] > 0 and row["p99"] <= limit, f"{route} p99 above {limit} ms")
            check(set(row["codes"]) == {404 if route == "denied" else 200}, route)


def usage(pid):
    proc = Path("/proc") / str(pid)
    stats = (proc / "smaps_rollup").read_text().splitlines()
    rss = next(int(s.split()[1]) for s in stats if s.startswith("Rss:"))
    return rss, len(list((proc / "fd").iterdir()))


def database(pid):
    path = Path(f"/proc/{pid}/task/{pid}/children")
    samples = [usage(pid)]
    for name in path.read_text().split():
        try:
            samples.append(usage(int(name)))
        except (FileNotFoundError, ProcessLookupError):
            # A disconnected session may disappear after enumeration.
            continue
    return tuple(map(sum, zip(*samples)))


class Monitor:
    def __init__(self, directory, pg, processes):
        self.pg, self.processes = pg, processes
        self.start = CLOCK()
        self.observed = self.start
        self.count, self.longest = 0, 0
        self.peak = {}
        self.base = {}
        self.drain = []
        self.samples = directory / "samples.jsonl"
        self.report = directory / "phases.jsonl"

    def save(self, kind, **data):
        event = dict(t=round(CLOCK() - self.start, 4), kind=kind, **data)
        with self.report.open("a") as f:
            print(json.dumps(event), file=f)

    def sample(self, phase, m, drain=False):
        stats = {name: usage(proc.pid) for name, proc in self.processes.items()}
        stats["driver_and_peer"] = usage(os.getpid())
        stats["postgres"] = database(self.pg)
        point = dict(t=round(CLOCK() - self.start, 4), phase=phase, rss_fds=stats, metrics=m)
        now = CLOCK()
        if self.count:
            self.longest = max(self.longest, now - self.observed)
            check(self.longest <= 2 * SAMPLE, "missing resource sample")
        self.observed = now
        self.count += 1
        with self.samples.open("a") as f:
            print(json.dumps(point), file=f)
        for k, (rss, fds) in stats.items():
            before = self.peak.get(k, (0, 0))
            self.peak[k] = max(before[0], rss), max(before[1], fds)
            check(0 < rss <= RSS[k] and 0 < fds <= FDS[k], k + " capacity exceeded")
        check(0 <= m["active"] <= m["active_peak"] <= 32, "work capacity")
        check(0 <= m["pool_waiters"] <= m["pool_queue_peak"] <= 16, "queue capacity")
        check(0 <= m["pool_held"] <= 2 and 0 <= m["subscribers"] <= 4, "pool capacity")
        if drain:
            self.drain.append(stats)
            if not self.base:
                self.base = stats
            for k, delta in DRIFT.items():
                check(stats[k][1] == self.base[k][1], k + " descriptor leak")
                check(stats[k][0] - self.base[k][0] <= delta, k + " drained drift")
                # Reject continuing growth above 128 KiB over four equal drain intervals.
                last = [s[k][0] for s in self.drain[-5:]]
                if len(last) == 5 and last[-1] - last[0] > 128:
                    check(not all(b > a for a, b in zip(last, last[1:])), k + " sustained growth")
        return stats
