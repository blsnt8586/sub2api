"""Pack the commissioned image plates as offline material and environment maps."""

import hashlib
import json
from pathlib import Path

import cv2

DEST = Path(__file__).resolve().parent / "cantabile"
SOURCE = DEST.parents[3] / "output/imagegen/astra-cantabile"


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def pack():
    DEST.mkdir(exist_ok=True)
    sources = {
        "source": "Original generated artwork, Gugugaga gpt-image-2.6, high, PNG",
        "processing": "prepare_cantabile.py: WebP 97, no crop. Lacquer is an enamel material. Other assets are environment and reflection maps.",
        "images": {},
    }
    for name in ["trial", "sets"]:
        for job in map(json.loads, (SOURCE / (name + ".jsonl")).read_text().splitlines()):
            file = SOURCE / job["out"]
            pixels = cv2.imread(str(file))
            dest = DEST / (file.stem + ".webp")
            if not cv2.imwrite(str(dest), pixels, [cv2.IMWRITE_WEBP_QUALITY, 97]):
                raise OSError(dest)
            sources["images"][dest.name] = dict(
                request=job["size"],
                dimensions=pixels.shape[1::-1],
                png_sha256=digest(file),
                webp_sha256=digest(dest),
            )
    (DEST / "sources.json").write_text(json.dumps(sources, indent=2) + "\n")


if __name__ == "__main__":
    pack()
