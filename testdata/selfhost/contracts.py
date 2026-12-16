"""Exercise checked arithmetic, proof counts, and the public interface contract."""

from hashlib import sha256
import os
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory


def run(compiler, *args, status=0, message=""):
    result = subprocess.run([compiler, *args], env=dict(os.environ, PATH=str(root / "empty")),
                            cwd=root, text=True, capture_output=True, timeout=10)
    assert result.returncode == status, (args, result.returncode, result.stdout, result.stderr)
    assert message in result.stderr, (args, message, result.stdout, result.stderr)
    return result


def prove(source, count):
    app.write_text(source)
    want = f"Proved {count} obligations: {app}\n"
    for compiler in (reference, native):
        result = run(compiler, "prove", app)
        assert result.stdout == want and not result.stderr, result


def reject(source, message):
    app.write_text(source)
    for compiler in (reference, native):
        for action in ("check", "prove"):
            run(compiler, action, app, status=1, message=message)


def compare(name, declarations):
    src = root / "providers" / f"{name}.t4"
    src.write_text(f"module lib.{name}\n\n{declarations}\n")
    want = root / "providers" / f"{name}.t4i"
    api = root / "lib" / f"{name}.t4i"
    run(reference, "interface", "-o", want, src)
    run(native, "interface", "-o", api, src)
    assert want.read_bytes() == api.read_bytes(), name
    return api


def verify():
    for args, status in (([], 2), (["--help"], 0), (["-h"], 0), ([app, app], 2)):
        usage = run(native, "prove", *args, status=status, message="usage: tetra prove <module>")
        assert not usage.stdout

    prove(example, 7)
    prove(example.replace("let port: Port = endpoint(443u16)",
                          "let n = 443u16\n    let port: Port = endpoint(n)"), 7)
    for before, after, error in (
        ("func endpoint", "struct Record:\n    port: Port\n\nfunc endpoint", "where requires"),
        ("let port: Port", "let f: fn(u16) -> u16 = endpoint\n    let port: Port",
         "check its where contract"),
        ("endpoint(443u16)", "endpoint(0u16)", "where contract for port"),
        ("transfer(23u64)", "transfer(1001u64)", "requires [1, 1000]; inferred 1001"),
        ("return port", "return 0u16", "where contract for result"),
        ("value >= 1", "value > 65535", "empty where range"),
        ("amount > 0", "other > 0", "where must compare 'amount'"),
        ("value > 0 && value <= 1000", "value <= 1000", "where contract for amount"),
        ("value > 0 && value <= 1000", "value > 0", "where contract for amount"),
        ("return 0u64", "return transfer(value)", "where contract for amount"),
    ):
        assert before in example
        reject(example.replace(before, after, 1), error)
    app.write_text(example.replace(" where divisor > 0", ""))
    for compiler in (reference, native):
        run(compiler, "check", app)
        run(compiler, "prove", app, status=1, message="cannot prove divisor is nonzero")

    wide = """module main

type High = u64 where value >= 9223372036854775808
type Top = High where value > 18446744073709551613

func high(n: Top) -> High:
    return n

func half(x: u64) -> u64:
    if x == 0u64 || x > 8u64:
        return 0u64
    else:
        return 8u64 / x

func main() -> Int:
    let h: High = high(18446744073709551615)
    if h != 18446744073709551615u64 || half(2u64) != 4u64:
        return 1
    return 0
"""
    prove(wide, 4)
    for compiler in (reference, native):
        run(compiler, "run", app)
    reject(wide.replace("high(18446744073709551615)", "high(18446744073709551613)"),
           "where contract for n")
    reject(wide.replace("return n", "return n + 2u64"), "where contract for result")

    compare("aliases", """type Positive = Int where value > 0
type Small = Positive where value < 100

pub func require(n: Small where n >= 5) -> Positive:
    return n""")
    compare("signed", """pub func pick(n: i64 where n >= -9223372036854775808 && n < 0) -> i64:
    return n""")
    api = compare("bound", """pub func take(n: borrow u64 where n >= 9223372036854775808) -> u64:
    return n""")
    caller = """module app
import lib.bound as bound

func main() -> Int:
    let value = 9223372036854775808u64
    let result = bound.take(value)
    return 0
"""
    app.write_text(caller)
    run(native, "check", app)
    app.write_text(caller.replace("9223372036854775808", "1"))
    run(native, "check", app, status=1, message="where contract for n")
    # A new file hash cannot authorize a weaker predicate than the typed contract.
    body = api.read_bytes().split(b"\n", 1)[1]
    changed = body.replace(b" where n >= 9223372036854775808", b"", 1)
    assert body != changed
    digest = sha256(changed).hexdigest().encode()
    api.write_bytes(b"// t4i-hash: sha256:" + digest + b"\n" + changed)
    run(native, "check", app, status=1, message="T4I where contract mismatch")


reference, native = (Path(p).resolve() for p in sys.argv[1:3])
example = Path("examples/cli/contracts/main.t4").read_text()
with TemporaryDirectory(dir=sys.argv[3]) as directory:
    root = Path(directory).resolve()
    for name in ("app", "lib", "providers", "empty"):
        (root / name).mkdir()
    app = root / "app" / "main.t4"
    verify()
print("Static proof counts, guarded divisors, integer ranges and interface predicates passed.")
