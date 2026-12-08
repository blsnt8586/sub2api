"""Build Ashu's skinned character mesh on the bundled KayKit CC0 rest rig.

Run with Python, NumPy and Pillow. All positions are in the rig's bind space (+Z forward).
Every surface is baked here, including smooth normals, paint and joint weights.
"""

import argparse
import hashlib
import io
import json
import struct
from pathlib import Path
from math import sin, cos, pi, exp, sqrt
import numpy as np
from PIL import Image

FARM = Path(__file__).resolve().parents[1] / "public/games/token-farm"
parser = argparse.ArgumentParser(description="Bake one of the three village characters")
parser.add_argument(
    "role", nargs="?", choices=["ashu", "ahe", "xiaoman"], default="ashu"
)
role = parser.parse_args().role
character_name = {"ashu": "Ashu", "ahe": "Ahe", "xiaoman": "Xiaoman"}[role]
textile = {"ashu": "straw-coil", "ahe": "russet-tweed", "xiaoman": "indigo-daisy"}[role]
OUT = FARM / "models" / role
SOURCE = FARM / "models/kaykit-gardener/gardener.glb"
raw = SOURCE.read_bytes()
json_length = struct.unpack_from("<I", raw, 12)[0]
rig = json.loads(raw[20 : 20 + json_length])
payload = raw[28 + json_length :]
lookup = {
    rig["nodes"][node]["name"]: i for i, node in enumerate(rig["skins"][0]["joints"])
}
TAU = 2 * pi


def linear(hex_value):
    rgb = (
        np.frombuffer(bytes.fromhex(hex_value.removeprefix("#")), dtype=np.uint8) / 255
    )
    return np.where(rgb <= 0.04045, rgb / 12.92, ((rgb + 0.055) / 1.055) ** 2.4)


skin = linear("e4aa83")
blush = linear("ce8369")
hair = linear("533426")
honey = linear("946447")
teal = linear("456d66")
denim = linear("597d75")
shadow = linear("426962")
ochre = linear("c99b60")
shirt = linear("e6cfa0")
cuff = linear("f6dfb0")
leather = linear("835539")
sole = linear("534033")
rust = linear("aa5041")
gold = linear("cba365")
dark = linear("503329")

if role == "ahe":
    skin, blush, hair, honey = map(linear, ["c99472", "ba7461", "46352f", "76523a"])
    teal, denim, shadow, rust, shirt = map(
        linear, ["914e38", "aa6946", "7c4633", "61837c", "ded2ae"]
    )
elif role == "xiaoman":
    skin, blush, hair, honey = map(linear, ["efbf9c", "db8e82", "392f38", "805748"])
    teal, denim, shadow, rust, shirt = map(
        linear, ["566784", "7389a0", "51657f", "bb7378", "efe2c4"]
    )


def blend(a, b, f):
    return a * (1 - f) + b * f


def unit(v):
    return v / max(np.linalg.norm(v), 1e-9)


def between(a, b, t):
    t = min(1.0, max(0.0, t))
    return {a: 1 - t, b: t}


class Batch:
    def __init__(self):
        self.pos, self.colors, self.joints, self.weights, self.uv, self.faces = (
            [],
            [],
            [],
            [],
            [],
            [],
        )

    def grid(
        self, nu, nv, point, color, weights, wrap=True, reverse=False, texcoord=None
    ):
        start = len(self.pos)
        cols = nu if wrap else nu + 1
        for j in range(nv + 1):
            for i in range(cols):
                u, v = i / nu, j / nv
                p = point(u, v)
                self.pos.append(p)
                self.colors.append(color(u, v, p) if callable(color) else color)
                w = weights(p) if callable(weights) else {weights: 1}
                pairs = sorted(w.items(), key=lambda kv: -kv[1])
                self.joints.append(([lookup[k] for k, _ in pairs] + [0] * 4)[:4])
                self.weights.append(([v for _, v in pairs] + [0] * 4)[:4])
                self.uv.append(texcoord(u, v, p) if texcoord else (u, v))
        for j in range(nv):
            for i in range(nu):
                a = start + j * cols + i
                b = start + j * cols + (i + 1) % cols
                for tri in [(a, b, a + cols), (b, b + cols, a + cols)]:
                    self.faces.append(tri[::-1] if reverse else tri)


body, straw, eyes, cloth = Batch(), Batch(), Batch(), Batch()


def rows(profile, sides, material, weights, deform=None, batch=body, texcoord=None):
    # Rows run bottom to top. Each entry is y, horizontal radius, depth radius, Z offset.
    def vertex(u, v):
        y, rx, rz, cz = profile[round(v * (len(profile) - 1))]
        a = u * TAU
        p = np.array((rx * sin(a), y, cz + rz * cos(a)))
        return deform(p, a, v) if deform else p

    batch.grid(sides, len(profile) - 1, vertex, material, weights, texcoord=texcoord)


