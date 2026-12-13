"""Parametric surfaces for Cantabile. All lengths are in music-box barrel radii."""

from math import cos, pi, sin, tau

import numpy as np
from scipy.interpolate import PchipInterpolator


class Mesh:
    def __init__(self):
        self.vertices = []
        self.faces = []
        self.size = 0

    def grid(self, x, y, z, u, v, material, joint):
        p = np.stack(np.broadcast_arrays(x, y, z), axis=2)
        a, b = np.gradient(p, axis=(0, 1))
        n = np.cross(a, b)
        n /= np.maximum(1e-15, np.linalg.norm(n, axis=2, keepdims=True))
        vertex = np.dstack(
            [
                p,
                n,
                *np.broadcast_arrays(u, v, p[:, :, 0])[:2],
                np.full(p.shape[:2], material),
                np.full(p.shape[:2], joint),
            ]
        )
        self.vertices.append(vertex.reshape(-1, 10))
        w = p.shape[1]
        first = np.arange(p.shape[0] * w).reshape(-1, w)[:-1, :-1].flatten() + self.size
        self.faces.append((first[:, None] + [0, 1, w, w, w + 1, 1]).reshape(-1, 3))
        self.size += vertex.shape[0] * w

    def arrays(self):
        return np.ascontiguousarray(np.vstack(self.vertices), dtype="f"), np.ascontiguousarray(
            np.vstack(self.faces), dtype="i"
        )

    def ellipsoid(self, center, radii, material, joint, n=12):
        u, v = uv(n, n * 2)
        b = (u - 0.5) * (pi - 0.0001)
        a = tau * v
        x, y, z = center
        self.grid(
            x + radii[0] * np.sin(b),
            y + radii[1] * np.cos(b) * np.sin(a),
            z + radii[2] * np.cos(b) * np.cos(a),
            u,
            v,
            material,
            joint,
        )

    def lathe(self, profile, material, joint, teeth=0, y=0, z=0, res=140):
        # The silhouette includes rounded bevels, recessed hubs and involute-like teeth.
        u, v = uv(len(profile) - 1, max(res, teeth * 12))
        x, r = np.asarray(profile).T[:, :, None]
        a = tau * v
        if teeth:
            r = r * (1 + 0.068 * np.clip(0.5 + 1.12 * np.cos(a * teeth), 0, 1))
        self.grid(x, y + r * np.sin(a), z + r * np.cos(a), u, v, material, joint)


def uv(n, m):
    return np.linspace(0, 1, n + 1)[:, None], np.linspace(0, 1, m + 1)[None, :]


def fit(u, knots, *values):
    return [PchipInterpolator(knots, v)(u) for v in values]


