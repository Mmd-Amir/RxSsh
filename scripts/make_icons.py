"""Generates build/appicon.png (1024x1024) and build/windows/icon.ico for RX SSH.

Pure standard library (zlib/struct), no dependencies. The mark mirrors the
UI's dot-matrix board: an "RX" spelled in lit dots on a near-black tile, with
one signal-red dot. Run: python scripts/make_icons.py
"""
import math
import os
import struct
import zlib

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

GROUND = (15, 15, 15)
EDGE = (46, 46, 46)
OFF = (40, 40, 40)
INK = (244, 244, 244)
SIGNAL = (255, 69, 58)

# 7 rows x 9 columns glyph grid ("R" and "X"), 1 = lit
R = ["1110", "1001", "1001", "1110", "1010", "1001", "1001"]
X = ["10001", "10001", "01010", "00100", "01010", "10001", "10001"]


def glyph_cells():
    cells = set()
    for y, row in enumerate(R):
        for x, c in enumerate(row):
            if c == "1":
                cells.add((x, y))
    for y, row in enumerate(X):
        for x, c in enumerate(row):
            if c == "1":
                cells.add((x + 5, y))
    return cells


def render(size):
    """Returns RGBA bytes for a size x size icon (supersampled 4x)."""
    ss = 4
    n = size * ss
    radius = n * 0.22
    cols, rows = 11, 9
    pitch = n * 0.84 / cols
    ox = (n - pitch * cols) / 2
    oy = (n - pitch * rows) / 2
    lit = {(x + 1, y + 1) for (x, y) in glyph_cells()}
    red = (cols - 1, rows - 1)
    dot_r = pitch * 0.36
    buf = bytearray(size * size * 4)
    acc = [[0.0, 0.0, 0.0, 0.0] for _ in range(size * size)]
    for py in range(n):
        for px in range(n):
            # rounded-rect mask
            cx = min(max(px, radius), n - radius)
            cy = min(max(py, radius), n - radius)
            if (px - cx) ** 2 + (py - cy) ** 2 > radius * radius:
                continue
            color = GROUND
            edge_d = radius - math.hypot(px - cx, py - cy) if (px < radius or px > n - radius) and (py < radius or py > n - radius) else min(px, py, n - 1 - px, n - 1 - py)
            if edge_d < ss * 1.2:
                color = EDGE
            gx = int((px - ox) // pitch)
            gy = int((py - oy) // pitch)
            if 0 <= gx < cols and 0 <= gy < rows:
                dx = px - (ox + (gx + 0.5) * pitch)
                dy = py - (oy + (gy + 0.5) * pitch)
                if dx * dx + dy * dy <= dot_r * dot_r:
                    if (gx, gy) == red:
                        color = SIGNAL
                    elif (gx, gy) in lit:
                        color = INK
                    else:
                        color = OFF
            a = acc[(py // ss) * size + (px // ss)]
            a[0] += color[0]
            a[1] += color[1]
            a[2] += color[2]
            a[3] += 255
    total = ss * ss
    for i, a in enumerate(acc):
        alpha = a[3] / total
        if alpha > 0:
            k = 255 / a[3]
            buf[i * 4:i * 4 + 4] = bytes((int(a[0] * k), int(a[1] * k), int(a[2] * k), int(round(alpha))))
    return bytes(buf)


def png_bytes(size, rgba):
    raw = b"".join(b"\x00" + rgba[y * size * 4:(y + 1) * size * 4] for y in range(size))

    def chunk(tag, data):
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)

    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b"")


def main():
    os.makedirs(os.path.join(ROOT, "build", "windows"), exist_ok=True)
    big = 256
    pngs = {}
    for s in (16, 24, 32, 48, 64, 128, 256):
        pngs[s] = png_bytes(s, render(s))
    # appicon.png: upscale-free 1024 render is slow in pure Python; render 512 and let Wails scale.
    with open(os.path.join(ROOT, "build", "appicon.png"), "wb") as f:
        f.write(png_bytes(512, render(512)))
    # ICO with embedded PNG images (supported since Windows Vista).
    sizes = sorted(pngs)
    header = struct.pack("<HHH", 0, 1, len(sizes))
    offset = 6 + 16 * len(sizes)
    entries = b""
    data = b""
    for s in sizes:
        b = pngs[s]
        entries += struct.pack("<BBBBHHII", s % 256, s % 256, 0, 0, 1, 32, len(b), offset + len(data))
        data += b
    with open(os.path.join(ROOT, "build", "windows", "icon.ico"), "wb") as f:
        f.write(header + entries + data)
    print("icons written", big)


if __name__ == "__main__":
    main()