def tube(path, radii, color, bone, sides=8, flatten=1):
    path = np.array(path)
    frames = []
    for i, p in enumerate(path):
        t = unit(path[min(i + 1, len(path) - 1)] - path[max(0, i - 1)])
        axis = np.array([0, 0, 1]) if abs(t[2]) < 0.91 else np.array([0, 1, 0])
        n = unit(np.cross(t, axis))
        frames.append((n, np.cross(n, t)))

    def vertex(u, v):
        i = round(v * (len(path) - 1))
        n, b = frames[i]
        return path[i] + radii[i] * (cos(u * TAU) * n + sin(u * TAU) * b * flatten)

    body.grid(sides, len(path) - 1, vertex, color, bone, reverse=True)


# A continuous facial surface. Profile rows define forehead, cheeks, jaw and chin.
face_profile = np.array(
    [
        [1.258, 0.014, 0.032, 0.086],
        [1.281, 0.101, 0.135, 0.064],
        [1.314, 0.168, 0.206, 0.039],
        [1.37, 0.235, 0.253, 0.020],
        [1.46, 0.282, 0.284, 0.009],
        [1.55, 0.303, 0.295, 0],
        [1.65, 0.305, 0.287, -0.010],
        [1.74, 0.295, 0.280, -0.020],
        [1.84, 0.257, 0.247, -0.030],
        [1.91, 0.177, 0.183, -0.031],
        [1.957, 0.027, 0.043, -0.026],
    ]
)

if role == "ahe":
    face_profile[:, 1] *= 1.045
elif role == "xiaoman":
    face_profile[:, 1] *= np.interp(
        face_profile[:, 0], [1.258, 1.45, 1.65], [0.92, 1.02, 1.0]
    )

slopes = np.gradient(face_profile[:, 1:], face_profile[:, 0], axis=0)


def section(y):
    # Cubic Hermite interpolation keeps the jaw and brow continuously rounded in profile.
    knots = face_profile[:, 0]
    i = min(max(0, np.searchsorted(knots, y) - 1), len(knots) - 2)
    span = knots[i + 1] - knots[i]
    t = np.clip((y - knots[i]) / span, 0, 1)
    return (
        (2 * t**3 - 3 * t * t + 1) * face_profile[i, 1:]
        + (t**3 - 2 * t * t + t) * span * slopes[i]
        + (-2 * t**3 + 3 * t * t) * face_profile[i + 1, 1:]
        + (t**3 - t * t) * span * slopes[i + 1]
    )


def relief(x, y):
    def bump(dx, dy, w, h):
        return exp(-(((x - dx) / w) ** 2) - ((y - dy) / h) ** 2)

    return (
        0.047 * bump(0, 1.551, 0.054, 0.115)
        + 0.076 * bump(0, 1.496, 0.067, 0.049)
        + 0.024 * bump(0, 1.397, 0.107, 0.045)
        + 0.023 * bump(0, 1.316, 0.10, 0.046)
        + sum(
            0.024 * bump(s * 0.16, 1.493, 0.077, 0.064)
            - 0.021 * bump(s * 0.119, 1.57, 0.075, 0.045)
            + 0.022 * bump(s * 0.116, 1.632, 0.079, 0.039)
            for s in [-1, 1]
        )
    )


def surface(x, y):
    rx, rz, cz = section(y)
    front = sqrt(max(0, 1 - (x / rx) ** 2))
    return cz + rz * front + relief(x, y) * front**2


def face_point(u, v):
    y = 1.258 + (0.699 * v)
    rx, rz, cz = section(y)
    a = TAU * u
    x = rx * sin(a)
    return (x, y, cz + rz * cos(a) + max(0, cos(a)) ** 2 * relief(x, y))


def skinpaint(u, v, p):
    x, y, z = p
    f = max(0, cos(u * TAU))
    cheek = exp(-(((abs(x) - 0.162) / 0.074) ** 2) - ((y - 1.474) / 0.055) ** 2)
    nose = exp(-((x / 0.057) ** 2) - ((y - 1.49) / 0.043) ** 2)
    return blend(skin, blush, f * (0.8 * cheek + 0.54 * nose))


