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
# These wind and cloth brushes stay clear of facial features.
BRUSHES = {
    "gpt": [
        (268, 201, 47, 49, 5, 2, 2, 0.2),  # hair tips
        (218, 380, 95, 90, -5, -4, 1, 0.4),  # cloak
        (533, 266, 45, 47, 2, -2, 1, 0),  # jade knot
        (540, 382, 38, 73, 17, -1, 2, 0.3),  # suspended tassel
    ],
    "claude": [
        (424, 158, 26, 47, 6, 2, 2, 0.4),  # loose curl
        (450, 282, 75, 80, -2, -3, 1, 0),  # sleeve
        (105, 335, 101, 32, 1, -6, 1, 0.7),  # open book
    ],
    "gemini": [
        (260, 168, 48, 43, -6, 2, 2, 0.3),  # hair
        (138, 373, 144, 70, -11, -16, 1, 0.6),  # trailing scarf
        (541, 284, 80, 23, 3, 7, 2, 0.1),  # ribbon across arm
        (530, 178, 28, 34, 2, -3, 1, 0.3),  # prism
    ],
    "deepseek": [
        (245, 183, 53, 30, -5, 2, 2, 0.4),  # hair below ear
        (237, 311, 72, 72, 2, -4, 1, 0.3),  # jacket
        (610, 299, 108, 67, -10, -11, 1, 0.2),  # projected whale
        (699, 197, 66, 72, 14, -20, 2, 0.5),  # tail follows the body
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


# Cut lines and joints use the half-size drawing grid. Keep the neck, collar and
# torso on the back plate. Head and forearm layers have separate rigid pivots.
# The small area behind a moving edge is filled once, never frame by frame.
HEADS = {
    "gpt": (
        (348, 212),
        [
            (220, 15),
            (282, 22),
            (268, 0),
            (345, 0),
            (355, 34),
            (412, 22),
            (450, 46),
            (480, 5),
            (509, 3),
            (506, 82),
            (537, 91),
            (501, 117),
            (475, 131),
            (486, 211),
            (467, 241),
            (420, 269),
            (384, 262),
            (374, 251),
            (376, 231),
            (387, 236),
            (349, 218),
            (325, 200),
            (323, 241),
            (291, 244),
            (245, 227),
            (218, 184),
            (242, 147),
            (272, 107),
            (296, 84),
            (253, 80),
            (303, 68),
        ],
    ),
    "claude": (
        (311, 164),
        [
            (197, 90),
            (219, 53),
            (238, 20),
            (277, 16),
            (314, 2),
            (366, 0),
            (409, 44),
            (433, 111),
            (425, 177),
            (394, 201),
            (373, 191),
            (391, 160),
            (391, 135),
            (386, 149),
            (364, 180),
            (354, 182),
            (327, 173),
            (288, 150),
            (287, 189),
            (247, 206),
            (220, 190),
            (196, 139),
        ],
    ),
    "gemini": (
        (350, 206),
        [
            (204, 114),
            (251, 81),
            (268, 51),
            (315, 33),
            (336, 0),
            (365, 0),
            (384, 23),
            (434, 33),
            (456, 59),
            (503, 59),
            (475, 118),
            (495, 199),
            (468, 235),
            (407, 238),
            (391, 226),
            (397, 218),
            (383, 223),
            (372, 221),
            (354, 225),
            (347, 223),
            (319, 206),
            (300, 229),
            (262, 215),
            (224, 186),
        ],
    ),
    "deepseek": (
        (358, 200),
        [
            (209, 152),
            (234, 117),
            (232, 65),
            (267, 72),
            (311, 33),
            (380, 17),
            (446, 9),
            (468, 41),
            (509, 103),
            (514, 171),
            (469, 204),
            (454, 240),
            (415, 255),
            (384, 241),
            (384, 214),
            (399, 222),
            (356, 197),
            (342, 173),
            (325, 215),
            (282, 224),
            (223, 202),
        ],
    ),
}
ARMS = {
    "gpt": (
        (404, 377),
        [
            (392, 367),
            (409, 332),
            (423, 290),
            (440, 282),
            (450, 267),
            (489, 253),
            (482, 265),
            (462, 276),
            (457, 288),
            (474, 281),
            (511, 290),
            (503, 296),
            (478, 314),
            (480, 330),
            (474, 337),
            (452, 343),
            (439, 368),
            (414, 394),
        ],
    ),
    "claude": (
        (564, 359),
        [
            (540, 328),
            (567, 301),
            (600, 250),
            (616, 221),
            (632, 211),
            (649, 205),
            (668, 181),
            (674, 198),
            (686, 177),
            (699, 171),
            (691, 196),
            (713, 174),
            (724, 174),
            (712, 192),
            (738, 188),
            (710, 209),
            (705, 216),
            (722, 211),
            (736, 215),
            (697, 232),
            (669, 245),
            (642, 254),
            (625, 270),
            (589, 351),
            (567, 395),
            (547, 372),
        ],
    ),
    "gemini": (
        (511, 274),
        [
            (493, 274),
            (495, 196),
            (501, 173),
            (509, 172),
            (508, 205),
            (515, 216),
            (525, 198),
            (543, 193),
            (523, 170),
            (534, 156),
            (555, 191),
            (549, 203),
            (563, 220),
            (547, 243),
            (529, 259),
            (525, 290),
        ],
    ),
    "deepseek": (
        (382, 493),
        [
            (346, 471),
            (415, 447),
            (447, 430),
            (477, 407),
            (521, 387),
            (548, 375),
            (578, 380),
            (620, 398),
            (631, 416),
            (622, 440),
            (583, 450),
            (590, 467),
            (545, 474),
            (535, 512),
            (331, 512),
        ],
    ),
}
# Registration centres in source pixels. Each transparent strip contains two
# synchronised eye cels and one mouth cel from the original AI pose sequence.
FACES = {
    "gpt": (800, 313),
    "claude": (692, 209),
    "gemini": (769, 300),
    "deepseek": (815, 274),
}


HEAD_PINS = {
    "gpt": (212, 236),
    "claude": (160, 195),
    "gemini": (200, 223),
    "deepseek": (187, 214),
}
ARM_PINS = {
    "gpt": (328, 368),
    "claude": (284, 346),
    "gemini": (222, 275),
    "deepseek": (515, 530),
}


def cutout(image, rig, pins):
    pivot, outline = rig
    matte = np.zeros(image.shape[:2], np.uint8)
    cv2.fillPoly(matte, [np.int32(outline) * SCALE], 255)
    labels = np.full(matte.shape, cv2.GC_BGD, np.uint8)
    kernel = np.ones((21, 21), np.uint8)
    labels[cv2.dilate(matte, kernel) > 0] = cv2.GC_PR_BGD
    labels[matte > 0] = cv2.GC_PR_FGD
    labels[cv2.erode(matte, kernel) > 0] = cv2.GC_FGD
    cv2.grabCut(image, labels, None, None, None, 3, cv2.GC_INIT_WITH_MASK)
    matte = (labels % 2) * 255
    if rig is ARMS["gemini"]:
        # The light source and facets travel inside the fingertip silhouette.
        cv2.fillConvexPoly(
            matte,
            np.int32([(502, 190), (525, 143), (549, 182), (540, 204), (506, 216)])
            * SCALE,
            255,
        )
    if rig is ARMS["gpt"]:
        cv2.fillConvexPoly(
            matte,
            np.int32([(490, 284), (512, 290), (505, 297), (493, 295)]) * SCALE,
            255,
        )
    x, y, w, h = cv2.boundingRect(matte)
    rect = np.s_[max(0, y - 80) : y + h + 80, max(0, x - 80) : x + w + 80]
    # Only the edge band can ever be revealed. Keep the source art inside it.
    edge = cv2.dilate(matte[rect], np.ones((5, 5), np.uint8))
    edge[cv2.distanceTransform(edge, cv2.DIST_L2, 3) > 65] = 0
    plate = image.copy()
    # Fade to the fixed plate at the joint. The same falloff drives the
    # inverse rotation, keeping the elbow or collar seam pinned at rest.
    gy, gx = np.indices(edge.shape, np.float32)
    y0, y1 = pins
    falloff = np.clip((y1 * SCALE - rect[0].start - gy) / ((y1 - y0) * SCALE), 0, 1)
    falloff = falloff * falloff * (3 - 2 * falloff)
    repaired = cv2.inpaint(image[rect], edge, 5, cv2.INPAINT_TELEA)
    plate[rect] = cv2.blendLinear(repaired, image[rect], falloff, 1 - falloff)
    alpha = cv2.GaussianBlur(matte[rect], (5, 5), 1.1)
    local = tuple(int(p * SCALE - sl.start) for p, sl in zip(pivot, rect[::-1]))
    pixels = image[rect].copy()
    # The glove crosses the lower frame edge. Extend the wrist strap into
    # overscan so lifting the projector never exposes a straight crop.
    if rig is ARMS["deepseek"]:
        pixels = cv2.copyMakeBorder(pixels, 0, 64, 0, 0, cv2.BORDER_REPLICATE)
        alpha = cv2.copyMakeBorder(alpha, 0, 64, 0, 0, cv2.BORDER_REPLICATE)
    return plate, (
        rect,
        pixels,
        alpha,
        gx,
        gy,
        (gx - local[0]) * falloff,
        (gy - local[1]) * falloff,
        falloff,
    )


def composite(image, layer, degrees, lift=0):
    region, pixels, alpha, gx, gy, x, y, falloff = layer
    theta = degrees * tau / 360
    y = y + lift * SCALE * falloff
    mx = gx + (cos(theta) - 1) * x - sin(theta) * y
    my = gy + sin(theta) * x + (cos(theta) - 1) * y + lift * SCALE * falloff
    colour = cv2.remap(pixels, mx, my, cv2.INTER_CUBIC, borderMode=cv2.BORDER_REPLICATE)
    weight = (
        cv2.remap(
            alpha, mx, my, cv2.INTER_LINEAR, borderMode=cv2.BORDER_REPLICATE
        ).astype(np.float32)
        / 255
    )
    image[region] = cv2.blendLinear(colour, image[region], weight, 1 - weight)


def beat(second, peak, width):
    """Raised cosine with zero speed at both ends, using circular time."""
    distance = abs((second - peak + SECONDS / 2) % SECONDS - SECONDS / 2)
    return 0.5 + 0.5 * cos(tau / 2 * min(distance / width, 1))


def pose(role, s):
    # Head roll, hand rotation, additional hand lift, relaxed gaze and smile.
    if role == "gpt":
        bow = beat(s, 2.25, 2.2)
        return (
            -4.6 * bow + 1.6 * beat(s, 5.5, 2.2),
            6.8 * beat(s, 1.85, 1.8) - 2 * beat(s, 5.5, 2),
            0,
            max(beat(s, 2.2, 0.61), beat(s, 5.85, 0.17)),
            beat(s, 2.12, 1.2),
        )
    if role == "claude":
        lift = beat(s, 1.7, 1.45)
        smile = beat(s, 5.2, 1.4)
        return (
            3.6 * lift - 4.5 * smile,
            7 * lift - 3 * smile,
            3 * lift,
            max(beat(s, 2.6, 0.18), beat(s, 5.2, 0.55)),
            smile,
        )
    if role == "gemini":
        wish = beat(s, 3.05, 2.35)
        return (
            -4.5 * wish + 1.9 * beat(s, 6.2, 1.7),
            -7 * wish + 2 * beat(s, 6, 1.7),
            7 * wish,
            max(beat(s, 3.05, 0.6), beat(s, 6.63, 0.17)),
            wish,
        )
    listen = beat(s, 1.88, 1.78)
    raise_hand = beat(s, 4.65, 2.7)
    return (
        -4.8 * listen + 2.2 * raise_hand,
        4.7 * raise_hand - 1.2 * listen,
        0,
        max(beat(s, 1.96, 0.54), beat(s, 6.45, 0.36)),
        listen,
    )


def expression(role, head, cels, gaze, smile, original):
    region, pixels, *_ = head
    x, y = FACES[role]
    y -= region[0].start + 91
    x -= region[1].start + 152
    face = pixels[y : y + 217, x : x + 304]
    face[:] = original[y : y + 217, x : x + 304]

    def paste(cel):
        weight = cel[:, :, 3].astype(np.float32) / 255
        face[:] = cv2.blendLinear(cel[:, :, :3], face, weight, 1 - weight)

    if gaze > 0.22:
        paste(cels[1 if gaze > 0.61 else 0])
    if smile > 0.52:
        paste(cels[2])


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
    region = np.s_[8 * SCALE : 200 * SCALE, 380 * SCALE : 743 * SCALE]
    alpha = cv2.GaussianBlur(matte[region], (3, 3), 0.6).astype(np.float32) / 255
    sprite = np.dstack((image[region].astype(np.float32) * alpha[:, :, None], alpha))
    return clean, (region, sprite)


def fly(frame, bird, t):
    region, sprite = bird
    height, width = sprite.shape[:2]
    arc = (1 - cos(2 * t)) / 2
    transform = cv2.getRotationMatrix2D(
        ((647 - 380) * SCALE, (140 - 8) * SCALE), 15 * sin(t), 1
    )
    transform[:, 2] += np.array([-37 - 95 * arc, 29 - 56 * arc]) * SCALE
    wingbeat = 0.11 * sin(3 * t) * arc
    transform[1, 1] -= wingbeat
    transform[1, 2] += (140 - 8) * SCALE * wingbeat
    moving = cv2.warpAffine(sprite, transform, (width, height), flags=cv2.INTER_LINEAR)
    frame[region] = np.clip(
        moving[:, :, :3] + frame[region] * (1 - moving[:, :, 3:4]), 0, 255
    ).astype(np.uint8)


def light(frame, role, t, angle, lift):
    if role not in ("gemini", "gpt"):
        return
    # Restrict all light to the stone and the sky, away from the painted skin.
    x, y = (528, 173) if role == "gemini" else (531, 254)
    if role == "gemini":
        x += round((173 - 274) * sin(angle * tau / 360))
        y -= round(lift + 17 * sin(angle * tau / 360))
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


# Keep fireflies, bubbles and shooting stars off the actors’ faces.
PORTRAITS = {
    "gpt": (386, 155),
    "claude": (345, 104),
    "gemini": (385, 146),
    "deepseek": (401, 132),
}


def atmosphere(frame, role, t):
    # Distinct depths and speeds. Every particle makes a whole number of trips
    # and tapers out at the edges so there is no cut at the loop boundary.
    rng = np.random.default_rng(1729)
    height, width = frame.shape[:2]
    colour = {
        "gpt": (188, 250, 225),
        "claude": (127, 201, 255),
        "gemini": (255, 220, 255),
        "deepseek": (255, 235, 152),
    }[role]
    layer = np.zeros((height // 2, width // 2, 3), np.uint8)
    for i, (u, v, phase, size) in enumerate(rng.random((65, 4))):
        progress = (t / tau * (1 + (i % 3 == 0)) + phase) % 1
        strength = sin(3.14159 * progress) ** 0.75
        x, y = u * 768, v * 512
        r = 1 + int(3 * size**3)
        if role == "gemini":
            if i < 5:
                x = 800 - progress * 610
                y = v * 180 + progress * 240
            strength *= 0.75 + 0.25 * sin(5 * t + u * 30)
        elif role == "gpt":
            x += 40 * sin(t + phase * 8)
            y = 512 * progress
        else:
            x += 28 * sin(2 * t + phase * 12)
            y = 512 * (1 - progress)
        cx, cy = PORTRAITS[role]
        if ((x - cx) / 111) ** 2 + ((y - cy) / 91) ** 2 < 1:
            continue
        point = (round(x), round(y))
        tint = tuple(int(v * strength * 0.74) for v in colour)
        if role == "deepseek":
            cv2.circle(layer, point, r * 2, tint, 1, cv2.LINE_AA)
            cv2.ellipse(
                layer, point, (r * 2 - 1, r * 2 - 1), 0, 190, 264, tint, 1, cv2.LINE_AA
            )
        elif role == "gemini" and i < 5:
            for k in range(15):
                cv2.line(
                    layer,
                    (point[0] + k * 6, point[1] - round(k * 2.36)),
                    (point[0] + (k + 1) * 6, point[1] - round((k + 1) * 2.36)),
                    tuple(int(v * (1 - k / 15) ** 2) for v in tint),
                    1,
                    cv2.LINE_AA,
                )
        else:
            cv2.ellipse(
                layer,
                point,
                (r, max(1, r // 2)),
                t * 90 + u * 300,
                0,
                360,
                tint,
                -1,
                cv2.LINE_AA,
            )
            if role == "gemini" and r > 1:
                cv2.drawMarker(
                    layer, point, tint, cv2.MARKER_CROSS, 5 * r, 1, cv2.LINE_AA
                )
    glow = cv2.GaussianBlur(layer, (17, 17), 4)
    cv2.addWeighted(layer, 0.79, glow, 2.0, 0, dst=layer)
    cv2.add(frame, cv2.resize(layer, (width, height)), dst=frame)


def render(role, output_dir):
    source = cv2.imread(str(ART / f"{role}.webp"))
    if source is None or source.shape[:2] != (1024, 1536):
        raise ValueError("Expected the 1536 x 1024 original painting")
    bird = None
    if role == "claude":
        source, bird = paper_bird(source)
    height, width = source.shape[:2]
    gy, gx = np.indices((height, width), dtype=np.float32)
    source, head = cutout(source, HEADS[role], HEAD_PINS[role])
    source, hand = cutout(source, ARMS[role], ARM_PINS[role])
    original = head[1].copy()
    strip = Path(__file__).with_name("shrine-cels") / f"{role}.webp"
    cels = np.vsplit(cv2.imread(str(strip), cv2.IMREAD_UNCHANGED), 3)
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
    output = output_dir / f"{role}-loop.mp4"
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
        "18",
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
                roll, angle, lift, gaze, smile = pose(role, i / FPS)
                expression(role, head, cels, gaze, smile, original)
                cel = source.copy()
                composite(cel, head, roll)
                composite(cel, hand, angle, lift)
                light(cel, role, t, angle, lift)
                for rect, dx, dy, rate, phase in fields:
                    swing = sin(rate * t + phase) - sin(phase)
                    mx[rect] -= dx * swing
                    my[rect] -= dy * swing
                frame = cv2.remap(
                    cel, mx, my, cv2.INTER_CUBIC, borderMode=cv2.BORDER_REPLICATE
                )
                if bird is not None:
                    fly(frame, bird, t)
                atmosphere(frame, role, t)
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
    parser.add_argument("--output-dir", type=Path, default=ART)
    args = parser.parse_args()
    render(args.guardian, args.output_dir)
