#!/usr/bin/env python3
"""Validate Product Orchestration V26 and its local authoring frontier."""

from __future__ import annotations

import argparse
import importlib.util
import json
from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v26.py"


def _load_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v26_validator", MODULE
    )
    if spec is None or spec.loader is None:
        raise RuntimeError("Product Orchestration V26 module is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Validate Product Orchestration V26"
    )
    parser.add_argument("--check", action="store_true")
    parser.parse_args(arguments)
    module = _load_module()
    try:
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        report = module.readiness_report(ROOT, generation)
    except (
        module.ValidationFailure,
        OSError,
        KeyError,
        TypeError,
        ValueError,
    ) as error:
        print(
            json.dumps({"status": "FAIL", "error": str(error)}, sort_keys=True)
        )
        return 1
    print(json.dumps({
        "status": "PASS",
        "generation": generation["generation"],
        "product_task_count": len(generation["task_graph"]["tasks"]),
        "bootstrap_task_count": len(
            generation["task_graph"]["bootstrap_tasks"]
        ),
        "unified_task_count": (
            len(generation["task_graph"]["tasks"])
            + len(generation["task_graph"]["bootstrap_tasks"])
        ),
        "phase_node_count": generation["invalidation"]["phase_node_count"],
        "phase_edge_count": generation["invalidation"]["phase_edge_count"],
        "phase_cycle_count": generation["invalidation"]["phase_cycle_count"],
        **report,
    }, sort_keys=True))
    return 0


if __name__ == "__main__":
    sys.exit(main())
