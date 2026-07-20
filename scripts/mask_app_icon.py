#!/usr/bin/env python3
"""弧形方塊以外去背，並產生 AppIcon.png / AppIcon.icns。"""

from __future__ import annotations

import shutil
import subprocess
import sys
from collections import deque
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
ASSETS = ROOT / "assets"


def _import_pillow():
    try:
        from PIL import Image  # type: ignore

        return Image
    except ImportError:
        venv_python = ROOT / ".build/icon-venv/bin/python3"
        if venv_python.exists():
            subprocess.run(
                [str(venv_python), str(Path(__file__).resolve())],
                check=True,
            )
            raise SystemExit(0)
        raise SystemExit("需要 Pillow：python3 -m venv .build/icon-venv && pip install Pillow")


def mask_outside_squircle(Image, source: Path, destination: Path) -> None:
    img = Image.open(source).convert("RGBA")
    width, height = img.size
    px = img.load()

    def is_outer_bg(r: int, g: int, b: int) -> bool:
        return r >= 248 and g >= 248 and b >= 248

    visited = [[False] * width for _ in range(height)]
    queue: deque[tuple[int, int]] = deque()
    for x, y in ((0, 0), (width - 1, 0), (0, height - 1), (width - 1, height - 1)):
        r, g, b, _ = px[x, y]
        if is_outer_bg(r, g, b):
            visited[y][x] = True
            queue.append((x, y))

    while queue:
        x, y = queue.popleft()
        r, g, b, _ = px[x, y]
        px[x, y] = (r, g, b, 0)
        for nx, ny in ((x - 1, y), (x + 1, y), (x, y - 1), (x, y + 1)):
            if 0 <= nx < width and 0 <= ny < height and not visited[ny][nx]:
                r, g, b, _ = px[nx, ny]
                if is_outer_bg(r, g, b):
                    visited[ny][nx] = True
                    queue.append((nx, ny))

    destination.parent.mkdir(parents=True, exist_ok=True)
    img.save(destination)


def build_icns(Image, masked_png: Path, icns_path: Path) -> None:
    icon = Image.open(masked_png).convert("RGBA")
    bg = Image.new("RGBA", icon.size, (242, 247, 253, 255))
    flat_path = ASSETS / ".AppIcon-flat.png"
    iconset = ASSETS / ".AppIcon.iconset"
    try:
        Image.alpha_composite(bg, icon).convert("RGB").save(flat_path)
        if iconset.exists():
            shutil.rmtree(iconset)
        iconset.mkdir()

        sizes = (
            (16, "icon_16x16.png"),
            (32, "icon_16x16@2x.png"),
            (32, "icon_32x32.png"),
            (64, "icon_32x32@2x.png"),
            (128, "icon_128x128.png"),
            (256, "icon_128x128@2x.png"),
            (256, "icon_256x256.png"),
            (512, "icon_256x256@2x.png"),
            (512, "icon_512x512.png"),
            (1024, "icon_512x512@2x.png"),
        )
        for size, name in sizes:
            subprocess.run(
                ["sips", "-z", str(size), str(size), str(flat_path), "--out", str(iconset / name)],
                check=True,
                stdout=subprocess.DEVNULL,
            )
        subprocess.run(["iconutil", "-c", "icns", str(iconset), "-o", str(icns_path)], check=True)
    finally:
        flat_path.unlink(missing_ok=True)
        if iconset.exists():
            shutil.rmtree(iconset)


def main() -> None:
    Image = _import_pillow()
    source = ASSETS / "AppIcon-source.png"
    if not source.exists():
        source = ASSETS / "AppIcon.png"
    if not source.exists():
        raise SystemExit(f"找不到 icon 來源：{source}")

    masked = ASSETS / "AppIcon.png"
    window = ASSETS / "AppIcon-window.png"
    icns = ASSETS / "AppIcon.icns"

    print(f"弧形方塊外去背：{source.name} -> {masked.name}")
    mask_outside_squircle(Image, source, masked)
    shutil.copy2(masked, window)
    build_icns(Image, masked, icns)
    print(f"完成：{masked.name}, {window.name}, {icns.name}")


if __name__ == "__main__":
    main()
