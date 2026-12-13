"""Benchmark artwork and scorecards for the nine five-second shots."""

from math import cos, pi, sin, sqrt

import skia as sk

import film as f
from film import aura, circle, clamp, ease, gradient, line, paint, rect, text, white

sky, mint, lilac, lime = 0xFF7FCAFF, 0xFF68F1DA, 0xFFC5ABFF, 0xFFD1FF93
soft, dark = 0xFFB5C4DF, 0xFF040918


def label(s, x, y, sz, a, col=white, style="zh", align=0):
    text(s, x, y + 24 * (1 - a), sz, col, style, align, a)


def smooth(t, a, b):
    q = clamp((t - a) / (b - a))
    return q * q * q * (10 + q * (6 * q - 15))


def ring(x, y, r, col, w, a):
    p = paint(col, a)
    p.setStyle(sk.Paint.kStroke_Style)
    p.setStrokeWidth(w)
    f.canvas.drawCircle(x, y, r, p)


LABEL_GOLD = 0xFFFFCE83
AA = "@ArtificialAnlys"


def headline(s, x, y, size, a, col=sky, style="zh"):
    text(
        s,
        x,
        y + 36 * (1 - a),
        size,
        white,
        style,
        0,
        a,
        gradient(x, y - size, x + size * 3.3, y, [white, col, mint if col == sky else lilac]),
    )


def opening(t, a):
    label("GPT-6.3", 102, 410, 181, a, white, "semi")
    headline("Astra", 85, 685, 282, ease(t, 0, 0.82) * a, sky, "bold")
    label(
        "三家独立机构，实测新一代 Astra。",
        119,
        836,
        47,
        a * ease(t, 0.52, 1.15),
        soft,
        "regular",
    )


def ranking(t, a, vals, *, medal):
    if vals:
        rows = [
            ("GPT-6.3 Astra", "71.74%"),
            ("Claude Fable 5.2", "70.35%"),
            ("Gemini 4 Neon", "69.76%"),
            ("Claude Sonnet 5.5", "69.67%"),
        ]
        tag, delta, detail, col = (
            "专业任务   /   Vals Index",
            "上升 7 位",
            "另有 10 项单项评测排名第一",
            LABEL_GOLD,
        )
    else:
        rows = [
            ("GPT-6.3 Astra   (Max)", "1829"),
            ("Claude Opus 5.5   (Max)", "1817"),
            ("Claude Fable 5.2   (xHigh)", "1815"),
            ("GPT-6.2 Astra   (Max)", "1772"),
        ]
        tag, delta, detail, col = (
            "网页开发   /   Code Arena · WebDev",
            "提升 57 分",
            "领先第二名 Claude Opus 5.5 达 12 分",
            sky,
        )
    label(tag, 113, 212, 50, a, col)
    u = ease(t, 0.22, 1.62)
    aura(435, 530, 420, col, 0.11 * a)
    medal(
        "#1",
        429,
        604 + 40 * (1 - u),
        235,
        white,
        "bold",
        0.5,
        a * u,
        gradient(236, 391, 589, 614, [white, col]),
    )
    for i, (name, val) in enumerate(rows):
        v = ease(t, 0.2 + i * 0.15, 1.18 + i * 0.15)
        y = 340 + 119 * i
        x = 900 + 86 * (1 - v)
        if i == 0:
            rect(x - 28, y - 70, 940, 109, col, 0.12 * a * v, 18)
        else:
            line(x - 26, y + 44, 1800, y + 44, white, 1.4, 0.16 * a * v)
        label("0" + str(i + 1), x, y, 33, a * v, col if not i else soft, "mono")
        label(name, x + 90, y, 42, a * v, white if not i else soft, "semi")
        label(val, 1784, y + 3, 51, a * v, col if not i else white, "semi", 1)
    v = a * ease(t, 1.42, 2.15)
    label("较上代" + delta, 900, 868, 57, v, col)
    label(detail, 900, 944, 39, v, soft, "regular")


