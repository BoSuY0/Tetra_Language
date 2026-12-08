"""Run local test clients in an isolated nested Wayland compositor."""

import os
import selectors
import subprocess
import sys
import time


def find_socket(compositor):
    deadline = time.monotonic() + 15
    rest = b""
    prefix = b"listening on Wayland socket: "
    with selectors.DefaultSelector() as watcher:
        watcher.register(compositor.stdout, selectors.EVENT_READ)
        while watcher.select(max(0, deadline - time.monotonic())):
            data = os.read(compositor.stdout.fileno(), 8192)
            if not data:
                break
            rest += data
            while b"\n" in rest:
                line, rest = rest.split(b"\n", 1)
                if prefix in line:
                    return line.split(prefix, 1)[1].decode()
            if time.monotonic() >= deadline:
                break
    raise RuntimeError("the isolated compositor did not create a Wayland socket")


def main():
    with subprocess.Popen(
        ["niri", "--config", "/dev/null"],
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        env=dict(os.environ, RUST_LOG="niri=info"),
    ) as compositor:
        try:
            env = dict(os.environ, WAYLAND_DISPLAY=find_socket(compositor))
            for client in sys.argv[1:]:
                subprocess.run([client], env=env, check=True, timeout=30)
        finally:
            if compositor.poll() is None:
                compositor.terminate()


if __name__ == "__main__":
    main()
