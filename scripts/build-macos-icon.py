#!/usr/bin/env python3
"""Generate macOS HIG-compliant AppIcon.icns from the master 1024x1024 iOS AppIcon.

Produces a centered 824x824 continuous-curvature squircle on a 1024x1024 transparent
canvas with a subtle border and soft drop shadow so white-background icons sit cleanly
alongside native macOS apps (System Settings, Finder, Login Items, Privacy & Security).
"""

from __future__ import annotations

import math
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

from PIL import Image, ImageChops, ImageDraw, ImageFilter


ICONSET_SPECS = [
    ("icon_16x16.png", 16),
    ("icon_16x16@2x.png", 32),
    ("icon_32x32.png", 32),
    ("icon_32x32@2x.png", 64),
    ("icon_128x128.png", 128),
    ("icon_128x128@2x.png", 256),
    ("icon_256x256.png", 256),
    ("icon_256x256@2x.png", 512),
    ("icon_512x512.png", 512),
    ("icon_512x512@2x.png", 1024),
]


def build_squircle_mask(size: int, exponent: float = 5.0, supersample: int = 4) -> Image.Image:
    """Create a smooth anti-aliased Apple-style superellipse (squircle) mask."""
    hi = size * supersample
    half = hi / 2.0
    # Draw in a downsampled coordinate grid via pixel buffer for clean continuous curvature.
    # At 1024 * 2 = 2048 this is fast (~0.3s) and visually razor-sharp.
    ss = min(supersample, 2)
    w = size * ss
    c = (w - 1) / 2.0
    r = w / 2.0 - 0.5
    inv_r = 1.0 / r
    mask = Image.new("L", (w, w), 0)
    px = mask.load()
    # Precompute |x|^p values for speed.
    xp = [abs((x - c) * inv_r) ** exponent for x in range(w)]
    # Soft 1.2-pixel transition band around the contour for crisp AA.
    band = 1.2 * exponent * inv_r
    for y in range(w):
        yp = xp[y]
        row_thresh = 1.0 - yp
        for x in range(w):
            v = xp[x] + yp
            if v <= 1.0 - band:
                px[x, y] = 255
            elif v < 1.0 + band:
                t = (1.0 + band - v) / (2.0 * band)
                px[x, y] = max(0, min(255, int(round(t * 255.0))))
    return mask.resize((size, size), Image.Resampling.LANCZOS)


def compose_macos_master_icon(src_png: Path) -> Image.Image:
    """Compose a 1024x1024 macOS HIG icon with squircle mask, soft shadow, and hairline stroke."""
    canvas_size = 1024
    # Apple macOS HIG standard glyph tile size is 824x824 centered on 1024x1024 (100px margin).
    tile_size = 824
    offset = (canvas_size - tile_size) // 2

    src = Image.open(src_png).convert("RGBA")
    if src.size != (tile_size, tile_size):
        src = src.resize((tile_size, tile_size), Image.Resampling.LANCZOS)

    mask = build_squircle_mask(tile_size, exponent=5.0, supersample=2)

    # Apply squircle alpha mask to artwork.
    tile = Image.new("RGBA", (tile_size, tile_size), (255, 255, 255, 0))
    tile.paste(src, (0, 0), mask)

    # Create subtle hairline inner/outer border so the white tile stays distinct on light surfaces
    # (like macOS System Settings -> Privacy & Security -> App Management).
    inner_mask = build_squircle_mask(tile_size - 4, exponent=5.0, supersample=2)
    inner_padded = Image.new("L", (tile_size, tile_size), 0)
    inner_padded.paste(inner_mask, (2, 2))
    ring_alpha = ImageChops.subtract(mask, inner_padded)
    # Soft neutral border (#000000 at ~10% opacity).
    ring_alpha = ring_alpha.point(lambda a: int(round(a * 0.10)))
    ring_layer = Image.new("RGBA", (tile_size, tile_size), (0, 0, 0, 255))
    ring_layer.putalpha(ring_alpha)
    tile = Image.alpha_composite(tile, ring_layer)

    # Soft macOS ambient + key drop shadow beneath the tile.
    canvas = Image.new("RGBA", (canvas_size, canvas_size), (0, 0, 0, 0))

    shadow_alpha = Image.new("L", (canvas_size, canvas_size), 0)
    shadow_alpha.paste(mask, (offset, offset + 12))
    shadow_alpha = shadow_alpha.filter(ImageFilter.GaussianBlur(radius=18))
    shadow_alpha = shadow_alpha.point(lambda a: int(round(a * 0.22)))
    shadow_layer = Image.new("RGBA", (canvas_size, canvas_size), (0, 0, 0, 255))
    shadow_layer.putalpha(shadow_alpha)
    canvas = Image.alpha_composite(canvas, shadow_layer)

    ambient_alpha = Image.new("L", (canvas_size, canvas_size), 0)
    ambient_alpha.paste(mask, (offset, offset + 2))
    ambient_alpha = ambient_alpha.filter(ImageFilter.GaussianBlur(radius=5))
    ambient_alpha = ambient_alpha.point(lambda a: int(round(a * 0.12)))
    ambient_layer = Image.new("RGBA", (canvas_size, canvas_size), (0, 0, 0, 255))
    ambient_layer.putalpha(ambient_alpha)
    canvas = Image.alpha_composite(canvas, ambient_layer)

    tile_layer = Image.new("RGBA", (canvas_size, canvas_size), (0, 0, 0, 0))
    tile_layer.paste(tile, (offset, offset))
    canvas = Image.alpha_composite(canvas, tile_layer)

    return canvas


def main() -> int:
    repo_root = Path(__file__).resolve().parent.parent
    src_png = (
        Path(sys.argv[1])
        if len(sys.argv) >= 2
        else repo_root / "ios/Multigravity/Assets.xcassets/AppIcon.appiconset/AppIcon-1024.png"
    )
    out_icns = (
        Path(sys.argv[2])
        if len(sys.argv) >= 3
        else repo_root / "internal/macosapp/AppIcon.icns"
    )
    preview_png = Path(sys.argv[3]) if len(sys.argv) >= 4 else None

    if not src_png.is_file():
        print(f"ERROR: source icon not found: {src_png}", file=sys.stderr)
        return 1
    if shutil.which("iconutil") is None:
        print("ERROR: macOS 'iconutil' command not found", file=sys.stderr)
        return 1

    master = compose_macos_master_icon(src_png)
    if preview_png is not None:
        preview_png.parent.mkdir(parents=True, exist_ok=True)
        master.save(preview_png, format="PNG")

    out_icns.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="ange-gravity-icon-") as tmpdir:
        iconset_dir = Path(tmpdir) / "AppIcon.iconset"
        iconset_dir.mkdir()
        for filename, dim in ICONSET_SPECS:
            resized = (
                master
                if dim == master.size[0]
                else master.resize((dim, dim), Image.Resampling.LANCZOS)
            )
            resized.save(iconset_dir / filename, format="PNG", optimize=True)

        tmp_icns = out_icns.with_name(f".{out_icns.stem}.tmp.icns")
        subprocess.run(
            ["iconutil", "-c", "icns", "-o", str(tmp_icns), str(iconset_dir)],
            check=True,
        )
        os.replace(tmp_icns, out_icns)

    size_kb = out_icns.stat().st_size / 1024.0
    print(f"Generated {out_icns} ({size_kb:.1f} KiB)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
