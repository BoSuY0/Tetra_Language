import ctypes
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import select
import signal
import socket
import stat
import struct
import subprocess
import sys
import time


CGROUP = Path("/sys/fs/cgroup")
CONTROLLERS = "cpuset cpu memory"
JOB = "exact.setup.verifier-bootstrap"
CLONE_INTO_CGROUP = 1 << 33
SYS_CLONE3_AMD64 = 435
DIRECTORY = os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW
SEALS = fcntl.F_SEAL_WRITE | fcntl.F_SEAL_GROW | fcntl.F_SEAL_SHRINK | fcntl.F_SEAL_SEAL
CONTROL_MODES = ("keeper-control", "keeper-control-late-failure")

ANCHOR = r"""
import os, select, sys, time
from pathlib import Path

scope, deadline = Path(sys.argv[1]), int(sys.argv[2])
cg = Path("/proc/self/cgroup").read_text().strip()
if cg != "0::" + str(scope).removeprefix("/sys/fs/cgroup"):
    sys.exit("anchor did not enter the owned scope")
fd = os.open(scope, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
pinned = Path(f"/proc/self/fd/{fd}")
identity = os.fstat(fd)
anchor = pinned / "anchor"
anchor.mkdir()
(anchor / "cgroup.procs").write_text("0\n")
print(cg, os.getpid(), identity.st_dev, identity.st_ino, flush=True)
select.select([0], [], [], max(0, (deadline - time.monotonic_ns()) / 1e9))
payload = pinned / "payload"
if payload.is_dir():
    (payload / "cgroup.kill").write_text("1\n")
    end = time.monotonic() + 2
    while "populated 0" not in (payload / "cgroup.events").read_text().splitlines():
        if time.monotonic() >= end:
            sys.exit("exact payload did not drain")
        time.sleep(0.02)
    for item in payload.iterdir():
        if item.is_dir():
            if not item.name.startswith("job-"):
                sys.exit("unexpected exact payload child")
            item.rmdir()
    payload.rmdir()
"""

BUILD = r"""
import hashlib, os, stat, subprocess, sys, zipfile
from pathlib import Path

source, go_sha, output, *command = sys.argv[1:]
tool = Path(os.environ["GOROOT"])
modules = Path(os.environ["GOMODCACHE"])
archive = modules / "cache/download/golang.org/toolchain/@v/v0.0.1-go1.26.5.linux-amd64.zip"
prefix = "golang.org/toolchain@v0.0.1-go1.26.5.linux-amd64/"
archive_sha = "fa1f92e41b70c6649bd78b1ab98b940f19adf3e71aeb0bcb5a177bcc25699df5"

def clean_source():
    git = "/usr/bin/git"
    if subprocess.check_output([git, "rev-parse", "HEAD"], text=True).strip() != source:
        sys.exit("cold verifier source commit changed")
    if subprocess.check_output([git, "status", "--porcelain", "--untracked-files=all"]):
        sys.exit("cold verifier source is not clean")

def file_sha(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()

clean_source()
for name in ("GOCACHE", "GOTMPDIR", "TMPDIR", "HOME", "XDG_CACHE_HOME"):
    Path(os.environ[name]).mkdir(mode=0o700)
property_read = ["/usr/bin/btrfs", "property", "get", "-ts", str(modules), "ro"]
if subprocess.check_output(property_read, text=True).strip() != "ro=true":
    sys.exit("cold verifier module seed is not a read-only Btrfs subvolume")
if (archive.resolve(strict=True) != archive or file_sha(archive) != archive_sha or
        file_sha(Path(command[0])) != go_sha):
    sys.exit("cold verifier toolchain archive or launcher changed")
expected = set()
with zipfile.ZipFile(archive) as bundle:
    for entry in bundle.infolist():
        if not entry.filename.startswith(prefix) or entry.is_dir():
            sys.exit("unexpected toolchain archive entry")
        relative = Path(entry.filename.removeprefix(prefix))
        if relative.is_absolute() or ".." in relative.parts or relative.as_posix() in expected:
            sys.exit("unsafe toolchain archive entry")
        with bundle.open(entry) as stream:
            want = hashlib.file_digest(stream, "sha256").hexdigest()
        names = [relative]
        if relative.name == "_go.mod":
            names.append(relative.with_name("go.mod"))
        for name in names:
            path = tool / name
            info = path.lstat()
            if (not stat.S_ISREG(info.st_mode) or path.resolve(strict=True) != path or
                    info.st_size != entry.file_size or file_sha(path) != want):
                sys.exit("cold verifier toolchain bytes changed")
            expected.add(name.as_posix())
actual = {str(path.relative_to(tool)) for path in tool.rglob("*") if not path.is_dir()}
if actual != expected:
    sys.exit("cold verifier toolchain inventory changed")
subprocess.run(command, check=True)
clean_source()
Path(output).write_text(file_sha(Path(command[-2])))
"""


