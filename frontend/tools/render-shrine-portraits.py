"""Render the shrine's eight-second loops from the full-size shipped illustrations.

Run with Python + OpenCV/Numpy and ffmpeg on PATH, or set FFMPEG explicitly.
The art directions below use a 768 x 512 coordinate grid on the original drawing.
"""

import argparse
from math import cos, sin, tau
import os
from pathlib import Path
import subprocess

import cv2
import numpy as np

ART = Path(__file__).resolve().parents[1] / "src/assets/cyber-shrine"
FPS = 24
SECONDS = 8
SCALE = 2
# Each brush has a center, radius, horizontal/vertical travel, cycle count and phase.
# Movement falls to zero at the perimeter. Eyes, nose and mouth stay outside all brushes.
BRUSHES = {
    "gpt": [
        (268, 201, 47, 49, 5, 2, 2, 0.2),  # hair tips
        (218, 380, 95, 90, -5, -4, 1, 0.4),  # cloak
        (533, 266, 45, 47, 2, -2, 1, 0),  # jade knot
        (540, 382, 38, 73, 12, -1, 2, 0.3),  # suspended tassel
    ],
    "claude": [
        (424, 158, 26, 47, 6, 2, 2, 0.4),  # loose curl
        (450, 282, 75, 80, -2, -3, 1, 0),  # sleeve
        (105, 335, 101, 32, 1, -6, 1, 0.7),  # open book
    ],
    "gemini": [
        (260, 168, 48, 43, -6, 2, 2, 0.3),  # hair
        (138, 373, 144, 70, -7, -10, 1, 0.6),  # trailing scarf
        (541, 284, 80, 23, 3, 7, 2, 0.1),  # ribbon across arm
        (530, 178, 28, 34, 2, -3, 1, 0.3),  # prism
    ],
    "deepseek": [
        (245, 183, 53, 30, -5, 2, 2, 0.4),  # hair below ear
        (237, 311, 72, 72, 2, -4, 1, 0.3),  # jacket
        (610, 299, 108, 67, -7, -6, 1, 0.2),  # projected whale
        (699, 197, 66, 72, 10, -12, 2, 0.5),  # tail follows the body
    ],
}

# Matte along the straight creases of the original origami swallow.
BIRD = [
    (597, 80),
    (642, 113),
    (652, 129),
    (660, 118),
    (665, 117),
    (672, 122),
    (667, 123),
    (666, 126),
    (706, 120),
    (671, 137),
    (664, 143),
    (660, 151),
    (648, 156),
    (635, 163),
    (619, 172),
    (625, 165),
    (613, 172),
    (630, 153),
    (618, 149),
    (571, 134),
    (621, 137),
    (631, 141),
    (635, 137),
    (624, 111),
]


def paper_bird(image):
    outline = np.asarray(BIRD, np.int32) * SCALE
    matte = np.zeros(image.shape[:2], np.uint8)
    cv2.fillPoly(matte, [outline], 255, cv2.LINE_AA)
    # Refine the paper edge against the workshop so no brown halo follows the bird.
    labels = np.full(matte.shape, cv2.GC_BGD, np.uint8)
    labels[cv2.dilate(matte, np.ones((9, 9), np.uint8)) > 0] = cv2.GC_PR_BGD
    labels[matte > 127] = cv2.GC_PR_FGD
    labels[cv2.erode(matte, np.ones((7, 7), np.uint8)) > 127] = cv2.GC_FGD
    cv2.grabCut(image, labels, None, None, None, 3, cv2.GC_INIT_WITH_MASK)
    matte = np.uint8((labels % 2) * 255)
    repair = cv2.dilate(matte, np.ones((7, 7), np.uint8))
    clean = cv2.inpaint(image, repair, 6, cv2.INPAINT_TELEA)
    # Only process the flight area during playback rendering.
    region = np.s_[32 * SCALE : 181 * SCALE, 542 * SCALE : 743 * SCALE]
    alpha = cv2.GaussianBlur(matte[region], (3, 3), 0.6).astype(np.float32) / 255
    sprite = np.dstack((image[region].astype(np.float32) * alpha[:, :, None], alpha))
    return clean, (region, sprite)


def fly(frame, bird, t):
    region, sprite = bird
    height, width = sprite.shape[:2]
    arc = (1 - cos(t)) / 2
    transform = cv2.getRotationMatrix2D(
        ((647 - 542) * SCALE, (140 - 32) * SCALE), 10 * sin(t), 1
    )
    transform[:, 2] += np.array([-14 * sin(t), -38 * arc]) * SCALE
    wingbeat = 0.11 * sin(3 * t) * arc
    transform[1, 1] -= wingbeat
    transform[1, 2] += (140 - 32) * SCALE * wingbeat
    moving = cv2.warpAffine(sprite, transform, (width, height), flags=cv2.INTER_LINEAR)
    frame[region] = np.clip(
        moving[:, :, :3] + frame[region] * (1 - moving[:, :, 3:4]), 0, 255
    ).astype(np.uint8)


