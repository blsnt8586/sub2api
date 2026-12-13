// A small forward renderer. Positive Y is up, the eye looks down -Z.
using V = float3;
using Depth = unsigned long long;
constexpr float pi = 3.14159265f, tau = 6.28318531f;
constexpr int W = 1920, H = 1080;
constexpr float F = 1470.f;
constexpr V honey = {1.45f, .61f, .145f}, sea = {.065f, .59f, 1.13f}, ivory = {1, .89f, .61f};
__device__ V operator+(V a, V b) { return V{a.x + b.x, a.y + b.y, a.z + b.z}; }
__device__ V operator-(V a, V b) { return V{a.x - b.x, a.y - b.y, a.z - b.z}; }
__device__ V operator*(V a, V b) { return V{a.x * b.x, a.y * b.y, a.z * b.z}; }
__device__ V operator*(V a, float b) { return V{a.x * b, a.y * b, a.z * b}; }
__device__ V &operator+=(V &a, V b) { return a = a + b; }
__device__ float dot(V a, V b) { return a.x * b.x + a.y * b.y + a.z * b.z; }
__device__ V unit(V a) { return a * rsqrtf(1.e-12f + dot(a, a)); }
__device__ float sat(float a) { return fminf(1, fmaxf(0, a)); }
__device__ float sm(float a, float b, float x) {
    x = sat((x - a) / (b - a));
    return x * x * (3 - 2 * x);
}
__device__ float fract(float x) { return x - floorf(x); }
__device__ float sq(float x) { return x * x; }
__device__ float bell(float x) { return expf(-x * x); }
__device__ float halo(float x, float r) { return 1 / (1 + sq(x / r)); }
__device__ float rand1(unsigned s) {
    s = (s ^ (s >> 16)) * 0x7feb352dU;
    s = (s ^ (s >> 15)) * 0x846ca68bU;
    return float(s ^ (s >> 16)) * 2.3283064e-10f;
}
__device__ V lerp(V a, V b, float q) { return a + (b - a) * q; }
__device__ void rotate(float &x, float &y, float a) {
    float c, s;
    sincosf(a, &s, &c);
    float u = x * c - y * s;
    y = y * c + x * s;
    x = u;
}
__device__ V transform(const float *m, V a) {
    return V{m[0] * a.x + m[1] * a.y + m[2] * a.z, m[3] * a.x + m[4] * a.y + m[5] * a.z,
             m[6] * a.x + m[7] * a.y + m[8] * a.z};
}
__device__ V load(uchar4 p) { return V{p.x / 255.f, p.y / 255.f, p.z / 255.f}; }
__device__ V map(const uchar4 *im, int w, int h, float u, float v) {
    float x = sat(u) * (w - 1.01f), y = sat(v) * (h - 1.01f);
    int j = int(y) * w + int(x);
    return lerp(lerp(load(im[j]), load(im[j + 1]), fract(x)),
                lerp(load(im[j + w]), load(im[j + w + 1]), fract(x)), fract(y));
}
__device__ V environment(const uchar4 *im, int i, float u, float v) {
    return map(im + 1536 * 1024 * i, 1536, 1024, u, v);
}
__device__ float energy(V c) { return dot(c, V{.24f, .65f, .11f}); }
__device__ V flare(float x, float y, float r, V col) {
    float d = hypotf(x, y) / r;
    return col * (halo(d, .042f) * 1.05f + halo(d, .18f) * .113f + bell(d * 48) * 5 +
                  halo(y / r, .0023f) * bell(x / r * 2.72f) * .56f) +
           ivory * (4 * bell(d * 68));
}

