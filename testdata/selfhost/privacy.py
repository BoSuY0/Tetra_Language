"""Link an independent test broker and exercise the native compiler's consent gate."""

import os
from pathlib import Path
import struct
import subprocess
import sys
import tempfile


source = Path("examples/cli/privacy/main.t4")
issuer = Path("testdata/selfhost/__rt/consent_issuer.t4")
bindings = (
    (b"purpose_registry", "222774298b18a64bff8e4967efb566ef7d58a375ebcdab49ffce3a2960822017"),
    (b"sink_policy", "99e49daf23f892152ea1e776a34cd1c9380dbc2566a874cdfa98a2e171ae9db3"),
)


def broker(raw):
    """Add the two immutable registry symbols, as in testConsentIssuer."""
    assert raw[:5] == b"TOBJ\x0a"
    pos = 5

    def read(width=4):
        nonlocal pos
        pos += width
        return int.from_bytes(raw[pos - width:pos], "little")

    def skip_string():
        nonlocal pos
        n = read(2)
        pos += n

    skip_string()
    skip_string()
    pos += 64
    for _ in range(8):
        skip_string()
    pos = (pos + 7) & -8
    rows = read()
    pos += 12 + 40 * rows
    size = read()
    pos += size
    data = pos
    assert read() == 0 and read() == 0
    pos += 12
    count = read()
    symbol = pos
    constants = bytearray()
    symbols = bytearray()
    for label, digest in bindings:
        name = b"__tetra_privacy_" + label + b"_sha256_v1"
        symbols.extend(struct.pack("<H", len(name)) + name)
        symbols.extend(struct.pack("<BIBIIBB", 2, len(constants), 0, 0, 0, 0, 0))
        constants.extend(bytes.fromhex(digest))
    return (raw[:data] + struct.pack("<I", len(constants)) + constants
            + raw[data + 4:symbol - 4] + struct.pack("<I", count + len(bindings))
            + symbols + raw[symbol:])


