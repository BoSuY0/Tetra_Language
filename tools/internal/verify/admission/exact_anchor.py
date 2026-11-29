import pathlib
import sys


unit = sys.argv[1]
group = next(line[3:] for line in pathlib.Path("/proc/self/cgroup").read_text().splitlines()
             if line.startswith("0::"))
if not group.startswith("/") or pathlib.PurePosixPath(group).name != unit:
    raise RuntimeError("exact scope anchor was started outside its scope")
anchor = pathlib.Path("/sys/fs/cgroup", group.lstrip("/"), "anchor")
anchor.mkdir()
(anchor / "cgroup.procs").write_text("0\n")
print(group, flush=True)
sys.stdin.buffer.read(1)
