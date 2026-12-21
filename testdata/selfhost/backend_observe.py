"""Trace failures, pressure rejection, exporter backpressure and both signal drains."""

from contextlib import ExitStack
import http.client
import json
import os
from pathlib import Path
import signal
import socket
import subprocess as sp
import sys
import tempfile
import time

from backend_order import build, check, child, line, postgres, snapshot


MARK = "marker-NEVER-EXPORT"
PARENT = "00-bc226584864234284049627656972319-1234567890abcdef-01"
EXPORT = Path("tools/backend_telemetry/collector.py").resolve()


def begin(addr, value=None, path="/health", trace=PARENT):
    conn = http.client.HTTPConnection(*addr, timeout=3)
    headers = {"traceparent": trace, "Authorization": "Bearer " + MARK}
    if value is None:
        conn.request("GET", path, headers=headers)
    else:
        headers["Content-Type"] = "application/json"
        conn.request("POST", "/names", json.dumps({"name": value}), headers)
    return conn


def end(conn, status=200):
    try:
        with conn.getresponse() as response:
            body = response.read()
            check(response.status == status, f"{response.status}, wanted {status}")
            if status >= 400:
                check(not body, "error leak")
            return body
    finally:
        conn.close()


def metrics(addr):
    data = end(begin(addr, path="/metrics")).decode()
    check(MARK not in data and PARENT[3:35] not in data, "metric leak")
    return {k: int(v) for k, v in (s.split() for s in data.splitlines() if not s.startswith("#"))}


def hold(addr, control, observe):
    control("BEGIN; SELECT id FROM fixture FOR UPDATE")
    conn = begin(addr, "held")
    deadline = time.monotonic() + 0.6
    while observe("SELECT count(*) FROM pg_stat_activity WHERE wait_event_type='Lock'") != "1":
        check(time.monotonic() < deadline, "no blocked transaction")
    return conn


def drain(sock):
    events = []
    while True:
        data = sock.recv(1024)
        check(MARK.encode() not in data, "marker in log")
        row = json.loads(data)
        events.append(row)
        if row.get("event") == "drain":
            check(row["active"] == row["watches"] == 0, "leaked request or watch")
            check(row["grants"] == row["returned"] and row["grants"] > 0, "lease leak")
            check(row["finished"] + row["canceled"] == row["admitted"], "accounting")
            print(row)
            return events


def shutdown(root, port, secret, control, observe, expired):
    with ExitStack() as stack:
        logs = stack.enter_context(socket.socket(socket.AF_INET, socket.SOCK_DGRAM))
        logs.settimeout(2)
        logs.bind(("127.0.0.1", 0))
        env = dict(TETRA_API_LOCAL="1", TETRA_DB_PORT=port, TETRA_DB_CONNECTIONS="2",
                   TETRA_TRACE_PORT=str(logs.getsockname()[1]))
        name = "deadline" if expired else "normal"
        server = stack.enter_context(child(root, name, ["./backend"], env, secret))
        check(line(server, 8) == "ready", "backend startup")
        front = stack.enter_context(child(root, name + "-front", ["./front"], {}))
        addr = "127.0.0.1", int(line(front))
        end(begin(addr, path="/ready"))
        end(begin(addr, MARK))
        end(begin(addr, "", trace="malformed"), 400)
        stalled = hold(addr, control, observe)
        during = metrics(addr)
        check(during["tetra_active"] == during["tetra_pool_held"] == 1, "lease gauge")
        check(during["tetra_live_tasks"] == 1 and during["tetra_rss_kib"] > 0 and
              during["tetra_descriptors"] > 0, "missing process metrics")
        end(begin(addr, MARK))
        if expired:
            end(stalled, 503)
            control("COMMIT; SELECT 1")
            stalled = hold(addr, control, observe)
        table = Path(f"/proc/{server.pid}/net/unix")
        def listeners():
            return {s.split()[6] for s in table.read_text().splitlines()
                    if "00010000" in s and s.endswith("backend.sock")}

        def owned():
            for fd in Path(f"/proc/{server.pid}/fd").iterdir():
                try:
                    yield os.readlink(fd).removeprefix("socket:[").removesuffix("]")
                except FileNotFoundError:
                    continue

        bound = listeners().intersection(owned())
        check(len(bound) == 1, "expected a private listener")
        start = time.monotonic()
        front.send_signal(signal.SIGTERM)
        server.send_signal(signal.SIGINT)
        if not expired:
            # Wait for the kernel to remove the private listener before releasing SQL.
            while listeners() & bound:
                check(time.monotonic() - start < 0.4, "listener not stopped")
            control("COMMIT; SELECT 1")
            check(json.loads(end(stalled)) == {"name": "held"}, "drain lost accepted response")
        else:
            try:
                stalled.getresponse()
                raise RuntimeError("deadline should drop incomplete response")
            except (http.client.RemoteDisconnected, ConnectionResetError):
                stalled.close()
            control("COMMIT; SELECT 1")
        check(server.wait(timeout=2) == front.wait(timeout=2) == 0, "shutdown status")
        elapsed = time.monotonic() - start
        check(elapsed < 1.4 and (not expired or elapsed >= 0.55), "shutdown deadline")
        rows = drain(logs)
        report = rows[-1]
        check(report["deadline"] == expired and report["canceled"] == int(expired), "cause")
        spans = rows[:-1]
        check(any(r["status"] == 400 and r["parent"] == "0" * 16 for r in spans), "bad parent")
        status = 503 if expired else 200
        request = next(r for r in spans if r["kind"] == 1 and r["status"] == status)
        sql = next(r for r in spans if r["kind"] == 2 and r["parent"] == request["span"])
        check(sql["status"] == status and sql["trace"] == request["trace"] == PARENT[3:35] and
              request["parent"] == PARENT[36:52], "SQL span lost trace")
        print(name, len(spans), "spans", round(elapsed * 1000, 2), "ms",
              "fds", during["tetra_descriptors"], "rss", during["tetra_rss_kib"])
        (root / "backend.sock").unlink()


