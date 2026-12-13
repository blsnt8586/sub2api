"""GPU backgrounds, robot arm and benchmark transitions."""

from math import atan2, cos, degrees, pi, sin, sqrt
from pathlib import Path

import numpy as np
import skia as sk

import film as f
import panels as p
from film import ease, line, text, white
from panels import ring, smooth

SHOT = 5
KERNEL = f.cp.RawKernel(
    Path(__file__).with_suffix(".cu").read_text(), "paint", options=("--use_fast_math",)
)


def render(id, t):
    KERNEL((120, 68), (16, 16), (f.gpu, np.int32(id), np.float32(t)))
    pixels = f.gpu.get()
    f.bind(pixels)
    return pixels


def manipulator(t):
    c = f.canvas
    dark, ice = 0xFF091539, 0xFF55E8FF
    metal = [0xFF273B73, 0xFFA7CEFF, white, 0xFF849FC8, 0xFF405689, 0xFF172765]

    def casing(x, y, X, Y, width, colors):
        c.save()
        c.translate(x, y)
        c.rotate(degrees(atan2(Y - y, X - x)))
        r = width * 0.5
        length = sqrt((X - x) ** 2 + (Y - y) ** 2)
        c.drawRoundRect(
            sk.Rect.MakeXYWH(-r, -r, length + 2 * r, width),
            r,
            r,
            sk.Paint(Shader=f.gradient(0, -r, 0, r, colors), AntiAlias=True),
        )
        c.restore()

    def joint(x, y, r):
        for s, colors in [
            (1, metal),
            (0.86, [dark, 0xFF37539B, dark]),
            (0.62, metal),
            (0.46, [dark, dark]),
        ]:
            c.drawCircle(
                x,
                y,
                r * s,
                sk.Paint(
                    Shader=f.gradient(x - r * s, y - r * s, x + r * s, y + r * s, colors),
                    AntiAlias=True,
                ),
            )
        for n in range(12):
            theta = n * pi / 6 + t * 0.57
            f.circle(x + 0.73 * r * cos(theta), y + 0.73 * r * sin(theta), 2.2, ice, 0.93)
        f.aura(x, y, r * 0.87, ice, 0.74)
        ring(x, y, 0.29 * r, white, 2.6, 0.9)

    move = smooth(t, 2.5, 5.5)
    grip = ease(t, 1.55, 1.9) - ease(t, 6.06, 6.38)
    dx = 1240 + 424 * move
    dy = 756 - 247 * sin(pi * move)
    wy = dy - 140 - 136 * (1 - smooth(t, 0.16, 1.54) + smooth(t, 6.42, 7.8))
    vx, vy = dx - 1020, wy - 581
    h = sqrt(355**2 / (vx * vx + vy * vy) - 0.25)
    ex, ey = 1020 + vx / 2 + vy * h, 581 + vy / 2 - vx * h
    f.aura(1420, 525, 535, 0xFF3752FF, 0.31)
    for k in range(55):
        a = k / 54
        f.circle(1240 + 424 * a, 756 - 247 * sin(pi * a), 2.4, ice, 0.78 if a <= move else 0.32)
    for x in (1240, 1664):
        casing(x - 73, 822, x + 73, 822, 30, metal)
        line(x - 67, 822, x + 67, 822, ice, 3)
    casing(1020, 586, 1020, 769, 109, metal)
    casing(946, 796, 1094, 796, 59, metal)
    for x, y, X, Y in [(1020, 581, ex, ey), (ex, ey, dx, wy)]:
        casing(x, y, X, Y, 85, metal)
        casing(x, y, X, Y, 44, [0xFF6078BC, dark, dark, 0xFF495888])
        line(x, y, X, Y, ice, 4)
        m = 0.19 + 0.6 * (0.5 + 0.5 * cos(2.25 * t))
        p.spark(x + (X - x) * m, y + (Y - y) * m, ice, 0.8, 0.37)
    for sign in [-1, 1]:
        x = dx + sign * (93 - 31 * grip)
        casing(dx, wy, x, wy + 66, 24, metal)
        casing(x, wy + 66, x, wy + 152, 23, metal)
        joint(x, wy + 66, 18)
    for x, y, r in [(1020, 581, 70), (ex, ey, 61), (dx, wy, 44)]:
        joint(x, y, r)
    c.drawRoundRect(
        sk.Rect.MakeXYWH(dx - 51, dy - 51, 102, 102),
        12,
        12,
        sk.Paint(
            Shader=f.gradient(
                dx - 51, dy - 51, dx + 51, dy + 51, [white, p.mint, 0xFF3979D9, p.mint]
            ),
            AntiAlias=True,
        ),
    )
    f.rect(dx - 43, dy - 43, 86, 86, dark, 0.83, 10)
    for k in range(3):
        a = t * 1.69 + k * pi / 3
        points = [
            (dx + 34 * cos(a + j * pi * 0.5), dy + 34 * sin(a + j * pi * 0.5)) for j in range(5)
        ]
        stroke(points, p.mint, 2.2, 0.91)
    f.aura(dx, dy, 132, p.mint, 0.18 + 0.42 * grip)
    text("运动示意", 1795, 961, 30, p.soft, "regular", 1)


