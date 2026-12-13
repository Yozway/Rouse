"""Draws the Rouse PNG icons (public/icon-*.png). Run: python3 scripts/icons.py
Mirrors public/icon.svg: a half sun rising over a horizon, gradient amber→coral."""
from PIL import Image, ImageDraw
import os

OUT = os.path.join(os.path.dirname(__file__), '..', 'public')
A, B = (0xFF, 0xB5, 0x47), (0xFF, 0x5E, 0x7E)
BG, LINE = (0x12, 0x15, 0x1C), (0xEE, 0xF0, 0xF4)

def draw(size, maskable=False):
    S = size * 4
    u = S / 64.0
    img = Image.new('RGBA', (S, S), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    if maskable:
        d.rectangle([0, 0, S, S], fill=BG)
        cx, cy, r, hz, hw, hy, ray = 32, 38, 12, 38, 14, 40, (23, 29.5, 2.6)
    else:
        d.rounded_rectangle([0, 0, S - 1, S - 1], radius=15 * u, fill=BG)
        cx, cy, r, hz, hw, hy, ray = 32, 44, 15, 44, 22, 46, (26, 34, 3.2)
    # gradient sun, clipped above the horizon
    grad = Image.new('RGBA', (S, S))
    gp = grad.load()
    for y in range(S):
        for x in range(0, S, 1):
            t = (x + y) / (2 * S)
            gp[x, y] = tuple(int(A[i] + (B[i] - A[i]) * t) for i in range(3)) + (255,)
    mask = Image.new('L', (S, S), 0)
    md = ImageDraw.Draw(mask)
    md.ellipse([(cx - r) * u, (cy - r) * u, (cx + r) * u, (cy + r) * u], fill=255)
    md.rectangle([0, hz * u, S, S], fill=0)
    img.paste(grad, (0, 0), mask)
    d = ImageDraw.Draw(img)
    hh = 4 if not maskable else 3
    d.rounded_rectangle([(32 - hw) * u, hy * u, (32 + hw) * u, (hy + hh) * u], radius=hh / 2 * u, fill=LINE)
    import math
    if not maskable:
        for ang, col in ((-160, A), (-125, A), (-55, B), (-20, B)):
            a = math.radians(ang)
            r0, r1 = r + 3.5, r + 8
            p0 = ((cx + r0 * math.cos(a)) * u, (cy + r0 * math.sin(a)) * u)
            p1 = ((cx + r1 * math.cos(a)) * u, (cy + r1 * math.sin(a)) * u)
            d.line([p0, p1], fill=col, width=int(3 * u))
            for q in (p0, p1):
                d.ellipse([q[0] - 1.5 * u, q[1] - 1.5 * u, q[0] + 1.5 * u, q[1] + 1.5 * u], fill=col)
    y0, y1, w = ray
    d.line([(32 * u, y0 * u), (32 * u, y1 * u)], fill=BG, width=int(w * u))
    for yy in (y0, y1):
        d.ellipse([(32 - w / 2) * u, (yy - w / 2) * u, (32 + w / 2) * u, (yy + w / 2) * u], fill=BG)
    return img.resize((size, size), Image.LANCZOS)

for s in (16, 32, 180, 192, 512):
    draw(s).save(os.path.join(OUT, f'icon-{s}.png'))
draw(512, maskable=True).save(os.path.join(OUT, 'icon-512-maskable.png'))
draw(32).save(os.path.join(OUT, 'favicon.png'))
print('ok')
