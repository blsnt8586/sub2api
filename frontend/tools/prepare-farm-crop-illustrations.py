#!/usr/bin/env python3
"""Prepare generated inventory art; no network or player data access.

Requires Pillow and numpy. Defaults write to ignored staging output. Pass
--output frontend/public/games/token-farm only after reviewing the contact sheets.
"""
import argparse
from datetime import date
import hashlib
import json
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[2]
DEFAULT = ROOT / 'output/imagegen/farm-crop-illustrations'


def sha256(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def prepare(source):
    image = Image.open(source).convert('RGB')
    pixels = np.asarray(image).astype(np.int16)
    border = np.concatenate([pixels[0], pixels[-1], pixels[:, 0], pixels[:, -1]])
    background = np.median(border, axis=0)
    distance = np.max(np.abs(pixels - background), axis=2)
    # Only erase background connected to the canvas edge. Global color keying
    # would punch holes in ivory roots, petals and vegetable highlights.
    mask = Image.fromarray(np.where(distance <= 20, 255, 0).astype('uint8')).copy()
    edge = ([(x, 0) for x in range(image.width)]
            + [(x, image.height - 1) for x in range(image.width)]
            + [(0, y) for y in range(image.height)]
            + [(image.width - 1, y) for y in range(image.height)])
    for point in edge:
        if mask.getpixel(point) == 255:
            ImageDraw.floodfill(mask, point, 128)
    alpha = Image.fromarray(np.where(np.asarray(mask) == 128, 0, 255).astype('uint8'))
    bounds = alpha.getbbox()
    coverage = float((np.asarray(alpha) > 0).mean())
    if not bounds or not 0.08 < coverage < 0.90:
        raise ValueError(f'{source.name}: suspicious foreground coverage {coverage:.3f}; review source')
    rgba = image.convert('RGBA')
    rgba.putalpha(alpha)
    subject = rgba.crop(bounds)
    subject.thumbnail((286, 286), Image.Resampling.LANCZOS)
    result = Image.new('RGBA', (320, 320))
    result.alpha_composite(subject, ((320 - subject.width) // 2, (320 - subject.height) // 2))
    return result, {'background_rgb': background.tolist(), 'source_bounds': list(bounds),
                    'foreground_fraction': round(coverage, 4)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--source', type=Path, default=DEFAULT / 'sources')
    parser.add_argument('--prompts', type=Path, default=DEFAULT / 'prompts.jsonl')
    parser.add_argument('--output', type=Path, default=DEFAULT / 'prepared')
    args = parser.parse_args()
    rows = [json.loads(line) for line in args.prompts.read_text().splitlines() if line.strip()]
    ids = [Path(row['out']).name.removesuffix('-source.png') for row in rows]
    if len(set(ids)) != len(ids) or any('/' in row['out'] or '\\' in row['out'] for row in rows):
        raise ValueError('Expected unique source filenames')
    missing = [row['out'] for row in rows if not (args.source / row['out']).is_file()]
    if missing:
        raise FileNotFoundError(f'Missing source images: {missing}')
    args.output.mkdir(parents=True, exist_ok=True)
    assets = []
    for crop_id, row in zip(ids, rows):
        source = args.source / row['out']
        image, matte = prepare(source)
        target = args.output / f'{crop_id}.webp'
        image.save(target, quality=90, method=6)
        assets.append({'id': crop_id, 'file': target.name, 'sha256': sha256(target),
                       'bytes': target.stat().st_size, 'source': 'AI-generated botanical inventory illustration',
                       'source_file': row['out'], 'source_sha256': sha256(source),
                       'model': row['model'], 'size': list(image.size), 'matte': matte})
        print(f'Prepared {crop_id}: {target.stat().st_size} bytes', flush=True)
    manifest = {
        'date': date.today().isoformat(), 'ownership': 'AI-generated for this project using the user-authorized image API',
        'provider': 'https://gugugaga.bbroot.com/v1', 'model': 'gpt-image-2.6',
        'mode': 'imagegen skill CLI fallback', 'source_size': '1024x1024', 'quality': 'high',
        'prompts': 'crop-illustration-prompts.json',
        'generator': 'frontend/tools/prepare-farm-crop-illustrations.py',
        'processing': 'Edge-connected ivory background removal (RGB distance <=20); preserve enclosed pale details; crop to subject; fit 286px within transparent 320px; Lanczos; WebP quality90 method6',
        'assets': assets,
    }
    (args.output / 'crop-variety-manifest.json').write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + '\n')
    (args.output / 'crop-illustration-prompts.json').write_text(json.dumps({
        'date': manifest['date'], 'mode': manifest['mode'], 'provider': manifest['provider'],
        'model': manifest['model'], 'prompts': rows,
    }, ensure_ascii=False, indent=2) + '\n')
    print(f'Prepared {len(assets)} assets; total {sum(a["bytes"] for a in assets)} bytes')


if __name__ == '__main__':
    main()
