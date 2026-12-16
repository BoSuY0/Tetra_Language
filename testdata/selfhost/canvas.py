"""Validate a single native Studio frame without opening a display."""

from pathlib import Path
from struct import unpack_from
import sys


frame = Path(sys.argv[1]).read_bytes()
magic, width, height, title_len = unpack_from("<4sIII", frame)
assert (magic, width, height) == (b"TCS1", 640, 300)
at = 16 + title_len
assert frame[16:at].startswith(b"Tetra Control Center")
background, count = unpack_from("<II", frame, at)
assert 2 <= count <= 92 and len(frame) == at + 8 + count * 20
colors = set()
for index in range(count):
    x, y, w, h, color = unpack_from("<iiiiI", frame, at + 8 + index * 20)
    assert 0 <= x < width and 0 <= y < height
    assert 0 < w <= width - x and 0 < h <= height - y
    colors.add(color)
assert {0x2C68A2FF, 0x1D7F55FF}.issubset(colors)
print("Native Studio: one complete frame with memory and CPU charts")
