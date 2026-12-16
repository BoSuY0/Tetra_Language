"""Verify both directions of the T4I/TOBJ boundary, without executing stubs."""

import os
from pathlib import Path
import subprocess
import sys
import tempfile


def symbols(raw, target=b"linux-x64", adapter=b""):
    """Return independent offsets for the v10 interface hash and symbol records."""
    assert raw[:5] == b"TOBJ\x0a"
    pos = 5

    def take(width):
        nonlocal pos
        start = pos
        pos += width
        assert pos <= len(raw)
        return raw[start:pos]

    def word(width=4):
        return int.from_bytes(take(width), "little")

    def text():
        return take(word(2))

    assert text() == target
    name = text()
    take(64)
    text()
    api = text()
    assert api.startswith(b"sha256:") and len(api) == 71
    for _ in range(6):
        text()
    pos = (pos + 7) & -8
    take(12 + 40 * word())
    for _ in range(3):
        take(word())
    take(12)
    result = {}
    for _ in range(word()):
        label = text()
        native = label == adapter and target.endswith(b"-x64")
        assert word(1) == (129 if native else 1), label
        word()
        assert word(1) == 1
        args, returns = word(), word()
        digest = take(32 * word(1))
        abi = take(32 * word(1))
        assert label not in result
        result[label] = (args, returns, digest, abi)
    return name, api, result


def cross_link(run, seed, native, work, source):
    """Use the same inputs each way. Only the library writes to the console."""
    unit = work / "library" / "printer.t4"
    unit.parent.mkdir()
    unit.write_text(r'''module printer

@export("ffi_bias")
func bias(value: i32) -> i32:
    return value + 12

pub func report(value: i32) -> i32
uses io:
    print("linked desktop library\n")
    return bias(value)
''')
    main = work / "math_client.t4"
    main.write_text("""module math_client
import object_math as math
import printer as output

func main() -> Int
uses io:
    if math.difference(3, 17) != -14:
        return 1
    let total = math.packed(1, 2, 3, 4, 5, 6, 7, 8)
    if output.report(total) != 42:
        return 2
    return 0
""")
    run(native, "interface", "-o", work / "printer.t4i", unit)
    standalone = unit.parent / "unnamed.t4"
    standalone.write_text('@export("plus")\nfunc plus(a: i32, b: i32) -> i32:\n    return a + b\n')
    anonymous = []
    for index, compiler in enumerate((seed, native)):
        obj = work / f"standalone-{index}.tobj"
        run(compiler, "build", "--emit=tobj", "-o", obj, standalone)
        identity = symbols(obj.read_bytes(), adapter=b"plus")
        assert identity[0] == b"__entry" and set(identity[2]) == {b"plus"}
        anonymous.append(identity)
    assert anonymous[0] == anonymous[1]
    run(native, "build", "--target=x32", "--emit=tobj", "-o", work / "conflict", standalone,
        status=1, message=b"duplicate exported symbol")
    for target in ("linux-x86", "linux-x32", "windows-x64", "macos-x64"):
        pair = []
        for role, compiler in (("ref", seed), ("native", native)):
            inputs = []
            for src in (source / "object_math.t4", unit):
                obj = work / f"{role}-{target}-{src.stem}.tobj"
                run(compiler, "build", "--target", target, "--emit=tobj", "-o", obj, src)
                inputs.append(obj)
            pair.append(inputs)
        for a, b in zip(*pair):
            triple = target.encode()
            before = symbols(a.read_bytes(), triple, b"ffi_bias")
            assert before == symbols(b.read_bytes(), triple, b"ffi_bias")

        def link(compiler, inputs, label, error=b""):
            out = work / f"{target}-{label}"
            args = [arg for path in inputs for arg in ("--link-object", path)]
            run(compiler, "build", "--target", target, *args, "-o", out, main,
                status=int(bool(error)), message=error)
            if error:
                assert not out.exists()
                return
            raw = out.read_bytes()
            assert b"linked desktop library\n" in raw
            if target == "linux-x86" and os.getenv("TETRA_SELFHOST_CROSS") == "1":
                assert run(out) == b"linked desktop library\n"
            elif target == "windows-x64":
                assert raw.startswith(b"MZ") and b"WriteFile" in raw
                if os.getenv("TETRA_SELFHOST_WINE") == "1":
                    with (work.parent / f"linked-{label}.exe").open("xb") as f:
                        f.write(raw)
            elif target == "macos-x64":
                assert raw.startswith(b"\xcf\xfa\xed\xfe") and b"_write" in raw
            else:
                assert raw.startswith(b"\x7fELF\x01")

        link(native, pair[0], "imported")
        link(seed, pair[1], "consumed")
        link(native, pair[1], "local")
        link(native, [work / "object_math.tobj", pair[1][1]], "wrong", b"target mismatch")
        if target.endswith("-x64"):
            bad = work / "broken-system.tobj"
            token = b"_write" if target == "macos-x64" else b"kernel32.WriteFile"
            raw = pair[1][1].read_bytes()
            assert token in raw
            bad.write_bytes(raw.replace(token, token[:-1] + b"?"))
            link(native, [pair[1][0], bad], "invalid", b"TOBJ")
            # Do not admit private runtime aliases as ordinary C exports.
            assert b"ffi_bias\x81" in raw
            bad.write_bytes(raw.replace(b"ffi_bias\x81", b"__tetra_\x81"))
            link(native, [pair[1][0], bad], "reserved", b"invalid TOBJ native export")


