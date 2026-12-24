import json
import shutil
import subprocess
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
WORKFLOWS = ROOT / ".github" / "workflows"


@unittest.skipUnless(shutil.which("yq"), "yq is required to parse workflow YAML")
class WorkflowContractTests(unittest.TestCase):
    @staticmethod
    def workflow(name):
        result = subprocess.run(
            ["yq", "-o=json", ".", str(WORKFLOWS / name)],
            check=True,
            capture_output=True,
            text=True,
        )
        return json.loads(result.stdout)

    def test_deep_memory_triggers_and_cancellation(self):
        workflow = self.workflow("deep-memory.yml")
        events = workflow["on"]
        self.assertEqual(set(events), {"push", "schedule", "workflow_dispatch"})
        self.assertEqual(events["push"]["branches"], ["main"])
        self.assertEqual(
            set(events["push"]["paths"]),
            {
                "compiler/runtime/buildruntime/memrt/**",
                "compiler/ir/lower/**",
                "compiler/ir/allocplan/**",
                "compiler/ir/plir/**",
                "compiler/codegen/backend/**",
                "compiler/link/linker/**",
                "compiler/tests/testkit/**",
                "compiler/tests/memory/**",
            },
        )
        self.assertEqual(events["schedule"], [{"cron": "17 3 * * 1"}])
        self.assertTrue(workflow["concurrency"]["cancel-in-progress"])

    def test_deep_memory_checkout_and_commands(self):
        workflow = self.workflow("deep-memory.yml")
        self.assertEqual(set(workflow["jobs"]), {"deep-memory"})
        job = workflow["jobs"]["deep-memory"]
        self.assertEqual(job["runs-on"], "ubuntu-24.04")
        checkout, setup, defaults, memory, report = job["steps"]
        self.assertEqual(
            checkout["with"]["sparse-checkout"].splitlines(),
            ["/*", "!/docs/contracts/release/", "!/tools/roadmapexec/"],
        )
        self.assertFalse(checkout["with"]["sparse-checkout-cone-mode"])
        self.assertEqual(setup["with"]["go-version"], "1.26.5")
        for step in (defaults, memory):
            self.assertIn("export TETRA_MEMORY_SOAK_TIER=full", step["run"])
            self.assertNotIn("TETRA_MEMORY_SOAK_FULL", step["run"])
            self.assertIn("./compiler/tests/memory", step["run"])
        self.assertIn("-run '^TestGitHubDeepMemoryDefaults$'", defaults["run"])
        self.assertIn("-count=1 -timeout=5h", memory["run"])
        self.assertIn("steps.defaults.outcome == 'failure'", report["if"])
        self.assertIn("steps.memory.outcome == 'failure'", report["if"])
        self.assertIn("report_test_failure.py", report["run"])

    def test_non_release_workflows_are_manual_only(self):
        names = (
            "actor-claims-regression.yml",
            "full-platform-ui-runtime.yml",
            "json-toon-assurance.yml",
            "v1-trust-bootstrap-ci.yml",
        )
        for name in names:
            with self.subTest(workflow=name):
                self.assertEqual(set(self.workflow(name)["on"]), {"workflow_dispatch"})

    def test_ci_runs_fast_jobs_on_changes_and_full_packages_nightly(self):
        workflow = self.workflow("ci.yml")
        self.assertEqual(
            set(workflow["on"]), {"push", "pull_request", "schedule", "workflow_dispatch"}
        )
        self.assertEqual(workflow["on"]["schedule"], [{"cron": "23 2 * * *"}])
        fast = {"fast-smoke-linux": 5, "fast-go-linux": 15}
        for name, job in workflow["jobs"].items():
            with self.subTest(job=name):
                if name in fast:
                    self.assertEqual(
                        job["if"],
                        "github.event_name == 'push' || github.event_name == 'pull_request'",
                    )
                    self.assertEqual(job["timeout-minutes"], fast[name])
                elif name == "desktop-build":
                    self.assertEqual(job["if"], "github.event_name != 'schedule'")
                elif name == "desktop-native":
                    self.assertEqual(job["needs"], "desktop-build")
                    self.assertNotIn("if", job)
                elif name == "nightly-full-linux":
                    self.assertEqual(job["if"], "github.event_name == 'schedule'")
                    step = next(s for s in job["steps"] if s.get("name") == "Run full package tests")
                    self.assertEqual(step["env"]["TETRA_MEMORY_SOAK_TIER"], "full")
                    self.assertEqual(step["env"]["TETRA_EXHAUSTIVE_SECCOMP_ORACLE"], "1")
                    self.assertEqual(
                        set(job["strategy"]["matrix"]["package"]),
                        {
                            "./compiler/tests/memory",
                            "./compiler/tests/semantics",
                            "./compiler/driver",
                            "./cli/...",
                            "./tools/scriptstest/release_v10",
                        },
                    )
                else:
                    self.assertEqual(job["if"], "github.event_name == 'workflow_dispatch'")


if __name__ == "__main__":
    unittest.main()
