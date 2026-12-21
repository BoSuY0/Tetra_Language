"""Check live SSE commits, bounded replay and cursor semantics."""

from contextlib import ExitStack, contextmanager
import http.client
import json
import socket
import time

from backend_observe import metrics
from backend_order import check


@contextmanager
def subscribe(addr, token, after=None, slow=False):
    con = http.client.HTTPConnection(*addr, timeout=4)
    try:
        fields = dict(Authorization="Bearer " + token)
        if after is not None:
            fields["Last-Event-ID"] = str(after)
        if slow:
            con.connect()
            con.sock.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 1024)
        con.request("GET", "/v1/events", headers=fields)
        with con.getresponse() as response:
            check(response.status == 200 and response.chunked, f"SSE status {response.status}")
            check(response.getheader("Content-Type") == "text/event-stream", "SSE content type")
            check(response.getheader("Cache-Control") == "no-store", "shared event cache")
            yield response
    finally:
        con.close()


def read(stream):
    while True:
        label = stream.readline(128)
        if label == b": idle\n":
            check(stream.readline(128) == b"\n", "heartbeat")
            continue
        check(label.startswith(b"id: "), "no event id")
        check(stream.readline(128) == b"event: job\n", "unknown event")
        data = stream.readline(2048)
        check(data.startswith(b"data: ") and stream.readline(128) == b"\n", "malformed data")
        return int(label[4:]), json.loads(data[6:])


def wait_for(addr, count):
    deadline = time.monotonic() + 3
    while True:
        m = metrics(addr)
        if m["tetra_subscribers"] == count:
            return m
        check(time.monotonic() < deadline, "subscriber leak")
        # Wait for a known request deadline without busy polling the application.
        import select
        select.select([], [], [], 0.025)


def exercise(root, pg, secret, users, control, serve, call):
    one, two = users.issue(1), users.issue(2, scope="jobs:read")
    with serve(root, "events", pg, secret, users, TETRA_DB_CONNECTIONS="1") as (addr, _):
        call(addr, None, path="/v1/events", status=401)
        for cursor, code in (("-1", 400), ("4000000", 409)):
            call(addr, one, path="/v1/events", headers={"Last-Event-ID": cursor}, status=code)
        left = call(addr, one)
        right = call(addr, two)
        check(len(left) == 5 and len(right) == 2, "setup")
        with subscribe(addr, one) as stream:
            history = [read(stream) for _ in range(10)]
            check([seq for seq, _ in history] == list(range(1, 11)), "out-of-order events")
            check({row["id"] for _, row in history} == {j["id"] for j in left}, "leaked job")
            for item in left:
                states = [r["state"] for _, r in history if r["id"] == item["id"]]
                check(states == ["pending", item["state"]], "duplicate or missing state")
            fresh = call(addr, one, "live", dict(message="new", priority=2))
            check(read(stream) == (11, dict(id=fresh["id"], state="pending")), "lost live change")
        with subscribe(addr, one, 9) as stream:
            check(read(stream) == history[-1], "reconnect at earlier id must replay")
            check(read(stream)[0] == 11, "resume")
        with subscribe(addr, two) as stream:
            for i in range(4):
                seq, data = read(stream)
                check(seq == i + 1 and data["id"] in {j["id"] for j in right}, "tenant event")
        wait_for(addr, 0)
        # Add durable entries through the same function to cross the replay window.
        count = control("""SELECT count(*) FROM generate_series(1,130) g(i),
            LATERAL jobs.submit(3,'job'||g.i,'{"message":"private","priority":1}'::jsonb,
            '00-bc226584864234284049627656972319-1234567890abcdef-01')""")
        check(count == "130", "replay setup")
        token = users.issue(3)
        call(addr, token, path="/v1/events", status=409)
        with ExitStack() as stack:
            for _ in range(4):
                stack.enter_context(subscribe(addr, token, 2, slow=True))
            check(metrics(addr)["tetra_subscribers"] == 4, "subscriber capacity")
            call(addr, two, path="/v1/events", status=503)
            check(call(addr, two) == right, "unread streams monopolized database")
            state = wait_for(addr, 0)
            check(state["tetra_active"] == 0 and state["tetra_rejected_total"] >= 1, "drain")
        with subscribe(addr, token, 129) as stream:
            check(read(stream)[0] == 130, "last durable cursor")
        print("live SSE, two-tenant order, explicit replay, 128-ID window, four unread subscribers")