def digest(*fields):
    return hashlib.sha256(b"".join(os.fsencode(value) + b"\0" for value in fields)).hexdigest()


def deadline_timeout(deadline):
    seconds = (deadline - time.monotonic_ns()) / 1e9
    if seconds <= 0:
        raise TimeoutError("original exact cold deadline expired")
    return seconds


def sealed(name, data):
    fd = os.memfd_create(name, os.MFD_CLOEXEC | os.MFD_ALLOW_SEALING)
    with os.fdopen(os.dup(fd), "wb") as stream:
        stream.write(data)
    fcntl.fcntl(fd, fcntl.F_ADD_SEALS, SEALS)
    return fd


def read(group, name):
    return (group / name).read_text().strip()


def write(group, name, value):
    (group / name).write_text(value + "\n")


def table(group, name):
    return dict(row.split() for row in read(group, name).splitlines())


def cpu(group):
    return int(table(group, "cpu.stat")["usage_usec"])


def memory(spec, memory_mib):
    available = next(int(line.split()[1]) * 1024
                     for line in Path("/proc/meminfo").read_text().splitlines()
                     if line.startswith("MemAvailable:"))
    psi = Path("/proc/pressure/memory").read_text().splitlines()[0].split()
    if psi[0] != "some":
        raise ValueError("missing memory PSI")
    pressure = float(dict(item.split("=") for item in psi[1:])["avg10"])
    need = (memory_mib << 20) + spec["memory_reserve_bytes"]
    if available < need or not 0 <= pressure <= spec["max_memory_psi_some_avg10"]:
        raise ValueError("bootstrap memory admission refused")
    return available, pressure


def cpus(mask):
    result = set()
    for token in mask.split(","):
        ends = token.split("-")
        first, last = int(ends[0]), int(ends[-1])
        if len(ends) > 2 or not 0 <= first <= last < 4096:
            raise ValueError("invalid exact CPU mask")
        result.update(range(first, last + 1))
    return result


def validate_lanes(spec, payload, lane, control):
    host = Path("/sys/devices/system/cpu")
    allowed = cpus(read(payload, "cpuset.cpus.effective")) & cpus(read(host, "online"))
    used, ids, selected = set(), set(), None
    for item in spec["lanes"]:
        name, mask, phase = (item[key] for key in ("id", "cpus", "phase"))
        siblings = set()
        if not name or name in ids or phase not in ("work", "quiet"):
            raise ValueError("invalid exact lane declaration")
        ids.add(name)
        for core in cpus(mask):
            path = host / f"cpu{core}/topology"
            group = cpus(read(path, "thread_siblings_list"))
            if core not in group:
                raise ValueError("nonreciprocal physical CPU topology")
            for peer in group:
                if cpus(read(host / f"cpu{peer}/topology", "thread_siblings_list")) != group:
                    raise ValueError("nonreciprocal physical CPU topology")
            siblings.update(group)
        if not siblings <= allowed or siblings & used:
            raise ValueError("bootstrap lane topology is not disjoint and delegated")
        used.update(siblings)
        if name == lane and phase == "work":
            selected = mask
    if selected is None:
        raise ValueError("bootstrap lane is not a declared work lane")
    for core in control:
        group = cpus(read(host / f"cpu{core}/topology", "thread_siblings_list"))
        if core not in group or group & used:
            raise ValueError("keeper control CPUs overlap the workload's physical reservations")
    return selected


