#!/usr/bin/env python3
"""Brand consistency checks: tokens, SVGs, rasters, inventory.

Run from brand/:  python3 check.py
Standard library only. Exit 0 when everything passes.
"""

import json
import re
import struct
import sys
import xml.etree.ElementTree as ET
import zlib
from pathlib import Path

HERE = Path(__file__).resolve().parent
failures = []


def fail(msg):
    failures.append(msg)
    print(f"FAIL: {msg}")


HEX = re.compile(r"^#[0-9a-fA-F]{6}$")
SPARK_256 = "M128,32 C131,46 136,51 150,54 C136,57 131,62 128,76 C125,62 120,57 106,54 C120,51 125,46 128,32 Z"
SPARK_32 = "M16,8 C17,13 19,15 24,16 C19,17 17,19 16,24 C15,19 13,17 8,16 C13,15 15,13 16,8 Z"
EXPECTED_PNG = {
    "png/favicon-16x16.png": (16, 16),
    "png/favicon-32x32.png": (32, 32),
    "png/apple-touch-icon.png": (180, 180),
    "png/icon-192x192.png": (192, 192),
    "png/icon-512x512.png": (512, 512),
}


def decode_png(path):
    """Decode 8-bit non-interlaced RGB/RGBA PNG via stdlib. Returns
    (width, height, channels, rows) or None after recording failure."""
    data = path.read_bytes()
    if data[:8] != b"\x89PNG\r\n\x1a\n":
        fail(f"{path.name}: not a PNG")
        return None
    pos, idat = 8, b""
    meta = None
    while pos + 8 <= len(data):
        (ln,) = struct.unpack(">I", data[pos:pos + 4])
        typ = data[pos + 4:pos + 8]
        chunk = data[pos + 8:pos + 8 + ln]
        if typ == b"IHDR":
            meta = struct.unpack(">IIBBBBB", chunk)
        elif typ == b"IDAT":
            idat += chunk
        elif typ == b"IEND":
            break
        pos += 12 + ln
    if meta is None:
        fail(f"{path.name}: missing IHDR")
        return None
    w, h, bd, ct, _, _, inter = meta
    if bd != 8 or ct not in (2, 6) or inter != 0:
        fail(f"{path.name}: want 8-bit non-interlaced RGB/RGBA, "
             f"got depth={bd} color={ct} interlace={inter}")
        return None
    ch = 3 if ct == 2 else 4
    try:
        raw = zlib.decompress(idat)
    except zlib.error as exc:
        fail(f"{path.name}: IDAT corrupt: {exc}")
        return None
    stride = w * ch
    if len(raw) != h * (stride + 1):
        fail(f"{path.name}: unexpected scanline size")
        return None
    rows, prev, p = [], bytearray(stride), 0
    for _ in range(h):
        f = raw[p]
        p += 1
        cur = bytearray(raw[p:p + stride])
        p += stride
        if f == 1:
            for i in range(ch, stride):
                cur[i] = (cur[i] + cur[i - ch]) & 255
        elif f == 2:
            for i in range(stride):
                cur[i] = (cur[i] + prev[i]) & 255
        elif f == 3:
            for i in range(stride):
                a = cur[i - ch] if i >= ch else 0
                cur[i] = (cur[i] + ((a + prev[i]) >> 1)) & 255
        elif f == 4:
            for i in range(stride):
                a = cur[i - ch] if i >= ch else 0
                b = prev[i]
                c = prev[i - ch] if i >= ch else 0
                pp = a + b - c
                pa, pb, pc = abs(pp - a), abs(pp - b), abs(pp - c)
                pr = a if (pa <= pb and pa <= pc) else (b if pb <= pc else c)
                cur[i] = (cur[i] + pr) & 255
        elif f != 0:
            fail(f"{path.name}: bad filter {f}")
            return None
        rows.append(bytes(cur))
        prev = cur
    return w, h, ch, rows


