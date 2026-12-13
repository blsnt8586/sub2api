"""Echo · Cantabile. An inlaid music box loses the last note of its melody."""

import argparse
import subprocess
from functools import lru_cache
from math import exp, sin
from pathlib import Path

import cupy as cp
import cv2
import numpy as np
import skia as sk
from scipy.interpolate import PchipInterpolator
from scipy.spatial.transform import Rotation

import film as f
import music
import opening
from cantabile_mesh import mechanism, whale
from cantabile_music import CONTACT, NOTES, REPRISE, join, score
from film import FF, FPS, ease, video

HERE = Path(__file__).resolve().parent
OUT = f.ROOT / "output/astra-cantabile"

ART = HERE / "cantabile"
W, H = 1920, 1080
FOCAL = 1470
GRID = ((120, 68), (16, 16))


def schedule(rows):
    a = np.array(rows)
    return PchipInterpolator(a[:, 0], a[:, 1:], axis=0)


# Time, distance, screen centre, pitch about x, yaw about y and bank about z.
BOX = schedule(
    [
        [0, 4.5, 870, 537, 2, 31, 7],
        [1.96, 6.48, 1010, 485, 14, 22, 4],
        [4.55, 7.2, 960, 422, 21, -18, -9],
        [6.9, 3.96, 906, 442, 7, -25, -8],
        [7.9, 3.52, 884, 423, -3, -18, -5],
        [9.11, 2.67, 944, 443, 1, -4, 0],
        [47.5, 3.1, 939, 466, 0, -5, 0],
        [48.6, 4.8, 900, 496, 3, -12, 4],
        [51.6, 6.4, 1000, 444, 12, 20, -5],
        [54.74, 8.9, 960, 687, 11, 13, -3],
        [56, 10.6, 960, 800, 6, 6, -2],
        [60, 11.2, 960, 818, 7, -7, 2],
    ]
)
FLIGHT = schedule(
    [
        [7.6, 14, 960, 486, 0, 0, 0],
        [9.68, 10.46, 993, 523, 15, -23, 13],
        [12.86, 8.46, 1038, 523, 35, -22, 2],
        [15.3, 4.42, 548, 509, 17, -7, 17],
        [16.4, 3.13, 131, 460, 5, 5, 12],
        [18, 5.23, 731, 535, -32, 25, -1],
        [19.9, 8.93, 886, 506, -26, 53, 23],
        [22.8, 11.6, 831, 515, 11, 23, 5],
        [25.52, 8.24, 975, 550, 56, -12, -17],
        [27.64, 6.5, 1187, 530, 115, -39, 17],
        [29.8, 9.8, 946, 507, 195, -51, 2],
        [32.2, 12.17, 965, 542, 273, -19, -6],
        [34.42, 8.43, 1080, 589, 360, 11, 12],
        [36.8, 6.8, 1159, 431, 392, 62, 46],
        [38.58, 14.6, 743, 596, 372, 85, -24],
        [40.8, 16.8, 704, 540, 380, 23, 15],
        [43.5, 11.8, 911, 534, 393, -23, 1],
        [45.18, 8.95, 1027, 492, 404, -45, 22],
        [46.9, 11.3, 1052, 504, 389, -115, 23],
        [48.8, 12.6, 963, 524, 365, -155, 0],
    ]
)
CALF = schedule(
    [
        [37, 31, 1888, 777, 5, 174, 16],
        [39, 20, 1649, 611, 13, 162, -12],
        [41.42, 16.1, 1462, 517, -13, 185, 5],
        [43.48, 19.8, 1190, 287, 21, 206, -14],
        [45.36, 18.32, 667, 295, 15, 256, -16],
        [47.6, 26, 910, 570, -18, 330, -6],
        [49, 31, 930, 540, 0, 360, 0],
    ]
)


def pose(track, t, phase):
    distance, x, y, ax, ay, az = track(t)
    r = Rotation.from_euler("xyz", [ax, ay, az], degrees=True).as_matrix()
    return np.float32(
        [*r.ravel(), (x - 960) * distance / FOCAL, (540 - y) * distance / FOCAL, -distance, phase]
    )


