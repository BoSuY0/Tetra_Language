import hashlib
import importlib.util
import json
import os
import pathlib
import queue
import shutil
import subprocess
import tempfile
import threading
import unittest


HERE = pathlib.Path(__file__).resolve().parent
SPEC = importlib.util.spec_from_file_location(
    "runtime_trust_status", HERE / "runtime_trust_status.py")
TRUST = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(TRUST)


def fixture(root):
    root = pathlib.Path(root)
    (root / "docs/contracts/runtime").mkdir(parents=True)
    (root / "input.txt").write_bytes(b"original")
    manifest = {"inputs": [{"path": "input.txt", "class": "Existing",
                            "sha256": "sha256:" + hashlib.sha256(b"original").hexdigest()}]}
    (root / "docs/contracts/runtime/runtime-object-trust-manifest.v1.json").write_text(
        json.dumps(manifest), encoding="utf-8")


class TrustStatusTests(unittest.TestCase):
    def test_fresh_stale_and_unknown(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            self.assertEqual(TRUST.check(root), "unknown")
            fixture(root)
            self.assertEqual(TRUST.check(root), "fresh")
            (root / "input.txt").write_bytes(b"changed")
            self.assertEqual(TRUST.check(root), "stale")
            (root / "input.txt").unlink()
            self.assertEqual(TRUST.check(root), "stale")

    def test_invalid_input_paths_are_stale(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            fixture(root)
            manifest = root / "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"
            data = json.loads(manifest.read_text())
            data["inputs"][0]["path"] = "../outside"
            manifest.write_text(json.dumps(data))
            self.assertEqual(TRUST.check(root), "stale")


class HeavyLedgerTests(unittest.TestCase):
    def test_memory_wait_and_stale_start_are_recorded_without_changing_exit(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            fixture(root)
            (root / "input.txt").write_bytes(b"changed")
            helper = root / "tools/internal/verify/admission/runtime_trust_status.py"
            helper.parent.mkdir(parents=True)
            shutil.copyfile(HERE / "runtime_trust_status.py", helper)
            locks = root / "locks"
            locks.mkdir()
            source = (HERE / "legacy-heavy.sh").read_text()
            source = source.replace(
                "D=/home/tetra/Desktop/Projects/Tetra_Language/.cache/memory-w3-20261011/locks",
                "D=" + str(locks))
            source = source.replace("repo=/home/tetra/Desktop/Projects/Tetra_Language",
                                    "repo=" + str(root))
            heavy = root / "heavy"
            heavy.write_text(source)
            heavy.chmod(0o755)
            fake_bin = root / "bin"
            fake_bin.mkdir()
            memory = root / "memory"
            memory.write_text("0\n")
            ready, resume = root / "ready", root / "resume"
            os.mkfifo(ready)
            os.mkfifo(resume)
            (fake_bin / "awk").write_text('#!/bin/sh\n/bin/cat "$FAKE_MEMORY"\n')
            (fake_bin / "sleep").write_text(
                '#!/bin/sh\nprintf "ready\\n" > "$FAKE_READY"\nread -r x < "$FAKE_RESUME"\n')
            for path in (fake_bin / "awk", fake_bin / "sleep"):
                path.chmod(0o755)
            env = dict(os.environ, PATH=str(fake_bin) + ":" + os.environ["PATH"],
                       FAKE_MEMORY=str(memory), FAKE_READY=str(ready), FAKE_RESUME=str(resume),
                       HEAVY_REQUIRES_TRUST="1", W3_SESSION="isolated-test")
            process = subprocess.Popen([str(heavy), "/bin/sh", "-c", "exit 7"], env=env,
                                       stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                       start_new_session=True)
            signal = queue.Queue()
            threading.Thread(target=lambda: signal.put(ready.read_text()), daemon=True).start()
            try:
                self.assertEqual(signal.get(timeout=10), "ready\n")
                memory.write_text("9000000\n")
                resume.write_text("go\n")
                _, stderr = process.communicate(timeout=10)
                self.assertEqual(process.returncode, 7, stderr.decode())
                events = [json.loads(line) for line in
                          (locks / "heavy.events.jsonl").read_text().splitlines()]
                self.assertEqual([event["event"] for event in events],
                                 ["enqueue", "wait", "start", "end"])
                self.assertEqual(events[1]["blocked_resource"], "memory")
                self.assertEqual(events[2]["v1_input_status"], "stale")
                self.assertTrue(events[2]["doomed_stale_trust"])
                self.assertFalse(events[2]["memory_below_threshold"])
                self.assertEqual(events[3]["exit_code"], 7)
            finally:
                if process.poll() is None:
                    os.killpg(process.pid, 9)
                    process.wait()


if __name__ == "__main__":
    unittest.main(verbosity=2)
