#!/usr/bin/env python3
"""Independent verifier tests for the exact Rust 1.97.1 source tree."""

from __future__ import annotations

import copy
import fcntl
import importlib.util
import io
import json
import os
from pathlib import Path
import sys
import tarfile
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/verify-rust-source-tree-v1.py"


def load_module():
    spec = importlib.util.spec_from_file_location("verify_rust_source_tree_v1", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("Rust tree verifier module is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


VERIFY = load_module()


def source_fixture() -> bytes:
    ids = (
        "AUTH-RUST-1971-MANIFEST",
        "AUTH-RUST-1971-SIGNATURE",
        "AUTH-RUST-RELEASE-KEY",
        VERIFY.EXPECTED_SOURCE_ID,
        "AUTH-RUST-1971-SIDECAR",
    )
    kinds = ("MANIFEST", "SIGNATURE", "KEY", "SOURCE_ARCHIVE", "SIDECAR")
    paths = (
        "/dist/channel-rust-1.97.1.toml",
        "/dist/channel-rust-1.97.1.toml.asc",
        "/rust-key.gpg.ascii",
        "/dist/2026-07-16/rustc-1.97.1-src.tar.xz",
        "/dist/2026-07-16/rustc-1.97.1-src.tar.xz.sha256",
    )
    sizes = (845_916, 801, 5_326, VERIFY.ARCHIVE_BYTES, 90)
    digests = (
        "03569b1886ceb5c05276b50c8431ab111de944cd6140fe1fa7d821dd8e0f29cf",
        "14553bf89b963f1d1f0a92413b91510ed43f8d50c68fe665763747d815022017",
        "e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b",
        VERIFY.ARCHIVE_SHA256,
        "42bbd1473d90ff4c54f831ece8e0dae15b7d83c0a5f918a3e274fc780040b503",
    )
    authentication = []
    for ordinal, object_id in enumerate(ids):
        row = {
            "ordinal": ordinal,
            "object_id": object_id,
            "kind": kinds[ordinal],
            "origin": "https://static.rust-lang.org",
            "path": paths[ordinal],
            "bytes": sizes[ordinal],
            "sha256": digests[ordinal],
            "authority_role": "RUST_RELEASE_AUTHORITY",
            "signer_fingerprint": "108F66205EAEB0AAA8DD5E1C85AB96E6FA1BE5FE",
            "verification_profile": "OPENPGP_V1",
        }
        row["row_id"] = VERIFY.object_id(
            "tetra.release.authentication-object.v1", row, "row_id"
        )
        authentication.append(row)
    source = {
        "ordinal": 0,
        "source_id": VERIFY.EXPECTED_SOURCE_ID,
        "kind": "ARCHIVE",
        "project": "rust",
        "version": "1.97.1",
        "filename": "rustc-1.97.1-src.tar.xz",
        "initial_origin": "https://static.rust-lang.org",
        "initial_path": "/dist/2026-07-16/rustc-1.97.1-src.tar.xz",
        "redirect_count": 0,
        "redirects": [],
        "terminal_host": "static.rust-lang.org",
        "terminal_path": "/dist/2026-07-16/rustc-1.97.1-src.tar.xz",
        "expected_size": VERIFY.ARCHIVE_BYTES,
        "sha256": VERIFY.ARCHIVE_SHA256,
        "authentication_mode": "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1",
        "authentication_object_count": 5,
        "authentication_objects": authentication,
        "index_origin": "https://static.rust-lang.org",
        "index_path": "/dist/channel-rust-1.97.1.toml",
        "selected_row_size": VERIFY.ARCHIVE_BYTES,
        "selected_row_sha256": VERIFY.ARCHIVE_SHA256,
        "vcs_repository": "https://github.com/rust-lang/rust",
        "vcs_ref": "refs/tags/1.97.1",
        "tag_object": "bd3cd8fdf9945e13d317642df03363bfa1b4c30e",
        "peeled_commit": "8bab26f4f68e0e26f0bb7960be334d5b520ea452",
        "tree": "80301eeea621f74e1f9eedb2aea738a3c9ffa590",
        "verification_level": "V1_000A_AUTHENTICATED",
        "direct_consumer_count": 2,
        "direct_consumers": ["V1-000B", "V1-000"],
        "invalidation_descendant_count": 0,
        "invalidation_descendants": [],
    }
    source["row_id"] = VERIFY.object_id(
        "tetra.release.native-bootstrap-source-row.v2", source, "row_id"
    )
    return VERIFY.jcs(source)


def tar_fixture() -> bytes:
    buffer = io.BytesIO()
    with tarfile.open(fileobj=buffer, mode="w", format=tarfile.GNU_FORMAT) as archive:
        root = tarfile.TarInfo(VERIFY.EXPECTED_ROOT)
        root.type = tarfile.DIRTYPE
        root.mode = 0o755
        root.mtime = 0
        archive.addfile(root)

        path = VERIFY.EXPECTED_ROOT + "/vendor/" + "a" * 120
        payload = b"payload"
        regular = tarfile.TarInfo(path)
        regular.mode = 0o644
        regular.mtime = 0
        regular.size = len(payload)
        archive.addfile(regular, io.BytesIO(payload))

        link = tarfile.TarInfo(VERIFY.EXPECTED_ROOT + "/vendor/link")
        link.type = tarfile.SYMTYPE
        link.mode = 0o755
        link.mtime = 0
        link.linkname = "../src/stage0"
        archive.addfile(link)
    raw = bytearray(buffer.getvalue())
    # tarfile canonicalizes directory names with a trailing slash, while the
    # pinned Rust archive's stripped root row uses the exact root token.
    root_name = VERIFY.EXPECTED_ROOT.encode()
    raw[:100] = root_name + b"\0" * (100 - len(root_name))
    raw[148:156] = b" " * 8
    checksum = sum(raw[:512])
    raw[148:156] = f"{checksum:06o}".encode() + b"\0 "
    return bytes(raw)


class VerifyRustSourceTreeV1Test(unittest.TestCase):
    def test_strict_json_rejects_duplicate_float_and_out_of_range_integer(self):
        for raw in (
            b'{"a":1,"a":2}',
            b'{"a":1.0}',
            b'{"a":9007199254740992}',
        ):
            with self.subTest(raw=raw):
                with self.assertRaises(VERIFY.VerificationError):
                    VERIFY.strict_json(raw, 1024)

    def test_frozen_source_accepts_exact_row_and_rejects_signature_substitution(self):
        raw = source_fixture()
        source, canonical, signature = VERIFY.verify_source(raw)
        self.assertEqual(canonical, raw)
        self.assertEqual(source["source_id"], VERIFY.EXPECTED_SOURCE_ID)
        self.assertEqual(signature["object_id"], "AUTH-RUST-1971-SIGNATURE")

        mutated = copy.deepcopy(source)
        mutated_signature = mutated["authentication_objects"][1]
        mutated_signature["sha256"] = "0" * 64
        mutated_signature["row_id"] = VERIFY.object_id(
            "tetra.release.authentication-object.v1", mutated_signature, "row_id"
        )
        mutated["row_id"] = VERIFY.object_id(
            "tetra.release.native-bootstrap-source-row.v2", mutated, "row_id"
        )
        with self.assertRaisesRegex(VERIFY.VerificationError, "authentication row mismatch"):
            VERIFY.verify_source(VERIFY.jcs(mutated))

    def test_path_and_contextual_symlink_policy(self):
        self.assertEqual(VERIFY.normalize_path(VERIFY.EXPECTED_ROOT), ".")
        self.assertEqual(
            VERIFY.normalize_path(VERIFY.EXPECTED_ROOT + "/src/stage0"),
            "src/stage0",
        )
        for path in (
            "other/src/stage0",
            "/" + VERIFY.EXPECTED_ROOT + "/src/stage0",
            VERIFY.EXPECTED_ROOT + "/src/../stage0",
            VERIFY.EXPECTED_ROOT + "/src//stage0",
            VERIFY.EXPECTED_ROOT + "/cafe\u0301",
        ):
            with self.subTest(path=path):
                with self.assertRaises(VERIFY.VerificationError):
                    VERIFY.normalize_path(path)
        self.assertEqual(
            VERIFY.resolve_link("src/tools/rustfmt/bin/tool", "../../../stage0"),
            "src/stage0",
        )
        for target in ("/etc/passwd", "../../../../escape", "bad\0target"):
            with self.subTest(target=target):
                with self.assertRaises(VERIFY.VerificationError):
                    VERIFY.resolve_link("src/link", target)

    def test_exact_case_fold_collision_allowlist(self):
        paths = [path for pair in VERIFY.EXACT_CASE_PAIRS for path in pair]
        VERIFY.validate_exact_collisions(paths)
        with self.assertRaises(VERIFY.VerificationError):
            VERIFY.validate_exact_collisions(paths[:-1])
        with self.assertRaises(VERIFY.VerificationError):
            VERIFY.validate_exact_collisions(paths + ["unexpected/Foo", "unexpected/foo"])

    def test_raw_parser_accepts_gnu_long_name_and_parent_symlink(self):
        members = VERIFY.parse_tar(io.BytesIO(tar_fixture()), cap=3)
        self.assertEqual([member.kind for member in members], ["DIRECTORY", "REGULAR", "SYMLINK"])
        self.assertEqual(members[0].path, ".")
        self.assertEqual(members[1].path, "vendor/" + "a" * 120)
        self.assertEqual(members[1].digest, VERIFY.hashlib.sha256(b"payload").hexdigest())
        self.assertEqual(members[2].link_target, "../src/stage0")

    def test_raw_parser_rejects_hardlinks_pax_extensions_and_number_overflow(self):
        buffer = io.BytesIO()
        with tarfile.open(fileobj=buffer, mode="w", format=tarfile.GNU_FORMAT) as archive:
            hardlink = tarfile.TarInfo(VERIFY.EXPECTED_ROOT + "/hard")
            hardlink.type = tarfile.LNKTYPE
            hardlink.mode = 0o644
            hardlink.mtime = 0
            hardlink.linkname = VERIFY.EXPECTED_ROOT + "/target"
            archive.addfile(hardlink)
        with self.assertRaisesRegex(VERIFY.VerificationError, "hardlink forbidden"):
            VERIFY.parse_tar(io.BytesIO(buffer.getvalue()), cap=1)
        with self.assertRaises(VERIFY.VerificationError):
            VERIFY._pax(b"16 xattr.bad=yes\n")
        overflow = bytearray(b"\xff" * 12)
        overflow[0] = 0xBF
        with self.assertRaises(VERIFY.VerificationError):
            VERIFY._tar_number(bytes(overflow))

    def test_historical_argv_profile_is_exact(self):
        arguments = [
            "--source-row-fd=5",
            "--archive-fd=6",
            "--candidate-manifest-fd=7",
            "--report-fd=8",
            "--expected-source-id=" + VERIFY.EXPECTED_SOURCE_ID,
            "--expected-root=" + VERIFY.EXPECTED_ROOT,
            "--archive-profile=" + VERIFY.ARGV_PROFILE,
        ]
        options = VERIFY.parse_arguments(arguments)
        self.assertEqual(options.archive_profile, "LARGE_SOURCE_V1")
        arguments[-1] = "--archive-profile=" + VERIFY.ACTIVE_PROFILE
        with self.assertRaises(VERIFY.VerificationError):
            VERIFY.parse_arguments(arguments)

    def test_candidate_prefix_scanner_extracts_only_archive_binding(self):
        raw = b'{"archive_binding":{"nested":{"escaped":"}\\\""},"value":1},"rows":[1,2,3]}'
        self.assertEqual(
            VERIFY._leading_object_member(raw, "archive_binding"),
            b'{"nested":{"escaped":"}\\\""},"value":1}',
        )
        for malformed in (b"{}", b'{"archive_binding":null}', b'{"archive_binding":{"x":1'):
            with self.subTest(raw=malformed):
                with self.assertRaises(VERIFY.VerificationError):
                    VERIFY._leading_object_member(malformed, "archive_binding")

    def test_invalid_archive_emits_v7_fail_closed_report(self):
        with tempfile.TemporaryDirectory() as directory:
            paths = [
                Path(directory) / name
                for name in ("source", "archive", "candidate", "report")
            ]
            paths[0].write_bytes(source_fixture())
            paths[1].write_bytes(b"not-the-pinned-archive")
            paths[2].write_bytes(b"{}")
            paths[3].touch()
            files = [path.open("r+b") for path in paths]
            try:
                self.assertFalse(VERIFY.execute(*(file.fileno() for file in files)))
                files[3].seek(0)
                report = json.load(files[3])
            finally:
                for file in files:
                    file.close()
        self.assertEqual(report["result"], "FAIL")
        self.assertEqual(report["mismatch_count"], 1)
        self.assertEqual(report["failure"]["decision_id"], VERIFY.DECISION_ID)
        self.assertEqual(report["failure"]["failure_class"], "RUST_TREE_INVALID")
        self.assertEqual(report["failure"]["publication_state"], "NO_PUBLICATION")
        self.assertEqual(
            report["failure"]["receipt_id"],
            VERIFY.object_id(
                "tetra.release.failure-receipt.v1", report["failure"], "receipt_id"
            ),
        )
        self.assertEqual(
            report["report_id"],
            VERIFY.object_id("tetra.release.validation-report.v1", report, "report_id"),
        )

    def test_implementation_is_source_disjoint_and_standard_library_only(self):
        source = MODULE.read_text(encoding="utf-8")
        self.assertNotIn("import tarfile", source)
        self.assertNotIn("archive/tar", source)
        self.assertNotIn("subprocess", source)
        self.assertIn("import lzma", source)
        self.assertIn("def parse_tar", source)

    @unittest.skipUnless(
        os.environ.get("TETRA_RUST_ARCHIVE") and os.environ.get("TETRA_RUST_CANDIDATE_MANIFEST"),
        "set TETRA_RUST_ARCHIVE and TETRA_RUST_CANDIDATE_MANIFEST for exact replay",
    )
    def test_real_pinned_archive_matches_full_candidate_manifest(self):
        archive_path = Path(os.environ["TETRA_RUST_ARCHIVE"])
        candidate_path = Path(os.environ["TETRA_RUST_CANDIDATE_MANIFEST"])
        with tempfile.TemporaryDirectory() as directory:
            source_path = Path(directory) / "source-row.json"
            report_path = Path(directory) / "validation-report.json"
            source_path.write_bytes(source_fixture())
            report_path.touch()
            with (
                Path(sys.executable).open("rb") as interpreter,
                MODULE.open("rb") as verifier,
                source_path.open("rb") as source,
                archive_path.open("rb") as archive,
                candidate_path.open("rb") as candidate,
                report_path.open("r+b") as report,
            ):
                inputs = (interpreter, verifier, source, archive, candidate, report)
                high_fds = tuple(
                    fcntl.fcntl(file.fileno(), fcntl.F_DUPFD, 32) for file in inputs
                )
                try:
                    targets = tuple(range(3, 9))

                    def bind_exact_descriptors() -> None:
                        for source_fd, target_fd in zip(high_fds, targets, strict=True):
                            os.dup2(source_fd, target_fd)

                    command = [
                        "tetra-a8-authoring-python",
                        "-I",
                        "-S",
                        "/proc/self/fd/4",
                        "--source-row-fd=5",
                        "--archive-fd=6",
                        "--candidate-manifest-fd=7",
                        "--report-fd=8",
                        "--expected-source-id=" + VERIFY.EXPECTED_SOURCE_ID,
                        "--expected-root=" + VERIFY.EXPECTED_ROOT,
                        "--archive-profile=" + VERIFY.ARGV_PROFILE,
                    ]
                    environment = {
                        "LC_ALL": "C",
                        "LANG": "C",
                        "TZ": "UTC",
                        "HOME": "/nonexistent",
                        "PATH": "",
                    }
                    child = os.fork()
                    if child == 0:
                        try:
                            bind_exact_descriptors()
                            os.chdir(directory)
                            os.execve("/proc/self/fd/3", command, environment)
                        except BaseException:
                            os._exit(127)
                    _, wait_status = os.waitpid(child, 0)
                    returncode = os.waitstatus_to_exitcode(wait_status)
                finally:
                    for descriptor in high_fds:
                        os.close(descriptor)
                self.assertEqual(
                    returncode,
                    0,
                    "exact fd3..8 interpreter/verifier ABI failed",
                )
                report.seek(0)
                report_raw = report.read()
                result = json.loads(report_raw)
        if output_path := os.environ.get("TETRA_RUST_REPORT_OUT"):
            output = os.open(output_path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            try:
                os.write(output, report_raw)
                os.fsync(output)
            finally:
                os.close(output)
        self.assertEqual(result["result"], "PASS")
        self.assertEqual(result["check_count"], 6)
        self.assertEqual(result["mismatch_count"], 0)
        self.assertIsNone(result["failure"])
        self.assertEqual(
            result["report_id"],
            VERIFY.object_id("tetra.release.validation-report.v1", result, "report_id"),
        )
        for ordinal, check in enumerate(result["checks"]):
            self.assertEqual(check["ordinal"], ordinal)
            self.assertEqual(check["result"], "PASS")
            self.assertEqual(
                check["row_id"],
                VERIFY.object_id("tetra.release.validation-check-row.v1", check, "row_id"),
            )
            for name in ("left_binding", "right_binding"):
                binding = check[name]
                self.assertEqual(
                    binding["binding_id"],
                    VERIFY.object_id("tetra.release.object-binding.v1", binding, "binding_id"),
                )
        candidate = json.loads(candidate_path.read_text(encoding="utf-8"))
        self.assertEqual(result["subject_id"], candidate["source_tree_id"])


if __name__ == "__main__":
    unittest.main()
