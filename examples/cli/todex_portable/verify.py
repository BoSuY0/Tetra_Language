#!/usr/bin/env python3
"""Build a signed Todex and verify the portable CLI workflow on Linux x64."""

import argparse
import ctypes
import hashlib
import os
from pathlib import Path
import select
import shutil
import signal
import struct
import subprocess
import tempfile
import time

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
TETRA = ROOT / "tetra"
MESSAGE = "Portable Todex OK\n"


def invoke(args, env, ok=True):
    result = subprocess.run(
        args, env=env, cwd=ROOT, capture_output=True, text=True, timeout=30, check=False
    )
    if (result.returncode == 0) != ok:
        raise AssertionError(f"{args}: {result.returncode}\n{result.stdout}{result.stderr}")
    return result.stdout, result.stderr


def check_adaptive(bundle, work, env, digest):
    stdout, stderr = invoke([TETRA, "run", bundle], env)
    assert stdout == MESSAGE and "cache miss" in stderr, stderr
    stdout, stderr = invoke([TETRA, "run", bundle], env)
    assert stdout == MESSAGE and "cache hit" in stderr, stderr
    cache = work / "cache/tetra/materialized" / digest
    (receipt,) = cache.glob("*/current")

    libc = ctypes.CDLL(None, use_errno=True)
    fd = libc.inotify_init1(os.O_CLOEXEC)
    if fd < 0:
        raise OSError(ctypes.get_errno(), "inotify_init1")
    try:
        if libc.inotify_add_watch(fd, os.fsencode(receipt.parent), 0x80) < 0:
            raise OSError(ctypes.get_errno(), "inotify_add_watch")
        stdout, stderr = invoke([TETRA, "run", bundle, "--adaptive-opt"], env)
        assert stdout == MESSAGE and "adaptive launch (-O1)" in stderr, stderr
        deadline = time.monotonic() + 15
        while not receipt.read_text().startswith("pgo "):
            readable, _, _ = select.select([fd], [], [], max(0, deadline - time.monotonic()))
            if not readable:
                log = receipt.with_name("adaptive.log")
                details = log.read_text() if log.exists() else "PGO publication timed out"
                raise AssertionError(details)
            os.read(fd, 65536)
    finally:
        os.close(fd)
    stdout, stderr = invoke([TETRA, "run", bundle], env)
    assert stdout == MESSAGE and "cache hit (-O3 PGO)" in stderr, stderr


def check_watch(work, env):
    source = work / "watch.t4"
    source.write_bytes((HERE / "main.t4src").read_bytes())
    with subprocess.Popen(
        [TETRA, "run", "--watch", source], cwd=ROOT, env=env,
        stdout=subprocess.PIPE, stderr=subprocess.STDOUT, bufsize=0,
    ) as proc:
        try:
            output = b""

            def until(text):
                nonlocal output
                deadline = time.monotonic() + 15
                while text not in output:
                    readable, _, _ = select.select(
                        [proc.stdout], [], [], max(0, deadline - time.monotonic())
                    )
                    if not readable:
                        raise AssertionError(f"watch did not produce {text!r}: {output!r}")
                    chunk = os.read(proc.stdout.fileno(), 4096)
                    if not chunk:
                        raise AssertionError(f"watch exited: {output!r}")
                    output += chunk

            until(MESSAGE.encode())
            next_source = work / "next.t4"
            changed = source.read_bytes().replace(b"Portable Todex OK", b"Hot edit OK")
            next_source.write_bytes(changed)
            next_source.replace(source)
            until(b"Hot edit OK\n")
            assert b"compiled 1, reused 2" in output, output
        finally:
            if proc.poll() is None:
                proc.send_signal(signal.SIGINT)
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait(timeout=5)
        assert proc.returncode == 0, proc.returncode