struct In {
    V pos, n;
    float u, v, tag, joint;
};
struct Out {
    V pos, n, base;
    float u, v, flash, tag;
};
// Each object gets its own transform and swimming phase. The distal tail lags the
// trunk. Flukes turn around the span of the tail instead of bending like rubber.
extern "C" __global__ void rig(const In *src, Out *dst, int num, const float *m, const float *keys,
                               float t) {
    int i = blockDim.x * blockIdx.x + threadIdx.x;
    if (i >= num)
        return;
    In point = src[i];
    V p = point.pos, n = point.n;
    float trigger = 0;
    int joint = int(point.joint);
    if (joint < 0) {
        float phase = m[12];
        float arc = fmaxf(0, 1.36f - p.x);
        float angle = phase - .76f * arc;
        float lift = .044f * arc * arc * sinf(angle);
        float bend = -.088f * arc * sinf(angle) + .03344f * arc * arc * cosf(angle);
        if (point.tag == 2) {
            lift = 1.253f * sinf(phase - 4.06f);
            bend = -.52f * sinf(phase - 4.12f) + .34f * cosf(phase - 4.12f);
            lift += (p.x + 3.98f) * bend + .14f * point.u * cosf(phase - 4.31f);
        }
        if (point.tag == 3) {
            float s = point.u;
            lift += .58f * s * sinf(.87f * phase - 1.76f * s + .28f * p.z);
            rotate(n.y, n.z, -.36f * sinf(phase - 1.76f * s) * p.z);
        }
        p.y += lift;
        p.x += .020f * arc * arc * sq(sinf(angle));
        rotate(n.x, n.y, atanf(bend));
        p.z += .032f * arc * arc * sinf(phase * .56f - .48f * arc);
        rotate(n.x, n.z, -.048f * arc * sinf(phase * .56f - .48f * arc));
    } else if (joint == 1 || joint == 2) {
        float a = m[12];
        if (joint == 2) {
            p.y += 1.24f;
            p.z += 1.377f;
            a *= -58.f / 36;
        }
        rotate(p.z, p.y, a);
        rotate(n.z, n.y, a);
        if (joint == 2) {
            p.y -= 1.24f;
            p.z -= 1.377f;
        }
    } else if (joint >= 10) {
        float dt = keys[joint - 10];
        trigger = expf(-dt * 4.87f);
        p.z += .06f * trigger * sinf(dt * 64) * sq(1 - point.u);
        n.y += .39f * trigger * sinf(dt * 64);
    }
    V q = transform(m, p) + V{m[9], m[10], m[11]};
    float inv = 1.f / fmaxf(.05f, -q.z);
    V screen = V{960 + F * q.x * inv, 540 - F * q.y * inv, inv};
    dst[i] = Out{screen, unit(transform(m, n)), point.pos, point.u, point.v, trigger, point.tag};
}
__device__ float cross2(V a, V b) { return a.x * b.y - a.y * b.x; }
// Resolve visibility in one pass. Low bits store a stable face id for subsequent shading.
extern "C" __global__ void raster(const Out *v, const int3 *faces, int count, Depth *z, int offset) {
    int i = blockDim.x * blockIdx.x + threadIdx.x;
    if (i >= count)
        return;
    int3 id = faces[i];
    V a = v[id.x].pos, b = v[id.y].pos, c = v[id.z].pos;
    if (fmaxf(a.z, fmaxf(b.z, c.z)) >= 10.f)
        return;
    int x0 = max(0, int(ceilf(fminf(a.x, fminf(b.x, c.x))))),
        x1 = min(W - 1, int(floorf(fmaxf(a.x, fmaxf(b.x, c.x)))));
    int y0 = max(0, int(ceilf(fminf(a.y, fminf(b.y, c.y))))),
        y1 = min(H - 1, int(floorf(fmaxf(a.y, fmaxf(b.y, c.y)))));
    if (x0 > x1 || y0 > y1)
        return;
    V e = b - a, f = c - a;
    float area = cross2(e, f);
    if (fabsf(area) < 1e-7f)
        return;
    float inv = 1 / area;
    for (int y = y0; y <= y1; y++) {
        float row = y - a.y;
        float left = x0, right = x1;
        if (x1 - x0 > 18) {
            // Restrict very long cylindrical faces to this scanline.
            float lo = W + 1, hi = -1;
            V ends[4] = {a, b, c, a};
            for (int k = 0; k < 3; k++) {
                V q = ends[k], r = ends[k + 1];
                if ((q.y - y) * (r.y - y) > 0 || q.y == r.y)
                    continue;
                float x = q.x + (r.x - q.x) * (y - q.y) / (r.y - q.y);
                lo = fminf(lo, x);
                hi = fmaxf(hi, x);
            }
            left = fmaxf(left, floorf(lo) - 1);
            right = fminf(right, ceilf(hi) + 1);
        }
        for (int x = int(left); x <= int(right); x++) {
            float col = x - a.x;
            float u = (col * f.y - row * f.x) * inv, w = (row * e.x - col * e.y) * inv;
            if (u < -.00002f || w < -.00002f || u + w > 1.00002f)
                continue;
            float d = 1.f / (a.z + u * e.z + w * f.z);
            Depth key = (Depth(__float_as_uint(d)) << 32) | unsigned(offset + i);
            atomicMin(&z[y * W + x], key);
        }
    }
}

// Environment lighting for the brushed brass, pearl and lacquer. Two softboxes
// in the virtual studio, plus an angular reflection of the set surrounding them.
__device__ V metal(V n, V eye, V base, float t, float rough) {
    V r = n * (2 * dot(n, eye)) - eye;
    float x = r.x, y = r.y, z = r.z;
    rotate(x, z, .27f * sinf(.74f * t));
    float fres = powf(1 - sat(dot(n, eye)), 3);
    float width = .058f + rough * .17f;
    float strip = bell((y - .69f + .14f * x) / width) + .51f * bell((x + .6f - .31f * y) / width);
    float floor = bell((y + .58f) / (.048f + rough * .09f)) * (.75f - .46f * x);
    float line = bell((y + .4f) / .011f) + bell((x - .73f + y * .42f) / .025f);
    float key = sm(-.42f, .92f, n.y - .36f * n.x);
    float shine = powf(sat(dot(r, V{.575f, .562f, .594f})), 67);
    return base * (.049f + .46f * key + .12f * fres + strip * 1.82f + floor * .42f + line * .39f +
                   shine * 4.1f) +
           V{.09f, .48f, .91f} *
               (sq(fres) * .34f + strip * .27f * sat(x + .69f) + .29f * bell((z - .31f) / width));
}