def science(t, a):
    label("科研推理", 112, 262, 77, a)
    label("Terminal-Bench-Science 0.1", 116, 341, 46, a, soft, "semi")
    headline("83%", 95, 614, 259, a, mint, "bold")
    label("排名第一", 120, 738, 76, a * ease(t, 0.4, 1.3), mint)
    label("上代 GPT-6.2 Astra 得分 78%", 120, 860, 39, a, soft, "regular")
    label(
        "本次提升 5 个百分点。",
        120,
        932,
        38,
        a,
        white,
        "regular",
    )
    # Inclined orbital planes with independent moving highlights.
    c = f.canvas
    c.save()
    c.translate(1384, 519)
    c.rotate(12 * t)
    aura(0, 0, 530, 0xFF286BFF, 0.46 * a)
    for j in range(6):
        c.rotate(30)
        k = 0.3 + 0.19 * sin(t * 0.92 + j)
        col = [mint, sky, lilac][j % 3]
        for r in [370, 384, 398]:
            p = f.paint(col, a * (0.62 if r == 384 else 0.22))
            p.setStyle(sk.Paint.kStroke_Style)
            p.setStrokeWidth(2)
            c.drawOval(sk.Rect.MakeXYWH(-r, -r * k, 2 * r, 2 * r * k), p)
        for i in range(25):
            phi = t * (1.15 + j * 0.09) + j * 1.7 - i * 0.019
            x, y = 384 * cos(phi), 384 * k * sin(phi)
            circle(x, y, 11 if not i else 4, col, a * (1 - i / 25))
            if not i:
                aura(x, y, 73, col, a * 0.72)
    for j in range(28):
        phi = j * 2.4 + t
        r = 12 * sqrt(j) * (1 + 0.17 * cos(phi * 3))
        circle(
            r * cos(phi),
            r * sin(phi),
            10 + 3 * sin(t + j),
            [mint, white, sky][j % 3],
            0.9 * a,
        )
    aura(0, 0, 154, mint, 0.58 * a)
    c.restore()


def robotics(t, a):
    label("机器人任务", 114, 264, 78, a)
    label("AA-Robotics   /   v0.1", 116, 342, 48, a, soft, "semi")
    label("79", 111, 597, 176, a, soft, "semi")
    u = ease(t, 0.6, 2.15)
    line(378, 545, 378 + 134 * u, 545, sky, 8, a)
    for s in [-1, 1]:
        line(378 + 134 * u - 31, 545 + s * 31, 378 + 134 * u, 545, sky, 8, a * u)
    headline("96", 560, 605, 221, a * u, sky, "bold")
    label("GPT-6.2", 123, 680, 40, a, soft, "semi")
    label("GPT-6.3", 590, 680, 40, a * u, sky, "semi")
    label(
        "零样本测试，刷新该项目最高分。",
        118,
        832,
        45,
        a * ease(t, 1.12, 2),
        white,
        "regular",
    )


def personality(t, a):
    label("表达，更有想象力。", 105, 288, 87, a)
    label("AA-PersonalityBench", 116, 376, 45, a, soft, "semi")
    for i, (name, before, after, col) in enumerate(
        [("想象力", 59, 83, lilac), ("温暖感", 63, 81, mint)]
    ):
        y = 577 + i * 166
        label(name, 118, y, 54, a, white)
        label(f"第 {before}  →  第 {after} 百分位", 358, y, 49, a, col)
        rect(118, y + 47, 735, 7, white, a * 0.2, 4)
        u = ease(t, 0.3 + i * 0.5, 2.8 + i * 0.5)
        w = 7.35 * (before + u * (after - before))
        rect(118, y + 47, w, 7, col, a, 4)
        circle(118 + w, y + 50, 10, col, a)
        aura(118 + w, y + 50, 67, col, a * 0.42)
    label("GPT-6.2 Astra    →    GPT-6.3 Astra", 118, 911, 38, a, soft, "regular")


def price(t, a):
    label("API 文本价格", 109, 235, 86, a)
    label("美元   /   每百万 Token", 1794, 231, 42, a, sky, "regular", 1)
    for i, (title, first, second) in enumerate(
        [
            ("单次请求的输入量", "不超过 27.2 万 Token", "超过 27.2 万 Token"),
            ("输入", "$8", "$16"),
            ("输出", "$40", "$60"),
        ]
    ):
        x = [120, 1200, 1620][i]
        align = 0 if not i else 0.5
        label(title, x, 382, 42, a, soft, "regular", align)
        for j, value in enumerate([first, second]):
            y = 546 + j * 158
            u = ease(t, 0.17 + 0.35 * j, 1.2 + 0.35 * j) * a
            label(
                value,
                x,
                y,
                55 if not i else 90,
                u,
                white if not i else [sky, mint][i - 1],
                "zh" if not i else "semi",
                align,
            )
            if not i:
                line(120, y + 49, 120 + 1680 * u, y + 49, sky, 2, 0.5 * u)
    label("超过分档门槛时，整次请求按第二档计费。", 120, 881, 43, a, soft, "regular")
    label("本站以实际计费为准", 1800, 881, 39, a, soft, "regular", 1)


def intelligence(t, a):
    label("综合智能指数", 112, 258, 78, a)
    label("Artificial Analysis   /   Intelligence Index", 116, 339, 43, a, soft, "semi")
    for i, (name, score, cost, col) in enumerate(
        [
            ("GPT-6.3 Astra   (Max)", 64, "$6.13 / 题", mint),
            ("Claude Fable 5.2", 65, "$26.54 / 题", lilac),
        ]
    ):
        y = 518 + i * 190
        label(f"{score}", 127, y, 122, a, col, "semi")
        label(name, 344, y, 52, a, white, "semi")
        label(cost, 1760, y, 47, a, col, "zh", 1)
        rect(344, y + 39, (score / 70) * 1040 * ease(t, 0.2, 2), 7, col, a * 0.68, 4)
    label("Astra 指数排名第二，单题评测成本约为对比模型的 23%。", 124, 917, 41, a, soft)
    label("成本仅指该指数测试，随任务、模型档位与输出量变化。", 124, 976, 29, a, soft, "regular")


