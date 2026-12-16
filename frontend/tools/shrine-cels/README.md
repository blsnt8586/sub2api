# Shrine expression cels

These lossless WebP strips are transparent overlays derived from the four original AI-generated eight-frame shrine sequences. Each strip contains three stacked 304 × 217 cels. From top to bottom they show the lowered gaze, the closed or relaxed eyes, and a change of mouth expression. The same closed pose occupies the first two slots for Gemini.

The cels were registered to the full-resolution portraits using local image features, then cropped and feathered around the eyes and mouth. The source pose indices are zero-based.

| Portrait | Lowered gaze | Relaxed eyes | Mouth |
| --- | --- | --- | --- |
| GPT | 1 | 6 | 3 |
| Claude | 6 | 7 | 7 |
| Gemini | 4 | 4 | 7 |
| DeepSeek | 5 | 6 | 6 |

Run `python frontend/tools/render-shrine-portraits.py gpt --output-dir /tmp/shrine-preview` with OpenCV, NumPy and FFmpeg, using an existing output directory. The script uses these prepared cels and the shipped portraits to render the loop. It does not require an image service or the original pose GIFs.