__device__ V surface(const uchar4 *enamel, const uchar4 *relief, float mat, V p, V n, V eye, float u,
                     float v, float trig, float t, int instance) {
    if (dot(n, eye) < 0)
        n = n * (-1);
    float fres = 1 - sat(dot(n, eye));
    V brass = {1.07f, .507f, .126f};
    if (mat >= 10) {
        V base = mat == 11 ? V{.23f, .094f, .054f} : mat == 12 ? V{.71f, .78f, .81f} : brass;
        if (mat == 14)
            base = lerp(V{.53f, .59f, .69f}, brass, .33f);
        float brush = .52f + .45f * sin(p.x * 531 + p.y * .677f);
        float fine = sin(179 * p.y + 7 * sin(7 * p.x));
        n = unit(n + V{.018f * (brush - .5f), fine * .002f, .004f * brush});
        V col = metal(n, eye, base, t, .16f) * (.91f + .12f * brush);
        if (mat == 13) {
            V mapCol = map(enamel, 1254, 1254, fract(.5f + p.x * .35f), fract(2 * v + .09f));
            float gold = sm(.29f, .77f, mapCol.x);
            col = lerp(col * .053f + mapCol * mapCol * .87f + V{.001f, .006f, .019f},
                       col + brass * (.51f * gold), gold);
            if (t > 48.35f) {
                float theta = atan2f(p.y, p.z) - 3.38f;
                float dv = atan2f(sinf(theta), cosf(theta));
                V gild = map(relief, 1920, 1080, .5f + p.x / 4.72f, .5f - dv / 2.49f);
                float a = sm(48.83f, 50.82f, t - fabsf(p.x) * .16f);
                col = lerp(col, V{.001f, .012f, .054f}, a * sm(.96f, .48f, fabsf(dv)) * .88f);
                col += honey * (a * (gild.x * .46f + gild.y * 2.17f + .065f * gild.z));
                col +=
                    ivory * (a * gild.x * gild.x * .38f * bell((p.x + 1.8f - .99f * (t - 49.88f)) * 3));
            }
        }
        if (mat == 14)
            col += honey * (trig * (3.2f + 6.63f * bell(u * 8)) + .17f * bell(u * 46));
        if (mat == 15)
            col += honey * .31f;
        return col;
    }
    if (mat == 5)
        return V{.0005f, .006f, .014f} + sea * (sq(fres) * .46f);
    if (mat == 6)
        return metal(n, eye, brass, t, .17f) + honey * .4f;
    if (mat == 7)
        return ivory * 5;
    float mouth = .068f - .106f * bell((p.x - 2.02f) / .72f) + .108f * sq((p.x - 2.2f) / 1.84f);
    float line = (p.y - mouth) * sm(1.34f, 2.3f, p.x) + p.y * sm(2.3f, 1.34f, p.x);
    float chin = mat == 1 ? sm(.01f, -.045f, line) * sm(-2.92f, .386f, p.x) : 0;
    float angle = atan2f(p.y, fabsf(p.z));
    float mu = fract(.32f + .23f * p.x + .042f * sinf(angle * 2));
    float mv = sat(.48f - .27f * angle);
    if (mat == 2 || mat == 3) {
        mu = fract(.58f + .54f * p.x);
        mv = fract(.38f + .33f * fabsf(p.z));
    }
    V skin = map(enamel, 1254, 1254, mu, mv);
    float gilt = sm(.39f, .81f, skin.x);
    float flow = t * 1.7f + p.x * 1.86f + angle * .95f;
    float run = bell(3.2f * sin(flow * .53f));
    float groove = cos((angle + .029f * sin(2 * p.x) + .068f * p.x) * 58);
    float bright = sm(.27f, .79f, n.y + .2f * n.z);
    float shell = sm(-.39f, .98f, n.y - .37f * n.x);
    V porcelain = lerp(V{.018f, .055f, .108f}, V{.717f, .697f, .583f}, .094f + .906f * shell);
    porcelain = porcelain * (.81f + groove * .16f) + honey * (.22f * sm(.97f, 1, groove));
    V back = V{.001f, .012f, .023f} + skin * skin * (.31f + .67f * bright) +
             sea * (.093f * shell + .018f * run);
    V metalCol = metal(n, eye, V{.17f, .535f, .72f}, t, .14f);
    back += metalCol * .2f;
    back = lerp(back, metal(n, eye, brass, t, .22f) + honey * (.28f + .95f * run), gilt);
    if (instance == 1)
        back = lerp(back, honey * (.088f + .29f * shell + gilt) + ivory * (.08f + .76f * run), .68f);
    V col = lerp(back, porcelain, chin);
    if (mat == 1) {
        float jaw = sm(1.68f, 2, p.x);
        col = lerp(col, V{.004f, .009f, .015f}, jaw * bell(line * 49));
        col += honey * (jaw * bell((line + .022f) * 168) * .89f);
    }
    float edge = powf(fres, 2.53f);
    float lines = 0;
    if (mat == 1) {
        float d = angle + .05f + .24f * sin(.82f * p.x + 1);
        lines = bell(d * 145) + .48f * bell((d + .036f) * 164);
        lines *= sm(2, .84f, p.x) * sm(-3.87f, -2.8f, p.x);
    } else if (mat == 2 || mat == 3)
        lines = sm(.87f, .98f, fabsf(cos(tau * v)));
    return col + honey * (lines * (.47f + run * 1.29f) + edge * (.44f + bright * 1.56f)) +
           sea * (edge + .031f) * (.13f + .63f * sat(-n.y));
}