body.grid(80, 50, face_point, skinpaint, "head")
# Curved almond-shaped eyes with iris paint in the eye surface and raised upper lashes.
for side in [-1, 1]:

    def eye_params(t):
        x = side * (0.123 + 0.077 * t)
        mid = 1.561 + 0.007 * t
        aperture = max(0, 1 - t * t) ** 0.68
        return x, mid, aperture

    def eye(u, v):
        t = 2 * u - 1
        x, mid, h = eye_params(t)
        y = mid + (v - 0.44) * 0.084 * h
        return (x, y, surface(x, y) + 0.002 + 0.016 * h * sin(pi * v))

    eyes.grid(
        24,
        12,
        eye,
        linear("ffffff"),
        "head",
        wrap=False,
        reverse=side < 0,
        texcoord=lambda u, v, p: (
            (p[0] - side * 0.123) / 0.19 + 0.5,
            0.5 - (p[1] - 1.562) / 0.122,
        ),
    )
    line = [eye(u, 1) for u in np.linspace(0, 1, 17)]
    tube(line, [0.002 + 0.006 * sin(pi * i / 16) for i in range(17)], dark, "head", 7)
    brow = []
    for i in range(13):
        t = i / 12
        x = side * (0.044 + 0.162 * t)
        y = 1.630 + 0.020 * sin(t * pi) - 0.005 * t
        brow.append((x, y, surface(x, y) + 0.004))
    tube(
        brow,
        [0.0015 + 0.014 * sin(pi * (i + 0.45) / 12.9) ** 0.8 for i in range(13)],
        hair,
        "head",
        9,
        0.72,
    )

    # Moulded pinna: outer helix rolls forward around a darker, recessed concha.
    def ear(u, v):
        profile = [
            (0.001, 0.038),
            (0.54, 0.036),
            (0.83, 0.060),
            (1, 0.048),
            (0.92, 0.008),
            (0.001, -0.028),
        ]
        r, d = profile[round(v * 5)]
        a = TAU * u
        return (
            side * (0.293 + d + 0.016 * r * cos(a)),
            1.511 + 0.081 * r * cos(a),
            -0.003 + 0.053 * r * sin(a) + 0.21 * d,
        )

    body.grid(
        24,
        5,
        ear,
        lambda u, v, p: blend(blush, skin, 0.9 * min(1, v * 2)),
        "head",
        reverse=side > 0,
    )
    for i in range(7):
        x = side * (0.118 + i * 0.015)
        y = 1.487 + 0.014 * sin(5.3 * i)
        z = surface(x, y) + 0.002
        tube(
            [(x - 0.002, y, z), (x + 0.002, y + 0.001, z)],
            [0.0026, 0.002],
            leather,
            "head",
            5,
        )
# Smile crease and fleshy lower lip follow the muzzle in profile.
for lip in [False, True]:
    line = []
    for t in np.linspace(-1, 1, 23):
        x = t * (0.085 if lip else 0.111)
        y = 1.395 + 0.018 * t * t + (0.006 * t) - (0.012 * (1 - t * t) if lip else 0)
        line.append((x, y, surface(x, y) + 0.007))
    tube(
        line,
        [0.001 + (0.005 if lip else 0.003) * sin(i * pi / 22) for i in range(23)],
        linear("c58672" if lip else "834d42"),
        "head",
        7,
        0.72,
    )


# Hairline contours around ears and nape. Broad swept locks have ridges baked into the mesh.
def scalp(u, v):
    a = TAU * u
    edge = 1.53 + 0.17 * cos(a) + 0.021 * sin(8 * a) + 0.014 * sin(11 * a)
    y = edge + (1.968 - edge) * v
    rx, rz, cz = section(min(1.956, y))
    lift = (0.019 + 0.007 * cos(19 * a + 4 * v)) * (1 - v**6)
    return ((rx + lift) * sin(a), y, cz + (rz + lift) * cos(a))


body.grid(
    64,
    15,
    scalp,
    lambda u, v, p: blend(hair, honey, 0.11 + 0.07 * cos(19 * TAU * u + 4 * v)),
    "head",
)
for i in range(6):

    def lock(u, v):
        a = -0.99 + i * 0.305 + 0.79 * v
        y = 1.664 + 0.042 * abs(i - 2) / 3 + 0.206 * v + 0.012 * sin(v * pi)
        rx, rz, cz = section(y)
        width = 0.008 + 0.19 * sin(pi * v) ** 0.62
        a += width * (u * 2 - 1)
        thick = 0.018 + 0.035 * sin(pi * u) * sin(pi * v) ** 0.6
        return ((rx + thick) * sin(a), y, cz + (rz + thick) * cos(a))

    body.grid(
        9,
        10,
        lock,
        lambda u, v, p: blend(hair, honey, 0.12 + 0.20 * sin(pi * u) ** 3),
        "head",
        wrap=False,
    )
# Straw profile includes a turned edge, crown dent and woven top projection.
profile = [
    (1.834, 0.248, 0.224, 0),
    (1.833, 0.438, 0.385, 0),
    (1.845, 0.477, 0.417, 0),
    (1.859, 0.478, 0.418, 0),
    (1.87, 0.438, 0.386, 0),
    (1.893, 0.324, 0.293, 0),
    (1.905, 0.307, 0.276, 0),
    (2.018, 0.292, 0.258, -0.014),
    (2.061, 0.26, 0.224, -0.018),
    (2.072, 0.185, 0.166, -0.016),
    (2.051, 0.062, 0.066, -0.014),
    (2.052, 0.001, 0.001, -0.014),
]


def hatbend(p, a, v):
    x, y, z = p
    return (
        x,
        y - 0.065 * x + 0.071 * (abs(x) / 0.48) ** 3 - 0.033 * (max(0, z) / 0.42) ** 3,
        z - 0.015,
    )


