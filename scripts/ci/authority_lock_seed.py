from contextlib import ExitStack
import json
import os
from pathlib import Path
import stat
import sys


LOCK = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/.authority-publication.v1.lock"
MANIFEST = "scripts/ci/verify-slot-manifest.json"


def seed_authority_lock(root: Path) -> None:
    manifest = json.loads((root / MANIFEST).read_bytes())
    if manifest["schema"] != "tetra.verify.slot-manifest.v1":
        raise ValueError("invalid verify slot manifest schema")
    seed, = (entry for entry in manifest["seeds"] if entry["path"] == LOCK)
    contents = seed["contents"].encode("utf-8")
    if seed["mode"] != 0o600 or not contents:
        raise ValueError("invalid authority publication lock seed")

    *directories, name = LOCK.split("/")
    flags = os.O_DIRECTORY | os.O_RDONLY | os.O_NOFOLLOW
    with ExitStack() as stack:
        parent = os.open(root, flags)
        stack.callback(os.close, parent)
        for part in directories:
            parent = os.open(part, flags, dir_fd=parent)
            stack.callback(os.close, parent)
        try:
            fd = os.open(
                name, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, seed["mode"],
                dir_fd=parent,
            )
        except FileExistsError:
            fd = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=parent)
            with os.fdopen(fd, "rb") as existing:
                info = os.fstat(existing.fileno())
                if (not stat.S_ISREG(info.st_mode) or info.st_nlink != 1
                        or existing.read(len(contents) + 1) != contents):
                    raise ValueError("existing authority publication lock does not match the seed")
        else:
            with os.fdopen(fd, "wb") as created:
                os.fchmod(created.fileno(), seed["mode"])
                created.write(contents)


if __name__ == "__main__":
    try:
        seed_authority_lock(Path.cwd())
    except (OSError, TypeError, ValueError, KeyError, AttributeError) as error:
        sys.exit(f"test.sh: authority publication lock setup failed: {error}")