def px(rows, ch, x, y):
    off = x * ch
    r = rows[y]
    if ch == 4:
        return r[off], r[off + 1], r[off + 2], r[off + 3]
    return r[off], r[off + 1], r[off + 2], 255


def near(pxv, hexwant, tol=40):
    want = tuple(int(hexwant[i:i + 2], 16) for i in (1, 3, 5))
    return all(abs(a - b) <= tol for a, b in zip(pxv[:3], want))


# 1. tokens.json schema.
tokens_path = HERE / "tokens.json"
try:
    tokens = json.loads(tokens_path.read_text(encoding="utf-8"))
except (OSError, ValueError) as exc:
    fail(f"tokens.json unreadable: {exc}")
    tokens = {}
palette = set()


def collect_colors(node, trail="color"):
    if isinstance(node, dict):
        for key, value in node.items():
            collect_colors(value, f"{trail}.{key}")
    elif isinstance(node, str):
        if HEX.match(node):
            palette.add(node.upper())
        else:
            fail(f"tokens.json {trail} is not #rrggbb: {node!r}")


if tokens.get("version") != 1:
    fail("tokens.json version must be 1")
for section in ("color", "font", "radius", "assets"):
    if section not in tokens:
        fail(f"tokens.json missing section: {section}")
if isinstance(tokens.get("color"), dict):
    collect_colors(tokens["color"])
palette.add("#FFFFFF")
for fam in ("display", "sans", "mono"):
    fonts = (tokens.get("font") or {}).get(fam)
    if not isinstance(fonts, list) or not fonts or not all(isinstance(f, str) for f in fonts):
        fail(f"tokens.json font.{fam} must be a non-empty string list")
for key, value in (tokens.get("radius") or {}).items():
    if not isinstance(value, int):
        fail(f"tokens.json radius.{key} must be an int")
asset_paths = []
assets = tokens.get("assets") or {}
for key, value in assets.items():
    if key == "png" and isinstance(value, dict):
        asset_paths.extend(value.values())
    elif isinstance(value, str):
        asset_paths.append(value)
for rel in asset_paths:
    if not (HERE / rel).is_file():
        fail(f"tokens.json assets entry missing on disk: {rel}")

# 2. SVGs: well-formed, standalone, viewBox, no external refs.
svg_files = sorted((HERE / "svg").glob("*.svg")) if (HERE / "svg").is_dir() else []
if not svg_files:
    fail("svg/ has no masters")
for svg in svg_files:
    text = svg.read_text(encoding="utf-8")
    try:
        root = ET.fromstring(text)
    except ET.ParseError as exc:
        fail(f"{svg.name}: XML parse error: {exc}")
        continue
    if not root.tag.endswith("svg"):
        fail(f"{svg.name}: root is not <svg>")
    if not root.get("viewBox"):
        fail(f"{svg.name}: missing viewBox")
    if not (root.get("width") and root.get("height")):
        fail(f"{svg.name}: missing width/height")
    standalone = text.replace('xmlns="http://www.w3.org/2000/svg"', "")
    for bad in ("http://", "https://", "<image", "foreignObject", "href="):
        if bad in standalone:
            fail(f"{svg.name}: forbidden external content: {bad}")
    for fill in re.findall(r'fill="([^"]+)"', text):
        if fill in ("currentColor", "none"):
            continue
        if not HEX.match(fill):
            fail(f"{svg.name}: malformed fill: {fill!r}")
        elif fill.upper() not in palette:
            fail(f"{svg.name}: fill {fill} not in tokens.json palette")

# 3. Shared geometry stays identical across masters.
masters_256 = ["mark.svg", "mark-mono.svg", "lockup-horizontal.svg",
               "lockup-stacked.svg", "icon.svg"]
for name in masters_256:
    path = HERE / "svg" / name
    if path.is_file() and SPARK_256 not in path.read_text(encoding="utf-8"):
        fail(f"{name}: 256-master spark path diverged")
