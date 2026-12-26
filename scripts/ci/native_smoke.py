"""Build with the Linux release compiler, then run its output on the target OS."""

import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import platform
import subprocess


HOSTS = {
    "macos-arm64": ("Darwin", "arm64"),
    "macos-x64": ("Darwin", "x86_64"),
    "windows-x64": ("Windows", "amd64"),
}

# ARM64 has no desktop negative-diagnostic profile in commands.smoke_set.
# Specify its runnable cases up front. Never derive coverage from build successes.
ARM64 = frozenset("""
islands_hello islands_i32 flow_hello flow_struct_smoke flow_islands_smoke
ui_native_shell_smoke bool_smoke for_range_smoke for_collection_smoke
for_collection_u8_smoke loop_control_smoke complex_control_flow_smoke unary_not_smoke
const_smoke const_bool_smoke local_const_smoke compound_assignment_smoke else_if_smoke
enum_match_smoke enum_exhaustive_match_smoke effects_io_smoke optional_smoke
optional_match_smoke optional_match_some_smoke ownership_smoke typed_errors_smoke
async_smoke core_math_smoke core_strings_smoke core_slices_smoke core_testing_smoke
core_component_smoke core_serialization_smoke core_networking_smoke core_async_smoke
core_sync_smoke core_time_smoke core_crypto_smoke extension_smoke generic_smoke
protocol_impl_smoke dogfood_cli
""".split())


def catalog(target):
    lines = Path("assets/compiler/smoke.list").read_text(encoding="utf-8").splitlines()
    cases = {}
    for index in range(0, len(lines), 2):
        group, name, code, mode = lines[index].split()
        if group != "native" or (target == "macos-arm64" and name not in ARM64):
            continue
        if name in cases or not name.isidentifier():
            raise ValueError(f"invalid or repeated case: {name}")
        cases[name] = (lines[index + 1].strip(), int(code), mode)
    if len(cases) != (42 if target == "macos-arm64" else 70):
        raise ValueError(f"unexpected catalog size for {target}: {len(cases)}")
    return cases


def executable(target, name):
    return name + (".exe" if target == "windows-x64" else "")


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def build(target, folder, revision):
    folder.mkdir(parents=True)
    unsupported = {}
    if target != "macos-arm64":
        # Keep the compiler's full desktop diagnostics, including negative cases.
        report = folder / "cross.json"
        subprocess.run(["./tetra", "smoke", "--target", target, "--run=false",
                        "--report", str(report)], check=True)
        cross = json.loads(report.read_bytes())
        if cross["target"] != target or cross["failed"] or cross["passed"] != 70:
            raise ValueError("incomplete cross-build smoke")
        unsupported = {row["name"]: row for row in cross["cases"] if row.get("unsupported")}
        if len(unsupported) != 15:
            raise ValueError("desktop diagnostic coverage changed")
    hashes = {}
    for name, (source, _, mode) in catalog(target).items():
        if name in unsupported:
            continue
        binary = folder / executable(target, name)
        args = ["./tetra", "build", "--target", target, "-o", str(binary)]
        if mode == "clock":
            args.append("--deterministic-clock")
        subprocess.run([*args, source], check=True, timeout=60)
        hashes[name] = digest(binary)
    manifest = dict(target=target, revision=revision, hashes=hashes, diagnostics=unsupported)
    (folder / "manifest.json").write_text(json.dumps(manifest, indent=2), encoding="utf-8")


def run(target, folder, revision):
    host = platform.system(), platform.machine().lower()
    if host != HOSTS[target]:
        raise RuntimeError(f"{target} requires {HOSTS[target]}, got {host}")
    data = json.loads((folder / "manifest.json").read_bytes())
    if (data["target"], data["revision"]) != (target, revision):
        raise ValueError("build target or revision mismatch")
    cases = catalog(target)
    hashes, negative = data["hashes"], data["diagnostics"]
    if len(hashes) != (42 if target == "macos-arm64" else 55):
        raise ValueError("unexpected number of native executables")
    if set(hashes) & set(negative) or set(hashes) | set(negative) != set(cases):
        raise ValueError("build manifest does not cover the catalog exactly once")
    results = []
    for name, (src, expected, _) in cases.items():
        if name in negative:
            row = negative[name]
            if (row["name"] != name or row["src_path"] != src or row["expected_exit"] != expected
                    or not row["pass"] or row["ran"] or not row["unsupported"]
                    or not row["expected_diagnostic"]
                    or row["expected_diagnostic"] not in row["diagnostic"]):
                raise ValueError(f"invalid negative case: {name}")
        else:
            binary = folder / executable(target, name)
            if digest(binary) != hashes[name]:
                raise ValueError(f"binary hash mismatch: {name}")
            if host[0] == "Darwin":
                binary.chmod(0o700)
                subprocess.run(["lipo", str(binary), "-verify_arch", host[1]], check=True)
            else:
                image = binary.read_bytes()
                offset = int.from_bytes(image[60:64], "little")
                if image[:2] != b"MZ" or image[offset:offset + 6] != b"PE\0\0\x64\x86":
                    raise ValueError(f"{name}: expected an x64 PE image")
            result = subprocess.run([str(binary.resolve())], capture_output=True, timeout=30)
            if result.returncode != expected:
                raise RuntimeError(f"{name}: exit {result.returncode}, expected {expected}")
            if name == "flow_hello" and result.stdout != b"Hello from Flow!\n":
                raise RuntimeError(f"{name}: unexpected output {result.stdout!r}")
            row = dict(name=name, src_path=src, out_path=binary.name, expected_exit=expected,
                       actual_exit=result.returncode, ran=True, **{"pass": True})
        results.append(row)
    report = dict(timestamp=datetime.now(timezone.utc).isoformat(), target=target, host=target,
                  version="v1.0.0", git_head=revision, build_only=False, islands_debug=False,
                  total=len(results), passed=len(results), failed=0, cases=results)
    path = Path(target.split("-")[0] + "-smoke.json")
    path.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print(f"{target}: {len(hashes)} native executions, {len(negative)} compiler diagnostics")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["build", "run"])
    parser.add_argument("target", choices=HOSTS)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    action = build if args.action == "build" else run
    action(args.target, args.folder, os.environ["GITHUB_SHA"])
