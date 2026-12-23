#!/usr/bin/env python3
"""Check the native compiler's pinned assets, or print one regenerated index."""
import hashlib
import re
import struct
import subprocess
import sys
from collections import defaultdict
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
LIBRARY = (
    "packages/tetra-surface/lib/engine",
    "packages/tetra-surface/lib/platform",
    "packages/tetra-ui/lib/ui",
    "packages/tetra-ui/lib/support",
    "lib/core/math",
    "lib/core/string",
    "lib/core/base/math.tetra",
    "lib/core/base64.tetra",
    "lib/sys/linux.t4",
)
STANDARD = (
    "lib/core", "lib/experimental", "lib/sys", "packages/tetra-surface/lib/core",
    "packages/tetra-surface/lib/surface", "packages/tetra-ui/lib/tdlib",
)
TEMPLATES = ROOT / "cli/internal/cmd/scaffold/templates"


def digest(data):
    return hashlib.sha256(data).hexdigest()


def sources(roots):
    files = subprocess.check_output(
        ["rg", "--files", "-g", "*.t4", "-g", "*.tetra", *roots], cwd=ROOT
    )
    modules = defaultdict(list)
    for name in sorted(files.decode().splitlines()):
        text = (ROOT / name).read_text()
        match = re.search(r"^module ([a-zA-Z0-9_.]+)", text, re.M)
        if not match:
            raise ValueError(f"missing module declaration in {name}")
        modules[match[1]].append(name)
    return modules


def merged(name, ordered):
    if len(ordered) == 1:
        return (ROOT / ordered[0]).read_bytes()
    texts = [(ROOT / path).read_text() for path in ordered]
    imports = dict.fromkeys(
        pair for text in texts for pair in re.findall(r"^import (\S+)(?: as (\w+))?", text, re.M)
    )
    result = f"module {name}\n"
    for path, alias in imports:
        suffix = f" as {alias}" if alias and alias != path.split(".")[-1] else ""
        result += f"import {path}{suffix}\n"
    result += "\n"
    for body in texts:
        result += "\n".join(
            line for line in body.split("\n")
            if not line.strip().startswith(("module ", "import ", "pub import "))
        )
        if not result.endswith("\n"):
            result += "\n"
    return result.encode()


def encode(modules, portable):
    lines = []
    for name, files in sorted(modules.items()):
        primary = [f for f in files if ".parts/" not in f]
        if len(primary) != 1:
            raise ValueError(f"expected one primary file for {name}")
        # Match the source loader: only a sibling .parts directory augments
        # this primary. Other trees may retain older files with the same module.
        parts = Path(primary[0]).with_suffix(".parts")
        ordered = primary + sorted(f for f in files if Path(f).parent == parts)
        lines.append(name + " " + digest(merged(name, ordered)) if portable else name)
        for path in ordered:
            lines.extend(("+" + path, digest((ROOT / path).read_bytes())))
    if max(map(len, lines)) > 100:
        raise ValueError("provider index line longer than 100 columns")
    return ("\n".join(lines) + "\n").encode()


def template_names():
    source = (ROOT / "tetra-compiler/driver/templates.t4").read_text()
    return re.findall(r'^    add\("([A-Za-z0-9_./-]+)"\)', source, re.M)


def template_pin():
    result = hashlib.sha256()
    for path in template_names():
        for blob in (path.encode(), (TEMPLATES / (path + ".tmpl")).read_bytes()):
            result.update(struct.pack("<I", len(blob)))
            result.update(blob)
    return result.hexdigest()