def audit_leaf(leaf, mask, fresh):
    if any(cpus(read(leaf, name)) != cpus(mask)
           for name in ("cpuset.cpus", "cpuset.cpus.effective")):
        raise ValueError("bootstrap leaf has the wrong effective mask")
    if any(read(leaf, name) != "0" for name in
           ("memory.swap.max", "memory.swap.current", "memory.swap.peak",
            "cgroup.max.descendants")):
        raise ValueError("bootstrap leaf has unsafe controls")
    events, counters = table(leaf, "memory.swap.events"), table(leaf, "memory.stat")
    if any(events[key] != "0" for key in ("high", "max", "fail")) or any(
            counters[key] != "0" for key in ("pswpin", "pswpout")):
        raise ValueError("bootstrap leaf had swap activity")
    if read(leaf, "cgroup.procs") or table(leaf, "cgroup.events")["populated"] != "0":
        raise ValueError("bootstrap leaf is not empty")
    if any(path.is_dir() for path in leaf.iterdir()):
        raise ValueError("bootstrap leaf has an unexpected child")
    if fresh and (cpu(leaf) != 0 or read(leaf, "memory.peak") != "0"):
        raise ValueError("bootstrap leaf is not fresh")
    int(read(leaf, "memory.peak"))


def atomic_build(leaf_fd, root, env, args, mask):
    fields = (ctypes.c_uint64 * 11)()
    fields[0], fields[4], fields[10] = CLONE_INTO_CGROUP, signal.SIGCHLD, leaf_fd
    libc = ctypes.CDLL(None, use_errno=True)
    libc.syscall.restype = ctypes.c_long
    pid = libc.syscall(SYS_CLONE3_AMD64, ctypes.byref(fields), ctypes.sizeof(fields))
    if pid < 0:
        number = ctypes.get_errno()
        raise OSError(number, "atomic verifier launch: " + os.strerror(number))
    if pid == 0:
        try:
            os.sched_setaffinity(0, cpus(mask))
            os.chdir(root)
            os.execve(args[0], args, env)
        finally:
            os._exit(127)
    return pid


def take_ack(control, verifier, proof_bytes, deadline):
    challenge = hashlib.sha256(proof_bytes).digest()
    control.settimeout(deadline_timeout(deadline))
    size = struct.calcsize("3i")
    data, ancillary, flags, _ = control.recvmsg(33, socket.CMSG_SPACE(size))
    expected = (verifier.pid, os.geteuid(), os.getegid())
    if (flags & (socket.MSG_TRUNC | socket.MSG_CTRUNC) or data != b"A" + challenge or
            len(ancillary) != 1):
        raise ValueError("invalid one-shot bootstrap acknowledgement")
    level, kind, creds = ancillary[0]
    if (level != socket.SOL_SOCKET or kind != socket.SCM_CREDENTIALS or
            struct.unpack("3i", creds) != expected or verifier.poll() is not None):
        raise ValueError("bootstrap acknowledgement did not come from the direct verifier")
    control.sendall(b"K" + challenge)


def stop_pinned_child(fd):
    try:
        signal.pidfd_send_signal(fd, signal.SIGKILL)
    except ProcessLookupError:
        pass


def path_present(path):
    try:
        path.lstat()
    except FileNotFoundError:
        return False
    return True


def child_identity(pidfd, pid, group, executable, parent=None):
    if select.select([pidfd], [], [], 0)[0]:
        raise ValueError("pinned exact child already exited")
    info = Path(f"/proc/self/fdinfo/{pidfd}").read_text().splitlines()
    if f"Pid:\t{pid}" not in info:
        raise ValueError("exact child does not match its live pidfd")
    proc = Path(f"/proc/{pid}")
    if (proc / "cgroup").read_text().strip() != group:
        raise ValueError("exact child did not inherit its verified control group")
    if parent is not None and f"PPid:\t{parent}" not in (proc / "status").read_text().splitlines():
        raise ValueError("exact verifier is not the keeper's direct child")
    image = (proc / "exe").stat()
    if not os.path.samestat(executable, image) or select.select([pidfd], [], [], 0)[0]:
        raise ValueError("pinned exact child did not execute its verified image")
    return dict(pid=pid, parent_pid=parent, executable_device=image.st_dev,
                executable_inode=image.st_ino, cgroup=group)