def whale():
    m = Mesh()
    # Humpback profile, three independent longitudinal curves for back, throat and beam.
    knots = [-4.1, -3.7, -3.25, -2.3, -1.25, -0.4, 0.6, 1.35, 1.96, 2.48, 3.08, 3.62, 3.94, 4.04]
    top = [0.08, 0.14, 0.23, 0.39, 0.63, 0.78, 0.85, 0.82, 0.74, 0.6, 0.475, 0.385, 0.287, 0.19]
    lower = [
        -0.06,
        -0.12,
        -0.19,
        -0.365,
        -0.58,
        -0.77,
        -0.89,
        -0.91,
        -0.855,
        -0.75,
        -0.52,
        -0.21,
        0.06,
        0.175,
    ]
    beam = [
        0.11,
        0.135,
        0.135,
        0.263,
        0.48,
        0.677,
        0.77,
        0.775,
        0.72,
        0.62,
        0.5,
        0.326,
        0.165,
        0.009,
    ]
    u, v = uv(218, 112)
    x = -4.1 + 8.14 * u
    high, low, b = fit(x, knots, top, lower, beam)
    a = tau * v
    y = (high + low) * 0.5 + (high - low) * 0.5 * np.sin(a)
    # Ventral pleats meet the curved jawline.
    mouth = 0.068 - 0.106 * np.exp(-(((x - 2.02) / 0.72) ** 2)) + 0.108 * ((x - 2.2) / 1.84) ** 2
    fold = np.exp(-(((y - mouth) / 0.023) ** 2)) * np.clip((x - 1.7) * 4, 0, 1)
    z = b * np.cos(a) * (1 - 0.035 * fold)
    m.grid(x, y, z, u, v, 1, -1)
    for side in [-1, 1]:
        # Horizontal flukes, swept at the tips. A shallow notch separates them.
        u, v = uv(67, 28)
        lead, trail = fit(
            u,
            [0, 0.18, 0.48, 0.8, 1],
            [-3.52, -3.61, -3.78, -4.27, -4.94],
            [-4.24, -4.34, -4.33, -4.47, -4.96],
        )
        xx = (lead + trail) * 0.5 + 0.5 * (lead - trail) * np.cos(v * tau)
        yy = (0.11 * (1 - u) + 0.005) * np.sin(v * tau) + 0.18 * u**2
        zz = u * 1.83 * side
        m.grid(xx, yy, zz, u, v, 2, -1)
        # Long, knobbled pectoral fins with a rounded leading edge.
        u, v = uv(94, 30)
        width = fit(u, [0, 0.18, 0.55, 0.86, 1], [0.21, 0.365, 0.279, 0.136, 0.005])[0]
        xx = 1.14 - 2.49 * u + width * np.cos(v * tau) + 0.019 * np.cos(u * 67)
        yy = -0.22 - 0.92 * u - 0.36 * np.sin(u * pi) + width * 0.33 * np.sin(v * tau)
        zz = (0.535 + 1.47 * u - 0.13 * np.sin(u * tau)) * side
        m.grid(xx, yy, zz, u, v, 3, -1)
        # A gold socket, dark vitreous iris and pinprick of reflected light.
        for r, h, d, mat in [
            (0.099, 0.073, 0.708, 6),
            (0.077, 0.054, 0.726, 5),
            (0.034, 0.035, 0.754, 6),
            (0.026, 0.03, 0.765, 5),
            (0.011, 0.011, 0.787, 7),
        ]:
            m.ellipsoid(
                (1.97 + (0.009 if mat == 7 else 0), 0.044 + (0.012 if mat == 7 else 0), side * d),
                (r, h, r * 0.39),
                mat,
                -1,
            )
        for j in range(10):
            xx = 2.48 + j * 0.151
            high, low, b = [float(v) for v in fit(xx, knots, top, lower, beam)]
            ang = 0.33 + 0.14 * sin(2.42 * j)
            yy = (high + low) * 0.5 + (high - low) * 0.5 * sin(ang)
            m.ellipsoid((xx, yy, b * side * cos(ang)), (0.042, 0.025, 0.022), 6, -1, 5)
    u, v = uv(25, 24)
    m.grid(
        -1.51 - 0.55 * u + 0.52 * (1 - u) ** 1.6 * np.cos(v * tau),
        0.442 + 0.402 * u,
        0.13 * (1 - u) * np.sin(v * tau),
        u,
        v,
        4,
        -1,
    )
    return m


