"""Replay the frozen Go corpus with a native compiler, without running extracted programs."""
import argparse
import ast
import concurrent.futures
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import struct
import subprocess
import tempfile
import warnings
from collections import Counter

ROOT = Path(__file__).resolve().parents[2]
LEDGER = ROOT / 'tetra-compiler' / 'MIGRATION.md'
TESTS = ("compiler", "cli", "tools/scriptstest")
PROGRAMS = ("examples", "benchmarks", "testdata", "compiler", "cli", "lib", "packages", "runtime")
ENTRY = re.compile(r"(?m)^(?:pub )?(?:async )?func main\(")
MODULE = re.compile(r"(?m)^module ([a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*)\s*$")
TEMPLATE = re.compile(r"(?<!%)%[0-9.]*[sdvq]")
RAW = re.compile(r"`([^`]+)`")
QUOTED = re.compile(r'"(?:[^"\\\n]|\\.)*"')


def digest(data):
    return hashlib.sha256(data).hexdigest()


def restore(snapshot, destination, ledger):
    """Copy only the ledger's inputs. Unlisted files must not affect import resolution."""
    manifest = (snapshot / "original.sha256").read_bytes()
    if digest(manifest) != pinned(ledger, "6,681 starting files"):
        raise ValueError("starting file manifest fingerprint mismatch")
    source = (snapshot / "original").resolve(strict=True)
    names = []
    for line in manifest.decode().splitlines():
        expected, name = line.split("  ", 1)
        path = source / name
        if (Path(name).is_absolute() or ".." in Path(name).parts or
                path.resolve(strict=True) != path or not path.is_file()):
            raise ValueError(f"invalid frozen input: {name}")
        data = path.read_bytes()
        if digest(data) != expected:
            raise ValueError(f"frozen input fingerprint mismatch: {name}")
        output = destination / name
        output.parent.mkdir(parents=True, exist_ok=True)
        with output.open("xb") as handle:
            handle.write(data)
        names.append(name)
    return names


def files(roots, *suffixes, root=ROOT, names=None):
    if names is None:
        args = ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", *roots]
        names = subprocess.check_output(args, cwd=root).decode().split("\0")
    prefixes = tuple(directory + "/" for directory in roots)
    for name in sorted(names):
        if name.startswith(prefixes) and name.endswith(suffixes) and (root / name).is_file():
            yield Path(name)


def literals(data):
    for match in RAW.finditer(data):
        yield match.start(), match[1]
    for match in QUOTED.finditer(data):
        if "func main(" not in match[0]:
            continue
        with warnings.catch_warnings():
            warnings.simplefilter("ignore")
            try:
                value = ast.literal_eval(match[0])
            except (SyntaxError, ValueError):
                continue
        yield match.start(), value


def inventory(root=ROOT, names=None):
    cases = {}
    for path in files(TESTS, "_test.go", root=root, names=names):
        data = (root / path).read_text()
        for offset, source in literals(data):
            source = source.strip("\n")
            if not ENTRY.search(source) or TEMPLATE.search(source) or "\0" in source:
                continue
            key = digest(source.encode())[:12]
            value = dict(path=str(path), line=data.count("\n", 0, offset) + 1, src=source + "\n")
            if cases.setdefault(key, value)["src"] != value["src"]:
                raise ValueError(f"collision at {key}")
    for path in files(PROGRAMS, ".t4", ".tetra", ".t4src", root=root, names=names):
        capsule = path.name == "Capsule.t4"
        if not capsule and not ENTRY.search((root / path).read_text(errors="replace")):
            continue
        name = str(path.parent if capsule else path)
        cases[name] = dict(path=name, hash=digest((root / path).read_bytes()))
    return {key: cases[key] for key in sorted(cases)}


def fingerprint(cases):
    return digest(json.dumps(cases, sort_keys=True, separators=(",", ":")).encode())


def pinned(ledger, label):
    match = re.search(rf"^- {re.escape(label)}: `([0-9a-f]{{64}})`$", ledger, re.M)
    if not match:
        raise ValueError(f"missing fingerprint: {label}")
    return match[1]