def cleanup_scope(anchor, anchor_pidfd, scope, scope_fd, scope_info, anchor_identity):
    began = time.monotonic_ns()
    method, status = "anchor-eof", None
    anchor.stdin.close()
    pinned = (scope_fd is not None and scope_info is not None and anchor_identity is not None
              and anchor_pidfd is not None and os.path.samestat(os.fstat(scope_fd), scope_info))
    if path_present(scope) and (not pinned or not os.path.samestat(scope.lstat(), scope_info)):
        raise RuntimeError("refusing cleanup of a scope other than the one originally admitted")
    try:
        status = anchor.wait(timeout=3)
    except subprocess.TimeoutExpired:
        pass
    if path_present(scope):
        if not pinned or not os.path.samestat(scope.lstat(), scope_info):
            raise RuntimeError("refusing cleanup of an unverified exact scope path")
        method = "verified-unit-stop"
        subprocess.run(["/usr/bin/systemctl", "--user", "stop", scope.name], timeout=3,
                       check=True)
        status = anchor.wait(timeout=3)
    removed = not path_present(scope)
    exited = pinned and bool(select.select([anchor_pidfd], [], [], 0)[0])
    if not removed or not exited or status is None:
        raise RuntimeError("owned exact scope removal and anchor terminal status were not proved")
    return dict(method=method, scope_removed=True, scope_device=scope_info.st_dev,
                scope_inode=scope_info.st_ino, anchor=anchor_identity,
                scope_launcher_wait_status=status, anchor_exited=True,
                started_ns=began, ended_ns=time.monotonic_ns())


def reap_verifier(verifier, pidfd, identity, timeout, stop=False):
    if pidfd is None:
        raise RuntimeError("cannot prove terminal custody without the verifier pidfd")
    if stop:
        stop_pinned_child(pidfd)
    status = verifier.wait(timeout=timeout)
    if (identity is None or verifier.pid != identity["pid"] or
            not select.select([pidfd], [], [], 0)[0]):
        raise RuntimeError("exact verifier terminal identity was not proved")
    return dict(**identity, wait_status=status, reaped=True, ended_ns=time.monotonic_ns())


def atomic_receipt(path, data):
    raw = json.dumps(data, separators=(",", ":")).encode()
    pending = path.with_suffix(".pending")
    with pending.open("xb") as stream:
        stream.write(raw)
        stream.flush()
        os.fsync(stream.fileno())
    os.replace(pending, path)
    return hashlib.sha256(raw).hexdigest()


def read_control_policy(root, scratch, mode, profile_raw):
    if (mode not in CONTROL_MODES
            or not scratch.name.startswith("verify-exact-keeper-control-")
            or scratch.resolve(strict=True) != scratch
            or os.path.lexists(root / "scripts/ci/test-exact-admission.json")):
        raise ValueError("invalid test-only keeper control")
    profile = json.loads(profile_raw)
    if not isinstance(profile, dict):
        raise ValueError("invalid exact cold profile")
    unresolved = profile.get("unresolved")
    if (profile.get("schema") != "tetra.verify.exact-cold.v1"
            or not isinstance(unresolved, list) or not unresolved):
        raise ValueError("keeper control requires an unresolved production profile")
    directory = scratch.lstat()
    if (not stat.S_ISDIR(directory.st_mode) or directory.st_uid != os.geteuid()
            or stat.S_IMODE(directory.st_mode) != 0o700):
        raise ValueError("keeper control requires a private owned directory")
    fd = os.open(scratch / "keeper-control-policy.json",
                 os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, "rb") as stream:
        info = os.fstat(stream.fileno())
        if not stat.S_ISREG(info.st_mode) or not 0 < info.st_size <= 32768:
            raise ValueError("keeper control policy must be a small regular file")
        raw = stream.read(32769)
        if len(raw) != info.st_size:
            raise ValueError("keeper control policy changed while reading")
    return raw