__device__ V sky(const uchar4 *maps, int id, float x, float y, float t) {
    float u, v, light = 1;
    if (id == 0) {
        float a = t < 12 ? t : 60 - t;
        u = .5f + .239f * x + .062f * cosf(a * .5f);
        v = .5f - .35f * y + .04f * sinf(a * .6f);
        light = .79f + .05f * cosf(6.4f * t) + .028f * sinf(9.5f * t);
    } else if (id == 1) {
        float k = sm(6, 19, t);
        rotate(x, y, .14f * cosf(t * .66f));
        u = .5f + (.239f - .068f * k) * x;
        v = .5f - (.36f - .102f * k) * y;
        light = .72f + .13f * cosf(t * 2);
    } else if (id == 2) {
        float a = sm(15, 31, t);
        float z = .241f - .055f * a;
        u = .6f + z * x - a * .22f;
        v = .388f - 1.5f * z * y + .24f * a;
        light = .88f;
    } else if (id == 3) {
        float a = sm(26, 39, t);
        u = .624f + .205f * x - .25f * a;
        v = .52f - .3075f * y + .11f * cosf(t * .47f);
        light = .61f + .32f * sin(3.14159f * a);
    } else {
        float a = sm(36, 46, t);
        float z = .251f - .051f * a;
        u = .5f + z * x - .075f * sin(t * .61f);
        v = .523f - 1.5f * z * y + .035f * sinf(t * .88f);
        float dy = v - .687f;
        if (dy > 0) {
            float wave = sin(412 * dy + t * 2 + 1.89f * cos(x * 27 + 18 * dy - t)) +
                         .46f * cos(dy * 833 + 3 * t - 12 * x);
            u += wave * (.002f + .064f * dy) * sm(0, .024f, dy);
            v += wave * dy * .062f;
        }
        light = .63f + .26f * bell((t - 43) * .59f);
    }
    V c = environment(maps, id, u, v);
    if (id == 3)
        c = c * (.8f + .41f * sm(.44f, .84f, c.x) * (.5f + .5f * cos(3 * t + u * 31)));
    return (c * c * .93f + c * .054f) * light;
}
__device__ V world(const uchar4 *env, float x, float y, float t) {
    const float cuts[] = {8.61f, 18.f, 27.9f, 37.39f, 48.35f};
    const float dur[] = {1.27f, 1.11f, 1.25f, 1.3f, .8f};
    int j = 0;
    while (j < 5 && t >= cuts[j] + dur[j])
        j++;
    if (j == 5)
        return sky(env, 0, x, y, t);
    int next = (j + 1) % 5;
    float k = sm(-1, 1, (t - cuts[j]) / dur[j]);
    V c = sky(env, j, x, y, t);
    if (k > 0) {
        float a = .095f * sin(pi * k) * sin(3 * x + 1.85f * y);
        c = lerp(c, sky(env, next, x, y, t), sat(k + a));
    }
    return c;
}
__device__ V read(V a, V b, V c, float u, float v, float w) { return a * u + b * v + c * w; }
__device__ V wheel(V, float, float, float, float);
__device__ float fractal(float x, float y) {
    float s = 0, amplitude = .56f;
    for (int i = 0; i < 5; i++) {
        unsigned b = unsigned(int(floorf(x))) + unsigned(int(floorf(y))) * 1337;
        float u = sm(0, 1, fract(x)), v = sm(0, 1, fract(y));
        s += amplitude * ((rand1(b) * (1 - u) + rand1(b + 1) * u) * (1 - v) +
                          (rand1(b + 1337) * (1 - u) + rand1(b + 1338) * u) * v);
        rotate(x, y, .82f);
        x = x * 2.07f + 17;
        y *= 2.07f;
        amplitude *= .51f;
    }
    return s;
}
extern "C" __global__ void shade(const Depth *z, const Out *vert, const int3 *faces,
                                 const uchar4 *enamel, const uchar4 *maps, const uchar4 *relief, float t,
                                 const float *cue, float4 *target) {
    int i = blockIdx.x * 16 + threadIdx.x, j = blockIdx.y * 16 + threadIdx.y;
    if (j >= H)
        return;
    int k = j * W + i;
    float x = (i - 960.f) / 540.f, y = (540.f - j) / 540.f;
    Depth key = z[k];
    V c = world(maps, x, y, t);
    float depth = 99;
    if (key != ~Depth(0)) {
        int ix = int(unsigned(key));
        int3 ids = faces[ix];
        Out a = vert[ids.x], b = vert[ids.y], d = vert[ids.z];
        V e = b.pos - a.pos, f = d.pos - a.pos, pix = V{float(i), float(j), 0} - a.pos;
        float inv = 1 / cross2(e, f);
        float v = cross2(pix, f) * inv, w = cross2(e, pix) * inv;
        depth = __uint_as_float(unsigned(key >> 32));
        float u = (1 - v - w) * a.pos.z * depth;
        v *= b.pos.z * depth;
        w *= d.pos.z * depth;
        V p = read(a.base, b.base, d.base, u, v, w), n = unit(read(a.n, b.n, d.n, u, v, w));
        V eye = unit(V{-x, -y, F / 540});
        int inst = ix >= int(cue[1]) ? 1 : 0;
        V obj = surface(enamel, relief, a.tag, p, n, eye, u * a.u + v * b.u + w * d.u,
                        u * a.v + v * b.v + w * d.v, a.flash, t, inst);
        float opacity = cue[2 + inst];
        if (a.tag < 10) {
            float front = cue[4 + inst] - p.x;
            float rip = .58f * sin(p.x * 2 + 2.72f * t + 5 * p.z) +
                        .326f * sin(17 * p.y + 1.72f * t + 4 * p.x) + .09f * sin(84 * p.y + 11 * p.z);
            opacity *= sm(-1.06f, .76f, front + rip);
            obj += honey * bell((front + rip) * 5.24f) * 2.24f;
            float moon = sm(37, 40, t) * sm(48, 46, t);
            obj = obj * (1 - .26f * moon) + sea * (.031f * moon);
            if (depth > 10)
                obj = lerp(obj, c, .065f * sm(10, 23, depth));
        } else {
            V r = n * (2 * dot(n, eye)) - eye;
            V refl = environment(maps, 0, .5f + .49f * r.x, .5f - .48f * r.y);
            obj += refl * refl * (.29f + .69f * sq(1 - fabsf(dot(n, eye))));
        }
        c = lerp(c, obj, opacity);
        depth = depth + sm(.15f, 0, opacity) * 68;
    }
    if (t > 9.1f && t < 18.16f)
        c = wheel(c, x, y, t, depth);
    if (t > 16.8f && t < 38.5f) {
        // The camera passes through banks at different depths on the two cuts.
        float bank = bell((t - 18.08f) * 1.35f) + bell((t - 27.96f) * 1.44f) + bell((t - 37.24f) * 1.7f);
        float roll = sm(16.8f, 18, t) * sm(38.5f, 37, t);
        float wind = .47f * t;
        float vapor = fractal(x * 2.39f + wind, y * 3.01f + t * .27f);
        float veil = fractal(x * 4.23f + wind * 2.46f, y * 4.99f + t * .32f);
        float amount = sm(.49f, .86f, vapor * .76f + veil * .24f - y * .09f);
        V hue = lerp(V{1, .59f, .43f}, V{.11f, .27f, .55f}, sm(27.31f, 28.94f, t));
        float cloud = amount * sat(bank * 1.72f + .28f * sm(-.14f, -.97f, y));
        c = lerp(c, hue * (vapor + .28f), cloud * roll);
    }
    // Highlights remain linear until after lens diffusion.
    target[k] = make_float4(c.x, c.y, c.z, depth);
}

