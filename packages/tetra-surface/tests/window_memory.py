"""Measure the nested test window separately from its launcher and graphics driver."""

import json
import os
from pathlib import Path
import sys
import time


def fields(path):
    return dict(line.split(":", 1) for line in path.read_text().splitlines() if ":" in line)


def kib(values, name):
    amount, unit = values[name].split()
    if unit != "kB":
        raise ValueError(f"Unexpected unit for {name}")
    return int(amount)


def resident_gpu(proc):
    # Multiple descriptors can refer to the same DRM client. Do not add these
    # amounts to RSS: driver-resident pages may also be mapped in the process.
    clients = {}
    for fd in (proc / "fdinfo").iterdir():
        try:
            info = fields(fd)
        except FileNotFoundError:
            continue
        if "drm-client-id" not in info:
            continue
        key = (info.get("drm-pdev"), info["drm-client-id"])
        regions = {k: v.strip() for k, v in info.items() if k.startswith("drm-resident-")}
        if regions:
            clients[key] = regions
    return list(clients.values()) or "unavailable"


def snapshot(proc):
    status = fields(proc / "status")
    rollup = fields(proc / "smaps_rollup")
    metrics = {k: kib(status, k) for k in ("VmHWM", "VmRSS")}
    metrics["Pss"] = kib(rollup, "Pss")
    for kind in ("Private", "Shared"):
        metrics[kind] = kib(rollup, f"{kind}_Clean") + kib(rollup, f"{kind}_Dirty")
    return metrics


def cpu_ticks(proc):
    # The process name may contain whitespace. Field 3 follows its closing parenthesis.
    fields = (proc / "stat").read_text().rsplit(")", 1)[1].split()
    return int(fields[11]) + int(fields[12])


def uses_shm(proc):
    return "/memfd:tetra-surface " in (proc / "maps").read_text()


def main(title, launcher, phase):
    window, = [w for w in json.load(sys.stdin) if w["title"] == title]
    proc = Path("/proc") / str(window["pid"])
    # The native CLI replaces itself with the sealed executable. There is
    # then no separate launcher, but the window must belong to that image.
    replaced = window["pid"] == int(launcher)
    if replaced and not os.readlink(proc / "exe").startswith("/memfd:tetra-"):
        sys.exit(f"Unexpected executable for the {title} window")
    if not replaced and int(fields(proc / "status")["PPid"]) != int(launcher):
        sys.exit(f"Unexpected parent of the {title} window")
    if phase == "idle":
        # Measure CPU over an idle interval that includes the graph retirement delay.
        ticks = cpu_ticks(proc)
        time.sleep(1.25)
        spent = (cpu_ticks(proc) - ticks) * 1000 / os.sysconf("SC_CLK_TCK")
        print(f"Idle CPU over 1250 ms including retirement: {spent:.1f} ms")
    if phase in ("controls", "adjusted", "idle") and not uses_shm(proc):
        sys.exit(f"{title} did not use the lightweight 2D path during {phase}")
    loader = "libvulkan.so." in (proc / "maps").read_text()
    if phase in ("controls", "adjusted") and loader:
        sys.exit(f"{title} loaded Vulkan before a GPU effect")
    if phase == "glass" and not loader:
        sys.exit("The glass scene did not load Vulkan")
    if phase == "glass" and uses_shm(proc):
        sys.exit("The glass scene did not switch to the render graph")
    app = snapshot(proc)
    print(f"{title} {phase} KiB: {app}; DRM: {resident_gpu(proc)}")
    if not replaced and phase in ("controls", "adjusted", "idle"):
        parent = snapshot(Path("/proc") / launcher)
        print(f"Launcher {phase} KiB: {parent}")
        if phase == "idle" and parent["VmRSS"] > 131072:
            sys.exit("Idle launcher still holds over 128 MiB after materialization")
    if app["VmHWM"] >= 40960:
        sys.exit(f"{title} exceeded the 40960 KiB RSS budget")


if __name__ == "__main__":
    main(*sys.argv[1:])
