#!/usr/bin/env python3
"""Render and verify the Native V38 source-capture kit launcher."""

from __future__ import annotations

import argparse
import os
from pathlib import Path


INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v38/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v38/source-amd"


def render_run_site() -> bytes:
    return f"""#!/bin/sh
set -eu

if [ "$#" -ne 1 ]; then
    echo "usage: $0 HOST_I|HOST_A" >&2
    exit 2
fi

site=$1
case "$site" in
    HOST_I)
        output={INTEL_OUTPUT}
        ;;
    HOST_A)
        output={AMD_OUTPUT}
        ;;
    *)
        echo "invalid site: $site" >&2
        exit 2
        ;;
esac

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
"$root/scripts/preflight.sh" "$site"

mkdir -p .cache/outer-gocache .cache/outer-gotmp .home
go_bin=$(command -v go)
go_path=$(dirname -- "$go_bin")

env -i \\
    HOME="$root/.home" \\
    LANG=C \\
    LC_ALL=C \\
    PATH="$go_path:/usr/bin:/bin" \\
    TZ=UTC \\
    GOMODCACHE="$root/.gomodcache" \\
    GOCACHE="$root/.cache/outer-gocache" \\
    GOTMPDIR="$root/.cache/outer-gotmp" \\
    GOPROXY=off \\
    GOSUMDB=off \\
    CGO_ENABLED=0 \\
    "$go_bin" run -buildvcs=false \\
    ./tools/cmd/run-native-bootstrap-source-capture \\
    capture-site \\
    --site "$site" \\
    --capability-receipt "$root/inputs/site-capability-receipt.v1.json" \\
    --keyring "$root/inputs/debian-archive-keyring.gpg" \\
    --output-root "$output"
""".encode()


def write(root: Path) -> None:
    target = root.resolve(strict=True) / "scripts/run-site.sh"
    target.parent.mkdir(parents=True, exist_ok=True)
    temporary = target.with_name(".run-site.sh.tmp")
    if temporary.exists():
        raise RuntimeError(f"temporary launcher already exists: {temporary}")
    temporary.write_bytes(render_run_site())
    os.chmod(temporary, 0o755)
    os.replace(temporary, target)


def check(root: Path) -> None:
    target = root.resolve(strict=True) / "scripts/run-site.sh"
    if target.read_bytes() != render_run_site():
        raise RuntimeError(f"Native V38 kit launcher differs: {target}")
    if target.stat().st_mode & 0o777 != 0o755:
        raise RuntimeError(f"Native V38 kit launcher mode differs: {target}")


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    parser.add_argument("kit_root", type=Path)
    options = parser.parse_args(arguments)
    try:
        if options.write:
            write(options.kit_root)
        else:
            check(options.kit_root)
    except (OSError, RuntimeError) as error:
        print(f"native-source-capture-kit-v38: {error}", file=os.sys.stderr)
        return 1
    print("native-source-capture-kit-v38: PASS")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
