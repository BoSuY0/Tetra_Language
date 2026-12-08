"""Check the Surface capsule with both command formats and an optional Xvfb window."""

import argparse
import os
import struct
import subprocess
import time


def run_headless(presenter, stream, expected):
    result = subprocess.run(
        [presenter],
        env=dict(os.environ, TETRA_SURFACE_HEADLESS="1"),
        input=stream,
        capture_output=True,
        timeout=15,
    )
    if result.returncode != expected:
        raise AssertionError(f"headless status {result.returncode}, expected {expected}")
    if expected == 0 and result.stdout != b"Tetra Surface headless commands OK\n":
        raise AssertionError(f"headless did not accept a frame: {result.stdout!r}")


def validate_streams(presenter, rectangles, scene):
    run_headless(presenter, rectangles, 0)
    run_headless(presenter, scene, 0)
    run_headless(presenter, scene[:-1], 1)

    _, width, _, title_bytes = struct.unpack_from("<4I", scene)
    start = 16 + title_bytes
    count = struct.unpack_from("<I", scene, start)[0]
    end = start + 4 + 4 * count
    frame = scene[start + 4 : end]
    invalid_width = struct.pack("<I", width + 1) + frame[4:]
    run_headless(presenter, scene[: start + 4] + invalid_width, 1)
    extra_word = struct.pack("<I", count + 1) + frame + b"\x00" * 4
    run_headless(presenter, scene[:start] + extra_word, 1)


def check_window(presenter, stream):
    with subprocess.Popen(
        [presenter],
        env=dict(os.environ, TETRA_SURFACE_HEADLESS="0"),
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
    ) as server:
        try:
            server.stdin.write(stream)
            server.stdin.flush()
            deadline = time.monotonic() + 10
            while server.poll() is None and time.monotonic() < deadline:
                captured = subprocess.run(
                    ["import", "-window", "Tetra Surface scene", "-depth", "8", "rgb:-"],
                    capture_output=True,
                    timeout=3,
                )
                if captured.returncode != 0 or len(captured.stdout) != 160 * 96 * 3:
                    continue
                center = (48 * 160 + 80) * 3
                corner = (16 * 160 + 16) * 3
                rgb = captured.stdout
                if rgb[center : center + 3] == bytes([48, 166, 205]) and (
                    rgb[:3] == rgb[corner : corner + 3] == bytes([18, 25, 39])
                ):
                    break
            else:
                raise AssertionError("swapchain did not display the rounded scene in BGRA order")
            stdout, _ = server.communicate(timeout=5)
            if server.returncode != 0 or stdout != b"Tetra Surface Vulkan presentation OK\n":
                raise AssertionError(f"Vulkan presentation failed: {server.returncode}, {stdout!r}")
        finally:
            if server.poll() is None:
                server.kill()


def check_rectangle_window(presenter, stream):
    result = subprocess.run(
        [presenter],
        env=dict(os.environ, TETRA_SURFACE_HEADLESS="0"),
        input=stream,
        capture_output=True,
        timeout=15,
        check=True,
    )
    if result.stdout != b"Tetra Surface Vulkan presentation OK\n":
        raise AssertionError(f"rectangle presentation did not finish: {result.stdout!r}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("presenter")
    parser.add_argument("rectangle_client")
    parser.add_argument("scene_client")
    parser.add_argument("--window", action="store_true", help="verify pixels on an Xvfb display")
    args = parser.parse_args()
    rectangles = subprocess.check_output([args.rectangle_client], timeout=15)
    scene = subprocess.check_output([args.scene_client], timeout=15)
    validate_streams(args.presenter, rectangles, scene)
    if args.window:
        check_rectangle_window(args.presenter, rectangles)
        check_window(args.presenter, scene)
    print("Surface capsule checks passed")


if __name__ == "__main__":
    main()
