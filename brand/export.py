#!/usr/bin/env python3
"""Export PNG/ICO rasters from the SVG masters. Never hand-draw rasters.

Run from brand/:  python3 export.py
Needs macOS `sips` for SVG rasterization and Pillow for ICO export plus
render self-checks. Regenerates png/ from svg/.

(Do NOT use qlmanage thumbnails here: qlmanage bakes a white background and
mis-scales small-viewBox SVGs. sips preserves alpha and scale exactly.)
"""

import shutil
import struct
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
SVG = HERE / "svg"
PNG = HERE / "png"

# (source svg, pixel size, output name, flatten_on)
# flatten_on: None keeps alpha; a hex color flattens (apple-touch must be opaque).
RENDERS = [
    ("mark-flat.svg", 16, "favicon-16x16.png", None),
    ("mark-flat.svg", 32, "favicon-32x32.png", None),
    ("mark-flat.svg", 180, "apple-touch-icon.png", "#141B29"),
    ("icon.svg", 192, "icon-192x192.png", None),
    ("icon.svg", 512, "icon-512x512.png", None),
]
ICO_SIZES = (16, 32, 48)

try:
    from PIL import Image
except ImportError:
    print("PILLOW MISSING: pip install pillow, then re-run export.py", file=sys.stderr)
    sys.exit(1)


def png_size(path):
    with open(path, "rb") as fh:
        header = fh.read(26)
    if header[:8] != b"\x89PNG\r\n\x1a\n":
        raise ValueError(f"not a PNG: {path}")
    return struct.unpack(">II", header[16:24])


def close_enough(px, want_hex, tol=30):
    want = tuple(int(want_hex[i:i + 2], 16) for i in (1, 3, 5))
    return all(abs(a - b) <= tol for a, b in zip(px[:3], want))


def rasterize(svg_path, size, out_path, flatten_on=None):
    """Render square SVG to an exact-size PNG via sips, then self-check."""
    if not shutil.which("sips"):
        raise RuntimeError("sips not found (macOS required to regenerate rasters)")
    subprocess.run(
        ["sips", "-s", "format", "png", "-z", str(size), str(size),
         str(svg_path), "--out", str(out_path)],
        check=True, capture_output=True,
    )
    if png_size(out_path) != (size, size):
        raise RuntimeError(f"{out_path.name}: wrong pixel size")
    img = Image.open(out_path).convert("RGBA")
    if flatten_on:
        img = Image.alpha_composite(
            Image.new("RGBA", img.size, flatten_on + "FF"), img).convert("RGB")
        img.save(out_path)
        img = img.convert("RGBA")
    # Self-checks: transparent corners (unless flattened), ember heart, ink field.
    c = size // 2
    corner = img.getpixel((0, 0))
    heart = img.getpixel((c, c))
    field = img.getpixel((size * 5 // 32, c))
    if flatten_on:
        if corner[3] != 255 or not close_enough(corner, flatten_on):
            raise RuntimeError(f"{out_path.name}: flatten failed: {corner}")
    elif corner[3] >= 128:
        raise RuntimeError(f"{out_path.name}: corner not transparent: {corner}")
    if not close_enough(heart, "#EE5B25"):
        raise RuntimeError(f"{out_path.name}: heart not ember: {heart}")
    if not close_enough(field, "#141B29"):
        raise RuntimeError(f"{out_path.name}: field not ink: {field}")
    print(f"wrote {out_path.name} ({size}x{size})")


def main():
    import tempfile
    PNG.mkdir(exist_ok=True)
    for src, size, name, flatten_on in RENDERS:
        rasterize(SVG / src, size, PNG / name, flatten_on)
    with tempfile.TemporaryDirectory() as tmp:
        sizes = sorted(ICO_SIZES, reverse=True)
        biggest = None
        for size in sizes:
            png = Path(tmp) / f"flat-{size}.png"
            rasterize(SVG / "mark-flat.svg", size, png)
            if biggest is None:
                biggest = Image.open(png).convert("RGBA")
        ico_path = PNG / "favicon.ico"
        biggest.save(ico_path, sizes=[(s, s) for s in ICO_SIZES])
    print(f"wrote {ico_path.name} ({'/'.join(map(str, ICO_SIZES))})")


if __name__ == "__main__":
    main()