def keep(source_fd, root, scratch, run, source, start, deadline, run_path, mode=""):
    if not 0 < start < time.monotonic_ns() < deadline or deadline - start != 300_000_000_000:
        raise ValueError("keeper did not receive the original cold clock")
    if (not re.fullmatch(r"[0-9]{8}T[0-9]{6}-[0-9a-f]{16}", run) or
            not re.fullmatch("[0-9a-f]{40}", source)):
        raise ValueError("invalid exact run or source identity")
    root, scratch = Path(root), Path(scratch)
    if scratch.parent != root / ".cache" or run_path != str(scratch / "run-path"):
        raise ValueError("invalid exact launch paths")
    policy_bytes = None if mode else (root / "scripts/ci/test-exact-admission.json").read_bytes()
    profile = (root / "scripts/ci/test-exact-cold.json").read_bytes()
    if mode:
        policy_bytes = read_control_policy(root, scratch, mode, profile)
    policy = json.loads(policy_bytes)
    spec_raw = policy["meter_spec_json"]
    spec = json.loads(spec_raw)
    boot = policy["bootstrap"]
    if (policy["schema"] != "tetra.verify.exact-admission.v1" or
            policy["control_teardown"] != "keeper-anchor-pidfd-v1"):
        raise ValueError("invalid exact admission policy schema")
    if not all(hasattr(os, name) for name in ("pidfd_open", "sched_setaffinity")) or not hasattr(
            signal, "pidfd_send_signal"):
        raise ValueError("checked exact cleanup authority is unavailable")
    cpuset = cpus(policy["control_cpus"])
    if not cpuset <= os.sched_getaffinity(0):
        raise ValueError("exact control CPUs are not available")
    os.sched_setaffinity(0, cpuset)
    if os.sched_getaffinity(0) != cpuset:
        raise ValueError("exact control affinity was not installed")
    lane, weight, memory_mib, cap = (boot[key] for key in
                                    ("lane", "weight", "memory_mib", "cpu_cap_usec"))
    if mode:
        expected_lanes = {"keeper-work": "work", "keeper-quiet": "quiet",
                          "keeper-quiet-reserve-1": "quiet", "keeper-quiet-reserve-2": "quiet"}
        declared = {item["id"]: item["phase"] for item in spec["lanes"]}
        if (declared != expected_lanes or len(spec["lanes"]) != len(expected_lanes) or
                spec["max_jobs"] != 1 or spec["max_reservation_weight"] != 1 or
                spec["memory_hint_limit_bytes"] < 32 << 20 or
                lane != "keeper-work" or weight != 1):
            raise ValueError("keeper control needs its fixed inert roster and scope plan")
    total = spec["total_cpu_budget_seconds"] * 1e6
    if (not 1 <= spec["max_reservation_weight"] <= 4 or
            not 0 < weight <= spec["max_reservation_weight"] or spec["max_jobs"] < 1 or
            not 0 < (memory_mib << 20) <= spec["memory_hint_limit_bytes"] or
            not 0 < spec["memory_reserve_bytes"] or
            not 0 <= spec["max_memory_psi_some_avg10"] <= 100 or not 0 < cap <= total):
        raise ValueError("bootstrap exceeds requested meter spec")
    tool, modules = policy["go_root"], policy["module_seed"]
    if not all(Path(p).is_absolute() and Path(p).resolve(strict=True) == Path(p)
               and Path(p).is_dir() for p in (tool, modules)):
        raise ValueError("bootstrap Go inputs are not pinned directories")
    output = str(scratch / "verifier")
    env = {"PATH": "/usr/bin:/bin", "HOME": str(scratch / "home"),
           "XDG_CACHE_HOME": str(scratch / "xdg"), "LANG": "C", "LC_ALL": "C",
           "PWD": str(root), "GOROOT": tool, "GOMODCACHE": modules,
           "GOCACHE": str(scratch / "gocache"), "GOTMPDIR": str(scratch / "gotmp"),
           "TMPDIR": str(scratch / "tmp"), "GOPROXY": "off", "GOSUMDB": "off",
           "GOTOOLCHAIN": "local", "GOENV": "off", "GOTELEMETRY": "off",
           "GOAMD64": "v1", "GOEXPERIMENT": "nodwarf5", "CGO_ENABLED": "0",
           "GOWORK": str(root / "go.work"), "GIT_OPTIONAL_LOCKS": "0"}
    argv = [str(Path(tool) / "bin/go"), "build", "-mod=readonly", "-buildvcs=false",
            "-p=1", "-o", output, "./tools/cmd/verify"]
    command_sha = digest(str(root), boot["go_sha256"], *argv,
                         *(key + "=" + env[key] for key in sorted(env)))
    source_sha = hashlib.sha256(os.pread(source_fd, 1 << 20, 0)).hexdigest()
    binding = digest(str(root), str(scratch), run, source, str(start), str(deadline),
                     hashlib.sha256(policy_bytes).hexdigest(),
                     hashlib.sha256(profile).hexdigest(), source_sha, command_sha,
                     *((mode,) if mode else ()))
    uid = os.geteuid()
    scope = (CGROUP / "user.slice" / f"user-{uid}.slice" / f"user@{uid}.service" /
             "app.slice" / f"tetraverify-exact-{run.replace('-', '')}.scope")
    payload, leaf = scope / "payload", scope / "payload" / "job-1"
    if scope.exists():
        raise ValueError("exact scope already exists")
    anchor = subprocess.Popen(
        ["/usr/bin/systemd-run", "--user", "--scope", "--quiet", "--expand-environment=no",
         "--unit=" + scope.name, "--property=Delegate=cpuset cpu memory",
         "--property=CPUAccounting=yes", "--property=MemoryAccounting=yes", "--",
         "/usr/bin/python3", "-I", "-B", "-c", ANCHOR, str(scope), str(deadline)],
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, start_new_session=True)
    build_pid, verifier = None, None
    anchor_pidfd, scope_fd, build_pidfd, verifier_pidfd = None, None, None, None
    scope_info, anchor_identity, verifier_identity = None, None, None
    scope_terminal, verifier_terminal, custody_digest = None, None, None
    cleanup_attempted, acknowledged = False, False
    handles = []
    try:
        if not select.select([anchor.stdout], [], [], min(15, deadline_timeout(deadline)))[0]:
            raise TimeoutError("exact scope anchor did not become ready")
        expected_cgroup = "0::/" + str(scope.relative_to(CGROUP))
        group, anchor_id, scope_dev, scope_ino = anchor.stdout.readline(4096).decode().split()
        if group != expected_cgroup:
            raise ValueError("unexpected exact scope anchor identity")
        anchor_pidfd = os.pidfd_open(int(anchor_id))
        anchor_identity = child_identity(anchor_pidfd, int(anchor_id), group + "/anchor",
                                         Path("/usr/bin/python3").stat())
        if os.sched_getaffinity(int(anchor_id)) != cpuset:
            raise ValueError("exact scope anchor is outside the approved control plane")
        scope_fd = os.open(scope, DIRECTORY)
        scope_info = os.fstat(scope_fd)
        if scope_info.st_dev != int(scope_dev) or scope_info.st_ino != int(scope_ino):
            raise ValueError("keeper and owned anchor pinned different scope objects")
        write(scope, "cgroup.subtree_control", "+cpuset +cpu +memory")
        payload.mkdir()
        write(payload, "cgroup.subtree_control", "+cpuset +cpu +memory")
        for group in (scope, payload):
            if (read(group, "cgroup.procs") or
                    read(group, "cgroup.subtree_control") != CONTROLLERS):
                raise ValueError("exact scope is not correctly delegated")
        mask = validate_lanes(spec, payload, lane, cpuset)
        leaf.mkdir()
        for name, value in (("cpuset.cpus", mask), ("memory.swap.max", "0"),
                            ("cgroup.max.descendants", "0")):
            write(leaf, name, value)
        os.close(os.open(leaf / "cgroup.kill", os.O_WRONLY))
        audit_leaf(leaf, mask, True)
        if cpu(payload) != 0:
            raise ValueError("new exact payload is already charged")
        if not os.path.samestat(scope.lstat(), scope_info):
            raise ValueError("bootstrap scope changed before admission")
        handles.append(os.dup(scope_fd))
        for group in (payload, leaf):
            handles.append(os.open(group, DIRECTORY))
        available, pressure = memory(spec, memory_mib)
        admitted = time.monotonic_ns()
        deadline_timeout(deadline)
        digest_file = scratch / "verifier.sha256"
        args = ["/usr/bin/python3", "-I", "-B", "-c", BUILD, source, boot["go_sha256"],
                str(digest_file), *argv]
        build_pid = atomic_build(handles[2], root, env, args, mask)
        build_pidfd = os.pidfd_open(build_pid)
        while True:
            deadline_timeout(deadline)
            memory(spec, memory_mib)
            if cpu(leaf) > cap or cpu(payload) > total:
                raise ValueError("bootstrap CPU budget exceeded")
            done, status = os.waitpid(build_pid, os.WNOHANG) if build_pid is not None else (0, 0)
            if done:
                build_pid = None
                if status != 0:
                    raise ValueError(f"fresh verifier build failed: wait status {status}")
            if build_pid is None and table(leaf, "cgroup.events")["populated"] == "0":
                break
            time.sleep(0.02)
        audit_leaf(leaf, mask, False)
        usec = cpu(leaf)
        if not 0 < usec <= cap or usec != cpu(payload):
            raise ValueError("exact payload accounting is not solely the bootstrap")
        drained = time.monotonic_ns()
        if not os.path.samestat(scope.lstat(), scope_info):
            raise ValueError("bootstrap scope changed before custody transfer")
        verified_digest = digest_file.read_text()
        if not re.fullmatch("[0-9a-f]{64}", verified_digest):
            raise ValueError("invalid verifier digest")
        proof = dict(schema="tetra.verify.exact-bootstrap.v1", run_key=run, job=JOB, lane=lane,
                     run_binding_sha256=binding, keeper_source_sha256=source_sha,
                     command_sha256=command_sha,
                     spec_sha256=hashlib.sha256(spec_raw.encode()).hexdigest(),
                     verifier_sha256=verified_digest, scope_inode=scope_info.st_ino,
                     payload_inode=os.fstat(handles[1]).st_ino,
                     leaf_inode=os.fstat(handles[2]).st_ino, cold_start_ns=start,
                     deadline_ns=deadline, admitted_ns=admitted, drained_ns=drained,
                     reservation_weight=weight, memory_mib=memory_mib, job_cpu_cap_usec=cap,
                     mem_available_at_admission_bytes=available,
                     memory_psi_some_avg10_at_admission=pressure,
                     fresh_controls_verified=True, payload_start_cpu_usec=0, exit_code=0)
        raw = json.dumps(proof, separators=(",", ":")).encode()
        proof_digest = atomic_receipt(scratch / "bootstrap-proof.json", proof)
        proof_fd = sealed("tetra-exact-proof", raw)
        handles.append(proof_fd)
        binary_fd = os.open(output, os.O_RDONLY | os.O_NOFOLLOW)
        handles.append(binary_fd)
        control, child = socket.socketpair(socket.AF_UNIX, socket.SOCK_SEQPACKET)
        with control, child:
            control.setsockopt(socket.SOL_SOCKET, socket.SO_PASSCRED, 1)
            fds = (child.fileno(), *handles[:3], source_fd, proof_fd, binary_fd)
            executable = f"/proc/self/fd/{binary_fd}"
            entry = ["_exact_keeper_control", mode] if mode else ["_exact_keeper"]
            launch = [executable, *entry, str(root), str(scratch), run, source,
                      str(start), str(deadline), run_path, *(str(fd) for fd in fds)]
            deadline_timeout(deadline)
            verifier = subprocess.Popen(launch, cwd=root, pass_fds=fds,
                                        env={"PATH": "/usr/bin:/bin", "LANG": "C"})
            verifier_pidfd = os.pidfd_open(verifier.pid)
            child.close()
            keeper_group = Path("/proc/self/cgroup").read_text().strip()
            if keeper_group == expected_cgroup or keeper_group.startswith(expected_cgroup + "/"):
                raise ValueError("exact verifier must live outside the original workload scope")
            verifier_identity = child_identity(verifier_pidfd, verifier.pid, keeper_group,
                                               os.fstat(binary_fd), os.getpid())
            custody_digest = atomic_receipt(scratch / "bootstrap-custody.json", dict(
                schema="tetra.verify.exact-custody.v1", run_key=run,
                scope_device=scope_info.st_dev, scope_inode=scope_info.st_ino,
                anchor=anchor_identity, verifier=verifier_identity,
                bootstrap_proof_sha256=proof_digest,
                cold_start_ns=start, admitted_ns=admitted, deadline_ns=deadline))
            take_ack(control, verifier, raw, deadline)
            acknowledged = True
            control.settimeout(deadline_timeout(deadline))
            if control.recv(1):
                raise ValueError("unexpected data after one-shot bootstrap acknowledgement")
        cleanup_attempted = True
        scope_terminal = cleanup_scope(anchor, anchor_pidfd, scope, scope_fd, scope_info,
                                       anchor_identity)
        verifier_terminal = reap_verifier(verifier, verifier_pidfd, verifier_identity,
                                           deadline_timeout(deadline))
        return verifier_terminal["wait_status"]
    finally:
        try:
            if not cleanup_attempted:
                scope_terminal = cleanup_scope(anchor, anchor_pidfd, scope, scope_fd, scope_info,
                                               anchor_identity)
        finally:
            try:
                if build_pid is not None:
                    if build_pidfd is not None:
                        stop_pinned_child(build_pidfd)
                    stop = time.monotonic() + 2
                    while os.waitpid(build_pid, os.WNOHANG)[0] == 0:
                        if time.monotonic() >= stop:
                            raise RuntimeError("exact bootstrap child was not reaped")
                        time.sleep(0.02)
                if verifier is not None and verifier_terminal is None:
                    verifier_terminal = reap_verifier(verifier, verifier_pidfd, verifier_identity,
                                                       timeout=2, stop=True)
                if custody_digest and scope_terminal and verifier_terminal:
                    atomic_receipt(scratch / "scope-teardown.json", dict(
                        schema="tetra.verify.exact-control.v2",
                        id="exact.control.scope-teardown", run_key=run,
                        custody_sha256=custody_digest, scope=scope_terminal,
                        verifier=verifier_terminal, acknowledged=acknowledged,
                        control_cpus=sorted(os.sched_getaffinity(0)),
                        cold_start_ns=start, deadline_ns=deadline,
                        ended_ns=time.monotonic_ns()))
            finally:
                for fd in (*handles, verifier_pidfd, build_pidfd, anchor_pidfd, scope_fd):
                    if fd is None:
                        continue
                    os.close(fd)


if __name__ == "__main__":
    try:
        fd = int(sys.argv[0].rsplit("/", 1)[1])
        if fcntl.fcntl(fd, fcntl.F_GET_SEALS) & SEALS != SEALS:
            raise ValueError("exact keeper source is not sealed")
        os.set_inheritable(fd, False)
        signal.signal(signal.SIGTERM, lambda *_: sys.exit(124))
        root, scratch, run, source, start, deadline, output, *control = sys.argv[1:]
        if len(control) > 1 or control and control[0] not in CONTROL_MODES:
            raise ValueError("invalid explicit keeper control mode")
        sys.exit(keep(fd, root, scratch, run, source, int(start), int(deadline), output,
                      control[0] if control else ""))
    except (OSError, ValueError, KeyError, RuntimeError, subprocess.TimeoutExpired) as error:
        print(f"verify exact keeper: {error}", file=sys.stderr)
        sys.exit(2)
