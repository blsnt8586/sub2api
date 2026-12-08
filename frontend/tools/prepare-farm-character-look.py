"""Cut six generated character material tiles from the ignored local source sheet."""
from hashlib import sha256
from pathlib import Path
import json

from PIL import Image
import numpy as np


ROOT = Path(__file__).resolve().parents[2]
SOURCE = ROOT / 'output/imagegen/farm-character-faces/source.png'
OUT = ROOT / 'frontend/public/games/token-farm/models/kaykit-gardener/look'
NAMES = ('gardener-face', 'merchant-face', 'hostess-face', 'sage-linen', 'flax-linen', 'flower-cotton')


def digest(path):
    return sha256(path.read_bytes()).hexdigest()


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    sheet = Image.open(SOURCE).convert('RGB')
    files = []
    for index, name in enumerate(NAMES):
        x, y = index % 3, index // 3
        tile = sheet.crop((x * sheet.width // 3, y * sheet.height // 2,
                           (x + 1) * sheet.width // 3, (y + 1) * sheet.height // 2))
        if y == 0:
            rgb = np.asarray(tile).astype(float) / 255
            # Generated magenta varies slightly; estimate coverage and remove edge spill.
            spill = np.minimum(rgb[:, :, 0] - rgb[:, :, 1], rgb[:, :, 2] - rgb[:, :, 1])
            raw = np.clip(1 - spill, .001, 1)
            alpha = np.clip((raw - .16) / .84, 0, 1)
            clean = np.clip((rgb - (1 - raw[:, :, None]) * [1, 0, 1]) / raw[:, :, None], 0, 1)
            tile = Image.fromarray(np.rint(np.dstack((clean, alpha)) * 255).astype('uint8'))
        tile = tile.resize((256, 256), Image.Resampling.LANCZOS)
        path = OUT / f'{name}.webp'
        tile.save(path, 'WEBP', quality=90, method=6)
        files.append({'path': path.name, 'bytes': path.stat().st_size, 'sha256': digest(path)})
    prompt = ROOT / 'output/imagegen/farm-character-faces/prompt.txt'
    (OUT / 'prompt.txt').write_text(prompt.read_text())
    (OUT / 'manifest.json').write_text(json.dumps({
        'provenance': 'AI-generated project artwork, not third-party licensed artwork',
        'provider': 'Gugugaga', 'model': 'gpt-image-2.6', 'date': '2026-11-17',
        'requested_size': '1536x1024', 'actual_size': list(sheet.size), 'quality': 'high',
        'source': str(SOURCE.relative_to(ROOT)), 'source_sha256': digest(SOURCE),
        'prompt': 'prompt.txt', 'prompt_sha256': digest(prompt),
        'processing': '3x2 crops, magenta background extraction and edge unmixing on face decals, 256px WebP quality 90',
        'script': 'frontend/tools/prepare-farm-character-look.py', 'files': files,
    }, indent=2) + '\n')
    print(f'{len(files)} look textures, {sum(item["bytes"] for item in files)} bytes')


if __name__ == '__main__':
    main()