def verify(work, fixture, key):
    env = dict(os.environ, XDG_CACHE_HOME=str(work / "cache"), TMPDIR=str(work))
    if fixture is None:
        bundle = work / "app.tdx"
        invoke([TETRA, "build", "--emit", "todex", "-o", bundle, HERE], env)
    else:
        bundle = fixture.resolve()
        cache = work / "cache/tetra"
        cache.mkdir(mode=0o700, parents=True)
        signing = cache / "todex-signing.seed"
        signing.touch(mode=0o600, exist_ok=False)
        signing.write_bytes(key.read_bytes())
    raw = bundle.read_bytes()
    digest = hashlib.sha256(raw).hexdigest()
    rebuilt = work / "rebuilt.tdx"
    invoke([TETRA, "build", "--emit", "todex", "-o", rebuilt, HERE], env)
    assert rebuilt.read_bytes() == raw

    linux, arm, wasm = [work / name for name in ("linux-x64", "arm64", "app.wasm")]
    for target, output in (("linux-x64", linux), ("linux-arm64", arm), ("wasm32-wasi", wasm)):
        invoke([TETRA, "materialize", bundle, "--target", target, "-O1", "-o", output], env)
        assert (Path(f"{output}.render") / "0000.spv").read_bytes()[:4] == b"\x03\x02\x23\x07"
    assert invoke([linux], env)[0] == MESSAGE
    elf = arm.read_bytes()
    assert elf[:6] == b"\x7fELF\x02\x01" and struct.unpack_from("<HH", elf, 16) == (2, 183)
    arm_check = "ELF header"
    if shutil.which("qemu-aarch64"):
        assert invoke(["qemu-aarch64", arm], env)[0] == MESSAGE
        arm_check = "qemu-aarch64"
    assert wasm.read_bytes()[:8] == b"\x00asm\x01\x00\x00\x00"
    wasm_check = "WASM header"
    if shutil.which("wasmtime"):
        assert invoke(["wasmtime", "run", wasm], env)[0] == MESSAGE
        wasm_check = "wasmtime"
    elif shutil.which("node"):
        runner = ROOT / "scripts/tools/wasi_run_module.mjs"
        assert invoke(["node", "--no-warnings", runner, wasm], env)[0] == MESSAGE
        wasm_check = "Node WASI"
    web = work / "web.wasm"
    invoke([TETRA, "materialize", bundle, "--target", "wasm32-web", "-o", web], env)
    assert b"tetra.wgsl.v1" in web.read_bytes() and web.with_suffix(".mjs").is_file()
    web_check = "WASM and loader"
    if shutil.which("node"):
        runner = ROOT / "scripts/tools/web_run_module.mjs"
        stdout, _ = invoke(["node", runner, web], env)
        # The Web loader writes each stdout record through console.log.
        assert stdout == MESSAGE + "\n", repr(stdout)
        web_check = "Node WebAssembly"

    check_adaptive(bundle, work, env, digest)
    check_watch(work, env)
    modified = bytearray(raw)
    modified[len(raw) // 2] ^= 1
    tampered = work / "tampered.tdx"
    tampered.write_bytes(modified)
    assert "invalid Ed25519 signature" in invoke([TETRA, "run", tampered], env, ok=False)[1]

    foreign = dict(env, XDG_CACHE_HOME=str(work / "foreign"))
    assert "Todex permission card" in invoke([TETRA, "run", bundle], foreign, ok=False)[1]
    signer = hashlib.sha256(raw[9:41]).hexdigest()
    stdout, stderr = invoke([TETRA, "run", bundle, "--trust-signer", signer], foreign)
    assert stdout == MESSAGE and "allow: io (write to stdout)" in stderr, stderr

    assert bundle.read_bytes() == raw
    print(f"Todex SHA-256: {digest}")
    print(f"Targets: Linux x64 native, Linux ARM64 ({arm_check}), WASI ({wasm_check}), "
          f"Web ({web_check})")
    print("Verified cache reuse, background PGO, watch reuse, permission card and tamper rejection")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fixture", type=Path, help="verify an existing bundle without rewriting it")
    parser.add_argument("--sign-key", type=Path, help="local development seed for the fixture")
    args = parser.parse_args()
    if (args.fixture is None) != (args.sign_key is None):
        parser.error("--fixture and --sign-key must be supplied together")
    staging = ROOT / ".cache"
    staging.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="todex-portable-", dir=staging) as directory:
        verify(Path(directory), args.fixture, args.sign_key)