for name in ("mark-flat.svg", "favicon.svg"):
    path = HERE / "svg" / name
    if path.is_file() and SPARK_32 not in path.read_text(encoding="utf-8"):
        fail(f"{name}: 32-master spark path diverged")

# 4. Rasters: exact sizes AND pixel content (catches baked-bg / tiny renders).
for rel, (want_w, want_h) in EXPECTED_PNG.items():
    path = HERE / rel
    if not path.is_file():
        fail(f"missing raster: {rel} (run export.py)")
        continue
    got = decode_png(path)
    if got is None:
        continue
    w, h, ch, rows = got
    if (w, h) != (want_w, want_h):
        fail(f"{rel}: is {w}x{h}, want {want_w}x{want_h}")
        continue
    opaque = sum(1 for row in rows for x in range(w)
                 if (row[x * ch + 3] if ch == 4 else 255) >= 128)
    if opaque / (w * h) < 0.4:
        fail(f"{rel}: only {opaque}/{w * h} opaque pixels (mis-scaled render?)")
    c = px(rows, ch, w // 2, h // 2)
    if not near(c, "#EE5B25"):
        fail(f"{rel}: heart {c[:3]} is not ember")
    corners = [px(rows, ch, 0, 0), px(rows, ch, w - 1, 0),
               px(rows, ch, 0, h - 1), px(rows, ch, w - 1, h - 1)]
    if "apple-touch" in rel:
        for cn in corners:
            if cn[3] != 255 or not near(cn, "#141B29"):
                fail(f"{rel}: corner {cn} is not opaque ink")
    else:
        for cn in corners:
            if cn[3] >= 128:
                fail(f"{rel}: corner {cn} is not transparent")
ico = HERE / "png" / "favicon.ico"
if not ico.is_file():
    fail("missing raster: png/favicon.ico (run export.py)")
else:
    data = ico.read_bytes()
    if data[:4] != b"\x00\x00\x01\x00":
        fail("png/favicon.ico: bad ICO magic")
    else:
        (count,) = struct.unpack("<H", data[4:6])
        seen = set()
        for i in range(count):
            entry = data[6 + i * 16:6 + (i + 1) * 16]
            sw, sh, _, _, _, _, nb, off = struct.unpack("<BBBBHHII", entry)
            size = sw if sw else 256
            blob = data[off:off + nb]
            if blob[:8] != b"\x89PNG\r\n\x1a\n":
                fail(f"png/favicon.ico: entry {size} is not PNG-compressed")
                continue
            (ew, eh) = struct.unpack(">II", blob[16:24])
            if (ew, eh) != (size, size):
                fail(f"png/favicon.ico: entry claims {size}, PNG is {ew}x{eh}")
            seen.add(size)
        for size in (16, 32, 48):
            if size not in seen:
                fail(f"png/favicon.ico: missing {size}x{size} entry")

# 5. README inventory mentions every shipped file.
readme = (HERE / "README.md").read_text(encoding="utf-8")
for path in svg_files:
    if path.name not in readme and f"svg/{path.name}" not in readme:
        fail(f"README.md does not inventory svg/{path.name}")
for rel in list(EXPECTED_PNG) + ["png/favicon.ico"]:
    if Path(rel).name not in readme:
        fail(f"README.md does not inventory {rel}")
for name in ("tokens.json", "USAGE.md", "preview.html", "export.py", "check.py"):
    if name not in readme:
        fail(f"README.md does not inventory {name}")

# 6. preview.html exists and references every master + tokens.json.
preview = HERE / "preview.html"
if not preview.is_file():
    fail("missing preview.html")
else:
    text = preview.read_text(encoding="utf-8")
    for svg in svg_files:
        if svg.name not in text:
            fail(f"preview.html does not show {svg.name}")
    if "tokens.json" not in text:
        fail("preview.html does not reference tokens.json")

if failures:
    print(f"\n{len(failures)} failure(s)")
    sys.exit(1)
print(f"OK: tokens, {len(svg_files)} SVGs, {len(EXPECTED_PNG) + 1} rasters, inventory")
