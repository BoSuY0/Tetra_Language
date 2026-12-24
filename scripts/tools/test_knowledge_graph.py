from __future__ import annotations

import hashlib
import json
import os
import subprocess
import sys
import tempfile
import unittest
from contextlib import redirect_stdout
from io import BytesIO, StringIO
from pathlib import Path
from types import SimpleNamespace
from unittest import mock

from scripts.tools import knowledge_graph
from scripts.tools.knowledge_graph import (
    CodeGraphState,
    GraphSourceState,
    GraphifyState,
    analyse_detection,
    collect_graphify_state,
    load_manifest,
    refresh,
)
from tools.knowledge_graph import verify_baseline


def md5(value: bytes) -> str:
    return hashlib.md5(value, usedforsecurity=False).hexdigest()


def write_repository_link_fixture(
    root: Path,
    *,
    target_count: int = 1,
) -> Path:
    manifest = root / knowledge_graph.REPOSITORY_LINK_MANIFEST
    source = root / "docs/spec/policy.md"
    target = root / "compiler/main.t4"
    manifest.parent.mkdir(parents=True)
    source.parent.mkdir(parents=True)
    target.parent.mkdir(parents=True)
    source.write_text("# Policy\n", encoding="utf-8")
    target.write_text("package compiler\n", encoding="utf-8")
    manifest.write_text(
        json.dumps(
            {
                "schema": "tetra.knowledge-graph-links.v1",
                "links": [
                    {
                        "source": {"path": "docs/spec/policy.md"},
                        "target": {
                            "path": "compiler/main.t4",
                            "symbol": "Build()",
                        },
                        "relation": "implemented_by",
                        "rationale": "The compiler implements the policy.",
                    }
                ],
            }
        ),
        encoding="utf-8",
    )
    graph_dir = root / "graphify-out"
    graph_dir.mkdir()
    nodes = [
        {
            "id": "docs_spec_policy",
            "label": "policy.md",
            "source_file": "docs/spec/policy.md",
            "source_location": "L1",
        },
        {
            "id": "docs_spec_policy_heading",
            "label": "Policy",
            "source_file": "docs/spec/policy.md",
            "source_location": "L1",
        },
    ]
    nodes.extend(
        {
            "id": f"compiler_main_build_{index}",
            "label": "Build()",
            "source_file": "compiler/main.t4",
            "source_location": f"L{index + 1}",
        }
        for index in range(target_count)
    )
    graph = graph_dir / "graph.json"
    graph.write_text(
        json.dumps(
            {
                "hyperedges": [],
                "input_tokens": 1,
                "output_tokens": 2,
                "nodes": nodes,
                "links": [
                    {
                        "source": "keep",
                        "target": "keep",
                        "relation": "calls",
                    },
                    {
                        "source": "stale",
                        "target": "stale",
                        "relation": "implemented_by",
                        "_origin": knowledge_graph.REPOSITORY_LINK_ORIGIN,
                    },
                ],
                "directed": True,
            }
        ),
        encoding="utf-8",
    )
    return graph


def graphify_state(**overrides) -> GraphifyState:
    values = {
        "index_present": True,
        "graph_bytes": 1,
        "graph_limit_exceeded": False,
        "local_stale": (),
        "semantic_stale": (),
        "semantic_uncovered": (),
        "deleted": (),
        "renamed": (),
        "stale_graph_sources": (),
        "excluded": (),
        "ignored": (),
        "pruned_noise_dirs": (),
        "uncovered": (),
        "walk_errors": (),
        "index_errors": (),
    }
    values.update(overrides)
    return GraphifyState(**values)


