#!/usr/bin/env python3
"""Independent fd ABI and failure-publication checks for Native row 2."""

from __future__ import annotations

import fcntl
import hashlib
import json
import os
from pathlib import Path
import struct
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
SOURCE = ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go"
COMMAND_ROW_ID = "c42d53e8888a04ac9a100c51162b54777505229193c535678a2e0911a3970d1a"
DECISION_ID = "TD-010F-A8-PRODUCT-CAPSULE-V13"


def canonical(value: object) -> bytes:
    return json.dumps(
        value, ensure_ascii=False, sort_keys=True, separators=(",", ":"), allow_nan=False
    ).encode()


def identity(domain: str, value: dict[str, object], key: str) -> str:
    payload = canonical({name: item for name, item in value.items() if name != key})
    return hashlib.sha256(domain.encode() + b"\0" + struct.pack(">Q", len(payload)) + payload).hexdigest()


def sealed_read_fd(payload: bytes) -> int:
    descriptor = os.memfd_create("row2-input", os.MFD_ALLOW_SEALING)
    os.write(descriptor, payload)
    fcntl.fcntl(
        descriptor,
        fcntl.F_ADD_SEALS,
        fcntl.F_SEAL_SEAL | fcntl.F_SEAL_SHRINK | fcntl.F_SEAL_GROW | fcntl.F_SEAL_WRITE,
    )
    readonly = os.open(f"/proc/self/fd/{descriptor}", os.O_RDONLY)
    os.close(descriptor)
    return readonly


class CaptureNativeBootstrapSourcesV1Test(unittest.TestCase):
    def test_source_uses_only_registered_fd_abi(self):
        source = SOURCE.read_text(encoding="utf-8")
        for required in (
            '"recipe-fd"', '"ca-bundle-fd"', '"keyring-fd"', '"cas-root-fd"',
            '"receipt-fd"', '"response-set-fd"', "TLS1_3", "oTmpfile",
            "SOURCE_CAS", DECISION_ID,
        ):
            self.assertIn(required, source)
        for stale in (
            '"mode", ""', '"source-lock"', '"capability-receipt"',
            '"authentication-matrix"', '"fixture-root"',
        ):
            self.assertNotIn(stale, source)

    @unittest.skipUnless(os.environ.get("TETRA_CAPTURE_NATIVE_BINARY"), "set TETRA_CAPTURE_NATIVE_BINARY")
    def test_malformed_recipe_emits_only_identity_failure_receipt(self):
        binary = Path(os.environ["TETRA_CAPTURE_NATIVE_BINARY"])
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            cas = root / "cas"
            cas.mkdir()
            receipt_path, response_path = root / "receipt.json", root / "responses.json"
            receipt_path.touch()
            response_path.touch()
            descriptors = [
                sealed_read_fd(b"{}"), sealed_read_fd(b"invalid CA"), sealed_read_fd(b"invalid keyring"),
                os.open(cas, os.O_RDONLY | os.O_DIRECTORY),
                os.open(receipt_path, os.O_WRONLY), os.open(response_path, os.O_WRONLY),
            ]
            high = [fcntl.fcntl(fd, fcntl.F_DUPFD, 32) for fd in descriptors]
            for fd in descriptors:
                os.close(fd)
            child = os.fork()
            if child == 0:
                try:
                    for source_fd, target_fd in zip(high, range(3, 9), strict=True):
                        os.dup2(source_fd, target_fd)
                    os.chdir(directory)
                    os.execve(
                        str(binary),
                        [
                            "capture-native-bootstrap-sources", "--recipe-fd=3", "--ca-bundle-fd=4",
                            "--keyring-fd=5", "--site", "HOST_I", "--cas-root-fd=6",
                            "--receipt-fd=7", "--response-set-fd=8",
                        ],
                        {"HOME": "/nonexistent", "LANG": "C", "LC_ALL": "C", "PATH": "", "TZ": "UTC"},
                    )
                except BaseException:
                    os._exit(127)
            _, status = os.waitpid(child, 0)
            for fd in high:
                os.close(fd)
            self.assertEqual(os.waitstatus_to_exitcode(status), 1)
            self.assertEqual(response_path.read_bytes(), b"")
            self.assertEqual(list(cas.iterdir()), [])
            receipt = json.loads(receipt_path.read_bytes())
            self.assertEqual(receipt["decision_id"], DECISION_ID)
            self.assertEqual(receipt["command_row_id"], COMMAND_ROW_ID)
            self.assertEqual(receipt["failure_class"], "RUST_SOURCE_IDENTITY_MISMATCH")
            self.assertEqual(receipt["publication_state"], "NO_PUBLICATION")
            self.assertEqual(receipt["producer_sha256"], hashlib.sha256(binary.read_bytes()).hexdigest())
            self.assertEqual(
                receipt["receipt_id"],
                identity("tetra.release.failure-receipt.v1", receipt, "receipt_id"),
            )


if __name__ == "__main__":
    unittest.main()