def point(m, p):
    x, y, z = m[:9].reshape(3, 3) @ np.array(p) + m[9:12]
    return 960 - FOCAL * x / z, 540 + FOCAL * y / z


def texture(name):
    im = cv2.imread(str(ART / (name + ".webp")))
    return cv2.cvtColor(im, cv2.COLOR_BGR2RGBA)


def blocks(n):
    return ((n + 127) // 128,), (128,)


@lru_cache(None)
def song(size):
    face = sk.Typeface.MakeFromFile("/usr/share/fonts/opentype/noto/NotoSerifCJK-Regular.ttc", 2)
    font = sk.Font(face, size)
    font.setSubpixel(True)
    return font


def letter(word, x, y, size, alpha):
    font = song(size)
    p = f.paint(0xFFFFF4DB, alpha)
    f.canvas.drawString(word, x - 0.5 * font.measureText(word), y, font, p)


def typography(t):
    if t < 0.89:
        a = 1 - ease(t, 0.045, 0.89)
        f.aura(960, 540, 97, 0xFFFFAD51, 0.4 * a)
        f.aura(960, 540, 24, 0xFFFFDA8A, 0.68 * a)
        f.circle(960, 540, 2.7, f.white, a)
        f.line(891, 540, 1029, 540, 0xFFFFDA8A, 1.23, 0.64 * a)
    if t < 4.65:
        a = ease(t, 0.31, 1.23) * (1 - ease(t, 3.13, 4.65))
        f.rect(0, 0, W, H, 0xFF060816, 0.69 * a)
        for i, char in enumerate("回声"):
            letter(char, 960 + (i * 2 - 1) * (114 + t * 9), 568, 162, a)
        f.text("E   C   H   O", 960, 689, 31, 0xFFF8D188, "normal", 0.5, a)
    for start, line in [(4.44, "八音盒里，少了最后一个音。"), (49.23, "再响起时，它有了和声。")]:
        a = ease(t, start, start + 0.65) * (1 - ease(t, start + 3.17, start + 3.97))
        if a:
            fill = sk.Paint(
                Shader=f.gradient(0, 786, 0, 1080, [0x00030811, f.color(0xFF030811, 0.85 * a)])
            )
            f.canvas.drawPaint(fill)
            f.text(line, 960, 941, 49, 0xFF01030A, "regular", 0.5, a)
            f.text(line, 960, 938, 49, 0xFFFFF2DA, "regular", 0.5, a)
    if t >= 53.79:
        a = ease(t, 53.79, 55.21)
        f.canvas.drawPaint(
            sk.Paint(
                Shader=f.gradient(
                    0,
                    0,
                    0,
                    886,
                    [f.color(0xFF020612, 0.89 * a), f.color(0xFF030718, 0.72 * a), 0x00030718],
                )
            )
        )
        u = 412 * sin(1.06 * (t - 56))
        g = f.gradient(
            105 + u,
            193,
            1810 + u,
            378,
            [0xFFFFCC73, 0xFFFCF7E2, 0xFF9DEAFF, 0xFFCEB3FE, 0xFFFFC49E, 0xFFFFFCDE],
        )
        f.text("GPT-6.3 Astra", 960, 354 + 28 * (1 - a), 161, f.white, "semi", 0.5, a, g)
        f.text(
            "本平台已上线 GPT-6.3 Astra，尽情享用。",
            960,
            485,
            52,
            f.white,
            "regular",
            0.5,
            ease(t, 54.57, 55.77),
        )


class Scene:
    def __init__(self):
        kernels = cp.RawModule(
            code=(HERE / "cantabile.cu").read_text(), options=("--use_fast_math", "--std=c++17")
        )
        for name in (
            "rig",
            "raster",
            "shade",
            "lens",
            "constellation",
            "drift",
            "pool",
            "finish",
            "stave",
            "shoal",
        ):
            setattr(self, name, kernels.get_function(name))
        self.maps = cp.asarray(
            np.stack([texture(n) for n in ("atelier", "orrery", "aether", "polis", "tide")])
        )
        self.enamel = cp.asarray(texture("lacquer"))
        self.objects = []
        for mesh in (mechanism(), whale()):
            v, ids = mesh.arrays()
            self.objects.append(
                (cp.asarray(v), cp.asarray(ids), cp.asarray(np.vstack((ids, ids + len(v)))))
            )
        self.verts = cp.empty((max(len(obj[0]) for obj in self.objects) * 2, 13), cp.float32)
        self.depth = cp.empty((H, W), cp.uint64)
        self.raw = cp.empty((H, W, 4), cp.float32)
        self.img = cp.empty_like(self.raw)
        self.b = cp.empty((135, 240, 4), cp.float32)
        self.c = cp.empty((27, 48, 4), cp.float32)
        self.relief = self.gold_leaf()

    def gold_leaf(self):
        # Re-use the animal's actual surface to engrave the cylinder on the reprise.
        vertices, idx, _ = self.objects[1]
        blank = cp.zeros(35, cp.float32)
        self.depth.fill(0xFFFFFFFFFFFFFFFF)
        for a, b in [(1.15, [14.92, 538, 536, 31, 1, 8]), (3.53, [16.74, 1339, 539, 19, 181, -5])]:
            m = cp.asarray(pose(lambda t: b, 0, a))
            self.rig(
                *blocks(len(vertices)),
                (vertices, self.verts, np.int32(len(vertices)), m, blank, np.float32(1)),
            )
            self.raster(
                *blocks(len(idx)), (self.verts, idx, np.int32(len(idx)), self.depth, np.int32(0))
            )
        mask = (self.depth.get() != 0xFFFFFFFFFFFFFFFF).astype("uint8")
        edge = cv2.dilate(mask, np.ones((8, 8), "uint8")) - cv2.erode(
            mask, np.ones((7, 7), "uint8")
        )
        line = cv2.GaussianBlur(mask * 255, (0, 0), 8)
        return cp.asarray(np.dstack([mask * 255, edge * 255, line, mask * 255]))

    def sample(self, t):
        t_fp = np.float32(t)
        box = t < 8.54 or t >= 48.36
        vertices, idx, faces = self.objects[int(not box)]
        self.depth.fill(0xFFFFFFFFFFFFFFFF)
        cue = np.zeros(24, "f")
        cue[1] = len(idx)
        cue[2] = 1
        cue[4:6] = 8
        cue[7:9] = [960, 540]
        cue[10] = 1
        cue[11] = 0.71
        cue[14:16] = [960, 540]
        cue[18] = t
        cue[13] = 1 - ease(t, 0, 1.41)
        keys = np.full(35, 20, "f")
        if box:
            ph = (
                1.62
                - 0.8 * min(t, 7.91)
                - 0.086 * max(0, min(40.3, t - 8))
                - 0.23 * max(0, min(4.91, t - 48.3))
                - 0.043 * max(0, t - 53.21)
            )
            m = pose(BOX, t, ph)
            parts = [m]
            cue[0] = -m[11] - 1.05
            cue[2] = 1 - ease(t, 7.62, 8.52) + ease(t, 48.37, 49.41)
            cue[6] = 9.6
            for time, midi in NOTES + REPRISE:
                if t >= time:
                    i = round(17 + (midi - 77) * 1.32)
                    keys[i] = t - time
                    cue[17] = 1.35 * exp(-7 * (t - time))
                    cue[19:21] = point(m, ((i - 17) * 0.135, -0.196, 1.065))
            x, y = point(m, (0.003, -0.17, 1.089))
            w = ease(t, 6.81, 7.76) * (1 - ease(t, 48.38, 49.51))
            cue[7:9] = [x * (1 - w) + 960 * w, y * (1 - w) + 540 * w]
            cue[9] = 0.41 * ease(t, 6.94, 7.79) * (1 - ease(t, 48.67, 49.36))
            if t > 54:
                cue[7:9] = point(m, (1.61, -0.21, 1.07))
                cue[9] = exp(-(((t - 56) / 0.53) ** 2))
            if t < 2:
                cue[7:9] = [960, 540]
                cue[9] = 0.18 * (1 - ease(t, 0.4, 1.96))
        else:
            m = pose(FLIGHT, t, 1.51 * t + 0.62 * sin(0.57 * t))
            parts = [m]
            cue[0] = -m[11] - 0.78
            cue[2] = ease(t, 8.54, 9.43) * (1 - ease(t, 47.7, 48.34))
            cue[4] = -5.8 + 11.4 * ease(t, 8.76, 12.38) - 12 * ease(t, 45.07, 48.01)
            cue[6] = 1.48 + 7.9 * exp(-(((t - 16.53) / 1.64) ** 2))
            cue[9] = 0.41 * (1 - ease(t, 8.81, 10.96)) + 0.47 * ease(t, 46.43, 48.12)
            if 37 <= t < 48.3:
                calf = pose(CALF, t, 1.78 * t + 1.07)
                # Meet at the rostrum, then the smaller whale banks upwards.
                nose = np.array(point(m, (4.04, 0.181, 0)))
                companion = np.array(point(calf, (4.04, 0.181, 0)))
                target = nose + np.array(
                    [6 + 161 * (1 - ease(t, 40, 41.61)), -239 * ease(t, 41.67, 42.96)]
                )
                approach = ease(t, 39.95, 41.55) * (1 - ease(t, 42.09, 43.56))
                z = (calf[:9].reshape(3, 3) @ np.array([4.04, 0.181, 0]))[2] + calf[11]
                calf[9:11] += (target - companion) * np.array([-1, 1]) * z * approach / FOCAL
                parts.append(calf)
                blend = ease(t, 41.7, 44.2)
                cue[14:16] = nose * (1 - blend) + np.array([960, 540]) * blend
                cue[16] = 3.12 * exp(-(((t - CONTACT) / 0.39) ** 2)) + 0.168 * exp(
                    -(((t - 41.7) / 1.03) ** 2)
                )
                cue[3] = ease(t, 37.35, 39.53) * (1 - ease(t, 45.87, 47.4))
                cue[5] = -5.8 + 11.4 * ease(t, 37.51, 40.08) - 12 * ease(t, 45.1, 47.25)
        cue[12] = 0.65 * exp(-(((t - 18) / 0.38) ** 2)) + 0.37 * exp(-(((t - 48.33) / 0.36) ** 2))
        keys = cp.asarray(keys)
        for j, m in enumerate(parts):
            target = self.verts[j * len(vertices) :]
            self.rig(
                *blocks(len(vertices)),
                (vertices, target, np.int32(len(vertices)), cp.asarray(m), keys, t_fp),
            )
            self.raster(
                *blocks(len(idx)),
                (target, idx, np.int32(len(idx)), self.depth, np.int32(len(idx) * j)),
            )
        signals = cp.asarray(cue)
        self.shade(
            *GRID,
            (
                self.depth,
                self.verts,
                faces,
                self.enamel,
                self.maps,
                self.relief,
                t_fp,
                signals,
                self.raw,
            ),
        )
        self.lens(*GRID, (self.raw, self.img, signals))
        if not box:
            for j in range(len(parts)):
                self.constellation(
                    *blocks(len(vertices)),
                    (
                        self.img,
                        self.verts[j * len(vertices) :],
                        np.int32(len(vertices)),
                        signals,
                        t_fp,
                        np.int32(j),
                    ),
                )
        self.drift((58,), (128,), (self.img, signals, t_fp))
        if 7.03 < t < 16.57 or 26.77 < t < 37.4 or 41.05 < t < 48.74:
            self.stave((640,), (128,), (self.img, signals, t_fp))
        if 17.87 < t < 38.31:
            self.shoal((768,), (128,), (self.img, t_fp))
        for src, dest, fac in ((self.img, self.b, 8), (self.b, self.c, 5)):
            h, w = dest.shape[:2]
            self.pool(
                ((w + 15) // 16, (h + 15) // 16), (16, 16), (src, dest, *map(np.int32, [w, h, fac]))
            )
        self.finish(*GRID, (f.gpu, self.img, self.b, self.c, signals, t_fp))
        return f.gpu

    def __call__(self, t):
        # Two subframes for glints and the quick pass under the pectoral fin.
        if 5.8 < t < 49.5:
            first = self.sample(t - 0.00294).copy()
            img = (
                ((self.sample(t + 0.00294).astype(cp.uint16) + first + 1) >> 1)
                .astype(cp.uint8)
                .get()
            )
        else:
            img = self.sample(t).get()
        f.bind(img)
        typography(t)
        return img


def gallery(render, ts, name="proof.jpg", width=544):
    images = []
    for t in ts:
        im = render(t)
        images.append(cv2.resize(im, (width, width * 9 // 16), interpolation=cv2.INTER_AREA))
    f.save(OUT / name, np.vstack([np.hstack(images[i : i + 3]) for i in range(0, len(images), 3)]))


def mux():
    main = OUT / "main.mp4"
    if not main.exists():
        video(main, 45 * FPS, opening.main)
    intro = OUT / "opening.wav"
    music.score(intro)
    short = OUT / "short.wav"
    score(short)
    join(intro, short, OUT / "score.wav")
    listing = OUT / "concat.txt"
    listing.write_text("file 'main.mp4'\nfile 'coda.mp4'\n", encoding="utf-8")
    full = OUT / "Astra-Cantabile-105s.mp4"
    for dest, args, wav, seconds in [
        (OUT / "Echo-Cantabile-60s.mp4", ["-i", str(OUT / "coda.mp4")], short, 60),
        (full, ["-f", "concat", "-safe", "0", "-i", str(listing)], OUT / "score.wav", 105),
    ]:
        subprocess.run(
            FF
            + args
            + [
                "-i",
                str(wav),
                "-map",
                "0:v:0",
                "-map",
                "1:a:0",
                "-c:v",
                "copy",
                "-c:a",
                "aac",
                "-b:a",
                "192k",
                "-t",
                str(seconds),
                "-movflags",
                "+faststart",
                "-metadata",
                "title=GPT-6.3 Astra | 回声 · 遗失的最后一个音",
                str(dest),
            ],
            check=True,
        )
    vf = "scale=1280:720:flags=lanczos,tmix=frames=2:weights='1 1',select='mod(n,2)',setpts=PTS-STARTPTS,fps=30"
    subprocess.run(
        FF
        + [
            "-i",
            str(full),
            "-vf",
            vf,
            "-c:v",
            "libx264",
            "-threads",
            "9",
            "-preset",
            "medium",
            "-crf",
            "19",
            "-maxrate",
            "3850k",
            "-bufsize",
            "4500k",
            "-profile:v",
            "high",
            "-level:v",
            "3.1",
            "-refs",
            "2",
            "-bf",
            "2",
            "-g",
            "60",
            "-pix_fmt",
            "yuv420p",
            "-c:a",
            "copy",
            "-movflags",
            "+faststart",
            str(OUT / "Astra-Cantabile-105s-720p30.mp4"),
        ],
        check=True,
    )


if __name__ == "__main__":
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("part", choices=["proof", "main", "coda", "all", "mux"])
    args.add_argument("--out", type=Path, default=OUT)
    options = args.parse_args()
    OUT = options.out
    OUT.mkdir(exist_ok=True, parents=True)
    task = options.part
    if task == "proof":
        gallery(opening.main, [i * 5 + 3 for i in range(9)], "opening.jpg")
    if task in ("main", "all"):
        video(OUT / "main.mp4", 45 * FPS, opening.main)
    if task in ("proof", "coda", "all"):
        scene = Scene()
        gallery(
            scene,
            [
                1.9,
                4.63,
                7.42,
                8.9,
                10.75,
                12.9,
                15.32,
                16.44,
                18.9,
                21.9,
                25.1,
                27.3,
                29.9,
                32.44,
                34.7,
                37.97,
                40.73,
                43.6,
                45.78,
                46.78,
                47.9,
                50,
                52.73,
                57,
            ],
        )
        if task != "proof":
            video(OUT / "coda.mp4", FPS * 60, scene)
    if task in ("mux", "all"):
        mux()