class KnowledgeGraphStateTest(unittest.TestCase):
    def test_compiler_change_requires_a_new_symbol_batch(self) -> None:
        with tempfile.TemporaryDirectory() as directory, mock.patch.dict(
            os.environ, GRAPHIFY_TETRA_BIN=""
        ), mock.patch.object(knowledge_graph, "load_manifest", return_value={Path("a.t4"): {}}):
            root = Path(directory)
            compiler = root / "tetra"
            compiler.write_bytes(b"first")
            compiler.chmod(0o700)
            binding = knowledge_graph._compiler_binding(root)
            self.assertEqual(binding["sha256"], hashlib.sha256(b"first").hexdigest())
            receipt = root / "graphify-out" / knowledge_graph.CHECK_RECEIPT_NAME
            receipt.parent.mkdir()
            receipt.write_text(json.dumps({
                "schemaVersion": knowledge_graph.CHECK_RECEIPT_SCHEMA,
                "tetraCompiler": binding,
            }))
            self.assertFalse(knowledge_graph._needs_id_migration(root))
            compiler.write_bytes(b"second")
            self.assertTrue(knowledge_graph._needs_id_migration(root))
            os.environ["GRAPHIFY_TETRA_BIN"] = "custom-compiler --flag"
            self.assertEqual(knowledge_graph._tetra_command(root), "custom-compiler --flag")

    def test_compiler_references_keep_case_and_parallel_sites(self) -> None:
        names = ("TOTAL", "FIELDS", "PENDING", "LANES", "RESOLVED", "TABLE")
        symbols = [
            knowledge_graph._tetra_id("tetra", "a.t4::global::" + name)
            for upper in names for name in (upper, upper.lower())
        ]
        self.assertEqual(len(set(symbols)), 12)
        batch = {
            "nodes": [{"id": key, "language": "tetra"} for key in symbols],
            "edges": [
                {"source": symbols[0], "target": symbols[1], "source_location": location}
                for location in ("L1", "L2")
            ],
        }
        graph = {"nodes": batch["nodes"][:1], "links": batch["edges"][:1]}
        knowledge_graph._pack_graph(graph, batch)
        self.assertEqual([node["id"] for node in graph["nodes"]], symbols)
        self.assertEqual(graph["links"], batch["edges"])

    def test_compact_references_agree_across_patches(self) -> None:
        key = "long_module_" * 10
        graph = {"nodes": [{"id": key}], "links": []}
        patch = {
            "nodes": [{"id": "caller"}],
            "links": [{"source": "caller", "target": key, "weight": 0.5}],
            "hyperedges": [{"members": [key]}],
        }
        knowledge_graph._pack_graph(graph, {})
        knowledge_graph._pack_graph(patch, {})
        short = graph["nodes"][0]["id"]
        self.assertLess(len(short), len(key))
        self.assertEqual(short, patch["links"][0]["target"])
        self.assertEqual([short], patch["hyperedges"][0]["members"])
        self.assertEqual(0.5, patch["links"][0]["weight"])

    def test_hex_references_from_earlier_graphs_keep_their_target(self) -> None:
        key = "long_module_" * 10
        old = "g_" + hashlib.blake2b(key.encode(), digest_size=10).hexdigest()
        graph = {"nodes": [{"id": key}], "links": [{"source": old, "target": old}]}
        knowledge_graph._pack_graph(graph, {})
        short = graph["nodes"][0]["id"]
        self.assertLess(len(short), len(old))
        self.assertEqual({"source": short, "target": short}, graph["links"][0])

    def test_only_a_whole_import_drops_links_without_nodes(self) -> None:
        payload = {
            "nodes": [{"id": "a"}, {"id": "b"}],
            "links": [{"source": "a", "target": "b"}, {"source": "a", "target": "go_pkg_fmt"}],
        }
        for whole, kept in ((True, ["b"]), (False, ["b", "go_pkg_fmt"])):
            with self.subTest(whole=whole), tempfile.TemporaryDirectory() as directory:
                graph = Path(directory) / "graphify-out/graph.json"
                graph.parent.mkdir()
                graph.write_text(json.dumps(payload))
                knowledge_graph._pack_import(Path(directory), {}, whole=whole)
                links = json.loads(graph.read_text())["links"]
                self.assertEqual(kept, [edge["target"] for edge in links])

    def test_separates_freshness_renames_and_coverage(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "graphify-out").mkdir()
            (root / "graphify-out/graph.json").write_text("{}", encoding="utf-8")
            (root / "old.t4").write_text("func old() -> Int:\n    return 0\n", encoding="utf-8")
            old_hash = md5(b"func old() -> Int:\n    return 0\n")
            (root / "old.t4").rename(root / "new.t4")
            (root / "guide.md").write_text("# Changed\n", encoding="utf-8")
            (root / "new.md").write_text("# New\n", encoding="utf-8")
            legacy = root / "legacy.md"
            legacy.write_text("# Legacy\n", encoding="utf-8")
            (root / "notes.bin").write_bytes(b"uncovered")
            (root / "graphify-out/manifest.json").write_text(
                json.dumps(
                    {
                        "old.t4": {
                            "mtime": 1,
                            "ast_hash": old_hash,
                            "semantic_hash": "",
                        },
                        "guide.md": {
                            "mtime": 1,
                            "ast_hash": md5(b"# Old\n"),
                            "semantic_hash": "",
                        },
                        "legacy.md": {
                            "mtime": legacy.stat().st_mtime,
                            "ast_hash": md5(b"# Legacy\n"),
                            "semantic_hash": "",
                        },
                    }
                ),
                encoding="utf-8",
            )
            detection = {
                "files": {
                    "code": [str(root / "new.t4")],
                    "document": [
                        str(root / "guide.md"),
                        str(root / "new.md"),
                        str(legacy),
                    ],
                },
                "unclassified": [str(root / "notes.bin")],
                "skipped_sensitive": [],
                "ignored": [str(root / "ignored") + "/"],
                "pruned_noise_dirs": [str(root / "vendor") + "/"],
                "walk_errors": [],
            }
            graph_sources = GraphSourceState(
                frozenset({"guide.md", "removed.md"}),
                frozenset({"guide.md"}),
            )

            state = analyse_detection(
                root,
                detection,
                load_manifest(root),
                graph_sources,
            )

            self.assertEqual(("new.t4",), state.local_stale)
            self.assertEqual(("guide.md", "new.md"), state.semantic_stale)
            self.assertEqual(("legacy.md",), state.semantic_uncovered)
            self.assertEqual(("old.t4",), state.deleted)
            self.assertEqual(("old.t4 -> new.t4",), state.renamed)
            self.assertEqual(("removed.md",), state.stale_graph_sources)
            self.assertEqual(("notes.bin",), state.uncovered)
            self.assertEqual(("ignored",), state.ignored)
            self.assertEqual(("vendor",), state.pruned_noise_dirs)
            self.assertTrue(state.stale)

    def test_missing_semantic_hash_without_semantic_nodes_is_coverage_only(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "graphify-out").mkdir()
            (root / "graphify-out/graph.json").write_text("{}", encoding="utf-8")
            source = root / "guide.md"
            source.write_text("# Guide\n", encoding="utf-8")
            digest = md5(b"# Guide\n")
            (root / "graphify-out/manifest.json").write_text(
                json.dumps(
                    {
                        "guide.md": {
                            "mtime": source.stat().st_mtime,
                            "ast_hash": digest,
                            "semantic_hash": "",
                        }
                    }
                ),
                encoding="utf-8",
            )

            state = analyse_detection(
                root,
                {"files": {"document": [str(source)]}},
                load_manifest(root),
            )

            self.assertFalse(state.stale)
            self.assertEqual(("guide.md",), state.semantic_uncovered)

    def test_unchanged_mtime_uses_manifest_fast_path_without_hashing(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "graphify-out").mkdir()
            (root / "graphify-out/graph.json").write_text("{}", encoding="utf-8")
            source = root / "main.t4"
            source.write_text("package main\n", encoding="utf-8")
            (root / "graphify-out/manifest.json").write_text(
                json.dumps(
                    {
                        "main.t4": {
                            "mtime": source.stat().st_mtime,
                            "ast_hash": "manifest-hash",
                            "semantic_hash": "",
                        }
                    }
                ),
                encoding="utf-8",
            )

            with mock.patch(
                "scripts.tools.knowledge_graph._md5",
                side_effect=AssertionError("unchanged file was hashed"),
            ):
                state = analyse_detection(
                    root,
                    {"files": {"code": [str(source)]}},
                    load_manifest(root),
                )

            self.assertFalse(state.stale)

    def test_forced_hash_detects_changed_content_with_preserved_mtime(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "graphify-out").mkdir()
            (root / "graphify-out/graph.json").write_text("{}", encoding="utf-8")
            source = root / "main.t4"
            source.write_text("package changed\n", encoding="utf-8")
            (root / "graphify-out/manifest.json").write_text(
                json.dumps(
                    {
                        "main.t4": {
                            "mtime": source.stat().st_mtime,
                            "ast_hash": md5(b"func old() -> Int:\n    return 0\n"),
                            "semantic_hash": "",
                        }
                    }
                ),
                encoding="utf-8",
            )

            state = analyse_detection(
                root,
                {"files": {"code": [str(source)]}},
                load_manifest(root),
                force_hash_paths=frozenset({source}),
            )

            self.assertEqual(("main.t4",), state.local_stale)

    def test_classified_video_is_a_nonblocking_coverage_gap(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "graphify-out").mkdir()
            (root / "graphify-out/graph.json").write_text("{}", encoding="utf-8")
            source = root / "demo.mp4"
            source.write_bytes(b"video")
            manifest = {
                source: {
                    "mtime": source.stat().st_mtime,
                    "ast_hash": "",
                    "semantic_hash": "",
                }
            }

            state = analyse_detection(
                root,
                {"files": {"video": [str(source)]}},
                manifest,
            )

            self.assertFalse(state.stale)
            self.assertEqual(("demo.mp4",), state.uncovered)

    def test_changed_code_with_semantic_layer_marks_that_layer_stale(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "graphify-out").mkdir()
            (root / "graphify-out/graph.json").write_text("{}", encoding="utf-8")
            source = root / "main.t4"
            source.write_text("package changed\n", encoding="utf-8")
            (root / "graphify-out/manifest.json").write_text(
                json.dumps(
                    {
                        "main.t4": {
                            "mtime": 1,
                            "ast_hash": md5(b"func old() -> Int:\n    return 0\n"),
                            "semantic_hash": md5(b"func old() -> Int:\n    return 0\n"),
                        }
                    }
                ),
                encoding="utf-8",
            )

            state = analyse_detection(
                root,
                {"files": {"code": [str(source)]}},
                load_manifest(root),
                GraphSourceState(
                    frozenset({"main.t4"}),
                    frozenset({"main.t4"}),
                ),
            )

            self.assertEqual(("main.t4",), state.local_stale)
            self.assertEqual(("main.t4",), state.semantic_stale)
            self.assertEqual((), state.semantic_uncovered)

    def test_coverage_gap_does_not_make_fresh_index_stale(self) -> None:
        state = graphify_state(
            semantic_uncovered=("guide.md",),
            excluded=("ignored.t4",),
            ignored=("build",),
            pruned_noise_dirs=("vendor",),
            uncovered=("artifact.bin",),
        )

        self.assertFalse(state.stale)
        self.assertFalse(state.local_refresh_required)

    def test_json_report_is_bounded_unless_full_details_are_requested(self) -> None:
        state = graphify_state(semantic_uncovered=tuple(f"doc-{index}.md" for index in range(20)))
        codegraph = CodeGraphState(True, False, "fresh")
        bounded_output = StringIO()
        with redirect_stdout(bounded_output):
            knowledge_graph.print_report(state, codegraph, True)
        bounded = json.loads(bounded_output.getvalue())
        self.assertEqual(20, bounded["graphify"]["semantic_uncovered"]["count"])
        self.assertEqual(
            knowledge_graph.MAX_DISPLAY_PATHS,
            len(bounded["graphify"]["semantic_uncovered"]["sample"]),
        )
        self.assertEqual(
            {"available": True, "stale": False, "detail": "fresh"},
            bounded["codegraph"],
        )

        full_output = StringIO()
        with redirect_stdout(full_output):
            knowledge_graph.print_report(
                state,
                codegraph,
                True,
                full_details=True,
            )
        full = json.loads(full_output.getvalue())
        self.assertEqual(20, len(full["graphify"]["semantic_uncovered"]))

    def test_hard_graph_size_limit_blocks_freshness(self) -> None:
        state = graphify_state(
            graph_bytes=129 * 1024 * 1024,
            graph_limit_exceeded=True,
        )

        self.assertTrue(state.stale)

    def test_git_detection_honours_git_and_graphify_ignores_without_writes(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            subprocess.run(("git", "init", "-q"), cwd=root, check=True)
            subprocess.run(
                ("git", "config", "user.email", "tests@tetra.invalid"),
                cwd=root,
                check=True,
            )
            subprocess.run(
                ("git", "config", "user.name", "Tetra tests"),
                cwd=root,
                check=True,
            )
            (root / ".gitignore").write_text("ignored.py\n", encoding="utf-8")
            (root / ".graphifyignore").write_text("hidden.md\n", encoding="utf-8")
            (root / "visible.py").write_text("visible\n", encoding="utf-8")
            (root / "ignored.py").write_text("ignored\n", encoding="utf-8")
            (root / "hidden.md").write_text("hidden\n", encoding="utf-8")
            subprocess.run(
                (
                    "git",
                    "add",
                    "-f",
                    ".gitignore",
                    ".graphifyignore",
                    "visible.py",
                    "ignored.py",
                    "hidden.md",
                ),
                cwd=root,
                check=True,
            )
            subprocess.run(
                (
                    "git",
                    "-c",
                    "maintenance.auto=false",
                    "-c",
                    "gc.auto=0",
                    "commit",
                    "-qm",
                    "fixture",
                ),
                cwd=root,
                check=True,
            )
            (root / "untracked.md").write_text("untracked\n", encoding="utf-8")

            def classify(path: Path):
                if path.suffix == ".py":
                    return SimpleNamespace(value="code")
                if path.suffix == ".md":
                    return SimpleNamespace(value="document")
                return None

            before = tuple(sorted(path.relative_to(root) for path in root.rglob("*")))
            policy = knowledge_graph.GraphifyScanPolicy(
                skip_files=frozenset(),
                is_noise_dir=lambda *_: False,
                is_sensitive=lambda _: False,
                is_ignored=lambda path, *_args, **_kwargs: path.name == "hidden.md",
                load_dir_ignore=lambda *_args, **_kwargs: [],
                load_ignore=lambda *_args, **_kwargs: [(root, "hidden.md")],
                parse_ignore_line=lambda value: value,
            )
            detection = knowledge_graph._git_visible_graphify_detection(
                root,
                classify_file=classify,
                policy=policy,
            )
            after = tuple(sorted(path.relative_to(root) for path in root.rglob("*")))

            self.assertEqual(before, after)
            self.assertEqual(
                [os.fspath(root / "visible.py")], detection["files"]["code"]
            )
            self.assertEqual(
                [os.fspath(root / "untracked.md")],
                detection["files"]["document"],
            )
            self.assertIn(os.fspath(root / "ignored.py"), detection["ignored"])
            self.assertIn(os.fspath(root / "hidden.md"), detection["ignored"])

    def test_git_detection_prunes_only_superseded_release_json_versions(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            subprocess.run(("git", "init", "-q"), cwd=root, check=True)
            paths = (
                "docs/contracts/release/widget.v1.schema.json",
                "docs/contracts/release/widget.v2.schema.json",
                "docs/contracts/release/widget.v10.schema.json",
                "docs/contracts/release/widget.v1.json",
                "docs/contracts/release/widget.v2.json",
                "docs/contracts/release/single.v1.schema.json",
                "docs/contracts/security/widget.v1.schema.json",
            )
            for relative in paths:
                path = root / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("{}\n", encoding="utf-8")
            subprocess.run(("git", "add", "."), cwd=root, check=True)

            policy = knowledge_graph.GraphifyScanPolicy(
                skip_files=frozenset(),
                is_noise_dir=lambda *_: False,
                is_sensitive=lambda _: False,
                is_ignored=lambda *_args, **_kwargs: False,
                load_dir_ignore=lambda *_args, **_kwargs: [],
                load_ignore=lambda *_args, **_kwargs: [],
                parse_ignore_line=lambda value: value,
            )
            detection = knowledge_graph._git_visible_graphify_detection(
                root,
                classify_file=lambda _: SimpleNamespace(value="code"),
                policy=policy,
            )

            included = {
                os.fspath(Path(path).relative_to(root))
                for path in detection["files"]["code"]
            }
            self.assertEqual(
                {
                    "docs/contracts/release/widget.v10.schema.json",
                    "docs/contracts/release/widget.v2.json",
                    "docs/contracts/release/single.v1.schema.json",
                    "docs/contracts/security/widget.v1.schema.json",
                },
                included,
            )
            ignored = {
                os.fspath(Path(path).relative_to(root))
                for path in detection["ignored"]
            }
            self.assertEqual(
                {
                    "docs/contracts/release/widget.v1.schema.json",
                    "docs/contracts/release/widget.v2.schema.json",
                    "docs/contracts/release/widget.v1.json",
                },
                ignored,
            )

    def test_deleted_source_uses_local_update_and_prune(self) -> None:
        before = graphify_state(deleted=("old.md",), stale_graph_sources=("old.md",))
        after = graphify_state()
        codegraph = CodeGraphState(True, False, "fresh")
        with tempfile.TemporaryDirectory() as directory, mock.patch(
            "scripts.tools.knowledge_graph.collect_graphify_state",
            side_effect=(before, after),
        ), mock.patch(
            "scripts.tools.knowledge_graph.collect_codegraph_state",
            return_value=codegraph,
        ), mock.patch(
            "scripts.tools.knowledge_graph._graphify_command",
            return_value=("/python", "-m", "graphify"),
        ), mock.patch(
            "scripts.tools.knowledge_graph._codegraph_runtime",
            return_value=None,
        ), mock.patch(
            "scripts.tools.knowledge_graph._compact_graph_json",
        ), mock.patch(
            "scripts.tools.knowledge_graph._refresh_repository_links",
            return_value=False,
        ), mock.patch(
            "scripts.tools.knowledge_graph._prune_graph_sources",
            return_value=1,
        ) as prune, mock.patch(
            "scripts.tools.knowledge_graph._merge_targeted_manifest",
        ) as merge_manifest, mock.patch(
            "scripts.tools.knowledge_graph._local_graphify_update",
            return_value=True,
        ) as update, mock.patch("scripts.tools.knowledge_graph._run") as run:
            root = Path(directory)
            (root / "graphify-out").mkdir()
            (root / "graphify-out/graph.json").write_text(
                '{"hyperedges":[],"input_tokens":0,"output_tokens":0,"nodes":[],"links":[],"directed":false}\n',
                encoding="utf-8",
            )
            result = refresh(root)

        self.assertEqual(after, result.graphify)
        prune.assert_called_once_with(
            Path(directory),
            ("old.md",),
            semantic_only=False,
        )
        merge_manifest.assert_called_once_with(Path(directory), ("old.md",), None)
        update.assert_not_called()
        run.assert_not_called()

    def test_excluded_graph_sources_use_a_local_purge(self) -> None:
        before = graphify_state(stale_graph_sources=(".cache/old.t4",))
        after_purge = graphify_state()
        codegraph = CodeGraphState(True, False, "fresh")
        with tempfile.TemporaryDirectory() as directory, mock.patch(
            "scripts.tools.knowledge_graph.collect_graphify_state",
            side_effect=(before, after_purge),
        ), mock.patch(
            "scripts.tools.knowledge_graph.collect_codegraph_state",
            return_value=codegraph,
        ), mock.patch(
            "scripts.tools.knowledge_graph._graphify_command",
            return_value=("/python", "-m", "graphify"),
        ), mock.patch(
            "scripts.tools.knowledge_graph._codegraph_runtime",
            return_value=None,
        ), mock.patch(
            "scripts.tools.knowledge_graph._compact_graph_json",
        ), mock.patch(
            "scripts.tools.knowledge_graph._refresh_repository_links",
            return_value=False,
        ):
            with mock.patch(
                "scripts.tools.knowledge_graph._prune_graph_sources",
                return_value=1,
            ) as prune, mock.patch("scripts.tools.knowledge_graph._run") as run:
                with mock.patch(
                    "scripts.tools.knowledge_graph._merge_targeted_manifest"
                ) as merge_manifest:
                    root = Path(directory)
                    (root / "graphify-out").mkdir()
                    (root / "graphify-out/graph.json").write_text(
                        '{"hyperedges":[],"input_tokens":0,"output_tokens":0,"nodes":[],"links":[],"directed":false}\n',
                        encoding="utf-8",
                    )
                    result = refresh(root)

        self.assertEqual(after_purge, result.graphify)
        prune.assert_called_once_with(
            Path(directory),
            (".cache/old.t4",),
            semantic_only=False,
        )
        merge_manifest.assert_called_once_with(
            Path(directory), (".cache/old.t4",), None
        )
        run.assert_not_called()

    def test_refresh_isolates_stale_semantic_nodes_locally(self) -> None:
        stale = graphify_state(semantic_stale=("guide.md",))
        uncovered = graphify_state(semantic_uncovered=("guide.md",))
        codegraph = CodeGraphState(True, False, "fresh")
        with tempfile.TemporaryDirectory() as directory, mock.patch(
            "scripts.tools.knowledge_graph.collect_graphify_state",
            side_effect=(stale, uncovered),
        ), mock.patch(
            "scripts.tools.knowledge_graph.collect_codegraph_state",
            return_value=codegraph,
        ), mock.patch(
            "scripts.tools.knowledge_graph._graphify_command",
            return_value=("/python", "-m", "graphify"),
        ), mock.patch(
            "scripts.tools.knowledge_graph._codegraph_runtime",
            return_value=None,
        ), mock.patch(
            "scripts.tools.knowledge_graph._compact_graph_json",
        ), mock.patch(
            "scripts.tools.knowledge_graph._refresh_repository_links",
            return_value=False,
        ), mock.patch(
            "scripts.tools.knowledge_graph._prune_graph_sources",
            return_value=4,
        ) as prune, mock.patch(
            "scripts.tools.knowledge_graph._clear_semantic_hashes",
            return_value=1,
        ) as clear, mock.patch(
            "scripts.tools.knowledge_graph._stamp_local_coverage",
            return_value=1,
        ) as stamp, mock.patch(
            "scripts.tools.knowledge_graph._local_graphify_update",
            return_value=True,
        ) as update, mock.patch("scripts.tools.knowledge_graph._run"):
            root = Path(directory)
            (root / "graphify-out").mkdir()
            (root / "graphify-out/graph.json").write_text(
                '{"hyperedges":[],"input_tokens":0,"output_tokens":0,"nodes":[],"links":[],"directed":false}\n',
                encoding="utf-8",
            )
            result = refresh(root)

        self.assertEqual(uncovered, result.graphify)
        prune.assert_called_once_with(
            Path(directory),
            ("guide.md",),
            semantic_only=True,
        )
        clear.assert_called_once_with(Path(directory), ("guide.md",))
        stamp.assert_called_once_with(Path(directory), ("guide.md",))
        update.assert_not_called()

    def test_semantic_prune_preserves_current_ast_layer(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "graphify-out").mkdir()
            graph = {
                "nodes": [
                    {
                        "id": "ast",
                        "source_file": "main.t4",
                        "_origin": "ast",
                    },
                    {"id": "semantic", "source_file": "main.t4"},
                ],
                "links": [
                    {
                        "source": "ast",
                        "target": "ast",
                        "source_file": "main.t4",
                        "_origin": "ast",
                    },
                    {
                        "source": "semantic",
                        "target": "ast",
                        "source_file": "main.t4",
                    },
                ],
                "hyperedges": [],
            }
            graph_path = root / "graphify-out" / "graph.json"
            graph_path.write_text(json.dumps(graph), encoding="utf-8")

            removed = knowledge_graph._prune_graph_sources(
                root,
                ("main.t4",),
                semantic_only=True,
            )
            result = json.loads(graph_path.read_text(encoding="utf-8"))

            self.assertEqual(2, removed)
            self.assertEqual(["ast"], [node["id"] for node in result["nodes"]])
            self.assertEqual(1, len(result["links"]))

    def test_graph_compaction_preserves_data_and_reduces_generated_size(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            graph_dir = root / "graphify-out"
            graph_dir.mkdir()
            graph_path = graph_dir / "graph.json"
            payload = {
                "nodes": [{"id": "node", "label": "A long generated label"}],
                "links": [],
                "hyperedges": [],
            }
            graph_path.write_text(
                json.dumps(payload, indent=2) + "\n",
                encoding="utf-8",
            )
            before = graph_path.stat().st_size

            knowledge_graph._compact_graph_json(root)

            self.assertEqual(
                payload,
                json.loads(graph_path.read_text(encoding="utf-8")),
            )
            self.assertLess(graph_path.stat().st_size, before)

    def test_top_level_reader_ignores_nested_keys_and_string_content(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            graph = Path(directory) / "graph.json"
            graph.write_text(
                '{"metadata":{"input_tokens":999,"text":"x,\\\"nodes\\\":[]"},'
                '"hyperedges":[],"input_tokens":7,"output_tokens":3,'
                '"nodes":[{"id":"right"}],"links":[],"directed":false}\n',
                encoding="utf-8",
            )

            self.assertEqual(
                7,
                knowledge_graph._top_level_scalar(graph, "input_tokens", 0),
            )
            self.assertEqual(
                ["right"],
                [item["id"] for item in knowledge_graph._graph_array(graph, "nodes")],
            )

    def test_streaming_rewrite_replaces_only_targeted_source(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            out = root / "graphify-out"
            out.mkdir()
            graph = out / "graph.json"
            graph.write_text(
                '{"hyperedges":[{"id":"drop-h","nodes":["old"],"source_file":"a.py"},'
                '{"id":"keep-h","nodes":["keep"],"source_file":"b.py"}],'
                '"input_tokens":11,"output_tokens":5,'
                '"nodes":[{"id":"old","source_file":"a.py","_origin":"ast"},'
                '{"id":"keep","source_file":"b.py","_origin":"ast"}],'
                '"links":[{"source":"old","target":"keep","source_file":"a.py"},'
                '{"source":"keep","target":"keep","source_file":"b.py"}],'
                '"directed":true}\n',
                encoding="utf-8",
            )
            patch = root / "patch.json"
            patch.write_text(
                '{"hyperedges":[],"input_tokens":0,"output_tokens":0,'
                '"nodes":[{"id":"new","source_file":"a.py","_origin":"ast"}],'
                '"links":[],"directed":false}\n',
                encoding="utf-8",
            )

            removed = knowledge_graph._stream_rewrite_graph(
                root,
                ("a.py",),
                semantic_only=False,
                patch_graph=patch,
            )
            payload = json.loads(graph.read_text(encoding="utf-8"))

            self.assertEqual(3, removed)
            self.assertEqual(
                {"keep", "new"},
                {item["id"] for item in payload["nodes"]},
            )
            self.assertEqual(
                ["keep-h"],
                [item["id"] for item in payload["hyperedges"]],
            )
            self.assertEqual(1, len(payload["links"]))
            self.assertEqual(11, payload["input_tokens"])
            self.assertEqual(5, payload["output_tokens"])
            self.assertTrue(payload["directed"])

    def test_in_memory_rewrite_matches_streaming_contract(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            out = root / "graphify-out"
            out.mkdir()
            graph = out / "graph.json"
            graph.write_text(
                '{"hyperedges":[{"id":"drop-h","nodes":["old"],"source_file":"a.py"},'
                '{"id":"keep-h","nodes":["keep"],"source_file":"b.py"}],'
                '"input_tokens":11,"output_tokens":5,'
                '"nodes":[{"id":"old","source_file":"a.py","_origin":"ast"},'
                '{"id":"keep","source_file":"b.py","_origin":"ast"}],'
                '"links":[{"source":"old","target":"keep","source_file":"a.py"},'
                '{"source":"keep","target":"keep","source_file":"b.py"}],'
                '"directed":true}\n',
                encoding="utf-8",
            )
            patch = root / "patch.json"
            patch.write_text(
                '{"hyperedges":[],"input_tokens":0,"output_tokens":0,'
                '"nodes":[{"id":"new","source_file":"a.py","_origin":"ast"}],'
                '"links":[],"directed":false}\n',
                encoding="utf-8",
            )

            removed = knowledge_graph._in_memory_rewrite_graph(
                root,
                ("a.py",),
                semantic_only=False,
                patch_graph=patch,
            )
            payload = json.loads(graph.read_text(encoding="utf-8"))

            self.assertEqual(3, removed)
            self.assertEqual({"keep", "new"}, {item["id"] for item in payload["nodes"]})
            self.assertEqual(["keep-h"], [item["id"] for item in payload["hyperedges"]])
            self.assertEqual(1, len(payload["links"]))
            self.assertEqual(11, payload["input_tokens"])
            self.assertEqual(5, payload["output_tokens"])
            self.assertTrue(payload["directed"])

    def test_prune_publishes_a_matching_source_index(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            out = root / "graphify-out"
            out.mkdir()
            graph = out / "graph.json"
            graph.write_text(
                '{"hyperedges":[],"input_tokens":0,"output_tokens":0,'
                '"nodes":[{"id":"old","source_file":"a.py","_origin":"semantic"},'
                '{"id":"keep","source_file":"b.py","_origin":"ast"}],'
                '"links":[],"directed":true}\n',
                encoding="utf-8",
            )

            removed = knowledge_graph._prune_graph_sources(
                root, ("a.py",), semantic_only=False
            )
            state = knowledge_graph.load_graph_sources(root)

            self.assertEqual(1, removed)
            self.assertEqual(frozenset({"b.py"}), state.sources)
            self.assertEqual(frozenset(), state.semantic_sources)
            self.assertTrue((out / knowledge_graph.SOURCE_INDEX_NAME).is_file())

    def test_streaming_writer_parses_only_candidate_items(self) -> None:
        output = BytesIO()
        original = [
            b'{"id":"keep-1","source_file":"b.py"}',
            b'{"id":"drop","source_file":"a.py"}',
            b'{"id":"keep-2","source_file":"c.py"}',
        ]
        real_loads = knowledge_graph.json.loads
        with mock.patch.object(
            knowledge_graph.json, "loads", wraps=real_loads
        ) as loads:
            removed = knowledge_graph._write_graph_array_bytes(
                output,
                original,
                (),
                (b"a.py",),
                lambda item: item.get("source_file") == "a.py",
            )
        self.assertEqual(1, removed)
        self.assertEqual(1, loads.call_count)
        self.assertEqual(
            b'{"id":"keep-1","source_file":"b.py"},{"id":"keep-2","source_file":"c.py"}',
            output.getvalue(),
        )

    def test_streaming_writer_parses_all_items_for_large_candidate_sets(self) -> None:
        output = BytesIO()
        original = [
            b'{"id":"keep","source_file":"b.py"}',
            b'{"id":"drop","source_file":"a.py"}',
        ]
        tokens = tuple(
            f"unrelated-{index}".encode("ascii")
            for index in range(knowledge_graph.RAW_TOKEN_PREFILTER_LIMIT + 1)
        )
        real_loads = knowledge_graph.json.loads
        with mock.patch.object(
            knowledge_graph.json, "loads", wraps=real_loads
        ) as loads:
            removed = knowledge_graph._write_graph_array_bytes(
                output,
                original,
                (),
                tokens,
                lambda item: item.get("source_file") == "a.py",
            )
        self.assertEqual(1, removed)
        self.assertEqual(2, loads.call_count)
        self.assertEqual(b'{"id":"keep","source_file":"b.py"}', output.getvalue())

    def test_repository_links_resolve_exact_nodes_and_refresh_idempotently(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            graph = write_repository_link_fixture(root)

            self.assertTrue(knowledge_graph._refresh_repository_links(root))
            first = graph.read_bytes()
            self.assertFalse(knowledge_graph._refresh_repository_links(root))
            self.assertEqual(first, graph.read_bytes())

            links = json.loads(graph.read_text(encoding="utf-8"))["links"]
            self.assertEqual("calls", links[0]["relation"])
            declared = [
                item
                for item in links
                if item.get("_origin")
                == knowledge_graph.REPOSITORY_LINK_ORIGIN
            ]
            self.assertEqual(1, len(declared))
            self.assertEqual("docs_spec_policy", declared[0]["source"])
            self.assertEqual("compiler_main_build_0", declared[0]["target"])
            self.assertEqual("DECLARED", declared[0]["confidence"])
            self.assertTrue(knowledge_graph._is_ast_item(declared[0]))

    def test_repository_link_refresh_preserves_nested_data_and_first_scalar(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            graph = write_repository_link_fixture(root)
            original = json.loads(graph.read_bytes())
            original["nodes"][0]["attributes"] = {"note": ['}]\\ "{"', "α"]}
            original["links"][0]["attributes"] = {"origin": ["extracted"]}
            body = json.dumps(original, ensure_ascii=False).encode("utf-8")
            graph.write_bytes(b'{"input_tokens":7,' + body[1:])

            self.assertTrue(knowledge_graph._refresh_repository_links(root))
            updated = json.loads(graph.read_bytes())
            self.assertEqual(7, updated["input_tokens"])
            self.assertEqual(original["nodes"], updated["nodes"])
            self.assertEqual(original["links"][0], updated["links"][0])

    def test_repository_link_refresh_does_not_replace_graph_on_parse_error(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            graph = write_repository_link_fixture(root)
            original = graph.read_bytes().replace(b', "directed": true', b' ! "directed": true')
            graph.write_bytes(original)

            with self.assertRaisesRegex(RuntimeError, "invalid Graphify top-level separator"):
                knowledge_graph._refresh_repository_links(root)
            self.assertEqual(original, graph.read_bytes())
            self.assertEqual([graph], list(graph.parent.iterdir()))

    def test_repository_link_refresh_rejects_missing_node(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            write_repository_link_fixture(root, target_count=0)

            with self.assertRaisesRegex(RuntimeError, "resolved to 0"):
                knowledge_graph._refresh_repository_links(root)

    def test_repository_link_refresh_rejects_ambiguous_node(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            write_repository_link_fixture(root, target_count=2)

            with self.assertRaisesRegex(RuntimeError, "resolved to 2"):
                knowledge_graph._refresh_repository_links(root)

    def test_local_stamp_turns_non_ast_semantic_input_into_coverage_gap(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            graph_dir = root / "graphify-out"
            graph_dir.mkdir()
            (graph_dir / "graph.json").write_text("{}", encoding="utf-8")
            source = root / "paper.pdf"
            source.write_bytes(b"changed paper")
            (graph_dir / "manifest.json").write_text(
                json.dumps(
                    {
                        "paper.pdf": {
                            "mtime": 1,
                            "ast_hash": "old",
                            "semantic_hash": "old",
                        }
                    }
                ),
                encoding="utf-8",
            )

            knowledge_graph._stamp_local_coverage(root, ("paper.pdf",))
            state = analyse_detection(
                root,
                {"files": {"paper": [str(source)]}},
                load_manifest(root),
            )

            self.assertFalse(state.stale)
            self.assertEqual(("paper.pdf",), state.semantic_uncovered)

    def test_local_graphify_update_targets_only_changed_paths(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            graph_dir = root / "graphify-out"
            graph_dir.mkdir()
            graph_path = graph_dir / "graph.json"
            graph_path.write_text('{"nodes":[]}\n', encoding="utf-8")

            def run(command, run_root, **kwargs):
                self.assertEqual(root, run_root)
                self.assertEqual(sys.executable, command[0])
                self.assertEqual("__local-update", command[2])
                self.assertEqual(["--changed-path", "main.t4"], command[-2:])
                self.assertNotIn("GRAPHIFY_OUT", kwargs["environment"])
                graph_path.write_text('{"nodes":[{"id":"new"}]}\n', encoding="utf-8")

            with mock.patch(
                "scripts.tools.knowledge_graph._run",
                side_effect=run,
            ):
                changed = knowledge_graph._local_graphify_update(
                    root,
                    ("main.t4",),
                    full=False,
                    machine_output=False,
                )

            self.assertTrue(changed)

    def test_source_index_rejects_same_size_same_mtime_graph_replacement(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            graph_dir = root / "graphify-out"
            graph_dir.mkdir()
            graph_path = graph_dir / "graph.json"
            graph_path.write_text('{"a":1}\n', encoding="utf-8")
            original = graph_path.stat()
            state = GraphSourceState(frozenset({"a.t4"}), frozenset())
            index_path = graph_dir / knowledge_graph.SOURCE_INDEX_NAME
            knowledge_graph._write_source_index(index_path, graph_path, state)
            graph_path.write_text('{"b":1}\n', encoding="utf-8")
            os.utime(
                graph_path,
                ns=(original.st_atime_ns, original.st_mtime_ns),
            )

            self.assertIsNone(
                knowledge_graph._load_source_index(index_path, graph_path)
            )

    def test_codegraph_uses_only_pinned_repository_bundle(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            target = knowledge_graph._codegraph_target()
            self.assertIsNotNone(target)
            modules = root / ".codegraph-tool" / "node_modules" / "@colbymchenry"
            main = modules / "codegraph"
            bundle = modules / f"codegraph-{target}"
            (bundle / "bin").mkdir(parents=True)
            main.mkdir(parents=True)
            (main / "package.json").write_text(
                json.dumps(
                    {
                        "name": "@colbymchenry/codegraph",
                        "version": knowledge_graph.CODEGRAPH_VERSION,
                    }
                ),
                encoding="utf-8",
            )
            (bundle / "package.json").write_text(
                json.dumps(
                    {
                        "name": f"@colbymchenry/codegraph-{target}",
                        "version": knowledge_graph.CODEGRAPH_VERSION,
                    }
                ),
                encoding="utf-8",
            )
            launcher = bundle / "bin" / "codegraph"
            launcher.write_text("#!/bin/sh\n", encoding="utf-8")
            launcher.chmod(0o755)
            status = {
                "initialized": True,
                "pendingChanges": {},
                "index": {"state": "complete", "reindexRecommended": False},
            }
            completed = subprocess.CompletedProcess(
                [],
                0,
                stdout=json.dumps(status),
                stderr="",
            )
            with mock.patch.dict(
                os.environ,
                {
                    "CODEGRAPH_BIN": "/outside/codegraph",
                    "CODEGRAPH_INSTALL_DIR": "/outside/install",
                },
            ), mock.patch(
                "scripts.tools.knowledge_graph.subprocess.run",
                return_value=completed,
            ) as run:
                observed = knowledge_graph.collect_codegraph_state(root)

            self.assertFalse(observed.stale)
            command = run.call_args.args[0]
            self.assertEqual(str(launcher.resolve()), command[0])
            environment = run.call_args.kwargs["env"]
            for name, value in {
                "CODEGRAPH_NO_DOWNLOAD": "1",
                "CODEGRAPH_NO_UPDATE_CHECK": "1",
                "CODEGRAPH_TELEMETRY": "0",
                "DO_NOT_TRACK": "1",
                "NODE_DISABLE_COMPILE_CACHE": "1",
            }.items():
                self.assertEqual(value, environment[name])
            self.assertNotIn("CODEGRAPH_BIN", environment)
            self.assertNotIn("CODEGRAPH_INSTALL_DIR", environment)

    def test_codegraph_does_not_fall_back_to_global_or_configured_binary(self) -> None:
        with tempfile.TemporaryDirectory() as directory, mock.patch.dict(
            os.environ,
            {"CODEGRAPH_BIN": "/outside/codegraph"},
        ), mock.patch(
            "scripts.tools.knowledge_graph.subprocess.run"
        ) as run:
            observed = knowledge_graph.collect_codegraph_state(Path(directory))

        self.assertFalse(observed.available)
        self.assertFalse(observed.stale)
        run.assert_not_called()

    def test_codegraph_initializes_only_an_empty_index_then_syncs(self) -> None:
        runtime = knowledge_graph.CodeGraphRuntime(("/repo/codegraph",), "1.5.0")
        complete = {"initialized": True, "index": {"state": "complete"}}
        for create_index_dir in (False, True):
            with self.subTest(create_index_dir=create_index_dir), tempfile.TemporaryDirectory() as directory:
                root = Path(directory).resolve()
                index = root / ".codegraph"
                if create_index_dir:
                    index.mkdir()
                missing = {
                    "initialized": False,
                    "projectPath": str(root),
                    "indexPath": str(index),
                }
                commands = (
                    subprocess.CompletedProcess([], 0, json.dumps(missing), ""),
                    subprocess.CompletedProcess([], 0),
                    subprocess.CompletedProcess([], 0),
                    subprocess.CompletedProcess([], 0, json.dumps(complete), ""),
                )
                with mock.patch.object(
                    knowledge_graph, "_codegraph_runtime", return_value=runtime,
                ), mock.patch.object(
                    subprocess, "run", side_effect=commands,
                ) as run, mock.patch.dict(os.environ, {"CODEGRAPH_NO_WATCH": "1"}):
                    knowledge_graph._refresh_codegraph(root, machine_output=True)
                    final = knowledge_graph.collect_codegraph_state(root)

                self.assertTrue(final.available)
                self.assertFalse(final.stale)
                self.assertEqual(
                    [["status", "--json", "."], ["init", "."], ["sync", "."], ["status", "--json", "."]],
                    [call.args[0][1:] for call in run.call_args_list],
                )
                init = run.call_args_list[1].kwargs
                sync = run.call_args_list[2].kwargs
                self.assertEqual(subprocess.DEVNULL, init["stdin"])
                self.assertEqual("1", init["env"]["CODEGRAPH_FORCE_WATCH"])
                self.assertNotIn("CODEGRAPH_NO_WATCH", init["env"])
                self.assertEqual("1", sync["env"]["CODEGRAPH_NO_WATCH"])

    def test_codegraph_refuses_nonempty_or_symlinked_uninitialized_index(self) -> None:
        runtime = knowledge_graph.CodeGraphRuntime(("/repo/codegraph",), "1.5.0")
        for symlinked in (False, True):
            with self.subTest(symlinked=symlinked), tempfile.TemporaryDirectory() as directory:
                root = Path(directory).resolve()
                index = root / ".codegraph"
                if symlinked:
                    index.symlink_to(root / "missing", target_is_directory=True)
                else:
                    index.mkdir()
                    (index / "codegraph.db-wal").write_bytes(b"existing index state")
                status = {"initialized": False, "projectPath": str(root), "indexPath": str(index)}
                with mock.patch.object(
                    knowledge_graph, "_codegraph_runtime", return_value=runtime,
                ), mock.patch.object(
                    subprocess, "run",
                    return_value=subprocess.CompletedProcess([], 0, json.dumps(status), ""),
                ) as run:
                    with self.assertRaisesRegex(RuntimeError, "refusing to initialize CodeGraph"):
                        knowledge_graph._refresh_codegraph(root, machine_output=False)
                run.assert_called_once()
                if symlinked:
                    self.assertTrue(index.is_symlink())
                else:
                    self.assertEqual(b"existing index state", (index / "codegraph.db-wal").read_bytes())

    def test_codegraph_does_not_reinitialize_stale_corrupt_or_untrusted_status(self) -> None:
        runtime = knowledge_graph.CodeGraphRuntime(("/repo/codegraph",), "1.5.0")
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            index = root / ".codegraph"
            complete = {"initialized": True, "index": {"state": "complete"}}
            stale = dict(complete, pendingChanges={"modified": 1})
            status = {"initialized": False, "projectPath": str(root), "indexPath": str(index)}
            cases = (
                ("fresh", 0, json.dumps(complete), False),
                ("stale", 0, json.dumps(stale), True),
                ("corrupt", 1, "", True),
                ("malformed", 0, "[]", True),
                ("wrong root", 0, json.dumps(dict(status, projectPath=str(root.parent))), True),
                ("wrong index", 0, json.dumps(dict(status, indexPath=str(root / ".example"))), True),
                ("nonboolean", 0, json.dumps(dict(status, initialized=0)), True),
            )
            for name, code, payload, must_sync in cases:
                with self.subTest(name=name), mock.patch.object(
                    knowledge_graph, "_codegraph_runtime", return_value=runtime,
                ), mock.patch.object(
                    subprocess, "run",
                    side_effect=(
                        subprocess.CompletedProcess([], code, payload, "index error" if code else ""),
                        subprocess.CompletedProcess([], code),
                    ),
                ) as run:
                    if code:
                        with self.assertRaisesRegex(RuntimeError, "exit 1: /repo/codegraph sync"):
                            knowledge_graph._refresh_codegraph(root, machine_output=False)
                    else:
                        knowledge_graph._refresh_codegraph(root, machine_output=False)
                expected = [["status", "--json", "."]]
                if must_sync:
                    expected.append(["sync", "."])
                self.assertEqual(expected, [call.args[0][1:] for call in run.call_args_list])

    def test_codegraph_failed_init_does_not_continue_or_remove_partial_output(self) -> None:
        runtime = knowledge_graph.CodeGraphRuntime(("/repo/codegraph",), "1.5.0")
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            index = root / ".codegraph"
            status = {"initialized": False, "projectPath": str(root), "indexPath": str(index)}

            def execute(command: list[str], **kwargs: object) -> subprocess.CompletedProcess[str]:
                if command[1] == "status":
                    return subprocess.CompletedProcess(command, 0, json.dumps(status), "")
                self.assertEqual(["init", "."], command[1:])
                index.mkdir()
                (index / "codegraph.db").write_bytes(b"partial db")
                return subprocess.CompletedProcess(command, 3)

            with mock.patch.object(
                knowledge_graph, "_codegraph_runtime", return_value=runtime,
            ), mock.patch.object(subprocess, "run", side_effect=execute) as run:
                with self.assertRaisesRegex(RuntimeError, "exit 3: /repo/codegraph init"):
                    knowledge_graph._refresh_codegraph(root, machine_output=False)
            self.assertEqual(2, run.call_count)
            self.assertEqual(b"partial db", (index / "codegraph.db").read_bytes())

    def test_corrupt_graph_is_reported_and_can_be_quarantined(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            graph_dir = root / "graphify-out"
            graph_dir.mkdir()
            (graph_dir / "graph.json").write_text("{broken", encoding="utf-8")
            (graph_dir / "manifest.json").write_text("{}", encoding="utf-8")
            runtime = (
                lambda *_args, **_kwargs: {"files": {}},
                lambda _: None,
                lambda _: [],
                lambda _: True,
                Path(directory) / "isolated" / "graphify-out",
                knowledge_graph.GraphifyScanPolicy(
                    skip_files=frozenset(),
                    is_noise_dir=lambda *_: False,
                    is_sensitive=lambda _: False,
                    is_ignored=lambda *_args, **_kwargs: False,
                    load_dir_ignore=lambda *_args, **_kwargs: [],
                    load_ignore=lambda *_args, **_kwargs: [],
                    parse_ignore_line=lambda value: value,
                ),
            )
            with mock.patch(
                "scripts.tools.knowledge_graph._graphify_scan_runtime",
                return_value=runtime,
            ), mock.patch(
                "scripts.tools.knowledge_graph._git_visible_graphify_detection",
                return_value={"files": {}},
            ):
                state = knowledge_graph._scan_graphify_state(root)

            self.assertFalse(state.index_present)
            self.assertTrue(state.index_errors)
            moved = knowledge_graph._quarantine_invalid_artifacts(root)
            self.assertEqual(1, len(moved))
            self.assertFalse((graph_dir / "graph.json").exists())
            self.assertTrue((root / moved[0]).is_file())

    def test_lock_lives_outside_the_repository(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            lock = knowledge_graph._knowledge_graph_lock_path(root)

            self.assertFalse(lock.is_relative_to(root))

    def test_check_receipt_avoids_an_unchanged_full_scan(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "graphify-out").mkdir()
            state = graphify_state(semantic_stale=("guide.md",))
            artifacts = {
                "graphSha256": "1" * 64,
                "manifestSha256": "2" * 64,
            }
            with mock.patch.object(
                knowledge_graph,
                "_worktree_fingerprint",
                return_value="3" * 64,
            ), mock.patch.object(
                knowledge_graph,
                "_graph_artifact_binding",
                return_value=artifacts,
            ):
                knowledge_graph._write_check_receipt(root, state)
                with mock.patch.object(
                    knowledge_graph,
                    "_scan_graphify_state",
                    side_effect=AssertionError(
                        "unchanged receipt performed a full scan"
                    ),
                ):
                    observed = collect_graphify_state(root)

            self.assertEqual(state, observed)

    def test_changed_worktree_invalidates_the_check_receipt(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "graphify-out").mkdir()
            old = graphify_state(semantic_stale=("old.md",))
            current = graphify_state(local_stale=("main.t4",))
            artifacts = {
                "graphSha256": "1" * 64,
                "manifestSha256": "2" * 64,
            }
            with mock.patch.object(
                knowledge_graph,
                "_worktree_fingerprint",
                side_effect=("3" * 64, "4" * 64, "4" * 64, "4" * 64),
            ), mock.patch.object(
                knowledge_graph,
                "_graph_artifact_binding",
                return_value=artifacts,
            ):
                knowledge_graph._write_check_receipt(root, old)
                with mock.patch.object(
                    knowledge_graph,
                    "_scan_graphify_state",
                    return_value=current,
                ) as scan:
                    observed = collect_graphify_state(root)

            self.assertEqual(current, observed)
            scan.assert_called_once_with(root, persist_source_index=False)

    def test_scan_rejects_a_concurrent_worktree_change(self) -> None:
        state = graphify_state()
        with tempfile.TemporaryDirectory() as directory, mock.patch.object(
            knowledge_graph,
            "_load_check_receipt",
            return_value=None,
        ), mock.patch.object(
            knowledge_graph,
            "_worktree_fingerprint",
            side_effect=("1" * 64, "2" * 64),
        ), mock.patch.object(
            knowledge_graph,
            "_scan_graphify_state",
            return_value=state,
        ):
            with self.assertRaisesRegex(RuntimeError, "changed during"):
                collect_graphify_state(Path(directory))

    def test_worktree_fingerprint_binds_tracked_and_untracked_content(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            subprocess.run(("git", "init", "-q"), cwd=root, check=True)
            subprocess.run(
                ("git", "config", "user.email", "tests@tetra.invalid"),
                cwd=root,
                check=True,
            )
            subprocess.run(
                ("git", "config", "user.name", "Tetra tests"),
                cwd=root,
                check=True,
            )
            tracked = root / "main.t4"
            tracked.write_text("package main\n", encoding="utf-8")
            subprocess.run(("git", "add", "main.t4"), cwd=root, check=True)
            subprocess.run(
                ("git", "commit", "-qm", "baseline"),
                cwd=root,
                check=True,
            )
            baseline = knowledge_graph._worktree_fingerprint(root)
            tracked.write_text("package changed\n", encoding="utf-8")
            modified = knowledge_graph._worktree_fingerprint(root)
            (root / "new.md").write_text("# New\n", encoding="utf-8")
            with_untracked = knowledge_graph._worktree_fingerprint(root)

            self.assertNotEqual(baseline, modified)
            self.assertNotEqual(modified, with_untracked)


class KnowledgeGraphBaselineTest(unittest.TestCase):
    def test_query_timeout_is_a_bounded_failure(self) -> None:
        query = {
            "id": "slow-query",
            "tool": "codegraph",
            "argv": ["callers", "main"],
            "expected_anchors": ["main"],
        }
        runtime = knowledge_graph.CodeGraphRuntime(("/repo/codegraph",), "1.5.0")
        with mock.patch.object(
            verify_baseline.subprocess,
            "run",
            side_effect=subprocess.TimeoutExpired(["codegraph"], 1.0),
        ):
            query_id, failure = verify_baseline.run_query(
                query,
                runtime,
                ("/repo/python", "-m", "graphify"),
                Path("/repo/graph.json"),
                1.0,
            )

        self.assertEqual("slow-query", query_id)
        self.assertIn("timeout>1s", failure or "")


if __name__ == "__main__":
    unittest.main()
