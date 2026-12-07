"""Draws the HidekoBot landscape as one SVG: far ridge, village hill, near crest, pines, houses, grass and the fox.
Everything shares one coordinate system (1600 x 600, ground at the bottom), so nothing can float."""
import math, random, sys

W, H = 1600, 600
MOON = (1250, -420)          # where the moon sits relative to the scene (up and to the right)
OUT = sys.argv[1] if len(sys.argv) > 1 else 'scene.svg'
rnd = random.Random(7)

def f(v): return f'{v:.1f}'.rstrip('0').rstrip('.')

def ridge(base, waves, x):
    return base + sum(a * math.sin(x * k + p) for a, k, p in waves)

FAR = (300, [(34, .004, 1.3), (16, .011, .4), (7, .029, 2.2), (3, .07, 1.)])
MID = (392, [(30, .0032, 2.6), (14, .009, .1), (5, .023, 1.7)])
NEAR = (468, [(44, .0026, 4.1), (12, .007, 1.2), (3, .03, .5)])

def ridge_path(spec, step=8):
    base, waves = spec
    pts = [(x, ridge(base, waves, x)) for x in range(-40, W + 41, step)]
    d = f'M{pts[0][0]} {H+10}L' + ' '.join(f'{x} {f(y)}' for x, y in pts) + f'L{pts[-1][0]} {H+10}Z'
    return d, pts

def y_at(spec, x): return ridge(spec[0], spec[1], x)

def slope_at(spec, x): return (y_at(spec, x + 2) - y_at(spec, x - 2)) / 4

parts = []
add = parts.append

# ---------- defs ----------
add('''<defs>
<linearGradient id="gFar" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#2c3577"/><stop offset=".5" stop-color="#232a62"/><stop offset="1" stop-color="#1b2152"/></linearGradient>
<linearGradient id="gMid" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1a2050"/><stop offset="1" stop-color="#121739"/></linearGradient>
<linearGradient id="gNear" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#0f1330"/><stop offset="1" stop-color="#090b1d"/></linearGradient>
<linearGradient id="haze" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#7d6fb8" stop-opacity="0"/><stop offset=".6" stop-color="#8a74b5" stop-opacity=".22"/><stop offset="1" stop-color="#8a74b5" stop-opacity="0"/></linearGradient>
<filter id="glow" x="-200%" y="-200%" width="500%" height="500%"><feGaussianBlur stdDeviation="5"/></filter>
<filter id="soft" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="1.2"/></filter>
<linearGradient id="tip" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#0b0e24"/><stop offset=".83" stop-color="#0b0e24"/><stop offset=".87" stop-color="#e9e2f4"/></linearGradient>
</defs>''')

# ---------- far ridge with haze ----------
d, _ = ridge_path(FAR)
add(f'<path d="{d}" fill="url(#gFar)"/>')
add(f'<rect x="-40" y="250" width="{W+80}" height="140" fill="url(#haze)"/>')

# ---------- pines ----------
def pine(x, y, h, col, rim, lean=0.0, seed=0):
    r = random.Random(seed)
    out = []
    tw = max(1.8, h * .045)
    out.append(f'<rect x="{f(x - tw/2)}" y="{f(y - h*.2)}" width="{f(tw)}" height="{f(h*.22)}" fill="{col}"/>')
    tiers = max(4, int(h / 10))
    paths = []
    for i in range(tiers):
        t = (i + 1) / tiers
        ty = y - h * .14 - (h * .86) * (1 - t)          # bottom of this tier
        th = h * .86 / tiers * 2.1                        # tier height, overlapping
        half = h * .30 * (.25 + .75 * t) * (.92 + r.random() * .16)
        dr = th * .28
        ax, ay = x + r.uniform(-.6, .6), ty - th
        jag = []
        n = 5
        for k in range(n + 1):
            u = k / n
            jag.append((x + half * (1 - 2 * u), ty + dr * (1 - abs(1 - 2 * u)) * .2 + (dr * .55 if k % 2 else 0) * (0.7 + r.random() * .6)))
        d = f'M{f(ax)} {f(ay)}Q{f(x + half*.35)} {f(ty - th*.45)} {f(x + half)} {f(ty + dr)}'
        d += ''.join(f'L{f(a)} {f(b)}' for a, b in jag[1:-1])
        d += f'L{f(x - half)} {f(ty + dr)}Q{f(x - half*.35)} {f(ty - th*.45)} {f(ax)} {f(ay)}Z'
        paths.append(d)
    d = ' '.join(paths)
    out.insert(0, f'<path d="{d}" fill="{rim}" transform="translate(1 -0.8)" opacity=".8"/>')
    out.append(f'<path d="{d}" fill="{col}"/>')
    return out