__device__ V rgb(float4 x) { return V{x.x, x.y, x.z}; }
__device__ V sample(const float4 *img, int w, int h, float x, float y) {
    x = fmaxf(0, fminf(w - 1.01f, x));
    y = fmaxf(0, fminf(h - 1.01f, y));
    int i = int(y) * w + int(x);
    return lerp(lerp(rgb(img[i]), rgb(img[i + 1]), fract(x)),
                lerp(rgb(img[i + w]), rgb(img[i + w + 1]), fract(x)), fract(y));
}
extern "C" __global__ void lens(const float4 *input, float4 *out, const float *cue) {
    int i = blockIdx.x * 16 + threadIdx.x, j = blockIdx.y * 16 + threadIdx.y;
    if (j >= H)
        return;
    int k = W * j + i;
    float4 raw = input[k];
    V c = rgb(raw);
    float blur = fminf(13, cue[6] * fabsf(cue[0] / raw.w - 1));
    float gain = 1;
    // A shallow, rippling reflection on the moonlit water.
    float t = cue[18];
    if (t > 37.62f && t < 47.2f) {
        float z = .251f - .051f * sm(36, 46, t);
        float water = 540 + 540 * (.694f - .523f - .035f * sinf(t * .88f)) / (1.5f * z);
        if (j > water) {
            float d = j - water;
            float ripple =
                sinf(.43f * j + 2 * t + .42f * cosf(.03f * i)) + .55f * cosf(.31f * j - .03f * i + t);
            int iy = max(0, min(1079, int(water - d * 1.4f + ripple * 25)));
            int ix = max(0, min(1919, int(i + ripple * 34)));
            float4 refl = input[iy * W + ix];
            if (refl.w < 40)
                c = lerp(c, rgb(refl), .41f * sm(37.62f, 39, t) * sm(47.2f, 45, t) * sm(0, 66, d));
        }
    }
    if (blur > .63f) {
        float a = 2.4f * rand1(k);
        for (int q = 0; q < 20; q++) {
            float angle = a + 2.399963f * q, r = blur * sqrtf(.05f * (q + .57f));
            int ix = max(0, min(W - 1, int(.5f + i + cosf(angle) * r))),
                iy = max(0, min(H - 1, int(.5f + j + sinf(angle) * r)));
            float4 n = input[ix + W * iy];
            float w = sm(raw.w * .64f, raw.w * .92f, n.w);
            c += rgb(n) * w;
            gain += w;
        }
        c = c * (1 / gain);
    }
    out[k] = make_float4(c.x, c.y, c.z, raw.w);
}
__device__ void splat(float4 *im, float x, float y, float radius, V col, float depth) {
    if (x < -14 || x >= W + 14 || y < -14 || y >= H + 14)
        return;
    int halfWidth = ceilf(radius * 1.74f);
    for (int j = max(0, int(y) - halfWidth); j <= min(H - 1, int(y) + halfWidth); j++) {
        for (int i = max(0, int(x) - halfWidth); i <= min(W - 1, int(x) + halfWidth); i++) {
            float4 *p = im + j * W + i;
            if (depth > p->w + .07f)
                continue;
            float d = (sq(x - i) + sq(y - j)) / sq(radius);
            float k = expf(-d * 1.43f);
            atomicAdd(&p->x, col.x * k);
            atomicAdd(&p->y, col.y * k);
            atomicAdd(&p->z, col.z * k);
        }
    }
}
// The moving surface samples act as emitters when the gold inlay separates
// from the barrel and when the animal unravels into the missing note.
extern "C" __global__ void constellation(float4 *im, const Out *v, int count, const float *cue, float t,
                                         int inst) {
    int i = blockIdx.x * blockDim.x + threadIdx.x;
    if (i >= count)
        return;
    Out a = v[i];
    V pos = a.pos;
    float seed = rand1(i + 617), q = rand1(i + 63), l = rand1(i + 3126);
    float reveal = cue[4 + inst], m = sm(-.75f, .86f, reveal - a.base.x);
    float spread = 1 - m;
    float k = cue[2 + inst] * (.15f + .84f * sq(sin(t * 1.77f + seed * 114)));
    if (m < .999f) {
        float u = sm(7.54f, 10.86f, t) * (1 - sm(46.02f, 48.44f, t));
        float d = spread * (.19f + q * .81f), phase = l * 48 + 2.3f * t - .004f * pos.x;
        pos.x = pos.x * (1 - spread) + spread * cue[7] + u * (433 * cos(phase) + 390 * (q - .5f)) * d;
        pos.y = pos.y * (1 - spread) + spread * cue[8] + u * (267 * sin(phase) + 148 * (seed - .5f)) * d;
        k *= u * (.94f - .58f * spread);
    } else
        k *= sm(.64f, .99f, q) * .79f;
    if (k < .015f)
        return;
    V tone = lerp(honey, V{.28f, .97f, 1.27f}, sm(.71f, .99f, l));
    splat(im, pos.x, pos.y, .57f + sq(seed) * .81f, tone * k, 1 / pos.z - .061f);
}

