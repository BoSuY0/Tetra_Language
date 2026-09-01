#!/usr/bin/env python3
"""Validate the Product Orchestration V113 authority successor."""

from __future__ import annotations

import argparse
import importlib.util
import json
from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v113.py"


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v113",
        MODULE,
    )
    if spec is None or spec.loader is None:
        raise RuntimeError("V113 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    options = parser.parse_args(arguments)
    try:
        module = load_module()
        result = module.run(ROOT, write=False)
        if options.check and result.get("status") != "current":
            raise module.ValidationFailure("V113 authority is not current")
    except (
        OSError,
        RuntimeError,
        KeyError,
        StopIteration,
        TypeError,
        ValueError,
    ) as error:
        print(f"validate-v1-roadmap-v113: {error}", file=sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