def pressure(root, port, secret):
    env = dict(TETRA_DB_PORT=port, TETRA_RSS_LIMIT_KIB="1")
    with child(root, "pressure", ["./backend"], env, secret) as p:
        addr = "127.0.0.1", int(line(p, 8))
        end(begin(addr))
        end(begin(addr, path="/ready"), 503)
        end(begin(addr, MARK), 503)
        m = metrics(addr)
        check(m["tetra_rejected_total"] == 1 and m["tetra_pool_queued_total"] == 0, "pressure")
        p.terminate()
        check(p.wait(timeout=2) == 0, "pressure exit")


def export(root, port, secret):
    with socket.socket() as receiver, ExitStack() as stack:
        receiver.bind(("127.0.0.1", 0))
        receiver.listen(1)
        receiver.settimeout(2)
        cmd = [sys.executable, "-B", EXPORT, "--http-port", str(receiver.getsockname()[1])]
        collector = stack.enter_context(child(root, "collector", cmd, {}))
        udp = int(line(collector))
        env = dict(TETRA_DB_PORT=port, TETRA_TRACE_PORT=str(udp))
        server = stack.enter_context(child(root, "export", ["./backend"], env, secret))
        addr = "127.0.0.1", int(line(server, 8))
        end(begin(addr, MARK))
        sock = stack.enter_context(receiver.accept()[0])
        sock.settimeout(2)
        data = stack.enter_context(sock.makefile("rb"))
        check(data.readline().startswith(b"POST /v1/traces "), "OTLP path")
        headers = http.client.parse_headers(data)
        raw = data.read(int(headers["Content-Length"]))
        check(MARK.encode() not in raw, "payload leak")
        span = json.loads(raw)["resourceSpans"][0]["scopeSpans"][0]["spans"][0]
        check(span["traceId"] == PARENT[3:35] and span["name"] == "postgres.transaction", "OTLP")
        sock.sendall(b"HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}")
        blocked = stack.enter_context(receiver.accept()[0])
        blocked.settimeout(2)
        check(blocked.recv(4) == b"POST", "second span missing")
        # Leave the exporter blocked on its independent peer. Also test no listener.
        before = snapshot(server)
        for state in ("stalled", "absent"):
            if state == "absent":
                collector.terminate()
                collector.wait(timeout=1)
            start = time.monotonic()
            for _ in range(256):
                end(begin(addr))
            took = time.monotonic() - start
            check(took < 2, "blocked on receiver")
            print(state, "256 responses", round(1000 * took, 2), "ms")
        after = snapshot(server)
        check(after["fds"] <= before["fds"] + 1, "export descriptor leak")
        check(after["rss_kib"] < before["rss_kib"] + 512, "unbounded export queue")
        server.terminate()
        check(server.wait(timeout=2) == 0, "export exit")


def run(cc, root, includes):
    build(cc, root, 1, includes)
    with postgres(root) as (port, secret, control, observe):
        control("CREATE TABLE fixture(id int); INSERT INTO fixture VALUES(1); SELECT 1")
        shutdown(root, port, secret, control, observe, False)
        shutdown(root, port, secret, control, observe, True)
        pressure(root, port, secret)
        export(root, port, secret)
        for path in root.glob("*.log"):
            data = path.read_bytes()
            check(secret not in data and MARK.encode() not in data, "secret or marker in output")
        print("marker scan passed")


if __name__ == "__main__":
    os.umask(0o077)
    work = Path(tempfile.mkdtemp(dir=sys.argv[2], prefix="observe-")).resolve()
    print(work, flush=True)
    run(Path(sys.argv[1]).resolve(), work, sys.argv[3:])
