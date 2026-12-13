"""Shared GPU frame, Skia drawing helpers and 1080p60 encoder."""

import subprocess as sp
from functools import lru_cache
from pathlib import Path
from time import monotonic

import cupy as cp
import cv2
import imageio_ffmpeg
import skia as sk

ROOT = Path(__file__).resolve().parents[3]

W, H, FPS = 1920, 1080, 60
cv2.setNumThreads(2)

gpu = cp.empty((H, W, 4), cp.uint8)


def save(path, a):
    cv2.imwrite(str(path), cv2.cvtColor(a, cv2.COLOR_RGBA2BGR), [cv2.IMWRITE_JPEG_QUALITY, 96])


# All times are absolute for deterministic frame stepping and seamless chapter exports.
white = 0xFFF6F7FC


def clamp(v):
    return min(1, max(0, v))


def ease(t, a, b):
    q = clamp((t - a) / (b - a))
    return q * q * (3 - 2 * q)


def color(col, alpha=1):
    return int(clamp(alpha) * 255 + 0.5) << 24 | col & 0xFFFFFF


def bind(a):
    global canvas, surf
    surf = sk.Surface.MakeRasterDirect(
        sk.ImageInfo.Make(W, H, sk.kRGBA_8888_ColorType, sk.kOpaque_AlphaType), a, a.strides[0]
    )
    canvas = surf.getCanvas()


@lru_cache(None)
def face(which):
    name = {
        "zh": "opentype/noto/NotoSansCJK-Bold.ttc",
        "regular": "opentype/noto/NotoSansCJK-Regular.ttc",
        "normal": "opentype/inter/Inter-Regular.otf",
        "semi": "opentype/inter/Inter-SemiBold.otf",
        "bold": "opentype/inter/Inter-Bold.otf",
        "black": "opentype/inter/Inter-Black.otf",
        "mono": "truetype/dejavu/DejaVuSansMono.ttf",
    }[which]
    return sk.Typeface.MakeFromFile(
        "/usr/share/fonts/" + name, 2 if which in ("zh", "regular") else 0
    )


@lru_cache(256)
def font(which, size):
    f = sk.Font(face(which), size)
    f.setSubpixel(True)
    f.setHinting(sk.FontHinting.kNone)
    return f


def paint(col, alpha=1):
    return sk.Paint(Color=color(col, alpha), AntiAlias=True)


def text(s, x, y, size, col=white, style=None, anchor=0, alpha=1, shader=None):
    if alpha <= 0:
        return
    f = font(style or ("zh" if not s.isascii() else "semi"), size)
    p = paint(col, alpha)
    if shader is not None:
        p.setShader(shader)
    canvas.drawString(s, x - anchor * f.measureText(s), y, f, p)


def rect(x, y, w, h, col, alpha=1, r=0):
    if w > 0 and h > 0:
        canvas.drawRoundRect(sk.Rect.MakeXYWH(x, y, w, h), r, r, paint(col, alpha))


def circle(x, y, r, col=white, a=1):
    canvas.drawCircle(x, y, r, paint(col, a))


def line(x, y, u, v, col=white, w=1, a=1):
    p = paint(col, a)
    p.setStrokeWidth(w)
    canvas.drawLine(x, y, u, v, p)


def path(points, col, w, a):
    p = paint(col, a)
    p.setStyle(sk.Paint.kStroke_Style)
    p.setStrokeWidth(w)
    q = sk.Path()
    q.addPoly(points, False)
    canvas.drawPath(q, p)


def gradient(x, y, u, v, colors):
    return sk.GradientShader.MakeLinear([(x, y), (u, v)], colors)


def aura(x, y, r, col, opacity):
    p = sk.Paint(
        Shader=sk.GradientShader.MakeRadial((x, y), r, [color(col, opacity), color(col, 0)])
    )
    canvas.drawCircle(x, y, r, p)


FF = [imageio_ffmpeg.get_ffmpeg_exe(), "-hide_banner", "-loglevel", "error", "-y"]


def video(path, frames, render):
    start = monotonic()
    cmd = FF + [
        "-f",
        "rawvideo",
        "-pix_fmt",
        "rgba",
        "-s",
        f"{W}x{H}",
        "-r",
        str(FPS),
        "-i",
        "-",
        "-c:v",
        "libx264",
        "-threads",
        "7",
        "-preset",
        "fast",
        "-crf",
        "16",
        "-maxrate",
        "17M",
        "-bufsize",
        "20M",
        "-g",
        "120",
        "-pix_fmt",
        "yuv420p",
        "-vf",
        "scale=out_color_matrix=bt709",
        "-colorspace",
        "bt709",
        "-color_primaries",
        "bt709",
        "-color_trc",
        "bt709",
        str(path),
    ]
    with sp.Popen(cmd, stdin=sp.PIPE) as proc:
        for k in range(frames):
            pixels = render(k / FPS)
            proc.stdin.write(memoryview(pixels))
            if k % 180 == 0:
                print(path.name, k, round(monotonic() - start, 1), flush=True)
    if proc.returncode:
        raise sp.CalledProcessError(proc.returncode, cmd)