def verdicts(ledger, mode, cases):
    block = re.search(rf"### Go {mode}\n\n```hex\n([0-9a-f\n]+)\n```", ledger)
    if not block:
        raise ValueError(f"missing Go {mode} results")
    bits = bytes.fromhex(block[1])
    if len(bits) != (len(cases) + 7) // 8:
        raise ValueError(f"wrong length of Go {mode} results")
    table = {key: (bits[i // 8] >> (i % 8)) & 1 for i, key in enumerate(cases)}
    if fingerprint(table) != pinned(ledger, f"Go {mode} map"):
        raise ValueError(f"Go {mode} fingerprint mismatch")
    return table


def decisions(ledger, expected):
    """Each review is bound to exact input ordinals and all four verdicts."""
    keys = list(expected["check"])
    notes = {}
    groups = set()
    blocks = re.findall(
        r"^### Decision ([a-z0-9-]+)\n\n([^#`]+?)\n\n```cases\n([^`]+)\n```$",
        ledger, re.M,
    )
    if not blocks or len(blocks) != ledger.count("```cases\n"):
        raise ValueError("missing or malformed compatibility decision")
    for group, evidence, rows in blocks:
        if group in groups or not evidence.strip():
            raise ValueError(f"missing evidence or repeated decision: {group}")
        groups.add(group)
        for row in rows.splitlines():
            fields, _, reason = row.partition(" | ")
            code, *indices = fields.split()
            if not re.fullmatch("[01]{4}", code) or code[:2] == code[2:] or not indices:
                raise ValueError(f"invalid decision: {row}")
            difference = list(zip(code[:2], code[2:], strict=True))
            if (("0", "1") in difference) != bool(reason.strip()):
                raise ValueError(f"wrong diagnostic requirement: {row}")
            for index in indices:
                if not index.isdecimal() or int(index) >= len(keys):
                    raise ValueError(f"invalid case ordinal: {index}")
                key = keys[int(index)]
                baseline = str(expected["check"][key]) + str(expected["build"][key])
                if key in notes or code[:2] != baseline:
                    raise ValueError(f"duplicate or incorrect reference verdict: {key}")
                notes[key] = (group, code[2:], reason)
    return notes


def legacy_targets(ledger, cases, root=ROOT, names=None):
    """The frozen legacy app manifests have one target and a conventional entry."""
    inputs = {}
    targets = {}
    for path in files(PROGRAMS, "Tetra.capsule", root=root, names=names):
        entry = str(path.parent / "src/main.tetra")
        if entry not in cases:
            continue
        raw = (root / path).read_bytes()
        inputs[str(path)] = digest(raw)
        target, = re.findall(r'(?m)^\s*target "([^"]+)"$', raw.decode())
        targets[entry] = target
    if fingerprint(inputs) != pinned(ledger, "Legacy entry manifests"):
        raise ValueError("legacy manifests changed; use the frozen inputs")
    return targets


def product_error(path, target="linux-x64"):
    """Check the requested product without executing code from Go test literals."""
    try:
        info = path.lstat()
    except FileNotFoundError:
        return "no product"
    if not stat.S_ISREG(info.st_mode):
        return "expected a regular executable or module"
    if target in ("wasm32-wasi", "wasm32-web"):
        # Parse and type-check the entire module. Do not instantiate it.
        script = """
            const mod = new WebAssembly.Module(require('node:fs').readFileSync(process.argv[1]));
            const wasi = process.argv[2] === 'wasm32-wasi';
            const entry = wasi ? '_start' : 'tetra_main';
            const imports = WebAssembly.Module.imports(mod);
            const exposed = WebAssembly.Module.exports(mod);
            if (!exposed.some(e => e.kind === 'function' && e.name === entry) ||
                !exposed.some(e => e.kind === 'memory' && e.name === 'memory') ||
                imports.some(i => i.module === 'wasi_snapshot_preview1') !== wasi) {
                throw Error('wrong WebAssembly ABI');
            }
        """
        proc = subprocess.run(["node", "-e", script, path, target], capture_output=True,
                              stdin=subprocess.DEVNULL, timeout=15)
        if proc.returncode:
            return proc.stderr.decode(errors="replace") or "invalid Wasm"
        return ""
    if target != "linux-x64":
        raise ValueError(f"unverified product target: {target}")
    if not info.st_mode & stat.S_IXUSR:
        return "expected a regular executable"
    with path.open("rb") as product:
        header = product.read(64)
        if len(header) != 64 or not header.startswith(b"\x7fELF\x02\x01\x01"):
            return "expected little-endian ELF64"
        kind, machine, version, entry, offset = struct.unpack_from("<HHIQQ", header, 16)
        if kind not in (2, 3) or machine != 62 or version != 1:
            return "expected an x86-64 executable"
        size, stride, count = struct.unpack_from("<HHH", header, 52)
        end = offset + count * stride
        if (size, stride) != (64, 56) or offset < size or end > info.st_size:
            return "invalid program header table"
        product.seek(offset)
        executable = False
        stack = False
        for _ in range(count):
            kind, flags, start, va, _physical, disk, memory, align = struct.unpack(
                "<IIQQQQQQ", product.read(stride)
            )
            if kind == 0x6474E551:  # PT_GNU_STACK
                if flags & 1:
                    return "executable stack"
                stack = True
            if kind != 1:  # PT_LOAD
                continue
            if disk > memory or start + disk > info.st_size:
                return "truncated load segment"
            if align > 1 and (align & (align - 1) or (va - start) % align):
                return "misaligned load segment"
            if flags & 3 == 3:
                return "writable code segment"
            if flags & 1 and va <= entry < va + disk and start + entry - va >= end:
                executable = True
    if not stack:
        return "missing stack permissions"
    if not executable:
        return "entry outside file-backed executable code"
    return ""


def compile_case(compiler, work, case, modes, target="linux-x64", root=ROOT):
    with tempfile.TemporaryDirectory(dir=work) as name:
        folder = Path(name)
        env = {"PATH": str(work / "empty"), "TMPDIR": name, "XDG_CACHE_HOME": name}
        source = case["path"]
        if "src" in case:
            module = MODULE.search(case["src"])
            stem = module[1].replace(".", "/") if module else "main"
            source = folder / (stem + ".t4")
            source.parent.mkdir(parents=True, exist_ok=True)
            source.write_text(case["src"])
        results = []
        for mode in modes:
            args = [compiler, mode]
            artifact = folder / "product.out"
            if mode == "build":
                args.extend(["-O3", "-o", artifact])
            try:
                proc = subprocess.run(args + [source], cwd=root, env=env, stdin=subprocess.DEVNULL,
                                      capture_output=True, timeout=45)
            except subprocess.TimeoutExpired:
                results.append((mode, -1, "timeout"))
                continue
            code = proc.returncode
            detail = (proc.stderr + proc.stdout).decode(errors="replace").strip()
            if mode == "build" and code == 0:
                error = product_error(artifact, target)
                if error:
                    code, detail = -1, error + ": " + detail
            elif mode == "build" and (artifact.exists() or artifact.is_symlink()):
                code, detail = -1, "failed build left an artifact: " + detail
            if code == 1 and not proc.stderr.strip():
                code, detail = -1, "rejected without a diagnostic: " + detail
            results.append((mode, code, detail.replace(name, "<dir>")))
        return results


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("compiler", type=Path)
    cli.add_argument("--frozen", type=Path, help="directory with original.sha256 and original/")
    cli.add_argument("--jobs", type=int, choices=range(1, 5), default=3)
    cli.add_argument("--mode", choices=["check", "build", "both"], default="both")
    cli.add_argument("--only", help="regular expression matching a key or source path")
    cli.add_argument("--reviewed", action="store_true",
                     help="also verify exact, documented differences in both modes")
    args = cli.parse_args()
    if args.reviewed and args.mode != "both":
        cli.error("--reviewed requires both modes")
    if Path.cwd() != ROOT:
        cli.error("run from the repository root")
    compiler = args.compiler.resolve(strict=True)
    ledger = LEDGER.read_text()
    if not args.frozen:
        return replay(cli, args, compiler, ledger, ROOT, None)
    (ROOT / ".cache").mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=ROOT / ".cache", prefix="frozen-") as name:
        root = Path(name)
        try:
            names = restore(args.frozen, root, ledger)
        except (ValueError, OSError) as error:
            cli.error(str(error))
        return replay(cli, args, compiler, ledger, root, names)


def replay(cli, args, compiler, ledger, root, names):
    cases = inventory(root, names)
    if fingerprint(cases) != pinned(ledger, "Corpus SHA-256"):
        cli.error("corpus changed; use the frozen source inputs")
    targets = legacy_targets(ledger, cases, root, names)
    modes = ["check", "build"] if args.mode == "both" else [args.mode]
    expected = {mode: verdicts(ledger, mode, cases) for mode in modes}
    notes = decisions(ledger, expected) if args.reviewed else {}
    selected = re.compile(args.only) if args.only else None
    keys = [k for k, c in cases.items() if not selected or selected.search(k + " " + c["path"])]
    if not keys:
        cli.error("no cases selected")
    counts = {mode: Counter() for mode in modes}
    failures = 0
    reviewed = 0
    stale = 0
    # The compiler syncs each of these short-lived programs, so keep them off the disk.
    place = Path(os.environ.get("TMPDIR") or "/dev/shm")
    if not os.access(place, os.W_OK):
        place = ROOT / ".cache"
        place.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=place, prefix="parity-") as name:
        work = Path(name)
        (work / "empty").mkdir()

        def run(key):
            return compile_case(compiler, work, cases[key], modes,
                                targets.get(key, "linux-x64"), root)

        with concurrent.futures.ThreadPoolExecutor(args.jobs) as pool:
            for key, results in zip(keys, pool.map(run, keys), strict=True):
                group, codes, reason = notes.get(key, ("", "", ""))
                for lane, (mode, actual, detail) in enumerate(results):
                    want = expected[mode][key]
                    counts[mode][want, actual] += 1
                    if group and actual == want and str(actual) != codes[lane]:
                        print(f"{mode} {key} stale decision={group} now matches Go")
                        stale += 1
                    if actual != want:
                        case = cases[key]
                        location = f'{case["path"]}:{case["line"]}' if "src" in case else ""
                        verified = group and str(actual) == codes[lane] and (
                            actual == 0 or reason in detail
                        )
                        status = "reviewed=" + group if verified else "unresolved"
                        print(f"{mode} {key} {location} expected={want} actual={actual} "
                              f"{status}\n{detail}")
                        if verified:
                            reviewed += 1
                        else:
                            failures += 1
    for mode, count in counts.items():
        print(f"{mode}: {len(keys)} cases, (Go, native): {sorted(count.items())}")
    print(f"Raw differences: {failures + reviewed}; reviewed: {reviewed}; stale: {stale}")
    print(f"Unresolved differences: {failures}")
    return int(failures != 0 or stale != 0)


if __name__ == "__main__":
    raise SystemExit(main())
