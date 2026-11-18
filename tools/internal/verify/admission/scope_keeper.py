#!/usr/bin/env python3
"""Hold migration locks until every other process in this scope has exited."""

import array
import fcntl
import json
import os
import re
import select
import socket
import struct
import subprocess
import sys
import tempfile


def replace_json(path, value):
    directory = os.path.dirname(path)
    fd, tmp = tempfile.mkstemp(prefix=".metric-", dir=directory)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as out:
            json.dump(value, out, sort_keys=True, separators=(",", ":"))
            out.write("\n")
            out.flush()
            os.fsync(out.fileno())
        os.replace(tmp, path)
        dfd = os.open(directory, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(dfd)
        finally:
            os.close(dfd)
    finally:
        try:
            os.unlink(tmp)
        except FileNotFoundError:
            pass


def scope_metric(group):
    with open(os.path.join(group, "memory.peak"), encoding="ascii") as source:
        memory = int(source.read().strip())
    with open(os.path.join(group, "cpu.stat"), encoding="ascii") as source:
        cpu = dict(line.split() for line in source)
    metric = {"memory_peak_bytes": memory, "cpu_usec": int(cpu["usage_usec"])}
    try:
        with open(os.path.join(group, "memory.stat"), encoding="ascii") as source:
            memory_stats = dict(line.split() for line in source)
        metric["swap_in_pages"] = int(memory_stats["pswpin"])
        metric["swap_out_pages"] = int(memory_stats["pswpout"])
        metric["swap_accounted"] = True
    except (OSError, KeyError, ValueError):
        metric["swap_accounted"] = False
    return metric


def kill_scope(group, unit):
    try:
        with open(os.path.join(group, "cgroup.kill"), "w", encoding="ascii") as target:
            target.write("1\n")
    except OSError:
        try:
            subprocess.Popen(
                ["systemctl", "--user", "kill", "--kill-whom=all", "--signal=SIGKILL", unit],
                stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL, close_fds=True)
        except OSError:
            pass  # Retain the capacity locks and retry until the scope is empty.


def main():
    state, unit, job_class = sys.argv[1:4]
    budget = float(sys.argv[4])
    os.close(4)  # The launch gate belongs only to the command wrapper.
    with open("/proc/self/cgroup", encoding="ascii") as source:
        group = next(line[3:].strip() for line in source if line.startswith("0::"))
    if os.path.basename(group) != unit:
        raise RuntimeError("scope identity differs from the admission request")
    group = os.path.join("/sys/fs/cgroup", group.lstrip("/"))
    with open(os.path.join(group, "cgroup.procs"), encoding="ascii") as source:
        if str(os.getpid()) not in source.read().split():
            raise RuntimeError("scope keeper is not in the requested cgroup")
    match = re.fullmatch(r"tetraverify-[imc]-w([0-4])-[0-9a-f]{32}\.scope", unit)
    if not match:
        raise RuntimeError("scope weight is invalid")
    slot_fds = list(range(5, 5 + int(match.group(1))))
    legacy_dir = os.path.dirname(state)
    for fd in slot_fds:
        path = os.readlink("/proc/self/fd/" + str(fd))
        if (os.path.dirname(path) != legacy_dir
                or not re.fullmatch(r"slot[1-4]", os.path.basename(path))):
            raise RuntimeError("scope migration descriptor is invalid")
    listener = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    listener.bind("\0tetra.verify." + unit)
    listener.listen(16)
    listener.setblocking(False)
    # Two independent holders survive the death of either keeper. Both stop
    # only when no process other than the keeper pair remains in the cgroup.
    parent = os.getpid()
    read_ready, write_ready = os.pipe()
    child = os.fork()
    if child == 0:
        os.close(read_ready)
        os.close(3)
        peer = parent
        peer_fd = os.pidfd_open(peer)
        os.write(write_ready, b"1")
        os.close(write_ready)
    else:
        os.close(write_ready)
        peer = child
        peer_fd = os.pidfd_open(peer)
        if os.read(read_ready, 1) != b"1":
            raise RuntimeError("second scope keeper did not become ready")
        os.close(read_ready)
        os.write(3, b"READY\n")
        os.close(3)

    peer_poller = select.poll()
    peer_poller.register(peer_fd, select.POLLIN)

    while True:
        if budget > 0:
            try:
                metric = scope_metric(group)
            except (OSError, ValueError, KeyError):
                kill_scope(group, unit)
            else:
                if metric["cpu_usec"] > budget * 1000000:
                    marker = os.path.join(state, "metrics", unit + ".budget-exceeded.json")
                    try:
                        replace_json(marker, metric)
                    except OSError:
                        pass  # Missing accounting makes the job incomplete.
                    kill_scope(group, unit)
        with open(os.path.join(group, "cgroup.procs"), encoding="ascii") as source:
            pids = [int(pid) for pid in source.read().split()]
        peers = {os.getpid()}
        if not peer_poller.poll(0):
            peers.add(peer)
        others = [pid for pid in pids if pid not in peers]
        if not others:
            break
        poller = select.poll()
        poller.register(listener.fileno(), select.POLLIN)
        opened = []
        try:
            for pid in others:
                try:
                    fd = os.pidfd_open(pid)
                except ProcessLookupError:
                    continue
                opened.append(fd)
                poller.register(fd, select.POLLIN)
            if opened:
                events = poller.poll(20 if budget > 0 else -1)
                if any(fd == listener.fileno() and flags & select.POLLIN for fd, flags in events):
                    try:
                        connection, _ = listener.accept()
                    except BlockingIOError:
                        continue
                    try:
                        connection.settimeout(1)
                        credentials = connection.getsockopt(
                            socket.SOL_SOCKET, socket.SO_PEERCRED, 12)
                        peer_pid = struct.unpack("3i", credentials)[0]
                        with open(f"/proc/{peer_pid}/cgroup", encoding="ascii") as source:
                            peer_group = next(
                                line[3:].strip() for line in source if line.startswith("0::"))
                        if os.path.join("/sys/fs/cgroup", peer_group.lstrip("/")) == group:
                            rights = array.array("i", slot_fds)
                            connection.sendmsg(
                                [b"1"], [(socket.SOL_SOCKET, socket.SCM_RIGHTS, rights)])
                    except (OSError, StopIteration, ValueError):
                        pass
                    finally:
                        connection.close()
        finally:
            for fd in opened:
                os.close(fd)

    metric = scope_metric(group)
    memory = metric["memory_peak_bytes"]
    with open(os.path.join(state, "admission.lock"), "a+", encoding="ascii") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        peaks_path = os.path.join(state, "peaks.json")
        try:
            with open(peaks_path, encoding="utf-8") as source:
                peaks = json.load(source)
        except FileNotFoundError:
            peaks = {}
        peaks[job_class] = max(peaks.get(job_class, 0), memory)
        replace_json(peaks_path, peaks)
    replace_json(os.path.join(state, "metrics", unit + ".json"), metric)


if __name__ == "__main__":
    main()