def panel(i, t):
    pixels = render(i, t)
    source, draw = p.SCENES[i]
    c = f.canvas
    col = p.COLORS[i]
    c.save()
    arrival = 1 - smooth(t, -0.25, 0.63)
    c.translate(960 + 61 * arrival, 540 + 18 * arrival)
    c.scale(1 - 0.052 * arrival, 1 - 0.052 * arrival)
    c.translate(-960, -540)
    # Keep the lettering still once the data lands. Animate mechanical motion separately.
    clock = max(0, t) * 2.25
    if i in (1, 2):
        draw(clock, 1, i == 2, medal=lambda *args: p.emblem(t, col, *args))
    elif i == 3:
        draw(max(t, 0) * 1.32, 1)
    elif i == 4:
        clock = max(t, 0) * 1.6
        draw(clock, 1)
        manipulator(clock)
    else:
        draw(clock, 1)
    if i in (4, 6, 7, 8):
        p.motion(i, clock, col)
    c.restore()
    text("X    /    " + source, 118, 99, 32, col, "semi")
    text("2026.12.12", 1799, 99, 32, p.soft, "mono", 1)
    if i:
        text("GPT-6.3 Astra", 960, 99, 33, white, "semi", 0.5)
    for n in range(9):
        x = 118 + n * 188
        line(x, 131, x + 174, 131, col if n <= i else p.soft, 2, 0.91 if n < i else 0.22)
    x = 118 + 188 * i
    v = x + 174 * f.clamp(t / SHOT)
    line(x, 131, v, 131, col, 3)
    p.spark(v, 131, col, 0.98, 0.65)
    return pixels


def main(t):
    cut = round(t / SHOT)
    delta = t - cut * SHOT
    if 0 < cut < 9 and abs(delta) < 0.31:
        # Iris follows the last visual focus instead of covering the two panels in text.
        u = ease(delta, -0.31, 0.31)
        x = 436 if cut in (2, 3) else 1400 if cut < 7 else 960
        r = 1740 * u
        old = panel(cut - 1, SHOT + delta)
        new = panel(cut, delta)
        f.bind(old)
        c = f.canvas
        mask = sk.Path()
        mask.addCircle(x, 540, r)
        c.save()
        c.clipPath(mask, doAntiAlias=True)
        c.drawImage(sk.Image.fromarray(new), 0, 0)
        c.restore()
        for w, a in [(124, 0.06), (55, 0.13), (18, 0.28), (3, 1)]:
            ring(x, 540, r, white if w == 3 else p.COLORS[cut], w, a * ease(u, 0, 0.12))
        return old
    i = int(t // SHOT)
    img = panel(i, t - i * SHOT)
    if t > 44.47:
        u = ease(t, 44.47, 45)
        f.rect(0, 0, 1920, 1080, 0xFF020516, u)
        p.spark(960, 540, p.GOLD, u, 0.74)
    return img


def stroke(points, col, w, a, shader=None):
    brush = f.paint(col, a)
    if shader is not None:
        brush.setShader(shader)
    brush.setStyle(sk.Paint.kStroke_Style)
    brush.setStrokeWidth(w)
    curve = sk.Path()
    curve.addPoly(points, False)
    f.canvas.drawPath(curve, brush)