def escaping_bytes(run, native, work):
    """Private TOBJ storage expires on return, including calls through local helpers."""
    src = work / "escape.t4"
    cases = (
        """func escape() -> ptr
uses alloc, capability, mem:
    unsafe:
        return core.__alloc_bytes_internal(4)
    return 0
""",
        """var slot: ptr

func receive(p: ptr) -> Int:
    slot = p
    return 17

func forward() -> Int
uses alloc, capability, mem:
    unsafe:
        let p = core.__alloc_bytes_internal(4)
        return receive(p)
    return 1
""",
        """var slot: ptr

func escape() -> Int
uses alloc, capability, mem:
    unsafe:
        slot = core.__alloc_bytes_internal(4)
    return 0
""",
    )
    for i, source in enumerate(cases):
        src.write_text(source)
        for target in ("linux-x64", "linux-x86", "linux-x32"):
            obj = work / f"escape-{target}-{i}.tobj"
            run(native, "build", "--target", target, "--emit=tobj", "-o", obj, src,
                status=1, message=b"byte storage must remain local")
            assert not obj.exists()


def atomic_link(run, seed, native, work):
    """Private checked memory must survive a second allocation and every early exit."""
    src = work / "library" / "local_atom.t4"
    src.write_text("""module local_atom

pub func replace(value: i32) -> i32
uses alloc, capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let first = core.__alloc_bytes_internal(8)
        core.atomic_store_i32_release(first, 41, mem)
        var i = 0
        while i < 3:
            let next = core.__alloc_bytes_internal(4)
            if core.atomic_exchange_i32_seq_cst(next, i, mem) != 0:
                return -1
            i += 1
        if core.atomic_fetch_add_i32_acq_rel(first, i, mem) != 41:
            return -3
        return value
    return -2
""")
    client = work / "local_client.t4"
    client.write_text("""module local_client
import local_atom as atom

func main() -> Int
uses alloc, capability, mem:
    var value = 1
    while value < 65:
        if atom.replace(value) != value:
            return 1
        value += 1
    return 0
""")
    run(native, "interface", "-o", work / "local_atom.t4i", src)
    for target in ("linux-x64", "linux-x86", "linux-x32"):
        interfaces = []
        pair = []
        for role, compiler in (("ref", seed), ("native", native)):
            obj = work / f"{role}-{target}-atom.tobj"
            run(compiler, "build", "--target", target, "--emit=tobj", "-o", obj, src)
            pair.append(obj)
            interfaces.append(symbols(obj.read_bytes(), target.encode()))
        assert interfaces[0] == interfaces[1], interfaces
        for label, compiler, obj in (("local", native, pair[1]), ("imported", native, pair[0]),
                                     ("consumed", seed, pair[1])):
            out = work / f"{label}-{target}-atom"
            run(compiler, "build", "--target", target, "--link-object", obj, "-o", out, client)
            if target == "linux-x64" or (
                    target == "linux-x86" and os.getenv("TETRA_SELFHOST_CROSS") == "1"):
                assert run(out) == b""