extern "C" __global__ void drift(float4 *im, const float *cue, float t) {
    int i = blockIdx.x * blockDim.x + threadIdx.x;
    float s = rand1(i + 216), u = rand1(i + 48976), v = rand1(i + 701811), a = rand1(i + 12345);
    float flight = sm(8, 13, t) * (1 - sm(45, 49, t));
    float depth =
        fract(s - .023f * t - .72f * sm(11, 19, t) - .51f * sm(23, 32, t) - .38f * sm(41, 48, t));
    float x = (u - .5f) * 3.8f + .08f * sin(t + 54 * v) - flight * .23f * sin(t * .73f + a);
    float y = (v - .5f) * 2.32f + .069f * cos(.87f * t + u * 13) + .051f * sin(x * 3 - t);
    float k = (.054f + .81f * sq(a) * sq(a)) * sm(0, .23f, depth) * sm(1, .82f, depth) *
              (.67f + .33f * sin(s * 71 + 2 * t));
    float r = 1.08f / (.25f + depth) + sm(.27f, .07f, depth) * sq(v) * 6.8f;
    k *= 1.4f / r;
    if (k > .037f)
        splat(im, 960 + x * 356 / depth, 540 + y * 356 / depth, r,
              lerp(honey, sea, sm(.63f, .97f, v)) * k, depth * 19);
}