def codecheck(t, a):
    label("编程智能体，多项榜单表现", 112, 273, 78, a)
    label("Artificial Analysis   /   Max 推理档", 116, 355, 43, a, soft, "regular")
    for i, (title, name, score, rank, col) in enumerate(
        [
            ("代码智能体", "Coding Agent Index", 55, "第 5 名", sky),
            ("前沿编程", "FrontierCode-AA 2.0", 45, "Claude Code 为 49", mint),
        ]
    ):
        x = 126 + i * 858
        u = ease(t, i * 0.4, 1.55 + i * 0.4)
        label(title, x, 531, 55, a * u, col)
        label(name, x, 596, 43, a * u, soft, "semi")
        label(str(score), x, 756, 132, a * u, white, "bold")
        rect(x, 803, 696, 8, white, a * 0.16, 4)
        w = 6.96 * score * ease(t, 0.25 + i * 0.4, 2.5 + i * 0.4)
        rect(x, 803, w, 8, col, a, 4)
        aura(x + w, 807, 82, col, a * u * 0.65)
        label(rank, x, 912, 47, a * u, col)
    label("前沿编程分数按模型运行模式区分；此处显示 Max。", 126, 984, 31, a, soft, "regular")


SCENES = [
    ("@arena   ·   @ValsAI   ·   " + AA, opening),
    ("@arena", ranking),
    ("@ValsAI", ranking),
    (AA, science),
    (AA, robotics),
    (AA, personality),
    (AA, intelligence),
    (AA, codecheck),
    (AA, price),
]
GOLD = 0xFFFFBC64
ICE = 0xFF51F2FF
INK = 0xFF04050B
COLORS = [ICE, sky, GOLD, mint, ICE, lilac, mint, sky, GOLD]


def spark(x, y, col, a, size=1):
    if a < 0.002:
        return
    aura(x, y, 136 * size, col, 0.32 * a)
    aura(x, y, 32 * size, col, 0.8 * a)
    circle(x, y, 3.3 * size, white, a)
    for k in range(4):
        dx, dy = [(136, 0), (-136, 0), (0, 26), (0, -26)][k]
        p = sk.Paint(
            Shader=f.gradient(
                x, y, x + dx * size, y + dy * size, [f.color(white, a), f.color(col, 0)]
            ),
            AntiAlias=True,
        )
        p.setStrokeWidth(1.55 * size)
        f.canvas.drawLine(x, y, x + dx * size, y + dy * size, p)


def emblem(t, col, s, x, y, size, _, style, anchor, alpha, shader):
    c = f.canvas
    c.save()
    c.translate(x, y - 6)
    c.scale(0.1 + 0.9 * alpha, 1)
    for depth in range(14, 0, -1):
        text(
            s,
            depth * 0.66,
            80 + depth,
            size,
            col if depth in (13, 4) else 0xFF142144,
            style,
            anchor,
            alpha,
        )
    d = 48 * sin(t * 2.4)
    text(
        s,
        0,
        80,
        size,
        white,
        style,
        anchor,
        alpha,
        f.gradient(-26, -125 + d, 16, 73 + d, [col, white, col, 0xFF4B5985, white, col]),
    )
    c.restore()


def motion(i, t, col):
    # Accent the actual endpoints, including the robot's pickup and drop.

    if i == 4:
        x = 1240 + 424 * smooth(t, 2.5, 5.5)
        for k in range(2):
            u = ease(t, 1.8 + 3.78 * k, 3.04 + 3.78 * k)
            if 0 < u < 1:
                ring(1240 + 424 * k, 756, 40 + 200 * u, mint, 4, 1 - u)
        spark(x, 756 - 247 * sin(pi * (x - 1240) / 424), mint, 0.8, 0.75)
    if i == 6:
        for j in range(2):
            x = 344 + (64 + j) * 1040 / 70 * ease(t, 0.2, 2)
            spark(x, 560 + j * 190, [mint, lilac][j], 0.9)
    if i == 7:
        for j in range(2):
            u = ease(t, 0.25 + j * 0.4, 2.5 + j * 0.4)
            x = 126 + j * 858
            for k in range(51):
                h = (13 + 37 * sin(k * 0.3 - t * 2) ** 4) * ease(u, k / 50 - 0.18, k / 50 + 0.05)
                line(x + 13.7 * k, 790, x + 13.7 * k, 790 - h, [sky, mint][j], 4, 0.43)
            spark(x + 6.96 * (55 - j * 10) * u, 807, [sky, mint][j], 0.86)
    if i == 8:
        for j in range(2):
            u = ease(t, 0.17 + j * 0.35, 1.2 + j * 0.35)
            spark(120 + 1680 * u, 595 + 158 * j, sky, sin(pi * u))
