"""Draws the packing machine in the hero of the site, and writes it into
both pages, between the machine comments. Run it after a change to the
drawing: python3 scripts/site_machine.py

The drawing is an isometric scene with no color of its own: the CSS in
site/style.css (.machine) colors it with the site's tokens."""
import re
C, S = 0.866, 0.5


def scr(x, y, z=0):
    return ((x - y) * C, (x + y) * S - z)


def pts(*p):
    return " ".join(f"{a:.1f},{b:.1f}" for a, b in (scr(*q) for q in p))


def block(x0, x1, y0, y1, z0, z1, cls):
    top = pts((x0, y0, z1), (x1, y0, z1), (x1, y1, z1), (x0, y1, z1))
    left = pts((x0, y1, z1), (x1, y1, z1), (x1, y1, z0), (x0, y1, z0))
    right = pts((x1, y0, z1), (x1, y1, z1), (x1, y1, z0), (x1, y0, z0))
    return (f'<g class="{cls}"><polygon class="l" points="{left}"/>'
            f'<polygon class="r" points="{right}"/><polygon class="t" points="{top}"/></g>')


def face_text(text, x, y, z, cls, plane):
    a, b = scr(x, y, z)
    m = f"{C} {-S} 0 1" if plane == "x" else f"{C} {S} 0 1"
    return f'<text class="{cls}" transform="matrix({m} {a:.1f} {b:.1f})">{text}</text>'


# The scene, in world units.
MX, MY, MZ = 130, 120, 140                   # the machine
BELT = (MX, 360, 34, 86, 40, 50)             # x0, x1, y0, y1, z0, z1
BOX = 40                                     # a box: BOX x BOX, 34 high
BZ = BELT[5]
TRAVEL = 236                                  # how far a box rides
LABELS = ["deb", "exe", "app"]


def box(x, y, z, label, cls):
    out = block(x, x + BOX, y, y + BOX, z, z + 34, "pkg")
    # Tape along the top, across the box.
    out += f'<polyline class="tape" points="{pts((x + BOX / 2, y, z + 34), (x + BOX / 2, y + BOX, z + 34))}"/>'
    out += face_text(label, x + BOX, y + BOX - 9, z + 12, "box-label", "x")
    return f'<g class="{cls}">{out}</g>'


