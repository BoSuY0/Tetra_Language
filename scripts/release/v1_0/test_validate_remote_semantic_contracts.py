#!/usr/bin/env python3
"""Adversarial capture/framing tests for the current P74 planning verifier."""

from __future__ import annotations

import importlib.util
import errno
import hashlib
import json
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import time
import unittest
from unittest import mock
from pathlib import Path


VALIDATOR = Path(__file__).with_name("validate-remote-semantic-contracts.py")
SPEC = importlib.util.spec_from_file_location("tetra_p74_validator_v3", VALIDATOR)
if SPEC is None or SPEC.loader is None:
    raise RuntimeError("cannot load P74 validator")
MODULE = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = MODULE
SPEC.loader.exec_module(MODULE)


class P74CaptureAdversarialTests(unittest.TestCase):
    _git_executable_authority: MODULE.GitExecutableAuthority | None = None

    def root_fd(self, root: Path) -> int:
        return os.open(
            root,
            os.O_RDONLY | os.O_CLOEXEC | os.O_DIRECTORY | os.O_NOFOLLOW,
        )

    @classmethod
    def repository_identity(
        cls,
        object_format: str,
        oid: str,
    ) -> MODULE.RepositoryIdentity:
        if cls._git_executable_authority is None:
            descriptor, authority = MODULE.open_retained_git_executable()
            os.close(descriptor)
            cls._git_executable_authority = authority
        return MODULE.RepositoryIdentity(
            object_format,
            oid,
            cls._git_executable_authority,
        )

    @staticmethod
    def load_authority(root: Path) -> MODULE.P31V3SourceAuthority:
        descriptor = os.open(
            root,
            os.O_RDONLY | os.O_CLOEXEC | os.O_DIRECTORY | os.O_NOFOLLOW,
        )
        try:
            return MODULE.load_p31_v3_source_authority(descriptor)
        finally:
            os.close(descriptor)

    @staticmethod
    def p31_review_bytes(
        *,
        relative: str,
        reviewer_agent_id: str,
        authority: MODULE.P31V3SourceAuthority,
        captured: dict[str, bytes],
        authored_paths: list[str] | None = None,
        subject: dict[str, str] | None = None,
        unresolved: dict[str, int] | None = None,
        verdict: str = "ACCEPT",
        role: str | None = None,
    ) -> bytes:
        value = {
            "schema": MODULE.P31_V3_REVIEW_SCHEMA,
            "reviewer_agent_id": reviewer_agent_id,
            "role": role or MODULE.P31_V3_REVIEW_ROLE,
            "authorship_evidence_kind": (
                MODULE.P31_V3_REVIEW_AUTHORSHIP_EVIDENCE
            ),
            "reviewed_subject": subject
            or MODULE.p31_reviewed_subject(authority, captured),
            "verdict": verdict,
            "unresolved_findings": unresolved or {"p0": 0, "p1": 0},
            "authored_paths": authored_paths or [relative],
            "decision_authority": (
                "user-delegated autonomous technical adjudication by "
                "GPT-5.6 Sol Ultra"
            ),
        }
        return (
            f"<!-- BEGIN {MODULE.P31_V3_REVIEW_MARKER} -->\n```json\n".encode()
            + MODULE.p31_jcs_bytes(value)
            + f"\n```\n<!-- END {MODULE.P31_V3_REVIEW_MARKER} -->\n".encode()
        )

    @classmethod
    def p31_document(
        cls,
        root: Path,
        identity: MODULE.RepositoryIdentity,
    ) -> tuple[
        MODULE.P31V3SourceAuthority,
        MODULE.P31V3Document,
        dict[str, bytes],
        tuple[str, str],
    ]:
        authority = cls.load_authority(root)
        reviews = (
            ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/"
            "P171-test-review-one.md",
            ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/"
            "P171-test-review-two.md",
        )
        captured = {
            relative: (root / relative).read_bytes()
            for relative in {
                MODULE.P31_V3_PRODUCER_REL,
                MODULE.P31_V3_RENDERER_REL,
                authority.contract_relative,
                *authority.source_paths,
            }
        }
        for relative, reviewer in zip(
            reviews,
            ("/root/p901_p31_reviewer", "/root/p902_p31_reviewer"),
            strict=True,
        ):
            captured[relative] = cls.p31_review_bytes(
                relative=relative,
                reviewer_agent_id=reviewer,
                authority=authority,
                captured=captured,
            )
        input_paths = MODULE.p31_input_paths(authority, reviews)
        input_manifest = MODULE.p31_input_manifest_sha256(input_paths, captured)
        document = MODULE.build_p31_v3_document(
            authority=authority,
            repository_identity=identity,
            captured_bytes=captured,
            review_paths=reviews,
            manifest_read1_sha256=input_manifest,
            manifest_read2_sha256=input_manifest,
            unresolved_p0=0,
            unresolved_p1=0,
            write_scope_quiet=True,
        )
        return authority, document, captured, reviews

    @classmethod
    def prepare_p31_capture_root(
        cls,
        source_root: Path,
        raw_root: str,
    ) -> tuple[Path, tuple[str, str]]:
        root = cls.copy_causal_root(source_root, raw_root)
        cls.init_git_root(root)
        descriptor = os.open(
            root,
            os.O_RDONLY | os.O_CLOEXEC | os.O_DIRECTORY | os.O_NOFOLLOW,
        )
        git_descriptor = MODULE.open_git_metadata_anchor(descriptor)
        try:
            identity = MODULE.resolve_repository_identity_from_anchor(
                descriptor,
                git_descriptor,
            )
        finally:
            os.close(git_descriptor)
            os.close(descriptor)
        try:
            _, _, captured, reviews = cls.p31_document(root, identity)
        finally:
            identity.close()
        for relative in reviews:
            target = root / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(captured[relative])
        return root, reviews

    @staticmethod
    def p31_capture_command(root: Path, reviews: tuple[str, str]) -> list[str]:
        return [
            sys.executable,
            str(root / MODULE.P31_V3_PRODUCER_REL),
            "--root",
            str(root),
            "--capture-p31-v3",
            "--p31-review",
            reviews[0],
            "--p31-review",
            reviews[1],
            "--p31-unresolved-p0",
            "0",
            "--p31-unresolved-p1",
            "0",
            "--p31-write-scope-quiet",
            "--json",
        ]

    @staticmethod
    def copy_causal_root(source_root: Path, raw_root: str) -> Path:
        root = Path(raw_root)
        for relative in MODULE.CAUSAL_PATHS:
            source = source_root / relative
            target = root / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(source, target)
        return root

    @staticmethod
    def run_validator(
        root: Path,
        *,
        require_p31: bool = False,
    ) -> subprocess.CompletedProcess[str]:
        command = [
            sys.executable,
            str(root / "scripts/release/v1_0/validate-remote-semantic-contracts.py"),
            "--root",
            str(root),
            "--json",
        ]
        if require_p31:
            command.append("--require-p31-v3")
        return subprocess.run(
            command,
            check=False,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
        )

    def assert_typed_cli_reject(
        self,
        result: subprocess.CompletedProcess[str],
        reject_name: str,
    ) -> None:
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertEqual(result.stdout, "")
        self.assertRegex(result.stderr, rf"^{reject_name}: [^\n]+\n$")
        self.assertNotIn("Traceback", result.stderr)
        self.assertNotIn("INTERNAL_HARNESS", result.stderr)

    @staticmethod
    def object_inventory(path: Path) -> tuple[tuple[str, int, str], ...]:
        rows = []
        for candidate in sorted(path.rglob("*")):
            if candidate.is_file():
                raw = candidate.read_bytes()
                rows.append(
                    (
                        candidate.relative_to(path).as_posix(),
                        len(raw),
                        hashlib.sha256(raw).hexdigest(),
                    )
                )
        return tuple(rows)

    @staticmethod
    def init_git_root(root: Path, *, object_format: str = "sha1") -> None:
        command = [MODULE.GIT_EXECUTABLE, "init", "-q"]
        if object_format == "sha256":
            command.append("--object-format=sha256")
        command.append(str(root))
        subprocess.run(command, check=True)
        anchor = root / "anchor"
        anchor.write_text("P171 local identity anchor\n", encoding="utf-8")
        subprocess.run(
            [MODULE.GIT_EXECUTABLE, "-C", str(root), "add", anchor.name],
            check=True,
        )
        subprocess.run(
            [
                MODULE.GIT_EXECUTABLE,
                "-C",
                str(root),
                "-c",
                "user.name=Tetra P171 Test",
                "-c",
                "user.email=p171@example.invalid",
                "commit",
                "-q",
                "-m",
                "P171 identity anchor",
            ],
            check=True,
        )

    def test_component_symlink_and_special_file_reject(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            root = Path(raw_root)
            (root / "real").mkdir()
            (root / "real/input.json").write_bytes(b"{}\n")
            (root / "alias").symlink_to("real", target_is_directory=True)
            os.mkfifo(root / "fifo")
            descriptor = self.root_fd(root)
            try:
                with self.assertRaises(MODULE.CaptureReject):
                    MODULE.capture_one(descriptor, "alias/input.json")
                with self.assertRaises(MODULE.CaptureReject):
                    MODULE.capture_one(descriptor, "fifo")
            finally:
                os.close(descriptor)

    def test_byte_identical_inode_exchange_rejects_complete_set(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            root = Path(raw_root)
            target = root / "authority.json"
            target.write_bytes(b"{}\n")
            descriptor = self.root_fd(root)
            first: dict[str, MODULE.CapturedFile] = {}
            second: dict[str, MODULE.CapturedFile] = {}
            try:
                first = MODULE.capture_set(descriptor, ("authority.json",))
                target.rename(root / "old-authority.json")
                target.write_bytes(b"{}\n")
                second = MODULE.capture_set(descriptor, ("authority.json",))
                with self.assertRaises(MODULE.CaptureReject):
                    MODULE.verify_capture_pair(
                        descriptor,
                        ("authority.json",),
                        first,
                        second,
                    )
            finally:
                MODULE.close_capture(second)
                MODULE.close_capture(first)
                os.close(descriptor)

    def test_missing_member_rejects_complete_set(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            root = Path(raw_root)
            (root / "present").write_bytes(b"ok\n")
            descriptor = self.root_fd(root)
            try:
                with self.assertRaises(MODULE.CaptureReject):
                    MODULE.capture_set(descriptor, ("missing", "present"))
            finally:
                os.close(descriptor)

    def test_bom_cr_and_terminal_lf_policy_is_exact(self) -> None:
        MODULE.validate_text_framing("valid", b"valid\n")
        for candidate in (
            b"\xef\xbb\xbfvalid\n",
            b"valid\r\n",
            b"valid\rbody\n",
            b"valid",
            b"valid\n\n",
            b"valid\x00\n",
        ):
            with self.subTest(candidate=candidate):
                with self.assertRaises(MODULE.FramingReject):
                    MODULE.validate_text_framing("invalid", candidate)

    def test_untyped_exception_cannot_be_reclassified(self) -> None:
        with self.assertRaises(KeyError):
            {}["missing"]
        self.assertFalse(issubclass(KeyError, MODULE.P74Reject))
        self.assertFalse(issubclass(TypeError, MODULE.P74Reject))
        self.assertFalse(issubclass(IndexError, MODULE.P74Reject))

    def test_git_resolver_capture_is_byte_and_time_bounded(self) -> None:
        oversized = subprocess.Popen(
            [sys.executable, "-c", "import os; os.write(1, b'x' * 65)"],
            stdout=subprocess.PIPE,
            start_new_session=True,
        )
        with self.assertRaises(MODULE.CaptureReject):
            MODULE.bounded_process_stdout(
                oversized,
                limit=64,
                timeout_seconds=1,
            )
        delayed = subprocess.Popen(
            [sys.executable, "-c", "import time; time.sleep(1)"],
            stdout=subprocess.PIPE,
            start_new_session=True,
        )
        with self.assertRaises(MODULE.CaptureReject):
            MODULE.bounded_process_stdout(
                delayed,
                limit=64,
                timeout_seconds=0.01,
            )

    def test_git_timeout_kills_descendant_retaining_stdout(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            pid_file = Path(raw_root) / "descendant.pid"
            script = (
                "import os,pathlib,subprocess,sys;"
                "child=subprocess.Popen([sys.executable,'-c',"
                "'import time;time.sleep(60)']);"
                "pathlib.Path(sys.argv[1]).write_text(str(child.pid));"
                "os._exit(0)"
            )
            process = subprocess.Popen(
                [sys.executable, "-c", script, str(pid_file)],
                stdout=subprocess.PIPE,
                start_new_session=True,
            )
            group = process.pid
            with self.assertRaises(MODULE.CaptureReject):
                MODULE.bounded_process_stdout(
                    process,
                    limit=64,
                    timeout_seconds=0.1,
                )
            self.assertTrue(pid_file.is_file())
            deadline = time.monotonic() + 2
            while time.monotonic() < deadline:
                try:
                    os.killpg(group, 0)
                except ProcessLookupError:
                    break
                time.sleep(0.01)
            else:
                self.fail("resolver descendant process group survived timeout")

    def test_retained_git_anchor_observes_head_change(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            root = Path(raw_root)
            subprocess.run(
                [MODULE.GIT_EXECUTABLE, "init", "-q", str(root)],
                check=True,
            )
            anchor = root / "anchor"
            anchor.write_text("one\n", encoding="utf-8")
            subprocess.run(
                [MODULE.GIT_EXECUTABLE, "-C", str(root), "add", anchor.name],
                check=True,
            )
            commit = [
                MODULE.GIT_EXECUTABLE,
                "-C",
                str(root),
                "-c",
                "user.name=Tetra P161 Test",
                "-c",
                "user.email=p161@example.invalid",
                "commit",
                "-q",
                "-m",
            ]
            subprocess.run(commit + ["one"], check=True)
            root_descriptor = self.root_fd(root)
            git_descriptor = MODULE.open_git_metadata_anchor(root_descriptor)
            try:
                before = MODULE.resolve_repository_head_from_anchor(
                    root_descriptor,
                    git_descriptor,
                )
                anchor.write_text("two\n", encoding="utf-8")
                subprocess.run(
                    [MODULE.GIT_EXECUTABLE, "-C", str(root), "add", anchor.name],
                    check=True,
                )
                subprocess.run(commit + ["two"], check=True)
                after = MODULE.resolve_repository_head_from_anchor(
                    root_descriptor,
                    git_descriptor,
                )
                self.assertNotEqual(before, after)
            finally:
                os.close(git_descriptor)
                os.close(root_descriptor)

    def test_sha256_repository_identity_is_algorithm_sized(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            root = Path(raw_root)
            self.init_git_root(root, object_format="sha256")
            root_descriptor = self.root_fd(root)
            git_descriptor = MODULE.open_git_metadata_anchor(root_descriptor)
            try:
                identity = MODULE.resolve_repository_identity_from_anchor(
                    root_descriptor,
                    git_descriptor,
                )
            finally:
                os.close(git_descriptor)
                os.close(root_descriptor)
            try:
                self.assertEqual(identity.object_format, "sha256")
                self.assertRegex(identity.oid, r"^[0-9a-f]{64}$")
            finally:
                identity.close()

    def test_git_external_metadata_authorities_fail_closed(self) -> None:
        cases = (
            "commondir",
            "alternates",
            "http-alternates",
            "include",
            "external-command",
            "promisor",
            "partial-clone",
            "protocol-file-allow",
            "url-instead-of",
            "alternate-refs-command",
            "future-unknown-key",
        )
        for case in cases:
            with self.subTest(case=case), tempfile.TemporaryDirectory() as raw_root:
                base = Path(raw_root)
                root = base / "repository"
                root.mkdir()
                self.init_git_root(root)
                canary = base / "outside-canary"
                helper = base / "outside-helper"
                helper.write_text(
                    "#!/bin/sh\nprintf invoked > " + str(canary) + "\n",
                    encoding="utf-8",
                )
                helper.chmod(0o700)
                if case == "commondir":
                    (root / ".git/commondir").write_text(
                        "../outside-git\n",
                        encoding="utf-8",
                    )
                elif case in {"alternates", "http-alternates"}:
                    target = root / f".git/objects/info/{case}"
                    target.write_text(str(base / "outside-objects") + "\n")
                elif case == "include":
                    outside = base / "outside.config"
                    outside.write_text(
                        "[core]\n\tfsmonitor = " + str(helper) + "\n",
                        encoding="utf-8",
                    )
                    with (root / ".git/config").open("a", encoding="utf-8") as stream:
                        stream.write(f"[include]\n\tpath = {outside}\n")
                elif case == "external-command":
                    with (root / ".git/config").open("a", encoding="utf-8") as stream:
                        stream.write(f"[core]\n\tfsmonitor = {helper}\n")
                elif case == "promisor":
                    with (root / ".git/config").open("a", encoding="utf-8") as stream:
                        stream.write('[remote "p171"]\n\tpromisor = true\n')
                elif case == "partial-clone":
                    with (root / ".git/config").open("a", encoding="utf-8") as stream:
                        stream.write(
                            '[remote "p171"]\n\tpartialclonefilter = blob:none\n'
                        )
                elif case == "protocol-file-allow":
                    with (root / ".git/config").open("a", encoding="utf-8") as stream:
                        stream.write('[protocol "file"]\n\tallow = always\n')
                elif case == "url-instead-of":
                    with (root / ".git/config").open("a", encoding="utf-8") as stream:
                        stream.write('[url "ext::outside"]\n\tinsteadOf = https://\n')
                elif case == "alternate-refs-command":
                    with (root / ".git/config").open("a", encoding="utf-8") as stream:
                        stream.write(
                            f"[core]\n\talternateRefsCommand = {helper}\n"
                        )
                else:
                    with (root / ".git/config").open("a", encoding="utf-8") as stream:
                        stream.write("[core]\n\tfutureCommandAuthority = p171\n")
                before = self.object_inventory(root / ".git")
                descriptor = self.root_fd(root)
                try:
                    with self.assertRaises(MODULE.CaptureReject):
                        MODULE.resolve_repository_head(descriptor)
                finally:
                    os.close(descriptor)
                self.assertFalse(canary.exists())
                self.assertEqual(self.object_inventory(root / ".git"), before)

    def test_git_head_ref_and_object_symlinks_are_rejected(self) -> None:
        for case in ("head", "ref", "object"):
            with self.subTest(case=case), tempfile.TemporaryDirectory() as raw_root:
                base = Path(raw_root)
                root = base / "repository"
                root.mkdir()
                self.init_git_root(root)
                oid = subprocess.run(
                    [MODULE.GIT_EXECUTABLE, "-C", str(root), "rev-parse", "HEAD"],
                    check=True,
                    stdout=subprocess.PIPE,
                    text=True,
                ).stdout.strip()
                if case == "head":
                    target = base / "outside-head"
                    target.write_text("ref: refs/heads/main\n", encoding="utf-8")
                    (root / ".git/HEAD").unlink()
                    (root / ".git/HEAD").symlink_to(target)
                elif case == "ref":
                    target = base / "outside-ref"
                    target.write_text(oid + "\n", encoding="utf-8")
                    ref = root / ".git/refs/heads/master"
                    if not ref.exists():
                        ref = root / ".git/refs/heads/main"
                    ref.unlink()
                    ref.symlink_to(target)
                else:
                    object_path = root / f".git/objects/{oid[:2]}/{oid[2:]}"
                    target = base / "outside-object"
                    shutil.copyfile(object_path, target)
                    object_path.unlink()
                    object_path.symlink_to(target)
                descriptor = self.root_fd(root)
                try:
                    with self.assertRaises(MODULE.CaptureReject):
                        MODULE.resolve_repository_head(descriptor)
                finally:
                    os.close(descriptor)

    def test_git_hardlinked_or_group_writable_metadata_is_rejected(self) -> None:
        cases = ("head-hardlink", "object-hardlink", "config-group-writable")
        for case in cases:
            with self.subTest(case=case), tempfile.TemporaryDirectory() as raw_root:
                base = Path(raw_root)
                root = base / "repository"
                root.mkdir()
                self.init_git_root(root)
                oid = subprocess.run(
                    [MODULE.GIT_EXECUTABLE, "-C", str(root), "rev-parse", "HEAD"],
                    check=True,
                    stdout=subprocess.PIPE,
                    text=True,
                ).stdout.strip()
                if case == "head-hardlink":
                    os.link(root / ".git/HEAD", base / "outside-head")
                elif case == "object-hardlink":
                    object_path = root / f".git/objects/{oid[:2]}/{oid[2:]}"
                    os.link(object_path, base / "outside-object")
                else:
                    (root / ".git/config").chmod(0o664)
                descriptor = self.root_fd(root)
                try:
                    with self.assertRaises(MODULE.CaptureReject):
                        MODULE.resolve_repository_head(descriptor)
                finally:
                    os.close(descriptor)

    def test_git_path_replacement_cannot_replace_retained_executable(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            base = Path(raw_root)
            root = base / "repository"
            root.mkdir()
            self.init_git_root(root)
            executable = base / "git"
            retained = base / "git.retained"
            canary = base / "replacement-invoked"
            shutil.copyfile(MODULE.GIT_EXECUTABLE, executable)
            executable.chmod(0o555)
            original_executable = MODULE.GIT_EXECUTABLE
            original_popen = subprocess.Popen
            invocations: list[str] = []
            replaced = False

            def replacing_popen(command, *args, **kwargs):
                nonlocal replaced
                invocations.append(str(command[0]))
                if not replaced:
                    executable.rename(retained)
                    executable.write_text(
                        "#!/bin/sh\nprintf invoked > " + str(canary) + "\n",
                        encoding="utf-8",
                    )
                    executable.chmod(0o555)
                    replaced = True
                return original_popen(command, *args, **kwargs)

            MODULE.GIT_EXECUTABLE = str(executable)
            descriptor = self.root_fd(root)
            try:
                with mock.patch.object(
                    MODULE.subprocess,
                    "Popen",
                    side_effect=replacing_popen,
                ), self.assertRaises(MODULE.CaptureReject):
                    MODULE.resolve_repository_head(descriptor)
            finally:
                os.close(descriptor)
                MODULE.GIT_EXECUTABLE = original_executable
            self.assertTrue(replaced)
            self.assertFalse(canary.exists())
            self.assertTrue(invocations)
            self.assertTrue(
                all(path.startswith("/proc/self/fd/") for path in invocations)
            )

    def test_current_user_writable_git_executable_is_rejected(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            executable = Path(raw_root) / "git"
            shutil.copyfile(MODULE.GIT_EXECUTABLE, executable)
            executable.chmod(0o755)
            original_executable = MODULE.GIT_EXECUTABLE
            MODULE.GIT_EXECUTABLE = str(executable)
            try:
                with self.assertRaises(MODULE.CaptureReject):
                    MODULE.open_retained_git_executable()
            finally:
                MODULE.GIT_EXECUTABLE = original_executable

    def test_retained_git_lease_rejects_same_bytes_path_exchange(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            base = Path(raw_root)
            root = base / "repository"
            root.mkdir()
            self.init_git_root(root)
            executable = base / "git"
            replacement_source = Path(MODULE.GIT_EXECUTABLE).read_bytes()
            executable.write_bytes(replacement_source)
            executable.chmod(0o555)
            original_executable = MODULE.GIT_EXECUTABLE
            MODULE.GIT_EXECUTABLE = str(executable)
            root_descriptor = self.root_fd(root)
            git_descriptor = MODULE.open_git_metadata_anchor(root_descriptor)
            identity: MODULE.RepositoryIdentity | None = None
            try:
                identity = MODULE.resolve_repository_identity_from_anchor(
                    root_descriptor,
                    git_descriptor,
                )
                executable.rename(base / "git.retained")
                executable.write_bytes(replacement_source)
                executable.chmod(0o555)
                with self.assertRaises(MODULE.P31AuthorityReject):
                    identity.verify_retained(root_descriptor, git_descriptor)
            finally:
                if identity is not None:
                    identity.close()
                os.close(git_descriptor)
                os.close(root_descriptor)
                MODULE.GIT_EXECUTABLE = original_executable

    def test_process_reap_path_has_no_unbounded_second_wait(self) -> None:
        class NeverReaped:
            pid = 404040

            def __init__(self) -> None:
                self.wait_calls: list[float | None] = []

            def wait(self, timeout: float | None = None) -> None:
                self.wait_calls.append(timeout)
                raise subprocess.TimeoutExpired("p171", timeout)

            def kill(self) -> None:
                return None

        process = NeverReaped()
        with mock.patch.object(MODULE.os, "killpg"), self.assertRaisesRegex(
            MODULE.CaptureReject,
            "REAP_BOUND_EXCEEDED",
        ):
            MODULE.kill_and_reap_process_group(process)
        self.assertEqual(process.wait_calls, [1, 1])
        self.assertNotIn(None, process.wait_calls)

    def test_partial_clone_missing_head_is_local_fail_closed(self) -> None:
        source_root = VALIDATOR.parents[3]
        with tempfile.TemporaryDirectory() as raw_root:
            base = Path(raw_root)
            origin = base / "origin"
            root = base / "partial"
            origin.mkdir()
            subprocess.run(
                [MODULE.GIT_EXECUTABLE, "init", "-q", str(origin)],
                check=True,
            )
            anchor = origin / "anchor"
            anchor.write_text("P164 partial-clone anchor\n", encoding="utf-8")
            subprocess.run(
                [MODULE.GIT_EXECUTABLE, "-C", str(origin), "add", "anchor"],
                check=True,
            )
            subprocess.run(
                [
                    MODULE.GIT_EXECUTABLE,
                    "-C",
                    str(origin),
                    "-c",
                    "user.name=Tetra P164 Test",
                    "-c",
                    "user.email=p164@example.invalid",
                    "commit",
                    "-q",
                    "-m",
                    "partial anchor",
                ],
                check=True,
            )
            subprocess.run(
                [
                    MODULE.GIT_EXECUTABLE,
                    "-C",
                    str(origin),
                    "config",
                    "uploadpack.allowFilter",
                    "true",
                ],
                check=True,
            )
            subprocess.run(
                [
                    MODULE.GIT_EXECUTABLE,
                    "clone",
                    "-q",
                    "--filter=blob:none",
                    "--no-checkout",
                    origin.as_uri(),
                    str(root),
                ],
                check=True,
            )
            self.copy_causal_root(source_root, str(root))

            canary = base / "remote-helper.invoked"
            helper = base / "promisor-helper"
            helper.write_text(
                "#!/bin/sh\n"
                "set -eu\n"
                f"printf invoked > '{canary}'\n"
                "exec /usr/bin/git upload-pack \"$1\"\n",
                encoding="utf-8",
            )
            helper.chmod(0o700)
            valid_ext_remote = f"ext::{helper} {origin}"
            subprocess.run(
                [
                    MODULE.GIT_EXECUTABLE,
                    "-C",
                    str(root),
                    "remote",
                    "set-url",
                    "origin",
                    valid_ext_remote,
                ],
                check=True,
            )
            subprocess.run(
                [
                    MODULE.GIT_EXECUTABLE,
                    "-C",
                    str(root),
                    "config",
                    "protocol.ext.allow",
                    "always",
                ],
                check=True,
            )
            objects = root / ".git/objects"
            for candidate in sorted(objects.rglob("*"), reverse=True):
                if candidate.is_file() or candidate.is_symlink():
                    candidate.unlink()
            before = self.object_inventory(objects)
            git_before = self.object_inventory(root / ".git")
            self.assertEqual(before, ())

            descriptor = self.root_fd(root)
            try:
                with self.assertRaises(MODULE.CaptureReject):
                    MODULE.resolve_repository_head(descriptor)
            finally:
                os.close(descriptor)
            self.assertEqual(self.object_inventory(objects), before)
            self.assertEqual(self.object_inventory(root / ".git"), git_before)
            self.assertFalse(canary.exists())
            self.assertEqual(MODULE.GIT_HEAD_ENVIRONMENT["GIT_NO_LAZY_FETCH"], "1")
            self.assertEqual(MODULE.GIT_HEAD_ENVIRONMENT["GIT_ALLOW_PROTOCOL"], "")
            self.assertEqual(
                MODULE.GIT_HEAD_COMMAND_CONFIG["protocol.allow"],
                "never",
            )

    def test_p31_v3_join_binds_persisted_sources_reviews_and_head(self) -> None:
        root = VALIDATOR.parents[3]
        descriptor = self.root_fd(root)
        try:
            git_descriptor = MODULE.open_git_metadata_anchor(descriptor)
            try:
                identity = MODULE.resolve_repository_identity_from_anchor(
                    descriptor,
                    git_descriptor,
                )
            finally:
                os.close(git_descriptor)
        finally:
            os.close(descriptor)
        try:
            authority, document, captured, _ = self.p31_document(root, identity)
            captured[MODULE.P31_HANDOFF_REL] = document.raw
            previous = MODULE.CAPTURED_BYTES
            try:
                MODULE.CAPTURED_BYTES = captured
                self.assertEqual(
                    MODULE.validate_p31_handoff(
                        required=True,
                        authority=authority,
                        repository_identity=identity,
                        captured_bytes=captured,
                    ),
                    "BOUND_CURRENT_GENERATION_V3",
                )
                foreign = json.loads(json.dumps(document.attestation))
                foreign["repository"]["commit_oid"] = "0" * len(identity.oid)
                captured[MODULE.P31_HANDOFF_REL] = MODULE.render_p31_v3_markdown(
                    foreign
                )
                with self.assertRaises(MODULE.CaptureReject):
                    MODULE.validate_p31_handoff(
                        required=True,
                        authority=authority,
                        repository_identity=identity,
                        captured_bytes=captured,
                    )
            finally:
                MODULE.CAPTURED_BYTES = previous
        finally:
            identity.close()

    def test_p31_review_authority_rejects_impersonation_and_lied_counts(self) -> None:
        root = VALIDATOR.parents[3]
        identity = self.repository_identity("sha1", "1" * 40)
        authority, _, baseline, reviews = self.p31_document(root, identity)

        def expect_reject(candidate: dict[str, bytes], label: str) -> None:
            with self.subTest(label=label), self.assertRaises(
                MODULE.P74Reject
            ):
                MODULE.build_p31_v3_document(
                    authority=authority,
                    repository_identity=identity,
                    captured_bytes=candidate,
                    review_paths=reviews,
                    manifest_read1_sha256="0" * 64,
                    manifest_read2_sha256="0" * 64,
                    unresolved_p0=0,
                    unresolved_p1=0,
                    write_scope_quiet=True,
                )

        first, second = reviews
        candidate = dict(baseline)
        candidate[second] = self.p31_review_bytes(
            relative=second,
            reviewer_agent_id="/root/p901_p31_reviewer",
            authority=authority,
            captured=candidate,
        )
        expect_reject(candidate, "same-reviewer-different-path")

        candidate = dict(baseline)
        candidate[second] = candidate[first]
        expect_reject(candidate, "copied-review-block")

        candidate = dict(baseline)
        candidate[first] = self.p31_review_bytes(
            relative=first,
            reviewer_agent_id="/root/p161_p157_verifier_repair",
            authority=authority,
            captured=candidate,
        )
        expect_reject(candidate, "author-self-review")

        candidate = dict(baseline)
        subject = MODULE.p31_reviewed_subject(authority, candidate)
        subject["source_manifest_sha256"] = "0" * 64
        candidate[first] = self.p31_review_bytes(
            relative=first,
            reviewer_agent_id="/root/p901_p31_reviewer",
            authority=authority,
            captured=candidate,
            subject=subject,
        )
        expect_reject(candidate, "mismatched-reviewed-subject")

        candidate = dict(baseline)
        candidate[first] = b"# Prose-only acceptance\n"
        expect_reject(candidate, "prose-only-review")

        candidate = dict(baseline)
        review_opener = (
            f"<!-- BEGIN {MODULE.P31_V3_REVIEW_MARKER} -->\n```json\n".encode()
        )
        payload_start = len(review_opener)
        candidate[first] = (
            review_opener
            + b'{"schema":"duplicate",'
            + candidate[first][payload_start + 1 :]
        )
        expect_reject(candidate, "review-duplicate-key")

        candidate = dict(baseline)
        candidate[first] = candidate[first].replace(b"\n", b"\r\n")
        expect_reject(candidate, "review-crlf")

        candidate = dict(baseline)
        candidate[first] = self.p31_review_bytes(
            relative=first,
            reviewer_agent_id="/root/p901_p31_reviewer",
            authority=authority,
            captured=candidate,
            authored_paths=[first, MODULE.P31_V3_PRODUCER_REL],
        )
        expect_reject(candidate, "reviewer-authored-producer")

        candidate = dict(baseline)
        candidate[first] = self.p31_review_bytes(
            relative=first,
            reviewer_agent_id="/root/p901_p31_reviewer",
            authority=authority,
            captured=candidate,
            unresolved={"p0": 1, "p1": 0},
        )
        expect_reject(candidate, "caller-lied-zero")

    def test_every_p31_attestation_leaf_mutation_rejects(self) -> None:
        root = VALIDATOR.parents[3]
        identity = self.repository_identity("sha1", "2" * 40)
        authority, document, captured, _ = self.p31_document(root, identity)

        def leaves(value: object, path: tuple[object, ...] = ()):
            if isinstance(value, dict):
                for key, nested in value.items():
                    yield from leaves(nested, path + (key,))
            elif isinstance(value, list):
                for index, nested in enumerate(value):
                    yield from leaves(nested, path + (index,))
            else:
                yield path, value

        def mutate(value: object) -> object:
            if isinstance(value, bool):
                return not value
            if isinstance(value, int):
                return value + 1
            if isinstance(value, str):
                if re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", value):
                    return ("1" if value[0] != "1" else "2") + value[1:]
                return value + "_MUTATED"
            return {"unexpected": True}

        def assign(candidate: object, path: tuple[object, ...], value: object) -> None:
            target = candidate
            for key in path[:-1]:
                target = target[key]  # type: ignore[index]
            target[path[-1]] = value  # type: ignore[index]

        mutations = 0
        for path, value in leaves(document.attestation):
            candidate = json.loads(json.dumps(document.attestation))
            assign(candidate, path, mutate(value))
            with self.subTest(path=path), self.assertRaises(MODULE.P31AuthorityReject):
                mutated = MODULE.parse_p31_v3_markdown(
                    MODULE.render_p31_v3_markdown(candidate),
                    authority,
                )
                MODULE.verify_p31_v3_from_capture(
                    document=mutated,
                    authority=authority,
                    repository_identity=identity,
                    captured_bytes=captured,
                )
            mutations += 1
        self.assertGreaterEqual(mutations, 100)

    def test_p31_closed_object_shape_and_type_mutations_reject_typed(self) -> None:
        root = VALIDATOR.parents[3]
        authority, document, _, _ = self.p31_document(
            root,
            self.repository_identity("sha1", "5" * 40),
        )

        def nested(candidate: object, path: tuple[object, ...]) -> dict:
            value = candidate
            for key in path:
                value = value[key]  # type: ignore[index]
            self.assertIsInstance(value, dict)
            return value  # type: ignore[return-value]

        def wrong_type(value: object) -> object:
            if isinstance(value, bool):
                return "NOT_BOOL"
            if isinstance(value, int):
                return "NOT_INTEGER"
            if isinstance(value, str):
                return []
            if isinstance(value, list):
                return {}
            if isinstance(value, dict):
                return []
            return "NOT_NULL"

        object_paths = (
            (),
            ("repository",),
            ("git_resolver",),
            ("git_resolver", "identity"),
            ("producer",),
            ("renderer",),
            ("source_contract",),
            ("source_manifest",),
            ("source_manifest", "rows", 0),
            ("input_capture",),
            ("independent_reviews", 0),
            ("independent_reviews", 0, "unresolved_findings"),
            ("unresolved_findings",),
            ("gates",),
            ("invalidation",),
            ("outer_authority",),
        )
        for path in object_paths:
            source = nested(document.attestation, path)
            for field in sorted(source):
                missing = json.loads(json.dumps(document.attestation))
                del nested(missing, path)[field]
                malformed = json.loads(json.dumps(document.attestation))
                malformed_object = nested(malformed, path)
                malformed_object[field] = wrong_type(malformed_object[field])
                for label, candidate in (
                    ("missing", missing),
                    ("wrong-type", malformed),
                ):
                    with self.subTest(path=path, field=field, label=label):
                        with self.assertRaises(MODULE.P31AuthorityReject):
                            MODULE.parse_p31_v3_markdown(
                                MODULE.render_p31_v3_markdown(candidate),
                                authority,
                            )
            surplus = json.loads(json.dumps(document.attestation))
            nested(surplus, path)["p171_surplus"] = True
            with self.subTest(path=path, label="surplus"):
                with self.assertRaises(MODULE.P31AuthorityReject):
                    MODULE.parse_p31_v3_markdown(
                        MODULE.render_p31_v3_markdown(surplus),
                        authority,
                    )

    def test_p31_forbids_false_capsule_produced_git_provenance(self) -> None:
        root = VALIDATOR.parents[3]
        authority, document, _, _ = self.p31_document(
            root,
            self.repository_identity("sha1", "4" * 40),
        )
        candidate = json.loads(json.dumps(document.attestation))
        candidate["git_resolver"]["provenance"] = "CAPSULE_PRODUCED"
        with self.assertRaises(MODULE.P31AuthorityReject):
            MODULE.parse_p31_v3_markdown(
                MODULE.render_p31_v3_markdown(candidate),
                authority,
            )

    def test_p31_public_verify_missing_authorities_rejects_typed(self) -> None:
        root = VALIDATOR.parents[3]
        identity = self.repository_identity("sha1", "6" * 40)
        authority, document, captured, reviews = self.p31_document(root, identity)
        paths = (
            MODULE.P31_V3_PRODUCER_REL,
            MODULE.P31_V3_RENDERER_REL,
            authority.contract_relative,
            authority.source_paths[0],
            MODULE.P31_V3_TOOLCHAIN_CAPSULE_REL,
            reviews[0],
        )
        for relative in paths:
            with self.subTest(relative=relative):
                candidate = dict(captured)
                del candidate[relative]
                with self.assertRaises(MODULE.P31AuthorityReject):
                    MODULE.verify_p31_v3_from_capture(
                        document=document,
                        authority=authority,
                        repository_identity=identity,
                        captured_bytes=candidate,
                    )

    def test_p31_jcs_and_markdown_framing_mutations_reject(self) -> None:
        root = VALIDATOR.parents[3]
        authority, document, _, _ = self.p31_document(
            root,
            self.repository_identity("sha1", "3" * 40),
        )
        opener = (
            f"<!-- BEGIN {MODULE.P31_V3_MARKER} -->\n```json\n".encode()
        )
        closer = (
            f"\n```\n<!-- END {MODULE.P31_V3_MARKER} -->\n".encode()
        )
        payload = document.raw[len(opener) : -len(closer)]
        candidates = {
            "noncanonical-space": opener + payload.replace(b":", b": ", 1) + closer,
            "duplicate-key": opener
            + b'{"schema":"duplicate",'
            + payload[1:]
            + closer,
            "prose-prefix": b"prose\n" + document.raw,
            "duplicate-block": document.raw + document.raw,
            "crlf": document.raw.replace(b"\n", b"\r\n"),
            "missing-final-lf": document.raw[:-1],
            "trailing-lf": document.raw + b"\n",
        }
        for label, candidate in candidates.items():
            with self.subTest(label=label), self.assertRaises(
                MODULE.P31AuthorityReject
            ):
                MODULE.parse_p31_v3_markdown(candidate, authority)

    def test_full_copied_root_p31_requires_actual_git_head(self) -> None:
        source_root = VALIDATOR.parents[3]
        with tempfile.TemporaryDirectory() as raw_root:
            root = self.copy_causal_root(source_root, raw_root)
            anchor = root / ".p31-head-anchor"
            anchor.write_text("P161 copied-root Git anchor\n", encoding="utf-8")
            commands = (
                [MODULE.GIT_EXECUTABLE, "init", "-q", str(root)],
                [MODULE.GIT_EXECUTABLE, "-C", str(root), "add", anchor.name],
                [
                    MODULE.GIT_EXECUTABLE,
                    "-C",
                    str(root),
                    "-c",
                    "user.name=Tetra P161 Test",
                    "-c",
                    "user.email=p161@example.invalid",
                    "commit",
                    "-q",
                    "-m",
                    "P161 anchor",
                ],
            )
            for command in commands:
                subprocess.run(command, check=True, stdout=subprocess.DEVNULL)
            root_descriptor = self.root_fd(root)
            git_descriptor = MODULE.open_git_metadata_anchor(root_descriptor)
            try:
                identity = MODULE.resolve_repository_identity_from_anchor(
                    root_descriptor,
                    git_descriptor,
                )
            finally:
                os.close(git_descriptor)
                os.close(root_descriptor)
            try:
                _, document, captured, reviews = self.p31_document(root, identity)
            finally:
                identity.close()
            for relative in reviews:
                review_path = root / relative
                review_path.parent.mkdir(parents=True, exist_ok=True)
                review_path.write_bytes(captured[relative])
            handoff = root / MODULE.P31_HANDOFF_REL
            handoff.parent.mkdir(parents=True, exist_ok=True)
            handoff.write_bytes(document.raw)

            accepted = self.run_validator(root, require_p31=True)
            self.assertEqual(accepted.returncode, 0, accepted.stdout + accepted.stderr)
            report = json.loads(accepted.stdout)
            self.assertEqual(report["p31_v3_join"], "BOUND_CURRENT_GENERATION_V3")
            self.assertEqual(report["causal_base_file_count"], 49)
            self.assertEqual(report["causal_optional_join_file_count"], 1)
            self.assertEqual(report["causal_captured_file_count"], 50)
            self.assertNotIn("causal_file_count", report)

            for foreign_head in (
                "0" * len(identity.oid),
                ("1" if identity.oid[0] != "1" else "2") + identity.oid[1:],
            ):
                with self.subTest(foreign_head=foreign_head):
                    foreign = json.loads(json.dumps(document.attestation))
                    foreign["repository"]["commit_oid"] = foreign_head
                    handoff.write_bytes(
                        MODULE.render_p31_v3_markdown(foreign)
                    )
                    rejected = self.run_validator(root, require_p31=True)
                    self.assertNotEqual(rejected.returncode, 0)
                    self.assertNotIn(
                        "STRUCTURAL_BASELINE_NONPROMOTABLE",
                        rejected.stdout,
                    )

            handoff.write_bytes(document.raw)
            (root / ".git").rename(root / ".git.regular")
            (root / ".git").symlink_to(".git.regular", target_is_directory=True)
            symlink_anchor = self.run_validator(root, require_p31=True)
            self.assertNotEqual(symlink_anchor.returncode, 0)
            self.assertNotIn(
                "STRUCTURAL_BASELINE_NONPROMOTABLE",
                symlink_anchor.stdout,
            )
            (root / ".git").unlink()
            (root / ".git.regular").rename(root / ".git")
            shutil.rmtree(root / ".git")
            no_anchor = self.run_validator(root, require_p31=True)
            self.assertNotEqual(no_anchor.returncode, 0)
            self.assertNotIn("STRUCTURAL_BASELINE_NONPROMOTABLE", no_anchor.stdout)

    def test_p31_producer_create_once_and_verify_cli(self) -> None:
        source_root = VALIDATOR.parents[3]
        with tempfile.TemporaryDirectory() as raw_root:
            root, reviews = self.prepare_p31_capture_root(source_root, raw_root)
            command = self.p31_capture_command(root, reviews)
            first = subprocess.run(
                command,
                check=False,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
            )
            self.assertEqual(first.returncode, 0, first.stdout + first.stderr)
            self.assertEqual(
                json.loads(first.stdout)["status"],
                "P31_V3_INSTALLED_CREATE_ONCE",
            )
            target = root / MODULE.P31_HANDOFF_REL
            self.assertTrue(target.is_file())
            self.assertEqual(target.stat().st_nlink, 1)
            self.assertEqual(target.stat().st_mode & 0o777, 0o600)
            verify = subprocess.run(
                [
                    sys.executable,
                    str(root / MODULE.P31_V3_PRODUCER_REL),
                    "--root",
                    str(root),
                    "--verify-p31-v3",
                    "--json",
                ],
                check=False,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
            )
            self.assertEqual(verify.returncode, 0, verify.stdout + verify.stderr)
            self.assertEqual(
                json.loads(verify.stdout)["status"],
                "BOUND_CURRENT_GENERATION_V3",
            )
            before = self.object_inventory(root)
            second = subprocess.run(
                command,
                check=False,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
            )
            self.assert_typed_cli_reject(second, "P31InstallReject")
            self.assertEqual(self.object_inventory(root), before)

    def test_p31_concurrent_producers_have_one_linearization_winner(self) -> None:
        source_root = VALIDATOR.parents[3]
        with tempfile.TemporaryDirectory() as raw_root:
            root, reviews = self.prepare_p31_capture_root(source_root, raw_root)
            command = self.p31_capture_command(root, reviews)
            processes = [
                subprocess.Popen(
                    command,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    text=True,
                )
                for _ in range(2)
            ]
            results = [process.communicate(timeout=20) for process in processes]
            codes = sorted(process.returncode for process in processes)
            self.assertEqual(codes, [0, 1], results)
            loser = processes[0] if processes[0].returncode else processes[1]
            loser_output = results[0] if processes[0] is loser else results[1]
            self.assertEqual(loser_output[0], "")
            self.assertRegex(
                loser_output[1],
                r"^P31InstallReject: P31 v3 (install authority is busy|target already exists)\n$",
            )
            target = root / MODULE.P31_HANDOFF_REL
            self.assertTrue(target.is_file())
            self.assertFalse(tuple(target.parent.glob(f".{target.name}.stage.*")))

    def test_p31_g5_preserves_create_once_predecessors(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            root = Path(raw_root)
            target = root / MODULE.P31_HANDOFF_REL
            target.parent.mkdir(parents=True)
            predecessor_paths = [
                target.with_name(
                    "P31-actor-successor-stable-handoff-v3-"
                    f"g{generation}.md"
                )
                for generation in range(1, 5)
            ]
            for generation, predecessor in enumerate(predecessor_paths, 1):
                predecessor.write_bytes(
                    f"immutable generation {generation}\n".encode("ascii")
                )
                predecessor.chmod(0o600)

            def identity(path: Path) -> tuple[int, int, int, int, int, str]:
                metadata = path.stat(follow_symlinks=False)
                return (
                    metadata.st_dev,
                    metadata.st_ino,
                    stat.S_IMODE(metadata.st_mode),
                    metadata.st_nlink,
                    metadata.st_size,
                    hashlib.sha256(path.read_bytes()).hexdigest(),
                )

            before = {path.name: identity(path) for path in predecessor_paths}
            descriptor = self.root_fd(root)
            try:
                MODULE.install_p31_v3_create_once(
                    descriptor,
                    b"current generation 5\n",
                    lambda: None,
                )
                after_first = {
                    path.name: identity(path) for path in predecessor_paths
                }
                with self.assertRaises(MODULE.P31InstallReject):
                    MODULE.install_p31_v3_create_once(
                        descriptor,
                        b"current generation 5\n",
                        lambda: None,
                    )
                after_second = {
                    path.name: identity(path) for path in predecessor_paths
                }
            finally:
                os.close(descriptor)
            self.assertEqual(after_first, before)
            self.assertEqual(after_second, before)
            self.assertEqual(target.read_bytes(), b"current generation 5\n")
            self.assertEqual(stat.S_IMODE(target.stat().st_mode), 0o600)
            self.assertEqual(target.stat().st_nlink, 1)

    def test_p31_install_rolls_back_only_its_own_inode(self) -> None:
        for case in ("callback-failure", "foreign-replacement", "preexisting"):
            with self.subTest(case=case), tempfile.TemporaryDirectory() as raw_root:
                root = Path(raw_root)
                target = root / MODULE.P31_HANDOFF_REL
                target.parent.mkdir(parents=True)
                if case == "preexisting":
                    target.write_bytes(b"foreign preexisting\n")
                descriptor = self.root_fd(root)
                try:
                    if case == "foreign-replacement":
                        def fail() -> None:
                            target.unlink()
                            target.write_bytes(b"foreign replacement\n")
                            raise MODULE.P31AuthorityReject("injected replay failure")
                    else:
                        def fail() -> None:
                            raise MODULE.P31AuthorityReject("injected replay failure")

                    with self.assertRaises(MODULE.P74Reject):
                        MODULE.install_p31_v3_create_once(
                            descriptor,
                            b"candidate P31 bytes\n",
                            fail,
                        )
                finally:
                    os.close(descriptor)
                if case == "callback-failure":
                    self.assertEqual(target.read_bytes(), b"candidate P31 bytes\n")
                elif case == "foreign-replacement":
                    self.assertEqual(target.read_bytes(), b"foreign replacement\n")
                else:
                    self.assertEqual(target.read_bytes(), b"foreign preexisting\n")
                self.assertFalse(tuple(target.parent.glob(f".{target.name}.stage.*")))

    def test_p31_post_link_same_bytes_inode_substitution_rejects(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            root = Path(raw_root)
            target = root / MODULE.P31_HANDOFF_REL
            target.parent.mkdir(parents=True)
            candidate = b"candidate P31 bytes\n"
            original_link = MODULE.link_p31_anonymous_create_once

            def link_then_substitute(stage_fd, parent_fd, destination):
                original_link(stage_fd, parent_fd, destination)
                target.unlink()
                target.write_bytes(candidate)

            descriptor = self.root_fd(root)
            try:
                with mock.patch.object(
                    MODULE,
                    "link_p31_anonymous_create_once",
                    side_effect=link_then_substitute,
                ), self.assertRaises(MODULE.P31InstallReject):
                    MODULE.install_p31_v3_create_once(
                        descriptor,
                        candidate,
                        lambda: None,
                    )
            finally:
                os.close(descriptor)
            self.assertEqual(target.read_bytes(), candidate)
            self.assertFalse(
                tuple(target.parent.glob(f".{target.name}.stage.*"))
            )

    def test_p31_anonymous_stage_has_no_destructive_path_cleanup(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            root = Path(raw_root)
            target = root / MODULE.P31_HANDOFF_REL
            target.parent.mkdir(parents=True)
            candidate = b"candidate P31 bytes\n"
            def reject_unlink(*args, **kwargs):
                raise AssertionError("P31 must not unlink a pathname")

            descriptor = self.root_fd(root)
            try:
                with mock.patch.object(
                    MODULE.os, "unlink", side_effect=reject_unlink
                ):
                    MODULE.install_p31_v3_create_once(
                        descriptor,
                        candidate,
                        lambda: None,
                    )
            finally:
                os.close(descriptor)
            self.assertEqual(target.read_bytes(), candidate)
            self.assertFalse(tuple(target.parent.glob(f".{target.name}.stage.*")))

    def test_p31_install_profile_rejects_named_stage_predecessor(self) -> None:
        current = json.loads(MODULE.CAUSAL_CONTRACT.read_text())
        MODULE.validate_causal_contract_value(current)
        current["capture"]["install"] = (
            "NONBLOCKING_PARENT_LOCK_STAGE_O_EXCL_LINK_NOREPLACE_"
            "FSYNC_REPLAY_ROLLBACK_OWN_INODE"
        )
        with self.assertRaises(MODULE.CaptureReject):
            MODULE.validate_causal_contract_value(current)

    def test_p31_restrictive_umask_still_publishes_mode_0600(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            root = Path(raw_root)
            target = root / MODULE.P31_HANDOFF_REL
            target.parent.mkdir(parents=True)
            descriptor = self.root_fd(root)
            previous = os.umask(0o777)
            try:
                MODULE.install_p31_v3_create_once(
                    descriptor,
                    b"candidate P31 bytes\n",
                    lambda: None,
                )
            finally:
                os.umask(previous)
                os.close(descriptor)
            self.assertEqual(stat.S_IMODE(target.stat().st_mode), 0o600)
            self.assertEqual(target.read_bytes(), b"candidate P31 bytes\n")

    def test_p31_post_link_open_error_is_typed_and_preserves_target(self) -> None:
        with tempfile.TemporaryDirectory() as raw_root:
            root = Path(raw_root)
            target = root / MODULE.P31_HANDOFF_REL
            target.parent.mkdir(parents=True)
            candidate = b"candidate P31 bytes\n"
            original_link = MODULE.link_p31_anonymous_create_once
            original_open = MODULE.os.open
            linked = False

            def link_then_arm(stage_fd, parent_fd, destination):
                nonlocal linked
                original_link(stage_fd, parent_fd, destination)
                linked = True

            def reject_target_open(path, flags, *args, **kwargs):
                if (
                    linked
                    and path == target.name
                    and flags & os.O_ACCMODE == os.O_RDONLY
                ):
                    raise PermissionError(errno.EACCES, "injected target denial")
                return original_open(path, flags, *args, **kwargs)

            descriptor = self.root_fd(root)
            try:
                with mock.patch.object(
                    MODULE,
                    "link_p31_anonymous_create_once",
                    side_effect=link_then_arm,
                ), mock.patch.object(
                    MODULE.os,
                    "open",
                    side_effect=reject_target_open,
                ), self.assertRaises(MODULE.P31InstallReject):
                    MODULE.install_p31_v3_create_once(
                        descriptor,
                        candidate,
                        lambda: None,
                    )
            finally:
                os.close(descriptor)
            self.assertEqual(target.read_bytes(), candidate)

    def test_p31_retains_inputs_and_git_config_through_install(self) -> None:
        source_root = VALIDATOR.parents[3]
        cases = (
            "source-rename-same-bytes",
            "source-unlink-recreate-same-bytes",
            "source-symlink",
            "review-rename-same-bytes",
            "config-rename-same-bytes",
        )
        original_install = MODULE.install_p31_v3_create_once
        for case in cases:
            with self.subTest(case=case), tempfile.TemporaryDirectory() as raw_root:
                root, reviews = self.prepare_p31_capture_root(
                    source_root,
                    raw_root,
                )
                if case.startswith("source"):
                    target = root / "docs/architecture/actor_runtime_v1.md"
                elif case.startswith("review"):
                    target = root / reviews[0]
                else:
                    target = root / ".git/config"
                original = target.read_bytes()

                def exchange() -> None:
                    backup = target.with_name(target.name + ".retained")
                    if "unlink-recreate" in case:
                        target.unlink()
                        target.write_bytes(original)
                    else:
                        target.rename(backup)
                        if "symlink" in case:
                            target.symlink_to(backup.name)
                        else:
                            target.write_bytes(original)

                def injecting_install(root_fd, raw, post_install_verify):
                    def exchange_then_verify() -> None:
                        exchange()
                        post_install_verify()

                    return original_install(
                        root_fd,
                        raw,
                        exchange_then_verify,
                    )

                try:
                    with mock.patch.object(
                        MODULE,
                        "install_p31_v3_create_once",
                        side_effect=injecting_install,
                    ), self.assertRaises(MODULE.P31AuthorityReject):
                        MODULE.capture_p31_v3(
                            root,
                            review_specs=reviews,
                            unresolved_p0=0,
                            unresolved_p1=0,
                            write_scope_quiet=True,
                        )
                    self.assertTrue((root / MODULE.P31_HANDOFF_REL).is_file())
                finally:
                    MODULE.configure_paths(source_root)

    def test_new_adjudication_sources_have_live_capture_semantics(self) -> None:
        source_root = VALIDATOR.parents[3]
        sources = (
            ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
            "P117-planning-authority-boundary-v1.md",
            ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/"
            "P156-open-contradiction-closure.md",
            ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/"
            "P108-p74-postrepair-independent.md",
            ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/"
            "P160-p157-authority-verifier-independent.md",
        )
        for relative in sources:
            with self.subTest(relative=relative), tempfile.TemporaryDirectory() as raw_root:
                self.assertIn(relative, MODULE.CAUSAL_PATHS)
                root = Path(raw_root)
                target = root / relative
                target.parent.mkdir(parents=True, exist_ok=True)
                raw = (source_root / relative).read_bytes()
                target.write_bytes(raw)
                descriptor = self.root_fd(root)
                first: dict[str, MODULE.CapturedFile] = {}
                second: dict[str, MODULE.CapturedFile] = {}
                try:
                    first = MODULE.capture_set(descriptor, (relative,))
                    target.rename(target.with_name(target.name + ".old"))
                    target.write_bytes(raw)
                    second = MODULE.capture_set(descriptor, (relative,))
                    with self.assertRaises(MODULE.CaptureReject):
                        MODULE.verify_capture_pair(
                            descriptor,
                            (relative,),
                            first,
                            second,
                        )
                finally:
                    MODULE.close_capture(second)
                    MODULE.close_capture(first)
                    os.close(descriptor)

                target.write_bytes(raw + b"P161 changed source\n")
                descriptor = self.root_fd(root)
                try:
                    changed = MODULE.capture_one(descriptor, relative)
                    self.assertNotEqual(changed.sha256, hashlib.sha256(raw).hexdigest())
                    os.close(changed.descriptor)
                    target.unlink()
                    with self.assertRaises(MODULE.CaptureReject):
                        MODULE.capture_one(descriptor, relative)
                    replacement = target.with_name(target.name + ".regular")
                    replacement.write_bytes(raw)
                    target.symlink_to(replacement.name)
                    with self.assertRaises(MODULE.CaptureReject):
                        MODULE.capture_one(descriptor, relative)
                finally:
                    os.close(descriptor)

    def test_changed_p117_source_changes_complete_causal_digest(self) -> None:
        source_root = VALIDATOR.parents[3]
        with tempfile.TemporaryDirectory() as raw_root:
            root = self.copy_causal_root(source_root, raw_root)
            before = self.run_validator(root)
            self.assertEqual(before.returncode, 0, before.stdout + before.stderr)
            p117 = (
                root
                / ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
                "P117-planning-authority-boundary-v1.md"
            )
            p117.write_bytes(p117.read_bytes() + b"P161 causal mutation\n")
            after = self.run_validator(root)
            self.assertEqual(after.returncode, 0, after.stdout + after.stderr)
            before_report = json.loads(before.stdout)
            after_report = json.loads(after.stdout)
            self.assertNotEqual(
                before_report["causal_set_sha256"],
                after_report["causal_set_sha256"],
            )

    def test_all_causal_contract_shapes_reject_typed(self) -> None:
        root = VALIDATOR.parents[3]
        path = root / "docs/contracts/actors/remote-semantic-ir-causal-sources.v5.json"
        contract = json.loads(path.read_text(encoding="utf-8"))
        mutations: list[tuple[str, dict[str, object]]] = []

        for field in sorted(contract):
            missing = json.loads(json.dumps(contract))
            del missing[field]
            mutations.append((f"top-missing-{field}", missing))
            for kind, wrong in (
                ("null", None),
                ("scalar", -1),
                ("array", []),
                ("object", {}),
            ):
                candidate = json.loads(json.dumps(contract))
                candidate[field] = wrong
                mutations.append((f"top-{kind}-{field}", candidate))
        surplus = json.loads(json.dumps(contract))
        surplus["p164_surplus"] = True
        mutations.append(("top-surplus", surplus))

        object_paths = (
            ("path_prefixes",),
            ("optional_join",),
            ("optional_join", "source_set_digest"),
            ("optional_join", "source_manifest_digest"),
            ("optional_join", "shared_api"),
            ("optional_join", "framing"),
            ("optional_join", "limits"),
            ("optional_join", "review_authority"),
            ("optional_join", "outer_authority"),
            ("optional_join", "invalidation"),
            ("optional_join", "attestation_schema"),
            ("optional_join", "head_authentication"),
            (
                "optional_join",
                "head_authentication",
                "executable_binding",
            ),
            ("optional_join", "head_authentication", "metadata_locality"),
            ("optional_join", "head_authentication", "environment"),
            (
                "optional_join",
                "head_authentication",
                "environment",
                "variables",
            ),
            ("optional_join", "head_authentication", "command_config"),
            ("optional_join", "head_authentication", "process_lifecycle"),
            ("capture",),
            ("limits",),
            ("result_count_abi",),
            ("receipt_placement",),
            ("receipt_placement", "decision_path"),
        )

        def nested(candidate: dict[str, object], keys: tuple[str, ...]) -> dict:
            value: object = candidate
            for key in keys:
                self.assertIsInstance(value, dict)
                value = value[key]  # type: ignore[index]
            self.assertIsInstance(value, dict)
            return value  # type: ignore[return-value]

        for object_path in object_paths:
            source = nested(contract, object_path)
            for field in sorted(source):
                missing = json.loads(json.dumps(contract))
                del nested(missing, object_path)[field]
                label = "-".join(object_path + (field,))
                mutations.append((f"nested-missing-{label}", missing))
                for kind, wrong in (
                    ("null", None),
                    ("scalar", -1),
                    ("array", []),
                    ("object", {}),
                ):
                    candidate = json.loads(json.dumps(contract))
                    nested(candidate, object_path)[field] = wrong
                    mutations.append((f"nested-{kind}-{label}", candidate))
            extra = json.loads(json.dumps(contract))
            nested(extra, object_path)["p164_surplus"] = True
            mutations.append((f"nested-surplus-{'-'.join(object_path)}", extra))

        for wrong in (None, 0, [], {}, {"prefix_id": [], "leaf": "x.md"}):
            candidate = json.loads(json.dumps(contract))
            candidate["required_paths"][0] = wrong
            mutations.append((f"required-member-{type(wrong).__name__}", candidate))
        for field in ("prefix_id", "leaf"):
            for mode in ("missing", "surplus", "wrong-type"):
                candidate = json.loads(json.dumps(contract))
                row = candidate["required_paths"][0]
                if mode == "missing":
                    del row[field]
                elif mode == "surplus":
                    row["p164_surplus"] = True
                else:
                    row[field] = []
                mutations.append((f"required-row-{field}-{mode}", candidate))

        for name, candidate in mutations:
            with self.subTest(name=name):
                with self.assertRaises(MODULE.CaptureReject):
                    MODULE.validate_causal_contract_value(candidate)

    def test_v4_rejects_every_v3_native_v2_and_prior_handoff_substitution(self) -> None:
        root = VALIDATOR.parents[3]
        path = root / "docs/contracts/actors/remote-semantic-ir-causal-sources.v5.json"
        contract = json.loads(path.read_text(encoding="utf-8"))
        mutations = []
        for field, value in (
            ("schema", "tetra.actor.remote-semantic-ir-causal-sources.v3"),
            ("schema_version", 3),
            ("decision_id", "P171-P31-V3-SHARED-AUTHORITY"),
            ("digest_domain", r"tetra.p74.structural-causal-set.v4\u0000"),
        ):
            candidate = json.loads(json.dumps(contract))
            candidate[field] = value
            mutations.append((field, candidate))
        serialized = json.dumps(contract)
        for name, old, new in (
            (
                "native-v2",
                "docs/architecture/native_toolchain_capsule_v3.md",
                "docs/architecture/native_toolchain_capsule_v2.md",
            ),
            (
                "self-v3",
                "remote-semantic-ir-causal-sources.v5.json",
                "remote-semantic-ir-causal-sources.v3.json",
            ),
            (
                "handoff-g6",
                "P31-actor-successor-stable-handoff-v3-g8.md",
                "P31-actor-successor-stable-handoff-v3-g6.md",
            ),
        ):
            mutations.append((name, json.loads(serialized.replace(old, new))))
        for name, candidate in mutations:
            with self.subTest(name=name):
                with self.assertRaises(MODULE.CaptureReject):
                    MODULE.validate_causal_contract_value(candidate)

    def test_copied_root_causal_type_failures_have_stable_cli(self) -> None:
        source_root = VALIDATOR.parents[3]
        relative = "docs/contracts/actors/remote-semantic-ir-causal-sources.v5.json"

        def apply_case(contract: dict[str, object], name: str) -> None:
            if name == "required-null":
                contract["required_paths"] = None
            elif name == "domain-scalar":
                contract["digest_domain"] = 1
            elif name == "prefix-array":
                contract["required_paths"][0]["prefix_id"] = []
            elif name == "optional-scalar":
                contract["optional_join"] = 1
            elif name == "head-array":
                contract["optional_join"]["head_authentication"] = []
            elif name == "capture-null":
                contract["capture"] = None
            elif name == "limits-scalar":
                contract["limits"] = 1
            elif name == "count-array":
                contract["result_count_abi"] = []
            elif name == "receipt-array":
                contract["receipt_placement"] = []
            elif name == "top-surplus":
                contract["p164_surplus"] = True
            elif name == "path-row-surplus":
                contract["required_paths"][0]["p164_surplus"] = True
            else:
                raise AssertionError(name)

        cases = (
            "required-null",
            "domain-scalar",
            "prefix-array",
            "optional-scalar",
            "head-array",
            "capture-null",
            "limits-scalar",
            "count-array",
            "receipt-array",
            "top-surplus",
            "path-row-surplus",
        )
        with tempfile.TemporaryDirectory() as raw_root:
            root = self.copy_causal_root(source_root, raw_root)
            path = root / relative
            original = json.loads(path.read_text(encoding="utf-8"))
            for name in cases:
                with self.subTest(name=name):
                    contract = json.loads(json.dumps(original))
                    apply_case(contract, name)
                    path.write_text(
                        json.dumps(contract, indent=2) + "\n",
                        encoding="utf-8",
                    )
                    self.assert_typed_cli_reject(
                        self.run_validator(root),
                        "P31AuthorityReject",
                    )
            path.write_text(json.dumps(original, indent=2) + "\n", encoding="utf-8")

    def test_definition_registries_reject_wrong_types_in_cli(self) -> None:
        source_root = VALIDATOR.parents[3]
        relative = "docs/contracts/actors/remote-semantic-ir-opcodes.v1.json"
        with tempfile.TemporaryDirectory() as raw_root:
            root = self.copy_causal_root(source_root, raw_root)
            path = root / relative
            original = json.loads(path.read_text(encoding="utf-8"))
            for field in (
                "child_rules",
                "result_rules",
                "operand_rules",
                "ownership_rules",
            ):
                for wrong in (None, 1, [], "wrong"):
                    with self.subTest(field=field, wrong=type(wrong).__name__):
                        candidate = json.loads(json.dumps(original))
                        candidate[field] = wrong
                        path.write_text(
                            json.dumps(candidate, indent=2) + "\n",
                            encoding="utf-8",
                        )
                        self.assert_typed_cli_reject(
                            self.run_validator(root),
                            "OpcodeContractReject",
                        )
            path.write_text(json.dumps(original, indent=2) + "\n", encoding="utf-8")

    def test_p161_causal_member_forbids_semantic_self_cycle(self) -> None:
        root = VALIDATOR.parents[3]
        relative = (
            ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
            "P161-p74-current-authority-verifier-v3.md"
        )
        self.assertIn(relative, MODULE.CAUSAL_PATHS)
        raw = (root / relative).read_bytes()
        decision_digest = hashlib.sha256(raw).hexdigest().encode("ascii")
        self.assertNotIn(decision_digest, raw)
        self.assertIn(
            b"aggregate_receipt_rule="
            b"NEVER_EMBED_AGGREGATE_OR_SELF_DIGEST_IN_CAUSAL_MEMBER",
            raw,
        )
        contract = json.loads(
            (
                root
                / "docs/contracts/actors/remote-semantic-ir-causal-sources.v5.json"
            ).read_text(encoding="utf-8")
        )
        placement = contract["receipt_placement"]
        self.assertEqual(placement, MODULE.RECEIPT_PLACEMENT_CONTRACT)
        self.assertEqual(
            placement["aggregate_digest_owner"],
            "OUTER_AUTHORITY_ONLY",
        )

        with tempfile.TemporaryDirectory() as raw_root:
            copied = self.copy_causal_root(root, raw_root)
            decision = copied / relative
            original = decision.read_bytes()
            for field in MODULE.FORBIDDEN_RECEIPT_FIELDS:
                with self.subTest(field=field):
                    inserted = (
                        b'{\n  "'
                        + field.encode()
                        + b'": "'
                        + b"a" * 64
                        + b'",\n  "schema":'
                    )
                    decision.write_bytes(
                        original.replace(b'{\n  "schema":', inserted, 1)
                    )
                    self.assert_typed_cli_reject(
                        self.run_validator(copied),
                        "CaptureReject",
                    )
            decision.write_bytes(original)

    def test_full_copied_root_rejects_p108_attacks(self) -> None:
        source_root = VALIDATOR.parents[3]

        formal = "docs/contracts/actors/remote-semantic-ir-validator-programs.v1.json"
        schema = (
            "docs/contracts/actors/"
            "remote-semantic-ir-validator-programs.v1.schema.json"
        )
        opcode = "docs/contracts/actors/remote-semantic-ir-opcodes.v1.json"

        def hostile_ownership_type(root: Path) -> None:
            path = root / opcode
            value = json.loads(path.read_text(encoding="utf-8"))
            value["opcodes"][2]["ownership"] = [{}]
            path.write_text(
                json.dumps(value, indent=2, ensure_ascii=False) + "\n",
                encoding="utf-8",
            )

        cases = {
            "schema-max-items": lambda root: (root / schema).write_bytes(
                (root / schema)
                .read_bytes()
                .replace(b'"maxItems": 37', b'"maxItems": 36', 1)
            ),
            "opcode-unknown-effect": lambda root: (root / opcode).write_bytes(
                (root / opcode)
                .read_bytes()
                .replace(
                    b'"effect_rule": "EXACT_FLOOR_CHILD_CONTRACT_UNION"',
                    b'"effect_rule": "P108_UNKNOWN_EFFECT"',
                    1,
                )
            ),
            "opcode-duplicate-key": lambda root: (root / opcode).write_bytes(
                (root / opcode)
                .read_bytes()
                .replace(
                    b'{\n  "schema":',
                    b'{\n  "schema": "duplicate",\n  "schema":',
                    1,
                )
            ),
            "opcode-crlf": lambda root: (root / opcode).write_bytes(
                (root / opcode).read_bytes().replace(b"\n", b"\r\n")
            ),
            "opcode-missing-lf": lambda root: (root / opcode).write_bytes(
                (root / opcode).read_bytes()[:-1]
            ),
            "opcode-hostile-ownership-type": hostile_ownership_type,
            "missing-causal-source": lambda root: (
                root / "docs/architecture/actor_distribution_v1.md"
            ).unlink(),
            "missing-p117-source": lambda root: (
                root
                / ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
                "P117-planning-authority-boundary-v1.md"
            ).unlink(),
            "formal-symlink": lambda root: self._replace_with_symlink(
                root,
                formal,
            ),
            "p108-review-symlink": lambda root: self._replace_with_symlink(
                root,
                ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/"
                "P108-p74-postrepair-independent.md",
            ),
        }
        for name, mutate in cases.items():
            with self.subTest(name=name), tempfile.TemporaryDirectory() as raw_root:
                root = self.copy_causal_root(source_root, raw_root)
                mutate(root)
                result = self.run_validator(root)
                self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertNotIn("STRUCTURAL_BASELINE_NONPROMOTABLE", result.stdout)
                self.assertNotIn("Traceback", result.stderr)
                self.assertNotIn("TypeError", result.stderr)

    @staticmethod
    def _replace_with_symlink(root: Path, relative: str) -> None:
        target = root / relative
        replacement = target.with_name(target.name + ".regular")
        target.rename(replacement)
        target.symlink_to(replacement.name)


if __name__ == "__main__":
    unittest.main()
