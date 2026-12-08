# Farm native mouse cursors

These 48 x 48 PNGs derive from the existing local tool renders in `../` and add a project-authored pointer at hotspot `(4, 4)`. The browser draws the cursor independently of Vue and the WebGL frame rate. No animated DOM image follows the pointer.

Rebuild with `python frontend/tools/generate-farm-cursors.py` from the repository root (Pillow required for preparation only). Sizes, derivations and SHA-256 values are in `manifest.json`. Original model authors, licenses and links are retained in `../manifest.json` and `../../README.md`; the hand rake and spray bottle keep their existing CC BY 3.0 attribution.
