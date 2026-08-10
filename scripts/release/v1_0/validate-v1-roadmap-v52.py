#!/usr/bin/env python3
"""Validate the immutable Product Orchestration V52 authority successor."""

from __future__ import annotations

import argparse
import importlib.util
import json
from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[3]
MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v52.py"


def _load_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v52_validator", MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise RuntimeError("Product Orchestration V52 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Validate V52 roadmap authority")
    parser.add_argument("--check", action="store_true")
    parser.parse_args(arguments)
    try:
        module = _load_module()
        module.validate_predecessor(ROOT)
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        readiness = module.readiness_report(ROOT, generation)
    except (OSError, RuntimeError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"validate-v1-roadmap-v52: {error}", file=sys.stderr)
        return 1
    print(json.dumps({
        "status": "PASS",
        "generation": generation["generation"],
        "product_task_count": generation["task_graph"]["product_task_count"],
        "bootstrap_task_count": generation["task_graph"]["bootstrap_task_count"],
        "unified_task_count": generation["task_graph"]["unified_node_count"],
        "phase_node_count": generation["invalidation"]["phase_node_count"],
        "phase_edge_count": generation["invalidation"]["phase_edge_count"],
        "phase_cycle_count": generation["invalidation"]["phase_cycle_count"],
        **readiness,
    }, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
