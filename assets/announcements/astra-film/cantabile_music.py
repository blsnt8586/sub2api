"""Score for the music box, two whales, strings and tuned glass. Time in seconds."""

from math import pi

import numpy as np
from scipy.io.wavfile import read, write
from scipy.signal import butter, lfilter, sosfilt

from music import RATE

NOTES = [
    (0.54, 74),
    (1.19, 81),
    (1.84, 83),
    (2.49, 78),
    (3.47, 76),
    (4.12, 74),
    (4.77, 69),
    (5.42, 71),
    (6.4, 78),
    (7.05, 76),
]
REPRISE = [(round(t + 47.95, 3), pitch) for t, pitch in NOTES] + [(55.98, 86)]
CONTACT = 41.62


def score(dest):
    rng = np.random.default_rng(4171)
    pcm = np.zeros((60 * RATE, 2), "f")

    def clock(length):
        return np.arange(round(RATE * length)) / RATE

    def play(t, sound, level, pan=0):
        pos = round(t * RATE)
        n = min(len(sound), len(pcm) - pos)
        if n <= 0:
            return
        pcm[pos : pos + n] += sound[:n, None] * level * np.sqrt([1 - pan, 1 + pan])

    def phase(a, midi):
        return a * (2 * pi * 440 * 2 ** ((midi - 69) / 12))

    def chime(t, key, level=0.165, pan=0):
        a = clock(3.23)
        p = phase(a, key)
        # Plucked steel tines have a short hard onset and inharmonic overtones.
        strike = np.sin(p + 0.0021 * p * np.exp(-72 * a)) * np.exp(-1.87 * a)
        for ratio, amp, decay in [
            (2.006, 0.27, 3.46),
            (3.015, 0.105, 5.1),
            (5.86, 0.094, 11.7),
            (8.49, 0.028, 22.4),
        ]:
            strike += amp * np.sin(p * ratio) * np.exp(-a * decay)
        strike += 0.28 * np.sin(0.4992 * p) * np.exp(-3.2 * a)
        strike *= np.minimum(1, a * 570) * np.minimum(1, (3.23 - a) * 19)
        play(t, strike, level, pan)
        a = clock(0.073)
        tick = np.sin(phase(a, 59) + 34 * (1 - np.exp(-73 * a))) + rng.normal(0, 0.72, len(a))
        play(t, tick * np.exp(-117 * a) * np.minimum(1, a * 1100), 0.32 * level, pan * 0.86)

    def swell(t, length, notes, level):
        a = clock(length)
        env = np.sin(pi * a / length) ** 1.21
        for i, key in enumerate(notes):
            p = phase(a, key)
            s = np.zeros_like(a)
            for j in range(3):
                vibrato = 0.136 * np.sin(
                    (2 * pi * 4.33 + 0.51 * i + 0.7 * j) * a + 3 * i + j
                ) + 0.076 * np.sin(2.77 * a + j)
                z = p * (1 + 0.0024 * (j - 1)) + vibrato + rng.uniform(0, 2 * pi)
                s += (
                    np.sin(z)
                    + 0.27 * np.sin(2 * z)
                    + 0.14 * np.sin(3 * z)
                    + 0.063 * np.sin(4 * z)
                    + 0.043 * np.sin(5 * z)
                )
            play(t, s * env, level * 0.44 * (1.27 if i == 0 else 1), (-1) ** i * (0.12 + 0.089 * i))

    def air(t, length, level, cut, pan):
        a = clock(length)
        s = sosfilt(butter(2, cut, fs=RATE, output="sos"), rng.normal(size=len(a)))
        play(t, s * np.sin(a * pi / length) ** 2, level, pan)

    def call(t, length, low, high, pan):
        # A pair of glissandi: the answering voice enters a fifth higher.
        a = clock(length)
        u = a / length
        hz = low + (high - low) * np.sin(pi * u**1.42) ** 2 + 1.6 * np.sin(26 * a)
        p = np.cumsum(hz) * (2 * pi / RATE)
        s = np.sin(p + 0.3 * np.sin(2 * p)) + 0.18 * np.sin(2.006 * p) + 0.045 * np.sin(3.03 * p)
        play(t, s * np.sin(pi * u) ** 1.47, 0.064, pan)

    def accent(t, level):
        a = clock(2.56)
        play(
            t,
            np.sin(2 * pi * (36.7 * a + 8.71 * (1 - np.exp(-7 * a))))
            * np.exp(-2.52 * a)
            * np.minimum(1, a * 29),
            level,
        )

    for t, key in NOTES + REPRISE:
        chime(t, key, 0.167 if t < 9 else 0.139, (key - 77) / 24)
    # Alternating gear ticks slow to a stop, leaving room where the cadence belongs.
    for i in range(24):
        a = clock(0.093)
        noise = rng.normal(size=len(a))
        tick = lfilter([0.26], [1, -0.74], noise) * np.exp(-a * 67) * np.minimum(1, a * 768)
        play(i * 0.325 + 0.146, tick, 0.074, (-1) ** i * 0.42)
        play(i * 0.325 + 48.096, tick, 0.048, (-1) ** i * 0.42)
    for start, dur, notes, vol in [
        (0, 4.35, [38, 45, 54, 61], 0.044),
        (2.73, 5.04, [35, 50, 54, 57], 0.043),
        (7.64, 5.15, [28, 43, 50, 55, 59], 0.065),
        (10.63, 5.64, [31, 43, 50, 59, 66], 0.071),
        (14.19, 4.86, [33, 45, 52, 59, 62, 64], 0.065),
        (17.2, 5.61, [38, 45, 54, 57, 61, 66], 0.088),
        (20.56, 5.44, [35, 47, 54, 57, 62, 66], 0.082),
        (23.8, 5.36, [31, 43, 50, 54, 59, 62], 0.083),
        (27.03, 5.24, [28, 40, 47, 55, 59, 66], 0.084),
        (30.23, 5.18, [35, 42, 50, 54, 57, 62], 0.074),
        (33.45, 5.16, [33, 45, 52, 57, 62, 64], 0.084),
        (36.7, 5.28, [31, 50, 55, 59, 66], 0.046),
        (40.98, 4.35, [38, 45, 50, 57, 62, 66, 69], 0.089),
        (43.65, 4.38, [31, 43, 50, 57, 62, 66], 0.083),
        (46.22, 3.41, [33, 45, 52, 57, 62], 0.055),
        (48.34, 4.44, [38, 45, 54, 61, 66], 0.043),
        (51.24, 4.04, [35, 47, 54, 57, 62], 0.04),
        (53.76, 3.4, [33, 45, 52, 59, 64], 0.05),
        (55.42, 4.58, [38, 45, 50, 54, 57, 62, 69], 0.069),
    ]:
        swell(start, dur, notes, vol)
    for i, key in enumerate([62, 69, 71, 78, 81, 83, 78, 76, 67, 71, 74, 78, 81, 86, 83, 78]):
        chime(9.05 + i * 0.512, key, 0.071, 0.58 * np.cos(0.69 * i))
    # Evolving ostinato in groups of eight. The register descends with the camera.
    for j, scale in enumerate(
        [
            [50, 57, 62, 66],
            [47, 54, 59, 62],
            [43, 50, 55, 59],
            [40, 47, 52, 55],
            [47, 54, 59, 62],
            [45, 52, 57, 62],
        ]
    ):
        for i, k in enumerate([0, 1, 2, 3, 1, 2, 3, 2]):
            t = 18 + j * 3.2 + i * 0.4
            chime(t, scale[k] + 12, 0.071 if not i % 2 else 0.057, 0.36 * np.cos(t))
            if not i % 2:
                a = clock(1.41)
                p = phase(a, scale[0] - 12)
                bass = (
                    (np.sin(p) + 0.41 * np.sin(2 * p) + 0.25 * np.sin(3 * p))
                    * np.exp(-a * 3.35)
                    * np.minimum(1, a * 25)
                )
                play(t, bass, 0.114)
    for t in [8.34, 11.57, 18.01, 27.88, 37.21, 41.62, 45.71, 48.37, 56]:
        accent(t, 0.186 if t < 47 else 0.119)
        air(t - 1.61, 2.74, 0.21, 1330, -0.62)
        air(t - 1.18, 2.89, 0.178, 930, 0.62)
    for t in [18.01, 23.4, 28.6, 32.9]:
        air(t, 5.14, 0.142, 406, 0.16)
    call(12.34, 4.45, 146.83, 217, -0.42)
    call(20.74, 4.1, 110, 184, 0.56)
    call(35.57, 3.98, 146.83, 224, -0.64)
    call(38.37, 3.32, 220, 328, 0.71)
    # First resolution on contact. The lower line later returns inside the box.
    chime(CONTACT, 86, 0.183, 0.61)
    chime(CONTACT + 0.053, 74, 0.137, -0.61)
    for i, key in enumerate([62, 69, 74, 78, 81, 86, 90, 86, 83, 81, 78, 74, 69, 66, 64, 61]):
        chime(41.73 + i * 0.382, key, 0.094, 0.61 * np.sin(i * 0.47))
    for (t, _), key in zip(REPRISE, [66, 73, 74, 69, 67, 66, 62, 62, 69, 67, 74]):
        chime(t + 0.076, key, 0.104, -0.47)
    for t, key in [(56.15, 78), (56.46, 81), (56.92, 86), (57.59, 90)]:
        chime(t, key, 0.057, 0.34)
    # Decaying stereo reflections with a darker tail.
    for delay, gain in [
        (0.039, 0.13),
        (0.094, 0.11),
        (0.248, 0.111),
        (0.492, 0.096),
        (0.736, 0.076),
        (1.127, 0.053),
    ]:
        stride = round(delay * RATE)
        pcm[stride:] += lfilter([0.32], [1, -0.68], pcm[:-stride, ::-1], axis=0) * gain
    pcm[-RATE:] *= np.linspace(1, 0, RATE)[:, None]
    write(dest, RATE, (np.tanh(pcm * 1.77) * 28500).astype(np.int16))


def join(old, new, dest):
    a, opening = read(old)
    b, ending = read(new)
    assert a == b == RATE and len(ending) == 60 * RATE and len(opening) >= 45 * RATE
    write(dest, RATE, np.concatenate((opening[: 45 * RATE], ending)))
