"""Check affine Surface Text owners, source identity and bounded storage lifetime."""

import os
from pathlib import Path
import resource
import subprocess
import sys
from tempfile import TemporaryDirectory


compiler, work = sys.argv[1:]
source = Path("testdata/selfhost/text_editor.t4")
contents = source.read_text()
env = {**os.environ, "PATH": str(Path(work, "empty").resolve())}


def run(*args, diagnostic=None, limited=False):
    def constrain():
        limit = 64 * 1024 * 1024
        resource.setrlimit(resource.RLIMIT_AS, (limit, limit))

    result = subprocess.run(
        args, capture_output=True, env=env, timeout=10,
        preexec_fn=constrain if limited else None,
    )
    if diagnostic:
        assert result.returncode == 1, (args, result)
        assert diagnostic in result.stderr, result
    else:
        assert result.returncode == 0, (args, result)


with TemporaryDirectory(dir=work) as tmp:
    root = Path(tmp)
    cmd = [compiler, "build", "--memory-runtime-v2", "-I", tmp, "-I", "."]
    cmd.extend(["-I", "packages/tetra-surface"])
    run(*cmd, source, "-o", root / "checked")
    run(root / "checked", limited=True)
    run(*cmd, "-O3", source, "-o", root / "optimized")
    run(root / "optimized", limited=True)

    case = root / "case.t4"
    case.write_text(contents.split("    let opened =")[0] + """
    var i: Int = 0
    while i < 16:
        let ignored = text.open(window(), utf8, config(false), "ignore")
        text.open(window(), utf8, config(false), "expression")
        match text.open(window(), utf8, config(false), "pattern"):
        case text.TextOpenResult.opened(doc, _):
            let state = text.state(doc)
        case _:
            return 33
        i += 1
    return 0
""")
    run(*cmd, "-O3", case, "-o", root / "lifetime")
    run(root / "lifetime", limited=True)

    rejected = root / "rejected"
    for line, replacement, error in (
        ("text.close(doc)", "text.close(doc)\n        text.state(doc)", b"use after move"),
        ("var doc = value", "var doc = value\n        text.state(value)", b"use after move"),
        ("var doc = value", "let again = opened\n        var doc = value", b"use after move"),
        ("var doc = value", "let hidden = value.model\n        var doc = value", b"opaque"),
        ("let read =", "let hidden = doc as usize\n        let read =", b"opaque"),
    ):
        case.write_text(contents.replace(line, replacement))
        run(*cmd, case, "-o", rejected, diagnostic=error)
        assert not rejected.exists()

    case.write_text('@surface_text_intrinsic("core.surface_text_open_v1")\n'
                    'func main() -> Int:\n    return 0\n')
    run(*cmd, case, "-o", rejected, diagnostic=b"reserved Surface Text intrinsic")
    codec = root / "lib/core/text.tetra"
    codec.parent.mkdir(parents=True)
    codec.write_text("module lib.core.text\n")
    run(*cmd, source, "-o", rejected, diagnostic=b"unverified Surface Text codec")
    assert not rejected.exists()

print("Surface Text: editing, layout, privacy, bounded lifetime and rejected ownership errors")