if role == "ashu":
    rows(
        profile,
        64,
        linear("ffefca"),
        "head",
        hatbend,
        batch=straw,
        texcoord=lambda u, v, p: (0.5 + p[0], 0.5 + p[2] * 1.1),
    )
    rows(
        [
            (1.899, 0.313, 0.28, 0),
            (1.908, 0.316, 0.281, 0),
            (1.948, 0.310, 0.276, -0.005),
            (1.955, 0.303, 0.271, -0.007),
        ],
        56,
        teal,
        "head",
        hatbend,
    )
    # A sprig of wheat tucked in the hatband. Each kernel follows the ear.
    stem = [(0.246, 1.906, 0.145), (0.285, 1.985, 0.130), (0.328, 2.062, 0.105)]
    tube(stem, [0.006, 0.005, 0.002], ochre, "head")
    for k in range(6):
        t = k / 7
        pt = np.array(stem[0]) * (1 - t) + np.array(stem[-1]) * t
        tip = pt + np.array([0.012 + 0.020 * (-1) ** k, 0.035, 0.002])
        tube([pt, (pt + tip) / 2, tip], [0.003, 0.012, 0.001], gold, "head")
elif role == "ahe":
    # Eight-panel baker boy cap with a curved peak visibly projecting forward.
    def cap(p, a, v):
        rib = 1 - 0.025 * max(0, cos(8 * a)) ** 8 * sin(pi * v)
        return (p[0] * rib, p[1] - 0.044 * cos(a) + 0.02 * sin(a), p[2] * rib)

    rows(
        [
            (1.78, 0.307, 0.30, 0),
            (1.805, 0.325, 0.310, 0),
            (1.85, 0.369, 0.345, 0),
            (1.915, 0.371, 0.361, 0.005),
            (1.975, 0.316, 0.300, 0),
            (2.018, 0.195, 0.19, -0.025),
            (2.036, 0.008, 0.008, -0.034),
        ],
        64,
        linear("fff4dc"),
        "head",
        cap,
        batch=straw,
        texcoord=lambda u, v, p: (p[0] + 0.5, p[2] + 0.5),
    )

    def peak(u, v):
        a = (u - 0.5) * 2.61
        reach = sin(pi * u) ** 0.76 * v
        return (
            sin(a) * (0.30 + 0.075 * reach),
            1.805 - 0.04 * cos(a) - 0.043 * reach,
            cos(a) * (0.303 + 0.18 * reach),
        )

    straw.grid(
        34,
        6,
        peak,
        linear("e0c2a9"),
        "head",
        wrap=False,
        texcoord=lambda u, v, p: (p[0] + 0.5, p[2] + 0.5),
    )
    rows([(1.765, 0.307, 0.298, 0), (1.80, 0.32, 0.315, 0)], 48, leather, "head", cap)
    for side in [-1, 1]:
        line = []
        for t in np.linspace(0, 1, 14):
            x = side * (0.013 + 0.122 * t)
            y = 1.447 + 0.011 * sin(pi * t) - 0.019 * t
            line.append((x, y, surface(x, y) + 0.010))
        tube(
            line,
            [0.003 + 0.015 * sin(pi * (k + 0.3) / 14) ** 0.7 for k in range(14)],
            hair,
            "head",
            9,
        )
else:
    # Printed kerchief follows the crown, with tapered tails over the braided hair.
    def kerchief(p, a, v):
        return (p[0], p[1] + 0.094 * cos(a) * (1 - v) ** 2, p[2])

    rows(
        [
            (1.665, 0.332, 0.320, -0.010),
            (1.702, 0.343, 0.328, -0.012),
            (1.79, 0.337, 0.33, -0.018),
            (1.89, 0.289, 0.287, -0.02),
            (1.956, 0.20, 0.205, -0.02),
            (1.99, 0.088, 0.10, -0.02),
            (1.996, 0.001, 0.001, -0.025),
        ],
        64,
        linear("fff7f1"),
        "head",
        kerchief,
        batch=straw,
        texcoord=lambda u, v, p: (0.5 + p[0] * 1.55, 0.5 + p[2] * 1.5),
    )
    for side in [-1, 1]:
        for strand in range(3):
            braid = []
            for t in np.linspace(0, 1, 22):
                a = 2 * pi * strand / 3 + t * 2.8 * pi
                braid.append(
                    (
                        side * (0.270 + 0.038 * t) + 0.032 * cos(a),
                        1.55 - 0.36 * t,
                        0.019 + 0.092 * t + 0.031 * sin(a),
                    )
                )
            tube(
                braid,
                [0.045 - 0.024 * k / 21 for k in range(22)],
                blend(hair, honey, 0.13 * strand),
                "head",
                9,
            )
        tube(
            [(side * 0.304, 1.218, 0.106), (side * 0.306, 1.193, 0.108)],
            [0.053, 0.046],
            rust,
            "head",
            12,
        )
    for side in [-1, 1]:

        def tail(u, v):
            return (
                side * (0.06 + 0.22 * v) + (u - 0.5) * (0.105 * (1 - v) + 0.019),
                1.66 - 0.29 * v + 0.024 * sin(pi * u),
                -0.291 - 0.044 * sin(pi * v),
            )

        straw.grid(5, 12, tail, linear("fff7ef"), "head", wrap=False)
