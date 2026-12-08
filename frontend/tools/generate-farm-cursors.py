"""Create browser-native cursors from the existing licensed farm tool renders.

Run from any directory: python frontend/tools/generate-farm-cursors.py
Requires Pillow only at asset preparation time; the app serves the PNGs directly.
"""

import hashlib
import json
from pathlib import Path

from PIL import Image, ImageDraw

TOOLS = ("plant", "water", "weed", "tend", "fertilize", "harvest", "clear", "upgrade")
ROOT = Path(__file__).resolve().parents[1] / "public/games/token-farm/tools"
OUTPUT = ROOT / "cursors"


def main():
    OUTPUT.mkdir(exist_ok=True)
    files = []
    for tool in TOOLS:
        with Image.open(ROOT / f"{tool}.webp") as source:
            art = source.convert("RGBA")
            art = art.crop(art.getbbox())
            art.thumbnail((36, 38), Image.Resampling.LANCZOS)
            cursor = Image.new("RGBA", (48, 48))
            cursor.alpha_composite(art, (10 + (36 - art.width) // 2, 9 + (38 - art.height) // 2))
            draw = ImageDraw.Draw(cursor)
            draw.polygon([(4, 4), (4, 19), (8, 15), (11, 22), (15, 20), (12, 14), (18, 14)], fill="#fffdf0", outline="#405e3e", width=1)
            path = OUTPUT / f"{tool}.png"
            cursor.save(path, optimize=True)
            files.append({"path": path.name, "derived_from": f"../{tool}.webp", "size": [48, 48], "hotspot": [4, 4], "bytes": path.stat().st_size, "sha256": hashlib.sha256(path.read_bytes()).hexdigest()})
    (OUTPUT / "manifest.json").write_text(json.dumps({"generated_by": "frontend/tools/generate-farm-cursors.py", "sources": "../manifest.json", "files": files}, indent=2) + "\n")


if __name__ == "__main__":
    main()
