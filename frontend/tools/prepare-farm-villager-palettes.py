"""Derive two clothing palettes from the existing CC0 gardener's embedded texture."""
import colorsys
import io
import json
from pathlib import Path
import struct

from PIL import Image

ROOT = Path(__file__).resolve().parents[1] / 'public/games/token-farm/models/kaykit-gardener'
source = (ROOT / 'gardener.glb').read_bytes()
json_size = struct.unpack_from('<I', source, 12)[0]
manifest = json.loads(source[20:20 + json_size])
view = manifest['bufferViews'][manifest['images'][0]['bufferView']]
start = 28 + json_size + view.get('byteOffset', 0)
image = Image.open(io.BytesIO(source[start:start + view['byteLength']])).convert('RGB')
for role, hue, saturation in [('merchant', .055, .62), ('hostess', .24, .40)]:
    pixels = []
    for r, g, b in image.getdata():
        h, s, v = colorsys.rgb_to_hsv(r / 255, g / 255, b / 255)
        if .30 < h < .52 and s > .25:
            r, g, b = (round(c * 255) for c in colorsys.hsv_to_rgb(hue, saturation, min(1, v * .85 + .16)))
        pixels.append((r, g, b))
    result = Image.new('RGB', image.size)
    result.putdata(pixels)
    result.save(ROOT / f'{role}-palette.webp', lossless=True, method=6)
