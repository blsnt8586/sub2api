"""Deterministic stereo synth score, timeline in seconds."""

import numpy as np
from scipy.io.wavfile import write
from scipy.signal import lfilter

RATE = 48000


def instruments(duration, rng):
    pcm = np.zeros((RATE * duration, 2), dtype=np.float32)

    def note(start, length, midi, vol, kind="bell", pan=0):
        pos = round(start * RATE)
        size = min(len(pcm) - pos, round(length * RATE))
        if size <= 0:
            return
        t = np.arange(size) / RATE
        u = t / length
        p = t * 2 * np.pi * 440 * 2 ** ((midi - 69) / 12)
        if kind == "kick":
            v = np.sin(2 * np.pi * (46 * t + 4.37 * (1 - np.exp(-36 * t)))) * np.exp(-6 * u)
        elif kind == "pad":
            v = np.zeros_like(t)
            for h in range(1, 7):
                v += (
                    np.sin(p * h)
                    + np.sin(p * h * 1.003 + 0.23 * h)
                    + np.sin(p * h * 0.996 + 0.88 * h)
                ) / h**1.8
            v *= np.minimum(1, t / 0.73) * np.minimum(1, (length - t) / 1.34) * 0.29
        elif kind == "bass":
            v = np.tanh(np.sin(p) + 0.38 * np.sin(2 * p) + 0.26 * np.sin(3 * p)) * np.exp(-u * 2.8)
        elif kind == "impact":
            v = np.sin(t * 174 + 86 * (1 - np.exp(-2.94 * t))) * np.exp(-u * 4)
        elif kind in ("air", "hat"):
            z = rng.normal(size=size)
            low = lfilter([0.063], [1, -0.937], z)
            if kind == "air":
                v = (low + 0.025 * z) * np.sin(u * np.pi) ** 2
            else:
                v = (z - low) * np.exp(-u * 13)
        else:
            v = (
                np.sin(p + 1.1 * np.sin(2.001 * p) * np.exp(-21 * t)) + 0.21 * np.sin(2.001 * p)
            ) * np.exp(-5.7 * u)
        v *= vol * np.minimum(1, t * 260) * np.minimum(1, (length - t) * 80)
        pcm[pos : pos + size, 0] += v * np.sqrt(1 - pan)
        pcm[pos : pos + size, 1] += v * np.sqrt(1 + pan)

    def chord(t, d, keys, vel):
        for j, k in enumerate(keys):
            note(t, d, k, vel, "pad", (-1) ** j * 0.52)

    return pcm, note, chord


def score(dest):
    rng = np.random.default_rng(6312)
    pcm, note, chord = instruments(45, rng)
    progression = [
        [35, 50, 54, 57, 62],
        [31, 50, 55, 59, 66],
        [38, 50, 57, 62, 66],
        [33, 52, 57, 59, 64],
        [35, 50, 54, 61, 66],
        [31, 50, 57, 59, 64],
        [28, 52, 55, 59, 62],
        [33, 52, 57, 62, 64],
        [38, 50, 57, 61, 64],
    ]
    # 96 bpm, two bars per scorecard, with a pick-up into each new board.
    for j, (root, *keys) in enumerate(progression):
        t = j * 5
        chord(t, 5.68, [root, *keys], 0.079)
        if j:
            note(t - 0.61, 1.37, 0, 0.24, "air", (-1) ** j * 0.37)
        note(t, 2.21, 0, 0.234, "impact")
        for i in range(16):
            now = t + i * 0.3125
            if now >= 43.7:
                break
            if i % 4 == 0 or (i in (6, 15) and j in (1, 2, 4, 6, 7)):
                note(now, 0.51, 0, 0.26, "kick")
                note(now, 1.03, root, 0.154, "bass")
            if i % 2 and j not in (0, 5, 8):
                note(now, 0.18, 0, 0.039, "hat", 0.28)
            if i % 2 == 0 or (j in (2, 4, 6, 7) and i not in (3, 7, 11)):
                k = keys[[0, 1, 2, 3, 1, 2, 3, 1][i % 8]] + 12
                note(now, 1.4, k, 0.081 if not i % 4 else 0.055, pan=0.43 * np.cos(i * 1.7))
                if i % 4 == 0:
                    note(now + 0.46875, 0.93, k, 0.032, pan=-0.42)
    # Stop the pulse completely before the signal that opens the short.
    pcm[43 * RATE : 45 * RATE] *= np.linspace(1, 0, 2 * RATE)[:, None]
    for dt, gain in [(0.154, 0.085), (0.3125, 0.14), (0.627, 0.108), (0.931, 0.049)]:
        k = round(dt * RATE)
        pcm[k:] += pcm[:-k, ::-1] * gain
    pcm[-RATE:] *= np.linspace(1, 0, RATE)[:, None]
    write(dest, RATE, (np.tanh(pcm * 1.72) * 28500).astype(np.int16))