def mechanism():
    m = Mesh()
    # Blue enamel cylinder, recessed brass endcaps, spindle and rotating wheels.
    m.lathe([(-2.52, 0.99), (2.52, 0.99)], 13, 1, res=192)
    m.lathe([(-3.91, 0.19), (3.91, 0.19)], 10, 1)
    for s in (-1, 1):

        def profile(xr):
            return [(s * x, r) for x, r in xr]

        m.lathe(
            profile(
                [
                    (2.38, 0.99),
                    (2.39, 1.026),
                    (2.42, 1.045),
                    (2.56, 1.045),
                    (2.58, 1.027),
                    (2.595, 0.99),
                    (2.595, 0.3),
                    (2.61, 0.255),
                    (2.8, 0.21),
                ]
            ),
            10,
            1,
        )
        m.lathe(
            profile(
                [(2.638, 0.29), (2.64, 1), (2.66, 1.06), (2.82, 1.06), (2.85, 1), (2.85, 0.29)]
            ),
            10,
            1,
            58,
        )
        m.lathe(
            profile(
                [
                    (2.858, 0.85),
                    (2.88, 0.88),
                    (2.924, 0.86),
                    (2.94, 0.81),
                    (2.94, 0.37),
                    (2.99, 0.33),
                    (3.23, 0.33),
                    (3.25, 0.27),
                    (3.25, 0.19),
                ]
            ),
            10,
            1,
        )
        for k in range(7):
            r = 0.387 + 0.064 * k
            m.lathe(
                profile([(2.93, r - 0.017), (2.957, r), (2.93, r + 0.011)]), 11 if k % 2 else 12, 1
            )
        for k in range(8):
            a = tau * k / 8
            m.ellipsoid((s * 2.956, 0.7 * sin(a), 0.7 * cos(a)), (0.043, 0.061, 0.061), 12, 1, 7)
        # Secondary escapement intersects the drive at a different ratio.
        m.lathe(
            profile(
                [
                    (2.652, 0.02),
                    (2.652, 0.635),
                    (2.68, 0.681),
                    (2.81, 0.681),
                    (2.84, 0.648),
                    (2.84, 0.02),
                ]
            ),
            10,
            2,
            36,
            y=-1.24,
            z=-1.377,
        )
        m.lathe(
            profile([(2.848, 0.45), (2.864, 0.47), (2.87, 0.46), (2.873, 0.193), (3.19, 0.155)]),
            11,
            2,
            y=-1.24,
            z=-1.377,
        )
    # Piano-black stepped plinth and the two brass bearing supports.
    for y, r, mat in [(-2.29, 0.23, 11), (-2.46, 0.061, 10), (-2.12, 0.053, 10)]:
        u, v = uv(3, 80)
        a = np.sin(v * tau)
        b = np.cos(v * tau)
        m.grid(
            (u - 0.5) * 7.92,
            y + r * np.sign(a) * abs(a) ** 0.29,
            1.66 * np.sign(b) * abs(b) ** 0.38,
            u,
            v,
            mat,
            0,
        )
    for side in (-1, 1):
        u, v = uv(32, 40)
        m.grid(
            side * 3.49 + 0.208 * np.cos(v * tau),
            0.09 - 2.31 * u,
            (0.34 + 0.54 * u**3) * np.sin(v * tau),
            u,
            v,
            10,
            0,
        )
        m.ellipsoid((side * 3.49, 0, 0), (0.339, 0.501, 0.488), 10, 0, 33)
        for off, r in [(0, 0.4), (0.12, 0.31), (0.24, 0.16)]:
            m.lathe(
                [
                    (side * (3.75 + off), 0.003),
                    (side * (3.75 + off), r),
                    (side * (3.84 + off), r),
                    (side * (3.88 + off), 0.003),
                ],
                10,
                0,
            )
    for i in range(35):
        x = -2.295 + 0.135 * i
        m.lathe([(x - 0.004, 0.99), (x, 0.994), (x + 0.004, 0.99)], 10, 1, res=84)
        for j in range(3 + (i % 2)):
            a = tau * ((j + (0.65 * i) % 1) / 3.8 + 0.15 * sin(2 * i))
            h = 1.017
            m.ellipsoid((x, h * sin(a), h * cos(a)), (0.034, 0.061, 0.061), 15, 1, 5)
        # The tines sit over the cylinder and are individually sprung by the music.
        a, v = uv(15, 24)
        y = -0.19 - 1.84 * a
        width = 0.057
        q = np.sin(v * tau)
        r = np.cos(v * tau)
        xx = x + width * np.sign(q) * abs(q) ** 0.28
        z = 1.052 - 0.18 * a + 0.041 * np.sign(r) * abs(r) ** 0.45
        m.grid(xx, y, z, a, v, 14, 10 + i)
    m.lathe([(-2.78, 0.18), (2.78, 0.18)], 10, 0, y=-1.75, z=0.94)
    for j in range(9):
        m.ellipsoid((j * 0.56 - 2.24, -1.75, 1.095), (0.078, 0.078, 0.061), 12, 0, 8)
    return m
