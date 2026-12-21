"""Prove the Linux native bootstrap and CLI work in an offline, Go-free filesystem."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
SEED = Path("tetra-compiler/seed/linux-x64.gz")
BOOT = ("/bin/bash", "/src/scripts/dev/bootstrap.sh")
FORMAT = ("/bin/bash", "/src/scripts/dev/format.sh")
# Only wrapper invocations get these programs. CLI calls have no host bin directories.
TOOLS = (
    "bash cat chmod cmp cp dirname env flock grep gzip install ln mkdir mktemp mv readelf "
    "rm sha256sum timeout uname"
).split()


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def stage(root):
    inputs = {
        SEED, SEED.with_suffix(".sha256"),
        Path("docs/generated/manifest.json"), Path("testdata/selfhost/color.t4"),
        Path("examples/cli/flow/flow_hello.tetra"),
        Path("examples/cli/smoke/basic/tooling_tests.tetra"),
        Path("testdata/selfhost/actor_state.t4"), Path("testdata/selfhost/recursive.t4"),
        Path("testdata/selfhost/invalid_bound.t4"),
        Path("testdata/selfhost/isolation.t4src"),
        Path("testdata/selfhost/native_bounds.t4"),
        Path("testdata/selfhost/native_cancel.t4"),
        Path("testdata/selfhost/native_capture.t4"),
        Path("testdata/selfhost/native_closure.t4"),
        Path("testdata/selfhost/native_core.t4"),
        Path("testdata/selfhost/native_core.parts/capsules.t4"),
        Path("testdata/selfhost/native_core.parts/discovery.t4"),
        Path("testdata/selfhost/native_core.parts/format.t4"),
        Path("testdata/selfhost/native_core.parts/format_errors.t4"),
        Path("testdata/selfhost/native_core.parts/format_write.t4"),
        Path("testdata/selfhost/native_core.parts/lifecycle.t4"),
        Path("testdata/selfhost/native_core.parts/limits.t4"),
        Path("testdata/selfhost/native_core.parts/parts.t4"),
        Path("testdata/selfhost/native_core.parts/records.t4"),
        Path("testdata/selfhost/native_core.parts/scopes.t4"),
        Path("testdata/selfhost/native_core.parts/selection.t4"),
        Path("testdata/selfhost/native_core.parts/suites.t4"),
        Path("testdata/selfhost/native_history.t4"),
        Path("testdata/selfhost/compiler_budget.t4src"),
        Path("testdata/selfhost/native_history.parts/affected.t4"),
        Path("testdata/selfhost/native_history.parts/assets.t4"),
        Path("testdata/selfhost/native_history.parts/budget.t4"),
        Path("testdata/selfhost/native_history.parts/comparison.t4"),
        Path("testdata/selfhost/native_history.parts/costs.t4"),
        Path("testdata/selfhost/native_history.parts/eviction.t4"),
        Path("testdata/selfhost/native_history.parts/experiments.t4"),
        Path("testdata/selfhost/native_history.parts/gate.t4"),
        Path("testdata/selfhost/native_history.parts/instability.t4"),
        Path("testdata/selfhost/native_history.parts/interrupt.t4"),
        Path("testdata/selfhost/native_history.parts/lineage.t4"),
        Path("testdata/selfhost/native_history.parts/image.t4"),
        Path("testdata/selfhost/native_history.parts/limits.t4"),
        Path("testdata/selfhost/native_history.parts/mutate.t4"),
        Path("testdata/selfhost/native_history.parts/packages.t4"),
        Path("testdata/selfhost/native_history.parts/performance.t4"),
        Path("testdata/selfhost/native_history.parts/property.t4"),
        Path("testdata/selfhost/native_history.parts/publication.t4"),
        Path("testdata/selfhost/native_history.parts/reports.t4"),
        Path("testdata/selfhost/native_history.parts/retention.t4"),
        Path("testdata/selfhost/native_history.parts/runners.t4"),
        Path("testdata/selfhost/native_history.parts/scheduling.t4"),
        Path("testdata/selfhost/native_history.parts/typed.t4"),
        Path("testdata/selfhost/native_history.parts/units.t4"),
        Path("testdata/selfhost/native_history.parts/workflow.t4"),
        Path("tools/native_verify/cases.json"),
    }
    # Never silently drop the source coordinator's runtime input contract.
    # Additional fixture files must also be admitted by this clean-room allowlist.
    manifest = Path("tools/native_verify/inputs.json")
    if os.path.lexists(ROOT / manifest):
        require((ROOT / manifest).is_file(), manifest)
        inputs.add(manifest)
    for name in ("bootstrap", "selfhost", "format"):
        inputs.add(Path(f"scripts/dev/{name}.sh"))
    catalog = ROOT / "tetra-compiler/runtime/toolchain.index"
    allowed = (".t4", ".tetra", ".index", ".tmpl", ".list", ".json", ".js", ".mjs", ".o",
               ".wasm", ".h")
    for name in catalog.read_text().splitlines()[1::2]:
        path = Path(name)
        require(path.suffix in allowed and not path.is_absolute() and ".." not in path.parts, path)
        inputs.add(path)
    for line in (ROOT / "cli/internal/cmd/smoke.list").read_text().splitlines():
        if line.startswith(" "):
            path = Path(line.strip())
            require(path.suffix in (".t4", ".tetra"), path)
            inputs.add(path)
    for base in ("tetra-compiler", "lib", "runtime/selfhost", "tools/native_verify",
                 "examples", "packages"):
        for here, dirs, files in os.walk(ROOT / base):
            dirs[:] = [d for d in dirs if not d.startswith(".")]
            for name in files:
                selected = name.endswith((".t4", ".tetra", ".index", ".capsule", ".lock"))
                if selected or (base in ("lib", "examples", "packages") and
                                name.endswith((".json", ".workspace"))):
                    inputs.add((Path(here) / name).relative_to(ROOT))
    for rel in sorted(inputs):
        source = ROOT / rel
        require(source.resolve() == source and source.is_relative_to(ROOT), rel)
        dest = root / rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(source, dest)
        dest.chmod(0o600)
    print(f"Staged {len(inputs)} non-executable inputs. No Go files or SDK.", flush=True)


def shell_tools():
    mounts = []
    libraries = set()
    for name in TOOLS:
        binary = "/usr/bin/" + name
        mounts += ["--ro-bind", binary, "/bin/" + name]
        deps = subprocess.check_output(
            ["/usr/bin/ldd", binary], text=True, env={"PATH": "/usr/bin", "LC_ALL": "C"}
        )
        libraries.update(p for p in deps.split() if p.startswith("/"))
    for path in sorted(libraries):
        require(".so" in path and Path(path).is_file(), path)
        mounts += ["--ro-bind", path, path]
    return mounts


def linux_libraries(names):
    # The native linker reads the symbol tables of the application's Linux providers.
    # Bind the requested shared objects without mounting any host tool directories.
    search = ("/usr/lib/x86_64-linux-gnu", "/lib/x86_64-linux-gnu", "/usr/lib64", "/usr/lib")
    mounts = []
    for name in names:
        source = next((Path(d) / name for d in search if (Path(d) / name).is_file()), None)
        require(source, "missing Linux system library: " + name)
        mounts += ["--ro-bind", str(source), "/usr/lib/" + name]
    return mounts


def desktop_libraries():
    return linux_libraries((
        "libc.so.6", "libm.so.6", "libwayland-client.so.0", "libwayland-cursor.so.0",
        "libX11.so.6", "libX11-xcb.so.1", "libxcb.so.1", "libXi.so.6", "libXrandr.so.2",
        "libXcursor.so.1", "libxkbcommon.so.0", "libxkbcommon-x11.so.0", "libharfbuzz.so.0",
        "libfreetype.so.6", "libvulkan.so.1",
    ))


class Sandbox:
    def __init__(self, root, project):
        self.root = root
        self.tools = shell_tools()
        self.base = [
            "bwrap", "--unshare-all", "--die-with-parent", "--new-session", "--clearenv",
            "--bind", str(root), "/src", "--bind", str(project), "/project",
            "--proc", "/proc", "--dev", "/dev", "--dir", "/empty", "--dir", "/temp",
            "--setenv", "TMPDIR", "/temp", "--setenv", "XDG_CACHE_HOME", "/temp/cache",
        ]
        self.calls = 0

    def run(self, *args, cwd="/src", override=None, fail=None, data=b"", extra=()):
        shell = args[0] == "/bin/bash"
        options = self.base + (self.tools if shell else [])
        options += ["--chdir", cwd, "--setenv", "PATH", "/bin" if shell else "/empty"]
        if override:
            options += ["--setenv", "TETRA_STAGE0", override]
        result = subprocess.run(
            [*options, *extra, "--", *args], input=data, capture_output=True, timeout=150
        )
        if fail is None:
            ok = result.returncode == 0
        else:
            ok = result.returncode in (1, 2) and fail in result.stderr
        require(ok, (args, result.returncode, result.stdout, result.stderr))
        self.calls += 1
        return result.stdout


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def install(box, root, project, expected):
    output = box.run(*BOOT).decode()
    print(output, end="", flush=True)
    hashes = re.findall(r"^([0-9a-f]{64})  .*/stage[123]/tetra$", output, re.M)
    digest = sha(root / "tetra")
    require(len(hashes) == 3 and hashes[1:] == [digest, digest], hashes)
    require(expected is None or digest == expected, digest)
    require(sha(root / "t") == digest, "launchers differ")

    # Remove the bundled seed completely and rebuild only from the installed compiler.
    saved = (root / SEED).read_bytes()
    (root / SEED).unlink()
    box.run(*BOOT, "--self-host", "-o", "/project/rebuilt", override="/src/t")
    require(sha(project / "rebuilt") == digest, "native override changed output")
    (root / SEED).write_bytes(saved)
    box.run("/src/t", "build", "--bundle-toolchain", "-o", "/project/direct", "tetra-compiler")
    require(sha(project / "direct") == digest, "direct rebuild changed output")
    return digest


def reject_bad_install(box, root, digest):
    box.run(*BOOT, "--self-host", "-o", "t", fail=b"new output file")
    box.run(*BOOT, "--reference-check", "./t", fail=b"Expected a Go CLI")
    seed = root / SEED
    packed = seed.read_bytes()
    seed.write_bytes(packed[:-1])
    box.run(*BOOT, fail=b"compressed seed checksum mismatch")
    seed.write_bytes(packed)
    manifest = seed.with_suffix(".sha256")
    original = manifest.read_text()
    manifest.write_text(original.splitlines()[0] + "\n" + "0" * 64 + "  linux-x64\n")
    box.run(*BOOT, fail=b"native seed checksum mismatch")
    manifest.write_text(original)
    require(sha(root / "tetra") == sha(root / "t") == digest, "failed install changed files")

    (root / "t").rename(root / "backup")
    (root / "t").symlink_to("backup")
    box.run(*BOOT, fail=b"refusing to replace")
    require((root / "t").is_symlink(), "replaced symlink")
    (root / "t").unlink()
    os.mkfifo(root / "t")
    box.run(*BOOT, fail=b"refusing to replace")
    (root / "t").unlink()
    (root / "backup").rename(root / "t")

    # Interrupt only the second replacement. Both original directory entries must survive.
    wrapper = root / "fail-second"
    wrapper.write_text(
        '#!/bin/bash\nif [[ $3 == */new-t && $4 == t ]]; then\n'
        '  echo "second rename failed" >&2\n  exit 1\nfi\nexec /bin/rename "$@"\n'
    )
    wrapper.chmod(0o700)
    old = [(root / tool).stat().st_ino for tool in ("tetra", "t")]
    mounts = ["--ro-bind", "/usr/bin/mv", "/bin/rename", "--ro-bind", str(wrapper), "/bin/mv"]
    box.run(*BOOT, extra=mounts, fail=b"second rename failed")
    wrapper.unlink()
    for tool, inode in zip(("tetra", "t"), old):
        path = root / tool
        require(path.stat().st_ino == inode and sha(path) == digest, "rollback failed")
    require(not list(root.glob(".tetra-install-*")), "installer left temporary files")


def editor(box):
    bad = (ROOT / "testdata/selfhost/invalid_bound.t4").read_text()
    document = {"uri": "file:///project/main.t4", "version": 1, "languageId": "tetra", "text": bad}
    data = b""
    for request in (
        {"method": "initialize", "params": {}, "id": 0}, {"method": "initialized", "params": {}},
        {"method": "textDocument/didOpen", "params": {"textDocument": document}},
        {"method": "shutdown", "params": None, "id": 1}, {"method": "exit"},
    ):
        body = json.dumps({"jsonrpc": "2.0", **request}).encode()
        data += b"Content-Length: %d\r\n\r\n" % len(body) + body
    output = box.run("/src/t", "lsp", "--stdio", cwd="/project", data=data)
    replies = []
    while output:
        header, tail = output.split(b"\r\n\r\n", 1)
        length = int(header.removeprefix(b"Content-Length: "))
        require(0 < length <= len(tail), header)
        replies.append(json.loads(tail[:length]))
        output = tail[length:]
    require(replies[0]["result"]["capabilities"]["positionEncoding"] == "utf-16", replies)
    require(replies[-1]["id"] == 1 and replies[-1]["result"] is None, replies)
    reports = [r["params"] for r in replies if r.get("method") == "textDocument/publishDiagnostics"]
    require(reports[0]["uri"] == document["uri"] and reports[0]["diagnostics"], replies)


def supervision(box, project, runtime):
    box.run("./t", "build", "-I", "tetra-compiler", "-I", ".",
            "testdata/selfhost/native_capture.t4", "-o", "/project/native-capture", extra=runtime)
    folder = "capture space δ"
    (project / folder).mkdir()
    result = box.run("/project/native-capture", cwd=f"/project/{folder}", extra=runtime,
                     data=b"must not reach the child")
    require(result == b"capture: argv, streams, capacity, deadlines, reaping\n", result)
    box.run("./t", "build", "-I", "tetra-compiler", "-I", ".",
            "testdata/selfhost/native_cancel.t4", "-o", "/project/native-cancel", extra=runtime)
    for mode in ("inline", "files", "worker", "launch", "collect", "file-launch", "file-collect"):
        (project / mode).mkdir()
        cwd = f"/project/{mode}"
        mounts = runtime + ["--ro-bind", str(box.root / "tetra"), cwd + "/tetra",
                            "--ro-bind", str(box.root / "lib"), cwd + "/lib"]
        output = box.run("/project/native-cancel", mode, cwd=cwd, extra=mounts)
        require(output == f"{mode}: tree reclaimed, sibling alive, no report\n".encode(), output)


def closures(box, project, runtime):
    probe = "/project/native-closure"
    box.run("./t", "build", "-I", "tetra-compiler", "-I", ".",
            "testdata/selfhost/native_closure.t4", "-o", probe, extra=runtime)
    for product, args in (
        (box.root / "tetra", ("--bundle-toolchain", "-I", ".", "tetra-compiler")),
        (project / "verify", ("-I", "tetra-compiler", "-I", ".", "tools/native_verify/main.t4")),
    ):
        target = "measured-" + product.name
        data = box.run(probe, "build", *args, "-o", "/project/" + target, extra=runtime)
        graph = json.loads(data)
        nodes = graph["modules"]
        require(graph["schema"] == "tetra.compiler.closure.v1" and
                len(nodes) == graph["module_count"] > 0 and
                sum(len(n["targets"]) for n in nodes) == graph["imports"] > 0 and
                sum(n["fragments"] for n in nodes) == graph["fragments"], target)
        require(sha(product) == sha(project / target), target)
    require(not box.run(probe, "check", "testdata/selfhost/invalid_bound.t4",
                        fail=b"does not prove where", extra=runtime), "graph on failed check")
    path = "examples/cli/smoke/basic/tooling_tests.tetra"
    graph = json.loads(box.run("./t", "test", "--list", "--require-tests", "--report=json",
                               "--test-graph", path))
    require(graph == {"schema": "tetra.test.graph.v1", "units": [
        {"filename": path, "modules": [{"name": "@root", "imports": [],
                                        "files": [[path, sha(box.root / path)]]}]}
    ]}, graph)


def workflows(box, project):
    run = box.run
    require(run("./tetra", "version") == run("./t", "version") != b"", "version mismatch")
    for command, count in (("features", 69), ("formats", 10)):
        result = json.loads(run("/src/t", command, "--format=json", cwd="/project"))
        require(len(result[command]) == count, command)
    doctor = json.loads(run("/src/tetra", "doctor", "--format=json", cwd="/project"))
    require(doctor["status"] == "pass", doctor)
    require(b"linux-x64" in run("./t", "targets"), "missing native target")
    run("./tetra", "check", "tetra-compiler")
    run("./t", "build", "-O3", "-o", "/project/fib", "testdata/selfhost/recursive.t4")
    require(run("/project/fib").strip() == b"native recursion", "unexpected program output")
    run("./tetra", "run", "-O3", "--actor-workers=1", "testdata/selfhost/actor_state.t4")
    run("./t", "check", "testdata/selfhost/invalid_bound.t4", fail=b"does not prove where")
    require(b"PASS math" in run("./t", "test", "examples/cli/smoke/basic/tooling_tests.tetra"),
            "test runner did not run math")
    # lib.core.process imports environ. Expose libc only for this executable,
    # and the ELF interpreter only when running it. No shell or SDK is mounted.
    libc = linux_libraries(("libc.so.6",))
    loader = "/lib64/ld-linux-x86-64.so.2"
    runtime = libc + ["--ro-bind", loader, loader]
    # The compiler's WebAssembly execution backends are not in this filesystem.
    # The native lane must still run every host-side check, including the ABI matrix.
    run("./t", "build", "-I", "tetra-compiler", "-I", ".", "testdata/selfhost/native_core.t4",
        "-o", "/project/native-core", extra=libc)
    core = run("/project/native-core", "native", extra=runtime)
    require(core == b"native: verified 85 native core invocations\n", core)
    supervision(box, project, runtime)
    run("./t", "build", "-I", "tetra-compiler", "-I", ".", "tools/native_verify/main.t4",
        "-o", "/project/verify", extra=libc)
    closures(box, project, runtime)
    run("./t", "build", "-I", "tetra-compiler", "-I", ".", "testdata/selfhost/native_bounds.t4",
        "-o", "/project/native-bounds", extra=runtime)
    (project / "bounds").mkdir(mode=0o700)
    shutil.copy(project / "verify", project / "bounds/verify")
    bounds = run("/project/native-bounds", cwd="/project/bounds", extra=runtime)
    require(bounds == b"6 SHA-256 vectors and 8 report boundaries passed\n", bounds)
    receipt = json.loads(run("/project/verify", "run", "--compiler", "./t", "--jobs", "4",
                             extra=runtime))
    expected = json.loads((ROOT / "tools/native_verify/cases.json").read_bytes())
    require(receipt["exit_code"] == 0 and receipt["total"] == len(expected) > 0, receipt)
    require(receipt["graph_complete"] and receipt["schema"] == "tetra.verify.native.v2",
            receipt)
    subset = json.loads(run("/project/verify", "run", "--compiler", "./t", "--jobs", "4",
                            "--affected", extra=runtime))
    require(subset["partial"] and 0 < subset["selected"] < len(expected) and
            subset["sources_sha256"] == receipt["sources_sha256"], subset)
    derived = json.loads(run("/project/verify", "history", subset["attempt"], extra=runtime))
    require(derived["state"] == "partial" and derived["parent"] == receipt["attempt"] and
            derived["selected"] == subset["selected"] and derived["exit_code"] == 0, derived)
    replay = json.loads(run("/project/verify", "repro", receipt["attempt"], "--compiler", "./t",
                            extra=runtime))
    require(not replay["outcomes_changed"] and replay["replay_of"] == receipt["attempt"], replay)
    require(replay["graph_sha256"] == receipt["graph_sha256"] and
            replay["dependencies_sha256"] == receipt["dependencies_sha256"], replay)
    saved = json.loads(run("/project/verify", "history", replay["attempt"], extra=runtime))
    require(saved["state"] == "verified" and saved["outcome"] == "pass" and
            saved["total"] == len(expected) and saved["attempt"] == replay["attempt"], saved)
    gate = json.loads(run("/project/verify", "source-gate", "--compiler", "./t",
                          extra=runtime))
    observed = [[r["index"], r["filename"], r["name"]] for r in gate["results"]]
    require(gate["total"] == gate["passed"] == len(expected) and gate["failed"] == 0 and
            observed == [r[1:] for r in expected], "source gate did not emit the full suite")
    run("./t", "build", "-I", "tetra-compiler", "-I", ".", "testdata/selfhost/native_history.t4",
        "-o", "/project/native-history", extra=libc)
    for mode, expected_message in (
        ("bisect", b"Native regression intervals passed."),
        ("retention", b"Native retention and recovery passed."),
        ("limits", b"Native argument limits passed."),
        ("property", b"Native property and replay passed."),
        ("typed", b"Native typed properties passed."),
        ("mutate", b"Native mutation checks passed."),
        ("performance", b"Native performance checks passed."),
        ("reports", b"Native report checks passed."),
        ("gate", b"Native source gate checks passed."),
        ("instability", b"Native instability checks passed."),
        ("workflow", b"Native workflow checks passed."),
        ("affected", b"Native affected checks passed."),
        ("lineage", b"Native lineage: 17 selections, 6 full witnesses."),
        ("assets", b"Native declared inputs passed."),
        ("asset-profiles", b"Native asset profiles passed."),
        ("generation", b"Native generated inputs passed."),
        ("handoff", b"Native input handoff passed."),
        ("publication", b"Native publication checks passed."),
        ("interrupt", b"Native interruption checks passed."),
        ("skips", b"Native skip proof checks passed."),
        ("experiments", b"Native experiment checks passed."),
        ("scheduling", b"Native scheduling checks passed."),
        ("runners", b"Native runner cache checks passed."),
        ("budget", b"Native compiler budget checks passed."),
        ("image", b"Native source image checks passed."),
        ("units", b"Native compilation unit checks passed."),
        ("eviction", b"Native runner eviction checks passed."),
        ("cache-pressure", b"Native runner inventory pressure passed."),
        ("costs", b"Native scheduling history checks passed."),
    ):
        directory = project / mode
        directory.mkdir(mode=0o700)
        if mode == "budget":
            shutil.copy(box.root / "testdata/selfhost/compiler_budget.t4src", directory)
        shutil.copy(project / "verify", directory / "verify")
        result = run("/project/native-history", "/src/t", mode, cwd=f"/project/{mode}",
                     extra=runtime)
        require(result.strip() == expected_message, (mode, result))

    sample = project / "format me.t4"
    sample.write_text("func main()->Int:\n  return 0\n")
    run(*FORMAT, "--check", sample.name, cwd="/project", fail=b"not formatted")
    run(*FORMAT, sample.name, cwd="/project")
    require(sample.read_text() == "func main() -> Int:\n    return 0\n", sample)
    run(*FORMAT, "--check", sample.name, cwd="/project")
    projects(run, project)


def projects(run, project):
    run("/src/t", "new", "app", "--lock", "Tiny", cwd="/project")
    for args in (("project", "sync", "--check"), ("check",), ("run",)):
        run("/src/tetra", *args, ".", cwd="/project/Tiny")
    tests = run("/src/t", "test", ".", cwd="/project/Tiny")
    require(b"1/1 passed" in tests, tests)
    run("/src/t", "eco", "pack", "--project", "Tiny/Capsule.t4", "-o", "app.tdx",
        cwd="/project")
    run("/src/tetra", "eco", "unpack", "app.tdx", "-C", "consumer", cwd="/project")
    for name in ("Capsule.t4", "src/main.t4"):
        require(sha(project / "consumer" / name) == sha(project / "Tiny" / name), name)
    run("/src/t", "run", "consumer", cwd="/project")
    run("/src/t", "new", "surface-app", "--template=studio", "Studio", cwd="/project")
    run("/src/t", "build", "--target=wasm32-web", "Studio", "-o", "ui.wasm", cwd="/project")
    require((project / "ui.wasm").read_bytes().startswith(b"\0asm"), "no Web module")
    require((project / "ui.surface-v2-text.wasm").is_file(), "missing Web text runtime")
    link = ("/src/t", "build", "-O3", "--allocator=arena", "Studio", "-o", "app")
    run(*link, cwd="/project", fail=b"missing system library")
    require(not (project / "app").exists(), "incomplete output on failed link")
    run(*link, cwd="/project", extra=desktop_libraries())
    require((project / "app").read_bytes().startswith(b"\x7fELF"), "no Linux app")
    shader = ("--shader-entry=tint", "--shader-pixel-format=rgba8unorm",
              "--shader-gpu", "testdata/selfhost/color.t4")
    run("./t", "build", "--emit=spirv", "-o", "/project/tint.spv", *shader)
    require((project / "tint.spv").read_bytes()[:4] == b"\x03\x02\x23\x07", "no SPIR-V")
    run("./t", "build", "--emit=shader-c", "-o", "/project/tint.c", *shader)
    require(b"tint" in (project / "tint.c").read_bytes(), "no C shader")


def standalone(root):
    isolated = root.parent / "bin"
    isolated.mkdir()
    project = root.parent / "scratch"
    project.mkdir()
    for name in ("t", "tetra"):
        shutil.copy(root / name, isolated / name)
    test = isolated / "testdata/selfhost"
    test.mkdir(parents=True)
    for name in ("color.t4", "actor_state.t4"):
        shutil.copy(root / "testdata/selfhost" / name, test / name)
    box = Sandbox(isolated, project)
    run = box.run
    doctor = json.loads(run("./tetra", "doctor", "--format=json"))
    require(doctor["status"] == "pass", doctor)
    require(b"verified compiler bundle" in run("./t", "doctor"), doctor)
    for target, expected in (("linux-x64", 14), ("wasm32-wasi", 5), ("wasm32-web", 5)):
        report = json.loads(run("./t", "test", "--target", target, "--abi", "--report=json"))
        require(report["target"] == target and report["failed"] == 0, report)
        require(report["total"] == report["passed"] == len(report["results"]) == expected,
                report)
        require(all(row["passed"] for row in report["results"]), report)
    run("./t", "test", "--target=wasm32-web", "--atomic-stress", fail=b"not implemented")
    require(len(json.loads(run("./t", "features", "--format=json"))["features"]) == 69,
            "features missing from standalone compiler")
    run("./tetra", "run", "--actor-workers=1", "testdata/selfhost/actor_state.t4")
    projects(run, project)
    # Corrupt a catalogued input, then the lookup table. Neither may be used.
    data = bytearray((isolated / "t").read_bytes())
    metadata = (root / "compiler/driver/feature_catalog.json").read_bytes()
    position = data.rindex(metadata)
    data[position] ^= 1
    (isolated / "t").write_bytes(data)
    run("./t", "features", fail=b"corrupt bundled compiler asset")
    require(b"missing or corrupt compiler bundle" in run("./t", "doctor", fail=b""),
            "doctor did not identify the corrupt asset")
    data[position] ^= 1
    data[-14] ^= 1
    (isolated / "t").write_bytes(data)
    run("./t", "features", fail=b"compiler asset not found")
    require(b"missing or corrupt compiler bundle" in run("./t", "doctor", fail=b""),
            "doctor did not identify the corrupt catalog")
    print(f"Bare compiler: {box.calls} invocations with no source checkout.")
    return box.calls


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--expect-hash", help="require this SHA-256 for all native rebuilds")
    args = parser.parse_args()
    cache = ROOT / ".cache"
    cache.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="native-clean-", dir=cache) as tmp:
        root = Path(tmp) / "src"
        project = Path(tmp) / "project"
        project.mkdir()
        stage(root)
        box = Sandbox(root, project)
        digest = install(box, root, project, args.expect_hash)
        workflows(box, project)
        editor(box)
        count = standalone(root)
        reject_bad_install(box, root, digest)
        print(f"Passed {count + box.calls} Go-free invocations. Native SHA-256: {digest}")


if __name__ == "__main__":
    main()