# Neck, collar and patterned neckerchief.
rows(
    [
        (1.13, 0.112, 0.093, 0),
        (1.18, 0.104, 0.089, 0),
        (1.27, 0.089, 0.096, 0.009),
        (1.323, 0.109, 0.11, 0.029),
    ],
    24,
    skin,
    "chest",
)
rows(
    [
        (0.52, 0.21, 0.144, -0.009),
        (0.65, 0.236, 0.164, 0),
        (0.86, 0.241, 0.163, -0.008),
        (1.02, 0.253, 0.172, -0.01),
        (1.102, 0.27, 0.147, -0.01),
        (1.148, 0.19, 0.116, 0),
        (1.188, 0.105, 0.098, 0),
    ],
    40,
    shirt,
    lambda p: between("spine", "chest", (p[1] - 0.75) / 0.22),
)
rows(
    [
        (1.106, 0.171, 0.137, 0.008),
        (1.125, 0.178, 0.14, 0.009),
        (1.145, 0.161, 0.131, 0.005),
        (1.182, 0.116, 0.105, 0.007),
    ],
    36,
    rust,
    "chest",
    lambda p, a, v: (p[0], p[1] - 0.048 * (max(0, cos(a)) ** 4) * (1 - v), p[2]),
)
tube(
    [
        (0.07, 1.123, 0.121),
        (0.11, 1.088, 0.154),
        (0.10, 1.026, 0.163),
        (0.079, 0.999, 0.169),
    ],
    [0.024, 0.032, 0.023, 0.001],
    rust,
    "chest",
    12,
    0.55,
)


# Canvas bib overalls with curved side cut-outs and a raised welt pocket.
def torso_skin(p):
    return between("hips", "chest", (p[1] - 0.57) / 0.40)


def dungarees(u, v):
    a = u * TAU
    front = max(0, cos(a))
    top = 0.80 + 0.226 * front**0.65
    y = 0.459 + (top - 0.459) * v
    rx = np.interp(
        y, [0.478, 0.57, 0.73, 0.90, 1.03], [0.225, 0.253, 0.245, 0.252, 0.26]
    )
    rz = np.interp(y, [0.478, 0.57, 0.74, 1.03], [0.143, 0.18, 0.178, 0.177])
    ripple = 0.011 * cos(8 * a + 0.6) * max(0, 0.7 - v) + 0.005 * sin(
        14 * a + 7 * v
    ) * sin(pi * v)
    return (
        (rx + ripple) * sin(a),
        y - 0.032 * (1 - v) ** 6 * abs(sin(a)),
        (rz + ripple) * cos(a) - 0.003,
    )


cloth.grid(
    44,
    16,
    dungarees,
    lambda u, v, p: blend(denim, shadow, 0.20 * (1 - v) + 0.07 * cos(TAU * u * 9)),
    torso_skin,
)
for side in [-1, 1]:

    def strap(u, v):
        a = -0.27 + v * 1.90
        return (
            side * (0.141 + 0.022 * sin(a)) + (u - 0.5) * 0.056,
            1.006 + 0.146 * sin(a),
            0.165 * cos(a) - 0.006,
        )

    body.grid(3, 18, strap, teal, "chest", wrap=False)
    x = side * 0.143
    tube(
        [(x, 1.002, 0.17), (x, 1.002, 0.186), (x, 1.002, 0.188)],
        [0.021, 0.019, 0.001],
        gold,
        "chest",
        12,
    )


def pocket(u, v):
    return (
        (u - 0.5) * (0.156 + 0.043 * v),
        0.794 + 0.099 * v + 0.017 * abs(2 * u - 1) * (1 - v),
        0.202 - 0.011 * (2 * u - 1) ** 2,
    )


cloth.grid(12, 5, pocket, linear("537977"), "chest", wrap=False)
tube(
    [pocket(0, 1), pocket(0.5, 1), pocket(1, 1)],
    [0.004, 0.004, 0.004],
    ochre,
    "chest",
    6,
)
for u, v in [(0, 0.3), (0.13, 0), (0.87, 0), (1, 0.3)]:
    edge = [pocket(u + t * 0.09, v) for t in [0, 0.5, 1]]
    tube(edge, [0.0018] * 3, ochre, "chest", 5)
# Merchant's half apron and the hostess's pleated skirt have distinct hems in silhouette.
if role in ("ahe", "xiaoman"):

    def tailoring(u, v):
        a = (u - 0.5) * 3.55 if role == "ahe" else u * TAU
        fold = (0.017 if role == "xiaoman" else 0.009) * cos(14 * a) * (1 - v)
        hem = 0.39 if role == "ahe" else 0.30
        radius = (0.328 if role == "xiaoman" else 0.295) * (1 - v) + 0.252 * v + fold
        return (
            sin(a) * radius,
            hem + (0.805 - hem) * v + 0.012 * (1 - v) * cos(7 * a),
            cos(a) * (0.76 * radius + 0.020) - 0.003,
        )

    cloth.grid(
        56,
        13,
        tailoring,
        linear("ba8659" if role == "ahe" else "7989a7"),
        torso_skin,
        wrap=role == "xiaoman",
    )
    hem = [tailoring(t, 0.075) for t in np.linspace(0, 1, 57)]
    tube(hem, [0.005] * len(hem), ochre if role == "ahe" else cuff, torso_skin, 6)
    rows(
        [(0.778, 0.259, 0.207, 0), (0.813, 0.257, 0.207, 0)],
        40,
        leather if role == "ahe" else rust,
        torso_skin,
    )