extern "C" __global__ void pool(const float4 *src, float4 *dst, int w, int h, int f) {
    int x = blockDim.x * blockIdx.x + threadIdx.x, y = blockDim.y * blockIdx.y + threadIdx.y;
    if (x >= w || y >= h)
        return;
    V s = {0, 0, 0};
    for (int j = 0; j < f; j++)
        for (int i = 0; i < f; i++)
            s += rgb(src[(f * y + j) * w * f + f * x + i]);
    s = s * (1.f / (f * f));
    dst[y * w + x] = make_float4(s.x, s.y, s.z, 0.f);
}
__device__ float film(float x) {
    x = fmaxf(0, x);
    return sqrtf(sat((x * (2.46f * x + .117f)) / (x * (2.36f * x + 1.17f) + .226f)));
}
extern "C" __global__ void finish(uchar4 *dst, const float4 *img, const float4 *b, const float4 *c,
                                  const float *cue, float t) {
    int i = blockIdx.x * 16 + threadIdx.x, j = blockIdx.y * 16 + threadIdx.y;
    if (j >= H)
        return;
    int k = j * W + i;
    float x = (i - 960.f) / 540.f, y = (540.f - j) / 540.f;
    V core = rgb(img[k]);
    V near = sample(b, 240, 135, (i + .5f) / 8 - .5f, (j + .5f) / 8 - .5f);
    V far = sample(c, 48, 27, (i + .5f) / 40 - .5f, (j + .5f) / 40 - .5f);
    // A small luma-adaptive reconstruction filter at high contrast edges.
    if (i > 0 && i < 1919 && j > 0 && j < 1079) {
        V around = (rgb(img[k - 1]) + rgb(img[k + 1]) + rgb(img[k - W]) + rgb(img[k + W])) * .25f;
        core = lerp(core, around, .39f * sm(.028f, .17f, fabsf(energy(around) - energy(core))));
    }
    V color = core + near * .124f + far * .103f;
    if (cue[9] > .0001f)
        color += flare((i - cue[7]) / 540, (j - cue[8]) / 540, cue[10], honey) * cue[9];
    if (cue[16] > .001f) {
        float dx = (i - cue[14]) / 540, dy = (j - cue[15]) / 540;
        color += flare(dx, dy, .93f, ivory) * cue[16];
        float r = hypotf(dx, dy), age = t - 41.61f;
        if (age > 0)
            color += honey * (halo(r - age * .87f, .003f) + .19f * halo(r - age * .87f, .047f)) *
                     sm(1.94f, .037f, age);
    }
    if (cue[17] > .001f) {
        color += flare((i - cue[19]) / 540, (j - cue[20]) / 540, .43f, honey) * cue[17];
    }
    float vig = sq(x * .48f) + sq(y * .63f);
    color = color * (cue[11] * (1 - .38f * vig));
    color += ivory * cue[12];
    float g = (rand1(k + unsigned(t * 24) * 73113u) - .5f) * .009f;
    V graded = V{film(color.x), film(color.y), film(color.z)};
    graded = graded * (1 - cue[13]) + V{.008f, .019f, .068f} * cue[13];
    dst[k] = make_uchar4(sat(graded.x + g) * 255, sat(graded.y + g) * 255, sat(graded.z + g) * 255, 255);
}

// Five staff lines unspool into tilted orbits. Emit across the actual depth
// buffer so that a line can pass behind a fin and then in front of the nose.
extern "C" __global__ void stave(float4 *im, const float *cue, float t) {
    int index = blockDim.x * blockIdx.x + threadIdx.x;
    int line = index / 8192;
    float s = (index % 8192) / 8192.f, q = rand1(index + 4427), h = rand1(index + 81232);
    bool notes = line >= 5;
    int lane = line % 5;
    float a = sm(7.03f, 8.41f, t) * sm(16.57f, 13.3f, t) + sm(26.77f, 29.34f, t) * sm(37.4f, 35.75f, t) +
              sm(41.05f, 41.65f, t) * sm(48.74f, 47.8f, t);
    if (a <= 0)
        return;
    float v = lane - 2, theta = s * tau, dx = 0, dy = 0, depth = 6, centerX = 960, centerY = 540;
    float window = 1;
    if (t < 17) {
        float b = sm(7.09f, 10.39f, t), rad = 3.51f * b + .103f * v;
        float orbit = t * .77f + line * .034f;
        theta += orbit;
        float x = cos(theta) * rad, y = sin(theta) * rad, z = .66f * cos(3 * theta - orbit);
        rotate(y, z, 1.81f + .16f * v + .29f * sinf(t * 1.25f));
        rotate(x, y, .34f + .33f * sin(.68f * t + v * .49f));
        depth = 9.7f + z - sm(11, 16.7f, t) * 6.27f;
        dx = x * F / depth;
        dy = y * F / depth;
        window = sm(0, .23f, s) * sm(1, .91f, s) * sm(b, b - .199f, s);
        centerX = cue[7];
        centerY = cue[8];
    } else if (t < 40) {
        float w = 4.46f * s - .88f * t;
        depth = 11.2f + 4.4f * sin(w * 1.4f) + v * .34f;
        dx = (s - .5f) * 2173;
        dy = (253 + 17 * v) * cos(w * 1.46f) + 64 * sinf(2.42f * w + .52f * t + v * .42f) + 45 * v;
    } else {
        float b = sm(41.42f, 43.86f, t);
        float back = sm(45, 48.69f, t);
        theta += t * 1.07f + .11f * v;
        float r = (4.79f + .18f * v) * b * (1 - back);
        float x = cosf(theta) * r, y = sinf(theta) * r, z = .24f * cos(3 * theta - t);
        rotate(y, z, .57f + (t - 42) * .75f + v * .093f);
        rotate(x, y, .49f + .19f * v + cos(.61f * t));
        depth = 13.43f + z;
        dx = x * F / depth;
        dy = y * F / depth;
        centerX = cue[14];
        centerY = cue[15];
        window = sm(0, .19f, b) * (1 - sm(.89f, 1, back));
    }
    float lum = .22f + .92f * sq(sat(cosf(theta * 5 - t * 5.92f + v)));
    if (notes) {
        float speed = t * (.08f + q * .123f);
        float mist = powf(h, 2) * 61 + 5;
        dx += mist * cosf(q * 66 + t * .393f + speed);
        dy += mist * sinf(q * 42 - t * .61f);
        depth += .667f * sinf(q * 78 + t);
        lum *= sq(q) * 2.82f * sq(cosf(.81f * t + q * 78));
    }
    float r = notes ? .51f + sq(h) * 1.28f : 1.24f;
    V col = lerp(honey, V{.83f, .93f, 1.46f}, .73f * sm(-1, 2, v));
    float intensity = (notes ? .63f : .117f) * lum * a * window;
    if (intensity > .006f)
        splat(im, centerX + dx, centerY - dy, r, col * intensity, depth);
}

