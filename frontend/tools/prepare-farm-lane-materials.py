"""Split the original AI textile sheet into independently loadable game textures."""
import hashlib
import json
from pathlib import Path
from PIL import Image

root = Path(__file__).resolve().parents[2]
source = root / 'output/imagegen/farm-lane-tailoring'
dest = root / 'frontend/public/games/token-farm/materials/village-lane'
dest.mkdir(parents=True, exist_ok=True)
digest = lambda path: hashlib.sha256(path.read_bytes()).hexdigest()
sheet = Image.open(source / 'materials.png').convert('RGB')
assert sheet.size == (1024, 1024)
files = []
for i, name in enumerate(['straw-coil', 'russet-tweed', 'indigo-daisy', 'teal-ticking']):
    x, y = (i % 2) * 512, (i // 2) * 512
    # Discard the central boundary pixels so the neighboring fabric cannot bleed into a mip.
    tile = sheet.crop((x + 4, y + 4, x + 508, y + 508)).resize((256, 256), Image.Resampling.LANCZOS)
    path = dest / f'{name}.webp'
    tile.save(path, quality=87, method=6)
    files.append(dict(path=path.name, bytes=path.stat().st_size, sha256=digest(path)))
(dest / 'manifest.json').write_text(json.dumps(dict(provenance='Original AI-generated project textiles; not part of the third-party model packs.', provider='Gugugaga', model='gpt-image-2.6', date='2026-11-20', quality='high', source='output/imagegen/farm-lane-tailoring/materials.png', source_sha256=digest(source / 'materials.png'), source_size=sheet.size, prompt=(source / 'prompt.txt').read_text().strip(), recipe='frontend/tools/prepare-farm-lane-materials.py', files=files), indent=2)+'\n')
