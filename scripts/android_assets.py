"""Prepares Android resources from the shared project assets.

  - Vazirmatn (woff2 from the frontend) -> res/font/*.ttf
  - launcher icons (from build/appicon.png) -> res/mipmap-*/
  - xterm.js + addons (from frontend/node_modules) -> assets/term/

Needs Python with Pillow, fontTools and brotli, and `npm install` done in
frontend/. Run: python scripts/android_assets.py
"""
import os
import shutil

from fontTools.ttLib import TTFont
from PIL import Image

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
APP = os.path.join(ROOT, "android", "app", "src", "main")
RES = os.path.join(APP, "res")
GROUND = (15, 15, 15, 255)


def fonts():
    out = os.path.join(RES, "font")
    os.makedirs(out, exist_ok=True)
    src = os.path.join(ROOT, "frontend", "src", "assets", "fonts")
    for weight in ("Regular", "Medium", "Bold"):
        f = TTFont(os.path.join(src, f"Vazirmatn-{weight}.woff2"))
        f.flavor = None
        f.save(os.path.join(out, f"vazirmatn_{weight.lower()}.ttf"))


def icons():
    icon = Image.open(os.path.join(ROOT, "build", "appicon.png")).convert("RGBA")
    legacy = {"mdpi": 48, "hdpi": 72, "xhdpi": 96, "xxhdpi": 144, "xxxhdpi": 192}
    for d, px in legacy.items():
        folder = os.path.join(RES, f"mipmap-{d}")
        os.makedirs(folder, exist_ok=True)
        img = icon.resize((px, px), Image.LANCZOS)
        img.save(os.path.join(folder, "ic_launcher.png"))
        # round variant: same tile clipped to a circle
        mask = Image.new("L", (px * 4, px * 4), 0)
        from PIL import ImageDraw

        ImageDraw.Draw(mask).ellipse((0, 0, px * 4 - 1, px * 4 - 1), fill=255)
        mask = mask.resize((px, px), Image.LANCZOS)
        rnd = Image.new("RGBA", (px, px), (0, 0, 0, 0))
        rnd.paste(img, (0, 0), mask)
        rnd.save(os.path.join(folder, "ic_launcher_round.png"))
        # adaptive foreground: 108dp canvas, artwork inside the 72dp safe zone
        fg = int(px * 108 / 48)
        art = int(fg * 0.62)
        layer = Image.new("RGBA", (fg, fg), (0, 0, 0, 0))
        tile = icon.resize((art, art), Image.LANCZOS)
        layer.paste(tile, ((fg - art) // 2, (fg - art) // 2), tile)
        layer.save(os.path.join(folder, "ic_launcher_foreground.png"))


def terminal():
    out = os.path.join(APP, "assets", "term")
    os.makedirs(out, exist_ok=True)
    nm = os.path.join(ROOT, "frontend", "node_modules", "@xterm")
    shutil.copy(os.path.join(nm, "xterm", "lib", "xterm.js"), out)
    shutil.copy(os.path.join(nm, "xterm", "css", "xterm.css"), out)
    shutil.copy(os.path.join(nm, "addon-fit", "lib", "addon-fit.js"), out)
    shutil.copy(os.path.join(nm, "addon-unicode11", "lib", "addon-unicode11.js"), out)


if __name__ == "__main__":
    fonts()
    icons()
    terminal()
    print("android assets ready")