def toolchain(catalogs):
    """Pin only inputs used by the installed native CLI, never compiler or cache trees."""
    paths = {
        "cli/internal/cmd/smoke.list", "compiler/driver/feature_catalog.json",
        "compiler/frontend/formats/catalog.json", "compiler/frontend/module/interpolation.t4",
        "compiler/codegen/cpuraster/runtime.h", "scripts/tools/wasi_run_module.mjs",
        "runtime/selfhost/privacy_token_linux_x64.tetra", "runtime/selfhost/fault_linux_x64.tetra",
    }
    for name, content in catalogs.items():
        paths.add(f"tetra-compiler/runtime/{name}.index")
        paths.update(row[1:] for row in content.decode().splitlines() if row.startswith("+"))
    paths.update(f"cli/internal/cmd/scaffold/templates/{p}.tmpl" for p in template_names())
    assets = (ROOT / "tetra-compiler/link/web_assets.t4").read_text()
    paths.update(re.findall(r'read\(\d+, "([^"]+\.(?:js|wasm))"', assets))
    for name in ("host_wayland", "v2_assets", "v2_text", "v2_vulkan"):
        paths.add(f"packages/tetra-surface/objects/surface_{name}_linux_x64.o")
    for name in ("actors", "actor_certs", "actor_tls", "execution", "fault_signals", "heap",
                 "holders", "surface", "telemetry", "text_editor", "tls_port"):
        paths.add(f"tetra-compiler/runtime/{name}.t4")
    for base in ("heap", "actors"):
        parts = ROOT / f"tetra-compiler/runtime/{base}.parts"
        paths.update(str(p.relative_to(ROOT)) for p in parts.glob("*.t4"))
    rows = []
    for name in sorted(paths):
        path = ROOT / name
        if path.resolve() != path or not path.is_relative_to(ROOT) or not path.is_file():
            raise ValueError(f"invalid toolchain input: {name}")
        data = path.read_bytes()
        if len(name) > 100 or len(data) >= 1 << 24 or not data:
            raise ValueError(f"invalid toolchain input size: {name}")
        rows.append(f"{len(data):08d} {digest(data)}\n{name}\n")
    return "".join(rows).encode("ascii")


def main():
    portable = sources(LIBRARY)
    standard = {n: f for n, f in sources(STANDARD).items() if n not in portable}
    catalogs = {"library": encode(portable, True), "standard": encode(standard, False)}
    if len(sys.argv) == 1 or sys.argv[1:] == ["--emit", "toolchain"]:
        catalogs["toolchain"] = toolchain(catalogs)
    if len(sys.argv) > 1:
        if len(sys.argv) != 3 or sys.argv[1] != "--emit" or sys.argv[2] not in catalogs:
            raise SystemExit("usage: selfhost_assets.py [--emit library|standard|toolchain]")
        sys.stdout.buffer.write(catalogs[sys.argv[2]])
        return
    failures = []
    for name, content in catalogs.items():
        owner = "runtime/bundle" if name == "toolchain" else "frontend/providers"
        frontend = ROOT / f"tetra-compiler/{owner}.t4"
        path = ROOT / f"tetra-compiler/runtime/{name}.index"
        pin = digest(content)
        print(f"{name}: {pin}")
        if path.read_bytes() != content or pin not in frontend.read_text():
            failures.append(name)
    pin = template_pin()
    print(f"templates: {pin}")
    if pin not in (ROOT / "tetra-compiler/driver/templates.t4").read_text():
        failures.append("templates")
    heap = ROOT / "tetra-compiler/runtime/heap.parts"
    heap_parts = tuple("heap.parts/" + p.stem for p in sorted(heap.glob("*.t4")))
    if not heap_parts:
        failures.append("heap.parts")
    for consumer, names in (
        ("driver/tls_worker", ("tls_port",)),
        ("driver/actor_link", ("actor_tls", "actor_certs")),
        ("frontend/catalog", ("actors", "actors.parts/desktop", "actors.parts/futures",
                              "actors.parts/workers", "actors.parts/reactor",
                              "actors.parts/descriptors", "heap", *heap_parts, "surface",
                              "text_editor")),
    ):
        owner = (ROOT / f"tetra-compiler/{consumer}.t4").read_text()
        for name in names:
            pin = digest((ROOT / f"tetra-compiler/runtime/{name}.t4").read_bytes())
            if pin not in owner:
                failures.append(name)
    if failures:
        raise SystemExit("stale native compiler assets: " + ", ".join(failures))


if __name__ == "__main__":
    main()
