import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from report_test_failure import read_results, render


class ReportFailureTests(unittest.TestCase):
    def test_test2json_results(self):
        cases = [
            (
                "failed subtest and parent",
                [
                    {"Action": "run", "Package": "memory", "Test": "TestA"},
                    {"Action": "run", "Package": "memory", "Test": "TestA/row"},
                    {"Action": "fail", "Package": "memory", "Test": "TestA/row"},
                    {"Action": "fail", "Package": "memory", "Test": "TestA"},
                    {"Action": "fail", "Package": "memory"},
                ],
                {("memory", "TestA"), ("memory", "TestA/row")},
                set(),
            ),
            (
                "incomplete test",
                [
                    {"Action": "run", "Package": "memory", "Test": "TestA"},
                    {"Action": "run", "Package": "memory", "Test": "TestB"},
                    {"Action": "pass", "Package": "memory", "Test": "TestA"},
                ],
                set(),
                {("memory", "TestB")},
            ),
            ("package build failure", [{"Action": "fail", "Package": "memory"}], set(), set()),
            (
                "skipped test",
                [{"Action": "skip", "Package": "memory", "Test": "TestA"}],
                set(),
                set(),
            ),
        ]
        with tempfile.TemporaryDirectory() as temp:
            path = Path(temp) / "events.jsonl"
            for name, events, failures, running in cases:
                with self.subTest(name=name):
                    path.write_text("not json\n" + "\n".join(map(json.dumps, events)))
                    self.assertEqual(read_results(path), (failures, running))
            self.assertEqual(read_results(path.with_name("missing")), (set(), set()))

    def test_report_names_commit_and_failed_test(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            log, summary = root / "events.jsonl", root / "summary.md"
            log.write_text(
                json.dumps({"Action": "fail", "Package": "memory", "Test": "TestLeak/row"})
            )
            result = subprocess.run(
                [sys.executable, str(Path(__file__).with_name("report_test_failure.py")),
                 "--commit", "abc123", "--log", str(log), "--summary", str(summary)],
                check=True,
                capture_output=True,
                text=True,
            )
            self.assertEqual(result.stdout, summary.read_text())
            self.assertIn("abc123", result.stdout)
            self.assertIn("memory :: TestLeak/row", result.stdout)

    def test_report_does_not_call_an_incomplete_test_a_failure(self):
        report = render("abc123", set(), {("memory", "TestPending")})
        self.assertIn("No individual test failure was recorded", report)
        self.assertIn("Tests still running when the log ended", report)
        self.assertIn("memory :: TestPending", report)


if __name__ == "__main__":
    unittest.main()
