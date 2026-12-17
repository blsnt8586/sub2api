"""Render one ritual using the installed Three.js, Playwright, Chrome and ffmpeg."""

import argparse
import base64
import os
from pathlib import Path
import subprocess

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[1]
BUILDS = ROOT / "node_modules/three/build"
ART = ROOT / "src/assets/cyber-shrine"
SCENE = ROOT / "tools/shrine-censer.mjs"
FPS = 30


def render(guardian, proof):
    with sync_playwright() as pw:
        browser = pw.chromium.launch(
            channel="chrome", args=["--enable-unsafe-swiftshader"]
        )
        page = browser.new_page()
        page.on("pageerror", lambda error: print(error, flush=True))
        page.route("**/*", lambda r: r.abort())
        page.route(
            "https://render.local/*.js",
            lambda r: r.fulfill(
                path=BUILDS / Path(r.request.url).name, content_type="text/javascript"
            ),
        )
        page.route(
            "https://render.local/scene.mjs",
            lambda r: r.fulfill(path=SCENE, content_type="text/javascript"),
        )
        page.route(
            "https://render.local/art.webp",
            lambda r: r.fulfill(
                path=ART / f"{guardian}.webp", content_type="image/webp"
            ),
        )
        page.route(
            "https://render.local/",
            lambda r: r.fulfill(
                content_type="text/html",
                body="""<script type="importmap">{"imports":{"three":"./three.module.js"}}</script>
            <script type="module" src="./scene.mjs"></script>""",
            ),
        )
        page.goto(f"https://render.local/#{guardian}")
        page.wait_for_function("!!window.renderFrame")

        def frame(t):
            return base64.b64decode(page.evaluate("t => window.renderFrame(t)", t))

        if proof:
            proof.mkdir(exist_ok=True, parents=True)
            for t in (0.9, 2.2, 3.6, 4.4):
                (proof / f"{guardian}-{t}.png").write_bytes(frame(t))
            return

        dest = ART / f"{guardian}-rite.mp4"
        temporary = dest.with_suffix(".tmp.mp4")
        cmd = [
            os.getenv("FFMPEG", "ffmpeg"),
            "-y",
            "-loglevel",
            "error",
            "-f",
            "image2pipe",
            "-framerate",
            str(FPS),
            "-i",
            "-",
            "-an",
            "-c:v",
            "libx264",
            "-preset",
            "slow",
            "-crf",
            "21",
            "-maxrate",
            "3500k",
            "-bufsize",
            "1450k",
            "-threads",
            "3",
            "-pix_fmt",
            "yuv420p",
            "-movflags",
            "+faststart",
            str(temporary),
        ]
        try:
            with subprocess.Popen(cmd, stdin=subprocess.PIPE) as encoder:
                for n in range(round(FPS * 4.6)):
                    encoder.stdin.write(frame(n / FPS))
                encoder.stdin.close()
                if encoder.wait():
                    raise RuntimeError("Ritual encoding failed")
            temporary.replace(dest)
        finally:
            temporary.unlink(missing_ok=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("guardian", choices=["gpt", "claude", "gemini", "deepseek"])
    parser.add_argument(
        "--proof", type=Path, help="Save four sample frames instead of a movie"
    )
    args = parser.parse_args()
    render(args.guardian, args.proof)