# Rolled sleeves and elbows follow the original animation weights; sculpt curled fingers around the grip.
for s, side in [(1, "l"), (-1, "r")]:
    upper, lower, wrist, hand = [
        f"{k}.{side}" for k in ("upperarm", "lowerarm", "wrist", "hand")
    ]

    def sleeve(p):
        return between(upper, lower, (abs(p[0]) - 0.407) / 0.092)

    def arm_band(shape, col, bones):
        def point(u, v):
            x, ry, rz, offset = shape[round(v * (len(shape) - 1))]
            a = u * TAU
            return (
                s * x,
                1.106 + offset + ry * cos(a),
                rz * sin(a) - 0.01 * sin(pi * v),
            )

        (cloth if col is shirt or col is cuff else body).grid(
            22, len(shape) - 1, point, col, bones, reverse=s < 0
        )

    arm_band(
        [
            (0.085, 0.012, 0.018, 0),
            (0.134, 0.09, 0.098, 0),
            (0.204, 0.132, 0.132, 0),
            (0.275, 0.129, 0.131, 0.007),
            (0.321, 0.105, 0.117, 0),
            (0.395, 0.093, 0.105, 0.005),
            (0.428, 0.10, 0.112, 0.002),
            (0.455, 0.081, 0.095, 0),
            (0.515, 0.086, 0.094, 0.004),
        ],
        shirt,
        sleeve,
    )
    arm_band(
        [
            (0.489, 0.083, 0.09, 0),
            (0.506, 0.102, 0.107, 0),
            (0.528, 0.105, 0.108, 0),
            (0.537, 0.096, 0.10, 0),
            (0.553, 0.099, 0.103, 0),
            (0.566, 0.080, 0.088, 0),
        ],
        cuff,
        lower,
    )
    arm_band(
        [
            (0.552, 0.074, 0.075, 0),
            (0.61, 0.08, 0.082, -0.004),
            (0.669, 0.064, 0.070, -0.008),
            (0.739, 0.047, 0.054, -0.006),
            (0.765, 0.045, 0.05, 0),
        ],
        skin,
        lambda p: between(lower, wrist, (abs(p[0]) - 0.66) / 0.084),
    )
    arm_band(
        [
            (0.724, 0.043, 0.051, 0),
            (0.759, 0.060, 0.065, -0.004),
            (0.800, 0.065, 0.080, -0.009),
            (0.843, 0.051, 0.082, -0.015),
            (0.865, 0.037, 0.073, -0.017),
            (0.871, 0.006, 0.045, -0.020),
        ],
        skin,
        lambda p: between(wrist, hand, (abs(p[0]) - 0.74) / 0.065),
    )
    for fi in range(4):
        z = 0.053 - fi * 0.034
        reach = [0.056, 0.068, 0.057, 0.041][fi]
        x = 0.837 - fi * 0.002
        tube(
            [
                (s * x, 1.094, z),
                (s * (x + 0.025), 1.086, z + 0.004),
                (s * (x + reach), 1.061, z + 0.004),
                (s * (x + reach + 0.002), 1.036, z),
                (s * (x + reach - 0.018), 1.025, z - 0.003),
            ],
            [0.021, 0.021, 0.019, 0.015, 0.008],
            skin,
            hand,
            9,
        )
    tube(
        [
            (s * 0.78, 1.095, 0.049),
            (s * 0.795, 1.065, 0.084),
            (s * 0.812, 1.043, 0.085),
            (s * 0.833, 1.039, 0.071),
        ],
        [0.031, 0.029, 0.024, 0.013],
        skin,
        hand,
        11,
    )
    # Trouser folds, boot shaft, solid welt and rounded toe box.
    thigh, knee, foot = [f"{k}.{side}" for k in ("upperleg", "lowerleg", "foot")]
    offset = lambda p, a, v: (p[0] + s * 0.165, p[1], p[2])
    leg = lambda p: between(knee, thigh, (p[1] - 0.25) / 0.105)
    rows(
        [
            (0.123, 0.074, 0.075, 0.005),
            (0.219, 0.079, 0.085, 0.005),
            (0.257, 0.095, 0.088, 0.008),
            (0.277, 0.087, 0.081, 0.016),
            (0.31, 0.090, 0.104, 0.021),
            (0.373, 0.107, 0.108, 0.012),
            (0.448, 0.111, 0.118, 0),
            (0.519, 0.116, 0.139, -0.003),
            (0.555, 0.11, 0.118, -0.003),
            (0.578, 0.085, 0.091, -0.004),
            (0.599, 0.008, 0.012, -0.005),
        ],
        24,
        denim,
        leg,
        offset,
        batch=cloth,
    )
    rows(
        [
            (0.012, 0.098, 0.170, 0.051),
            (0.024, 0.107, 0.181, 0.051),
            (0.045, 0.108, 0.181, 0.052),
            (0.055, 0.102, 0.175, 0.052),
        ],
        28,
        sole,
        foot,
        offset,
    )
    rows(
        [
            (0.049, 0.101, 0.176, 0.051),
            (0.079, 0.097, 0.17, 0.049),
            (0.101, 0.089, 0.149, 0.043),
            (0.123, 0.081, 0.12, 0.026),
            (0.154, 0.086, 0.09, -0.004),
            (0.199, 0.088, 0.09, -0.008),
            (0.215, 0.093, 0.092, -0.006),
            (0.229, 0.09, 0.089, -0.006),
            (0.228, 0.072, 0.072, -0.006),
            (0.213, 0.001, 0.001, -0.006),
        ],
        28,
        leather,
        foot,
        offset,
    )
    for j in range(2):
        y = 0.129 + j * 0.026
        z = 0.127 - j * 0.026
        tube(
            [
                (s * 0.165 - 0.044, y, z - 0.018),
                (s * 0.165, y + 0.006, z),
                (s * 0.165 + 0.044, y, z - 0.018),
            ],
            [0.006, 0.007, 0.006],
            ochre,
            foot,
            6,
        )

