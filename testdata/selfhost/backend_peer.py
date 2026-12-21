"""Independent local HTTPS peer. The fixture records only stable operation identities."""

from collections import Counter
from contextlib import contextmanager
import http.client
import json
import re
import socket
import time

from backend_order import check
from backend_transport import identity


class Peer:
    def __init__(self, root, listener):
        self.context = identity(root, "peer-ca")
        self.listener = listener
        listener.bind(("127.0.0.1", 0))
        listener.listen(2)
        listener.settimeout(4)
        self.port = str(listener.getsockname()[1])
        self.applied = {}
        self.submissions = Counter()
        self.lookups = Counter()
        self.traces = {}

    @contextmanager
    def request(self):
        with self.listener.accept()[0] as sock:
            sock.settimeout(3)
            with self.context.wrap_socket(sock, server_side=True) as tls, tls.makefile("rb") as f:
                method, path, version = f.readline(256).split()
                check(method == b"POST" and path in (b"/lookup", b"/apply"), "operation")
                check(version == b"HTTP/1.1", "protocol")
                fields = http.client.parse_headers(f)
                check("authorization" not in fields, "forwarded credentials")
                n = int(fields["content-length"])
                check(0 < n <= 1800, "bounded request")
                body = json.loads(f.read(n))
                operation = body["operation"]
                tenant = body["tenant"]
                check(set(body) == {"operation", "job", "tenant"}, "envelope")
                parent = fields["traceparent"]
                check(re.fullmatch(r"00-[a-f0-9]{32}-[a-f0-9]{16}-01", parent), "trace")
                first = self.traces.setdefault(operation, (tenant, parent[3:35]))
                check(first == (tenant, parent[3:35]), "trace changed between deliveries")
                if path == b"/apply":
                    self.submissions[operation] += 1
                else:
                    self.lookups[operation] += 1
                yield tls, path, body

    def apply(self, body):
        before = self.applied.setdefault(body["operation"], body["tenant"])
        check(before == body["tenant"], "idempotence key crossed tenants")

    @staticmethod
    def reply(tls, code):
        tls.sendall(f"HTTP/1.1 {code} Fixture\r\nConnection: close\r\n"
                    "Content-Length: 0\r\n\r\n".encode())


def until(sql, test, expected, limit=2):
    deadline = time.monotonic() + limit
    while sql(test) != expected:
        check(time.monotonic() < deadline, "durable state did not converge")


def exercise(work, pg, secret, users, sql, serve, call):
    user = users.issue(1)
    second = users.issue(2)
    complete = "SELECT count(*) FROM jobs.outbox WHERE finished IS NOT NULL"
    with socket.socket() as sock, socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sink:
        sink.settimeout(2)
        sink.bind(("127.0.0.1", 0))
        peer = Peer(work, sock)
        opts = dict(TETRA_PEER_PORT=peer.port, TETRA_DB_CONNECTIONS="1",
                    TETRA_TRACE_PORT=str(sink.getsockname()[1]))
        with serve(work, "crash", pg, secret, users, **opts) as (addr, process):
            with peer.request() as (tls, path, body):
                check(path == b"/apply", "first attempt")
                first = body["operation"]
                peer.apply(body)
                # The peer committed but the worker did not see a reply.
                check(call(addr, user, path="/health") == {"ok": True}, "blocked health")
                check(len(call(addr, user)) == 2, "database held across HTTPS")
                process.kill()
                check(process.wait(timeout=2) == -9, "crash injection")
        check(sql(complete) == "0", "unexpected ack before restart")
        with serve(work, "restart", pg, secret, users, **opts) as (addr, _):
            for _ in range(4):
                with peer.request() as (tls, path, body):
                    operation = body["operation"]
                    if operation == first:
                        check(path == b"/lookup", "retry without reconciliation")
                    else:
                        check(path == b"/apply", "unexpected replay")
                        peer.apply(body)
                    peer.reply(tls, 200)
            until(sql, complete, "4")
            check(len(peer.applied) == 4 and peer.submissions[first] == 1, "duplicate effect")
            check(sql("SELECT count(*) FROM jobs.job WHERE state='done'") == "4", "results")
            check(sql("SELECT jobs.finish(id,1,2) FROM jobs.outbox WHERE attempt=2") == "f",
                  "stale ack")
            check(call(addr, second)[0]["state"] == "done", "tenant result")
            payload = {"message": "private-job-marker", "priority": 2}
            for label, code, expected in (("retry", 503, "done"), ("refuse", 400, "failed"),
                                          ("lost", 0, "done")):
                item = call(addr, user, "peer-" + label, payload)
                op = item["id"]
                with peer.request() as (tls, path, body):
                    check(path == b"/apply" and body["operation"] == op, "operation mismatch")
                    check(body["job"] == payload, "payload mismatch")
                    if code:
                        peer.reply(tls, code)
                    else:
                        peer.apply(body)
                if code != 400:
                    with peer.request() as (tls, path, body):
                        check(path == b"/lookup" and body["operation"] == op, "missing lookup")
                        peer.reply(tls, 200 if op in peer.applied else 404)
                if code == 503:
                    with peer.request() as (tls, path, body):
                        check(path == b"/apply" and body["operation"] == op, "changed operation")
                        peer.apply(body)
                        peer.reply(tls, 200)
                    check(peer.submissions[op] == 2, "duplicate delivery not exercised")
                until(sql, "SELECT state FROM jobs.job WHERE operation='peer-" + label + "'",
                      expected)
                check(call(addr, user, path="/v1/jobs/" + op)["state"] == expected, "job state")
            check(len(peer.applied) == 6, "wrong effect count")
            check(sum(peer.submissions.values()) == 8, "wrong submission count")
            check(sum(peer.lookups.values()) == 3, "wrong lookup count")
            check(len({v[1] for v in peer.traces.values()}) == 7, "trace isolation")
            print("7 jobs, 8 submissions, 3 reconciliations, 6 unique effects, 1 rejection")
        records = []
        while True:
            event = sink.recv(1024)
            check(b"private-job-marker" not in event and user.encode() not in event, "trace leak")
            row = json.loads(event)
            if row.get("event") == "drain":
                check(row["grants"] == row["returned"] and row["watches"] == 0, "worker leak")
                check(row["acknowledged"] + row["deferred"] == row["claims"], "claim leak")
                break
            if row["trace"] == peer.traces[op][1]:
                records.append(row)
        by_span = {r["span"]: r for r in records}
        check({r["kind"] for r in records} == {1, 2, 3, 4}, "partial trace")
        for row in records:
            if row["kind"] in (2, 3, 4):
                parent = by_span[row["parent"]]
                check(parent["kind"] == (3 if row["kind"] == 4 else 1), "broken parent")
        print("linked HTTP, SQL, job and HTTPS peer trace; claims and leases accounted")
