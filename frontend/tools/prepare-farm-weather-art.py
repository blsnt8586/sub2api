"""Prepare the locally generated weather sheet; Pillow/numpy are build-time only."""
from pathlib import Path
import hashlib
import json
import numpy as np
from PIL import Image

ROOT = Path(__file__).resolve().parents[2]
SOURCE = ROOT / 'output/imagegen/farm-weather-hud/source.png'
PROMPT = ROOT / 'output/imagegen/farm-weather-hud/prompt.txt'
DEST = ROOT / 'frontend/public/games/token-farm/weather'
NAMES = ['sunny', 'partly-cloudy', 'cloudy', 'fog', 'drizzle', 'rain', 'thunderstorm', 'windy']


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    DEST.mkdir(parents=True, exist_ok=True)
    sheet = Image.open(SOURCE).convert('RGB')
    entries = []
    preview = Image.new('RGB', (8 * 192, 2 * 192))
    for i, name in enumerate(NAMES):
        col, row = i % 4, i // 4
        tile = sheet.crop((col * sheet.width // 4, row * sheet.height // 2,
                           (col + 1) * sheet.width // 4, (row + 1) * sheet.height // 2))
        rgb = np.asarray(tile).astype(float) / 255
        # Remove magenta and unmix it from soft edge pixels instead of leaving a pink fringe.
        spill = np.minimum(rgb[:, :, 0] - rgb[:, :, 1], rgb[:, :, 2] - rgb[:, :, 1])
        raw_alpha = np.clip(1 - spill, .001, 1)
        alpha = np.clip((raw_alpha - .20) / .80, 0, 1)
        alpha[alpha < .045] = 0
        clean = np.clip((rgb - (1 - raw_alpha[:, :, None]) * [1, 0, 1]) /
                        raw_alpha[:, :, None], 0, 1)
        rgba = np.dstack((clean, alpha))
        cutout = Image.fromarray(np.rint(rgba * 255).astype('uint8'))
        bounds = cutout.getchannel('A').point(lambda v: 255 if v > 20 else 0).getbbox()
        if bounds is None:
            raise ValueError(f'Empty weather image: {name}')
        cutout = cutout.crop(bounds)
        cutout.thumbnail((172, 172), Image.Resampling.LANCZOS)
        final = Image.new('RGBA', (192, 192))
        final.alpha_composite(cutout, ((192 - cutout.width) // 2, (192 - cutout.height) // 2))
        path = DEST / f'{name}.webp'
        final.save(path, 'WEBP', quality=92, method=6)
        entries.append({'id': name, 'file': path.name, 'bytes': path.stat().st_size, 'sha256': digest(path)})
        for y, color in enumerate(['#f7f4e8', '#27342c']):
            panel = Image.new('RGBA', (192, 192), color)
            panel.alpha_composite(final)
            preview.paste(panel.convert('RGB'), (i * 192, y * 192))
    preview.save(SOURCE.parent / 'cutouts-preview.png')
    (DEST / 'prompt.txt').write_text(PROMPT.read_text())
    manifest = {
        'provenance': 'AI-generated project artwork, not third-party licensed artwork',
        'provider': 'Gugugaga', 'model': 'gpt-image-2.6', 'date': '2026-11-17',
        'requested_size': '1536x1024', 'actual_size': list(sheet.size), 'quality': 'high',
        'source': str(SOURCE.relative_to(ROOT)), 'source_sha256': digest(SOURCE),
        'prompt': 'prompt.txt', 'prompt_sha256': digest(PROMPT),
        'processing': '4x2 cell crops, magenta alpha extraction and edge unmixing, centered 192px RGBA, WebP quality 92',
        'script': 'frontend/tools/prepare-farm-weather-art.py', 'assets': entries,
    }
    (DEST / 'manifest.json').write_text(json.dumps(manifest, indent=2) + '\n')
    print(f'{len(entries)} assets, {sum(e["bytes"] for e in entries)} bytes; preview: {SOURCE.parent / "cutouts-preview.png"}')


if __name__ == '__main__':
    main()
