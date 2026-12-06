"""Generates the Setup artwork in the app's "departure board" style.

  build/windows/installer/welcome.bmp  164x314  (welcome / finish pages)
  build/windows/installer/header.bmp   150x57   (inner page header)

Needs Pillow and build/appicon.png (from make_icons.py).
Run: python scripts/make_installer_art.py
"""
import os

from PIL import Image, ImageDraw, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, "build", "windows", "installer")

GROUND = (15, 15, 15)
DOT_OFF = (34, 34, 34)
INK = (244, 244, 244)
INK_3 = (140, 140, 140)


def font(size, bold=False):
    names = ["seguisb.ttf", "segoeuib.ttf"] if bold else ["segoeui.ttf"]
    for n in names + ["arial.ttf"]:
        try:
            return ImageFont.truetype(os.path.join(os.environ.get("WINDIR", "C:\\Windows"), "Fonts", n), size)
        except OSError:
            continue
    return ImageFont.load_default()


def dot_field(img, step, r, color, rows=None):
    d = ImageDraw.Draw(img)
    w, h = img.size
    y = step // 2
    row = 0
    while y < h:
        if rows is None or row in rows:
            x = step // 2
            while x < w:
                d.ellipse((x - r, y - r, x + r, y + r), fill=color)
                x += step
        y += step
        row += 1


def mark(size):
    icon = Image.open(os.path.join(ROOT, "build", "appicon.png")).convert("RGBA")
    return icon.resize((size, size), Image.LANCZOS)


def welcome():
    ss = 3
    w, h = 164 * ss, 314 * ss
    img = Image.new("RGB", (w, h), GROUND)
    dot_field(img, 12 * ss, 1 * ss, DOT_OFF)
    m = mark(84 * ss)
    img.paste(m, ((w - m.width) // 2, 64 * ss), m)
    d = ImageDraw.Draw(img)
    title = "RX SSH"
    f = font(22 * ss, bold=True)
    tw = d.textlength(title, font=f)
    d.text(((w - tw) / 2, 168 * ss), title, font=f, fill=INK)
    sub = "SSH  ·  SFTP"
    fs = font(10 * ss)
    sw = d.textlength(sub, font=fs)
    d.text(((w - sw) / 2, 204 * ss), sub, font=fs, fill=INK_3)
    img = img.resize((164, 314), Image.LANCZOS)
    img.save(os.path.join(OUT, "welcome.bmp"))


def header():
    ss = 3
    w, h = 150 * ss, 57 * ss
    # The wizard's header strip is the light system colour; sit the mark on it.
    img = Image.new("RGB", (w, h), (255, 255, 255))
    m = mark(41 * ss)
    img.paste(m, (w - m.width - 10 * ss, (h - m.height) // 2), m)
    img = img.resize((150, 57), Image.LANCZOS)
    img.save(os.path.join(OUT, "header.bmp"))


if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    welcome()
    header()
    print("wrote", OUT)