for x, h, s in [(70, 44, 1), (92, 58, 2), (114, 40, 3), (560, 36, 4), (578, 50, 5), (1460, 46, 6), (1484, 34, 7), (1508, 52, 8)]:
    yy = y_at(FAR, x) + 3
    parts += pine(x, yy, h, '#262e6c', '#6f73b8', 0, s)

# ---------- mid hill, village ----------
d, _ = ridge_path(MID)
add(f'<path d="{d}" fill="url(#gMid)"/>')
add(f'<path d="{" ".join(d.split("L")[0:1])}" fill="none"/>')

def house(x, y, w, h, col, roof, lit, seed):
    r = random.Random(seed)
    out = []
    rh = h * .62
    # walls
    out.append(f'<rect x="{f(x)}" y="{f(y-h)}" width="{f(w)}" height="{f(h+4)}" fill="{col}"/>')
    # roof (slightly crooked, overhanging)
    lean = r.uniform(-1.2, 1.2)
    out.append(f'<path d="M{f(x-w*.14)} {f(y-h+1)}L{f(x+w/2+lean)} {f(y-h-rh)}L{f(x+w*1.14)} {f(y-h+1)}Z" fill="{roof}"/>')
    out.append(f'<path d="M{f(x+w/2+lean)} {f(y-h-rh)}L{f(x+w*1.14)} {f(y-h+1)}" stroke="#5a5fa6" stroke-width="1" opacity=".55"/>')
    if lit:
        for i in range(lit):
            wx = x + w * (.22 + .42 * i)
            wy = y - h * .66
            ww, wh = w * .2, h * .34
            out.append(f'<rect x="{f(wx-4)}" y="{f(wy-4)}" width="{f(ww+8)}" height="{f(wh+8)}" fill="#ffb457" opacity=".55" filter="url(#glow)" class="win" style="--d:{r.random()*4:.2f}s"/>')
            out.append(f'<rect x="{f(wx)}" y="{f(wy)}" width="{f(ww)}" height="{f(wh)}" fill="#ffd38a"/>')
            out.append(f'<rect x="{f(wx+ww/2-.4)}" y="{f(wy)}" width=".8" height="{f(wh)}" fill="#7a4a2a" opacity=".6"/>')
    return out

village = [(250, 26, 18, 2), (284, 20, 15, 1), (312, 30, 20, 1), (1110, 24, 17, 1), (1142, 30, 19, 2), (1180, 22, 15, 0), (1216, 26, 18, 1)]
for i, (x, w, h, lit) in enumerate(village):
    yy = max(y_at(MID, x), y_at(MID, x + w)) + 2
    parts += house(x, yy, w, h, '#1c2256', '#151a45', lit, i + 20)

for x, h, s in [(200, 40, 11), (222, 30, 12), (356, 46, 13), (1080, 38, 14), (1262, 50, 15), (1288, 36, 16), (640, 30, 17), (930, 34, 18)]:
    yy = y_at(MID, x) + 3
    parts += pine(x, yy, h, '#181e4c', '#5a5fa6', 0, s)

# ---------- near crest ----------
d, near_pts = ridge_path(NEAR, 6)
# rim light along the crest (moon from upper right): a lighter line just on the top edge
rim = 'M' + ' L'.join(f'{x} {f(y)}' for x, y in near_pts)
add(f'<path d="{rim}" fill="none" stroke="#3b4592" stroke-width="3" opacity=".8"/>')
add(f'<path d="{d}" fill="url(#gNear)"/>')

# grass tufts along the crest
g = []
for x in range(-20, W + 20, 5):
    y = y_at(NEAR, x)
    for k in range(rnd.randint(1, 3)):
        hx = x + rnd.uniform(-2, 2)
        hh = rnd.uniform(4, 13) * (0.6 if 860 < x < 1080 else 1)
        bend = rnd.uniform(-4, 4) + 2
        g.append(f'M{f(hx-1.2)} {f(y+2)}Q{f(hx+bend*.4)} {f(y-hh*.6)} {f(hx+bend)} {f(y-hh)}Q{f(hx+bend*.3)} {f(y-hh*.5)} {f(hx+1.2)} {f(y+2)}Z')
