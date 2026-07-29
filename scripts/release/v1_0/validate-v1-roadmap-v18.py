#!/usr/bin/env python3
"""Validate the active Product Orchestration V18 authority repair."""

from __future__ import annotations

import argparse
import importlib.util
import json
from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v18.py"


def _load_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v18_validator", MODULE
    )
    if spec is None or spec.loader is None:
        raise RuntimeError("Product Orchestration V18 module is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    parser.parse_args()
    module = _load_module()
    try:
        result = module.run(ROOT, write=False)
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        authority = json.loads((ROOT / module.SURFACE_AUTHORITY).read_text())
    except (RuntimeError, OSError, KeyError, TypeError, ValueError) as error:
        print(json.dumps({"status": "FAIL", "error": str(error)}, sort_keys=True))
        return 1
    print(json.dumps({
        "status": "PASS",
        "mode": result["mode"],
        "product_task_count": len(generation["task_graph"]["tasks"]),
        "bootstrap_task_count": len(generation["task_graph"]["bootstrap_tasks"]),
        "phase_node_count": generation["invalidation"]["phase_node_count"],
        "phase_edge_count": generation["invalidation"]["phase_edge_count"],
        "phase_cycle_count": generation["invalidation"]["phase_cycle_count"],
        "surface_import_row_count": authority["included_count"],
    }, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