# Carry over only the animation and bind matrices from the CC0 source, remapping their buffers.
binary = bytearray()
views = []
access = []
mapped = {}


def view(data, target=None):
    binary.extend(b"\0" * (-len(binary) % 4))
    i = len(views)
    item = {"buffer": 0, "byteOffset": len(binary), "byteLength": len(data)}
    if target:
        item["target"] = target
    views.append(item)
    binary.extend(data)
    return i


def old_accessor(i):
    if i not in mapped:
        a = rig["accessors"][i].copy()
        b = rig["bufferViews"][a["bufferView"]]
        o = b.get("byteOffset", 0)
        a["bufferView"] = view(payload[o : o + b["byteLength"]])
        mapped[i] = len(access)
        access.append(a)
        if "byteStride" in b:
            views[a["bufferView"]]["byteStride"] = b["byteStride"]
    return mapped[i]


rig["skins"][0]["inverseBindMatrices"] = old_accessor(
    rig["skins"][0]["inverseBindMatrices"]
)
for clip in rig["animations"]:
    for samp in clip["samplers"]:
        for k in ["input", "output"]:
            samp[k] = old_accessor(samp[k])


def attribute(data, component, kind, target=34962, bounds=False, normalized=False):
    arr = np.asarray(data, dtype={5126: "<f4", 5121: "u1", 5123: "<u2"}[component])
    a = {
        "bufferView": view(arr.tobytes(), target),
        "componentType": component,
        "type": kind,
        "count": len(arr),
    }
    if bounds:
        a.update(min=arr.min(axis=0).tolist(), max=arr.max(axis=0).tolist())
    if normalized:
        a["normalized"] = True
    access.append(a)
    return len(access) - 1


def primitive(b, material):
    p = np.array(b.pos)
    f = np.array(b.faces)
    n = np.zeros_like(p)
    cross = np.cross(p[f[:, 1]] - p[f[:, 0]], p[f[:, 2]] - p[f[:, 0]])
    for i in range(3):
        np.add.at(n, f[:, i], cross)
    mag = np.linalg.norm(n, axis=1)
    n /= np.maximum(mag[:, None], 1e-10)
    n[mag < 1e-10] = [0, 1, 0]
    attrs = {
        "POSITION": attribute(p, 5126, "VEC3", bounds=True),
        "NORMAL": attribute(n, 5126, "VEC3"),
        "COLOR_0": attribute(
            np.column_stack(
                (np.rint(np.clip(b.colors, 0, 1) * 255), np.full(len(p), 255))
            ),
            5121,
            "VEC4",
            normalized=True,
        ),
        "JOINTS_0": attribute(b.joints, 5121, "VEC4"),
        "WEIGHTS_0": attribute(b.weights, 5126, "VEC4"),
    }
    if material:
        attrs["TEXCOORD_0"] = attribute(b.uv, 5126, "VEC2")
    return {
        "attributes": attrs,
        "indices": attribute(f.flatten(), 5123, "SCALAR", 34963),
        "material": material,
    }


primitives = [
    primitive(body, 0),
    primitive(straw, 1),
    primitive(eyes, 2),
    primitive(cloth, 3),
]
# The six original render nodes are siblings beneath Rig and are never animation targets.
old_nodes = {i for i, n in enumerate(rig["nodes"]) if "mesh" in n}
host = next(n for n in rig["nodes"] if n["name"] == "Rig")
host["children"] = [i for i in host["children"] if i not in old_nodes] + [
    len(rig["nodes"])
]
for i in old_nodes:
    rig["nodes"][i] = {"name": "retired-" + str(i)}