def check(seed, native, root):
    work = Path(root)
    empty = work / "empty"
    empty.mkdir()
    source = Path("testdata/selfhost")
    client = work / "object_client.t4"
    client.write_bytes((source / client.name).read_bytes())
    env = dict(os.environ, PATH=str(empty))

    def run(*args, status=0, message=b""):
        res = subprocess.run(args, capture_output=True, timeout=20,
                             env=env if args[0] == native else None)
        assert res.returncode == status, (args, res.returncode, res.stdout, res.stderr)
        assert message in res.stderr, (args, message, res.stderr)
        return res.stdout

    def build(compiler, *inputs, label="test", status=0, message=b"", memory=False, flags=()):
        path = work / label
        args = [arg for file in inputs for arg in ("--link-object", file)]
        if memory:
            args.append("--memory-runtime-v2")
        run(compiler, "build", "-o", path, *args, *flags, client, status=status, message=message)
        if status == 0:
            assert run(path) == (b"" if memory else b"Linked Tetra objects passed\n")
        else:
            assert not path.exists()

    def emit(compiler, label, name, memory=False):
        src = source / f"{name}.t4"
        api = work / f"{label}{name}.t4i"
        obj = work / f"{label}{name}.tobj"
        run(compiler, "interface", "-o", api, src)
        options = ["--memory-runtime-v2"] if memory else []
        run(compiler, "build", "--emit", "tobj", *options, "-o", obj, src)
        return api, obj

    refs, outputs = [], []
    for name in ("score", "object_math"):
        ref, before = emit(seed, "ref-", name)
        api, after = emit(native, "", name)
        assert ref.read_bytes() == api.read_bytes(), name
        a, b = symbols(before.read_bytes()), symbols(after.read_bytes())
        assert a == b, (a, b)
        refs.append(before)
        outputs.append(after)
    build(seed, *outputs, label="consumer")
    build(native, *refs, label="imported")
    build(native, *outputs[::-1], label="local")
    cross_link(run, seed, native, work, source)
    atomic_link(run, seed, native, work)
    escaping_bytes(run, native, work)
    build(native, outputs[0], status=1, message=b"--link-object")
    build(native, outputs[0], outputs[0], status=1, message=b"duplicate TOBJ")
    original = outputs[0].read_bytes()
    _, api, records = symbols(original)
    digest = records[b"score.price"][2]
    broken = work / "mismatch.tobj"
    for pattern, error in ((api, b"API hash"), (digest, b"function digest")):
        mutated = bytearray(original)
        mutated[original.index(pattern) + 8] ^= 1
        broken.write_bytes(mutated)
        build(native, broken, outputs[1], status=1, message=error)
    broken.write_bytes(original[:-1])
    build(native, broken, outputs[1], status=1, message=b"TOBJ")
    score = work / "score.t4i"
    score.write_bytes(score.read_bytes().replace(b"return amount", b"return 1", 1))
    build(native, *outputs, status=1, message=b"content hash")
    client = work / "abi_client.t4"
    client.write_bytes((source / client.name).read_bytes())
    refs, outputs = [], []
    for name in ("abi_records", "abi_buffers"):
        ref, before = emit(seed, "ref-", name, True)
        api, after = emit(native, "", name, True)
        assert ref.read_bytes() == api.read_bytes(), name
        a, b = symbols(before.read_bytes()), symbols(after.read_bytes())
        assert a == b, (a, b)
        refs.append(before)
        outputs.append(after)
    build(seed, *outputs, memory=True, label="abi-consumer")
    build(native, *refs, memory=True, label="abi-imported")
    build(native, *outputs, memory=True, label="abi-local")
    raw = bytearray(outputs[1].read_bytes())
    digest = symbols(bytes(raw))[2][b"abi_buffers.repeated"][3]
    assert len(digest) == 32
    raw[raw.index(digest) + 3] ^= 1
    broken.write_bytes(raw)
    build(native, outputs[0], broken, status=1, memory=True, message=b"physical ABI digest")
    client = work / "abi_await.t4"
    client.write_bytes((source / "abi_await.t4.in").read_bytes())
    ref, before = emit(seed, "ref-", "abi_async", True)
    api, after = emit(native, "", "abi_async", True)
    assert ref.read_bytes() == api.read_bytes()
    assert symbols(before.read_bytes()) == symbols(after.read_bytes())
    flags = ("--actor-limit=1", "--deterministic-clock")
    for provider in (before, after):
        assert b"__tetra_actor_await_turn" in provider.read_bytes()
        build(native, provider, memory=True, flags=flags, label=provider.stem + "-linked")
    raw = after.read_bytes()
    marker = raw.index(b"__tetra_actor_await_turn")
    # A scheduler relocation has no addend. The runtime entry cannot be offset.
    mutated = bytearray(raw)
    mutated[marker + len(b"__tetra_actor_await_turn")] = 1
    broken.write_bytes(mutated)
    build(native, broken, status=1, memory=True, message=b"TOBJ await reference")
    client.write_text("""module abi_await
import abi_async as api

async func paused(xs: borrow []u8) -> Int:
    let result = await api.view(xs)
    return result.len

func main() -> Int:
    return 0
""")
    run(native, "check", client, status=1, message=b"await suspension")
    print("TOBJ producer, consumer, multi-object calls, contracts and negative cases passed.")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(dir=sys.argv[3]) as workspace:
        check(sys.argv[1], sys.argv[2], workspace)