def light(frame, role, t):
    if role not in ("gemini", "gpt"):
        return
    # Restrict all light to the stone and the sky, away from the painted skin.
    x, y = (528, 173) if role == "gemini" else (531, 254)
    region = frame[
        (y - 44) * SCALE : (y + 44) * SCALE, (x - 60) * SCALE : (x + 92) * SCALE
    ]
    layer = np.zeros_like(region)
    tint = (240, 180, 240) if role == "gemini" else (178, 241, 172)
    strength = (1 - cos(t)) / 2
    if role == "gemini":
        for dx, dy in [(30, -15), (-12, 25)]:
            offset = (round(SCALE * dx * strength), round(SCALE * dy * strength))
            cx, cy = 60 * SCALE, 44 * SCALE
            cv2.line(
                layer,
                (cx - offset[0], cy - offset[1]),
                (cx + offset[0], cy + offset[1]),
                tint,
                2,
                cv2.LINE_AA,
            )
    else:
        for i in range(7):
            phase = t + tau * i / 7
            cx = round(SCALE * (60 + 30 * cos(phase)))
            cy = round(SCALE * (44 + 15 * sin(phase) + 4 * sin(2 * phase)))
            cv2.circle(layer, (cx, cy), 2 + (i % 2), tint, -1, cv2.LINE_AA)
    cv2.addWeighted(
        region,
        1,
        cv2.add(layer, cv2.GaussianBlur(layer, (0, 0), 3)),
        0.55 * strength,
        0,
        dst=region,
    )


def render(role):
    source = cv2.imread(str(ART / f"{role}.webp"))
    if source is None or source.shape[:2] != (1024, 1536):
        raise ValueError("Expected the 1536 x 1024 original painting")
    bird = None
    if role == "claude":
        source, bird = paper_bird(source)
    height, width = source.shape[:2]
    gy, gx = np.indices((height, width), dtype=np.float32)
    fields = []
    for x, y, rx, ry, dx, dy, rate, phase in BRUSHES[role]:
        # Precompute only the pixels touched by each brush.
        rect = np.s_[
            max(0, (y - ry) * SCALE) : min(height, (y + ry) * SCALE),
            max(0, (x - rx) * SCALE) : min(width, (x + rx) * SCALE),
        ]
        distance = ((gx[rect] / SCALE - x) / rx) ** 2 + (
            (gy[rect] / SCALE - y) / ry
        ) ** 2
        weight = np.maximum(1 - distance, 0) ** 2
        fields.append((rect, weight * dx * SCALE, weight * dy * SCALE, rate, phase))
    output = ART / f"{role}-loop.mp4"
    temporary = output.with_suffix(".tmp.mp4")
    cmd = [
        os.environ.get("FFMPEG", "ffmpeg"),
        "-v",
        "error",
        "-y",
        "-f",
        "rawvideo",
        "-pix_fmt",
        "bgr24",
        "-s",
        f"{width}x{height}",
        "-r",
        str(FPS),
        "-i",
        "-",
        "-an",
        "-c:v",
        "libx264",
        "-threads",
        "3",
        "-preset",
        "medium",
        "-crf",
        "16",
        "-pix_fmt",
        "yuv420p",
        "-movflags",
        "+faststart",
        str(temporary),
    ]
    try:
        with subprocess.Popen(cmd, stdin=subprocess.PIPE) as encoder:
            for i in range(FPS * SECONDS):
                t = tau * i / (FPS * SECONDS)
                mx, my = gx.copy(), gy.copy()
                for rect, dx, dy, rate, phase in fields:
                    swing = sin(rate * t + phase) - sin(phase)
                    mx[rect] -= dx * swing
                    my[rect] -= dy * swing
                frame = cv2.remap(
                    source, mx, my, cv2.INTER_CUBIC, borderMode=cv2.BORDER_REPLICATE
                )
                if bird is not None:
                    fly(frame, bird, t)
                light(frame, role, t)
                encoder.stdin.write(frame.tobytes())
            encoder.stdin.close()
            if encoder.wait():
                raise RuntimeError("Video encoding failed")
        temporary.replace(output)
    finally:
        temporary.unlink(missing_ok=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("guardian", choices=BRUSHES)
    cv2.setNumThreads(2)
    render(parser.parse_args().guardian)