// A migrating shoal. Each small, jointed gold leaf has its own tail beat,
// scale and depth, and follows the tangent of a travelling helix.
extern "C" __global__ void shoal(float4 *im, float t) {
    int idx = blockDim.x * blockIdx.x + threadIdx.x;
    int id = idx / 64, k = idx % 64;
    float a = rand1(id + 19), b = rand1(id + 10062), c = rand1(id + 128735), d = rand1(id + 16346);
    float blend = sm(17.87f, 20.64f, t) * sm(38.31f, 34.57f, t);
    float u = fract(a + .062f * t + .01f * sinf(t + d * tau) + c * .036f * t);
    float w = 6.21f * u - 1.21f * t + 3.14f * (id % 2);
    float spread = .16f + .97f * c * c;
    float depth = 10.f + 3.3f * cos(w * 1.07f) + spread * (b - .47f) * 12;
    float theta = .48f * cos(w) + .27f * sin(w * 1.49f) + .11f * sin(t * 3 + a * 39);
    float f = F / depth;
    float x = 2530 * (u - .5f);
    float y = (2.57f * sinf(w) + spread * 3.14f * (d - .5f)) * f;
    float size = f * (.012f + .054f * b * b);
    float s = k / 63.f;
    float dx = 1 - 2 * s;
    float shape = .305f * (sin(s * pi) + .65f * sin(2 * s * pi)) + .34f * sm(.76f, 1, s);
    float dy =
        shape * (k % 2 ? 1 : -1) * rand1(idx + 321) + s * s * .276f * sin(s * 7 - 11.7f * t + d * 71);
    rotate(dx, dy, theta);
    float glow = .27f + .97f * sq(sin(2 * t + a * 71));
    V color = lerp(honey, V{.37f, .78f, 1}, .68f * sm(.47f, .96f, c));
    float r = .55f + .057f * size;
    float power =
        blend * glow * sm(-1216.f, -988.f, x) * sm(1216, 988, x) * (.055f + .41f * sq(b)) * .42f;
    if (power > .002f)
        splat(im, 960 + x + size * dx, 540 - y - size * dy, r, color * power, depth);
}

// Spoked escapements in front of and behind the animal, rotating about
// different axes. Ray-plane intersection keeps the inscriptions in perspective.
__device__ V wheel(V bg, float x, float y, float t, float depth) {
    V col = bg;
    for (int j = 0; j < 4; j++) {
        float k = sm(10.f + j * .43f, 18.7f + j * .4f, t);
        float z = 18.5f - 16.7f * k + j * 1.12f;
        float u = x, v = y;
        float angle = .36f * cos(t * .72f + j) + .061f * j;
        rotate(u, v, .47f * j + .21f * t);
        float d = z / (1 - v * sinf(angle) * .36f);
        if (d >= depth)
            continue;
        float U = u * d * .36735f, VV = v * d * .36735f / cosf(angle);
        float radius = 4.03f - .46f * j, r = hypotf(U, VV) / radius;
        if (r < .734f || r > 1.128f)
            continue;
        float a = atan2f(VV, U) + t * (j % 2 ? .46f : -.36f) + 2 * j;
        float spoke = .5f + .5f * cosf(a * (72 + 12 * j));
        float arc = sm(.08f, .09f, fabsf(sinf(6 * a)));
        float teeth = sm(.12f, .94f, spoke) * sm(1.061f, 1.049f, r) * sm(.991f, .997f, r);
        float wall = sm(.875f, .887f, r) * sm(1.01f, .999f, r);
        float marks = sm(.83f, .97f, spoke) * sm(.951f, .94f, r) * sm(.884f, .903f, r);
        float engrave = bell((r - .962f) * 255) + bell((r - .872f) * 230) + marks;
        float glint = sq(cosf(a * 3 + t * .62f));
        V base = honey * (.036f + .21f * glint + .22f * teeth + .93f * engrave);
        base += ivory * (glint * bell((r - .987f) * 127));
        float alpha = sm(9.1f, 11.21f, t) * sm(18.16f, 15.72f, t);
        col = lerp(col, base, sat(wall * arc + teeth) * alpha);
        col += honey *
               (alpha * (halo(r - .824f, .002f) * .87f + halo(r - .78f, .004f) * .47f) * (glint + .14f));
    }
    return col;
}
