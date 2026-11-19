import json
import os
from pathlib import Path
import stat
import tempfile
import unittest

from scripts.ci.authority_lock_seed import LOCK, MANIFEST, seed_authority_lock


class AuthorityLockSeedTest(unittest.TestCase):
    def setUp(self):
        self.work = tempfile.TemporaryDirectory()
        self.addCleanup(self.work.cleanup)
        self.root = Path(self.work.name)
        self.path = self.root / LOCK
        self.path.parent.mkdir(parents=True)
        raw = (Path(__file__).resolve().parents[2] / MANIFEST).read_bytes()
        self.contents = next(
            seed["contents"].encode("utf-8") for seed in json.loads(raw)["seeds"]
            if seed["path"] == LOCK
        )
        manifest = self.root / MANIFEST
        manifest.parent.mkdir(parents=True)
        manifest.write_bytes(raw)

    def test_install_and_preserve_declared_seed(self):
        seed_authority_lock(self.root)
        self.assertEqual(self.path.read_bytes(), self.contents)
        before = self.path.stat()
        self.assertEqual(stat.S_IMODE(before.st_mode), 0o600)
        seed_authority_lock(self.root)
        after = self.path.stat()
        self.assertEqual((before.st_ino, before.st_mtime_ns), (after.st_ino, after.st_mtime_ns))

    def test_wrong_contents_are_never_replaced(self):
        self.path.write_bytes(b"other contents")
        with self.assertRaises(ValueError):
            seed_authority_lock(self.root)
        self.assertEqual(self.path.read_bytes(), b"other contents")

    def test_leaf_and_ancestor_symlinks_are_refused(self):
        target = self.root / "outside"
        target.mkdir()
        outside_lock = target / self.path.name
        outside_lock.write_bytes(self.contents)
        self.path.symlink_to(outside_lock)
        with self.assertRaises(OSError):
            seed_authority_lock(self.root)
        self.path.unlink()
        self.path.parent.rmdir()
        self.path.parent.symlink_to(target, target_is_directory=True)
        with self.assertRaises(OSError):
            seed_authority_lock(self.root)
        self.assertEqual(outside_lock.read_bytes(), self.contents)

    def test_hardlinks_are_refused(self):
        outside_lock = self.root / "outside"
        outside_lock.write_bytes(self.contents)
        os.link(outside_lock, self.path)
        with self.assertRaises(ValueError):
            seed_authority_lock(self.root)