def main():
    b = []
    # Floor shadows.
    b.append(f'<polygon class="shade" points="{pts((-12, -6, 0), (MX + 14, -6, 0), (MX + 14, MY + 16, 0), (-12, MY + 16, 0))}"/>')
    b.append(f'<polygon class="shade" points="{pts((BELT[0], BELT[2] + 6, 0), (BELT[1] + 8, BELT[2] + 6, 0), (BELT[1] + 8, BELT[3] + 10, 0), (BELT[0], BELT[3] + 10, 0))}"/>')
    # The machine.
    b.append(block(0, MX, 0, MY, 0, MZ, "body"))
    b.append(block(-4, MX + 4, -4, MY + 4, MZ, MZ + 8, "body lid"))
    # Its screen, on the face that looks along +y, with code lines.
    sx0, sx1, sz0, sz1 = 16, MX - 16, 40, MZ - 14
    b.append(f'<polygon class="screen" points="{pts((sx0, MY, sz1), (sx1, MY, sz1), (sx1, MY, sz0), (sx0, MY, sz0))}"/>')
    for n in range(3):
        cx, cy = scr(sx0 + 10 + n * 9, MY, sz1 - 8)
        b.append(f'<circle class="dot" cx="{cx:.1f}" cy="{cy:.1f}" r="2.6"/>')
    for i, (indent, length) in enumerate([(0, 56), (10, 44), (10, 62), (20, 30), (10, 50), (0, 24)]):
        z = sz1 - 22 - i * 11
        x = sx0 + 12 + indent
        b.append(f'<polyline class="code c{i % 2}" style="--n: {i}" pathLength="1" points="{pts((x, MY, z), (x + length, MY, z))}"/>')
    # The slot on the face that looks along +x, and the name over it.
    y0, y1, z0, z1 = BELT[2] - 6, BELT[3] + 6, BZ, BZ + 52
    b.append(f'<polygon class="slot" points="{pts((MX, y0, z1), (MX, y1, z1), (MX, y1, z0), (MX, y0, z0))}"/>')
    b.append(face_text("laravel-pack", MX, MY - 14, MZ - 30, "plate", "x"))
    # The belt: frame, legs, and stripes that move.
    x0, x1, by0, by1, bz0, bz1 = BELT
    for lx in (x0 + 24, x1 - 20):
        b.append(block(lx, lx + 8, by1 - 10, by1 - 2, 0, bz0, "leg"))
    b.append(block(x0, x1, by0, by1, bz0, bz1, "belt"))
    top = pts((x0, by0, bz1), (x1, by0, bz1), (x1, by1, bz1), (x0, by1, bz1))
    b.append(f'<clipPath id="belt-top"><polygon points="{top}"/></clipPath>')
    stripes = "".join(f'<polyline points="{pts((sx, by0, bz1), (sx, by1, bz1))}"/>' for sx in range(x0 - 20, x1 + 20, 20))
    b.append(f'<g clip-path="url(#belt-top)"><g class="stripes">{stripes}</g></g>')
    # dist/: a pallet with boxes, after the end of the belt.
    px = x1 + 26
    b.append(f'<polygon class="shade" points="{pts((px - 4, 42, 0), (px + 100, 42, 0), (px + 100, 108, 0), (px - 4, 108, 0))}"/>')
    b.append(block(px, px + 96, 46, 102, 0, 10, "pallet"))
    # The pile: two boxes on the pallet, and one on the far one. The far
    # box first, so the near one draws over it.
    b.append(box(px + 6, 54, 10, "rpm", "pile"))
    b.append(box(px + 6, 54, 44, "deb", "pile"))
    b.append(box(px + 50, 54, 10, "zip", "pile"))
    a, c = scr(px + 46, 104, 0)
    b.append(f'<text class="cap" x="{a:.1f}" y="{c + 26:.1f}" text-anchor="middle">dist/</text>')
    # The boxes on the belt. Each starts inside the machine; the clip hides
    # the part that is still behind the face of the machine.
    bx = MX - BOX
    yb = (by0 + by1) / 2 - BOX / 2
    e0 = scr(MX, yb + BOX, BZ)
    e1 = scr(MX, yb + BOX, BZ + 34)
    e2 = scr(MX, yb, BZ + 34)
    clip = [e0, e1, e2, (e2[0], e2[1] - 400), (e2[0] + 900, e2[1] - 400), (e2[0] + 900, e0[1] + 400), (e0[0], e0[1] + 400)]
    b.append('<clipPath id="out-of-machine"><polygon points="' + " ".join(f"{a:.1f},{c:.1f}" for a, c in clip) + '"/></clipPath>')
    dx, dy = TRAVEL * C, TRAVEL * S
    rides = []
    for k, label in enumerate(LABELS):
        rest = 0.3 + k * 0.32
        rides.append(f'<g class="ride" style="--k: {k}; --rx: {dx * rest:.1f}px; --ry: {dy * rest:.1f}px">{box(bx, yb, BZ, label, "pkg-box")}</g>')
    b.append(f'<g clip-path="url(#out-of-machine)" style="--dx: {dx:.1f}px; --dy: {dy:.1f}px">' + "".join(rides) + "</g>")
    body = "".join(b)
    return body


PAGES = {
    "site/index.html": "laravel-pack builds your app, and the packages for each platform ride out of it to dist/",
    "site/ar/index.html": "يبني laravel-pack تطبيقك، وتخرج منه حزمة لكل نظام إلى dist/",
}
START, END = "<!-- machine: written by scripts/site_machine.py -->", "<!-- /machine -->"


def svg(label):
    body = main()
    # The view box: every drawn shape. A clip path has no class.
    xs, ys = [], []
    for m in re.finditer(r'<polygon class="[^"]*" points="([^"]+)"', body):
        for p in m.group(1).split():
            u, v = map(float, p.split(","))
            xs.append(u)
            ys.append(v)
    x0, x1, y0, y1 = min(xs) - 8, max(xs) + 8, min(ys) - 8, max(ys) + 30
    return (f'<svg class="machine" viewBox="{x0:.0f} {y0:.0f} {x1 - x0:.0f} {y1 - y0:.0f}" '
            f'role="img" aria-label="{label}">{body}</svg>')


if __name__ == "__main__":
    for path, label in PAGES.items():
        page = open(path, encoding="utf-8").read()
        i, j = page.index(START) + len(START), page.index(END)
        open(path, "w", encoding="utf-8").write(page[:i] + svg(label) + page[j:])