def check(seed, compiler, work):
    empty = work / "empty"
    empty.mkdir()

    def run(*args, status=0, output=b"", message=b""):
        result = subprocess.run(args, capture_output=True, timeout=12,
                                env=dict(os.environ, PATH=str(empty)))
        assert result.returncode == status, (args, result.returncode, result.stdout, result.stderr)
        assert result.stdout == output, (args, result.stdout, output)
        assert message in result.stderr, (args, result.stderr, message)

    in_file = work / "__rt" / "consent_issuer.t4"
    in_file.parent.mkdir()
    out_file = work / "issuer.tobj"
    approved = work / "approved.tobj"
    denied = work / "denied.tobj"
    for provider in (approved, denied):
        fixture = issuer.read_text()
        if provider == denied:
            fixture = fixture.replace("        return 0\n", "        return 0x5201\n", 1)
        in_file.write_text(fixture)
        obj = out_file if provider == approved else work / "refused.tobj"
        subprocess.run([seed, "build", "--target", "linux-x64", "--emit", "tobj",
                        "-o", obj, in_file], check=True, capture_output=True, timeout=15,
                       env=dict(os.environ, PATH=str(empty)) if seed == compiler else None)
        provider.write_bytes(broker(obj.read_bytes()))

    run(compiler, "check", source, output=f"Checked: {source}\n".encode())
    run(compiler, "run", source, status=1, message=b"broker")
    for level in ("-O0", "-O3"):
        dest = work / f"review{level}"
        run(compiler, "build", level, "--runtime-object", approved, source, "-o", dest,
            output=f"Built: {dest}\n".encode())
        run(dest, output=b"approvedgreenOK")
        run(compiler, "run", level, f"--runtime-object={denied}", source, status=70)
    run(compiler, "run", "--runtime-object", approved, source, output=b"approvedgreenOK")

    # A second token from the same issuer must not authorize the same grant twice.
    repeated = work / "repeated.t4"
    repeated.write_text(source.read_text().replace(
        "    return review(token)",
        "    review(token)\n    let again = core.consent_token()\n    return review(again)",
    ))
    run(compiler, "run", "--runtime-object", approved, repeated, status=70,
        output=b"approvedgreenOK")

    # A user-supplied copy cannot register as the compiler-owned gate.
    private = in_file.with_name("privacy_token.tetra")
    private.write_bytes(Path("runtime/selfhost/privacy_token_linux_x64.tetra").read_bytes())
    run(compiler, "build", "--emit", "tobj", "-o", work / "private.tobj", private,
        status=1, message=b"reserved privacy gate symbol")

    # A consent check must run even when the protected routine only
    # consumes a resource. There is no secret read to force a guard.
    disposal = work / "disposal.t4"
    disposal.write_text("""func dispose(token: consent.token, value: consume island) -> Int
uses privacy
privacy
consent(token):
    drop(value)
    return 0

func main() -> Int
uses alloc, islands, mem, privacy
privacy:
    unsafe:
        let token = core.consent_token()
        let value = core.island_new(64)
        return dispose(token, value)
""")
    for level in ("-O0", "-O3"):
        run(compiler, "run", level, disposal, status=1, message=b"broker")
        run(compiler, "run", level, "--runtime-object", approved, disposal)
        run(compiler, "run", level, "--runtime-object", denied, disposal, status=70)

    # The legacy unseal reads a secret without declassifying it. Exercise
    # both consent outcomes with the real linked gate and no compiler PATH.
    guarded = """func reveal(token: consent.token, value: secret.i32) -> Int
uses alloc, io, mem, privacy
privacy
consent(token):
    let raw: Int = core.secret_unseal_i32(value, token)
"""
    caller = """
func main() -> Int
uses alloc, io, mem, privacy
privacy:
    let token = core.consent_token()
    let wrapped = core.secret_seal_i32(7, token)
    return reveal(token, wrapped)
"""
    legacy = work / "legacy.t4"
    legacy.write_text(guarded + "    return raw\n" + caller)
    for level in ("-O0", "-O3"):
        run(compiler, "run", level, "--runtime-object", approved, legacy, status=7)
        run(compiler, "run", level, "--runtime-object", denied, legacy, status=70)

    # The uncalled body must be checked too, including the false arm,
    # a back edge, a deferred read and a rejected callback transfer.
    prefix = """var leaked: Int = 0

func stash(x: Int) -> Int:
    leaked = x
    return 0

func apply(cb: fn(Int) -> Int, x: Int) -> Int:
    return cb(x)

func choose(x: Int, y: Int) -> Int:
    return y

"""

    def write_guard(body):
        legacy.write_text(prefix + guarded + "    " + body.replace("\n", "\n    ") +
                          "\n    return 0\n\nfunc main() -> Int:\n    return 0\n")

    for body in (
        "leaked = raw", "stash(raw)", "apply(stash, raw)", "leaked = choose(0, raw)",
        "if raw == 1:\n    leaked = 42\nelse:\n    leaked = 7",
        "if raw == 0:\n    print(\"zero\")", "defer:\n    leaked = raw",
        "let n = match raw:\ncase 7 | 8:\n    1\ncase _:\n    0\nleaked = n",
        "let n = match leaked:\ncase 7 if raw == 1:\n    1\ncase _:\n    0\nleaked = n",
        "var n = 0\nwhile n == 0:\n    leaked = n\n    n = raw",
        "var b = core.make_u8(2)\nb[0] = raw\nb[1] = 10\nprint(b)",
        "var b = core.make_u8(2)\nb[0] += raw\nprint(b)",
    ):
        write_guard(body)
        run(compiler, "check", legacy, status=1, message=b"secret-tainted")
        run(compiler, "build", "-O3", legacy, "--runtime-object", approved, "-o", work / "bad",
            status=1, message=b"secret-tainted")
    for body in (
        "leaked = declassify(value, token)", "leaked = choose(raw, 0)",
        "var n = raw\nif leaked == 1:\n    n = 7\nelse:\n    n = 8\nleaked = n",
        "if raw == 7:\n    let result = choose(1, 2)\nleaked = 3",
    ):
        write_guard(body)
        run(compiler, "check", legacy, output=f"Checked: {legacy}\n".encode())

    valid = approved.read_bytes()
    broken = work / "invalid.tobj"
    current = b"__tetra_privacy_token_current_v1"
    tag = valid.index(current) + len(current)
    sig = tag + 10
    for operation in (b"current", b"consume"):
        name = b"__tetra_privacy_token_" + operation + b"_v1"
        entry = b"__rt.consent_issuer." + operation
        alias = valid.index(name) + len(name)
        body = valid.index(entry) + len(entry)
        assert valid[alias] == 1
        assert valid[alias:alias + 14] == valid[body:body + 14]
    stale = bytes.fromhex(bindings[0][1])
    for invalid in (
        out_file.read_bytes(),
        valid[:-1],
        valid + b"\0",
        valid.replace(stale, bytes(32)),
        valid[:tag] + b"\x81" + valid[tag + 1:],
        valid[:sig] + b"\x01" + valid[sig + 1:],
        valid.replace(b"linux-x64", b"linux-arm"),
    ):
        broken.write_bytes(invalid)
        run(compiler, "run", "--runtime-object", broken, source, status=1)

    program = source.read_text()
    negative = work / "main.t4"
    for original, replacement, error in (
        ("print(declassify(label, token))", "print(label)", b"declassify"),
        ("drop(account)", "let duplicate = account", b"declassify"),
        ("let label:", "var label:", b"immutable"),
        ("drop(label)", "drop(label)\n    drop(label)", b"move"),
        ("declassify(label, token)", "declassify(label, core.consent_token())", b"consent"),
        ("return review(token)", "review(token)\n    return review(token)", b"move"),
        ("privacy\nconsent(token)", "consent(token)", b"privacy"),
    ):
        assert original in program
        negative.write_text(program.replace(original, replacement, 1))
        run(compiler, "check", negative, status=1, message=error)


with tempfile.TemporaryDirectory(dir=sys.argv[3]) as directory:
    check(Path(sys.argv[1]).absolute(), Path(sys.argv[2]).absolute(), Path(directory).absolute())
print("native privacy: broker, guard, payloads and negative cases passed")