add(f'<path d="{" ".join(g)}" fill="#3b4592" transform="translate(.8 -.6)" opacity=".7"/>')
add(f'<path d="{" ".join(g)}" fill="#0f1330"/>')

for x, h, s in [(1380, 92, 31), (1414, 70, 32), (60, 84, 33)]:
    parts += pine(x, y_at(NEAR, x) + 4, h, '#0d1129', '#454e9e', 0, s)

# ---------- the fox ----------
# Local frame: 200 wide, ground at y=200, facing right, head raised toward the moon.
FOX_BODY = """
M 188 38
C 176 34 165 28 157 25
L 153 -4
L 142 21
C 140 21 138 21 136 21
L 117 -2
L 123 32
C 119 44 117 56 113 66
C 106 76 94 84 84 96
C 76 104 70 110 66 116
C 44 130 30 156 36 180
C 40 194 54 199 70 199
L 104 199
C 110 199 112 194 106 190
C 112 180 118 170 124 164
C 126 176 126 188 126 199
L 146 199
C 150 199 150 194 144 192
C 142 170 142 140 146 118
C 152 104 156 90 154 79
C 156 74 155 71 153 69
L 157 66 L 152 63
C 160 58 172 50 184 44
Q 191 42 188 38 Z
"""
FOX_TAIL = """
M 46 166
C 22 156 -6 168 -8 188
L -4 190 L -9 194
C -6 204 12 209 40 207
L 150 205
C 166 205 180 201 178 194
L 174 193 L 177 189
C 170 184 160 185 150 186
L 122 187 L 117 182 L 111 187 L 62 187
C 48 186 40 180 46 166 Z
"""
FOX_EAR_INNER = "M 121 6 L 128 26 L 122 30 Z M 151 3 L 148 22 L 144 21 Z"
FOX_EYE = "M 164 36 C 167 34 171 34 174 36 C 171 37 167 37 164 36 Z"

fx = 880
fy = y_at(NEAR, fx + 90)
ang = math.degrees(math.atan(slope_at(NEAR, fx + 90))) * .6
sc = 1.0
add(f'<g id="fox" transform="translate({f(fx)} {f(fy - 200*sc + 2)}) rotate({f(ang)} {f(100*sc)} {f(200*sc)}) scale({sc})">')
# rim light: the silhouette nudged toward the moon, behind
add(f'<g transform="translate(1.3 -1.2)" fill="#efe3c7" opacity=".62"><path d="{FOX_TAIL}" class="tail"/><path d="{FOX_BODY}"/></g>')
add(f'<path class="tail" d="{FOX_TAIL}" fill="url(#tip)"/>')
add(f'<path d="{FOX_BODY}" fill="#0b0e24"/>')
add(f'<path d="{FOX_EAR_INNER}" fill="#232a5e"/>')
add(f'<path d="{FOX_EYE}" fill="#ffcf8a" class="eye"/>')
add('</g>')

# front grass over the fox's feet
fg = []
for x in range(int(fx) - 30, int(fx) + 200, 7):
    y = y_at(NEAR, x)
    hh = rnd.uniform(3, 8)
    b = rnd.uniform(-3, 4)
    fg.append(f'M{f(x-1)} {f(y+3)}Q{f(x+b*.4)} {f(y-hh*.6)} {f(x+b)} {f(y-hh)}Q{f(x+b*.3)} {f(y-hh*.5)} {f(x+1)} {f(y+3)}Z')
add(f'<path d="{" ".join(fg)}" fill="#0f1330"/>')

css = '''<style>
.win{animation:win 5s ease-in-out infinite;animation-delay:var(--d)}
@keyframes win{50%{opacity:.3}}
.tail{transform-box:fill-box;transform-origin:20% 40%;animation:swish 6s ease-in-out infinite}
@keyframes swish{50%{transform:rotate(-3deg)}}
.eye{animation:blink 6s infinite}
@keyframes blink{0%,94%,100%{opacity:1}96%{opacity:0}}
@media (prefers-reduced-motion:reduce){*{animation:none!important}}
</style>'''
svg = f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" preserveAspectRatio="xMidYMax slice">{css}' + ''.join(parts) + '</svg>'
open(OUT, 'w').write(svg)
print(OUT, len(svg), 'fox at', fx, f(fy))