rig["nodes"].append({"name": character_name, "mesh": 0, "skin": 0})
rig["meshes"] = [
    {"name": character_name + "_VillageWorkwear", "primitives": primitives}
]
hat = io.BytesIO()
Image.open(FARM / "materials/village-lane" / (textile + ".webp")).convert("RGB").save(
    hat, format="JPEG", quality=84
)
# A small eye paint map gives the iris, pupil and catchlight smooth edges at any camera angle.
y_grid, x_grid = np.mgrid[:192, :256]
x = (x_grid + 0.5) / 256 - 0.5
y = 0.5 - (y_grid + 0.5) / 192
radius = np.sqrt((x * 0.19 / 0.038) ** 2 + ((y * 0.122 - 0.004) / 0.041) ** 2)
phi = np.arctan2(y * 0.122, x * 0.19)
canvas = np.full((192, 256, 3), [246.0, 227.0, 203.0])
iris = (
    np.array([132.0, 94.0, 57.0])
    + (9 * np.sin(phi * 20) + 7 * np.cos(phi * 33) - 18 * y)[:, :, None]
)
canvas[radius < 1.04] = [69.0, 50.0, 37.0]
canvas[radius < 0.9] = iris[radius < 0.9]
canvas[radius < 0.56] = [51.0, 39.0, 31.0]
glint = (x + 0.073) ** 2 / 0.033**2 + (y - 0.12) ** 2 / 0.058**2
canvas[glint < 1] = [255.0, 246.0, 216.0]
paint = io.BytesIO()
Image.fromarray(canvas.clip(0, 255).astype("uint8")).save(paint, format="PNG")
rig["images"] = [
    {"bufferView": view(hat.getvalue()), "mimeType": "image/jpeg"},
    {"bufferView": view(paint.getvalue()), "mimeType": "image/png"},
]
swatch = (
    Image.open(FARM / "models/kaykit-gardener/look/sage-linen.webp")
    .convert("L")
    .resize((128, 128))
)
grain = np.asarray(swatch).astype(float)
grain = np.clip(235 + (grain - grain.mean()) * 1.9, 175, 255).astype("uint8")
fabric = io.BytesIO()
Image.fromarray(grain).convert("RGB").save(fabric, format="JPEG", quality=85)
rig["images"].append({"bufferView": view(fabric.getvalue()), "mimeType": "image/jpeg"})
rig["textures"] = [{"source": 0}, {"source": 1}, {"source": 2}]
rig.pop("samplers", None)
rig["materials"] = [
    {
        "name": "Painted workwear",
        "pbrMetallicRoughness": {"metallicFactor": 0, "roughnessFactor": 0.83},
    },
    {
        "name": textile,
        "doubleSided": True,
        "pbrMetallicRoughness": {
            "baseColorTexture": {"index": 0},
            "metallicFactor": 0,
            "roughnessFactor": 0.95,
        },
    },
]
rig["materials"].append(
    {
        "name": "Iris and sclera",
        "pbrMetallicRoughness": {
            "baseColorTexture": {"index": 1},
            "roughnessFactor": 0.50,
            "metallicFactor": 0,
        },
    }
)
rig["materials"].append(
    {
        "name": "Washed work canvas",
        "pbrMetallicRoughness": {
            "baseColorTexture": {"index": 2},
            "roughnessFactor": 0.95,
            "metallicFactor": 0,
        },
    }
)
rig.update(
    accessors=access,
    bufferViews=views,
    buffers=[{"byteLength": len(binary)}],
    asset={"version": "2.0", "generator": "TOKEN Farm " + character_name},
)
text = json.dumps(rig, separators=(",", ":")).encode()
text += b" " * (-len(text) % 4)
binary.extend(b"\0" * (-len(binary) % 4))
glb = (
    struct.pack(
        "<4s4I", b"glTF", 2, 28 + len(text) + len(binary), len(text), 0x4E4F534A
    )
    + text
    + struct.pack("<2I", len(binary), 0x004E4942)
    + binary
)
OUT.mkdir(exist_ok=True)
(OUT / (role + ".glb")).write_bytes(glb)
(OUT / "manifest.json").write_text(
    json.dumps(
        dict(
            mesh="Original character modelling and vertex paint: " + character_name,
            rig="KayKit Adventurers CC0, ../kaykit-gardener/LICENSE.txt",
            animation_source_sha256=hashlib.sha256(raw).hexdigest(),
            linen="Existing sage linen from ../kaykit-gardener/look/manifest.json",
            hat=textile + " from ../../materials/village-lane/manifest.json",
            recipe="python frontend/tools/build-farm-gardener-study.py " + role,
            triangles=sum(len(b.faces) for b in [body, straw, eyes, cloth]),
            bytes=len(glb),
            sha256=hashlib.sha256(glb).hexdigest(),
        ),
        indent=2,
    )
    + "\n"
)
